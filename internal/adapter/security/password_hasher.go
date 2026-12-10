// Package security provides bcrypt password hashing and JWT token handling.
package security

import (
	"errors"

	"golang.org/x/crypto/bcrypt"

	"github.com/PornthaweeWork/lottery/internal/domain"
	"github.com/PornthaweeWork/lottery/internal/port"
)

// BcryptPasswordHasher implements port.PasswordHasher using bcrypt.
type BcryptPasswordHasher struct {
	cost int
}

var _ port.PasswordHasher = (*BcryptPasswordHasher)(nil)

// NewBcryptPasswordHasher creates a hasher. A cost <= 0 uses bcrypt.DefaultCost.
func NewBcryptPasswordHasher(cost int) *BcryptPasswordHasher {
	if cost <= 0 {
		cost = bcrypt.DefaultCost
	}
	return &BcryptPasswordHasher{cost: cost}
}

// Hash returns the bcrypt hash of password.
func (h *BcryptPasswordHasher) Hash(password string) (string, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(password), h.cost)
	if err != nil {
		return "", err
	}
	return string(hash), nil
}

// Compare returns domain.ErrInvalidCredentials when password does not match hash.
func (h *BcryptPasswordHasher) Compare(hash, password string) error {
	err := bcrypt.CompareHashAndPassword([]byte(hash), []byte(password))
	if errors.Is(err, bcrypt.ErrMismatchedHashAndPassword) {
		return domain.ErrInvalidCredentials
	}
	return err
}
