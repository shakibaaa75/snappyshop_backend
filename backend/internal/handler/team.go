package handler

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"html"
	"log/slog"
	"net/http"
	"net/mail"
	"shopbd/backend/internal/cache"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"

	"shopbd/backend/internal/apperr"
	"shopbd/backend/internal/database"
	"shopbd/backend/internal/httpx"
	"shopbd/backend/internal/mailer"
	"shopbd/backend/internal/middleware"
	"shopbd/backend/internal/models"
	"shopbd/backend/internal/plans"
	"shopbd/backend/internal/service"
	"shopbd/backend/internal/team"
)

type Teams struct {
	Cache    *cache.Cache
	DB       *mongo.Database
	Plans    *service.SubscriptionService
	Mail     mailer.Mailer
	Frontend string
	Log      *slog.Logger
	// Auth and Cookies are only needed by Signup, which creates an account
	// and signs the invitee in.
	Auth    *service.AuthService
	Cookies httpx.CookieSettings
}
type teamStore struct {
	ID          string    `bson:"sellerId" json:"id"`
	Slug        string    `bson:"slug" json:"slug"`
	Name        string    `bson:"storeName" json:"name"`
	Created     time.Time `bson:"createdAt" json:"-"`
	Role        string    `bson:"-" json:"role"`
	Permissions []string  `bson:"-" json:"permissions"`
}

func denied() error                    { return apperr.Forbidden("You do not have access to this store action") }
func (h Teams) col() *mongo.Collection { return h.DB.Collection("store_teams") }
func (h Teams) load(ctx context.Context, id string) (team.Team, error) {
	t := team.Team{Store: id}
	err := h.col().FindOne(ctx, bson.M{"_id": id}).Decode(&t)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return t, nil
	}
	return t, err
}
func (h Teams) store(ctx context.Context, filter bson.M) (s teamStore, err error) {
	err = h.DB.Collection(database.StoreDesignsCollection).FindOne(ctx, filter, options.FindOne().SetProjection(bson.M{"sellerId": 1, "slug": 1, "storeName": 1, "createdAt": 1}).SetSort(bson.D{{Key: "updatedAt", Value: -1}})).Decode(&s)
	if errors.Is(err, mongo.ErrNoDocuments) {
		err = denied()
	}
	return
}
func (h Teams) activeOwner(ctx context.Context, id string) error {
	err := h.DB.Collection(database.UsersCollection).FindOne(ctx, bson.M{"_id": id, "role": models.RoleSeller, "status": models.StatusActive}, options.FindOne().SetProjection(bson.M{"_id": 1})).Err()
	if errors.Is(err, mongo.ErrNoDocuments) {
		return denied()
	}
	return err
}

