package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"shopbd/backend/internal/service"
)

func captureClient(trustProxy bool, req *http.Request) service.ClientInfo {
	var got service.ClientInfo
	policy := NewProxyPolicy(ProxyConfig{Enabled: trustProxy})
	ClientContext(policy)(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		got = service.ClientInfoFrom(r.Context())
	})).ServeHTTP(httptest.NewRecorder(), req)
	return got
}

func TestClientContextCollectsRequestDetails(t *testing.T) {
	req := httptest.NewRequest("POST", "/api/v1/auth/login", nil)
	req.RemoteAddr = "127.0.0.1:5555" // Nginx / Caddy on the same host
	req.Header.Set("User-Agent", "Mozilla/5.0 (Macintosh) Chrome/124.0.0.0 Safari/537.36")
	req.Header.Set("Sec-CH-UA-Platform", `"macOS"`)
	req.Header.Set("Sec-CH-UA-Mobile", "?0")
	// Cloudflare -> Nginx: Cloudflare put the visitor in XFF and Nginx
	// appended the Cloudflare edge address it talked to.
	req.Header.Set("X-Forwarded-For", "103.10.1.5, 172.68.1.1")
	req.Header.Set("CF-Connecting-IP", "103.10.1.5")
	req.Header.Set("CF-IPCity", "Dhaka")
	req.Header.Set("CF-IPCountry", "BD")
	req.AddCookie(&http.Cookie{Name: "device_id", Value: "abc"})

	got := captureClient(true, req)
	if got.UserAgent == "" || got.Hints.Platform != `"macOS"` || got.Hints.Mobile != "?0" || got.DeviceID != "abc" {
		t.Fatalf("client info: %+v", got)
	}
	if got.IP != "103.10.1.5" || got.Location != "Dhaka, Bangladesh" {
		t.Fatalf("behind Cloudflare and a trusted proxy: ip %q location %q", got.IP, got.Location)
	}

	// Without a trusted proxy, forwarded and geo headers are attacker-controlled.
	got = captureClient(false, req)
	if got.IP != "127.0.0.1" || got.Location != "" {
		t.Fatalf("untrusted proxy headers must be ignored: ip %q location %q", got.IP, got.Location)
	}

	// A proxy that is not Cloudflare cannot vouch for CF-* headers.
	plain := httptest.NewRequest("POST", "/api/v1/auth/login", nil)
	plain.RemoteAddr = "10.0.0.9:5555"
	plain.Header.Set("X-Forwarded-For", "103.10.1.5")
	plain.Header.Set("CF-IPCity", "Mumbai")
	plain.Header.Set("CF-IPCountry", "IN")
	got = captureClient(true, plain)
	if got.IP != "103.10.1.5" || got.Location != "" {
		t.Fatalf("CF-* without a Cloudflare hop must be ignored: ip %q location %q", got.IP, got.Location)
	}
}

func TestApproxLocation(t *testing.T) {
	cases := []struct {
		name string
		h    map[string]string
		want string
	}{
		{"cloudflare", map[string]string{"CF-IPCity": "Chattogram", "CF-IPCountry": "BD"}, "Chattogram, Bangladesh"},
		{"vercel url-encoded", map[string]string{"X-Vercel-IP-City": "S%C3%A3o%20Paulo", "X-Vercel-IP-Country": "BR"}, "São Paulo, Brazil"},
		{"cloudfront country only", map[string]string{"CloudFront-Viewer-Country": "sg"}, "Singapore"},
		{"region when city is missing", map[string]string{"CF-Region": "Dhaka Division", "CF-IPCountry": "BD"}, "Dhaka Division, Bangladesh"},
		{"country when city and region are missing", map[string]string{"CF-IPCountry": "IN"}, "India"},
		{"unknown code is not shown", map[string]string{"CF-IPCountry": "ZZ"}, ""},
		{"cloudflare unknown (XX)", map[string]string{"CF-IPCountry": "XX"}, ""},
		{"cloudflare tor (T1)", map[string]string{"CF-IPCountry": "T1"}, ""},
		{"city without a country is not enough", map[string]string{"CF-IPCity": "Dhaka"}, ""},
		{"markup rejected", map[string]string{"CF-IPCity": "<b>x</b>", "CF-IPCountry": "BD"}, "Bangladesh"},
		// One provider only: Cloudflare's country wins and Vercel's city is
		// never attached to it.
		{"no mixing of providers", map[string]string{"CF-IPCountry": "BD", "X-Vercel-IP-City": "Mumbai", "X-Vercel-IP-Country": "IN"}, "Bangladesh"},
		{"falls to the next provider only when the first has no country", map[string]string{"CF-IPCity": "Mumbai", "CF-IPCountry": "XX", "X-Vercel-IP-City": "Delhi", "X-Vercel-IP-Country": "IN"}, "Delhi, India"},
		{"vercel region codes are not shown", map[string]string{"X-Vercel-IP-Country": "US", "X-Vercel-IP-Country-Region": "CA"}, "United States"},
		{"nothing", nil, ""},
	}
	for _, c := range cases {
		h := http.Header{}
		for k, v := range c.h {
			h.Set(k, v)
		}
		if got := ApproxLocation(h); got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}
