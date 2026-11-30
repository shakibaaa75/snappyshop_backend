// Package handler contains the HTTP handlers.
package handler

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"shopbd/backend/internal/apperr"
	"shopbd/backend/internal/httpx"
	"shopbd/backend/internal/middleware"
	"shopbd/backend/internal/models"
	"shopbd/backend/internal/service"
	"shopbd/backend/internal/validation"
)

// UserDTO matches the frontend `User` type (plus an optional name).
type UserDTO struct {
	PasswordChangedAt *time.Time `json:"passwordChangedAt,omitempty"`
	ID                string     `json:"id"`
	Name              string     `json:"name"`
	Email             string     `json:"email"`
	Role              string     `json:"role"`
	StoreSlug         string     `json:"storeSlug,omitempty"`
	// The owner's personal profile picture (Settings > Personal information), "" = none.
	AvatarURL string `json:"avatarUrl,omitempty"`
	CreatedAt string `json:"createdAt"`
	// Sign-in methods on the account ("email", "google", "apple"), so the UI
	// can offer "add a sign-in method". It only says which exist, no secrets.
	SignInMethods []string `json:"signInMethods"`
}

type userResponse struct {
	User UserDTO `json:"user"`
}

func toUserDTO(u *models.User, storeSlug string) UserDTO {
	methods := []string{}
	if u.PasswordHash != "" {
		methods = append(methods, "email")
	}
	if u.GoogleID != "" {
		methods = append(methods, models.ProviderGoogle)
	}
	if u.AppleID != "" {
		methods = append(methods, models.ProviderApple)
	}
	return UserDTO{
		SignInMethods: methods,
		ID:            u.ID,
		Name:          u.Name,
		Email:         u.Email,
		Role:          string(u.Role),
		StoreSlug:     storeSlug,
		AvatarURL:     u.AvatarURL,
		CreatedAt:     u.CreatedAt.UTC().Format(time.RFC3339),
	}
}

// KeyLimiter limits attempts per key (a normalised email). It is satisfied by
// the in-process *middleware.KeyedLimiter and by the Redis-backed
// *ratelimit.KeyedAllow, so the login handler does not care which one runs.
type KeyLimiter interface {
	Allow(key string) (bool, time.Duration)
}

type AuthHandler struct {
	Svc          *service.AuthService
	StoreDesign  *service.StoreDesignService
	Cookies      httpx.CookieSettings
	EmailLimiter KeyLimiter
	Log          *slog.Logger
}

type registerRequest struct {
	Name              string `json:"name"`
	Email             string `json:"email"`
	Password          string `json:"password"`
	ConfirmPassword   string `json:"confirmPassword"`
	Role              string `json:"role"`
	VerificationToken string `json:"verificationToken"`
}

type loginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

func (h *AuthHandler) setAuthCookies(w http.ResponseWriter, p *service.TokenPair) {
	h.Cookies.SetSession(w, p.Access, h.Svc.AccessTTL())
	h.Cookies.SetRefresh(w, p.Refresh, h.Svc.RefreshTTL())
	if p.DeviceID != "" {
		h.Cookies.SetDevice(w, p.DeviceID)
	}
}

func (h *AuthHandler) fail(w http.ResponseWriter, r *http.Request, err error) {
	httpx.WriteError(w, r, err, h.Log)
}

// lookupStoreSlug returns the seller's store slug, or "" if they haven't
// set one up yet (or if the user isn't a seller).
func (h *AuthHandler) lookupStoreSlug(ctx context.Context, u *models.User) string {
	if h.StoreDesign == nil || u == nil || u.Role != models.RoleSeller {
		return ""
	}
	design, err := h.StoreDesign.GetDraft(ctx, u.ID)
	if err != nil || design == nil {
		return ""
	}
	slug, _ := design["storeSlug"].(string)
	return slug
}

func (h *AuthHandler) Register(w http.ResponseWriter, r *http.Request) {
	var req registerRequest
	if err := httpx.DecodeJSON(w, r, &req, httpx.MaxBodyBytes); err != nil {
		h.fail(w, r, err)
		return
	}
	u, pair, err := h.Svc.Register(r.Context(), validation.RegisterInput{
		Name: req.Name, Email: req.Email, Password: req.Password,
		ConfirmPassword: req.ConfirmPassword, Role: req.Role,
		VerificationToken: req.VerificationToken,
	})
	if err != nil {
		h.fail(w, r, err)
		return
	}
	h.setAuthCookies(w, pair)
	slug := h.lookupStoreSlug(r.Context(), u)
	httpx.WriteJSON(w, http.StatusCreated, userResponse{User: toUserDTO(u, slug)})
}

