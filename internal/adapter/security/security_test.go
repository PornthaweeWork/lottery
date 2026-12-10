package security

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"github.com/PornthaweeWork/lottery/internal/domain"
)

const testSecret = "0123456789abcdef0123456789abcdef"

func TestBcryptPasswordHasher(t *testing.T) {
	hasher := NewBcryptPasswordHasher(4) // low cost keeps tests fast

	hash, err := hasher.Hash("secret123")
	if err != nil {
		t.Fatalf("Hash() error = %v", err)
	}
	if hash == "secret123" {
		t.Fatal("hash must not equal the plain-text password")
	}
	if err := hasher.Compare(hash, "secret123"); err != nil {
		t.Fatalf("Compare() with correct password error = %v", err)
	}
	if err := hasher.Compare(hash, "wrong"); !errors.Is(err, domain.ErrInvalidCredentials) {
		t.Fatalf("Compare() with wrong password error = %v, want ErrInvalidCredentials", err)
	}
}

func TestNewJWTTokenManager_RejectsWeakConfig(t *testing.T) {
	if _, err := NewJWTTokenManager("short", "issuer", time.Hour); err == nil {
		t.Fatal("expected error for short secret")
	}
	if _, err := NewJWTTokenManager(testSecret, "issuer", 0); err == nil {
		t.Fatal("expected error for zero ttl")
	}
}

func TestJWTTokenManager_GenerateAndParse(t *testing.T) {
	manager, _ := NewJWTTokenManager(testSecret, "user-api", time.Hour)

	token, expiresAt, err := manager.GenerateToken("user-1", "a@b.com")
	if err != nil {
		t.Fatalf("GenerateToken() error = %v", err)
	}
	if !expiresAt.After(time.Now()) {
		t.Fatal("expiresAt must be in the future")
	}

	claims, err := manager.ParseToken(token)
	if err != nil {
		t.Fatalf("ParseToken() error = %v", err)
	}
	if claims.UserID != "user-1" || claims.Email != "a@b.com" {
		t.Fatalf("unexpected claims %+v", claims)
	}
}

func TestJWTTokenManager_ParseRejectsInvalidTokens(t *testing.T) {
	manager, _ := NewJWTTokenManager(testSecret, "user-api", time.Hour)
	valid, _, _ := manager.GenerateToken("user-1", "a@b.com")

	otherSecret, _ := NewJWTTokenManager(strings.Repeat("z", 32), "user-api", time.Hour)
	wrongSignature, _, _ := otherSecret.GenerateToken("user-1", "a@b.com")

	otherIssuer, _ := NewJWTTokenManager(testSecret, "someone-else", time.Hour)
	wrongIssuer, _, _ := otherIssuer.GenerateToken("user-1", "a@b.com")

	expiredManager, _ := NewJWTTokenManager(testSecret, "user-api", time.Hour)
	expiredManager.now = func() time.Time { return time.Now().Add(-2 * time.Hour) }
	expired, _, _ := expiredManager.GenerateToken("user-1", "a@b.com")

	noneAlg, _ := jwt.NewWithClaims(jwt.SigningMethodNone, jwt.MapClaims{
		"sub": "user-1", "iss": "user-api", "exp": time.Now().Add(time.Hour).Unix(),
	}).SignedString(jwt.UnsafeAllowNoneSignatureType)

	tests := map[string]string{
		"empty":           "",
		"garbage":         "not-a-token",
		"tampered":        valid[:len(valid)-2] + "xx",
		"wrong signature": wrongSignature,
		"wrong issuer":    wrongIssuer,
		"expired":         expired,
		"alg none":        noneAlg,
	}
	for name, token := range tests {
		t.Run(name, func(t *testing.T) {
			if _, err := manager.ParseToken(token); !errors.Is(err, domain.ErrInvalidToken) {
				t.Fatalf("ParseToken() error = %v, want ErrInvalidToken", err)
			}
		})
	}
}
