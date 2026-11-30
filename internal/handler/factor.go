package handler

import (
	"errors"
	"net/http"
	"shopbd/backend/internal/apperr"
	"shopbd/backend/internal/httpx"
	"shopbd/backend/internal/middleware"
	"shopbd/backend/internal/service"
)

const factorCookieName = "snappy_two_step"

func (h *AuthHandler) setFactorCookie(w http.ResponseWriter, value string, age int) {
	http.SetCookie(w, &http.Cookie{Name: factorCookieName, Value: value, Path: httpx.RefreshCookiePath + "/two-step/login", Domain: h.Cookies.Domain, Secure: h.Cookies.Secure, HttpOnly: true, SameSite: http.SameSiteLaxMode, MaxAge: age})
	w.Header().Set("Cache-Control", "no-store")
}
func (h *AuthHandler) factorCookie(w http.ResponseWriter, err error) bool {
	var required *service.FactorRequired
	if !errors.As(err, &required) {
		return false
	}
	h.setFactorCookie(w, required.Ticket, 300)
	return true
}
func writeFactorRequired(w http.ResponseWriter) {
	httpx.WriteJSON(w, http.StatusAccepted, map[string]bool{"twoStepRequired": true})
}
func (h *AuthHandler) factorResponse(w http.ResponseWriter, err error) bool {
	if !h.factorCookie(w, err) {
		return false
	}
	writeFactorRequired(w)
	return true
}
func (h *AuthHandler) FactorSettings(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	c, ok := middleware.ClaimsFrom(r.Context())
	if !ok {
		h.fail(w, r, apperr.Unauthenticated("Sign in again"))
		return
	}
	var in service.FactorInput
	if r.Method == "GET" {
		in.Action = "status"
	} else if e := httpx.DecodeJSON(w, r, &in, 4096); e != nil {
		h.fail(w, r, e)
		return
	}
	out, e := h.Svc.FactorSettings(r.Context(), c.UserID, c.SessionID, in)
	if e != nil {
		h.fail(w, r, e)
		return
	}
	httpx.WriteJSON(w, 200, out)
}
func (h *AuthHandler) VerifyFactor(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	ck, e := r.Cookie(factorCookieName)
	if e != nil {
		h.fail(w, r, apperr.Unauthenticated("Sign in again to start verification."))
		return
	}
	var in struct {
		Code     string
		Recover  bool
		UseEmail bool
		Action   string
	}
	if r.Method != "GET" {
		if e = httpx.DecodeJSON(w, r, &in, 4096); e != nil {
			h.fail(w, r, e)
			return
		}
	}
	if r.Method == "GET" || in.Action == "send-email" {
		methods, err := h.Svc.LoginFactorMethods(r.Context(), ck.Value, in.Action == "send-email")
		if err != nil {
			h.fail(w, r, err)
			return
		}
		httpx.WriteJSON(w, 200, methods)
		return
	}
	u, pair, e := h.Svc.CompleteFactorWithMethod(r.Context(), ck.Value, in.Code, in.Recover, in.UseEmail)
	if e != nil {
		h.fail(w, r, e)
		return
	}
	h.setFactorCookie(w, "", -1)
	h.setAuthCookies(w, pair)
	httpx.WriteJSON(w, 200, userResponse{User: toUserDTO(u, h.lookupStoreSlug(r.Context(), u))})
}
