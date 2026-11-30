package service

import (
	"context"
	"encoding/base64"
	"errors"
	"shopbd/backend/internal/models"
	"shopbd/backend/internal/otp"
	"shopbd/backend/internal/validation"
	"strings"
	"sync"
	"testing"
	"time"
)

type enrolled struct {
	*fixture
	user  *models.User
	codes []string
	setup FactorResult
	sid   string
}

func enrollTestFactor(t *testing.T) *enrolled {
	t.Helper()
	ctx := context.Background()
	f := newFixture(t)
	if e := f.svc.ConfigureFactor(base64.StdEncoding.EncodeToString(make([]byte, 32)), otp.NewMemory()); e != nil {
		t.Fatal(e)
	}
	u, p, e := f.svc.Register(ctx, regInput("factor@example.org"))
	if e != nil {
		t.Fatal(e)
	}
	setup, e := f.svc.FactorSettings(ctx, u.ID, p.SessionID, FactorInput{Action: "enroll", Password: "password1"})
	if e != nil {
		t.Fatal(e)
	}
	seed, _ := base32OTP.DecodeString(setup.Key)
	input := FactorInput{Action: "confirm", Code: totp(seed, f.clock.Unix()/30), Ticket: setup.Ticket}
	if _, e = f.svc.FactorSettings(ctx, u.ID, "another-session", input); e == nil {
		t.Fatal("cross-session enrollment")
	}
	enabled, e := f.svc.FactorSettings(ctx, u.ID, p.SessionID, input)
	if e != nil {
		t.Fatal(e)
	}
	stored, _ := f.users.FindByID(ctx, u.ID)
	if stored.Factor.Secret == setup.Key || len(stored.Factor.Recovery) != 8 || stored.Factor.Recovery[0] == enabled.Codes[0] {
		t.Fatal("insecure state")
	}
	return &enrolled{f, u, enabled.Codes, setup, p.SessionID}
}
func (f *enrolled) challenge(t *testing.T) string {
	t.Helper()
	_, p, e := f.svc.Login(context.Background(), validation.LoginInput{Email: f.user.Email, Password: "password1"})
	var required *FactorRequired
	if p != nil || !errors.As(e, &required) {
		t.Fatal("expected challenge", e)
	}
	return required.Ticket
}
func TestFactorExpiryAndConcurrentReuse(t *testing.T) {
	f := enrollTestFactor(t)
	ctx := context.Background()
	old := f.challenge(t)
	f.advance(5 * time.Minute)
	if _, _, e := f.svc.CompleteFactor(ctx, old, f.codes[0], false); e == nil {
		t.Fatal("expired ticket accepted")
	}
	ticket := f.challenge(t)
	var wg sync.WaitGroup
	results := make(chan error, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); _, _, e := f.svc.CompleteFactor(ctx, ticket, f.codes[0], false); results <- e }()
	}
	wg.Wait()
	close(results)
	count := 0
	for e := range results {
		if e == nil {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("%d successful reuses", count)
	}
}
func TestFactorManagement(t *testing.T) {
	f := enrollTestFactor(t)
	ctx := context.Background()
	change := func(action, pw, code string) (FactorResult, error) {
		return f.svc.FactorSettings(ctx, f.user.ID, f.sid, FactorInput{Action: action, Password: pw, Code: code})
	}
	if _, e := change("disable", "wrong", f.codes[0]); e == nil {
		t.Fatal("missing reauth")
	}
	if _, e := change("regenerate", "password1", "invalid"); e == nil {
		t.Fatal("missing factor")
	}
	fresh, e := change("regenerate", "password1", f.codes[0])
	if e != nil || len(fresh.Codes) != 8 {
		t.Fatal(e)
	}
	if _, e = change("disable", "password1", f.codes[1]); e == nil {
		t.Fatal("old set still valid")
	}
	if _, e = change("disable", "password1", fresh.Codes[0]); e != nil {
		t.Fatal(e)
	}
}
func TestFactorGuessBudgetAcrossChallenges(t *testing.T) {
	f := enrollTestFactor(t)
	ctx := context.Background()
	for range 11 {
		_, _, e := f.svc.CompleteFactor(ctx, f.challenge(t), "wrong", false)
		if e == nil {
			t.Fatal("invalid accepted")
		}
	}
	_, _, e := f.svc.CompleteFactor(ctx, f.challenge(t), f.codes[0], false)
	wantCode(t, e, "RATE_LIMITED")
}
func TestFactorSocialProviders(t *testing.T) {
	for _, provider := range []string{"google", "apple"} {
		t.Run(provider, func(t *testing.T) {
			f := enrollTestFactor(t)
			ctx := context.Background()
			link := SocialLink{UserID: f.user.ID, Email: f.user.Email, Provider: provider, Subject: "known-subject"}
			_, p, e := f.svc.LinkSocial(ctx, link, "password1", "")
			var required *FactorRequired
			if p != nil || !errors.As(e, &required) {
				t.Fatal("link issued session", e)
			}
			before, _ := f.users.FindByID(ctx, f.user.ID)
			if providerIDOf(before, provider) != "" {
				t.Fatal("link applied before verification")
			}
			if _, _, e = f.svc.CompleteFactor(ctx, required.Ticket, f.codes[0], false); e != nil {
				t.Fatal(e)
			}
			_, p, e = f.svc.LoginWithSocial(ctx, SocialProfile{Provider: provider, Subject: link.Subject})
			if p != nil || !errors.As(e, &required) {
				t.Fatal("social login missed second factor", e)
			}
			if _, _, e = f.svc.CompleteFactor(ctx, required.Ticket, f.codes[1], false); e != nil {
				t.Fatal(e)
			}
		})
	}
}
func TestFactorRFC6238(t *testing.T) {
	seed := []byte("12345678901234567890")
	for _, v := range []struct {
		unix int64
		code string
	}{{59, "287082"}, {1111111109, "081804"}, {20000000000, "353130"}} {
		if got := totp(seed, v.unix/30); got != v.code {
			t.Fatalf("got %s", got)
		}
	}
	if strings.Contains(base32OTP.EncodeToString(seed), "=") {
		t.Fatal("padded setup key")
	}
}

