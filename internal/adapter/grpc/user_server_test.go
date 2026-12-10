package grpc

import (
	"context"
	"io"
	"log/slog"
	"net"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"

	userv1 "github.com/PornthaweeWork/lottery/api/proto/user/v1"
	"github.com/PornthaweeWork/lottery/internal/application"
	"github.com/PornthaweeWork/lottery/internal/domain"
	"github.com/PornthaweeWork/lottery/internal/port"
	"github.com/PornthaweeWork/lottery/internal/port/mock"
)

const validToken = "valid-token"

// newTestClient starts an in-memory gRPC server backed by a real
// UserService with a mocked repository.
func newTestClient(t *testing.T, repo *mock.UserRepository) userv1.UserServiceClient {
	t.Helper()
	tokens := &mock.TokenManager{
		ParseTokenFunc: func(token string) (port.TokenClaims, error) {
			if token == validToken {
				return port.TokenClaims{UserID: "id-1"}, nil
			}
			return port.TokenClaims{}, domain.ErrInvalidToken
		},
	}
	service := application.NewUserService(repo, &mock.PasswordHasher{}, tokens)
	server := NewServer(service, tokens, slog.New(slog.NewTextHandler(io.Discard, nil)))

	listener := bufconn.Listen(1 << 20)
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(server.Stop)

	conn, err := grpc.NewClient("passthrough:///bufnet",
		grpc.WithContextDialer(func(context.Context, string) (net.Conn, error) { return listener.Dial() }),
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return userv1.NewUserServiceClient(conn)
}

func authContext(token string) context.Context {
	return metadata.AppendToOutgoingContext(context.Background(), AuthorizationMetadataKey, "Bearer "+token)
}

func TestGRPC_RequiresValidToken(t *testing.T) {
	client := newTestClient(t, &mock.UserRepository{})

	_, err := client.GetUser(context.Background(), &userv1.GetUserRequest{Id: "id-1"})
	if status.Code(err) != codes.Unauthenticated {
		t.Fatalf("no token code = %v", status.Code(err))
	}
	_, err = client.GetUser(authContext("bad"), &userv1.GetUserRequest{Id: "id-1"})
	if status.Code(err) != codes.Unauthenticated {
		t.Fatalf("bad token code = %v", status.Code(err))
	}
}

func TestGRPC_CreateUser(t *testing.T) {
	repo := &mock.UserRepository{
		CreateFunc: func(_ context.Context, u domain.User) (domain.User, error) {
			if u.Email == "taken@example.com" {
				return domain.User{}, domain.ErrEmailAlreadyExists
			}
			u.ID = "id-2"
			return u, nil
		},
	}
	client := newTestClient(t, repo)

	resp, err := client.CreateUser(authContext(validToken), &userv1.CreateUserRequest{
		Name: "Bob", Email: "bob@example.com", Password: "secret123",
	})
	if err != nil {
		t.Fatalf("CreateUser() error = %v", err)
	}
	if resp.GetUser().GetId() != "id-2" || resp.GetUser().GetEmail() != "bob@example.com" {
		t.Fatalf("unexpected user %+v", resp.GetUser())
	}

	_, err = client.CreateUser(authContext(validToken), &userv1.CreateUserRequest{Email: "bad"})
	if status.Code(err) != codes.InvalidArgument {
		t.Fatalf("invalid input code = %v", status.Code(err))
	}

	_, err = client.CreateUser(authContext(validToken), &userv1.CreateUserRequest{
		Name: "T", Email: "taken@example.com", Password: "secret123",
	})
	if status.Code(err) != codes.AlreadyExists {
		t.Fatalf("duplicate code = %v", status.Code(err))
	}
}

func TestGRPC_GetUser(t *testing.T) {
	created := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	repo := &mock.UserRepository{
		FindByIDFunc: func(_ context.Context, id string) (domain.User, error) {
			if id == "id-1" {
				return domain.User{ID: id, Name: "Alice", Email: "alice@example.com", CreatedAt: created}, nil
			}
			return domain.User{}, domain.ErrUserNotFound
		},
	}
	client := newTestClient(t, repo)

	resp, err := client.GetUser(authContext(validToken), &userv1.GetUserRequest{Id: "id-1"})
	if err != nil {
		t.Fatalf("GetUser() error = %v", err)
	}
	if resp.GetUser().GetName() != "Alice" || !resp.GetUser().GetCreatedAt().AsTime().Equal(created) {
		t.Fatalf("unexpected user %+v", resp.GetUser())
	}

	_, err = client.GetUser(authContext(validToken), &userv1.GetUserRequest{Id: "missing"})
	if status.Code(err) != codes.NotFound {
		t.Fatalf("missing code = %v", status.Code(err))
	}
	_, err = client.GetUser(authContext(validToken), &userv1.GetUserRequest{})
	if status.Code(err) != codes.InvalidArgument {
		t.Fatalf("empty id code = %v", status.Code(err))
	}
}
