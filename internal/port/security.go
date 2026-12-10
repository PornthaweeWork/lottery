package port

import "time"

// PasswordHasher hashes and verifies passwords.
type PasswordHasher interface {
	// Hash returns a one-way hash of the plain-text password.
	Hash(password string) (string, error)
	// Compare returns nil when password matches hash.
	Compare(hash, password string) error
}

// TokenClaims is the information carried by an access token.
type TokenClaims struct {
	UserID    string
	Email     string
	ExpiresAt time.Time
}

// TokenManager issues and verifies access tokens.
type TokenManager interface {
	// GenerateToken creates a signed token for the given user.
	GenerateToken(userID, email string) (token string, expiresAt time.Time, err error)
	// ParseToken verifies the token signature and expiry and returns its claims.
	// It returns domain.ErrInvalidToken for any invalid token.
	ParseToken(token string) (TokenClaims, error)
}
