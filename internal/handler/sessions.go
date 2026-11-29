package handler

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"shopbd/backend/internal/apperr"
	"shopbd/backend/internal/httpx"
	"shopbd/backend/internal/middleware"
	"shopbd/backend/internal/service"
)

type sessionsResponse struct {
	Sessions []service.SessionView `json:"sessions"`
	// ActivityIntervalSeconds is how stale "last active" may be (it is
	// written at most this often), so the UI can word it honestly.
	ActivityIntervalSeconds int `json:"activityIntervalSeconds"`
}

// ListSessions (GET /auth/sessions) lists the devices signed in to the
// caller's account. The device making the request is marked current.
func (h *AuthHandler) ListSessions(w http.ResponseWriter, r *http.Request) {
	claims, ok := middleware.ClaimsFrom(r.Context())
	if !ok {
		h.fail(w, r, apperr.Unauthenticated("Authentication required"))
		return
	}
	list, err := h.Svc.ListSessions(r.Context(), claims.UserID, claims.SessionID)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, sessionsResponse{
		Sessions:                list,
		ActivityIntervalSeconds: int(h.Svc.ActivityInterval().Seconds()),
	})
}

// RevokeSession (DELETE /auth/sessions/{id}) signs one device out. The
// device loses access on its very next request. Signing out the current
// device also clears this browser's cookies.
func (h *AuthHandler) RevokeSession(w http.ResponseWriter, r *http.Request) {
	claims, ok := middleware.ClaimsFrom(r.Context())
	if !ok {
		h.fail(w, r, apperr.Unauthenticated("Authentication required"))
		return
	}
	id := chi.URLParam(r, "id")
	if err := h.Svc.RevokeSession(r.Context(), claims.UserID, id); err != nil {
		h.fail(w, r, err)
		return
	}
	if id == claims.SessionID {
		h.Cookies.Clear(w)
	}
	w.WriteHeader(http.StatusNoContent)
}

// RevokeOtherSessions (POST /auth/sessions/revoke-others) signs out every
// device except the one making the request.
func (h *AuthHandler) RevokeOtherSessions(w http.ResponseWriter, r *http.Request) {
	claims, ok := middleware.ClaimsFrom(r.Context())
	if !ok {
		h.fail(w, r, apperr.Unauthenticated("Authentication required"))
		return
	}
	n, err := h.Svc.RevokeOtherSessions(r.Context(), claims.UserID, claims.SessionID)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]int{"revoked": n})
}