// Guard runs after cookie/session authentication. Without a selector, existing
// seller clients continue to address their own store. A supplied selector
// must resolve even when the actor is a seller elsewhere.
func (h Teams) Guard(required ...string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			actor, ok := middleware.ClaimsFrom(r.Context())
			if !ok {
				httpx.WriteError(w, r, apperr.Unauthenticated("Sign in"), h.Log)
				return
			}
			store, grant, err := h.resolve(r.Context(), actor, r.Header.Get("X-Store-Slug"))
			if err != nil {
				httpx.WriteError(w, r, err, h.Log)
				return
			}
			for _, permission := range required {
				allowed := grant.Can(permission)
				if permission == "owner" {
					allowed = grant.Role == team.Owner
				}
				if !allowed {
					httpx.WriteError(w, r, denied(), h.Log)
					return
				}
			}
			if h.DB != nil {
				h.recordActivity(r.Context(), store, actor.UserID)
			}
			ctx := middleware.WithStore(r.Context(), store, grant)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

func (h Teams) resolve(ctx context.Context, actor *service.Claims, slug string) (string, team.Grant, error) {
	id := actor.UserID
	if slug != "" {
		if h.DB == nil {
			return "", team.Grant{}, denied()
		}
		s, err := h.store(ctx, bson.M{"slug": slug})
		if err != nil {
			return "", team.Grant{}, err
		}
		id = s.ID
	}
	if id == actor.UserID {
		if actor.Role != models.RoleSeller {
			return "", team.Grant{}, denied()
		}
		return id, team.Grant{Role: team.Owner}, nil
	}
	if err := h.activeOwner(ctx, id); err != nil {
		return "", team.Grant{}, err
	}
	grant, err := h.memberGrant(ctx, id, actor.UserID)
	return id, grant, err
}

func (h Teams) Stores(w http.ResponseWriter, r *http.Request) {
	c, _ := middleware.ClaimsFrom(r.Context())
	ctx := r.Context()
	cur, err := h.col().Find(ctx, bson.M{"members": bson.M{"$elemMatch": bson.M{"id": c.UserID, "status": "active"}}})
	if err != nil {
		httpx.WriteError(w, r, err, h.Log)
		return
	}
	defer cur.Close(ctx)
	var ts []team.Team
	if err = cur.All(ctx, &ts); err != nil {
		httpx.WriteError(w, r, err, h.Log)
		return
	}
	if c.Role == models.RoleSeller {
		ts = append([]team.Team{{Store: c.UserID}}, ts...)
	}
	out := []teamStore{}
	for _, t := range ts {
		g, ok := t.Access(c.UserID)
		if !ok {
			continue
		}
		if err = h.activeOwner(ctx, t.Store); err != nil {
			if _, ok := err.(*apperr.Error); ok {
				continue
			}
			httpx.WriteError(w, r, err, h.Log)
			return
		}
		s, e := h.store(ctx, bson.M{"sellerId": t.Store})
		if e != nil {
			if _, ok := e.(*apperr.Error); ok {
				continue
			}
			httpx.WriteError(w, r, e, h.Log)
			return
		}
		s.Role = g.Role
		if g.Role == team.Custom {
			s.Role = g.Name
		}
		s.Permissions = g.Rights()
		out = append(out, s)
	}
	httpx.WriteJSON(w, 200, out)
}
func (h Teams) limit(ctx context.Context, id string) (int, error) {
	p, _ := plans.Get(plans.Free)
	if h.Plans != nil {
		var err error
		p, err = h.Plans.PlanFor(ctx, id)
		if err != nil {
			return 0, err
		}
	}
	// Other API instances may still hold the previous in-process plan catalog.
	// Use its persisted seat limit for capacity-changing operations.
	var catalog models.PlanCatalogDoc
	err := h.DB.Collection(database.PlanCatalogCollection).FindOne(ctx, bson.M{"_id": models.PlanCatalogID}).Decode(&catalog)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return p.TeamLimit, nil
	}
	if err != nil {
		return 0, err
	}
	for _, configured := range catalog.Config.Plans {
		if configured.ID == p.ID {
			return configured.TeamLimit, nil
		}
	}
	return 0, apperr.Internal()
}

type memberView struct {
	team.Member
	Name       string     `json:"name"`
	Email      string     `json:"email"`
	Avatar     string     `json:"avatar"`
	LastActive *time.Time `json:"lastActive"`
}

func (h Teams) List(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	a, _ := middleware.StoreFrom(ctx)
	if !a.Grant.Can("team.invite") && !a.Grant.Can("team.update") && !a.Grant.Can("team.remove") {
		httpx.WriteError(w, r, denied(), h.Log)
		return
	}
	t, err := h.load(ctx, a.ID)
	if err != nil {
		httpx.WriteError(w, r, err, h.Log)
		return
	}
	s, err := h.store(ctx, bson.M{"sellerId": a.ID})
	if err != nil {
		httpx.WriteError(w, r, err, h.Log)
		return
	}
	members := append([]team.Member{{ID: a.ID, Grant: team.Grant{Role: team.Owner}, Status: "active", Joined: s.Created}}, t.Members...)
	ids := make([]string, 0, len(members))
	for _, m := range members {
		ids = append(ids, m.ID)
	}
	cur, err := h.DB.Collection(database.UsersCollection).Find(ctx, bson.M{"_id": bson.M{"$in": ids}}, options.Find().SetProjection(bson.M{"name": 1, "email": 1, "avatarUrl": 1}))
	if err != nil {
		httpx.WriteError(w, r, err, h.Log)
		return
	}
	var users []models.User
	if err = cur.All(ctx, &users); err != nil {
		httpx.WriteError(w, r, err, h.Log)
		return
	}
	byID := map[string]models.User{}
	for _, u := range users {
		byID[u.ID] = u
	}
	activity, err := h.DB.Collection("store_activity").Find(ctx, bson.M{"store": a.ID})
	if err != nil {
		httpx.WriteError(w, r, err, h.Log)
		return
	}
	var times []struct {
		User string
		At   time.Time
	}
	if err = activity.All(ctx, &times); err != nil {
		httpx.WriteError(w, r, err, h.Log)
		return
	}
	last := map[string]*time.Time{}
	for _, v := range times {
		at := v.At
		last[v.User] = &at
	}
	rows := []memberView{}
	for _, m := range members {
		u := byID[m.ID]
		rows = append(rows, memberView{m, u.Name, u.Email, u.AvatarURL, last[m.ID]})
	}
	limit, err := h.limit(ctx, a.ID)
	if err != nil {
		httpx.WriteError(w, r, err, h.Log)
		return
	}
	httpx.WriteJSON(w, 200, map[string]any{"members": rows, "invitations": t.Invites, "roles": team.Roles, "permissions": team.Permissions, "access": a.Grant.Rights(), "limit": limit})
}

