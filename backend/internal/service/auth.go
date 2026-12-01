// Package service contains business logic. It depends on repository
// interfaces only, never on HTTP or the database driver.
package service

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"html"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"shopbd/backend/internal/apperr"
	"shopbd/backend/internal/mailer"
	"shopbd/backend/internal/models"
	"shopbd/backend/internal/password"
	"shopbd/backend/internal/repository"
	"shopbd/backend/internal/validation"
)

const jwtIssuer = "shopbd-api"

type AuthConfig struct {
	JWTSecret  []byte
	AccessTTL  time.Duration
	RefreshTTL time.Duration
}

// TokenPair is what a successful authentication produces.
type TokenPair struct {
	Access           string
	AccessExpiresAt  time.Time
	Refresh          string
	RefreshExpiresAt time.Time
	// SessionID is the session these tokens belong to.
	SessionID string
	// DeviceID, when not "", is a new device cookie the handler must set
	// (the browser did not have one yet).
	DeviceID string
}

// Claims are the verified contents of an access token.
type Claims struct {
	UserID    string
	Role      models.Role
	SessionID string // "" only for tokens issued before sessions existed
}

type accessClaims struct {
	CredentialVersion string `json:"cv,omitempty"`
	Role              string `json:"role"`
	SessionID         string `json:"sid,omitempty"`
	jwt.RegisteredClaims
}

type AuthService struct {
	factor    *factorRuntime
	users     repository.UserRepository
	tokens    repository.TokenRepository
	hasher    *password.Hasher
	cfg       AuthConfig
	now       func() time.Time
	dummyHash string
	verifier  EmailVerifier
	notifs    repository.NotificationRepository // nil = no welcome notification
	mail      mailer.Mailer                     // nil = no welcome email
	siteURL   string                            // public address of the website, for the email button
	sess      *sessionRuntime                   // nil = session tracking off (unit tests only)
}

func NewAuthService(users repository.UserRepository, tokens repository.TokenRepository, hasher *password.Hasher, cfg AuthConfig) (*AuthService, error) {
	if len(cfg.JWTSecret) < 32 {
		return nil, errors.New("auth: JWT secret must be at least 32 bytes")
	}
	// A hash of a throwaway value lets login do the same amount of work when
	// the email does not exist, so response time does not reveal accounts.
	dummy, err := hasher.Hash("shopbd-timing-equalizer")
	if err != nil {
		return nil, err
	}
	return &AuthService{users: users, tokens: tokens, hasher: hasher, cfg: cfg, now: time.Now, dummyHash: dummy}, nil
}

// SetEmailVerifier turns on the "email must be verified" rule for sign-up.
// Without it (as in most unit tests) registration does not check the email.
func (s *AuthService) SetEmailVerifier(v EmailVerifier) { s.verifier = v }

// SetWelcomeNotifier turns on the "Welcome" bell notification that every new
// account (email sign-up or first Google/Apple sign-in) receives instantly.
func (s *AuthService) SetWelcomeNotifier(n repository.NotificationRepository) { s.notifs = n }

// SetWelcomeMailer turns on the welcome email for new accounts. siteURL is the
// public address of the website (used for the button in the email).
func (s *AuthService) SetWelcomeMailer(m mailer.Mailer, siteURL string) {
	s.mail = m
	s.siteURL = strings.TrimRight(strings.TrimSpace(siteURL), "/")
}

// sendWelcome gives a brand-new account its welcome notification and its
// welcome email. Neither can fail the sign-up: the account already exists, so
// a problem is only logged. The email is sent in the background.
func (s *AuthService) sendWelcome(ctx context.Context, u *models.User) {
	first := ""
	if f := strings.Fields(u.Name); len(f) > 0 {
		first = f[0]
	}
	if r := []rune(first); len(r) > 40 {
		first = string(r[:40])
	}
	seller := u.Role == models.RoleSeller

	if s.notifs != nil {
		title, body := "Welcome to Snapyshops!", "Your account is ready. Browse stores, place orders and track them from My orders. Once an order is delivered you can leave a review."
		if seller {
			body = "Your seller account is ready. Set up your store, add your products and start selling. We will notify you here when you get orders and reviews."
		}
		if first != "" {
			title = "Welcome to Snapyshops, " + first + "!"
		}
		bg, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		err := s.notifs.Create(bg, &models.Notification{
			ID: models.NewID(), Title: title, Body: body, Level: models.NotificationSuccess,
			Audience: models.NotificationAudienceSelected, RecipientIDs: []string{u.ID},
			CreatedBy: systemSender, CreatedAt: u.CreatedAt,
		})
		cancel()
		if err != nil {
			slog.Warn("welcome notification failed", "userId", u.ID, "error", err.Error())
		}
	}

	if s.mail != nil && u.Email != "" {
		subject, htmlBody, textBody := welcomeEmail(first, seller, s.siteURL)
		to, id := u.Email, u.ID
		go func() {
			mctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			if err := s.mail.Send(mctx, to, subject, htmlBody, textBody); err != nil {
				slog.Warn("welcome email failed", "userId", id, "error", err.Error())
			}
		}()
	}
}

