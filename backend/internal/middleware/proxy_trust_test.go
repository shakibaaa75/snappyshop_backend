package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

var testSecret = []byte("0123456789abcdef0123456789abcdef")

func newReq(remote string, h map[string]string) *http.Request {
	r := httptest.NewRequest("POST", "/api/v1/auth/login", nil)
	r.RemoteAddr = remote
	for k, v := range h {
		r.Header.Set(k, v)
	}
	return r
}

func TestResolveChains(t *testing.T) {
	fixed := time.Unix(1_700_000_000, 0)
	mk := func(geo ...string) *ProxyPolicy {
		p := NewProxyPolicy(ProxyConfig{Enabled: true, ForwardSecret: testSecret, GeoProviders: geo})
		p.now = func() time.Time { return fixed }
		return p
	}
	cases := []struct {
		name        string
		p           *ProxyPolicy
		remote      string
		h           map[string]string
		wantIP      string
		wantSource  string
		wantDisplay string
	}{
		{
			name: "direct request cannot spoof ip or location", p: mk(), remote: "203.0.113.9:1000",
			h:      map[string]string{"X-Forwarded-For": "1.2.3.4", "X-Real-IP": "5.6.7.8", "CF-Connecting-IP": "9.9.9.9", "CF-IPCity": "Dhaka", "CF-IPCountry": "BD"},
			wantIP: "203.0.113.9", wantSource: "remote-addr", wantDisplay: "",
		},
		{
			name: "render style: private peer, forged left-most entry ignored", p: mk(), remote: "10.1.2.3:1000",
			h:      map[string]string{"X-Forwarded-For": "6.6.6.6, 103.10.1.5"},
			wantIP: "103.10.1.5", wantSource: "x-forwarded-for", wantDisplay: "",
		},
		{
			name: "cloudflare to nginx (IPv4)", p: mk(), remote: "127.0.0.1:1000",
			h: map[string]string{
				"X-Forwarded-For": "103.10.1.5, 172.68.1.1", "CF-Connecting-IP": "103.10.1.5",
				"CF-IPCity": "Dhaka", "CF-Region": "Dhaka Division", "CF-IPCountry": "BD",
			},
			wantIP: "103.10.1.5", wantSource: "cf-connecting-ip", wantDisplay: "Dhaka, Bangladesh",
		},
		{
			name: "cloudflare to caddy (IPv6 visitor)", p: mk(), remote: "[::1]:1000",
			h: map[string]string{
				"X-Forwarded-For": "2001:db8::1, 2606:4700::1", "CF-Connecting-IP": "2001:db8::1",
				"CF-IPCity": "Chattogram", "CF-IPCountry": "BD",
			},
			wantIP: "2001:db8::1", wantSource: "cf-connecting-ip", wantDisplay: "Chattogram, Bangladesh",
		},
		{
			name: "forged CF headers without a cloudflare hop are ignored", p: mk(), remote: "10.0.0.9:1000",
			h:      map[string]string{"X-Forwarded-For": "103.10.1.5", "CF-Connecting-IP": "9.9.9.9", "CF-IPCity": "Mumbai", "CF-IPCountry": "IN"},
			wantIP: "103.10.1.5", wantSource: "x-forwarded-for", wantDisplay: "",
		},
		{
			// The reported bug: the API's own edge geolocates the Vercel
			// server that forwarded the request, not the visitor.
			name: "geo of the forwarding server is never the visitor's", p: mk(), remote: "10.0.0.9:1000",
			h:      map[string]string{"X-Forwarded-For": "76.76.21.21", "CF-Connecting-IP": "76.76.21.21", "CF-IPCity": "Mumbai", "CF-IPCountry": "IN"},
			wantIP: "76.76.21.21", wantSource: "x-forwarded-for", wantDisplay: "",
		},
		{
			name: "cloudflare behind cloudflare: proxy address is not the visitor", p: mk(), remote: "10.0.0.9:1000",
			h:      map[string]string{"X-Forwarded-For": "103.10.1.5, 172.68.1.1", "CF-Connecting-IP": "172.68.1.1", "CF-IPCity": "Singapore", "CF-IPCountry": "SG"},
			wantIP: "103.10.1.5", wantSource: "x-forwarded-for", wantDisplay: "",
		},
		{
			name: "malformed X-Forwarded-For is ignored as a whole", p: mk(), remote: "10.0.0.9:1000",
			h:      map[string]string{"X-Forwarded-For": "not-an-ip, 1.2.3.4"},
			wantIP: "10.0.0.9", wantSource: "remote-addr", wantDisplay: "",
		},
		{
			name: "ipv4-mapped ipv6 is normalised", p: mk(), remote: "10.0.0.9:1000",
			h:      map[string]string{"X-Forwarded-For": "::ffff:103.10.1.5"},
			wantIP: "103.10.1.5", wantSource: "x-forwarded-for", wantDisplay: "",
		},
		{
			name: "x-real-ip from a trusted proxy", p: mk(), remote: "127.0.0.1:1000",
			h:      map[string]string{"X-Real-IP": "103.10.1.5"},
			wantIP: "103.10.1.5", wantSource: "x-real-ip", wantDisplay: "",
		},
		{
			name: "x-real-ip from a direct caller is ignored", p: mk(), remote: "203.0.113.9:1000",
			h:      map[string]string{"X-Real-IP": "103.10.1.5"},
			wantIP: "203.0.113.9", wantSource: "remote-addr", wantDisplay: "",
		},
		{
			name: "vercel geo is opt-in", p: mk(), remote: "10.0.0.9:1000",
			h:      map[string]string{"X-Forwarded-For": "103.10.1.5", "X-Vercel-IP-City": "Dhaka", "X-Vercel-IP-Country": "BD"},
			wantIP: "103.10.1.5", wantSource: "x-forwarded-for", wantDisplay: "",
		},
		{
			name: "vercel geo when enabled", p: mk("vercel"), remote: "10.0.0.9:1000",
			h:      map[string]string{"X-Forwarded-For": "103.10.1.5", "X-Vercel-IP-City": "Dhaka", "X-Vercel-IP-Country": "BD"},
			wantIP: "103.10.1.5", wantSource: "x-forwarded-for", wantDisplay: "Dhaka, Bangladesh",
		},
		{
			name: "cloudfront geo when enabled", p: mk("cloudfront"), remote: "10.0.0.9:1000",
			h:      map[string]string{"X-Forwarded-For": "103.10.1.5", "CloudFront-Viewer-City": "Dhaka", "CloudFront-Viewer-Country": "BD"},
			wantIP: "103.10.1.5", wantSource: "x-forwarded-for", wantDisplay: "Dhaka, Bangladesh",
		},
		{
			name: "cloudflare without a valid country does not fall back to vercel", p: mk("cloudflare", "vercel"), remote: "127.0.0.1:1000",
			h: map[string]string{
				"X-Forwarded-For": "103.10.1.5, 172.68.1.1", "CF-Connecting-IP": "103.10.1.5", "CF-IPCountry": "XX",
				"X-Vercel-IP-City": "Mumbai", "X-Vercel-IP-Country": "IN",
			},
			wantIP: "103.10.1.5", wantSource: "cf-connecting-ip", wantDisplay: "",
		},
	}
	for _, c := range cases {
		v := c.p.Resolve(newReq(c.remote, c.h))
		if v.IP != c.wantIP || v.IPSource != c.wantSource || v.Geo.Display() != c.wantDisplay {
			t.Errorf("%s: got ip=%q source=%q location=%q (note %q), want ip=%q source=%q location=%q",
				c.name, v.IP, v.IPSource, v.Geo.Display(), v.Note, c.wantIP, c.wantSource, c.wantDisplay)
		}
	}
}