type factorTestMail struct{ messages chan string }

func (m factorTestMail) Send(_ context.Context, _, subject, _, body string) error {
	if subject == "Confirm your security settings change" {
		m.messages <- body
	}
	return nil
}

func TestFactorPasswordlessReauthentication(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	if err := f.svc.ConfigureFactor(base64.StdEncoding.EncodeToString(make([]byte, 32)), otp.NewMemory()); err != nil {
		t.Fatal(err)
	}
	u := &models.User{ID: "apple-user", Email: "private@example.org", AppleID: "apple-sub", EmailVerified: true, Role: models.RoleSeller, Status: models.StatusActive}
	if err := f.users.Create(ctx, u); err != nil {
		t.Fatal(err)
	}
	m := factorTestMail{make(chan string, 1)}
	f.svc.SetWelcomeMailer(m, "")
	settings := func(sid, action, code string) (FactorResult, error) {
		return f.svc.FactorSettings(ctx, u.ID, sid, FactorInput{Action: action, EmailCode: code})
	}
	if _, e := settings("device", "enroll", ""); e == nil {
		t.Fatal("enrolled without mailbox proof")
	}
	if _, e := settings("device", "email", ""); e != nil {
		t.Fatal(e)
	}
	msg := <-m.messages
	_, tail, ok := strings.Cut(msg, "code is ")
	if !ok {
		t.Fatal("missing email code")
	}
	code, _, _ := strings.Cut(tail, ".")
	if _, e := settings("other", "enroll", code); e == nil {
		t.Fatal("cross-session code accepted")
	}
	if out, e := settings("device", "enroll", code); e != nil || out.Ticket == "" {
		t.Fatal("email reauthentication failed", e)
	}
	if _, e := settings("device", "enroll", code); e == nil {
		t.Fatal("email code reused")
	}
}

func TestFactorPasswordResetKeepsProtection(t *testing.T) {
	f := enrollTestFactor(t)
	ctx := context.Background()
	ticket := f.challenge(t)
	hash, e := f.svc.hasher.Hash("replacement1")
	if e != nil {
		t.Fatal(e)
	}
	if e = f.users.UpdatePassword(ctx, f.user, hash, "new-version", *f.clock); e != nil {
		t.Fatal(e)
	}
	if _, _, e = f.svc.CompleteFactor(ctx, ticket, f.codes[0], false); e == nil {
		t.Fatal("pre-reset primary challenge remained usable")
	}
	_, pair, e := f.svc.Login(ctx, validation.LoginInput{Email: f.user.Email, Password: "replacement1"})
	var required *FactorRequired
	if pair != nil || !errors.As(e, &required) {
		t.Fatal("password reset bypassed two-step verification")
	}
}