// welcomeEmail builds the welcome message (HTML + plain text).
func welcomeEmail(first string, seller bool, siteURL string) (subject, htmlBody, textBody string) {
	hello := "Hi there,"
	if first != "" {
		hello = "Hi " + first + ","
	}
	intro := "Thanks for joining Snapyshops. Your account is ready: browse stores, place orders and track every delivery from My orders. After an order arrives you can leave a review to help other shoppers."
	button, link := "Start shopping", siteURL
	if seller {
		intro = "Thanks for joining Snapyshops as a seller. Your account is ready: add your products, design your store and start selling. We will let you know as soon as you get your first order or review."
		button, link = "Open your dashboard", ""
		if siteURL != "" {
			link = siteURL + "/seller/dashboard"
		}
	}
	subject = "Welcome to Snapyshops"

	textBody = hello + "\r\n\r\n" + intro + "\r\n\r\n"
	if link != "" {
		textBody += button + ": " + link + "\r\n\r\n"
	}
	textBody += "— Snapyshops"

	btn := ""
	if link != "" {
		btn = fmt.Sprintf(`<p style="margin:24px 0 0"><a href="%s" style="display:inline-block;background:#0C68F6;color:#ffffff;text-decoration:none;font-size:14px;font-weight:bold;padding:12px 22px;border-radius:999px">%s</a></p>`, html.EscapeString(link), button)
	}
	htmlBody = fmt.Sprintf(`<div style="font-family:Arial,Helvetica,sans-serif;max-width:480px;margin:0 auto;padding:24px;color:#17233a">
<h1 style="font-size:22px;margin:0 0 12px">Welcome to Snapyshops</h1>
<p style="font-size:15px;line-height:1.6;margin:0 0 12px">%s</p>
<p style="font-size:15px;line-height:1.6;margin:0">%s</p>%s
<p style="font-size:12px;color:#8a94a6;margin:28px 0 0">You are receiving this email because you created a Snapyshops account. Please do not reply to this message.</p>
</div>`, html.EscapeString(hello), html.EscapeString(intro), btn)
	return subject, htmlBody, textBody
}

// WithClock replaces the time source (tests only).
func (s *AuthService) WithClock(now func() time.Time) *AuthService {
	s.now = now
	return s
}

func (s *AuthService) AccessTTL() time.Duration  { return s.cfg.AccessTTL }
func (s *AuthService) RefreshTTL() time.Duration { return s.cfg.RefreshTTL }

func (s *AuthService) Register(ctx context.Context, in validation.RegisterInput) (*models.User, *TokenPair, error) {
	in, errs := validation.ValidateRegister(in)
	if err := errs.Err(); err != nil {
		return nil, nil, err
	}
	// Checked before hashing the password so an unverified request is cheap.
	if s.verifier != nil {
		if err := s.verifier.CheckToken(in.VerificationToken, in.Email); err != nil {
			return nil, nil, err
		}
	}
	hash, err := s.hasher.Hash(in.Password)
	if err != nil {
		return nil, nil, err
	}
	now := s.now()
	u := &models.User{
		ID:                models.NewID(),
		Name:              in.Name,
		Email:             in.Email,
		EmailVerified:     s.verifier != nil,
		PasswordHash:      hash,
		PasswordChangedAt: &now,
		Role:              models.Role(in.Role),
		Status:            models.StatusActive,
		CreatedAt:         now,
		UpdatedAt:         now,
	}
	if err := s.users.Create(ctx, u); err != nil {
		if errors.Is(err, repository.ErrDuplicateEmail) {
			return nil, nil, apperr.Conflict(apperr.CodeEmailTaken, "An account with this email already exists", "email")
		}
		return nil, nil, err
	}
	s.sendWelcome(ctx, u)
	pair, err := s.startSession(ctx, u)
	if err != nil {
		return nil, nil, err
	}
	return u, pair, nil
}

