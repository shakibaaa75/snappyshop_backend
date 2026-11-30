package service

import (
	"context"
	"errors"

	"shopbd/backend/internal/apperr"
	"shopbd/backend/internal/models"
	"shopbd/backend/internal/repository"
	"shopbd/backend/internal/validation"
)

// CreateInvitedUser creates a password account for an email address that
// proved ownership by opening a team invitation link, so the address is
// stored as verified and no email code is needed. The account is a plain
// buyer account: store access comes only from the team membership, never
// from the account role. No session is started here; the caller opens one
// with OpenSession once the membership has been written.
func (s *AuthService) CreateInvitedUser(ctx context.Context, name, email, password, confirm string) (*models.User, error) {
	in, errs := validation.ValidateRegister(validation.RegisterInput{
		Name: name, Email: email, Password: password, ConfirmPassword: confirm,
		Role: string(models.RoleBuyer),
	})
	if err := errs.Err(); err != nil {
		return nil, err
	}
	hash, err := s.hasher.Hash(in.Password)
	if err != nil {
		return nil, err
	}
	now := s.now()
	u := &models.User{
		ID:                models.NewID(),
		Name:              in.Name,
		Email:             in.Email,
		EmailVerified:     true,
		PasswordHash:      hash,
		PasswordChangedAt: &now,
		Role:              models.RoleBuyer,
		Status:            models.StatusActive,
		CreatedAt:         now,
		UpdatedAt:         now,
	}
	if err := s.users.Create(ctx, u); err != nil {
		if errors.Is(err, repository.ErrDuplicateEmail) {
			return nil, apperr.Conflict(apperr.CodeEmailTaken, "An account with this email already exists. Sign in to accept the invitation.", "email")
		}
		return nil, err
	}
	s.sendWelcome(ctx, u)
	return u, nil
}

// OpenSession starts a signed-in session for u.
func (s *AuthService) OpenSession(ctx context.Context, u *models.User) (*TokenPair, error) {
	return s.startSession(ctx, u)
}