func TestResolveSignedFrontendHeader(t *testing.T) {
	fixed := time.Unix(1_700_000_000, 0)
	p := NewProxyPolicy(ProxyConfig{Enabled: true, ForwardSecret: testSecret})
	p.now = func() time.Time { return fixed }

	claims := forwardClaims{V: 1, IP: "103.10.1.5", City: "Dhaka", Country: "BD", Source: "cloudflare", TS: fixed.Unix()}
	good := signForward(testSecret, claims)

	// Valid signature: used even though the peer (Render's load balancer or
	// anyone else) is not special, and every other header is ignored.
	for _, remote := range []string{"10.0.0.9:1", "203.0.113.9:1"} {
		v := p.Resolve(newReq(remote, map[string]string{
			ForwardHeader: good, "X-Forwarded-For": "76.76.21.21",
			"CF-IPCity": "Mumbai", "CF-IPCountry": "IN",
		}))
		if v.IP != "103.10.1.5" || v.IPSource != "signed-frontend" || v.Geo.Display() != "Dhaka, Bangladesh" || v.Geo.Provider != "frontend:cloudflare" {
			t.Fatalf("%s: signed header not used: %+v", remote, v)
		}
	}

	bad := map[string]string{
		"wrong secret": signForward([]byte("another-secret-another-secret-123"), claims),
		"tampered body": func() string {
			c := claims
			c.IP = "1.1.1.1"
			forged := signForward(testSecret, c)
			// body of the forged claims with the signature of the good ones
			return forged[:indexDot(forged)] + good[indexDot(good):]
		}(),
		"expired":         signForward(testSecret, forwardClaims{V: 1, IP: "103.10.1.5", Country: "BD", Source: "cloudflare", TS: fixed.Add(-10 * time.Minute).Unix()}),
		"from the future": signForward(testSecret, forwardClaims{V: 1, IP: "103.10.1.5", Country: "BD", Source: "cloudflare", TS: fixed.Add(10 * time.Minute).Unix()}),
		"wrong version":   signForward(testSecret, forwardClaims{V: 2, IP: "103.10.1.5", Country: "BD", Source: "cloudflare", TS: fixed.Unix()}),
		"bad ip":          signForward(testSecret, forwardClaims{V: 1, IP: "nope", Country: "BD", Source: "cloudflare", TS: fixed.Unix()}),
		"garbage":         "abc",
		"no signature":    "abc.",
	}
	for name, hdr := range bad {
		v := p.Resolve(newReq("203.0.113.9:1", map[string]string{ForwardHeader: hdr, "X-Forwarded-For": "1.2.3.4"}))
		if v.IP != "203.0.113.9" || v.Geo.Country != "" {
			t.Errorf("%s: must fall back to the TCP peer, got %+v", name, v)
		}
	}

	// Without CLIENT_FORWARD_SECRET the header means nothing.
	noSecret := NewProxyPolicy(ProxyConfig{Enabled: true})
	noSecret.now = p.now
	if v := noSecret.Resolve(newReq("203.0.113.9:1", map[string]string{ForwardHeader: good})); v.IP != "203.0.113.9" {
		t.Errorf("signed header without a configured secret must be ignored, got %+v", v)
	}

	// With TRUST_PROXY off nothing is believed, signed or not.
	off := NewProxyPolicy(ProxyConfig{Enabled: false, ForwardSecret: testSecret})
	off.now = p.now
	if v := off.Resolve(newReq("203.0.113.9:1", map[string]string{ForwardHeader: good})); v.IP != "203.0.113.9" {
		t.Errorf("TRUST_PROXY=false must ignore everything, got %+v", v)
	}
}