// Compare-and-swap the entire bounded store roster. Authorization, target
// rank, token consumption and capacity are checked on the same revision.
func (h Teams) save(ctx context.Context, t team.Team) error {
	old := t.Version
	t.Version++
	if old == 0 {
		_, err := h.col().InsertOne(ctx, t)
		if err == nil {
			h.invalidate(ctx, t.Store)
			return nil
		}
		if !mongo.IsDuplicateKeyError(err) {
			return err
		}
	} else {
		res, err := h.col().ReplaceOne(ctx, bson.M{"_id": t.Store, "version": old}, t)
		if err != nil {
			return err
		}
		if res.MatchedCount == 1 {
			h.invalidate(ctx, t.Store)
			return nil
		}
	}
	return apperr.Conflict("TEAM_CHANGED", "The team changed. Refresh and try again.", "")
}
func tokenDigest(token string) string {
	v := sha256.Sum256([]byte(token))
	return hex.EncodeToString(v[:])
}

type teamChange struct {
	Action string     `json:"action"`
	ID     string     `json:"id"`
	Email  string     `json:"email"`
	Grant  team.Grant `json:"grant"`
}

func (h Teams) Change(w http.ResponseWriter, r *http.Request) {
	var in teamChange
	if err := httpx.DecodeJSON(w, r, &in, 8192); err != nil {
		httpx.WriteError(w, r, err, h.Log)
		return
	}
	ctx := r.Context()
	a, _ := middleware.StoreFrom(ctx)
	c, _ := middleware.ClaimsFrom(ctx)
	t, err := h.load(ctx, a.ID)
	if err != nil {
		httpx.WriteError(w, r, err, h.Log)
		return
	}
	g, ok := t.Access(c.UserID)
	if !ok {
		httpx.WriteError(w, r, denied(), h.Log)
		return
	}
	err = h.change(ctx, &t, c.UserID, g, in)
	if err != nil {
		httpx.WriteError(w, r, err, h.Log)
		return
	}
	w.WriteHeader(204)
}
func (h Teams) change(ctx context.Context, t *team.Team, actor string, g team.Grant, in teamChange) error {
	now := time.Now().UTC()
	switch in.Action {
	case "invite", "resend", "cancel":
		if !g.Can("team.invite") {
			return denied()
		}
		idx := slices.IndexFunc(t.Invites, func(i team.Invitation) bool { return i.ID == in.ID })
		var invite team.Invitation
		if in.Action != "invite" {
			if idx < 0 {
				return apperr.NotFound()
			}
			invite = t.Invites[idx]
			if !g.Covers(invite.Grant) {
				return denied()
			}
			t.Invites = slices.Delete(t.Invites, idx, idx+1)
			if in.Action == "cancel" {
				return h.save(ctx, *t)
			}
		} else {
			email := strings.ToLower(strings.TrimSpace(in.Email))
			addr, e := mail.ParseAddress(email)
			if e != nil || addr.Address != email || len(email) > 254 {
				return apperr.BadRequest("Enter a valid email address")
			}
			if !in.Grant.Valid() || !g.Covers(in.Grant) {
				return denied()
			}
			invite = team.Invitation{ID: models.NewID(), Email: email, Grant: in.Grant}
		}
		if !mailer.Configured(h.Mail) || h.Frontend == "" {
			return apperr.New(503, "EMAIL_UNAVAILABLE", "Invitation email is unavailable")
		}
		var existing models.User
		e := h.DB.Collection(database.UsersCollection).FindOne(ctx, bson.M{"email": invite.Email}, options.FindOne().SetProjection(bson.M{"_id": 1})).Decode(&existing)
		if e != nil && !errors.Is(e, mongo.ErrNoDocuments) {
			return e
		}
		if existing.ID == t.Store || slices.ContainsFunc(t.Members, func(m team.Member) bool { return m.ID == existing.ID }) {
			return apperr.BadRequest("This person already belongs to the store")
		}
		t.Invites = slices.DeleteFunc(t.Invites, func(i team.Invitation) bool { return !i.Expires.After(now) })
		if slices.ContainsFunc(t.Invites, func(i team.Invitation) bool { return i.Email == invite.Email }) {
			return apperr.BadRequest("An invitation is already pending")
		}
		limit, e := h.limit(ctx, t.Store)
		if e != nil {
			return e
		}
		if len(t.Members)+len(t.Invites) >= limit {
			return apperr.Forbidden("Team member limit reached")
		}
		var bytes [32]byte
		if _, e = rand.Read(bytes[:]); e != nil {
			return e
		}
		token := base64.RawURLEncoding.EncodeToString(bytes[:])
		invite.Inviter = actor
		invite.Digest = tokenDigest(token)
		invite.Expires = now.Add(72 * time.Hour)
		t.Invites = append(t.Invites, invite)
		if e = h.save(ctx, *t); e != nil {
			return e
		}
		link := strings.TrimRight(h.Frontend, "/") + "/team-invitation#" + t.Store + "." + token
		if e = h.Mail.Send(ctx, invite.Email, "Join a Snapyshops store", "<h2>Join your store team</h2><p>You have been invited as <strong>"+html.EscapeString(invite.Grant.Role)+"</strong>. Open the invitation and use the email address that received this message. Your assigned role controls which store tools you can use.</p><p><a href=\""+html.EscapeString(link)+"\">Accept invitation</a></p><p>This link expires in 72 hours.</p>", "You have been invited as "+invite.Grant.Role+". Sign in with the address that received this email. This invitation can be used once. Accept within 72 hours: "+link); e != nil {
			return apperr.New(503, "DELIVERY_FAILED", "Invitation saved. Resend it to retry email delivery.")
		}
		return nil
	case "role", "suspend", "restore", "remove":
		p := "team.update"
		if in.Action == "remove" {
			p = "team.remove"
		}
		if !g.Can(p) || in.ID == actor || in.ID == t.Store {
			return denied()
		}
		idx := slices.IndexFunc(t.Members, func(m team.Member) bool { return m.ID == in.ID })
		if idx < 0 {
			return apperr.NotFound()
		}
		if !g.Covers(t.Members[idx].Grant) {
			return denied()
		}
		switch in.Action {
		case "role":
			if !in.Grant.Valid() || !g.Covers(in.Grant) {
				return denied()
			}
			t.Members[idx].Grant = in.Grant
		case "suspend":
			t.Members[idx].Status = "suspended"
		case "restore":
			t.Members[idx].Status = "active"
		case "remove":
			t.Members = slices.Delete(t.Members, idx, idx+1)
		}
		// Changes to a delegator revoke outstanding invites they issued.
		t.Invites = slices.DeleteFunc(t.Invites, func(i team.Invitation) bool { return i.Inviter == in.ID })
		return h.save(ctx, *t)
	}
	return apperr.BadRequest("Unknown team action")
}
func (h Teams) Accept(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Token string `json:"token"`
	}
	if e := httpx.DecodeJSON(w, r, &in, 1024); e != nil {
		httpx.WriteError(w, r, e, h.Log)
		return
	}
	ctx := r.Context()
	id := chi.URLParam(r, "store")
	c, _ := middleware.ClaimsFrom(ctx)
	slug, e := h.accept(ctx, id, c.UserID, in.Token)
	if e != nil {
		httpx.WriteError(w, r, e, h.Log)
		return
	}
	httpx.WriteJSON(w, 200, map[string]string{"slug": slug})
}
func (h Teams) accept(ctx context.Context, store, actor, token string) (string, error) {
	if store == actor {
		return "", apperr.Forbidden("You own this store. Sign out and open the invitation with the invited person's account.")
	}
	if len(token) != 43 {
		return "", denied()
	}
	if err := h.activeOwner(ctx, store); err != nil {
		return "", err
	}
	t, e := h.load(ctx, store)
	if e != nil {
		return "", e
	}
	digest := tokenDigest(token)
	idx := slices.IndexFunc(t.Invites, func(i team.Invitation) bool { return i.Digest == digest && i.Expires.After(time.Now()) })
	if idx < 0 {
		return "", denied()
	}
	i := t.Invites[idx]
	issuer, ok := t.Access(i.Inviter)
	if !ok || !issuer.Can("team.invite") || !i.Grant.Valid() || !issuer.Covers(i.Grant) {
		return "", denied()
	}
	e = h.DB.Collection(database.UsersCollection).FindOne(ctx, bson.M{"_id": actor, "email": i.Email, "status": models.StatusActive}, options.FindOne().SetProjection(bson.M{"_id": 1})).Err()
	if errors.Is(e, mongo.ErrNoDocuments) {
		return "", apperr.Forbidden("Sign in with the invited email address")
	}
	if e != nil {
		return "", e
	}
	if slices.ContainsFunc(t.Members, func(m team.Member) bool { return m.ID == actor }) {
		return "", denied()
	}
	limit, e := h.limit(ctx, store)
	if e != nil {
		return "", e
	}
	if len(t.Members) >= limit {
		return "", apperr.Forbidden("Team member limit reached")
	}
	s, e := h.store(ctx, bson.M{"sellerId": store})
	if e != nil {
		return "", e
	}
	if err := h.commitJoin(ctx, store, t, idx, i, digest, actor); err != nil {
		return "", err
	}
	return s.Slug, nil
}

