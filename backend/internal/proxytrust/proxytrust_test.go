package proxytrust

import (
	"net/netip"
	"testing"
)

func TestParseKeywordsAndCIDRs(t *testing.T) {
	s, err := Parse("loopback, private cloudflare,203.0.113.0/24,198.51.100.7")
	if err != nil {
		t.Fatal(err)
	}
	for _, ip := range []string{"127.0.0.1", "::1", "10.2.3.4", "172.20.0.1", "192.168.1.1", "fd00::1", "172.68.1.1", "2606:4700::1", "203.0.113.200", "198.51.100.7"} {
		if !s.IsTrusted(netip.MustParseAddr(ip)) {
			t.Errorf("%s should be trusted", ip)
		}
	}
	for _, ip := range []string{"8.8.8.8", "103.10.1.5", "203.0.114.1", "198.51.100.8", "76.76.21.21"} {
		if s.IsTrusted(netip.MustParseAddr(ip)) {
			t.Errorf("%s must not be trusted", ip)
		}
	}
	if !s.IsCloudflare(netip.MustParseAddr("172.68.1.1")) || s.IsCloudflare(netip.MustParseAddr("10.0.0.1")) || s.IsCloudflare(netip.MustParseAddr("203.0.113.5")) {
		t.Error("only Cloudflare ranges are Cloudflare")
	}
	if !s.IsTrusted(netip.MustParseAddr("::ffff:10.0.0.1")) {
		t.Error("IPv4-mapped addresses are matched as IPv4")
	}
}

func TestParseRejectsTrustEverythingAndGarbage(t *testing.T) {
	for _, bad := range []string{"0.0.0.0/0", "::/0", "banana", "10.0.0.0/33", "300.1.1.1"} {
		if _, err := Parse(bad); err == nil {
			t.Errorf("%q should be rejected", bad)
		}
	}
}

func TestDefaultTrustsPrivateAndCloudflareOnly(t *testing.T) {
	d := Default()
	if d.Empty() || !d.IsTrusted(netip.MustParseAddr("10.0.0.1")) || d.IsTrusted(netip.MustParseAddr("203.0.113.9")) {
		t.Fatal("default trust set is wrong")
	}
}

func TestParseIP(t *testing.T) {
	good := map[string]string{
		"103.10.1.5": "103.10.1.5", " 103.10.1.5 ": "103.10.1.5", "2001:db8::1": "2001:db8::1",
		"[2001:db8::1]": "2001:db8::1", "::ffff:103.10.1.5": "103.10.1.5",
	}
	for in, want := range good {
		a, ok := ParseIP(in)
		if !ok || a.String() != want {
			t.Errorf("ParseIP(%q) = %v %v, want %s", in, a, ok, want)
		}
	}
	for _, bad := range []string{"", "unknown", "1.2.3", "1.2.3.4:80", "fe80::1%eth0", "0.0.0.0", "::", "224.0.0.1", "1.2.3.4, 5.6.7.8", "<script>"} {
		if _, ok := ParseIP(bad); ok {
			t.Errorf("ParseIP(%q) should fail", bad)
		}
	}
}

func TestParseList(t *testing.T) {
	got, ok := ParseList([]string{"6.6.6.6, 103.10.1.5", "172.68.1.1"})
	if !ok || len(got) != 3 || got[1].String() != "103.10.1.5" {
		t.Fatalf("got %v %v", got, ok)
	}
	if _, ok := ParseList([]string{"6.6.6.6, nope"}); ok {
		t.Error("one bad entry rejects the list")
	}
	if got, ok := ParseList(nil); !ok || len(got) != 0 {
		t.Errorf("empty list: %v %v", got, ok)
	}
}
