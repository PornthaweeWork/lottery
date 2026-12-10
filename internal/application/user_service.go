// Package application implements the use cases of the user management
// service. It depends only on the domain and on port interfaces.
package application

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/PornthaweeWork/lottery/internal/domain"
	"github.com/PornthaweeWork/lottery/internal/port"
)

// AuthResult is returned after a successful login.
type AuthResult struct {
	AccessToken string
	TokenType   string
	ExpiresAt   time.Time
	User        domain.User
}

// UserService contains the business logic for authentication and user CRUD.
type UserService struct {
	users  port.UserRepository
	hasher port.PasswordHasher
	tokens port.TokenManager
	now    func() time.Time
}

// NewUserService creates a UserService.
func NewUserService(users port.UserRepository, hasher port.PasswordHasher, tokens port.TokenManager) *UserService {
	return &UserService{
		users:  users,
		hasher: hasher,
		tokens: tokens,
		// MongoDB stores timestamps with millisecond precision.
		now: func() time.Time { return time.Now().UTC().Truncate(time.Millisecond) },
	}
}

// RegisterUser creates a new account. It is used by the public registration
// endpoint.
func (s *UserService) RegisterUser(ctx context.Context, input domain.RegisterUserInput) (domain.User, error) {
	return s.CreateUser(ctx, input)
}

// CreateUser validates the input, hashes the password and stores the user.
func (s *UserService) CreateUser(ctx context.Context, input domain.RegisterUserInput) (domain.User, error) {
	if err := input.Validate(); err != nil {
		return domain.User{}, err
	}

	hash, err := s.hasher.Hash(input.Password)
	if err != nil {
		return domain.User{}, fmt.Errorf("hash password: %w", err)
	}

	user := domain.User{
		Name:         strings.TrimSpace(input.Name),
		Email:        domain.NormalizeEmail(input.Email),
		PasswordHash: hash,
		CreatedAt:    s.now(),
	}
	return s.users.Create(ctx, user)
}

// AuthenticateUser checks the credentials and returns a signed access token.
// It returns domain.ErrInvalidCredentials for both unknown email and wrong
// password so callers cannot discover which accounts exist.
func (s *UserService) AuthenticateUser(ctx context.Context, input domain.LoginInput) (AuthResult, error) {
	if err := input.Validate(); err != nil {
		return AuthResult{}, err
	}

	user, err := s.users.FindByEmail(ctx, domain.NormalizeEmail(input.Email))
	if errors.Is(err, domain.ErrUserNotFound) {
		return AuthResult{}, domain.ErrInvalidCredentials
	}
	if err != nil {
		return AuthResult{}, err
	}

	if err := s.hasher.Compare(user.PasswordHash, input.Password); err != nil {
		if errors.Is(err, domain.ErrInvalidCredentials) {
			return AuthResult{}, domain.ErrInvalidCredentials
		}
		return AuthResult{}, fmt.Errorf("compare password: %w", err)
	}

	token, expiresAt, err := s.tokens.GenerateToken(user.ID, user.Email)
	if err != nil {
		return AuthResult{}, fmt.Errorf("generate token: %w", err)
	}
	return AuthResult{AccessToken: token, TokenType: "Bearer", ExpiresAt: expiresAt, User: user}, nil
}

// GetUserByID returns a single user.
func (s *UserService) GetUserByID(ctx context.Context, id string) (domain.User, error) {
	return s.users.FindByID(ctx, id)
}

// ListUsers returns a page of users.
func (s *UserService) ListUsers(ctx context.Context, filter domain.ListUsersFilter) ([]domain.User, error) {
	return s.users.List(ctx, filter.Normalize())
}

// UpdateUser changes a user's name and/or email.
func (s *UserService) UpdateUser(ctx context.Context, id string, input domain.UpdateUserInput) (domain.User, error) {
	if err := input.Validate(); err != nil {
		return domain.User{}, err
	}
	if input.Name != nil {
		name := strings.TrimSpace(*input.Name)
		input.Name = &name
	}
	if input.Email != nil {
		email := domain.NormalizeEmail(*input.Email)
		input.Email = &email
	}
	return s.users.Update(ctx, id, input)
}

// DeleteUser removes a user.
func (s *UserService) DeleteUser(ctx context.Context, id string) error {
	return s.users.Delete(ctx, id)
}

// CountUsers returns the total number of users.
func (s *UserService) CountUsers(ctx context.Context) (int64, error) {
	return s.users.Count(ctx)
}
