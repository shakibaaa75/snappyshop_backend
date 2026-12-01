package service

// Devices & sessions.
//
// Every sign-in creates one models.Session whose ID is the refresh-token
// family ID, and every access token carries it in its "sid" claim. That makes
// the session the single switch for a device:
//
//   - revoking it cuts off the refresh chain AND any access token that has
//     not expired yet (AuthenticateAccess checks the session on every request);
//   - refreshing slides its expiry forward;
//   - "last active" is written at most once per activity interval.
//
// MongoDB is the source of truth. Redis (SessionCache) is only a speed-up
// shared by all API instances: it holds a tiny per-session state so the
// per-request check does not read MongoDB, and a throttle key so many
// instances write "last active" once between them. Every cache error falls
// back to MongoDB, so a Redis outage costs speed, never correctness.
//
// One known, deliberate limit: if the "revoked" cache write is lost (Redis
// flaked for exactly that call), another instance may keep trusting a cached
// "active" state for at most SessionConfig.CacheTTL. MongoDB already says
// revoked, so refresh and every cache miss still refuse the device.

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"html"
	"log/slog"
	"sort"
	"strings"
	"sync"
	"time"

	"shopbd/backend/internal/apperr"
	"shopbd/backend/internal/models"
	"shopbd/backend/internal/repository"
	"shopbd/backend/internal/useragent"
)

const (
	// sessionOpTimeout bounds the work done for one authenticated request
	// (session check + user lookup).
	sessionOpTimeout = 5 * time.Second

	defaultSessionActivityInterval = 5 * time.Minute
	defaultSessionCacheTTL         = 5 * time.Minute

	// sessionListLimit is how many session rows are read for the Devices page
	// and for the "have we seen this browser before" check. Revoked and
	// expired rows are included in the read, so keep it comfortably high.
	sessionListLimit = 200

	// sessionCacheLogEvery limits "Redis is unhappy" log lines.
	sessionCacheLogEvery = 30 * time.Second

	// touchMapLimit caps the in-process activity throttle used when there is
	// no shared cache.
	touchMapLimit = 10000
)

/* ---- contract with the cache (Redis in production) ---- */

// SessionState is what the per-request check needs to know about a session.
type SessionState struct {
	UserID    string
	ExpiresAt time.Time // meaningful for active states only
	Revoked   bool
}

// SessionCache is a shared, best-effort cache of session state. Implementations
// may lose any entry at any time; callers always have MongoDB to fall back on.
type SessionCache interface {
	// Get returns the cached state; ok is false on a miss.
	Get(ctx context.Context, sid string) (st SessionState, ok bool, err error)
	// Put stores the state for ttl.
	Put(ctx context.Context, sid string, st SessionState, ttl time.Duration) error
	// TryTouch reports whether the caller may write "last active" now: true for
	// exactly one caller per interval across all instances.
	TryTouch(ctx context.Context, sid string, interval time.Duration) (bool, error)
}

// SessionConfig tunes session tracking. Zero values pick the defaults.
type SessionConfig struct {
	// ActivityInterval is the minimum gap between "last active" writes
	// (default 5m).
	ActivityInterval time.Duration
	// CacheTTL is how long an active session state stays in the cache
	// (default 5m).
	CacheTTL time.Duration
	// DisableAlerts turns off the email + bell alert for sign-ins from a
	// browser the account has not used before.
	DisableAlerts bool
}

// SessionView is one row of the Devices page.
type SessionView struct {
	ID           string    `json:"id"`
	DeviceType   string    `json:"deviceType"`
	DeviceName   string    `json:"deviceName"`
	OS           string    `json:"os"`
	Browser      string    `json:"browser"`
	IP           string    `json:"ip"`
	Location     string    `json:"location"`
	CreatedAt    time.Time `json:"createdAt"`
	LastActiveAt time.Time `json:"lastActiveAt"`
	// Current marks the device making this request.
	Current bool `json:"current"`
	// ActiveNow is true while the device has been seen within about two
	// activity intervals (always true for the current device).
	ActiveNow bool `json:"activeNow"`
}

