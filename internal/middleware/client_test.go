package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"shopbd/backend/internal/service"
)

func captureClient(trustProxy bool, req *http.Request) service.ClientInfo {
	var got service.ClientInfo
	ClientContext(trustProxy)(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		got = service.ClientInfoFrom(r.Context())
	})).ServeHTTP(httptest.NewRecorder(), req)
	return got
}

func TestClientContextCollectsRequestDetails(t *testing.T) {
	req := httptest.NewRequest("POST", "/api/v1/auth/login", nil)
	req.RemoteAddr = "10.0.0.9:5555"
	req.Header.Set("User-Agent", "Mozilla/5.0 (Macintosh) Chrome/124.0.0.0 Safari/537.36")
	req.Header.Set("Sec-CH-UA-Platform", `"macOS"`)
	req.Header.Set("Sec-CH-UA-Mobile", "?0")
	req.Header.Set("X-Forwarded-For", "103.10.1.5") // appended by the trusted proxy
	req.Header.Set("CF-IPCity", "Dhaka")
	req.Header.Set("CF-IPCountry", "BD")
	req.AddCookie(&http.Cookie{Name: "device_id", Value: "abc"})

	got := captureClient(true, req)
	if got.UserAgent == "" || got.Hints.Platform != `"macOS"` || got.Hints.Mobile != "?0" || got.DeviceID != "abc" {
		t.Fatalf("client info: %+v", got)
	}
	if got.IP != "103.10.1.5" || got.Location != "Dhaka, Bangladesh" {
		t.Fatalf("behind a trusted proxy: ip %q location %q", got.IP, got.Location)
	}

	// Without a trusted proxy, forwarded and geo headers are attacker-controlled.
	got = captureClient(false, req)
	if got.IP == "103.10.1.5" || got.Location != "" {
		t.Fatalf("untrusted proxy headers must be ignored: ip %q location %q", got.IP, got.Location)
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
		{"country only", map[string]string{"CloudFront-Viewer-Country": "sg"}, "Singapore"},
		{"unknown code shown as code", map[string]string{"CF-IPCountry": "ZZ"}, "ZZ"},
		{"cloudflare unknown / tor", map[string]string{"CF-IPCountry": "T1"}, ""},
		{"markup rejected", map[string]string{"CF-IPCity": "<b>x</b>", "CF-IPCountry": "BD"}, "Bangladesh"},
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
