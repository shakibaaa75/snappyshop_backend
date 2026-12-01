package service

import (
	"context"
	"errors"
	"time"

	"shopbd/backend/internal/apperr"
	"shopbd/backend/internal/mailer"
	"shopbd/backend/internal/models"
	"shopbd/backend/internal/otp"
)

type FactorMethods struct {
	Email         bool `json:"email"`
	Authenticator bool `json:"authenticator"`
}

func factorMethods(u *models.User) FactorMethods {
	return FactorMethods{Email: u.Factor.Email != "", Authenticator: u.Factor.Secret != ""}
}

const (
	loginMail    otp.Purpose = "factor_login"
	settingsMail otp.Purpose = "factor_settings"
	enrollMail   otp.Purpose = "factor_enroll"
)

func (s *AuthService) sendFactorEmail(ctx context.Context, u *models.User, p otp.Purpose, scope, to string) error {
	if to == "" || !mailer.Configured(s.mail) {
		return apperr.EmailNotConfigured()
	}
	ok, wait, err := s.factor.limits.Hit(ctx, "factor:mail:"+u.ID, 6, 10*time.Minute)
	if err != nil {
		return apperr.OTPStoreUnavailable()
	}
	if !ok {
		return apperr.RateLimited(wait)
	}
	subject := u.ID + ":" + scope
	code, err := otp.NewCode()
	if err != nil {
		return err
	}
	hash := otp.Hash(s.cfg.JWTSecret, p, subject, to, code)
	if err = s.factor.limits.Issue(ctx, p, subject, to, hash, factorTTL, time.Minute); err != nil {
		var cool *otp.CooldownError
		if errors.As(err, &cool) {
			return apperr.RateLimited(cool.Wait)
		}
		return apperr.OTPStoreUnavailable()
	}
	title := "Confirm your Snapyshops sign-in"
	if p == settingsMail {
		title = "Confirm your Snapyshops security change"
	} else if p == enrollMail {
		title = "Enable email verification for Snapyshops"
	}
	body := title + ". Your six-digit code is " + code + ". It expires in five minutes. Enter it only on the Snapyshops screen where you started this request. If you did not request it, leave the code unused."
	return s.mail.Send(ctx, to, title, mailer.CodeBody(title, "Enter the code to complete this account verification step.", code, "five minutes"), body)
}
func (s *AuthService) verifyFactorEmail(ctx context.Context, u *models.User, p otp.Purpose, scope, to, code string) error {
	subject := u.ID + ":" + scope
	target, err := s.factor.limits.Verify(ctx, p, subject, otp.Hash(s.cfg.JWTSecret, p, subject, to, code), 5)
	if err != nil && !errors.Is(err, otp.ErrInvalid) && !errors.Is(err, otp.ErrNotFound) && !errors.Is(err, otp.ErrTooManyAttempts) {
		return apperr.OTPStoreUnavailable()
	}
	if err != nil || target != to {
		return invalidFactor()
	}
	return nil
}
func (s *AuthService) consumeMethod(ctx context.Context, u *models.User, code string, email bool, p otp.Purpose, scope string) (models.FactorState, bool, error) {
	if !email || !otp.IsSixDigits(code) {
		return s.consume(u, code)
	}
	if u.Factor.Email == "" {
		return u.Factor, false, invalidFactor()
	}
	return u.Factor, false, s.verifyFactorEmail(ctx, u, p, scope, u.Factor.Email, code)
}
func (s *AuthService) LoginFactorMethods(ctx context.Context, raw string, send bool) (FactorMethods, error) {
	t, err := s.readTicket("login", raw)
	if err != nil {
		return FactorMethods{}, err
	}
	u, err := s.Me(ctx, t.User)
	if err != nil {
		return FactorMethods{}, err
	}
	if !t.matches(u) {
		return FactorMethods{}, staleFactor()
	}
	if send {
		if u.Factor.Email == "" {
			return FactorMethods{}, invalidFactor()
		}
		err = s.sendFactorEmail(ctx, u, loginMail, hashToken(raw), u.Factor.Email)
	}
	return factorMethods(u), err
}