func (s *AuthService) Login(ctx context.Context, in validation.LoginInput) (*models.User, *TokenPair, error) {
	in, errs := validation.ValidateLogin(in)
	if err := errs.Err(); err != nil {
		return nil, nil, err
	}
	u, err := s.users.FindByEmail(ctx, in.Email)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			_, _ = s.hasher.Verify(in.Password, s.dummyHash)
			return nil, nil, apperr.InvalidCredentials()
		}
		return nil, nil, err
	}
	// Accounts created with Google / Apple have no password. Treat them like a
	// wrong password (same timing) instead of failing on an empty hash.
	if u.PasswordHash == "" {
		_, _ = s.hasher.Verify(in.Password, s.dummyHash)
		return nil, nil, apperr.InvalidCredentials()
	}
	ok, err := s.hasher.Verify(in.Password, u.PasswordHash)
	if err != nil {
		return nil, nil, err
	}
	if !ok {
		return nil, nil, apperr.InvalidCredentials()
	}
	if u.Status != models.StatusActive {
		return nil, nil, apperr.AccountSuspended()
	}
	pair, err := s.primaryVerified(ctx, u)
	if err != nil {
		return nil, nil, err
	}
	return u, pair, nil
}

// Refresh rotates a refresh token. Presenting a token that was already used
// is treated as theft: the whole token family (= the session) is revoked.
// The new tokens keep the session ID, and the session's expiry slides
// forward to the new refresh token's.
func (s *AuthService) Refresh(ctx context.Context, raw string) (*models.User, *TokenPair, error) {
	if raw == "" {
		return nil, nil, apperr.Unauthenticated("Missing refresh token")
	}
	rt, err := s.tokens.FindByHash(ctx, hashToken(raw))
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return nil, nil, apperr.Unauthenticated("Invalid refresh token")
		}
		return nil, nil, err
	}
	now := s.now()
	if rt.RevokedAt != nil {
		if err := s.tokens.RevokeFamily(ctx, rt.FamilyID, now); err != nil {
			return nil, nil, err
		}
		s.endFamilySession(ctx, rt, models.SessionRevokedReuse)
		return nil, nil, apperr.TokenReused()
	}
	if !rt.ExpiresAt.After(now) {
		return nil, nil, apperr.Unauthenticated("Refresh token expired")
	}
	u, err := s.users.FindByID(ctx, rt.UserID)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			_ = s.tokens.RevokeFamily(ctx, rt.FamilyID, now)
			s.endFamilySession(ctx, rt, models.SessionRevokedAccount)
			return nil, nil, apperr.Unauthenticated("Invalid refresh token")
		}
		return nil, nil, err
	}
	if u.Status != models.StatusActive {
		_ = s.tokens.RevokeFamily(ctx, rt.FamilyID, now)
		s.endFamilySession(ctx, rt, models.SessionRevokedAdmin)
		return nil, nil, apperr.AccountSuspended()
	}
	if rt.CredentialVersion != u.CredentialVersion {
		s.endFamilySession(ctx, rt, models.SessionRevokedCredential)
		return nil, nil, apperr.Unauthenticated("Session expired")
	}
	deviceCookie := ""
	if s.sess != nil {
		if deviceCookie, err = s.refreshSession(ctx, rt, u, now); err != nil {
			return nil, nil, err
		}
	}
	newID := models.NewID()
	claimed, err := s.tokens.Revoke(ctx, rt.ID, newID, now)
	if err != nil {
		return nil, nil, err
	}
	if !claimed {
		// Someone else already rotated this token between our read and now.
		_ = s.tokens.RevokeFamily(ctx, rt.FamilyID, now)
		s.endFamilySession(ctx, rt, models.SessionRevokedReuse)
		return nil, nil, apperr.TokenReused()
	}
	pair, err := s.issueTokens(ctx, u, rt.FamilyID, newID)
	if err != nil {
		return nil, nil, err
	}
	pair.DeviceID = deviceCookie
	if s.sess != nil {
		s.afterRefresh(ctx, rt.FamilyID, u.ID, pair, now)
	}
	return u, pair, nil
}

