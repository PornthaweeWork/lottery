package application

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/PornthaweeWork/lottery/internal/domain"
	"github.com/PornthaweeWork/lottery/internal/port/mock"
)

var fixedNow = time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)

func newTestService(repo *mock.UserRepository, tokens *mock.TokenManager) *UserService {
	if tokens == nil {
		tokens = &mock.TokenManager{}
	}
	svc := NewUserService(repo, &mock.PasswordHasher{}, tokens)
	svc.now = func() time.Time { return fixedNow }
	return svc
}

func strPtr(s string) *string { return &s }

func TestCreateUser_HashesPasswordAndNormalizesInput(t *testing.T) {
	var stored domain.User
	repo := &mock.UserRepository{
		CreateFunc: func(_ context.Context, u domain.User) (domain.User, error) {
			stored = u
			u.ID = "id-1"
			return u, nil
		},
	}
	svc := newTestService(repo, nil)

	user, err := svc.CreateUser(context.Background(), domain.RegisterUserInput{
		Name: "  Alice ", Email: " Alice@Example.com ", Password: "secret123",
	})
	if err != nil {
		t.Fatalf("CreateUser() error = %v", err)
	}
	if user.ID != "id-1" {
		t.Fatalf("ID = %q", user.ID)
	}
	if stored.Name != "Alice" || stored.Email != "alice@example.com" {
		t.Fatalf("input not normalized: %+v", stored)
	}
	if stored.PasswordHash != "hashed:secret123" {
		t.Fatalf("password not hashed: %q", stored.PasswordHash)
	}
	if !stored.CreatedAt.Equal(fixedNow) {
		t.Fatalf("CreatedAt = %v", stored.CreatedAt)
	}
}

func TestCreateUser_ValidationErrorDoesNotTouchRepository(t *testing.T) {
	svc := newTestService(&mock.UserRepository{}, nil) // any repo call would fail with errNotStubbed

	_, err := svc.CreateUser(context.Background(), domain.RegisterUserInput{Email: "bad"})
	if !errors.Is(err, domain.ErrValidation) {
		t.Fatalf("error = %v, want ErrValidation", err)
	}
}

func TestCreateUser_DuplicateEmail(t *testing.T) {
	repo := &mock.UserRepository{
		CreateFunc: func(context.Context, domain.User) (domain.User, error) {
			return domain.User{}, domain.ErrEmailAlreadyExists
		},
	}
	svc := newTestService(repo, nil)

	_, err := svc.RegisterUser(context.Background(), domain.RegisterUserInput{Name: "A", Email: "a@b.com", Password: "secret123"})
	if !errors.Is(err, domain.ErrEmailAlreadyExists) {
		t.Fatalf("error = %v, want ErrEmailAlreadyExists", err)
	}
}

