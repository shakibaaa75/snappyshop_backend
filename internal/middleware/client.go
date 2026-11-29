package middleware

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"unicode"

	"shopbd/backend/internal/httpx"
	"shopbd/backend/internal/service"
	"shopbd/backend/internal/useragent"
)

// ClientContext stores a description of the client (User-Agent, the client
// hints browsers send by default, IP, approximate location and the device
// cookie) in the request context, for session records.
//
// Nothing extra is requested from the browser: no Accept-CH, no fingerprint,
// no GPS. The IP and location come from ProxyPolicy.Resolve (proxy_trust.go),
// which believes forwarding and geo headers only from a trusted source: the
// HMAC-signed header from our own Next.js server, or a proxy inside
// TRUSTED_PROXY_CIDRS. City, region and country always come from one provider;
// the CDN data centre and the server's own region are never used.
func ClientContext(p *ProxyPolicy) func(http.Handler) http.Handler {
	if p == nil {
		p = NewProxyPolicy(ProxyConfig{})
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			view := p.Resolve(r)
			p.logResolved(r, view)
			ci := service.ClientInfo{
				UserAgent: r.Header.Get("User-Agent"),
				IP:        view.IP,
				// "" when nothing trustworthy is known; the Devices & sessions
				// list shows service.LocationUnavailable for that.
				Location: view.Geo.Display(),
				Hints: useragent.Hints{
					Brands:   r.Header.Get("Sec-CH-UA"),
					Mobile:   r.Header.Get("Sec-CH-UA-Mobile"),
					Platform: r.Header.Get("Sec-CH-UA-Platform"),
				},
			}
			if c, err := r.Cookie(httpx.DeviceCookie); err == nil {
				ci.DeviceID = c.Value
			}
			ctx := context.WithValue(r.Context(), viewKey{}, view)
			next.ServeHTTP(w, r.WithContext(service.WithClientInfo(ctx, ci)))
		})
	}
}

// cleanPlace decodes (Vercel URL-encodes city names) and rejects anything
// that does not look like a place name.
func cleanPlace(v string) string {
	if v == "" || len(v) > 120 {
		return ""
	}
	if d, err := url.QueryUnescape(v); err == nil {
		v = d
	}
	v = strings.TrimSpace(v)
	if len([]rune(v)) > 60 {
		return ""
	}
	for _, r := range v {
		if !(unicode.IsLetter(r) || unicode.IsMark(r) || r == ' ' || r == '-' || r == '\'' || r == '.' || r == '(' || r == ')') {
			return ""
		}
	}
	return v
}
