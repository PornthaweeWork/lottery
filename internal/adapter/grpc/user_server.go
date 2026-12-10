// Package grpc exposes CreateUser and GetUser over gRPC.
package grpc

import (
	"context"
	"errors"
	"log/slog"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	userv1 "github.com/PornthaweeWork/lottery/api/proto/user/v1"
	"github.com/PornthaweeWork/lottery/internal/domain"
	"github.com/PornthaweeWork/lottery/internal/port"
)

// UserUseCases is the subset of the application layer used by the gRPC
// server. *application.UserService satisfies it.
type UserUseCases interface {
	CreateUser(ctx context.Context, input domain.RegisterUserInput) (domain.User, error)
	GetUserByID(ctx context.Context, id string) (domain.User, error)
}

// UserServer implements userv1.UserServiceServer.
type UserServer struct {
	userv1.UnimplementedUserServiceServer
	users  UserUseCases
	logger *slog.Logger
}

// NewUserServer creates a UserServer.
func NewUserServer(users UserUseCases, logger *slog.Logger) *UserServer {
	return &UserServer{users: users, logger: logger}
}

// NewServer returns a *grpc.Server with logging and JWT interceptors and the
// UserService registered.
func NewServer(users UserUseCases, tokens port.TokenManager, logger *slog.Logger) *grpc.Server {
	server := grpc.NewServer(grpc.ChainUnaryInterceptor(
		UnaryLoggingInterceptor(logger),
		UnaryAuthInterceptor(tokens),
	))
	userv1.RegisterUserServiceServer(server, NewUserServer(users, logger))
	return server
}

// CreateUser registers a new user.
func (s *UserServer) CreateUser(ctx context.Context, req *userv1.CreateUserRequest) (*userv1.CreateUserResponse, error) {
	user, err := s.users.CreateUser(ctx, domain.RegisterUserInput{
		Name:     req.GetName(),
		Email:    req.GetEmail(),
		Password: req.GetPassword(),
	})
	if err != nil {
		return nil, s.toStatusError(err)
	}
	return &userv1.CreateUserResponse{User: toProtoUser(user)}, nil
}

// GetUser returns the user with the given ID.
func (s *UserServer) GetUser(ctx context.Context, req *userv1.GetUserRequest) (*userv1.GetUserResponse, error) {
	if req.GetId() == "" {
		return nil, status.Error(codes.InvalidArgument, "id is required")
	}
	user, err := s.users.GetUserByID(ctx, req.GetId())
	if err != nil {
		return nil, s.toStatusError(err)
	}
	return &userv1.GetUserResponse{User: toProtoUser(user)}, nil
}

func toProtoUser(u domain.User) *userv1.User {
	return &userv1.User{
		Id:        u.ID,
		Name:      u.Name,
		Email:     u.Email,
		CreatedAt: timestamppb.New(u.CreatedAt),
	}
}

// toStatusError maps domain errors to gRPC status codes.
func (s *UserServer) toStatusError(err error) error {
	switch {
	case errors.Is(err, domain.ErrValidation):
		return status.Error(codes.InvalidArgument, err.Error())
	case errors.Is(err, domain.ErrUserNotFound):
		return status.Error(codes.NotFound, err.Error())
	case errors.Is(err, domain.ErrEmailAlreadyExists):
		return status.Error(codes.AlreadyExists, err.Error())
	case errors.Is(err, domain.ErrInvalidCredentials), errors.Is(err, domain.ErrInvalidToken):
		return status.Error(codes.Unauthenticated, err.Error())
	default:
		s.logger.Error("internal error", slog.Any("error", err))
		return status.Error(codes.Internal, "internal server error")
	}
}
