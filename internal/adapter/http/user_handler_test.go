package http

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/PornthaweeWork/lottery/internal/application"
	"github.com/PornthaweeWork/lottery/internal/domain"
	"github.com/PornthaweeWork/lottery/internal/port"
	"github.com/PornthaweeWork/lottery/internal/port/mock"
)

const validToken = "valid-token"

// newTestServer builds the full router on top of a real UserService whose
// MongoDB repository is mocked.
func newTestServer(t *testing.T, repo *mock.UserRepository) http.Handler {
	t.Helper()
	tokens := &mock.TokenManager{
		GenerateTokenFunc: func(string, string) (string, time.Time, error) {
			return validToken, time.Now().Add(time.Hour), nil
		},
		ParseTokenFunc: func(token string) (port.TokenClaims, error) {
			if token == validToken {
				return port.TokenClaims{UserID: "id-1"}, nil
			}
			return port.TokenClaims{}, domain.ErrInvalidToken
		},
	}
	service := application.NewUserService(repo, &mock.PasswordHasher{}, tokens)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	return NewRouter(NewUserHandler(service, logger), tokens, logger)
}

func doRequest(t *testing.T, h http.Handler, method, path, body string, authenticated bool) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if authenticated {
		req.Header.Set("Authorization", "Bearer "+validToken)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func decodeBody[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var v T
	if err := json.NewDecoder(rec.Body).Decode(&v); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	return v
}

func TestRegister(t *testing.T) {
	repo := &mock.UserRepository{
		CreateFunc: func(_ context.Context, u domain.User) (domain.User, error) {
			if u.Email == "taken@example.com" {
				return domain.User{}, domain.ErrEmailAlreadyExists
			}
			u.ID = "id-1"
			return u, nil
		},
	}
	srv := newTestServer(t, repo)

	t.Run("created", func(t *testing.T) {
		rec := doRequest(t, srv, http.MethodPost, "/api/v1/auth/register",
			`{"name":"Alice","email":"alice@example.com","password":"secret123"}`, false)
		if rec.Code != http.StatusCreated {
			t.Fatalf("status = %d body=%s", rec.Code, rec.Body)
		}
		if strings.Contains(rec.Body.String(), "password") {
			t.Fatal("response must not expose the password hash")
		}
		user := decodeBody[UserResponse](t, rec)
		if user.ID != "id-1" || user.Email != "alice@example.com" {
			t.Fatalf("unexpected user %+v", user)
		}
		if rec.Header().Get("Location") != "/api/v1/users/id-1" {
			t.Fatalf("Location = %q", rec.Header().Get("Location"))
		}
	})

	t.Run("validation error", func(t *testing.T) {
		rec := doRequest(t, srv, http.MethodPost, "/api/v1/auth/register", `{"name":"","email":"bad","password":"1"}`, false)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("status = %d", rec.Code)
		}
		if body := decodeBody[ErrorResponse](t, rec); len(body.Fields) != 3 {
			t.Fatalf("fields = %+v", body.Fields)
		}
	})

	t.Run("malformed JSON", func(t *testing.T) {
		rec := doRequest(t, srv, http.MethodPost, "/api/v1/auth/register", `{"name":`, false)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("status = %d", rec.Code)
		}
	})

	t.Run("unknown field", func(t *testing.T) {
		rec := doRequest(t, srv, http.MethodPost, "/api/v1/auth/register", `{"name":"A","email":"a@b.com","password":"secret123","admin":true}`, false)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("status = %d", rec.Code)
		}
	})

	t.Run("duplicate email", func(t *testing.T) {
		rec := doRequest(t, srv, http.MethodPost, "/api/v1/auth/register",
			`{"name":"A","email":"taken@example.com","password":"secret123"}`, false)
		if rec.Code != http.StatusConflict {
			t.Fatalf("status = %d", rec.Code)
		}
	})
}

func TestLogin(t *testing.T) {
	repo := &mock.UserRepository{
		FindByEmailFunc: func(_ context.Context, email string) (domain.User, error) {
			if email == "alice@example.com" {
				return domain.User{ID: "id-1", Email: email, PasswordHash: "hashed:secret123"}, nil
			}
			return domain.User{}, domain.ErrUserNotFound
		},
	}
	srv := newTestServer(t, repo)

	rec := doRequest(t, srv, http.MethodPost, "/api/v1/auth/login", `{"email":"alice@example.com","password":"secret123"}`, false)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body)
	}
	if body := decodeBody[LoginResponse](t, rec); body.AccessToken != validToken || body.TokenType != "Bearer" {
		t.Fatalf("unexpected login response %+v", body)
	}

	rec = doRequest(t, srv, http.MethodPost, "/api/v1/auth/login", `{"email":"alice@example.com","password":"wrong"}`, false)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("wrong password status = %d", rec.Code)
	}
}

