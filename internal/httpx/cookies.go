package httpx

import (
	"net/http"
	"time"
)

const (
	// SessionCookie holds the short-lived access JWT. The name matches the
	// cookie the existing Next.js api-client.ts already reads.
	SessionCookie = "session_token"
	// RefreshCookie holds the opaque rotating refresh token.
	RefreshCookie = "refresh_token"
	// AdminGateCookie is set only after Super Admin env login + email OTP.
	// Required for /api/v1/admin/* when ADMIN_EMAIL is configured.
	AdminGateCookie = "admin_gate"

	// APIPrefix is the base path of the API; the refresh cookie is scoped to
	// the auth routes below it.
	APIPrefix         = "/api/v1"
	RefreshCookiePath = APIPrefix + "/auth"
)

// CookieSettings controls cookie attributes.
type CookieSettings struct {
	Secure bool
	Domain string
}

func (c CookieSettings) base(name, value, path string) *http.Cookie {
	return &http.Cookie{
		Name:     name,
		Value:    value,
		Path:     path,
		Domain:   c.Domain,
		HttpOnly: true,
		Secure:   c.Secure,
		SameSite: http.SameSiteLaxMode,
	}
}

// SetSession sets the access-token cookie.
func (c CookieSettings) SetSession(w http.ResponseWriter, token string, ttl time.Duration) {
	ck := c.base(SessionCookie, token, "/")
	ck.MaxAge = int(ttl.Seconds())
	http.SetCookie(w, ck)
}

// SetRefresh sets the refresh-token cookie, scoped to the auth routes.
func (c CookieSettings) SetRefresh(w http.ResponseWriter, token string, ttl time.Duration) {
	ck := c.base(RefreshCookie, token, RefreshCookiePath)
	ck.MaxAge = int(ttl.Seconds())
	http.SetCookie(w, ck)
}

// DeviceCookie is a random first-party ID that lets the API recognise a
// browser that signed in before (for new-device sign-in alerts). It carries
// no information about the device and is not an authentication credential,
// so signing out does not remove it.
const DeviceCookie = "device_id"

// DeviceCookieMaxAge is the longest lifetime browsers accept (400 days).
const DeviceCookieMaxAge = 400 * 24 * time.Hour

// SetDevice sets the device cookie, scoped to the API (sign-in happens under
// both /api/v1/auth and /api/v1/admin/auth). Site pages never receive it.
func (c CookieSettings) SetDevice(w http.ResponseWriter, id string) {
	ck := c.base(DeviceCookie, id, APIPrefix)
	ck.MaxAge = int(DeviceCookieMaxAge.Seconds())
	http.SetCookie(w, ck)
}

// SetAdminGate marks that Super Admin 2FA completed successfully.
func (c CookieSettings) SetAdminGate(w http.ResponseWriter, token string, ttl time.Duration) {
	ck := c.base(AdminGateCookie, token, "/")
	ck.MaxAge = int(ttl.Seconds())
	http.SetCookie(w, ck)
}

// ClearAdminGate removes the Super Admin gate cookie.
func (c CookieSettings) ClearAdminGate(w http.ResponseWriter) {
	ck := c.base(AdminGateCookie, "", "/")
	ck.MaxAge = -1
	ck.Expires = time.Unix(0, 0)
	http.SetCookie(w, ck)
}

// Clear removes both authentication cookies.
func (c CookieSettings) Clear(w http.ResponseWriter) {
	for _, ck := range []*http.Cookie{
		c.base(SessionCookie, "", "/"),
		c.base(RefreshCookie, "", RefreshCookiePath),
		c.base(AdminGateCookie, "", "/"),
	} {
		ck.MaxAge = -1
		ck.Expires = time.Unix(0, 0)
		http.SetCookie(w, ck)
	}
}
