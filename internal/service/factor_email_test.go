package service

import (
	"context"
	"encoding/base64"
	"errors"
	"strings"
	"testing"
	"time"

	"shopbd/backend/internal/otp"
)

type verificationMailbox chan string

func (m verificationMailbox) Send(_ context.Context, _, _, _, body string) error {
	if _, tail, ok := strings.Cut(body, "six-digit code is "); ok {
		code, _, _ := strings.Cut(tail, ".")
		m <- code
	}
	return nil
}
func TestFactorEmailOnly(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	store := otp.NewMemory()
	store.WithClock(func() time.Time { return *f.clock })
	if err := f.svc.ConfigureFactor(base64.StdEncoding.EncodeToString(make([]byte, 32)), store); err != nil {
		t.Fatal(err)
	}
	u, p, err := f.svc.Register(ctx, regInput("factor@example.org"))
	if err != nil {
		t.Fatal(err)
	}
	m := make(verificationMailbox, 10)
	f.svc.SetWelcomeMailer(m, "")
	settings := func(in FactorInput) (FactorResult, error) { return f.svc.FactorSettings(ctx, u.ID, p.SessionID, in) }
	start, err := settings(FactorInput{Action: "enroll-email", Password: "password1"})
	if err != nil {
		t.Fatal(err)
	}
	if start.Enabled {
		t.Fatal("enabled before mailbox verified")
	}
	result, err := settings(FactorInput{Action: "confirm", Ticket: start.Ticket, Code: <-m})
	if err != nil || !result.Email || result.Authenticator || len(result.Codes) != 8 {
		t.Fatal("email enrollment", err)
	}
	fixture := &enrolled{fixture: f, user: u}
	a, b := fixture.challenge(t), fixture.challenge(t)
	methods, err := f.svc.LoginFactorMethods(ctx, a, true)
	if err != nil || !methods.Email || methods.Authenticator {
		t.Fatal("methods", err)
	}
	code := <-m
	if _, err = f.svc.LoginFactorMethods(ctx, a, true); err == nil {
		t.Fatal("resend cooldown missing")
	}
	complete := func(raw, code string) error {
		_, _, err := f.svc.CompleteFactorWithMethod(ctx, raw, code, false, true)
		return err
	}
	if err = complete(b, code); err == nil {
		t.Fatal("code accepted for another login")
	}
	if err = complete(a, code); err != nil {
		t.Fatal(err)
	}
	if err = complete(a, code); err == nil {
		t.Fatal("code reused")
	}
	for _, provider := range []string{"apple", "google"} {
		f.advance(11 * time.Minute)
		link := SocialLink{UserID: u.ID, Email: u.Email, Provider: provider, Subject: provider + "-user"}
		_, pair, err := f.svc.LinkSocial(ctx, link, "password1", "")
		var challenge *FactorRequired
		if pair != nil || !errors.As(err, &challenge) {
			t.Fatal("link bypass", err)
		}
		if _, err = f.svc.LoginFactorMethods(ctx, challenge.Ticket, true); err != nil {
			t.Fatal(err)
		}
		if err = complete(challenge.Ticket, <-m); err != nil {
			t.Fatal(err)
		}
		_, pair, err = f.svc.LoginWithSocial(ctx, SocialProfile{Provider: provider, Subject: link.Subject})
		if pair != nil || !errors.As(err, &challenge) {
			t.Fatal("social login bypass", err)
		}
		if _, err = f.svc.LoginFactorMethods(ctx, challenge.Ticket, true); err != nil {
			t.Fatal(err)
		}
		if err = complete(challenge.Ticket, <-m); err != nil {
			t.Fatal(err)
		}
	}
	f.advance(11 * time.Minute)
	expired := fixture.challenge(t)
	if _, err = f.svc.LoginFactorMethods(ctx, expired, true); err != nil {
		t.Fatal(err)
	}
	f.advance(6 * time.Minute)
	if err = complete(expired, <-m); err == nil {
		t.Fatal("expired code accepted")
	}
	if _, err = settings(FactorInput{Action: "send-factor-email"}); err != nil {
		t.Fatal(err)
	}
	if out, err := settings(FactorInput{Action: "disable", Password: "password1", Code: <-m, UseEmail: true}); err != nil || out.Enabled {
		t.Fatal("disable", err)
	}
}
func TestFactorAddEmailToAuthenticator(t *testing.T) {
	f := enrollTestFactor(t)
	ctx := context.Background()
	m := make(verificationMailbox, 5)
	f.svc.SetWelcomeMailer(m, "")
	begin := FactorInput{Action: "enroll-email", Password: "password1"}
	if _, err := f.svc.FactorSettings(ctx, f.user.ID, f.sid, begin); err == nil {
		t.Fatal("added method without current factor")
	}
	f.advance(time.Minute)
	seed, _ := base32OTP.DecodeString(f.setup.Key)
	begin.Code = totp(seed, f.clock.Unix()/30)
	start, err := f.svc.FactorSettings(ctx, f.user.ID, f.sid, begin)
	if err != nil {
		t.Fatal(err)
	}
	out, err := f.svc.FactorSettings(ctx, f.user.ID, f.sid, FactorInput{Action: "confirm", Ticket: start.Ticket, Code: <-m})
	if err != nil || !out.Email || !out.Authenticator || out.Remaining != 8 || len(out.Codes) > 0 {
		t.Fatal("additional method", err)
	}
	a := f.challenge(t)
	if _, err = f.svc.LoginFactorMethods(ctx, a, true); err != nil {
		t.Fatal(err)
	}
	if _, _, err = f.svc.CompleteFactorWithMethod(ctx, a, <-m, false, true); err != nil {
		t.Fatal(err)
	}
	f.advance(time.Minute)
	if _, _, err = f.svc.CompleteFactor(ctx, f.challenge(t), totp(seed, f.clock.Unix()/30), false); err != nil {
		t.Fatal(err)
	}
}
