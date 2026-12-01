package service

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"shopbd/backend/internal/apperr"
	"shopbd/backend/internal/models"
	"shopbd/backend/internal/password"
	"shopbd/backend/internal/repository"
	"shopbd/backend/internal/repository/memrepo"
	"shopbd/backend/internal/useragent"
	"shopbd/backend/internal/validation"
)

/* ---- fixtures ---- */

const (
	uaMacChrome     = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0.0.0 Safari/537.36"
	uaIPhoneSafari  = "Mozilla/5.0 (iPhone; CPU iPhone OS 17_4 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.4 Mobile/15E148 Safari/604.1"
	uaWindowsChrome = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0.0.0 Safari/537.36"
)

// memSessionCache is a shared in-memory SessionCache (stands in for Redis,
// which every API instance shares). It follows the fixture clock.
type memSessionCache struct {
	mu      sync.Mutex
	now     func() time.Time
	states  map[string]memCached
	touches map[string]time.Time
	down    bool
	gets    int
}

type memCached struct {
	st  SessionState
	exp time.Time
}

var errCacheDown = errors.New("cache down")

func newMemSessionCache(now func() time.Time) *memSessionCache {
	return &memSessionCache{now: now, states: map[string]memCached{}, touches: map[string]time.Time{}}
}

func (c *memSessionCache) Get(_ context.Context, sid string) (SessionState, bool, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.down {
		return SessionState{}, false, errCacheDown
	}
	c.gets++
	e, ok := c.states[sid]
	if !ok || !c.now().Before(e.exp) {
		return SessionState{}, false, nil
	}
	return e.st, true, nil
}

func (c *memSessionCache) Put(_ context.Context, sid string, st SessionState, ttl time.Duration) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.down {
		return errCacheDown
	}
	c.states[sid] = memCached{st: st, exp: c.now().Add(ttl)}
	return nil
}

func (c *memSessionCache) TryTouch(_ context.Context, sid string, interval time.Duration) (bool, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.down {
		return false, errCacheDown
	}
	if until, ok := c.touches[sid]; ok && c.now().Before(until) {
		return false, nil
	}
	c.touches[sid] = c.now().Add(interval)
	return true, nil
}

type sessMailer struct {
	mu   sync.Mutex
	sent []string // subjects
	text []string
}

func (m *sessMailer) Send(_ context.Context, _, subject, _, text string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.sent = append(m.sent, subject)
	m.text = append(m.text, text)
	return nil
}

func (m *sessMailer) subjects() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]string(nil), m.sent...)
}

type sessNotifs struct {
	repository.NotificationRepository
	mu  sync.Mutex
	got []*models.Notification
}

func (n *sessNotifs) Create(_ context.Context, x *models.Notification) error {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.got = append(n.got, x)
	return nil
}

func (n *sessNotifs) titles() []string {
	n.mu.Lock()
	defer n.mu.Unlock()
	out := []string{}
	for _, x := range n.got {
		out = append(out, x.Title)
	}
	return out
}

type sessFixture struct {
	svc      *AuthService
	users    *memrepo.Users
	tokens   *memrepo.Tokens
	sessions *memrepo.Sessions
	cache    *memSessionCache
	mail     *sessMailer
	notifs   *sessNotifs
	clock    *time.Time
}

type sessOpts struct {
	accessTTL, refreshTTL time.Duration
	noCache               bool
}

func newSessFixture(t *testing.T, o sessOpts) *sessFixture {
	t.Helper()
	if o.accessTTL == 0 {
		o.accessTTL = 15 * time.Minute
	}
	if o.refreshTTL == 0 {
		o.refreshTTL = 24 * time.Hour
	}
	now := time.Date(2026, 11, 29, 6, 0, 0, 0, time.UTC)
	f := &sessFixture{
		users: memrepo.NewUsers(), tokens: memrepo.NewTokens(), sessions: memrepo.NewSessions(),
		mail: &sessMailer{}, notifs: &sessNotifs{}, clock: &now,
	}
	clock := func() time.Time { return *f.clock }
	f.svc = f.newInstance(t, o, clock)
	return f
}

