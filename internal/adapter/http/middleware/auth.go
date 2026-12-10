package middleware

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"

	"github.com/PornthaweeWork/lottery/internal/port"
)

type contextKey struct{}

// ClaimsFromContext returns the token claims stored by RequireAuthentication.
func ClaimsFromContext(ctx context.Context) (port.TokenClaims, bool) {
	claims, ok := ctx.Value(contextKey{}).(port.TokenClaims)
	return claims, ok
}

// ContextWithClaims returns a copy of ctx carrying claims.
func ContextWithClaims(ctx context.Context, claims port.TokenClaims) context.Context {
	return context.WithValue(ctx, contextKey{}, claims)
}

// ExtractBearerToken returns the token from an "Authorization: Bearer <token>"
// header value, or "" when the header is missing or malformed.
func ExtractBearerToken(header string) string {
	scheme, token, found := strings.Cut(strings.TrimSpace(header), " ")
	if !found || !strings.EqualFold(scheme, "Bearer") {
		return ""
	}
	return strings.TrimSpace(token)
}

// RequireAuthentication rejects requests without a valid Bearer token and
// stores the token claims in the request context.
func RequireAuthentication(tokens port.TokenManager) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			token := ExtractBearerToken(r.Header.Get("Authorization"))
			if token == "" {
				writeUnauthorized(w, "missing bearer token")
				return
			}
			claims, err := tokens.ParseToken(token)
			if err != nil {
				writeUnauthorized(w, "invalid or expired token")
				return
			}
			next.ServeHTTP(w, r.WithContext(ContextWithClaims(r.Context(), claims)))
		})
	}
}

func writeUnauthorized(w http.ResponseWriter, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("WWW-Authenticate", `Bearer realm="api"`)
	w.WriteHeader(http.StatusUnauthorized)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": message})
}

// Chain applies middlewares so that the first one is the outermost.
func Chain(h http.Handler, middlewares ...func(http.Handler) http.Handler) http.Handler {
	for i := len(middlewares) - 1; i >= 0; i-- {
		h = middlewares[i](h)
	}
	return h
}