// endFamilySession revokes the session behind a refresh-token family (no-op
// when session tracking is off or the family has no session row).
func (s *AuthService) endFamilySession(ctx context.Context, rt *models.RefreshToken, reason string) {
	if s.sess == nil {
		return
	}
	if _, err := s.endSession(ctx, rt.FamilyID, rt.UserID, reason); err != nil {
		s.sess.log.Warn("session revoke failed", "sessionId", rt.FamilyID, "reason", reason, "error", err.Error())
	}
}

// Logout revokes the whole token family of the presented refresh token and
// its session. It is idempotent and never reveals whether the token existed.
func (s *AuthService) Logout(ctx context.Context, raw string) error {
	return s.LogoutDevice(ctx, raw, "")
}

// LogoutDevice is Logout that can also use the access token: when the refresh
// cookie is missing (or unknown), the session named in the access token is
// ended instead. An expired access token is fine here; it only ever signs
// its own session out.
func (s *AuthService) LogoutDevice(ctx context.Context, refreshRaw, accessRaw string) error {
	if refreshRaw != "" {
		rt, err := s.tokens.FindByHash(ctx, hashToken(refreshRaw))
		switch {
		case err == nil:
			if err := s.tokens.RevokeFamily(ctx, rt.FamilyID, s.now()); err != nil {
				return err
			}
			s.endFamilySession(ctx, rt, models.SessionRevokedLogout)
			return nil
		case !errors.Is(err, repository.ErrNotFound):
			return err
		}
	}
	if accessRaw == "" || s.sess == nil {
		return nil
	}
	claims, err := s.parseAccess(accessRaw, true)
	if err != nil || claims.SessionID == "" {
		return nil
	}
	_, err = s.endSession(ctx, claims.SessionID, claims.Subject, models.SessionRevokedLogout)
	return err
}

// Me returns the current, active user.
func (s *AuthService) Me(ctx context.Context, userID string) (*models.User, error) {
	u, err := s.users.FindByID(ctx, userID)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return nil, apperr.Unauthenticated("Invalid or expired session")
		}
		return nil, err
	}
	if u.Status != models.StatusActive {
		return nil, apperr.AccountSuspended()
	}
	return u, nil
}

// parseAccess verifies an access token's signature and fixed claims.
// allowExpired skips the expiry check (logout only).
func (s *AuthService) parseAccess(token string, allowExpired bool) (*accessClaims, error) {
	claims := &accessClaims{}
	now := s.now
	if allowExpired {
		// Pretend it is just after issue time; signature and issuer still count.
		now = func() time.Time { return time.Unix(0, 0) }
	}
	_, err := jwt.ParseWithClaims(token, claims,
		func(*jwt.Token) (any, error) { return s.cfg.JWTSecret, nil },
		jwt.WithValidMethods([]string{"HS256"}),
		jwt.WithIssuer(jwtIssuer),
		jwt.WithExpirationRequired(),
		jwt.WithTimeFunc(now),
		jwt.WithLeeway(5*time.Second),
	)
	if err != nil || claims.Subject == "" {
		return nil, apperr.Unauthenticated("Invalid or expired session")
	}
	return claims, nil
}

// AuthenticateAccess verifies an access token and returns its claims.
// It also re-loads the user so suspended/banned/restricted accounts are
// blocked immediately (not only at the next login), and checks the session
// the token belongs to, so a device that was signed out loses access at once
// even though its access token has not expired yet.
func (s *AuthService) AuthenticateAccess(token string) (*Claims, error) {
	claims, err := s.parseAccess(token, false)
	if err != nil {
		return nil, err
	}
	role := models.Role(claims.Role)
	switch role {
	case models.RoleBuyer, models.RoleSeller, models.RoleAdmin:
	default:
		return nil, apperr.Unauthenticated("Invalid or expired session")
	}
	ctx, cancel := context.WithTimeout(context.Background(), sessionOpTimeout)
	defer cancel()
	if s.sess != nil {
		// Tokens from before sessions existed carry no session: refuse them,
		// the client refreshes once and gets a token for its (new) session.
		if claims.SessionID == "" {
			return nil, apperr.Unauthenticated("Session expired")
		}
		if err := s.checkSession(ctx, claims.SessionID, claims.Subject); err != nil {
			return nil, err
		}
	}
	// Live status check — suspend/ban takes effect on the next request.
	u, err := s.users.FindByID(ctx, claims.Subject)
	if err != nil {
		return nil, apperr.Unauthenticated("Invalid or expired session")
	}
	if u.Status != models.StatusActive {
		return nil, apperr.AccountSuspended()
	}
	if claims.CredentialVersion != u.CredentialVersion {
		return nil, apperr.Unauthenticated("Session expired")
	}
	if s.sess != nil {
		s.touch(ctx, claims.SessionID)
	}
	// Prefer DB role (e.g. after promoting to ADMIN) over stale JWT claim.
	return &Claims{UserID: u.ID, Role: u.Role, SessionID: claims.SessionID}, nil
}

