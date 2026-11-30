package service

import (
	"context"
	"errors"

	"shopbd/backend/internal/apperr"
	"shopbd/backend/internal/models"
	"shopbd/backend/internal/repository"
	"shopbd/backend/internal/validation"
)

// CreateInvitedUser creates a seller-role password account for an email
// address that proved ownership by opening a team invitation link, so the
// address is stored as verified and no email code is needed. The account
// role only makes the person a seller-side user: which store they can open
// and what they can do there comes solely from the team membership (the
// role the store owner picked), checked on every request. No session is
// started here; the caller opens one with OpenSession once the membership
// has been written. No welcome message is sent: the stock seller welcome
// tells people to set up their own store, which is wrong for staff.
func (s *AuthService) CreateInvitedUser(ctx context.Context, name, email, password, confirm string) (*models.User, error) {
	in, errs := validation.ValidateRegister(validation.RegisterInput{
		Name: name, Email: email, Password: password, ConfirmPassword: confirm,
		Role: string(models.RoleSeller),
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
		Role:              models.RoleSeller,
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
	return u, nil
}

// OpenSession starts a signed-in session for u.
func (s *AuthService) OpenSession(ctx context.Context, u *models.User) (*TokenPair, error) {
	return s.startSession(ctx, u)
}
