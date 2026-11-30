package router

import (
	"context"
	"crypto/hmac"
	"crypto/sha1"
	"encoding/base32"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"shopbd/backend/internal/httpx"
	"shopbd/backend/internal/otp"
	"shopbd/backend/internal/service"
)

func factorAppCode(t *testing.T, key string, now time.Time) string {
	t.Helper()
	seed, e := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(key)
	if e != nil {
		t.Fatal(e)
	}
	mac := hmac.New(sha1.New, seed)
	_ = binary.Write(mac, binary.BigEndian, now.Unix()/30)
	h := mac.Sum(nil)
	offset := h[19] & 15
	return fmt.Sprintf("%06d", (binary.BigEndian.Uint32(h[offset:])&0x7fffffff)%1000000)
}
func TestFactorHTTPEnrollmentLoginAndRecovery(t *testing.T) {
	base, clock := newSessionServer(t, func(s *service.AuthService) {
		if err := s.ConfigureFactor(base64.StdEncoding.EncodeToString(make([]byte, 32)), otp.NewMemory()); err != nil {
			t.Fatal(err)
		}
	})
	owner, device := newBrowser(t, base, e2eMac), newBrowser(t, base, e2eWin)
	const auth = "/api/v1/auth"
	const settings = auth + "/two-step"
	const verify = settings + "/login"
	login := map[string]string{"email": "seller@example.org", "password": "password1"}
	owner.wantStatus("POST", auth+"/register", map[string]string{"email": login["email"], "password": "password1", "confirmPassword": "password1", "name": "Seller", "role": "SELLER"}, 201)
	owner.wantStatus("POST", settings, map[string]string{"action": "enroll", "password": "incorrect"}, 401)
	start := owner.wantStatus("POST", settings, map[string]string{"action": "enroll", "password": "password1"}, 200)
	var pending service.FactorResult
	if e := json.Unmarshal(start, &pending); e != nil || !strings.HasPrefix(pending.QR, "data:image/png;base64,") || pending.Enabled {
		t.Fatal("invalid setup response")
	}
	confirm := map[string]string{"action": "confirm", "ticket": pending.Ticket, "code": "invalid"}
	owner.wantStatus("POST", settings, confirm, 422)
	confirm["code"] = factorAppCode(t, pending.Key, *clock)
	var enabled service.FactorResult
	if e := json.Unmarshal(owner.wantStatus("POST", settings, confirm, 200), &enabled); e != nil || !enabled.Enabled || len(enabled.Codes) != 8 {
		t.Fatal("invalid recovery set")
	}
	device.wantStatus("POST", auth+"/login", login, 202)
	if device.cookie(httpx.SessionCookie, "/") != nil || device.cookie(httpx.RefreshCookie, auth) != nil {
		t.Fatal("session issued before second factor")
	}
	device.wantStatus("GET", auth+"/me", nil, 401)
	device.wantStatus("POST", verify, map[string]string{"code": confirm["code"]}, 422)
	*clock = clock.Add(30 * time.Second)
	device.wantStatus("POST", verify, map[string]string{"code": factorAppCode(t, pending.Key, *clock)}, 200)
	device.wantStatus("GET", auth+"/me", nil, 200)
	device.wantStatus("POST", auth+"/logout", nil, 204)
	device.wantStatus("POST", auth+"/login", login, 202)
	device.wantStatus("POST", verify, map[string]string{"code": enabled.Codes[0]}, 200)
	device.wantStatus("POST", auth+"/logout", nil, 204)
	device.wantStatus("POST", auth+"/login", login, 202)
	device.wantStatus("POST", verify, map[string]string{"code": enabled.Codes[0]}, 422)
	device.wantStatus("POST", verify, map[string]any{"code": enabled.Codes[1], "recover": true}, 200)
	var status service.FactorResult
	if e := json.Unmarshal(device.wantStatus("GET", settings, nil, 200), &status); e != nil || status.Enabled || status.Remaining != 0 {
		t.Fatal("recovery did not clear factor")
	}
	device.wantStatus("POST", auth+"/login", login, 200)
}

type httpFactorMailbox chan string

func (m httpFactorMailbox) Send(_ context.Context, _, _, _, body string) error {
	if _, tail, ok := strings.Cut(body, "six-digit code is "); ok {
		code, _, _ := strings.Cut(tail, ".")
		m <- code
	}
	return nil
}
func TestFactorHTTPEmail(t *testing.T) {
	mail := make(httpFactorMailbox, 4)
	base, _ := newSessionServer(t, func(s *service.AuthService) {
		if err := s.ConfigureFactor(base64.StdEncoding.EncodeToString(make([]byte, 32)), otp.NewMemory()); err != nil {
			t.Fatal(err)
		}
		s.SetWelcomeMailer(mail, "")
	})
	owner, guest := newBrowser(t, base, e2eMac), newBrowser(t, base, e2eWin)
	const auth = "/api/v1/auth"
	const settings = auth + "/two-step"
	const verify = settings + "/login"
	login := map[string]string{"email": "mail@example.org", "password": "password1"}
	owner.wantStatus("POST", auth+"/register", map[string]string{"email": login["email"], "password": "password1", "confirmPassword": "password1", "name": "Seller", "role": "SELLER"}, 201)
	var setup service.FactorResult
	if e := json.Unmarshal(owner.wantStatus("POST", settings, map[string]string{"action": "enroll-email", "password": "password1"}, 200), &setup); e != nil {
		t.Fatal(e)
	}
	owner.wantStatus("POST", settings, map[string]string{"action": "confirm", "ticket": setup.Ticket, "code": <-mail}, 200)
	guest.wantStatus("POST", verify, map[string]string{"action": "send-email"}, 401)
	guest.wantStatus("POST", auth+"/login", login, 202)
	var methods service.FactorMethods
	if e := json.Unmarshal(guest.wantStatus("GET", verify, nil, 200), &methods); e != nil || !methods.Email || methods.Authenticator {
		t.Fatal("wrong login methods", e)
	}
	guest.wantStatus("POST", verify, map[string]string{"action": "send-email"}, 200)
	guest.wantStatus("GET", auth+"/me", nil, 401)
	guest.wantStatus("POST", verify, map[string]any{"code": <-mail, "useEmail": true}, 200)
	guest.wantStatus("GET", auth+"/me", nil, 200)
}
