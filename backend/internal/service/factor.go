package service

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"crypto/subtle"
	"encoding/base32"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"strings"
	"time"

	qrcode "github.com/skip2/go-qrcode"

	"shopbd/backend/internal/apperr"
	"shopbd/backend/internal/mailer"
	"shopbd/backend/internal/models"
	"shopbd/backend/internal/otp"
)

type factorRuntime struct {
	box    cipher.AEAD
	limits otp.Store
}

func (s *AuthService) ConfigureFactor(key string, limits otp.Store) error {
	if key == "" {
		return nil
	}
	raw, err := base64.StdEncoding.DecodeString(key)
	if err != nil || len(raw) != 32 {
		return errors.New("TOTP_ENCRYPTION_KEY must be a base64-encoded 32-byte key")
	}
	block, err := aes.NewCipher(raw)
	if err != nil {
		return err
	}
	box, err := cipher.NewGCMWithRandomNonce(block)
	if err != nil {
		return err
	}
	s.factor = &factorRuntime{box, limits}
	return nil
}
func (s *AuthService) readyFactor() error {
	if s.factor == nil {
		return apperr.New(503, "FACTOR_UNAVAILABLE", "Two-step verification is temporarily unavailable.")
	}
	if s.factor.limits == nil {
		return apperr.OTPStoreNotConfigured()
	}
	return nil
}
func (s *AuthService) limitFactor(ctx context.Context, id string) error {
	if err := s.readyFactor(); err != nil {
		return err
	}
	ok, wait, err := s.factor.limits.Hit(ctx, "factor:attempt:"+id, 10, 5*time.Minute)
	if err != nil {
		return apperr.OTPStoreUnavailable()
	}
	if !ok {
		return apperr.RateLimited(wait)
	}
	return nil
}
func (f *factorRuntime) seal(label string, data []byte) string {
	return base64.RawURLEncoding.EncodeToString(f.box.Seal(nil, nil, data, []byte(label)))
}
func (f *factorRuntime) open(label, raw string) ([]byte, error) {
	data, e := base64.RawURLEncoding.DecodeString(raw)
	if e != nil {
		return nil, e
	}
	return f.box.Open(nil, nil, data, []byte(label))
}

// The version advances in the same write that consumes a code. Two tabs can
// race to finish a challenge, but only one can commit and start a session.
type factorTicket struct {
	User, Session, Credential, Seed string
	Provider, Subject, Email        string
	Version, Expires                int64
}

const factorTTL = 5 * time.Minute

func (s *AuthService) ticket(kind string, u *models.User, sid, seed string) string {
	return s.sealTicket(kind, u, factorTicket{Session: sid, Seed: seed})
}
func (s *AuthService) sealTicket(kind string, u *models.User, t factorTicket) string {
	t.User = u.ID
	t.Credential = u.CredentialVersion
	t.Version = u.Factor.Version
	t.Expires = s.now().Add(factorTTL).Unix()
	b, _ := json.Marshal(t)
	return s.factor.seal(kind, b)
}
func (s *AuthService) pendingFactorLink(u *models.User, provider, subject string) error {
	if e := s.readyFactor(); e != nil {
		return e
	}
	return &FactorRequired{s.sealTicket("login", u, factorTicket{Provider: provider, Subject: subject})}
}
func staleFactor() error {
	return apperr.New(409, "FACTOR_EXPIRED", "Verification expired or account security changed. Start again.")
}
func invalidFactor() error {
	return apperr.New(422, "INVALID_FACTOR", "Invalid or already used code. Try a fresh code.")
}
func (s *AuthService) readTicket(kind, raw string) (factorTicket, error) {
	var t factorTicket
	if e := s.readyFactor(); e != nil {
		return t, e
	}
	b, e := s.factor.open(kind, raw)
	if e != nil || json.Unmarshal(b, &t) != nil || s.now().Unix() >= t.Expires {
		return t, staleFactor()
	}
	return t, nil
}
func (t factorTicket) matches(u *models.User) bool {
	return t.User == u.ID && t.Credential == u.CredentialVersion && t.Version == u.Factor.Version
}

type FactorRequired struct{ Ticket string }