// newInstance builds another AuthService on the same stores, like a second
// API instance behind the load balancer.
func (f *sessFixture) newInstance(t *testing.T, o sessOpts, clock func() time.Time) *AuthService {
	t.Helper()
	if o.accessTTL == 0 {
		o.accessTTL = 15 * time.Minute
	}
	if o.refreshTTL == 0 {
		o.refreshTTL = 24 * time.Hour
	}
	svc, err := NewAuthService(f.users, f.tokens,
		password.New(password.Params{Memory: 8, Time: 1, Threads: 1, KeyLen: 32, SaltLen: 16}),
		AuthConfig{JWTSecret: []byte(strings.Repeat("k", 40)), AccessTTL: o.accessTTL, RefreshTTL: o.refreshTTL})
	if err != nil {
		t.Fatal(err)
	}
	svc.WithClock(clock)
	svc.SetWelcomeNotifier(f.notifs)
	svc.SetWelcomeMailer(f.mail, "https://shop.example")
	if f.cache == nil && !o.noCache {
		f.cache = newMemSessionCache(clock)
	}
	var cache SessionCache
	if !o.noCache {
		cache = f.cache
	}
	svc.SetSessions(f.sessions, cache, SessionConfig{ActivityInterval: 5 * time.Minute, CacheTTL: 5 * time.Minute}, nil)
	svc.sess.async = func(fn func()) { fn() } // deterministic tests
	return svc
}

func (f *sessFixture) advance(d time.Duration) { *f.clock = f.clock.Add(d) }

// device is one browser: it keeps its device cookie between sign-ins.
type device struct {
	ua, ip, location, cookie string
}

func (d *device) ctx() context.Context {
	return WithClientInfo(context.Background(), ClientInfo{UserAgent: d.ua, IP: d.ip, Location: d.location, DeviceID: d.cookie})
}

// keep stores a device cookie the server handed out, like a browser would.
func (d *device) keep(p *TokenPair) {
	if p.DeviceID != "" {
		d.cookie = p.DeviceID
	}
}

func (f *sessFixture) register(t *testing.T, d *device, email string) (*models.User, *TokenPair) {
	t.Helper()
	u, p, err := f.svc.Register(d.ctx(), validation.RegisterInput{
		Name: "Nadia Rahman", Email: email, Password: "password1", ConfirmPassword: "password1", Role: "BUYER",
	})
	if err != nil {
		t.Fatal(err)
	}
	d.keep(p)
	return u, p
}

func (f *sessFixture) login(t *testing.T, svc *AuthService, d *device, email string) *TokenPair {
	t.Helper()
	_, p, err := svc.Login(d.ctx(), validation.LoginInput{Email: email, Password: "password1"})
	if err != nil {
		t.Fatal(err)
	}
	d.keep(p)
	return p
}

func wantUnauthenticated(t *testing.T, err error, what string) {
	t.Helper()
	var ae *apperr.Error
	if !errors.As(err, &ae) || ae.Status != 401 {
		t.Fatalf("%s: want 401, got %v", what, err)
	}
}

func mustAuth(t *testing.T, svc *AuthService, access, what string) *Claims {
	t.Helper()
	c, err := svc.AuthenticateAccess(access)
	if err != nil {
		t.Fatalf("%s: %v", what, err)
	}
	return c
}

/* ---- creation ---- */

