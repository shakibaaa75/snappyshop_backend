package router

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"shopbd/backend/internal/config"
	"shopbd/backend/internal/password"
	"shopbd/backend/internal/repository/memrepo"
	"shopbd/backend/internal/service"
)

// newSessionServer starts the real router with session tracking on (no
// Redis: every check reads the in-memory store) and a controllable clock.
func newSessionServer(t *testing.T, setup ...func(*service.AuthService)) (baseURL string, clock *time.Time) {
	t.Helper()
	users, tokens, sessions := memrepo.NewUsers(), memrepo.NewTokens(), memrepo.NewSessions()
	cfg := &config.Config{
		Env: "test", JWTSecret: []byte(strings.Repeat("k", 40)),
		AccessTTL: 15 * time.Minute, RefreshTTL: 24 * time.Hour,
		CORSOrigins: []string{frontendOrigin},
	}
	hasher := password.New(password.Params{Memory: 8, Time: 1, Threads: 1, KeyLen: 32, SaltLen: 16})
	svc, err := service.NewAuthService(users, tokens, hasher,
		service.AuthConfig{JWTSecret: cfg.JWTSecret, AccessTTL: cfg.AccessTTL, RefreshTTL: cfg.RefreshTTL})
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	clock = &now
	svc.WithClock(func() time.Time { return *clock })
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	svc.SetSessions(sessions, nil, service.SessionConfig{}, log)
	for _, fn := range setup {
		fn(svc)
	}
	limits := &Limits{
		Register: LimitSpec{Every: time.Millisecond, Burst: 1000}, Login: LimitSpec{Every: time.Millisecond, Burst: 1000},
		LoginEmail: LimitSpec{Every: time.Millisecond, Burst: 1000}, Refresh: LimitSpec{Every: time.Millisecond, Burst: 1000},
	}
	reset := service.NewPasswordResetService(users, memrepo.NewPasswordResets(), hasher, nil, cfg.JWTSecret)
	srv := httptest.NewServer(New(Deps{PasswordReset: reset, Config: cfg, Log: log, Auth: svc, Limits: limits}))
	t.Cleanup(srv.Close)
	return srv.URL, clock
}

// browser is one device with its own cookie jar and User-Agent.
type browser struct {
	t    *testing.T
	base string
	ua   string
	jar  *cookiejar.Jar
	c    *http.Client
}

func newBrowser(t *testing.T, base, ua string) *browser {
	jar, _ := cookiejar.New(nil)
	return &browser{t: t, base: base, ua: ua, jar: jar, c: &http.Client{Jar: jar}}
}

func (b *browser) call(method, path string, body any) (int, []byte) {
	b.t.Helper()
	var rd io.Reader
	if body != nil {
		j, _ := json.Marshal(body)
		rd = strings.NewReader(string(j))
	}
	req, _ := http.NewRequest(method, b.base+path, rd)
	req.Header.Set("User-Agent", b.ua)
	req.Header.Set("Origin", frontendOrigin)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if method != http.MethodGet {
		req.Header.Set("X-Requested-With", "fetch")
	}
	res, err := b.c.Do(req)
	if err != nil {
		b.t.Fatal(err)
	}
	defer res.Body.Close()
	out, _ := io.ReadAll(res.Body)
	return res.StatusCode, out
}

func (b *browser) cookie(name, path string) *http.Cookie {
	u, _ := url.Parse(b.base + path)
	for _, c := range b.jar.Cookies(u) {
		if c.Name == name {
			return c
		}
	}
	return nil
}

type sessionRow struct {
	ID         string `json:"id"`
	DeviceType string `json:"deviceType"`
	DeviceName string `json:"deviceName"`
	OS         string `json:"os"`
	Browser    string `json:"browser"`
	Current    bool   `json:"current"`
	ActiveNow  bool   `json:"activeNow"`
}

