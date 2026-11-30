// Package team holds store-scoped authorization and the team aggregate.
// Existing seller IDs are stable store keys. The account ID in a session
// never changes when its holder switches stores.
package team

import (
	"slices"
	"strings"
	"time"
)

var Permissions = strings.Fields("dashboard.view products.view products.create products.update products.delete orders.view orders.confirm orders.update orders.cancel orders.refund inventory.manage customers.view customers.fraud_check reviews.view reviews.reply discounts.manage storefront.edit storefront.publish analytics.view domains.manage subscription.manage team.invite team.update team.remove couriers.manage delivery.manage tracking.manage uploads.manage")
var Roles = map[string][]string{
	"Administrator":   Permissions,
	"Store manager":   strings.Fields("dashboard.view products.view products.create products.update products.delete inventory.manage orders.view orders.confirm orders.update orders.cancel customers.view customers.fraud_check reviews.view reviews.reply discounts.manage storefront.edit storefront.publish analytics.view delivery.manage uploads.manage"),
	"Order manager":   strings.Fields("dashboard.view orders.view orders.confirm orders.update orders.cancel customers.view customers.fraud_check"),
	"Product manager": strings.Fields("dashboard.view products.view products.create products.update products.delete inventory.manage uploads.manage"),
	"Designer":        strings.Fields("products.view storefront.edit storefront.publish uploads.manage"),
	"Support staff":   strings.Fields("orders.view customers.view reviews.view reviews.reply"),
	"Analyst":         strings.Fields("dashboard.view analytics.view"),
}

const Owner = "Store owner"
const Custom = "Custom role"

type Grant struct {
	Role        string   `json:"role" bson:"role"`
	Name        string   `json:"name,omitempty" bson:"name,omitempty"`
	Permissions []string `json:"permissions,omitempty" bson:"permissions,omitempty"`
}

func (g Grant) Rights() []string {
	if g.Role == Owner {
		return Permissions
	}
	if g.Role == Custom {
		return g.Permissions
	}
	return Roles[g.Role]
}
func (g Grant) Can(p string) bool { return slices.Contains(g.Rights(), p) }
func (g Grant) Covers(other Grant) bool {
	if other.Role == Owner {
		return false
	}
	for _, p := range other.Rights() {
		if !g.Can(p) {
			return false
		}
	}
	return true
}
func (g Grant) Valid() bool {
	if g.Role == Custom {
		if strings.TrimSpace(g.Name) == "" || len(g.Name) > 64 || len(g.Permissions) > len(Permissions) {
			return false
		}
		for _, p := range g.Permissions {
			if !slices.Contains(Permissions, p) {
				return false
			}
		}
		return true
	}
	_, ok := Roles[g.Role]
	return ok && len(g.Permissions) == 0 && g.Name == ""
}

type Member struct {
	ID     string    `json:"id" bson:"id"`
	Grant  Grant     `json:"grant" bson:"grant"`
	Status string    `json:"status" bson:"status"`
	Joined time.Time `json:"joined" bson:"joined"`
}
type Invitation struct {
	ID      string    `json:"id" bson:"id"`
	Email   string    `json:"email" bson:"email"`
	Grant   Grant     `json:"grant" bson:"grant"`
	Expires time.Time `json:"expires" bson:"expires"`
	Digest  string    `json:"-" bson:"digest"`
	Inviter string    `json:"-" bson:"inviter"`
}
type Team struct {
	Store   string       `bson:"_id"`
	Version int64        `bson:"version"`
	Members []Member     `bson:"members"`
	Invites []Invitation `bson:"invites"`
}

func (t Team) Access(actor string) (Grant, bool) {
	if actor != "" && actor == t.Store {
		return Grant{Role: Owner}, true
	}
	for _, m := range t.Members {
		if actor == m.ID && m.Status == "active" && m.Grant.Valid() {
			return m.Grant, true
		}
	}
	return Grant{}, false
}