func TestSessionCreatedOnSignInWithDeviceDetails(t *testing.T) {
	f := newSessFixture(t, sessOpts{})
	mac := &device{ua: uaMacChrome, ip: "103.10.1.5", location: "Dhaka, Bangladesh"}
	u, p := f.register(t, mac, "nadia@example.com")

	if p.SessionID == "" || p.DeviceID == "" {
		t.Fatalf("sign-in must return a session and a new device cookie: %+v", p)
	}
	claims := mustAuth(t, f.svc, p.Access, "access")
	if claims.SessionID != p.SessionID {
		t.Fatalf("access token must carry the session id: %q vs %q", claims.SessionID, p.SessionID)
	}
	rec, err := f.sessions.FindByID(context.Background(), p.SessionID)
	if err != nil {
		t.Fatal(err)
	}
	want := models.Session{
		ID: p.SessionID, UserID: u.ID, DeviceType: useragent.Desktop, DeviceName: "Mac",
		OS: "macOS", Browser: "Chrome", IP: "103.10.1.5", Location: "Dhaka, Bangladesh",
	}
	if rec.UserID != want.UserID || rec.DeviceType != want.DeviceType || rec.DeviceName != want.DeviceName ||
		rec.OS != want.OS || rec.Browser != want.Browser || rec.IP != want.IP || rec.Location != want.Location {
		t.Fatalf("session = %+v", rec)
	}
	if !rec.CreatedAt.Equal(*f.clock) || !rec.LastActiveAt.Equal(*f.clock) || !rec.ExpiresAt.Equal(f.clock.Add(24*time.Hour)) {
		t.Fatalf("times: created %v active %v expires %v", rec.CreatedAt, rec.LastActiveAt, rec.ExpiresAt)
	}
	if rec.RevokedAt != nil || rec.DeviceIDHash == "" || rec.DeviceIDHash == p.DeviceID {
		t.Fatalf("device cookie must be stored hashed: %+v", rec)
	}
	// A browser that already has a valid cookie keeps it.
	p2 := f.login(t, f.svc, mac, "nadia@example.com")
	if p2.DeviceID != "" {
		t.Fatal("a known browser must not get a new device cookie")
	}
	if p2.SessionID == p.SessionID {
		t.Fatal("every sign-in is its own session")
	}
}

func TestMultipleDevicesAreListedCurrentFirst(t *testing.T) {
	f := newSessFixture(t, sessOpts{})
	mac := &device{ua: uaMacChrome, ip: "103.10.1.5"}
	iphone := &device{ua: uaIPhoneSafari, ip: "103.10.1.6"}
	windows := &device{ua: uaWindowsChrome, ip: "37.111.1.1"}

	u, pMac := f.register(t, mac, "nadia@example.com")
	f.advance(time.Hour)
	pWin := f.login(t, f.svc, windows, "nadia@example.com")
	f.advance(time.Hour)
	pPhone := f.login(t, f.svc, iphone, "nadia@example.com")
	f.advance(2 * time.Hour)

	list, err := f.svc.ListSessions(context.Background(), u.ID, pMac.SessionID)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 3 {
		t.Fatalf("want 3 sessions, got %d", len(list))
	}
	if !list[0].Current || list[0].ID != pMac.SessionID || !list[0].ActiveNow || !list[0].LastActiveAt.Equal(*f.clock) {
		t.Fatalf("current device must come first and be active now: %+v", list[0])
	}
	if list[1].ID != pPhone.SessionID || list[1].DeviceName != "iPhone" || list[1].Browser != "Safari" || list[1].OS != "iOS" {
		t.Fatalf("second row: %+v", list[1])
	}
	if list[2].ID != pWin.SessionID || list[2].DeviceName != "Windows PC" {
		t.Fatalf("third row: %+v", list[2])
	}
	if list[1].Current || list[1].ActiveNow {
		t.Fatalf("a device idle for 2h is neither current nor active now: %+v", list[1])
	}
	// Every device works independently.
	for name, p := range map[string]*TokenPair{"mac": pMac, "windows": pWin, "iphone": pPhone} {
		f.advance(time.Second)
		if _, _, err := f.svc.Refresh(context.Background(), p.Refresh); err != nil {
			t.Fatalf("%s refresh: %v", name, err)
		}
	}
}

/* ---- revocation ---- */