func (h *AuthHandler) Login(w http.ResponseWriter, r *http.Request) {
	var req loginRequest
	if err := httpx.DecodeJSON(w, r, &req, httpx.MaxBodyBytes); err != nil {
		h.fail(w, r, err)
		return
	}
	if h.EmailLimiter != nil {
		if key := validation.NormalizeEmail(req.Email); key != "" {
			if ok, wait := h.EmailLimiter.Allow(key); !ok {
				h.fail(w, r, apperr.RateLimited(wait))
				return
			}
		}
	}
	u, pair, err := h.Svc.Login(r.Context(), validation.LoginInput{Email: req.Email, Password: req.Password})
	if h.factorResponse(w, err) {
		return
	}
	if err != nil {
		h.fail(w, r, err)
		return
	}
	h.setAuthCookies(w, pair)
	slug := h.lookupStoreSlug(r.Context(), u)
	httpx.WriteJSON(w, http.StatusOK, userResponse{User: toUserDTO(u, slug)})
}

func (h *AuthHandler) Refresh(w http.ResponseWriter, r *http.Request) {
	raw := ""
	if c, err := r.Cookie(httpx.RefreshCookie); err == nil {
		raw = c.Value
	}
	u, pair, err := h.Svc.Refresh(r.Context(), raw)
	if err != nil {
		var ae *apperr.Error
		if errors.As(err, &ae) && (ae.Status == http.StatusUnauthorized || ae.Status == http.StatusForbidden) {
			h.Cookies.Clear(w)
		}
		h.fail(w, r, err)
		return
	}
	h.setAuthCookies(w, pair)
	slug := h.lookupStoreSlug(r.Context(), u)
	httpx.WriteJSON(w, http.StatusOK, userResponse{User: toUserDTO(u, slug)})
}

// Logout ends this device's session. It uses the refresh cookie and, when
// that is missing, the session named in the access cookie.
func (h *AuthHandler) Logout(w http.ResponseWriter, r *http.Request) {
	raw, access := "", ""
	if c, err := r.Cookie(httpx.RefreshCookie); err == nil {
		raw = c.Value
	}
	if c, err := r.Cookie(httpx.SessionCookie); err == nil {
		access = c.Value
	}
	if err := h.Svc.LogoutDevice(r.Context(), raw, access); err != nil {
		h.fail(w, r, err)
		return
	}
	h.Cookies.Clear(w)
	h.setFactorCookie(w, "", -1)
	w.WriteHeader(http.StatusNoContent)
}

func (h *AuthHandler) Me(w http.ResponseWriter, r *http.Request) {
	claims, ok := middleware.ClaimsFrom(r.Context())
	if !ok {
		h.fail(w, r, apperr.Unauthenticated("Authentication required"))
		return
	}
	u, err := h.Svc.Me(r.Context(), claims.UserID)
	if err != nil {
		h.Cookies.Clear(w)
		h.fail(w, r, err)
		return
	}
	slug := h.lookupStoreSlug(r.Context(), u)
	dto := toUserDTO(u, slug)
	dto.PasswordChangedAt = u.PasswordChangedAt
	httpx.WriteJSON(w, http.StatusOK, userResponse{User: dto})
}

type becomeSellerRequest struct {
	StoreName string `json:"storeName"`
	StoreSlug string `json:"storeSlug"`
}

// BecomeSeller (POST /auth/become-seller, signed in as a buyer) upgrades the
// same account to a seller. The shop name and address are required, because
// a seller cannot exist without them; they are checked before anything
// changes. The session stays valid and the user lands on the seller dashboard.
func (h *AuthHandler) BecomeSeller(w http.ResponseWriter, r *http.Request) {
	claims, ok := middleware.ClaimsFrom(r.Context())
	if !ok {
		h.fail(w, r, apperr.Unauthenticated("Authentication required"))
		return
	}
	if h.StoreDesign == nil {
		h.fail(w, r, apperr.NotFound())
		return
	}
	var req becomeSellerRequest
	if err := httpx.DecodeJSON(w, r, &req, httpx.MaxBodyBytes); err != nil {
		h.fail(w, r, err)
		return
	}
	name, slug, err := h.StoreDesign.CheckNewStore(r.Context(), claims.UserID, req.StoreName, req.StoreSlug)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	u, err := h.Svc.BecomeSeller(r.Context(), claims.UserID, func(ctx context.Context) error {
		return h.StoreDesign.SaveDraft(ctx, claims.UserID, map[string]any{
			"storeName": name,
			"storeSlug": slug,
		})
	})
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, userResponse{User: toUserDTO(u, slug)})
}