func (s *AuthService) issueTokens(ctx context.Context, u *models.User, familyID, refreshID string) (*TokenPair, error) {
	now := s.now()
	accessExp := now.Add(s.cfg.AccessTTL)
	claims := accessClaims{
		CredentialVersion: u.CredentialVersion,
		Role:              string(u.Role),
		SessionID:         familyID,
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    jwtIssuer,
			Subject:   u.ID,
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(accessExp),
			ID:        models.NewID(),
		},
	}
	access, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(s.cfg.JWTSecret)
	if err != nil {
		return nil, err
	}

	raw, err := randomToken(32)
	if err != nil {
		return nil, err
	}
	refreshExp := now.Add(s.cfg.RefreshTTL)
	rt := &models.RefreshToken{
		CredentialVersion: u.CredentialVersion,
		ID:                refreshID,
		UserID:            u.ID,
		TokenHash:         hashToken(raw),
		FamilyID:          familyID,
		ExpiresAt:         refreshExp,
		CreatedAt:         now,
	}
	if err := s.tokens.Create(ctx, rt); err != nil {
		return nil, err
	}
	return &TokenPair{Access: access, AccessExpiresAt: accessExp, Refresh: raw, RefreshExpiresAt: refreshExp, SessionID: familyID}, nil
}

// StartPasswordSession issues fresh cookies for the credential snapshot just
// committed. Every other session already fails the credential check; they are
// also marked as ended so the Devices page and the shared cache agree at once.
func (s *AuthService) StartPasswordSession(ctx context.Context, u *models.User) (*TokenPair, error) {
	pair, err := s.startSession(ctx, u)
	if err != nil {
		return nil, err
	}
	if s.sess != nil {
		if _, err := s.revokeAll(ctx, u.ID, pair.SessionID, models.SessionRevokedCredential); err != nil {
			s.sess.log.Warn("ending old sessions after password change failed", "userId", u.ID, "error", err.Error())
		}
	}
	return pair, nil
}

func randomToken(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

func hashToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

// CodeAlreadySeller is returned when a seller asks to become a seller.
const CodeAlreadySeller = "ALREADY_SELLER"

// BecomeSeller turns the signed-in BUYER into a SELLER on the same account.
// Only the role changes: the id, email, password, linked Google account,
// name and every order or other record stay as they are, so both sign-in
// methods keep reaching the same account. setup creates the shop (name and
// address) and must succeed for the upgrade to stay; if it fails, the role is
// put back to BUYER and the account is exactly as before.
func (s *AuthService) BecomeSeller(ctx context.Context, userID string, setup func(ctx context.Context) error) (*models.User, error) {
	u, err := s.users.FindByID(ctx, userID)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return nil, apperr.Unauthenticated("Invalid or expired session")
		}
		return nil, err
	}
	if u.Status != models.StatusActive {
		return nil, apperr.AccountSuspended()
	}
	switch u.Role {
	case models.RoleBuyer:
	case models.RoleSeller:
		return nil, apperr.New(http.StatusConflict, CodeAlreadySeller, "This account is already a seller")
	default:
		return nil, apperr.Forbidden("This account type cannot become a seller")
	}
	if err := s.users.UpdateRole(ctx, u.ID, models.RoleSeller); err != nil {
		return nil, err
	}
	if err := setup(ctx); err != nil {
		if rerr := s.users.UpdateRole(context.WithoutCancel(ctx), u.ID, models.RoleBuyer); rerr != nil {
			return nil, errors.Join(err, rerr)
		}
		return nil, err
	}
	u.Role = models.RoleSeller
	return u, nil
}