func TestRevokedSessionLosesAccessImmediately(t *testing.T) {
	f := newSessFixture(t, sessOpts{})
	mac := &device{ua: uaMacChrome}
	iphone := &device{ua: uaIPhoneSafari}
	u, pMac := f.register(t, mac, "nadia@example.com")
	pPhone := f.login(t, f.svc, iphone, "nadia@example.com")
	mustAuth(t, f.svc, pPhone.Access, "phone before revoke") // warms the cache

	if err := f.svc.RevokeSession(context.Background(), u.ID, pPhone.SessionID); err != nil {
		t.Fatal(err)
	}
	// The phone's access token is still 15 minutes from expiry, yet refused.
	_, err := f.svc.AuthenticateAccess(pPhone.Access)
	wantUnauthenticated(t, err, "revoked access token")
	_, _, err = f.svc.Refresh(context.Background(), pPhone.Refresh)
	wantUnauthenticated(t, err, "revoked refresh token")
	if f.tokens.ActiveInFamily(pPhone.SessionID) != 0 {
		t.Fatal("refresh tokens of a revoked session must be revoked")
	}
	// The Mac is unaffected.
	mustAuth(t, f.svc, pMac.Access, "mac after revoke")
	rec, _ := f.sessions.FindByID(context.Background(), pPhone.SessionID)
	if rec.RevokedAt == nil || rec.RevokeReason != models.SessionRevokedByUser {
		t.Fatalf("revocation must be recorded: %+v", rec)
	}
	list, _ := f.svc.ListSessions(context.Background(), u.ID, pMac.SessionID)
	if len(list) != 1 || list[0].ID != pMac.SessionID {
		t.Fatalf("revoked device must disappear from the list: %+v", list)
	}
	// Revoking twice is a 404, not a silent success.
	err = f.svc.RevokeSession(context.Background(), u.ID, pPhone.SessionID)
	var ae *apperr.Error
	if !errors.As(err, &ae) || ae.Status != 404 {
		t.Fatalf("second revoke: %v", err)
	}
}

func TestCannotRevokeAnotherUsersSession(t *testing.T) {
	f := newSessFixture(t, sessOpts{})
	_, pA := f.register(t, &device{ua: uaMacChrome}, "a@example.com")
	b, _ := f.register(t, &device{ua: uaWindowsChrome}, "b@example.com")

	err := f.svc.RevokeSession(context.Background(), b.ID, pA.SessionID)
	var ae *apperr.Error
	if !errors.As(err, &ae) || ae.Status != 404 {
		t.Fatalf("revoking someone else's session must look like an unknown id, got %v", err)
	}
	mustAuth(t, f.svc, pA.Access, "victim still signed in")
	if list, _ := f.svc.ListSessions(context.Background(), b.ID, ""); len(list) != 1 {
		t.Fatalf("b must only see b's sessions: %+v", list)
	}
}

func TestSignOutAllOtherDevices(t *testing.T) {
	f := newSessFixture(t, sessOpts{})
	mac := &device{ua: uaMacChrome}
	u, pMac := f.register(t, mac, "nadia@example.com")
	pPhone := f.login(t, f.svc, &device{ua: uaIPhoneSafari}, "nadia@example.com")
	pWin := f.login(t, f.svc, &device{ua: uaWindowsChrome}, "nadia@example.com")

	n, err := f.svc.RevokeOtherSessions(context.Background(), u.ID, pMac.SessionID)
	if err != nil || n != 2 {
		t.Fatalf("revoked %d, err %v", n, err)
	}
	for name, p := range map[string]*TokenPair{"phone": pPhone, "windows": pWin} {
		_, err := f.svc.AuthenticateAccess(p.Access)
		wantUnauthenticated(t, err, name+" access")
		_, _, err = f.svc.Refresh(context.Background(), p.Refresh)
		wantUnauthenticated(t, err, name+" refresh")
	}
	mustAuth(t, f.svc, pMac.Access, "current device")
	if _, _, err := f.svc.Refresh(mac.ctx(), pMac.Refresh); err != nil {
		t.Fatalf("current device refresh: %v", err)
	}
	if n, _ := f.svc.RevokeOtherSessions(context.Background(), u.ID, pMac.SessionID); n != 0 {
		t.Fatalf("nothing left to revoke, got %d", n)
	}
}

