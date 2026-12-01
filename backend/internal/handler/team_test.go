package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"

	"shopbd/backend/internal/database"
	"shopbd/backend/internal/httpx"
	"shopbd/backend/internal/middleware"
	"shopbd/backend/internal/models"
	"shopbd/backend/internal/plans"
	"shopbd/backend/internal/repository/mongorepo"
	"shopbd/backend/internal/service"
	"shopbd/backend/internal/team"
)

type teamFixtureAuth struct{}

func (teamFixtureAuth) AuthenticateAccess(token string) (*service.Claims, error) {
	role := models.RoleBuyer
	if token == "alpha" || token == "beta" {
		role = models.RoleSeller
	}
	return &service.Claims{UserID: token, Role: role}, nil
}

type invitationMailbox struct{ token string }

func (m *invitationMailbox) Send(_ context.Context, _, _, _, body string) error {
	_, m.token, _ = strings.Cut(body, "#alpha.")
	return nil
}

// All documents live in a randomly named database created by this test.
func TestStoreAccessAndInvitationLifecycle(t *testing.T) {
	uri := os.Getenv("TEST_MONGODB_URI")
	if uri == "" {
		t.Skip("requires TEST_MONGODB_URI")
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	client, err := mongo.Connect(ctx, options.Client().ApplyURI(uri))
	if err != nil {
		t.Fatal(err)
	}
	defer client.Disconnect(ctx)
	db := client.Database("team_test_" + models.NewID())
	defer db.Drop(ctx)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	seed := func(col string, d any) { t.Helper(); _, err := db.Collection(col).InsertOne(ctx, d); must(err) }
	for _, id := range []string{"alpha", "beta", "member", "guest"} {
		role := models.RoleBuyer
		if id == "alpha" || id == "beta" {
			role = models.RoleSeller
			seed(database.StoreDesignsCollection, bson.M{"sellerId": id, "slug": id, "createdAt": time.Now(), "storeName": id})
			seed(database.OrdersCollection, bson.M{"_id": "order-" + id, "sellerId": id, "customerName": "Private", "status": "pending"})
		}
		seed(database.UsersCollection, models.User{ID: id, Email: id + "@example.org", Role: role, Status: models.StatusActive})
	}
	catalog := plans.DefaultConfig()
	for i := range catalog.Plans {
		catalog.Plans[i].TeamLimit = 1
	}
	seed(database.PlanCatalogCollection, models.PlanCatalogDoc{ID: models.PlanCatalogID, Config: catalog})
	mailbox := new(invitationMailbox)
	h := Teams{DB: db, Mail: mailbox, Frontend: "https://shop.example.org", Log: slog.Default()}
	orders := OrderHandler{Svc: service.NewOrderService(mongorepo.NewOrders(db), nil, nil), Log: h.Log}
	mux := chi.NewRouter()
	mux.Use(middleware.Authenticate(teamFixtureAuth{}, h.Log))
	mux.With(h.Guard()).Post("/team", h.Change)
	mux.With(h.Guard()).Get("/team", h.List)
	mux.Get("/my-stores", h.Stores)
	mux.Post("/accept/{store}", h.Accept)
	mux.With(h.Guard("orders.view")).Get("/orders/{id}", orders.Get)
	mux.With(h.Guard()).Patch("/orders/{id}", orders.UpdateStatus)
	mux.With(h.Guard("owner")).Get("/personal", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(200) })
	call := func(method, path, actor, slug string, body any, want int) string {
		t.Helper()
		data, err := json.Marshal(body)
		must(err)
		r := httptest.NewRequest(method, path, bytes.NewReader(data))
		r.Header.Set("Content-Type", "application/json")
		if actor != "" {
			r.AddCookie(&http.Cookie{Name: httpx.SessionCookie, Value: actor})
		}
		r.Header.Set("X-Store-Slug", slug)
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s %s (%s in %s): got %d, want %d: %s", method, path, actor, slug, w.Code, want, w.Body.String())
		}
		return w.Body.String()
	}
	checkMemberStores := func(active bool) {
		t.Helper()
		var stores []teamStore
		must(json.Unmarshal([]byte(call("GET", "/my-stores", "member", "", nil, 200)), &stores))
		if !active {
			if len(stores) != 0 {
				t.Fatalf("inactive member can select stores: %+v", stores)
			}
			return
		}
		if len(stores) != 1 || stores[0].Slug != "alpha" || stores[0].Role != "Order assistant" ||
			!slices.Equal(stores[0].Permissions, []string{"orders.view", "orders.confirm"}) {
			t.Fatalf("unexpected member workspace: %+v", stores)
		}
	}
	checkMemberStores(false)
	call("GET", "/orders/order-alpha", "", "alpha", nil, 401)
	call("GET", "/orders/order-alpha", "member", "alpha", nil, 403)
	call("GET", "/orders/order-alpha", "beta", "alpha", nil, 403)
	call("GET", "/orders/order-alpha", "alpha", "", nil, 200)
	call("GET", "/orders/order-beta", "alpha", "", nil, 404)
	grant := team.Grant{Role: team.Custom, Name: "Order assistant", Permissions: []string{"orders.view", "orders.confirm"}}
	invite := teamChange{Action: "invite", Email: "member@example.org", Grant: grant}
	call("POST", "/team", "alpha", "", invite, 204)
	list := func() []team.Invitation {
		t.Helper()
		var body struct{ Invitations []team.Invitation }
		must(json.Unmarshal([]byte(call("GET", "/team", "alpha", "", nil, 200)), &body))
		return body.Invitations
	}
	accept := func(actor, token string, want int) {
		t.Helper()
		call("POST", "/accept/alpha", actor, "", map[string]string{"token": token}, want)
	}
	original := mailbox.token
	call("POST", "/team", "alpha", "", teamChange{Action: "resend", ID: list()[0].ID}, 204)
	accept("member", original, 403)
	accept("guest", mailbox.token, 403)
	call("POST", "/team", "alpha", "", teamChange{Action: "cancel", ID: list()[0].ID}, 204)
	accept("member", mailbox.token, 403)
	call("POST", "/team", "alpha", "", invite, 204)
	_, err = h.col().UpdateOne(ctx, bson.M{"_id": "alpha"}, bson.M{"$set": bson.M{"invites.0.expires": time.Now().Add(-time.Minute)}})
	must(err)
	accept("member", mailbox.token, 403)
	call("POST", "/team", "alpha", "", teamChange{Action: "resend", ID: list()[0].ID}, 204)
	setLimit := func(n int) {
		t.Helper()
		_, err := db.Collection(database.PlanCatalogCollection).UpdateOne(ctx, bson.M{"_id": models.PlanCatalogID, "config.plans.id": plans.Free}, bson.M{"$set": bson.M{"config.plans.$.teamLimit": n}})
		must(err)
	}
	setLimit(0)
	accept("member", mailbox.token, 403)
	setLimit(1)
	accept("member", mailbox.token, 200)
	checkMemberStores(true)
	accept("member", mailbox.token, 403)
	if strings.Contains(call("GET", "/orders/order-alpha", "member", "alpha", nil, 200), "Private") {
		t.Fatal("customer details exposed")
	}
	call("GET", "/orders/order-beta", "member", "alpha", nil, 404)
	call("GET", "/orders/order-beta", "member", "beta", nil, 403)
	call("GET", "/personal", "member", "alpha", nil, 403)
	call("PATCH", "/orders/order-alpha", "member", "alpha", map[string]string{"status": "cancelled"}, 403)
	call("POST", "/team", "member", "alpha", teamChange{Action: "role", ID: "member", Grant: team.Grant{Role: "Administrator"}}, 403)
	call("POST", "/team", "alpha", "", teamChange{Action: "invite", Email: "guest@example.org", Grant: grant}, 403)
	call("POST", "/team", "alpha", "", teamChange{Action: "suspend", ID: "member"}, 204)
	checkMemberStores(false)
	call("GET", "/orders/order-alpha", "member", "alpha", nil, 403)
	call("POST", "/team", "alpha", "", teamChange{Action: "restore", ID: "member"}, 204)
	call("GET", "/orders/order-alpha", "member", "alpha", nil, 200)
	call("POST", "/team", "alpha", "", teamChange{Action: "remove", ID: "member"}, 204)
	checkMemberStores(false)
	call("GET", "/orders/order-alpha", "member", "alpha", nil, 403)
}