func (*FactorRequired) Error() string { return "two-step verification required" }
func (s *AuthService) primaryVerified(ctx context.Context, u *models.User) (*TokenPair, error) {
	if !u.Factor.Enabled() {
		return s.startSession(ctx, u)
	}
	if e := s.readyFactor(); e != nil {
		return nil, e
	}
	return nil, &FactorRequired{s.ticket("login", u, "", "")}
}

var base32OTP = base32.StdEncoding.WithPadding(base32.NoPadding)

func randomBase32(size int) string {
	b := make([]byte, size)
	rand.Read(b)
	return base32OTP.EncodeToString(b)
}
func totp(seed []byte, step int64) string {
	mac := hmac.New(sha1.New, seed)
	var b [8]byte
	binary.BigEndian.PutUint64(b[:], uint64(step))
	mac.Write(b[:])
	sum := mac.Sum(nil)
	i := int(sum[len(sum)-1] & 15)
	return fmt.Sprintf("%06d", (binary.BigEndian.Uint32(sum[i:i+4])&0x7fffffff)%1000000)
}
func matchStep(seed []byte, code string, now time.Time, last int64) (int64, bool) {
	step := now.Unix() / 30
	for i := step + 1; i >= step-1 && i > last; i-- {
		if subtle.ConstantTimeCompare([]byte(totp(seed, i)), []byte(code)) == 1 {
			return i, true
		}
	}
	return 0, false
}
func recoverySet() (codes, hashes []string) {
	for i := 0; i < 8; i++ {
		raw := randomBase32(10)
		codes = append(codes, raw[:4]+"-"+raw[4:8]+"-"+raw[8:12]+"-"+raw[12:])
		hashes = append(hashes, hashToken(raw))
	}
	return
}
func (s *AuthService) consume(u *models.User, code string) (models.FactorState, bool, error) {
	state := u.Factor
	if !state.Enabled() {
		return state, false, invalidFactor()
	}
	if otp.IsSixDigits(code) {
		if state.Secret == "" {
			return state, false, invalidFactor()
		}
		seed, e := s.factor.open("seed:"+u.ID, state.Secret)
		if e != nil {
			return state, false, e
		}
		step, ok := matchStep(seed, code, s.now(), state.LastStep)
		if ok {
			state.LastStep = step
			return state, false, nil
		}
	} else {
		hash := hashToken(strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(code), "-", "")))
		for i, h := range state.Recovery {
			if hmac.Equal([]byte(h), []byte(hash)) {
				state.Recovery = append(append([]string{}, state.Recovery[:i]...), state.Recovery[i+1:]...)
				return state, true, nil
			}
		}
	}
	return state, false, invalidFactor()
}
func (s *AuthService) commitFactor(ctx context.Context, u *models.User, state models.FactorState) error {
	state.Version = u.Factor.Version + 1
	ok, e := s.users.SaveFactor(ctx, u, state)
	if e != nil {
		return e
	}
	if !ok {
		return staleFactor()
	}
	return nil
}
func (s *AuthService) CompleteFactor(ctx context.Context, raw, code string, recoverAccount bool) (*models.User, *TokenPair, error) {
	return s.CompleteFactorWithMethod(ctx, raw, code, recoverAccount, false)
}
func (s *AuthService) CompleteFactorWithMethod(ctx context.Context, raw, code string, recoverAccount, email bool) (*models.User, *TokenPair, error) {
	t, e := s.readTicket("login", raw)
	if e != nil {
		return nil, nil, e
	}
	u, e := s.Me(ctx, t.User)
	if e != nil {
		return nil, nil, e
	}
	if !t.matches(u) {
		return nil, nil, staleFactor()
	}
	if e = s.limitFactor(ctx, u.ID); e != nil {
		return nil, nil, e
	}
	state, recovery, e := s.consumeMethod(ctx, u, code, email, loginMail, hashToken(raw))
	if e != nil {
		return nil, nil, e
	}
	if recoverAccount {
		if !recovery {
			return nil, nil, invalidFactor()
		}
		state = models.FactorState{}
	}
	if e = s.commitFactor(ctx, u, state); e != nil {
		return nil, nil, e
	}
	if recoverAccount {
		s.factorNotice(ctx, u, "disabled through account recovery")
	} else if recovery {
		s.factorNotice(ctx, u, "used with a recovery code")
	}
	if t.Provider != "" {
		if err := s.users.LinkProvider(ctx, u, t.Provider, t.Subject); err != nil {
			return nil, nil, err
		}
		u.SetProviderID(t.Provider, t.Subject)
	}
	pair, e := s.startSession(ctx, u)
	return u, pair, e
}