func TestLogoutEndsTheSession(t *testing.T) {
	f := newSessFixture(t, sessOpts{})
	_, p := f.register(t, &device{ua: uaMacChrome}, "nadia@example.com")
	if err := f.svc.Logout(context.Background(), p.Refresh); err != nil {
		t.Fatal(err)
	}
	_, err := f.svc.AuthenticateAccess(p.Access)
	wantUnauthenticated(t, err, "access after logout")

	// Without a refresh cookie the access token's session is ended instead.
	p2 := f.login(t, f.svc, &device{ua: uaIPhoneSafari}, "nadia@example.com")
	if err := f.svc.LogoutDevice(context.Background(), "", p2.Access); err != nil {
		t.Fatal(err)
	}
	_, err = f.svc.AuthenticateAccess(p2.Access)
	wantUnauthenticated(t, err, "access after access-only logout")
	_, _, err = f.svc.Refresh(context.Background(), p2.Refresh)
	wantUnauthenticated(t, err, "refresh after access-only logout")
	// A forged token signs nothing out.
	if err := f.svc.LogoutDevice(context.Background(), "", "not.a.token"); err != nil {
		t.Fatal(err)
	}
}

func TestAdminForceLogoutEndsAllSessions(t *testing.T) {
	f := newSessFixture(t, sessOpts{})
	u, p1 := f.register(t, &device{ua: uaMacChrome}, "nadia@example.com")
	p2 := f.login(t, f.svc, &device{ua: uaIPhoneSafari}, "nadia@example.com")
	if err := f.svc.RevokeAllSessions(context.Background(), u.ID, models.SessionRevokedAdmin); err != nil {
		t.Fatal(err)
	}
	for _, p := range []*TokenPair{p1, p2} {
		_, err := f.svc.AuthenticateAccess(p.Access)
		wantUnauthenticated(t, err, "after force logout")
	}
}

/* ---- expiry and rotation ---- */

func TestSessionExpiryIsEnforcedOnAccessTokens(t *testing.T) {
	// Access tokens outliving the session make the session check observable.
	f := newSessFixture(t, sessOpts{accessTTL: 3 * time.Hour, refreshTTL: time.Hour})
	_, p := f.register(t, &device{ua: uaMacChrome}, "nadia@example.com")
	f.advance(30 * time.Minute)
	mustAuth(t, f.svc, p.Access, "inside the session")

	f.advance(31 * time.Minute) // session ended, access token has 2h left
	_, err := f.svc.AuthenticateAccess(p.Access)
	wantUnauthenticated(t, err, "expired session")
	_, _, err = f.svc.Refresh(context.Background(), p.Refresh)
	wantUnauthenticated(t, err, "refresh after expiry")
}

func TestRefreshRotationKeepsSessionAndSlidesExpiry(t *testing.T) {
	f := newSessFixture(t, sessOpts{})
	mac := &device{ua: uaMacChrome}
	u, p := f.register(t, mac, "nadia@example.com")
	f.advance(20 * time.Hour)

	_, p2, err := f.svc.Refresh(mac.ctx(), p.Refresh)
	if err != nil {
		t.Fatal(err)
	}
	if p2.SessionID != p.SessionID || p2.Refresh == p.Refresh {
		t.Fatalf("rotation must keep the session and change the token: %+v", p2)
	}
	if c := mustAuth(t, f.svc, p2.Access, "rotated access"); c.SessionID != p.SessionID {
		t.Fatal("rotated access token must carry the same session")
	}
	rec, _ := f.sessions.FindByID(context.Background(), p.SessionID)
	if !rec.ExpiresAt.Equal(f.clock.Add(24*time.Hour)) || !rec.LastActiveAt.Equal(*f.clock) {
		t.Fatalf("refresh must slide expiry and count as activity: %+v", rec)
	}
	f.advance(10 * time.Hour) // past the original expiry
	p3 := mustRefresh(t, f, mac, p2)
	mustAuth(t, f.svc, p3.Access, "after original expiry")
	if list, _ := f.svc.ListSessions(context.Background(), u.ID, p.SessionID); len(list) != 1 {
		t.Fatalf("rotation must not create new sessions: %+v", list)
	}
}

func mustRefresh(t *testing.T, f *sessFixture, d *device, p *TokenPair) *TokenPair {
	t.Helper()
	_, next, err := f.svc.Refresh(d.ctx(), p.Refresh)
	if err != nil {
		t.Fatal(err)
	}
	return next
}

