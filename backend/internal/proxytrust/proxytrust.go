// Package proxytrust decides which network hops may be believed when they
// describe who is really calling: it parses TRUSTED_PROXY_CIDRS and validates
// the IP addresses found in forwarding headers.
//
// It has no dependencies on the rest of the application so that both the
// configuration loader and the HTTP middleware can use it.
package proxytrust

import (
	"fmt"
	"net/netip"
	"strings"
)

// DefaultCIDRs is used when TRUST_PROXY=true and TRUSTED_PROXY_CIDRS is unset:
// reverse proxies on the same host or private network (Nginx, Caddy, Render's
// internal load balancer) plus Cloudflare's published edge ranges. Cloudflare's
// ranges are public, but only Cloudflare can send traffic from them, so they
// are safe to trust by default.
const DefaultCIDRs = "loopback,private,cloudflare"

// Spec is the parsed trust configuration.
type Spec struct {
	// Trusted are the hops allowed to supply forwarding headers.
	Trusted []netip.Prefix
	// Cloudflare is the subset of Trusted that is Cloudflare's edge. Only a
	// request that really came through Cloudflare may carry CF-* headers.
	Cloudflare []netip.Prefix
}

// cloudflareCIDRs are https://www.cloudflare.com/ips/ . They change very
// rarely; add new ones through TRUSTED_PROXY_CIDRS if Cloudflare announces
// more before this list is updated.
var cloudflareCIDRs = []string{
	"173.245.48.0/20", "103.21.244.0/22", "103.22.200.0/22", "103.31.4.0/22",
	"141.101.64.0/18", "108.162.192.0/18", "190.93.240.0/20", "188.114.96.0/20",
	"197.234.240.0/22", "198.41.128.0/17", "162.158.0.0/15", "104.16.0.0/13",
	"104.24.0.0/14", "172.64.0.0/13", "131.0.72.0/22",
	"2400:cb00::/32", "2606:4700::/32", "2803:f800::/32", "2405:b500::/32",
	"2405:8100::/32", "2a06:98c0::/29", "2c0f:f248::/32",
}

var privateCIDRs = []string{
	"10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16", "100.64.0.0/10",
	"169.254.0.0/16", "fc00::/7", "fe80::/10",
}

var loopbackCIDRs = []string{"127.0.0.0/8", "::1/128"}

func mustPrefixes(list []string) []netip.Prefix {
	out := make([]netip.Prefix, 0, len(list))
	for _, s := range list {
		out = append(out, netip.MustParsePrefix(s))
	}
	return out
}

// Parse reads a comma or space separated list. Each item is a CIDR
// ("203.0.113.0/24"), a single IP, or one of the keywords loopback, private
// and cloudflare. "0.0.0.0/0" and "::/0" are refused: trusting every address
// is the same as trusting nobody.
func Parse(raw string) (Spec, error) {
	var s Spec
	fields := strings.FieldsFunc(raw, func(r rune) bool { return r == ',' || r == ' ' || r == '\t' || r == '\n' })
	for _, f := range fields {
		switch strings.ToLower(f) {
		case "loopback":
			s.Trusted = append(s.Trusted, mustPrefixes(loopbackCIDRs)...)
		case "private":
			s.Trusted = append(s.Trusted, mustPrefixes(privateCIDRs)...)
		case "cloudflare":
			cf := mustPrefixes(cloudflareCIDRs)
			s.Trusted = append(s.Trusted, cf...)
			s.Cloudflare = append(s.Cloudflare, cf...)
		default:
			p, err := parseOne(f)
			if err != nil {
				return Spec{}, err
			}
			s.Trusted = append(s.Trusted, p)
		}
	}
	return s, nil
}

func parseOne(f string) (netip.Prefix, error) {
	if strings.Contains(f, "/") {
		p, err := netip.ParsePrefix(f)
		if err != nil {
			return netip.Prefix{}, fmt.Errorf("%q is not a valid CIDR", f)
		}
		if p.Bits() == 0 {
			return netip.Prefix{}, fmt.Errorf("%q would trust every address", f)
		}
		return p.Masked(), nil
	}
	a, err := netip.ParseAddr(f)
	if err != nil {
		return netip.Prefix{}, fmt.Errorf("%q is not a valid IP, CIDR or keyword (loopback, private, cloudflare)", f)
	}
	a = a.Unmap()
	return netip.PrefixFrom(a, a.BitLen()), nil
}

// Default returns the Spec for DefaultCIDRs.
func Default() Spec {
	s, _ := Parse(DefaultCIDRs)
	return s
}

// Empty reports whether nothing is trusted.
func (s Spec) Empty() bool { return len(s.Trusted) == 0 }

func contains(list []netip.Prefix, a netip.Addr) bool {
	a = a.Unmap().WithZone("")
	for _, p := range list {
		if p.Contains(a) {
			return true
		}
	}
	return false
}

// IsTrusted reports whether a is one of the trusted hops.
func (s Spec) IsTrusted(a netip.Addr) bool { return contains(s.Trusted, a) }

// IsCloudflare reports whether a is a Cloudflare edge address.
func (s Spec) IsCloudflare(a netip.Addr) bool { return contains(s.Cloudflare, a) }

// ParseIP validates one address taken from a header. It accepts IPv4, IPv6
// and "[v6]" and refuses ports, zones, names, empty values and addresses that
// can never be a visitor (unspecified, multicast). IPv4-mapped IPv6 addresses
// are returned as plain IPv4 so one visitor has one spelling.
func ParseIP(s string) (netip.Addr, bool) {
	s = strings.TrimSpace(s)
	if len(s) > 45+2 || s == "" {
		return netip.Addr{}, false
	}
	if strings.HasPrefix(s, "[") && strings.HasSuffix(s, "]") {
		s = s[1 : len(s)-1]
	}
	a, err := netip.ParseAddr(s)
	if err != nil || a.Zone() != "" {
		return netip.Addr{}, false
	}
	a = a.Unmap()
	if a.IsUnspecified() || a.IsMulticast() {
		return netip.Addr{}, false
	}
	return a, true
}

// ParseList validates a comma separated X-Forwarded-For style value. One bad
// entry rejects the whole list: a header that is partly garbage was either
// forged or mangled, and guessing which entries to keep is how spoofing works.
func ParseList(values []string) ([]netip.Addr, bool) {
	var out []netip.Addr
	for _, v := range values {
		for _, part := range strings.Split(v, ",") {
			if strings.TrimSpace(part) == "" {
				continue
			}
			a, ok := ParseIP(part)
			if !ok {
				return nil, false
			}
			out = append(out, a)
		}
	}
	if len(out) > 32 {
		return nil, false
	}
	return out, true
}
