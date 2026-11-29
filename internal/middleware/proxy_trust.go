package middleware

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"sync/atomic"
	"time"

	"shopbd/backend/internal/proxytrust"
)

// This file answers one question: who is really calling, and from where?
//
// Three kinds of request reach the API:
//
//  1. Browser -> Next.js (Vercel) -> API. The API sees Vercel's servers, never
//     the visitor, so everything it could read (X-Forwarded-For, CF-*, the
//     geo headers added by Render's own edge) describes the wrong machine.
//     The Next.js server therefore sends the visitor's IP and location in one
//     HMAC-signed header (X-SF-Client). Only someone holding
//     CLIENT_FORWARD_SECRET can produce it, so it cannot be forged by hitting
//     the API directly.
//  2. Browser -> Cloudflare / Nginx / Caddy -> API. Forwarding headers are
//     believed only when the TCP peer is inside TRUSTED_PROXY_CIDRS, and the
//     address is picked by walking X-Forwarded-For from the right past
//     trusted hops. Cloudflare's CF-* headers are believed only when the
//     chain really passed through a Cloudflare edge address.
//  3. Anyone else (direct requests): every forwarding and geo header is
//     ignored and the TCP peer is the client.

// ForwardHeader carries the signed visitor description from the Next.js server.
const ForwardHeader = "X-SF-Client"

const (
	forwardMaxLen = 2048
	// A signed header only has to survive one hop. Generous enough for clock
	// drift between Vercel and Render, short enough that a leaked one is useless.
	forwardMaxAge = 2 * time.Minute
)

// Geo is an approximate location from ONE provider. Fields from different
// providers are never mixed.
type Geo struct {
	City     string
	Region   string
	Country  string // ISO 3166-1 alpha-2, upper case
	Provider string // "cloudflare", "vercel", "cloudfront" or "frontend:<provider>"
}

// Display builds "City, Country", falling back to "Region, Country" and then
// "Country". It returns "" when nothing trustworthy is known; the caller
// decides how to word that (see service.LocationUnavailable).
func (g Geo) Display() string {
	name := countryName(g.Country)
	if name == "" {
		return ""
	}
	switch {
	case g.City != "":
		return g.City + ", " + name
	case g.Region != "":
		return g.Region + ", " + name
	}
	return name
}

// ClientView is the outcome of resolving one request.
type ClientView struct {
	IP        string
	IPSource  string // signed-frontend, cf-connecting-ip, x-forwarded-for, x-real-ip, remote-addr
	TrustedBy string // what vouched for the answer; "" when nothing did
	Geo       Geo
	Note      string // why something was ignored (debug logs only)
}

// ProxyConfig is the input to NewProxyPolicy (filled from internal/config).
type ProxyConfig struct {
	Enabled       bool            // TRUST_PROXY
	Trust         proxytrust.Spec // TRUSTED_PROXY_CIDRS
	ForwardSecret []byte          // CLIENT_FORWARD_SECRET
	GeoProviders  []string        // TRUSTED_GEO_PROVIDERS
	Debug         bool            // CLIENT_DEBUG_LOG
	Log           *slog.Logger
}

// ProxyPolicy resolves client IP and location. Safe for concurrent use.
type ProxyPolicy struct {
	enabled bool
	trust   proxytrust.Spec
	secret  []byte
	geo     map[string]bool
	debug   bool
	log     *slog.Logger
	now     func() time.Time
}

// NewProxyPolicy builds a policy. With Enabled and no trusted ranges it falls
// back to proxytrust.DefaultCIDRs; TRUST_PROXY alone never means "believe any
// header from anyone".
func NewProxyPolicy(c ProxyConfig) *ProxyPolicy {
	trust := c.Trust
	if c.Enabled && trust.Empty() {
		trust = proxytrust.Default()
	}
	geo := map[string]bool{}
	for _, g := range c.GeoProviders {
		if g = strings.ToLower(strings.TrimSpace(g)); g != "" {
			geo[g] = true
		}
	}
	if len(geo) == 0 {
		geo["cloudflare"] = true
	}
	return &ProxyPolicy{
		enabled: c.Enabled, trust: trust, secret: c.ForwardSecret, geo: geo,
		debug: c.Debug, log: c.Log, now: time.Now,
	}
}

var (
	defaultPolicy  atomic.Pointer[ProxyPolicy]
	fallbackPolicy = NewProxyPolicy(ProxyConfig{Enabled: true})
)

// SetProxyPolicy installs the policy used by ClientIP and RequestIP. The
// router calls it once at start-up so rate limiters, handlers and the session
// recorder all agree on the visitor's address.
func SetProxyPolicy(p *ProxyPolicy) { defaultPolicy.Store(p) }

