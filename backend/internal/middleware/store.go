package middleware

import (
	"context"

	"shopbd/backend/internal/models"
	"shopbd/backend/internal/team"
)

type storeKey struct{}

type StoreAccess struct {
	ID    string
	Grant team.Grant
}

func WithStore(ctx context.Context, id string, grant team.Grant) context.Context {
	return context.WithValue(ctx, storeKey{}, StoreAccess{ID: id, Grant: grant})
}

func StoreFrom(ctx context.Context) (StoreAccess, bool) {
	value, ok := ctx.Value(storeKey{}).(StoreAccess)
	return value, ok
}

// StoreID falls back to the principal for existing owner, buyer and admin
// handlers shared with the scoped seller routes.
func StoreID(ctx context.Context) string {
	if store, ok := StoreFrom(ctx); ok {
		return store.ID
	}
	if actor, ok := ClaimsFrom(ctx); ok {
		return actor.UserID
	}
	return ""
}

func May(ctx context.Context, permission string) bool {
	if store, ok := StoreFrom(ctx); ok {
		return store.Grant.Can(permission)
	}
	actor, ok := ClaimsFrom(ctx)
	return ok && actor.Role == models.RoleSeller
}