/* ---- runtime ---- */

// sessionRuntime is the session machinery of an AuthService. A nil
// *sessionRuntime means session tracking is off (unit tests that do not
// exercise it).
type sessionRuntime struct {
	repo  repository.SessionRepository
	cache SessionCache // nil = no Redis: every check reads MongoDB
	cfg   SessionConfig
	log   *slog.Logger

	// async runs background work (activity writes, sign-in alerts). Tests
	// replace it with a synchronous call.
	async func(fn func())

	mu           sync.Mutex
	lastTouch    map[string]time.Time // per-process throttle, used without a (working) cache
	lastCacheLog time.Time
}

// SetSessions turns on session tracking. cache may be nil (no Redis) and log
// may be nil (slog.Default). Without it, tokens are still issued with a
// session ID but nothing is stored or checked.
func (s *AuthService) SetSessions(repo repository.SessionRepository, cache SessionCache, cfg SessionConfig, log *slog.Logger) {
	if repo == nil {
		s.sess = nil
		return
	}
	if cfg.ActivityInterval <= 0 {
		cfg.ActivityInterval = defaultSessionActivityInterval
	}
	if cfg.CacheTTL <= 0 {
		cfg.CacheTTL = defaultSessionCacheTTL
	}
	if log == nil {
		log = slog.Default()
	}
	s.sess = &sessionRuntime{
		repo:      repo,
		cache:     cache,
		cfg:       cfg,
		log:       log,
		async:     runInBackground(log),
		lastTouch: map[string]time.Time{},
	}
}

// ActivityInterval is how often "last active" is written at most (0 when
// session tracking is off). The Devices page uses it to word "active now".
func (s *AuthService) ActivityInterval() time.Duration {
	if s.sess == nil {
		return 0
	}
	return s.sess.cfg.ActivityInterval
}

func runInBackground(log *slog.Logger) func(func()) {
	return func(fn func()) {
		go func() {
			defer func() {
				if r := recover(); r != nil {
					log.Error("session background task panicked", "panic", fmt.Sprint(r))
				}
			}()
			fn()
		}()
	}
}

// cacheProblem logs a cache failure, at most once per sessionCacheLogEvery,
// so an outage does not flood the log (the breaker already keeps it cheap).
func (r *sessionRuntime) cacheProblem(op string, err error) {
	r.mu.Lock()
	due := time.Since(r.lastCacheLog) >= sessionCacheLogEvery
	if due {
		r.lastCacheLog = time.Now()
	}
	r.mu.Unlock()
	if due {
		r.log.Warn("session cache unavailable, using MongoDB", "op", op, "error", err.Error())
	}
}

func (r *sessionRuntime) cachePut(ctx context.Context, sid string, st SessionState, ttl time.Duration) {
	if r.cache == nil || ttl <= 0 {
		return
	}
	if err := r.cache.Put(ctx, sid, st, ttl); err != nil {
		r.cacheProblem("put", err)
	}
}

// cacheActive caches an active state, never for longer than the session lives.
func (r *sessionRuntime) cacheActive(ctx context.Context, sid, userID string, expires, now time.Time) {
	ttl := r.cfg.CacheTTL
	if left := expires.Sub(now); left < ttl {
		ttl = left
	}
	r.cachePut(ctx, sid, SessionState{UserID: userID, ExpiresAt: expires}, ttl)
}