type FactorInput struct {
	Action, Password, EmailCode, Code, Ticket string
	UseEmail                                  bool
}
type FactorResult struct {
	FactorMethods
	Enabled   bool     `json:"enabled"`
	Remaining int      `json:"remaining"`
	Ticket    string   `json:"ticket,omitempty"`
	QR        string   `json:"qr,omitempty"`
	Key       string   `json:"key,omitempty"`
	Codes     []string `json:"codes,omitempty"`
}

// Social-only sellers confirm possession of their verified account mailbox.
// The code is single-use and scoped to this user, session, email and purpose.
func (s *AuthService) manageReauth(ctx context.Context, u *models.User, sid string, in FactorInput) error {
	if u.PasswordHash != "" {
		if in.Action == "email" || len(in.Password) > 128 || in.Password == "" {
			return apperr.InvalidCredentials()
		}
		ok, e := s.hasher.Verify(in.Password, u.PasswordHash)
		if e != nil {
			return e
		}
		if !ok {
			return apperr.InvalidCredentials()
		}
		return nil
	}
	if !u.EmailVerified || !mailer.Configured(s.mail) {
		return apperr.EmailNotConfigured()
	}
	const p otp.Purpose = "two_step_reauth"
	subject := u.ID + ":" + sid
	hash := func(code string) string { return otp.Hash(s.cfg.JWTSecret, p, subject, u.Email, code) }
	if in.Action == "email" {
		code, e := otp.NewCode()
		if e != nil {
			return e
		}
		e = s.factor.limits.Issue(ctx, p, subject, u.Email, hash(code), factorTTL, time.Minute)
		if e != nil {
			var cool *otp.CooldownError
			if errors.As(e, &cool) {
				return apperr.RateLimited(cool.Wait)
			}
			return apperr.OTPStoreUnavailable()
		}
		msg := "Your Snapyshops security settings confirmation code is " + code + ". It expires in five minutes. Enter it in Security settings to continue. If this was not you, do not share the code and review Devices & sessions."
		return s.mail.Send(ctx, u.Email, "Confirm your security settings change", mailer.CodeBody("Confirm your security settings change", "Enter the code in Security settings to approve your request.", code, "five minutes"), msg)
	}
	target, e := s.factor.limits.Verify(ctx, p, subject, hash(in.EmailCode), 5)
	if e != nil && !errors.Is(e, otp.ErrNotFound) && !errors.Is(e, otp.ErrInvalid) && !errors.Is(e, otp.ErrTooManyAttempts) {
		return apperr.OTPStoreUnavailable()
	}
	if e != nil || target != u.Email {
		return invalidFactor()
	}
	return nil
}
func (s *AuthService) FactorSettings(ctx context.Context, id, sid string, in FactorInput) (out FactorResult, err error) {
	u, e := s.Me(ctx, id)
	if e != nil {
		return out, e
	}
	if u.Role != models.RoleSeller {
		return out, apperr.Forbidden("Seller account required")
	}
	out.Enabled = u.Factor.Enabled()
	out.FactorMethods = factorMethods(u)
	out.Remaining = len(u.Factor.Recovery)
	if in.Action == "status" {
		return out, nil
	}
	if sid == "" {
		return out, staleFactor()
	}
	if e = s.limitFactor(ctx, id); e != nil {
		return out, e
	}
	scope := fmt.Sprintf("%s:%d", sid, u.Factor.Version)
	if in.Action == "send-factor-email" {
		if u.Factor.Email == "" {
			return out, invalidFactor()
		}
		return out, s.sendFactorEmail(ctx, u, settingsMail, scope, u.Factor.Email)
	}
	if in.Action != "confirm" {
		if e = s.manageReauth(ctx, u, sid, in); e != nil {
			return out, e
		}
	}
	switch in.Action {
	case "email":
		return out, nil
	case "enroll", "enroll-email":
		if in.Action == "enroll" && u.Factor.Secret != "" || in.Action == "enroll-email" && u.Factor.Email == u.Email {
			return out, staleFactor()
		}
		if out.Enabled {
			state, _, err := s.consumeMethod(ctx, u, in.Code, in.UseEmail, settingsMail, scope)
			if err != nil {
				return out, err
			}
			if err = s.commitFactor(ctx, u, state); err != nil {
				return out, err
			}
			state.Version = u.Factor.Version + 1
			u.Factor = state
		}
		if in.Action == "enroll-email" {
			out.Ticket = s.sealTicket("enroll", u, factorTicket{Session: sid, Email: u.Email})
			return out, s.sendFactorEmail(ctx, u, enrollMail, hashToken(out.Ticket), u.Email)
		}
		seed := randomBase32(20)
		out.Ticket = s.ticket("enroll", u, sid, seed)
		uri := "otpauth://totp/Snapyshops:" + url.PathEscape(u.Email) + "?" + url.Values{"secret": {seed}, "issuer": {"Snapyshops"}, "digits": {"6"}, "period": {"30"}, "algorithm": {"SHA1"}}.Encode()
		png, e := qrcode.Encode(uri, qrcode.Medium, 256)
		if e != nil {
			return out, e
		}
		out.QR = "data:image/png;base64," + base64.StdEncoding.EncodeToString(png)
		out.Key = seed
		return out, nil
	case "confirm":
		t, e := s.readTicket("enroll", in.Ticket)
		if e != nil {
			return out, e
		}
		if !t.matches(u) || sid != t.Session {
			return out, staleFactor()
		}
		state := u.Factor
		if t.Email != "" {
			if t.Email != u.Email {
				return out, staleFactor()
			}
			if e = s.verifyFactorEmail(ctx, u, enrollMail, hashToken(in.Ticket), u.Email, in.Code); e != nil {
				return out, e
			}
			state.Email = u.Email
		} else {
			seed, err := base32OTP.DecodeString(t.Seed)
			if err != nil {
				return out, staleFactor()
			}
			step, ok := matchStep(seed, in.Code, s.now(), 0)
			if !ok {
				return out, invalidFactor()
			}
			state.Secret = s.factor.seal("seed:"+id, seed)
			state.LastStep = step
		}
		if !out.Enabled {
			out.Codes, state.Recovery = recoverySet()
		}
		if e = s.commitFactor(ctx, u, state); e != nil {
			return out, e
		}
		action := "enabled"
		if out.Enabled {
			action = "updated with another verification method"
		}
		s.factorNotice(ctx, u, action)
		out.Enabled = true
		out.Remaining = len(state.Recovery)
		out.FactorMethods = FactorMethods{Email: state.Email != "", Authenticator: state.Secret != ""}
		return out, nil
	case "disable", "regenerate":
		state, _, e := s.consumeMethod(ctx, u, in.Code, in.UseEmail, settingsMail, scope)
		if e != nil {
			return out, e
		}
		action := "disabled"
		if in.Action == "disable" {
			state = models.FactorState{}
		} else {
			action = "updated with new recovery codes"
			out.Codes, state.Recovery = recoverySet()
		}
		if e = s.commitFactor(ctx, u, state); e != nil {
			return FactorResult{}, e
		}
		out.Enabled = state.Enabled()
		out.FactorMethods = FactorMethods{Email: state.Email != "", Authenticator: state.Secret != ""}
		out.Remaining = len(state.Recovery)
		s.factorNotice(ctx, u, action)
		return out, nil
	default:
		return out, invalidFactor()
	}
}
func (s *AuthService) factorNotice(ctx context.Context, u *models.User, action string) {
	title := "Two-step verification " + action
	body := "Two-step verification was " + action + " for your Snapyshops account."
	if s.notifs != nil {
		notice, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		if err := s.notifs.Create(notice, &models.Notification{ID: models.NewID(), Title: title, Body: body, Level: models.NotificationSuccess, Audience: models.NotificationAudienceSelected, RecipientIDs: []string{u.ID}, CreatedBy: systemSender, CreatedAt: s.now()}); err != nil {
			slog.Warn("two-step notification failed", "userId", u.ID)
		}
	}
	if s.mail != nil {
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			details := body + " If you made this change, no action is needed. Otherwise, review your devices and change your password from your account settings."
			if e := s.mail.Send(ctx, u.Email, title, "", details); e != nil {
				slog.Warn("two-step email failed", "userId", u.ID)
			}
		}()
	}
}
