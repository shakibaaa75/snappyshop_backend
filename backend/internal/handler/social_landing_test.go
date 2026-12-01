package handler

import (
	"testing"

	"shopbd/backend/internal/models"
)

func TestSocialLoginLanding(t *testing.T) {
	for _, role := range []models.Role{models.RoleBuyer, models.RoleSeller} {
		for _, next := range []string{"", "/account", "/team-invitation", "/account/orders"} {
			want := next
			if next == "" || next == "/account" {
				want = "/seller/dashboard"
			}
			if got := landing(&models.User{Role: role}, next); got != want {
				t.Errorf("%s next %q: got %q, want %q", role, next, got, want)
			}
		}
	}
	if got := landing(&models.User{Role: models.RoleAdmin}, ""); got != "/admin" {
		t.Errorf("admin landed at %q", got)
	}
}
