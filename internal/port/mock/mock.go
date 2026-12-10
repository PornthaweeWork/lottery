// Package mock provides hand-written, function-based test doubles for the
// interfaces in package port. Each method delegates to an optional function
// field so a test only stubs what it needs.
package mock

import (
	"context"
	"errors"
	"time"

	"github.com/PornthaweeWork/lottery/internal/domain"
	"github.com/PornthaweeWork/lottery/internal/port"
)

// errNotStubbed is returned when a test calls a method it did not stub.
var errNotStubbed = errors.New("mock: method not stubbed")

// UserRepository is a mock of port.UserRepository.
type UserRepository struct {
	CreateFunc      func(ctx context.Context, user domain.User) (domain.User, error)
	FindByIDFunc    func(ctx context.Context, id string) (domain.User, error)
	FindByEmailFunc func(ctx context.Context, email string) (domain.User, error)
	ListFunc        func(ctx context.Context, filter domain.ListUsersFilter) ([]domain.User, error)
	UpdateFunc      func(ctx context.Context, id string, input domain.UpdateUserInput) (domain.User, error)
	DeleteFunc      func(ctx context.Context, id string) error
	CountFunc       func(ctx context.Context) (int64, error)
}

var _ port.UserRepository = (*UserRepository)(nil)

func (m *UserRepository) Create(ctx context.Context, user domain.User) (domain.User, error) {
	if m.CreateFunc == nil {
		return domain.User{}, errNotStubbed
	}
	return m.CreateFunc(ctx, user)
}

func (m *UserRepository) FindByID(ctx context.Context, id string) (domain.User, error) {
	if m.FindByIDFunc == nil {
		return domain.User{}, errNotStubbed
	}
	return m.FindByIDFunc(ctx, id)
}

func (m *UserRepository) FindByEmail(ctx context.Context, email string) (domain.User, error) {
	if m.FindByEmailFunc == nil {
		return domain.User{}, errNotStubbed
	}
	return m.FindByEmailFunc(ctx, email)
}

func (m *UserRepository) List(ctx context.Context, filter domain.ListUsersFilter) ([]domain.User, error) {
	if m.ListFunc == nil {
		return nil, errNotStubbed
	}
	return m.ListFunc(ctx, filter)
}

func (m *UserRepository) Update(ctx context.Context, id string, input domain.UpdateUserInput) (domain.User, error) {
	if m.UpdateFunc == nil {
		return domain.User{}, errNotStubbed
	}
	return m.UpdateFunc(ctx, id, input)
}

func (m *UserRepository) Delete(ctx context.Context, id string) error {
	if m.DeleteFunc == nil {
		return errNotStubbed
	}
	return m.DeleteFunc(ctx, id)
}

func (m *UserRepository) Count(ctx context.Context) (int64, error) {
	if m.CountFunc == nil {
		return 0, errNotStubbed
	}
	return m.CountFunc(ctx)
}

// PasswordHasher is a deterministic, insecure hasher for tests:
// Hash("x") == "hashed:x".
type PasswordHasher struct {
	HashErr error
}

var _ port.PasswordHasher = (*PasswordHasher)(nil)

func (m *PasswordHasher) Hash(password string) (string, error) {
	if m.HashErr != nil {
		return "", m.HashErr
	}
	return "hashed:" + password, nil
}

func (m *PasswordHasher) Compare(hash, password string) error {
	if hash != "hashed:"+password {
		return domain.ErrInvalidCredentials
	}
	return nil
}

// TokenManager is a mock of port.TokenManager.
type TokenManager struct {
	GenerateTokenFunc func(userID, email string) (string, time.Time, error)
	ParseTokenFunc    func(token string) (port.TokenClaims, error)
}

var _ port.TokenManager = (*TokenManager)(nil)

func (m *TokenManager) GenerateToken(userID, email string) (string, time.Time, error) {
	if m.GenerateTokenFunc == nil {
		return "", time.Time{}, errNotStubbed
	}
	return m.GenerateTokenFunc(userID, email)
}

func (m *TokenManager) ParseToken(token string) (port.TokenClaims, error) {
	if m.ParseTokenFunc == nil {
		return port.TokenClaims{}, errNotStubbed
	}
	return m.ParseTokenFunc(token)
}
