// Package port declares the interfaces (ports) the application depends on.
// Adapters such as MongoDB, bcrypt or JWT implement these interfaces, which
// keeps business logic independent from infrastructure and easy to mock.
package port

import (
	"context"

	"github.com/PornthaweeWork/lottery/internal/domain"
)

// UserRepository persists and retrieves users.
//
// Implementations must return domain.ErrUserNotFound when a user does not
// exist and domain.ErrEmailAlreadyExists when the unique email constraint is
// violated.
type UserRepository interface {
	// Create stores a new user and returns it with its generated ID.
	Create(ctx context.Context, user domain.User) (domain.User, error)
	// FindByID returns the user with the given ID.
	FindByID(ctx context.Context, id string) (domain.User, error)
	// FindByEmail returns the user with the given (normalized) email.
	FindByEmail(ctx context.Context, email string) (domain.User, error)
	// List returns a page of users ordered by creation time (newest first).
	List(ctx context.Context, filter domain.ListUsersFilter) ([]domain.User, error)
	// Update applies the non-nil fields of input and returns the updated user.
	Update(ctx context.Context, id string, input domain.UpdateUserInput) (domain.User, error)
	// Delete removes the user with the given ID.
	Delete(ctx context.Context, id string) error
	// Count returns the total number of users.
	Count(ctx context.Context) (int64, error)
}