type viewKey struct{}

func peerAddr(r *http.Request) (netip.Addr, bool) {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	return proxytrust.ParseIP(host)
}

func peerString(r *http.Request) string {
	if a, ok := peerAddr(r); ok {
		return a.String()
	}
	return strings.TrimSpace(r.RemoteAddr)
}

// Resolve works out the client for r. See the comment at the top of the file.
func (p *ProxyPolicy) Resolve(r *http.Request) ClientView {
	peer, peerOK := peerAddr(r)
	v := ClientView{IP: peerString(r), IPSource: "remote-addr"}
	if !p.enabled {
		return v
	}

	// 1. Signed hand-off from our own Next.js server.
	if hdr := r.Header.Get(ForwardHeader); hdr != "" {
		if len(p.secret) == 0 {
			v.Note = "X-SF-Client ignored: CLIENT_FORWARD_SECRET is not set"
		} else if c, err := verifyForward(hdr, p.secret, p.now()); err != nil {
			v.Note = "X-SF-Client rejected: " + err.Error()
		} else if ip, ok := proxytrust.ParseIP(c.IP); !ok {
			v.Note = "X-SF-Client rejected: bad ip"
		} else {
			v.IP, v.IPSource, v.TrustedBy = ip.String(), "signed-frontend", "frontend-proxy"
			v.Geo = geoFromClaims(c)
			return v
		}
	}

	// 3. Direct caller: its headers are its own claims, not ours to believe.
	if !peerOK || !p.trust.IsTrusted(peer) {
		if v.Note == "" {
			v.Note = "peer is not a trusted proxy; forwarding headers ignored"
		}
		return v
	}
	v.TrustedBy = peer.String()

	// 2. Behind a trusted proxy. Walk the chain from the right.
	xff, xffOK := proxytrust.ParseList(r.Header.Values("X-Forwarded-For"))
	if !xffOK {
		xff = nil
		v.Note = "malformed X-Forwarded-For ignored"
	}
	hops := make([]netip.Addr, 0, len(xff)+1)
	hops = append(hops, xff...)
	hops = append(hops, peer)

	clientIdx, found := 0, false // all hops trusted: take the left-most
	for i := len(hops) - 1; i >= 0; i-- {
		if !p.trust.IsTrusted(hops[i]) {
			clientIdx, found = i, true
			break
		}
	}
	chosen, source := hops[clientIdx], "x-forwarded-for"
	if len(xff) == 0 {
		source = "remote-addr"
	}

	// Did the request really pass through a Cloudflare edge? Look at the
	// trusted hops to the right of the client.
	viaCF := false
	for i := len(hops) - 1; i >= 0; i-- {
		if found && i == clientIdx {
			break
		}
		if p.trust.IsCloudflare(hops[i]) {
			viaCF = true
			break
		}
	}

	if len(xff) == 0 {
		if ip, ok := proxytrust.ParseIP(r.Header.Get("X-Real-IP")); ok && !p.trust.IsTrusted(ip) {
			chosen, source = ip, "x-real-ip"
		}
	}
	if viaCF {
		// A visitor is never a proxy address, so a CF-Connecting-IP that is
		// itself a trusted range (Cloudflare behind Cloudflare) is not the visitor.
		if ip, ok := proxytrust.ParseIP(r.Header.Get("CF-Connecting-IP")); ok && !p.trust.IsTrusted(ip) {
			chosen, source = ip, "cf-connecting-ip"
		}
	}
	v.IP, v.IPSource = chosen.String(), source

	// Location: one provider, and only a provider that vouches for THIS ip.
	switch {
	case viaCF:
		// Cloudflare geo describes the address in CF-Connecting-IP. It is
		// used only when that is the address we chose.
		if source == "cf-connecting-ip" && p.geo["cloudflare"] {
			v.Geo = geoFromHeaders(r.Header, "cloudflare")
		}
	default:
		for _, name := range []string{"vercel", "cloudfront"} {
			if !p.geo[name] {
				continue
			}
			if g := geoFromHeaders(r.Header, name); g.Country != "" {
				v.Geo = g
				break
			}
		}
	}
	return v
}

func (p *ProxyPolicy) logResolved(r *http.Request, v ClientView) {
	// Restricted: only the sign-in / session endpoints, and never headers,
	// cookies or tokens. Turn CLIENT_DEBUG_LOG off once verified.
	if !p.debug || p.log == nil || !strings.HasPrefix(r.URL.Path, "/api/v1/auth/") {
		return
	}
	p.log.Info("client resolved",
		"path", r.URL.Path,
		"trusted_by", v.TrustedBy,
		"ip", v.IP,
		"ip_source", v.IPSource,
		"geo_provider", v.Geo.Provider,
		"city", v.Geo.City,
		"country", v.Geo.Country,
		"note", v.Note,
	)
}

