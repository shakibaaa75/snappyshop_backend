package handler

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"time"

	"github.com/go-chi/chi/v5"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"

	"shopbd/backend/internal/apperr"
	"shopbd/backend/internal/database"
	"shopbd/backend/internal/httpx"
	"shopbd/backend/internal/team"
)

func invalidInvitation() error {
	return apperr.New(http.StatusNotFound, "INVITATION_INVALID", "This invitation is invalid or has expired. Ask the store owner to send a new one.")
}

// invitation resolves a pending invitation from the two parts of its link
// without needing a signed-in user. It applies the same validity rules as
// accept: the token matches an unexpired invite, the store owner is active
// and the person who sent it may still grant that role. Every failure looks
// the same to the caller.
func (h Teams) invitation(ctx context.Context, store, token string) (team.Team, int, team.Invitation, error) {
	var none team.Team
	if len(token) != 43 || store == "" || len(store) > 64 {
		return none, 0, team.Invitation{}, invalidInvitation()
	}
	if err := h.activeOwner(ctx, store); err != nil {
		var ae *apperr.Error
		if errors.As(err, &ae) {
			return none, 0, team.Invitation{}, invalidInvitation()
		}
		return none, 0, team.Invitation{}, err
	}
	t, err := h.load(ctx, store)
	if err != nil {
		return none, 0, team.Invitation{}, err
	}
	digest := tokenDigest(token)
	idx := slices.IndexFunc(t.Invites, func(i team.Invitation) bool { return i.Digest == digest && i.Expires.After(time.Now()) })
	if idx < 0 {
		return none, 0, team.Invitation{}, invalidInvitation()
	}
	i := t.Invites[idx]
	issuer, ok := t.Access(i.Inviter)
	if !ok || !issuer.Can("team.invite") || !i.Grant.Valid() || !issuer.Covers(i.Grant) {
		return none, 0, team.Invitation{}, invalidInvitation()
	}
	return t, idx, i, nil
}

func roleLabel(g team.Grant) string {
	if g.Role == team.Custom {
		return g.Name
	}
	return g.Role
}

func (h Teams) accountExists(ctx context.Context, email string) (bool, error) {
	err := h.DB.Collection(database.UsersCollection).FindOne(ctx, bson.M{"email": email}, options.FindOne().SetProjection(bson.M{"_id": 1})).Err()
	if errors.Is(err, mongo.ErrNoDocuments) {
		return false, nil
	}
	return err == nil, err
}

// Preview tells the invitation page what it is about to accept. It is public
// because the invitee may not have an account yet. The token travels in the
// body, never the URL, so it stays out of access logs.
func (h Teams) Preview(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Token string `json:"token"`
	}
	if err := httpx.DecodeJSON(w, r, &in, 1024); err != nil {
		httpx.WriteError(w, r, err, h.Log)
		return
	}
	ctx := r.Context()
	store := chi.URLParam(r, "store")
	_, _, i, err := h.invitation(ctx, store, in.Token)
	if err != nil {
		httpx.WriteError(w, r, err, h.Log)
		return
	}
	s, err := h.store(ctx, bson.M{"sellerId": store})
	if err != nil {
		httpx.WriteError(w, r, invalidInvitation(), h.Log)
		return
	}
	exists, err := h.accountExists(ctx, i.Email)
	if err != nil {
		httpx.WriteError(w, r, err, h.Log)
		return
	}
	httpx.WriteJSON(w, 200, map[string]any{
		"store": s.Name, "email": i.Email, "role": roleLabel(i.Grant),
		"permissions": i.Grant.Rights(), "accountExists": exists,
	})
}

// Signup lets an invitee who has no account choose a name and password,
// joins them to the store with the invited role and signs them in. The
// account is created for the invited address only, taken from the invitation
// and never from the request.
func (h Teams) Signup(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Token           string `json:"token"`
		Name            string `json:"name"`
		Password        string `json:"password"`
		ConfirmPassword string `json:"confirmPassword"`
	}
	if err := httpx.DecodeJSON(w, r, &in, 4096); err != nil {
		httpx.WriteError(w, r, err, h.Log)
		return
	}
	if h.Auth == nil {
		httpx.WriteError(w, r, apperr.New(http.StatusServiceUnavailable, "SIGNUP_UNAVAILABLE", "Sign-up is unavailable"), h.Log)
		return
	}
	ctx := r.Context()
	store := chi.URLParam(r, "store")
	t, idx, i, err := h.invitation(ctx, store, in.Token)
	if err != nil {
		httpx.WriteError(w, r, err, h.Log)
		return
	}
	exists, err := h.accountExists(ctx, i.Email)
	if err != nil {
		httpx.WriteError(w, r, err, h.Log)
		return
	}
	if exists {
		httpx.WriteError(w, r, apperr.Conflict(apperr.CodeEmailTaken, "An account with this email already exists. Sign in to accept the invitation.", ""), h.Log)
		return
	}
	limit, err := h.limit(ctx, store)
	if err != nil {
		httpx.WriteError(w, r, err, h.Log)
		return
	}
	if len(t.Members) >= limit {
		httpx.WriteError(w, r, apperr.Forbidden("Team member limit reached"), h.Log)
		return
	}
	s, err := h.store(ctx, bson.M{"sellerId": store})
	if err != nil {
		httpx.WriteError(w, r, invalidInvitation(), h.Log)
		return
	}
	user, err := h.Auth.CreateInvitedUser(ctx, in.Name, i.Email, in.Password, in.ConfirmPassword)
	if err != nil {
		httpx.WriteError(w, r, err, h.Log)
		return
	}
	if err = h.commitJoin(ctx, store, t, idx, i, tokenDigest(in.Token), user.ID); err != nil {
		// The account exists now; the invitee can sign in and accept again
		// while the invitation is still valid.
		httpx.WriteError(w, r, err, h.Log)
		return
	}
	pair, err := h.Auth.OpenSession(ctx, user)
	if err != nil {
		httpx.WriteError(w, r, err, h.Log)
		return
	}
	h.Cookies.SetSession(w, pair.Access, h.Auth.AccessTTL())
	h.Cookies.SetRefresh(w, pair.Refresh, h.Auth.RefreshTTL())
	if pair.DeviceID != "" {
		h.Cookies.SetDevice(w, pair.DeviceID)
	}
	httpx.WriteJSON(w, 200, map[string]string{"slug": s.Slug})
}
