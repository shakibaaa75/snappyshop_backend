package router

import (
	"net/http"
	"testing"
)

// Exercise the production router directly. A store selector can never fall
// back to the actor's own store if membership lookup is unavailable.
func TestSellerRoutesRejectUnresolvedStore(t *testing.T) {
	e := newEnv(t, nil)
	if got := e.get(t, "/api/v1/seller/products").StatusCode; got != http.StatusUnauthorized {
		t.Fatalf("anonymous seller request: %d", got)
	}
	if res := e.post(t, "/api/v1/auth/register", registerBody("owner@example.org")); res.StatusCode != 201 {
		t.Fatalf("register: %d %s", res.StatusCode, res.body)
	}
	for _, test := range []struct {
		method, path string
		body         any
	}{
		{"GET", "/products", nil},
		{"GET", "/orders/foreign-order", nil},
		{"DELETE", "/products/foreign-product", nil},
		{"PUT", "/store-design", map[string]any{"design": map[string]string{"storeName": "Elsewhere"}}},
	} {
		headers := map[string]string{"X-Requested-With": "fetch", "Origin": frontendOrigin, "X-Store-Slug": "another-store"}
		got := e.do(t, test.method, "/api/v1/seller"+test.path, test.body, headers)
		if got.StatusCode != http.StatusForbidden {
			t.Fatalf("%s %s: %d %s", test.method, test.path, got.StatusCode, got.body)
		}
	}
}
