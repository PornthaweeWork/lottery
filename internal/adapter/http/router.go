package http

import (
	"log/slog"
	"net/http"

	"github.com/PornthaweeWork/lottery/internal/adapter/http/middleware"
	"github.com/PornthaweeWork/lottery/internal/port"
)

// NewRouter registers every route and wraps them with the common middleware.
//
// Public:    GET /healthz, POST /api/v1/auth/register, POST /api/v1/auth/login
// Protected: /api/v1/users (JWT required)
func NewRouter(handler *UserHandler, tokens port.TokenManager, logger *slog.Logger) http.Handler {
	mux := http.NewServeMux()
	requireAuth := middleware.RequireAuthentication(tokens)
	protect := func(h http.HandlerFunc) http.Handler { return requireAuth(h) }

	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})

	mux.HandleFunc("POST /api/v1/auth/register", handler.Register)
	mux.HandleFunc("POST /api/v1/auth/login", handler.Login)

	mux.Handle("POST /api/v1/users", protect(handler.CreateUser))
	mux.Handle("GET /api/v1/users", protect(handler.ListUsers))
	mux.Handle("GET /api/v1/users/{id}", protect(handler.GetUser))
	mux.Handle("PATCH /api/v1/users/{id}", protect(handler.UpdateUser))
	mux.Handle("DELETE /api/v1/users/{id}", protect(handler.DeleteUser))

	return middleware.Chain(mux, middleware.RequestLogger(logger))
}
