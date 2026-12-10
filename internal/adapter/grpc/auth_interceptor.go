package grpc

import (
	"context"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	"github.com/PornthaweeWork/lottery/internal/adapter/http/middleware"
	"github.com/PornthaweeWork/lottery/internal/port"
)

// AuthorizationMetadataKey is the metadata key carrying "Bearer <token>".
const AuthorizationMetadataKey = "authorization"

// UnaryAuthInterceptor rejects calls without a valid JWT in the
// "authorization" metadata and stores the claims in the context.
// Methods listed in publicMethods (full method names) skip authentication.
func UnaryAuthInterceptor(tokens port.TokenManager, publicMethods ...string) grpc.UnaryServerInterceptor {
	public := make(map[string]struct{}, len(publicMethods))
	for _, m := range publicMethods {
		public[m] = struct{}{}
	}

	return func(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
		if _, ok := public[info.FullMethod]; ok {
			return handler(ctx, req)
		}

		md, _ := metadata.FromIncomingContext(ctx)
		values := md.Get(AuthorizationMetadataKey)
		if len(values) == 0 {
			return nil, status.Error(codes.Unauthenticated, "missing authorization metadata")
		}
		token := middleware.ExtractBearerToken(values[0])
		if token == "" {
			return nil, status.Error(codes.Unauthenticated, "authorization metadata must be 'Bearer <token>'")
		}
		claims, err := tokens.ParseToken(token)
		if err != nil {
			return nil, status.Error(codes.Unauthenticated, "invalid or expired token")
		}
		return handler(middleware.ContextWithClaims(ctx, claims), req)
	}
}