// shouldTouch reports whether this call may write "last active". With a
// working cache the decision is shared by all instances; otherwise each
// process throttles on its own.
func (r *sessionRuntime) shouldTouch(ctx context.Context, sid string, now time.Time) bool {
	if r.cache != nil {
		ok, err := r.cache.TryTouch(ctx, sid, r.cfg.ActivityInterval)
		if err == nil {
			return ok
		}
		r.cacheProblem("touch", err)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if last, seen := r.lastTouch[sid]; seen && now.Sub(last) < r.cfg.ActivityInterval {
		return false
	}
	if len(r.lastTouch) >= touchMapLimit {
		for id, at := range r.lastTouch {
			if now.Sub(at) >= r.cfg.ActivityInterval {
				delete(r.lastTouch, id)
			}
		}
	}
	r.lastTouch[sid] = now
	return true
}

// revokedTTL keeps a "revoked" cache entry longer than any "active" entry or
// access token that could still be around.
func (s *AuthService) revokedTTL() time.Duration {
	ttl := s.cfg.AccessTTL
	if s.sess != nil && s.sess.cfg.CacheTTL > ttl {
		ttl = s.sess.cfg.CacheTTL
	}
	return ttl + time.Minute
}

func sessionEnded() error {
	return apperr.Unauthenticated("Session expired")
}

/* ---- per-request check ---- */

// checkSession refuses an access token whose session was revoked, expired or
// never existed. It reads the shared cache first and MongoDB on a miss, an
// error, or a cached expiry that has passed (a refresh on another instance may
// have moved it).
func (s *AuthService) checkSession(ctx context.Context, sid, userID string) error {
	run := s.sess
	now := s.now()

	if run.cache != nil {
		st, ok, err := run.cache.Get(ctx, sid)
		switch {
		case err != nil:
			run.cacheProblem("get", err)
		case ok:
			if st.UserID != userID || st.Revoked {
				return sessionEnded()
			}
			if st.ExpiresAt.After(now) {
				return nil
			}
		}
	}

	rec, err := run.repo.FindByID(ctx, sid)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return sessionEnded()
		}
		return err
	}
	if rec.UserID != userID {
		return sessionEnded()
	}
	if !rec.Active(now) {
		if rec.RevokedAt != nil {
			// Make sure every instance learns it, even if the original
			// "revoked" write to the cache was lost.
			run.cachePut(ctx, sid, SessionState{UserID: rec.UserID, Revoked: true}, s.revokedTTL())
		}
		return sessionEnded()
	}
	run.cacheActive(ctx, sid, rec.UserID, rec.ExpiresAt, now)
	return nil
}

// touch records that the session was used, at most once per interval. The
// write happens in the background; a failure is only logged.
func (s *AuthService) touch(ctx context.Context, sid string) {
	run := s.sess
	now := s.now()
	if !run.shouldTouch(ctx, sid, now) {
		return
	}
	detached := context.WithoutCancel(ctx)
	run.async(func() {
		bg, cancel := context.WithTimeout(detached, sessionOpTimeout)
		defer cancel()
		if err := run.repo.Touch(bg, sid, now); err != nil {
			run.log.Warn("session activity write failed", "sessionId", sid, "error", err.Error())
		}
	})
}

/* ---- starting and refreshing ---- */

// startSession issues the tokens for a new sign-in and records the session
// (device, IP, approximate location). When the account has signed in before
// but never from this browser, it raises a new-device alert.
func (s *AuthService) startSession(ctx context.Context, u *models.User) (*TokenPair, error) {
	familyID := models.NewID()
	pair, err := s.issueTokens(ctx, u, familyID, models.NewID())
	if err != nil {
		return nil, err
	}
	run := s.sess
	if run == nil {
		return pair, nil
	}

	now := s.now()
	ci := ClientInfoFrom(ctx)
	hash, fresh := resolveDevice(ci.DeviceID)
	rec := newSessionRecord(familyID, u, ci, hash, now, pair.RefreshExpiresAt)

	// Decided before the new row exists, or every browser would look known.
	hadSessions, seen := false, false
	if !run.cfg.DisableAlerts && hash != "" {
		hadSessions, seen = s.knownDevice(ctx, u.ID, hash)
	}

	if err := run.repo.Create(ctx, rec); err != nil {
		// The tokens were never handed out; make sure they cannot be used.
		_ = s.tokens.RevokeFamily(context.WithoutCancel(ctx), familyID, now)
		return nil, err
	}
	run.cacheActive(ctx, familyID, u.ID, rec.ExpiresAt, now)

	pair.DeviceID = fresh
	if hadSessions && !seen {
		s.alertNewDevice(ctx, u, rec)
	}
	return pair, nil
}

