package service

import "testing"

func TestLocationOrUnavailable(t *testing.T) {
	cases := map[string]string{
		"":                  LocationUnavailable,
		"   ":               LocationUnavailable,
		"Dhaka, Bangladesh": "Dhaka, Bangladesh",
		"Bangladesh":        "Bangladesh",
	}
	for in, want := range cases {
		if got := locationOrUnavailable(in); got != want {
			t.Errorf("locationOrUnavailable(%q) = %q, want %q", in, got, want)
		}
	}
}