func TestSignedHeaderGeoNeverMixesProviders(t *testing.T) {
	fixed := time.Unix(1_700_000_000, 0)
	p := NewProxyPolicy(ProxyConfig{Enabled: true, ForwardSecret: testSecret})
	p.now = func() time.Time { return fixed }

	// A vercel claim keeps the city, drops the ISO region code.
	h := signForward(testSecret, forwardClaims{V: 1, IP: "103.10.1.5", City: "Dhaka", Region: "13", Country: "BD", Source: "vercel", TS: fixed.Unix()})
	v := p.Resolve(newReq("10.0.0.9:1", map[string]string{ForwardHeader: h}))
	if v.Geo.Display() != "Dhaka, Bangladesh" {
		t.Errorf("vercel claim: %q", v.Geo.Display())
	}
	// An unknown source is no location at all.
	h = signForward(testSecret, forwardClaims{V: 1, IP: "103.10.1.5", City: "Dhaka", Country: "BD", Source: "somewhere", TS: fixed.Unix()})
	v = p.Resolve(newReq("10.0.0.9:1", map[string]string{ForwardHeader: h}))
	if v.IP != "103.10.1.5" || v.Geo.Display() != "" {
		t.Errorf("unknown source: %+v", v)
	}
}

func TestClientIPUsesResolvedContext(t *testing.T) {
	p := NewProxyPolicy(ProxyConfig{Enabled: true})
	var got string
	h := ClientContext(p)(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		got = ClientIP(r, true)
		if RequestIP(r) != got {
			t.Errorf("RequestIP %q != ClientIP %q", RequestIP(r), got)
		}
	}))
	h.ServeHTTP(httptest.NewRecorder(), newReq("10.0.0.9:1", map[string]string{"X-Forwarded-For": "6.6.6.6, 103.10.1.5"}))
	if got != "103.10.1.5" {
		t.Fatalf("got %q", got)
	}
	// Without ClientContext, RequestIP never trusts a header.
	if ip := RequestIP(newReq("203.0.113.9:1", map[string]string{"X-Forwarded-For": "6.6.6.6"})); ip != "203.0.113.9" {
		t.Fatalf("RequestIP without context: %q", ip)
	}
}

func indexDot(s string) int {
	for i := 0; i < len(s); i++ {
		if s[i] == '.' {
			return i
		}
	}
	return len(s)
}