// knownDevice reports whether the user has any earlier session at all and
// whether one of them came from the browser with this device hash. Revoked and
// expired sessions count: signing in again on the same browser is not new.
// Errors are not fatal; they just mean no alert.
func (s *AuthService) knownDevice(ctx context.Context, userID, hash string) (hadSessions, seen bool) {
	prior, err := s.sess.repo.ListByUser(ctx, userID, sessionListLimit)
	if err != nil {
		s.sess.log.Warn("could not check known devices", "userId", userID, "error", err.Error())
		return false, false
	}
	for i := range prior {
		if prior[i].DeviceIDHash == hash {
			seen = true
			break
		}
	}
	return len(prior) > 0, seen
}

// refreshSession runs before a refresh token is rotated. It refuses a revoked
// or expired session. A token family from before sessions existed has no row
// yet: one is created now (without an alert, it is an existing sign-in). It
// returns a device cookie value only when the browser needs a new one.
func (s *AuthService) refreshSession(ctx context.Context, tok *models.RefreshToken, u *models.User, now time.Time) (string, error) {
	run := s.sess
	ci := ClientInfoFrom(ctx)

	rec, err := run.repo.FindByID(ctx, tok.FamilyID)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return s.adoptFamily(ctx, tok, u, ci, now)
		}
		return "", err
	}
	if rec.UserID != tok.UserID || !rec.Active(now) {
		return "", sessionEnded()
	}
	return s.attachDevice(ctx, rec, ci), nil
}

// adoptFamily creates the session row for a refresh-token family issued
// before sessions existed.
func (s *AuthService) adoptFamily(ctx context.Context, tok *models.RefreshToken, u *models.User, ci ClientInfo, now time.Time) (string, error) {
	run := s.sess
	hash, fresh := resolveDevice(ci.DeviceID)
	rec := newSessionRecord(tok.FamilyID, u, ci, hash, now, now.Add(s.cfg.RefreshTTL))
	if err := run.repo.Create(ctx, rec); err != nil {
		// Two tabs refreshing the same old token at once: the other one won.
		again, ferr := run.repo.FindByID(ctx, tok.FamilyID)
		if ferr != nil || again.UserID != tok.UserID || !again.Active(now) {
			return "", err
		}
		return s.attachDevice(ctx, again, ci), nil
	}
	return fresh, nil
}

// attachDevice binds a device cookie to a session that has none (created
// before device cookies existed). It returns a cookie value only when the
// browser did not already have a valid one.
func (s *AuthService) attachDevice(ctx context.Context, rec *models.Session, ci ClientInfo) string {
	if rec.DeviceIDHash != "" {
		return ""
	}
	hash, fresh := resolveDevice(ci.DeviceID)
	if hash == "" {
		return ""
	}
	if err := s.sess.repo.SetDevice(ctx, rec.ID, hash); err != nil {
		// Do not give the browser a cookie that the session does not know.
		s.sess.log.Warn("could not attach device to session", "sessionId", rec.ID, "error", err.Error())
		return ""
	}
	return fresh
}

// afterRefresh runs once the new tokens exist: it slides the session's expiry
// to the new refresh token's and counts the refresh as activity. A failure is
// logged only; the tokens are already out. The cache is not touched here on
// purpose: a stale cached expiry is re-read from MongoDB once it has passed.
func (s *AuthService) afterRefresh(ctx context.Context, sid, userID string, pair *TokenPair, now time.Time) {
	run := s.sess
	if err := run.repo.Extend(ctx, sid, pair.RefreshExpiresAt, now); err != nil {
		run.log.Warn("session extend failed", "sessionId", sid, "userId", userID, "error", err.Error())
	}
}

/* ---- ending sessions ---- */

// endSession revokes one session and tells the shared cache. It reports
// whether a session was actually ended (false: unknown, already ended, or
// owned by someone else).
func (s *AuthService) endSession(ctx context.Context, sid, userID, reason string) (bool, error) {
	run := s.sess
	if run == nil {
		return false, nil
	}
	ok, err := run.repo.Revoke(ctx, sid, userID, s.now(), reason)
	if err != nil {
		return false, err
	}
	if ok {
		// Only after MongoDB confirmed it, and only for the owner: a failed or
		// foreign attempt must never mark someone's session revoked.
		run.cachePut(context.WithoutCancel(ctx), sid, SessionState{UserID: userID, Revoked: true}, s.revokedTTL())
	}
	return ok, nil
}