// commitJoin consumes invitation idx and adds actor as a member in one
// compare-and-swap write. The write rechecks expiry as well as the revision:
// a slow lookup must never extend the lifetime of an invitation.
func (h Teams) commitJoin(ctx context.Context, store string, t team.Team, idx int, i team.Invitation, digest, actor string) error {
	t.Invites = slices.Delete(slices.Clone(t.Invites), idx, idx+1)
	t.Members = append(slices.Clone(t.Members), team.Member{ID: actor, Grant: i.Grant, Status: "active", Joined: time.Now().UTC()})
	oldVersion := t.Version
	t.Version++
	filter := bson.M{
		"_id": store, "version": oldVersion,
		"invites": bson.M{"$elemMatch": bson.M{"id": i.ID, "digest": digest, "expires": bson.M{"$gt": time.Now().UTC()}}},
	}
	result, err := h.col().ReplaceOne(ctx, filter, t)
	if err != nil {
		return err
	}
	if result.MatchedCount != 1 {
		return apperr.Conflict("INVITATION_CHANGED", "The invitation changed or expired.", "")
	}
	h.invalidate(ctx, store)
	return nil
}

// Read the authoritative revision before consulting Redis. A failed Redis
// invalidation or a racing fill can never make an old grant current again.
func (h Teams) memberGrant(ctx context.Context, store, actor string) (team.Grant, error) {
	var head struct{ Version int64 }
	filter := bson.M{"_id": store, "members": bson.M{"$elemMatch": bson.M{"id": actor, "status": "active"}}}
	err := h.col().FindOne(ctx, filter, options.FindOne().SetProjection(bson.M{"version": 1})).Decode(&head)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return team.Grant{}, denied()
	}
	if err != nil {
		return team.Grant{}, err
	}
	load := func(ctx context.Context) (team.Grant, error) {
		t, err := h.load(ctx, store)
		if err != nil {
			return team.Grant{}, err
		}
		g, ok := t.Access(actor)
		if !ok || t.Version != head.Version {
			return team.Grant{}, denied()
		}
		return g, nil
	}
	if h.Cache == nil {
		return load(ctx)
	}
	key, err := cache.ScopedKey(store, actor, strconv.FormatInt(head.Version, 10))
	if err != nil {
		return team.Grant{}, err
	}
	return cache.Get(ctx, h.Cache, "team-permissions", key, "team:"+store, load)
}
func (h Teams) invalidate(ctx context.Context, store string) {
	if h.Cache != nil {
		_ = h.Cache.Invalidate(ctx, "team:"+store)
	}
}

var activityGate = struct {
	sync.Mutex
	next map[string]time.Time
}{next: make(map[string]time.Time)}

func (h Teams) recordActivity(ctx context.Context, store, actor string) {
	key := store + ":" + actor
	now := time.Now().UTC()
	activityGate.Lock()
	if now.Before(activityGate.next[key]) {
		activityGate.Unlock()
		return
	}
	if len(activityGate.next) >= 4096 {
		for k, t := range activityGate.next {
			if !now.Before(t) {
				delete(activityGate.next, k)
			}
		}
	}
	if len(activityGate.next) < 4096 {
		activityGate.next[key] = now.Add(5 * time.Minute)
	}
	activityGate.Unlock()
	_, err := h.DB.Collection("store_activity").UpdateOne(ctx, bson.M{"_id": key}, bson.M{"$setOnInsert": bson.M{"store": store, "user": actor}, "$max": bson.M{"at": now}}, options.Update().SetUpsert(true))
	if err != nil && h.Log != nil {
		h.Log.Warn("team activity update failed", "store", store)
	}
}