func TestRefreshTokenReuseRevokesTheSession(t *testing.T) {
	f := newSessFixture(t, sessOpts{})
	mac := &device{ua: uaMacChrome}
	_, p := f.register(t, mac, "nadia@example.com")
	p2 := mustRefresh(t, f, mac, p)

	_, _, err := f.svc.Refresh(context.Background(), p.Refresh) // replay of the old token
	wantCode(t, err, apperr.CodeTokenReused)
	_, err = f.svc.AuthenticateAccess(p2.Access)
	wantUnauthenticated(t, err, "access after reuse detection")
	rec, _ := f.sessions.FindByID(context.Background(), p.SessionID)
	if rec.RevokedAt == nil || rec.RevokeReason != models.SessionRevokedReuse {
		t.Fatalf("session must be revoked for reuse: %+v", rec)
	}
}

func TestPasswordChangeEndsOtherSessions(t *testing.T) {
	f := newSessFixture(t, sessOpts{})
	mac := &device{ua: uaMacChrome}
	u, pMac := f.register(t, mac, "nadia@example.com")
	pPhone := f.login(t, f.svc, &device{ua: uaIPhoneSafari}, "nadia@example.com")

	alertsBefore := countStr(f.notifs.titles(), "New sign-in to your account")
	reset := NewPasswordResetService(f.users, memrepo.NewPasswordResets(), f.svc.hasher, &sessMailer{}, f.svc.cfg.JWTSecret)
	if err := reset.ChangePassword(mac.ctx(), u, "password1", "brand-new-password"); err != nil {
		t.Fatal(err)
	}
	fresh, err := f.svc.StartPasswordSession(mac.ctx(), u)
	if err != nil {
		t.Fatal(err)
	}
	for name, p := range map[string]*TokenPair{"old mac": pMac, "phone": pPhone} {
		_, err := f.svc.AuthenticateAccess(p.Access)
		wantUnauthenticated(t, err, name)
	}
	list, _ := f.svc.ListSessions(context.Background(), u.ID, fresh.SessionID)
	if len(list) != 1 || list[0].ID != fresh.SessionID {
		t.Fatalf("only the new session remains: %+v", list)
	}
	if got := countStr(f.notifs.titles(), "New sign-in to your account"); got != alertsBefore {
		t.Fatalf("re-signing in on the same browser is not a new device: %v", f.notifs.titles())
	}
}

/* ---- upgrade path ---- */

func TestTokensFromBeforeSessionsKeepWorkingAfterOneRefresh(t *testing.T) {
	f := newSessFixture(t, sessOpts{})
	mac := &device{ua: uaMacChrome}
	u, _ := f.register(t, mac, "nadia@example.com")

	// Tokens issued by the old code: no "sid" claim and no session row.
	legacy, err := f.svc.issueTokens(context.Background(), u, models.NewID(), models.NewID())
	if err != nil {
		t.Fatal(err)
	}
	legacyNoSid, err := f.svc.signLegacyAccessForTest(u)
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.svc.AuthenticateAccess(legacyNoSid)
	wantUnauthenticated(t, err, "access token without a session")

	// The client refreshes once: a session row is created for that family.
	browser := &device{ua: uaWindowsChrome, ip: "37.111.1.1"} // no device cookie yet
	_, p, err := f.svc.Refresh(browser.ctx(), legacy.Refresh)
	if err != nil {
		t.Fatalf("legacy refresh: %v", err)
	}
	if p.SessionID != legacy.SessionID || p.DeviceID == "" {
		t.Fatalf("legacy family becomes a session and gets a device cookie: %+v", p)
	}
	mustAuth(t, f.svc, p.Access, "access after migration")
	rec, err := f.sessions.FindByID(context.Background(), legacy.SessionID)
	if err != nil || rec.DeviceName != "Windows PC" || rec.IP != "37.111.1.1" {
		t.Fatalf("migrated session: %+v %v", rec, err)
	}
	if got := f.notifs.titles(); containsStr(got, "New sign-in to your account") {
		t.Fatalf("migrating an existing sign-in must not alert: %v", got)
	}
}