func (b *browser) sessions() []sessionRow {
	b.t.Helper()
	code, body := b.call("GET", "/api/v1/auth/sessions", nil)
	if code != 200 {
		b.t.Fatalf("GET /auth/sessions = %d %s", code, body)
	}
	var out struct {
		Sessions []sessionRow `json:"sessions"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		b.t.Fatal(err)
	}
	return out.Sessions
}

func (b *browser) wantStatus(method, path string, body any, want int) []byte {
	b.t.Helper()
	code, out := b.call(method, path, body)
	if code != want {
		b.t.Fatalf("%s %s = %d (want %d): %s", method, path, code, want, out)
	}
	return out
}

const (
	e2eMac    = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0.0.0 Safari/537.36"
	e2eIPhone = "Mozilla/5.0 (iPhone; CPU iPhone OS 17_4 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.4 Mobile/15E148 Safari/604.1"
	e2eWin    = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0.0.0 Safari/537.36"
)

func TestDevicesAndSessionsEndToEnd(t *testing.T) {
	base, _ := newSessionServer(t)
	mac, iphone, windows := newBrowser(t, base, e2eMac), newBrowser(t, base, e2eIPhone), newBrowser(t, base, e2eWin)

	mac.wantStatus("POST", "/api/v1/auth/register", map[string]string{
		"name": "Nadia", "email": "nadia@example.com", "password": "password1", "confirmPassword": "password1", "role": "BUYER",
	}, http.StatusCreated)
	login := map[string]string{"email": "nadia@example.com", "password": "password1"}
	iphone.wantStatus("POST", "/api/v1/auth/login", login, 200)
	windows.wantStatus("POST", "/api/v1/auth/login", login, 200)

	// The device cookie is set once, scoped to the API (user and admin
	// sign-in both live under it), never sent to site pages.
	dc := mac.cookie("device_id", "/api/v1/auth")
	if dc == nil || len(dc.Value) != 32 {
		t.Fatalf("device cookie missing: %+v", dc)
	}
	if mac.cookie("device_id", "/api/v1/admin/auth") == nil {
		t.Fatal("device cookie must reach the admin sign-in route")
	}
	if mac.cookie("device_id", "/") != nil {
		t.Fatal("device cookie must not be sent to site pages")
	}
	mac.wantStatus("POST", "/api/v1/auth/login", login, 200) // second session on the Mac
	if again := mac.cookie("device_id", "/api/v1/auth"); again == nil || again.Value != dc.Value {
		t.Fatal("a browser keeps its device cookie across sign-ins")
	}

	list := mac.sessions()
	if len(list) != 4 {
		t.Fatalf("want 4 sessions (2 on the Mac), got %d: %+v", len(list), list)
	}
	if !list[0].Current || list[0].DeviceName != "Mac" || list[0].Browser != "Chrome" || list[0].OS != "macOS" {
		t.Fatalf("current device first: %+v", list[0])
	}
	byName := map[string]sessionRow{}
	for _, s := range list[1:] {
		byName[s.DeviceName] = s
		if s.Current {
			t.Fatalf("only one current session: %+v", s)
		}
	}
	phone, win := byName["iPhone"], byName["Windows PC"]
	if phone.ID == "" || phone.Browser != "Safari" || phone.DeviceType != "mobile" || win.ID == "" {
		t.Fatalf("rows: %+v", byName)
	}

	// Sign the iPhone out from the Mac: its unexpired access token stops working.
	iphone.wantStatus("GET", "/api/v1/auth/me", nil, 200)
	mac.wantStatus("DELETE", "/api/v1/auth/sessions/"+phone.ID, nil, http.StatusNoContent)
	iphone.wantStatus("GET", "/api/v1/auth/me", nil, http.StatusUnauthorized)
	iphone.wantStatus("POST", "/api/v1/auth/refresh", nil, http.StatusUnauthorized)
	windows.wantStatus("GET", "/api/v1/auth/me", nil, 200)

	// Another account cannot see or end Nadia's sessions.
	other := newBrowser(t, base, e2eWin)
	other.wantStatus("POST", "/api/v1/auth/register", map[string]string{
		"name": "Rafi", "email": "rafi@example.com", "password": "password1", "confirmPassword": "password1", "role": "BUYER",
	}, http.StatusCreated)
	other.wantStatus("DELETE", "/api/v1/auth/sessions/"+win.ID, nil, http.StatusNotFound)
	if got := other.sessions(); len(got) != 1 {
		t.Fatalf("rafi sees only his own session: %+v", got)
	}
	windows.wantStatus("GET", "/api/v1/auth/me", nil, 200)

	// Sign out of all other devices.
	out := mac.wantStatus("POST", "/api/v1/auth/sessions/revoke-others", nil, 200)
	if !strings.Contains(string(out), `"revoked":2`) { // Windows + the Mac's older session
		t.Fatalf("revoke-others: %s", out)
	}
	windows.wantStatus("GET", "/api/v1/auth/me", nil, http.StatusUnauthorized)
	mac.wantStatus("GET", "/api/v1/auth/me", nil, 200)
	mac.wantStatus("POST", "/api/v1/auth/refresh", nil, 200)
	if got := mac.sessions(); len(got) != 1 || !got[0].Current {
		t.Fatalf("only the current device remains: %+v", got)
	}

	// Endpoints need a signed-in user and the CSRF header.
	anon := newBrowser(t, base, e2eMac)
	anon.wantStatus("GET", "/api/v1/auth/sessions", nil, http.StatusUnauthorized)

	// Signing out the current device from the list clears its cookies.
	current := mac.sessions()[0].ID
	mac.wantStatus("DELETE", "/api/v1/auth/sessions/"+current, nil, http.StatusNoContent)
	if mac.cookie("session_token", "/") != nil {
		t.Fatal("signing out this device must clear its session cookie")
	}
	mac.wantStatus("GET", "/api/v1/auth/me", nil, http.StatusUnauthorized)
}

func TestSessionExpiryEndToEnd(t *testing.T) {
	base, clock := newSessionServer(t)
	mac := newBrowser(t, base, e2eMac)
	mac.wantStatus("POST", "/api/v1/auth/register", map[string]string{
		"name": "Nadia", "email": "nadia@example.com", "password": "password1", "confirmPassword": "password1", "role": "BUYER",
	}, http.StatusCreated)
	*clock = clock.Add(23 * time.Hour)
	mac.wantStatus("POST", "/api/v1/auth/refresh", nil, 200) // slides the session forward
	*clock = clock.Add(23 * time.Hour)
	mac.wantStatus("POST", "/api/v1/auth/refresh", nil, 200)
	*clock = clock.Add(25 * time.Hour) // idle longer than the refresh lifetime
	mac.wantStatus("POST", "/api/v1/auth/refresh", nil, http.StatusUnauthorized)
}
