package memrepo

import (
	"context"
	"sort"
	"sync"
	"time"

	"shopbd/backend/internal/models"
	"shopbd/backend/internal/repository"
)

// Sessions is an in-memory repository.SessionRepository for tests.
type Sessions struct {
	mu      sync.Mutex
	byID    map[string]*models.Session
	touches int
	finds   int
}

func NewSessions() *Sessions { return &Sessions{byID: map[string]*models.Session{}} }

func (r *Sessions) Create(_ context.Context, s *models.Session) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	cp := *s
	r.byID[s.ID] = &cp
	return nil
}

func (r *Sessions) FindByID(_ context.Context, id string) (*models.Session, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.finds++
	s, ok := r.byID[id]
	if !ok {
		return nil, repository.ErrNotFound
	}
	cp := *s
	return &cp, nil
}

func (r *Sessions) ListByUser(_ context.Context, userID string, limit int) ([]models.Session, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := []models.Session{}
	for _, s := range r.byID {
		if s.UserID == userID {
			out = append(out, *s)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].LastActiveAt.After(out[j].LastActiveAt) })
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

func (r *Sessions) Touch(_ context.Context, id string, at time.Time) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.touches++
	if s, ok := r.byID[id]; ok && at.After(s.LastActiveAt) {
		s.LastActiveAt = at
	}
	return nil
}

func (r *Sessions) Extend(_ context.Context, id string, expiresAt, activeAt time.Time) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if s, ok := r.byID[id]; ok && s.RevokedAt == nil {
		s.ExpiresAt = expiresAt
		if activeAt.After(s.LastActiveAt) {
			s.LastActiveAt = activeAt
		}
	}
	return nil
}

func (r *Sessions) SetDevice(_ context.Context, id, hash string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if s, ok := r.byID[id]; ok && s.DeviceIDHash == "" {
		s.DeviceIDHash = hash
	}
	return nil
}

func (r *Sessions) Revoke(_ context.Context, id, userID string, at time.Time, reason string) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	s, ok := r.byID[id]
	if !ok || s.RevokedAt != nil || (userID != "" && s.UserID != userID) {
		return false, nil
	}
	ts := at
	s.RevokedAt, s.RevokeReason = &ts, reason
	return true, nil
}

func (r *Sessions) RevokeAllForUser(_ context.Context, userID, exceptID string, at time.Time, reason string) ([]string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	ids := []string{}
	for _, s := range r.byID {
		if s.UserID == userID && s.ID != exceptID && s.RevokedAt == nil {
			ts := at
			s.RevokedAt, s.RevokeReason = &ts, reason
			ids = append(ids, s.ID)
		}
	}
	sort.Strings(ids)
	return ids, nil
}

// TouchCount is a test helper: how many activity writes reached the store.
func (r *Sessions) TouchCount() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.touches
}

// FindCount is a test helper: how many FindByID reads reached the store.
func (r *Sessions) FindCount() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.finds
}