// signLegacyAccessForTest signs an access token exactly as before sessions
// existed (no "sid" claim).
func (s *AuthService) signLegacyAccessForTest(u *models.User) (string, error) {
	p, err := s.issueTokens(context.Background(), u, "", models.NewID())
	if err != nil {
		return "", err
	}
	return p.Access, nil
}

/* ---- Redis behaviour ---- */

func TestRevocationIsSeenByEveryInstanceThroughTheSharedCache(t *testing.T) {
	f := newSessFixture(t, sessOpts{})
	instanceB := f.newInstance(t, sessOpts{}, func() time.Time { return *f.clock })
	u, pMac := f.register(t, &device{ua: uaMacChrome}, "nadia@example.com")
	pPhone := f.login(t, f.svc, &device{ua: uaIPhoneSafari}, "nadia@example.com")

	// Instance B validates the phone: cached as active in the shared cache.
	mustAuth(t, instanceB, pPhone.Access, "B before")
	reads := f.sessions.FindCount()
	for i := 0; i < 20; i++ {
		mustAuth(t, instanceB, pPhone.Access, "B cached")
	}
	if got := f.sessions.FindCount() - reads; got != 0 {
		t.Fatalf("cached checks must not read MongoDB, got %d reads", got)
	}

	// Instance A signs the phone out; B refuses it on the very next request.
	if err := f.svc.RevokeSession(context.Background(), u.ID, pPhone.SessionID); err != nil {
		t.Fatal(err)
	}
	_, err := instanceB.AuthenticateAccess(pPhone.Access)
	wantUnauthenticated(t, err, "B after A revoked")
	mustAuth(t, instanceB, pMac.Access, "B other device")
}

func TestCacheOutageFallsBackToTheDatabase(t *testing.T) {
	f := newSessFixture(t, sessOpts{})
	u, pMac := f.register(t, &device{ua: uaMacChrome}, "nadia@example.com")
	pPhone := f.login(t, f.svc, &device{ua: uaIPhoneSafari}, "nadia@example.com")
	mustAuth(t, f.svc, pPhone.Access, "warm")

	f.cache.mu.Lock()
	f.cache.down = true
	f.cache.mu.Unlock()

	mustAuth(t, f.svc, pMac.Access, "cache down, active session")
	if err := f.svc.RevokeSession(context.Background(), u.ID, pPhone.SessionID); err != nil {
		t.Fatal(err)
	}
	_, err := f.svc.AuthenticateAccess(pPhone.Access)
	wantUnauthenticated(t, err, "cache down, revoked session")

	// Another instance, which never saw the revocation locally, reads MongoDB.
	other := f.newInstance(t, sessOpts{}, func() time.Time { return *f.clock })
	_, err = other.AuthenticateAccess(pPhone.Access)
	wantUnauthenticated(t, err, "other instance, cache down")
}

func TestWithoutRedisSessionsStillWork(t *testing.T) {
	f := newSessFixture(t, sessOpts{noCache: true})
	u, pMac := f.register(t, &device{ua: uaMacChrome}, "nadia@example.com")
	pPhone := f.login(t, f.svc, &device{ua: uaIPhoneSafari}, "nadia@example.com")
	mustAuth(t, f.svc, pPhone.Access, "phone")
	if err := f.svc.RevokeSession(context.Background(), u.ID, pPhone.SessionID); err != nil {
		t.Fatal(err)
	}
	_, err := f.svc.AuthenticateAccess(pPhone.Access)
	wantUnauthenticated(t, err, "revoked without redis")
	mustAuth(t, f.svc, pMac.Access, "mac")
}