func TestUserEndpointsRequireToken(t *testing.T) {
	srv := newTestServer(t, &mock.UserRepository{})
	for _, route := range []struct{ method, path string }{
		{http.MethodPost, "/api/v1/users"},
		{http.MethodGet, "/api/v1/users"},
		{http.MethodGet, "/api/v1/users/id-1"},
		{http.MethodPatch, "/api/v1/users/id-1"},
		{http.MethodDelete, "/api/v1/users/id-1"},
	} {
		rec := doRequest(t, srv, route.method, route.path, `{}`, false)
		if rec.Code != http.StatusUnauthorized {
			t.Errorf("%s %s status = %d, want 401", route.method, route.path, rec.Code)
		}
	}
}

func TestUserCRUD(t *testing.T) {
	stored := domain.User{ID: "id-1", Name: "Alice", Email: "alice@example.com", CreatedAt: time.Now()}
	repo := &mock.UserRepository{
		CreateFunc: func(_ context.Context, u domain.User) (domain.User, error) { u.ID = "id-2"; return u, nil },
		FindByIDFunc: func(_ context.Context, id string) (domain.User, error) {
			if id == stored.ID {
				return stored, nil
			}
			return domain.User{}, domain.ErrUserNotFound
		},
		ListFunc: func(_ context.Context, f domain.ListUsersFilter) ([]domain.User, error) {
			return []domain.User{stored}, nil
		},
		UpdateFunc: func(_ context.Context, id string, in domain.UpdateUserInput) (domain.User, error) {
			u := stored
			u.Name = *in.Name
			return u, nil
		},
		DeleteFunc: func(_ context.Context, id string) error {
			if id != stored.ID {
				return domain.ErrUserNotFound
			}
			return nil
		},
	}
	srv := newTestServer(t, repo)

	t.Run("create", func(t *testing.T) {
		rec := doRequest(t, srv, http.MethodPost, "/api/v1/users", `{"name":"Bob","email":"bob@example.com","password":"secret123"}`, true)
		if rec.Code != http.StatusCreated {
			t.Fatalf("status = %d body=%s", rec.Code, rec.Body)
		}
	})

	t.Run("get", func(t *testing.T) {
		rec := doRequest(t, srv, http.MethodGet, "/api/v1/users/id-1", "", true)
		if rec.Code != http.StatusOK || decodeBody[UserResponse](t, rec).Name != "Alice" {
			t.Fatalf("status = %d", rec.Code)
		}
	})

	t.Run("get missing", func(t *testing.T) {
		if rec := doRequest(t, srv, http.MethodGet, "/api/v1/users/nope", "", true); rec.Code != http.StatusNotFound {
			t.Fatalf("status = %d", rec.Code)
		}
	})

	t.Run("list", func(t *testing.T) {
		rec := doRequest(t, srv, http.MethodGet, "/api/v1/users?limit=500&offset=0", "", true)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d", rec.Code)
		}
		body := decodeBody[ListUsersResponse](t, rec)
		if len(body.Data) != 1 || body.Limit != domain.MaxListLimit {
			t.Fatalf("unexpected list response %+v", body)
		}
	})

	t.Run("list invalid query", func(t *testing.T) {
		if rec := doRequest(t, srv, http.MethodGet, "/api/v1/users?limit=abc", "", true); rec.Code != http.StatusBadRequest {
			t.Fatalf("status = %d", rec.Code)
		}
	})

	t.Run("update", func(t *testing.T) {
		rec := doRequest(t, srv, http.MethodPatch, "/api/v1/users/id-1", `{"name":"Alice B"}`, true)
		if rec.Code != http.StatusOK || decodeBody[UserResponse](t, rec).Name != "Alice B" {
			t.Fatalf("status = %d body=%s", rec.Code, rec.Body)
		}
	})

	t.Run("update empty body", func(t *testing.T) {
		if rec := doRequest(t, srv, http.MethodPatch, "/api/v1/users/id-1", `{}`, true); rec.Code != http.StatusBadRequest {
			t.Fatalf("status = %d", rec.Code)
		}
	})

	t.Run("delete", func(t *testing.T) {
		if rec := doRequest(t, srv, http.MethodDelete, "/api/v1/users/id-1", "", true); rec.Code != http.StatusNoContent {
			t.Fatalf("status = %d", rec.Code)
		}
		if rec := doRequest(t, srv, http.MethodDelete, "/api/v1/users/nope", "", true); rec.Code != http.StatusNotFound {
			t.Fatalf("status = %d", rec.Code)
		}
	})
}

func TestInternalErrorIsHidden(t *testing.T) {
	repo := &mock.UserRepository{
		FindByIDFunc: func(context.Context, string) (domain.User, error) {
			return domain.User{}, io.ErrUnexpectedEOF
		},
	}
	rec := doRequest(t, newTestServer(t, repo), http.MethodGet, "/api/v1/users/id-1", "", true)
	if rec.Code != http.StatusInternalServerError || strings.Contains(rec.Body.String(), "EOF") {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body)
	}
}

func TestHealthz(t *testing.T) {
	if rec := doRequest(t, newTestServer(t, &mock.UserRepository{}), http.MethodGet, "/healthz", "", false); rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
}