// revokeAll ends every active session of userID except exceptID ("" = all),
// ends their refresh-token families and returns the session IDs it ended.
func (s *AuthService) revokeAll(ctx context.Context, userID, exceptID, reason string) ([]string, error) {
	run := s.sess
	now := s.now()
	ids, err := run.repo.RevokeAllForUser(ctx, userID, exceptID, now, reason)
	if err != nil {
		return nil, err
	}
	detached := context.WithoutCancel(ctx)
	for _, id := range ids {
		run.cachePut(detached, id, SessionState{UserID: userID, Revoked: true}, s.revokedTTL())
		if err := s.tokens.RevokeFamily(detached, id, now); err != nil {
			// The session is already revoked, so these tokens cannot refresh.
			run.log.Warn("revoking refresh tokens of ended session failed", "sessionId", id, "error", err.Error())
		}
	}
	return ids, nil
}

// RevokeSession signs one of the user's devices out ("Sign out" on the
// Devices page). It is a 404 for an unknown, foreign or already ended session,
// so IDs of other accounts cannot be probed.
func (s *AuthService) RevokeSession(ctx context.Context, userID, sessionID string) error {
	if s.sess == nil || sessionID == "" {
		return apperr.NotFound()
	}
	ok, err := s.endSession(ctx, sessionID, userID, models.SessionRevokedByUser)
	if err != nil {
		return err
	}
	if !ok {
		return apperr.NotFound()
	}
	if err := s.tokens.RevokeFamily(context.WithoutCancel(ctx), sessionID, s.now()); err != nil {
		s.sess.log.Warn("revoking refresh tokens of ended session failed", "sessionId", sessionID, "error", err.Error())
	}
	return nil
}

// RevokeOtherSessions signs the user out of every device except currentID and
// returns how many sessions it ended.
func (s *AuthService) RevokeOtherSessions(ctx context.Context, userID, currentID string) (int, error) {
	if s.sess == nil {
		return 0, nil
	}
	ids, err := s.revokeAll(ctx, userID, currentID, models.SessionRevokedOthers)
	if err != nil {
		return 0, err
	}
	return len(ids), nil
}

// RevokeAllSessions signs userID out everywhere (admin suspend / ban / force
// logout). It also revokes refresh tokens that belong to no session row.
func (s *AuthService) RevokeAllSessions(ctx context.Context, userID, reason string) error {
	var errs []error
	if s.sess != nil {
		if _, err := s.revokeAll(ctx, userID, "", reason); err != nil {
			errs = append(errs, err)
		}
	}
	if err := s.tokens.RevokeAllForUser(ctx, userID, s.now()); err != nil {
		errs = append(errs, err)
	}
	return errors.Join(errs...)
}

// ListSessions returns the user's signed-in devices: the current one first,
// then the rest by most recent activity. Ended and expired sessions are left
// out.
func (s *AuthService) ListSessions(ctx context.Context, userID, currentID string) ([]SessionView, error) {
	if s.sess == nil {
		return []SessionView{}, nil
	}
	rows, err := s.sess.repo.ListByUser(ctx, userID, sessionListLimit)
	if err != nil {
		return nil, err
	}
	now := s.now()
	window := 2 * s.sess.cfg.ActivityInterval

	out := make([]SessionView, 0, len(rows))
	for i := range rows {
		r := &rows[i]
		if !r.Active(now) {
			continue
		}
		v := SessionView{
			ID: r.ID, DeviceType: r.DeviceType, DeviceName: r.DeviceName, OS: r.OS, Browser: r.Browser,
			IP: r.IP, Location: locationOrUnavailable(r.Location), CreatedAt: r.CreatedAt, LastActiveAt: r.LastActiveAt,
		}
		if currentID != "" && r.ID == currentID {
			// The caller is using this device right now; the stored value
			// lags by up to one activity interval.
			v.Current, v.ActiveNow, v.LastActiveAt = true, true, now
		} else {
			v.ActiveNow = now.Sub(r.LastActiveAt) <= window
		}
		out = append(out, v)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Current != out[j].Current {
			return out[i].Current
		}
		return out[i].LastActiveAt.After(out[j].LastActiveAt)
	})
	return out, nil
}

