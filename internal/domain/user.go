// Package domain contains the core business types of the user management
// service. It has no dependency on frameworks, databases or transport layers.
package domain

import "time"

// User is the core entity managed by the service.
//
// PasswordHash always holds a hashed value; the plain-text password never
// leaves the application layer.
type User struct {
	ID           string
	Name         string
	Email        string
	PasswordHash string
	CreatedAt    time.Time
}

// RegisterUserInput is the data required to register (or create) a user.
type RegisterUserInput struct {
	Name     string
	Email    string
	Password string
}

// LoginInput is the data required to authenticate a user.
type LoginInput struct {
	Email    string
	Password string
}

// UpdateUserInput holds the fields that may be changed on a user.
// A nil field means "leave unchanged".
type UpdateUserInput struct {
	Name  *string
	Email *string
}

// ListUsersFilter controls pagination when listing users.
type ListUsersFilter struct {
	Limit  int64
	Offset int64
}

// Default and maximum page sizes used when listing users.
const (
	DefaultListLimit int64 = 20
	MaxListLimit     int64 = 100
)

// Normalize applies default values and upper bounds to the filter.
func (f ListUsersFilter) Normalize() ListUsersFilter {
	if f.Limit <= 0 {
		f.Limit = DefaultListLimit
	}
	if f.Limit > MaxListLimit {
		f.Limit = MaxListLimit
	}
	if f.Offset < 0 {
		f.Offset = 0
	}
	return f
}