func TestLastActiveIsThrottled(t *testing.T) {
	for _, noCache := range []bool{false, true} {
		f := newSessFixture(t, sessOpts{noCache: noCache})
		_, p := f.register(t, &device{ua: uaMacChrome}, "nadia@example.com")
		base := f.sessions.TouchCount()

		for i := 0; i < 50; i++ {
			mustAuth(t, f.svc, p.Access, "burst")
			f.advance(time.Second)
		}
		if got := f.sessions.TouchCount() - base; got != 1 {
			t.Fatalf("noCache=%v: 50 requests within the interval must write once, got %d", noCache, got)
		}
		f.advance(5 * time.Minute)
		mustAuth(t, f.svc, p.Access, "next interval")
		if got := f.sessions.TouchCount() - base; got != 2 {
			t.Fatalf("noCache=%v: a new interval allows one more write, got %d", noCache, got)
		}
		rec, _ := f.sessions.FindByID(context.Background(), p.SessionID)
		if !rec.LastActiveAt.Equal(*f.clock) {
			t.Fatalf("noCache=%v: lastActiveAt = %v, want %v", noCache, rec.LastActiveAt, *f.clock)
		}
	}
}

func TestActivityIsSharedAcrossInstances(t *testing.T) {
	f := newSessFixture(t, sessOpts{})
	b := f.newInstance(t, sessOpts{}, func() time.Time { return *f.clock })
	_, p := f.register(t, &device{ua: uaMacChrome}, "nadia@example.com")
	base := f.sessions.TouchCount()
	for i := 0; i < 10; i++ {
		mustAuth(t, f.svc, p.Access, "a")
		mustAuth(t, b, p.Access, "b")
	}
	if got := f.sessions.TouchCount() - base; got != 1 {
		t.Fatalf("two instances share one throttle, got %d writes", got)
	}
}

/* ---- new-device alerts ---- */

func containsStr(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

func countStr(list []string, s string) int {
	n := 0
	for _, x := range list {
		if x == s {
			n++
		}
	}
	return n
}

func TestNewDeviceSignInSendsSecurityNotification(t *testing.T) {
	f := newSessFixture(t, sessOpts{})
	mac := &device{ua: uaMacChrome, ip: "103.10.1.5", location: "Dhaka, Bangladesh"}
	f.register(t, mac, "nadia@example.com")
	const title = "New sign-in to your account"
	const subject = "New sign-in to your Snapyshops account"
	if containsStr(f.notifs.titles(), title) || containsStr(f.mail.subjects(), subject) {
		t.Fatal("sign-up must not raise a new-device alert")
	}

	// Same browser again: known device.
	f.advance(time.Hour)
	f.login(t, f.svc, mac, "nadia@example.com")
	if containsStr(f.notifs.titles(), title) {
		t.Fatal("a known browser must not raise an alert")
	}

	// A new phone: alert by notification and email.
	phone := &device{ua: uaIPhoneSafari, ip: "37.111.9.9", location: "Chattogram, Bangladesh"}
	f.login(t, f.svc, phone, "nadia@example.com")
	if countStr(f.notifs.titles(), title) != 1 || countStr(f.mail.subjects(), subject) != 1 {
		t.Fatalf("want one alert, got notifications %v mails %v", f.notifs.titles(), f.mail.subjects())
	}
	f.mail.mu.Lock()
	text := ""
	for i, subj := range f.mail.sent { // the welcome email arrives from its own goroutine
		if subj == subject {
			text = f.mail.text[i]
		}
	}
	f.mail.mu.Unlock()
	for _, want := range []string{"iPhone (Safari · iOS)", "Chattogram, Bangladesh", "37.111.9.9", "https://shop.example/settings/devices"} {
		if !strings.Contains(text, want) {
			t.Fatalf("email misses %q:\n%s", want, text)
		}
	}

	// The phone signs in again with its cookie: no second alert.
	f.login(t, f.svc, phone, "nadia@example.com")
	if countStr(f.notifs.titles(), title) != 1 {
		t.Fatal("second sign-in on the same phone must not alert again")
	}
}

func TestForgedDeviceCookieIsReplaced(t *testing.T) {
	f := newSessFixture(t, sessOpts{})
	d := &device{ua: uaMacChrome, cookie: "<script>"}
	_, p := f.register(t, d, "nadia@example.com")
	if p.DeviceID == "" || p.DeviceID == "<script>" || !validDeviceID(p.DeviceID) {
		t.Fatalf("an invalid cookie must be replaced by a fresh one, got %q", p.DeviceID)
	}
}