/* ---- device cookie ---- */

// validDeviceID reports whether v looks like a device cookie we issued:
// 32 lowercase hex characters. Anything else is replaced, never stored.
func validDeviceID(v string) bool {
	if len(v) != 32 {
		return false
	}
	for i := 0; i < len(v); i++ {
		c := v[i]
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}

func newDeviceID() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// resolveDevice turns the browser's device cookie into the hash stored on the
// session. When the cookie is missing or invalid it makes a new one and
// returns it as fresh, so the handler can set it. Both are "" only if the
// system random source failed; the session is then simply not tied to a device.
func resolveDevice(raw string) (hash, fresh string) {
	if validDeviceID(raw) {
		return hashToken(raw), ""
	}
	id, err := newDeviceID()
	if err != nil {
		return "", ""
	}
	return hashToken(id), id
}

func locationOrUnavailable(v string) string {
	if strings.TrimSpace(v) == "" {
		return LocationUnavailable
	}
	return v
}

func clipText(v string, n int) string {
	if len(v) > n {
		v = v[:n]
	}
	return strings.ToValidUTF8(v, "")
}

func newSessionRecord(id string, u *models.User, ci ClientInfo, deviceHash string, now, expires time.Time) *models.Session {
	info := useragent.Parse(ci.UserAgent, ci.Hints)
	return &models.Session{
		ID:                id,
		UserID:            u.ID,
		CredentialVersion: u.CredentialVersion,
		DeviceIDHash:      deviceHash,
		DeviceType:        info.DeviceType,
		DeviceName:        info.DeviceName,
		OS:                info.OS,
		Browser:           info.Browser,
		UserAgent:         clipText(ci.UserAgent, 512),
		IP:                clipText(ci.IP, 64),
		Location:          clipText(ci.Location, 120),
		CreatedAt:         now,
		LastActiveAt:      now,
		ExpiresAt:         expires,
	}
}

/* ---- new-device alert ---- */

// deviceLabel renders "iPhone (Safari · iOS)".
func deviceLabel(name, browser, os string) string {
	if name == "" {
		name = "Unknown device"
	}
	var parts []string
	if browser != "" {
		parts = append(parts, browser)
	}
	if os != "" {
		parts = append(parts, os)
	}
	if len(parts) == 0 {
		return name
	}
	return name + " (" + strings.Join(parts, " · ") + ")"
}

func sessionFirstName(full string) string {
	f := strings.Fields(full)
	if len(f) == 0 {
		return ""
	}
	if r := []rune(f[0]); len(r) > 40 {
		return string(r[:40])
	}
	return f[0]
}

// alertNewDevice tells the account owner (bell notification + email) that a
// browser it has not used before just signed in. It runs in the background and
// can never fail the sign-in.
func (s *AuthService) alertNewDevice(ctx context.Context, u *models.User, rec *models.Session) {
	run := s.sess
	if s.notifs == nil && (s.mail == nil || u.Email == "") {
		return
	}
	deviceDesc := deviceLabel(rec.DeviceName, rec.Browser, rec.OS)
	first := sessionFirstName(u.Name)
	devicesURL := ""
	if s.siteURL != "" {
		devicesURL = s.siteURL + "/settings/devices"
	}
	userID, to := u.ID, u.Email
	detached := context.WithoutCancel(ctx)

	run.async(func() {
		if s.notifs != nil {
			body := "A new device signed in to your account: " + deviceDesc
			if rec.Location != "" {
				body += ", " + rec.Location
			}
			body += ". If this was you, no action is needed. If not, sign out of it from Settings > Devices and change your password."
			bg, cancel := context.WithTimeout(detached, 5*time.Second)
			err := s.notifs.Create(bg, &models.Notification{
				ID: models.NewID(), Title: "New sign-in to your account", Body: body,
				Level: models.NotificationWarning, Audience: models.NotificationAudienceSelected,
				RecipientIDs: []string{userID}, CreatedBy: systemSender, CreatedAt: rec.CreatedAt,
			})
			cancel()
			if err != nil {
				run.log.Warn("new-device notification failed", "userId", userID, "error", err.Error())
			}
		}
		if s.mail != nil && to != "" {
			subject, htmlBody, textBody := newDeviceEmail(first, deviceDesc, rec.Location, rec.IP, rec.CreatedAt, devicesURL)
			bg, cancel := context.WithTimeout(detached, 30*time.Second)
			err := s.mail.Send(bg, to, subject, htmlBody, textBody)
			cancel()
			if err != nil {
				run.log.Warn("new-device email failed", "userId", userID, "error", err.Error())
			}
		}
	})
}

// newDeviceEmail builds the new sign-in message (HTML + plain text).
func newDeviceEmail(first, deviceDesc, location, ip string, at time.Time, devicesURL string) (subject, htmlBody, textBody string) {
	subject = "New sign-in to your Snapyshops account"
	hello := "Hi there,"
	if first != "" {
		hello = "Hi " + first + ","
	}
	when := at.UTC().Format("2 Jan 2006, 15:04 MST")
	intro := "We noticed a sign-in to your Snapyshops account from a device we have not seen before."
	advice := "If this was you, no action is needed. If it was not you, sign out of that device and change your password right away."

	var tb strings.Builder
	tb.WriteString(hello + "\r\n\r\n" + intro + "\r\n\r\n")
	tb.WriteString("Device: " + deviceDesc + "\r\n")
	if location != "" {
		tb.WriteString("Location: " + location + "\r\n")
	}
	if ip != "" {
		tb.WriteString("IP address: " + ip + "\r\n")
	}
	tb.WriteString("Time: " + when + "\r\n\r\n" + advice)
	if devicesURL != "" {
		tb.WriteString("\r\n\r\nReview your devices: " + devicesURL)
	}
	tb.WriteString("\r\n\r\n— Snapyshops")

	row := func(label, value string) string {
		return fmt.Sprintf(`<tr><td style="padding:4px 16px 4px 0;color:#8a94a6">%s</td><td style="padding:4px 0">%s</td></tr>`,
			html.EscapeString(label), html.EscapeString(value))
	}
	rows := row("Device", deviceDesc)
	if location != "" {
		rows += row("Location", location)
	}
	if ip != "" {
		rows += row("IP address", ip)
	}
	rows += row("Time", when)

	btn := ""
	if devicesURL != "" {
		btn = fmt.Sprintf(`<p style="margin:24px 0 0"><a href="%s" style="display:inline-block;background:#0C68F6;color:#ffffff;text-decoration:none;font-size:14px;font-weight:bold;padding:12px 22px;border-radius:999px">Review your devices</a></p>`,
			html.EscapeString(devicesURL))
	}
	htmlBody = fmt.Sprintf(`<div style="font-family:Arial,Helvetica,sans-serif;max-width:480px;margin:0 auto;padding:24px;color:#17233a">
<h1 style="font-size:22px;margin:0 0 12px">New sign-in to your account</h1>
<p style="font-size:15px;line-height:1.6;margin:0 0 12px">%s</p>
<p style="font-size:15px;line-height:1.6;margin:0 0 12px">%s</p>
<table style="font-size:14px;line-height:1.5;border-collapse:collapse;margin:0 0 12px">%s</table>
<p style="font-size:15px;line-height:1.6;margin:0">%s</p>%s
<p style="font-size:12px;color:#8a94a6;margin:28px 0 0">You are receiving this email because security alerts are on for your Snapyshops account. Please do not reply to this message.</p>
</div>`, html.EscapeString(hello), html.EscapeString(intro), rows, html.EscapeString(advice), btn)
	return subject, htmlBody, tb.String()
}
