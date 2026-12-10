package http

import (
	"context"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/PornthaweeWork/lottery/internal/application"
	"github.com/PornthaweeWork/lottery/internal/domain"
)

// UserUseCases is the subset of the application layer used by the HTTP
// handlers. *application.UserService satisfies it.
type UserUseCases interface {
	RegisterUser(ctx context.Context, input domain.RegisterUserInput) (domain.User, error)
	AuthenticateUser(ctx context.Context, input domain.LoginInput) (application.AuthResult, error)
	CreateUser(ctx context.Context, input domain.RegisterUserInput) (domain.User, error)
	GetUserByID(ctx context.Context, id string) (domain.User, error)
	ListUsers(ctx context.Context, filter domain.ListUsersFilter) ([]domain.User, error)
	UpdateUser(ctx context.Context, id string, input domain.UpdateUserInput) (domain.User, error)
	DeleteUser(ctx context.Context, id string) error
}

// UserHandler serves the authentication and user endpoints.
type UserHandler struct {
	users  UserUseCases
	logger *slog.Logger
}

// NewUserHandler creates a UserHandler.
func NewUserHandler(users UserUseCases, logger *slog.Logger) *UserHandler {
	return &UserHandler{users: users, logger: logger}
}

// Request bodies.
type (
	registerUserRequest struct {
		Name     string `json:"name"`
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	loginRequest struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	updateUserRequest struct {
		Name  *string `json:"name"`
		Email *string `json:"email"`
	}
)

// Response bodies.
type (
	// LoginResponse is returned by POST /auth/login.
	LoginResponse struct {
		AccessToken string       `json:"access_token"`
		TokenType   string       `json:"token_type"`
		ExpiresAt   time.Time    `json:"expires_at"`
		User        UserResponse `json:"user"`
	}
	// ListUsersResponse is returned by GET /users.
	ListUsersResponse struct {
		Data   []UserResponse `json:"data"`
		Limit  int64          `json:"limit"`
		Offset int64          `json:"offset"`
	}
)

// Register handles POST /api/v1/auth/register.
func (h *UserHandler) Register(w http.ResponseWriter, r *http.Request) {
	h.createUser(w, r, h.users.RegisterUser)
}

// Login handles POST /api/v1/auth/login.
func (h *UserHandler) Login(w http.ResponseWriter, r *http.Request) {
	var req loginRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, h.logger, err)
		return
	}
	result, err := h.users.AuthenticateUser(r.Context(), domain.LoginInput{Email: req.Email, Password: req.Password})
	if err != nil {
		writeError(w, h.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, LoginResponse{
		AccessToken: result.AccessToken,
		TokenType:   result.TokenType,
		ExpiresAt:   result.ExpiresAt,
		User:        toUserResponse(result.User),
	})
}

// CreateUser handles POST /api/v1/users.
func (h *UserHandler) CreateUser(w http.ResponseWriter, r *http.Request) {
	h.createUser(w, r, h.users.CreateUser)
}

// GetUser handles GET /api/v1/users/{id}.
func (h *UserHandler) GetUser(w http.ResponseWriter, r *http.Request) {
	user, err := h.users.GetUserByID(r.Context(), r.PathValue("id"))
	if err != nil {
		writeError(w, h.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, toUserResponse(user))
}

// ListUsers handles GET /api/v1/users?limit=&offset=.
func (h *UserHandler) ListUsers(w http.ResponseWriter, r *http.Request) {
	filter, err := parseListUsersFilter(r)
	if err != nil {
		writeError(w, h.logger, err)
		return
	}
	filter = filter.Normalize()

	users, err := h.users.ListUsers(r.Context(), filter)
	if err != nil {
		writeError(w, h.logger, err)
		return
	}
	data := make([]UserResponse, 0, len(users))
	for _, u := range users {
		data = append(data, toUserResponse(u))
	}
	writeJSON(w, http.StatusOK, ListUsersResponse{Data: data, Limit: filter.Limit, Offset: filter.Offset})
}

// UpdateUser handles PATCH /api/v1/users/{id}.
func (h *UserHandler) UpdateUser(w http.ResponseWriter, r *http.Request) {
	var req updateUserRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, h.logger, err)
		return
	}
	user, err := h.users.UpdateUser(r.Context(), r.PathValue("id"), domain.UpdateUserInput{Name: req.Name, Email: req.Email})
	if err != nil {
		writeError(w, h.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, toUserResponse(user))
}

// DeleteUser handles DELETE /api/v1/users/{id}.
func (h *UserHandler) DeleteUser(w http.ResponseWriter, r *http.Request) {
	if err := h.users.DeleteUser(r.Context(), r.PathValue("id")); err != nil {
		writeError(w, h.logger, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// createUser is shared by Register and CreateUser.
func (h *UserHandler) createUser(
	w http.ResponseWriter,
	r *http.Request,
	create func(context.Context, domain.RegisterUserInput) (domain.User, error),
) {
	var req registerUserRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, h.logger, err)
		return
	}
	user, err := create(r.Context(), domain.RegisterUserInput{Name: req.Name, Email: req.Email, Password: req.Password})
	if err != nil {
		writeError(w, h.logger, err)
		return
	}
	w.Header().Set("Location", "/api/v1/users/"+user.ID)
	writeJSON(w, http.StatusCreated, toUserResponse(user))
}

// parseListUsersFilter reads the optional limit and offset query parameters.
func parseListUsersFilter(r *http.Request) (domain.ListUsersFilter, error) {
	verr := &domain.ValidationError{}
	var filter domain.ListUsersFilter
	query := r.URL.Query()

	parse := func(name string, dst *int64) {
		raw := query.Get(name)
		if raw == "" {
			return
		}
		value, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || value < 0 {
			verr.Fields = append(verr.Fields, domain.FieldError{Field: name, Message: "must be a non-negative integer"})
			return
		}
		*dst = value
	}
	parse("limit", &filter.Limit)
	parse("offset", &filter.Offset)

	if len(verr.Fields) > 0 {
		return filter, verr
	}
	return filter, nil
}