/* ---------------------------- geo headers ---------------------------- */

// geoFromHeaders reads city, region and country of ONE provider.
func geoFromHeaders(h http.Header, provider string) Geo {
	var city, region, country string
	switch provider {
	case "cloudflare":
		city, region, country = h.Get("CF-IPCity"), h.Get("CF-Region"), h.Get("CF-IPCountry")
	case "vercel":
		city, region, country = h.Get("X-Vercel-IP-City"), h.Get("X-Vercel-IP-Country-Region"), h.Get("X-Vercel-IP-Country")
	case "cloudfront":
		city, region, country = h.Get("CloudFront-Viewer-City"), h.Get("CloudFront-Viewer-Country-Region-Name"), h.Get("CloudFront-Viewer-Country")
	default:
		return Geo{}
	}
	return buildGeo(provider, city, region, country)
}

func buildGeo(provider, city, region, country string) Geo {
	cc := strings.ToUpper(strings.TrimSpace(country))
	if countryName(cc) == "" { // also rejects XX (unknown) and T1 (Tor)
		return Geo{}
	}
	g := Geo{Provider: provider, Country: cc, City: cleanPlace(city), Region: cleanPlace(region)}
	// Vercel sends ISO subdivision codes ("13", "CA"), which read badly. Keep
	// a region only when it is a name.
	if provider != "cloudflare" && len([]rune(g.Region)) <= 3 {
		g.Region = ""
	}
	return g
}

func geoFromClaims(c forwardClaims) Geo {
	switch c.Source {
	case "cloudflare", "vercel", "cloudfront":
	default:
		return Geo{}
	}
	g := buildGeo(c.Source, c.City, c.Region, c.Country)
	if g.Country != "" {
		g.Provider = "frontend:" + c.Source
	}
	return g
}

// ApproxLocation picks ONE provider from headers that are already known to
// be trustworthy and returns "City, Country" (or Region, or just the
// country), or "" when none has a valid country. Providers are tried in the
// order given (default: cloudflare, vercel, cloudfront); the first that has a
// valid country wins and the others are not consulted, so city, region and
// country always come from the same provider. It never trusts headers by
// itself: ClientContext decides which headers may be passed in.
func ApproxLocation(h http.Header, providers ...string) string {
	if len(providers) == 0 {
		providers = []string{"cloudflare", "vercel", "cloudfront"}
	}
	for _, name := range providers {
		if g := geoFromHeaders(h, name); g.Country != "" {
			return g.Display()
		}
	}
	return ""
}

/* ----------------------- signed hand-off header ----------------------- */

type forwardClaims struct {
	V       int    `json:"v"`
	IP      string `json:"ip"`
	City    string `json:"city,omitempty"`
	Region  string `json:"region,omitempty"`
	Country string `json:"country,omitempty"`
	Source  string `json:"src,omitempty"`
	TS      int64  `json:"ts"`
}

var errForward = errors.New("invalid")

// signForward is the Go twin of lib/client-forward.ts (used by tests).
func signForward(secret []byte, c forwardClaims) string {
	raw, _ := json.Marshal(c)
	body := base64.RawURLEncoding.EncodeToString(raw)
	return body + "." + base64.RawURLEncoding.EncodeToString(forwardMAC(secret, body))
}

func forwardMAC(secret []byte, body string) []byte {
	m := hmac.New(sha256.New, secret)
	m.Write([]byte(body))
	return m.Sum(nil)
}

func verifyForward(header string, secret []byte, now time.Time) (forwardClaims, error) {
	var c forwardClaims
	if len(header) > forwardMaxLen {
		return c, errors.New("too long")
	}
	body, sig, ok := strings.Cut(header, ".")
	if !ok || body == "" || sig == "" {
		return c, errForward
	}
	want, err := base64.RawURLEncoding.DecodeString(sig)
	if err != nil || !hmac.Equal(want, forwardMAC(secret, body)) {
		return c, errors.New("bad signature")
	}
	raw, err := base64.RawURLEncoding.DecodeString(body)
	if err != nil || json.Unmarshal(raw, &c) != nil || c.V != 1 {
		return forwardClaims{}, errForward
	}
	age := now.Sub(time.Unix(c.TS, 0))
	if age > forwardMaxAge || age < -forwardMaxAge {
		return forwardClaims{}, errors.New("expired")
	}
	return c, nil
}