func TestCreateUser_HashFailure(t *testing.T) {
	svc := NewUserService(&mock.UserRepository{}, &mock.PasswordHasher{HashErr: errors.New("boom")}, &mock.TokenManager{})

	_, err := svc.CreateUser(context.Background(), domain.RegisterUserInput{Name: "A", Email: "a@b.com", Password: "secret123"})
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestAuthenticateUser(t *testing.T) {
	existing := domain.User{ID: "id-1", Email: "alice@example.com", PasswordHash: "hashed:secret123"}
	repo := &mock.UserRepository{
		FindByEmailFunc: func(_ context.Context, email string) (domain.User, error) {
			if email == existing.Email {
				return existing, nil
			}
			return domain.User{}, domain.ErrUserNotFound
		},
	}
	expiresAt := fixedNow.Add(time.Hour)
	tokens := &mock.TokenManager{
		GenerateTokenFunc: func(userID, email string) (string, time.Time, error) {
			return "token-for-" + userID, expiresAt, nil
		},
	}
	svc := newTestService(repo, tokens)

	t.Run("success with case-insensitive email", func(t *testing.T) {
		result, err := svc.AuthenticateUser(context.Background(), domain.LoginInput{Email: "ALICE@example.com", Password: "secret123"})
		if err != nil {
			t.Fatalf("AuthenticateUser() error = %v", err)
		}
		if result.AccessToken != "token-for-id-1" || result.TokenType != "Bearer" || !result.ExpiresAt.Equal(expiresAt) {
			t.Fatalf("unexpected result %+v", result)
		}
	})

	t.Run("wrong password", func(t *testing.T) {
		_, err := svc.AuthenticateUser(context.Background(), domain.LoginInput{Email: existing.Email, Password: "wrong"})
		if !errors.Is(err, domain.ErrInvalidCredentials) {
			t.Fatalf("error = %v, want ErrInvalidCredentials", err)
		}
	})

	t.Run("unknown email returns same error", func(t *testing.T) {
		_, err := svc.AuthenticateUser(context.Background(), domain.LoginInput{Email: "nobody@example.com", Password: "secret123"})
		if !errors.Is(err, domain.ErrInvalidCredentials) {
			t.Fatalf("error = %v, want ErrInvalidCredentials", err)
		}
	})

	t.Run("missing fields", func(t *testing.T) {
		_, err := svc.AuthenticateUser(context.Background(), domain.LoginInput{})
		if !errors.Is(err, domain.ErrValidation) {
			t.Fatalf("error = %v, want ErrValidation", err)
		}
	})
}

func TestAuthenticateUser_RepositoryFailure(t *testing.T) {
	dbErr := errors.New("db down")
	repo := &mock.UserRepository{
		FindByEmailFunc: func(context.Context, string) (domain.User, error) { return domain.User{}, dbErr },
	}
	svc := newTestService(repo, nil)

	_, err := svc.AuthenticateUser(context.Background(), domain.LoginInput{Email: "a@b.com", Password: "x"})
	if !errors.Is(err, dbErr) {
		t.Fatalf("error = %v, want %v", err, dbErr)
	}
}

func TestGetUserByID(t *testing.T) {
	repo := &mock.UserRepository{
		FindByIDFunc: func(_ context.Context, id string) (domain.User, error) {
			if id == "id-1" {
				return domain.User{ID: id}, nil
			}
			return domain.User{}, domain.ErrUserNotFound
		},
	}
	svc := newTestService(repo, nil)

	if u, err := svc.GetUserByID(context.Background(), "id-1"); err != nil || u.ID != "id-1" {
		t.Fatalf("GetUserByID() = %+v, %v", u, err)
	}
	if _, err := svc.GetUserByID(context.Background(), "missing"); !errors.Is(err, domain.ErrUserNotFound) {
		t.Fatalf("error = %v, want ErrUserNotFound", err)
	}
}

func TestListUsers_NormalizesFilter(t *testing.T) {
	var got domain.ListUsersFilter
	repo := &mock.UserRepository{
		ListFunc: func(_ context.Context, f domain.ListUsersFilter) ([]domain.User, error) {
			got = f
			return []domain.User{{ID: "1"}, {ID: "2"}}, nil
		},
	}
	svc := newTestService(repo, nil)

	users, err := svc.ListUsers(context.Background(), domain.ListUsersFilter{Limit: 0})
	if err != nil || len(users) != 2 {
		t.Fatalf("ListUsers() = %v, %v", users, err)
	}
	if got.Limit != domain.DefaultListLimit {
		t.Fatalf("limit = %d, want %d", got.Limit, domain.DefaultListLimit)
	}
}

func TestUpdateUser(t *testing.T) {
	var gotInput domain.UpdateUserInput
	repo := &mock.UserRepository{
		UpdateFunc: func(_ context.Context, id string, in domain.UpdateUserInput) (domain.User, error) {
			gotInput = in
			return domain.User{ID: id, Name: *in.Name, Email: *in.Email}, nil
		},
	}
	svc := newTestService(repo, nil)

	user, err := svc.UpdateUser(context.Background(), "id-1", domain.UpdateUserInput{Name: strPtr(" Bob "), Email: strPtr("BOB@Example.com")})
	if err != nil {
		t.Fatalf("UpdateUser() error = %v", err)
	}
	if *gotInput.Name != "Bob" || *gotInput.Email != "bob@example.com" || user.Name != "Bob" {
		t.Fatalf("input not normalized: name=%q email=%q", *gotInput.Name, *gotInput.Email)
	}

	if _, err := svc.UpdateUser(context.Background(), "id-1", domain.UpdateUserInput{}); !errors.Is(err, domain.ErrValidation) {
		t.Fatalf("empty update error = %v, want ErrValidation", err)
	}
}

func TestDeleteUserAndCountUsers(t *testing.T) {
	deleted := ""
	repo := &mock.UserRepository{
		DeleteFunc: func(_ context.Context, id string) error { deleted = id; return nil },
		CountFunc:  func(context.Context) (int64, error) { return 42, nil },
	}
	svc := newTestService(repo, nil)

	if err := svc.DeleteUser(context.Background(), "id-9"); err != nil || deleted != "id-9" {
		t.Fatalf("DeleteUser() err=%v deleted=%q", err, deleted)
	}
	if n, err := svc.CountUsers(context.Background()); err != nil || n != 42 {
		t.Fatalf("CountUsers() = %d, %v", n, err)
	}
}
