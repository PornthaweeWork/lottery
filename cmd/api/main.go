// Command api starts the user management REST and gRPC APIs.
//
// It wires adapters to the application layer (composition root), starts the
// HTTP server and the background user-count reporter, and shuts everything
// down gracefully on SIGINT/SIGTERM.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"time"

	"google.golang.org/grpc"

	grpcadapter "github.com/PornthaweeWork/lottery/internal/adapter/grpc"
	httpadapter "github.com/PornthaweeWork/lottery/internal/adapter/http"
	"github.com/PornthaweeWork/lottery/internal/adapter/mongodb"
	"github.com/PornthaweeWork/lottery/internal/adapter/security"
	"github.com/PornthaweeWork/lottery/internal/application"
	"github.com/PornthaweeWork/lottery/internal/config"
	"github.com/PornthaweeWork/lottery/internal/worker"
)

func main() {
	if err := run(); err != nil {
		slog.Error("application stopped with error", slog.Any("error", err))
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}
	logger := newLogger(cfg.LogLevel)
	slog.SetDefault(logger)

	// ctx is cancelled on SIGINT or SIGTERM.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// Infrastructure.
	mongoClient, err := mongodb.Connect(ctx, cfg.MongoURI, cfg.MongoConnectTimeout)
	if err != nil {
		return err
	}
	defer func() {
		disconnectCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := mongoClient.Disconnect(disconnectCtx); err != nil {
			logger.Error("disconnect mongodb", slog.Any("error", err))
		}
	}()

	userRepository := mongodb.NewUserRepository(mongoClient.Database(cfg.MongoDatabase))
	if err := userRepository.EnsureIndexes(ctx); err != nil {
		return err
	}
	tokenManager, err := security.NewJWTTokenManager(cfg.JWTSecret, cfg.JWTIssuer, cfg.JWTTTL)
	if err != nil {
		return err
	}
	passwordHasher := security.NewBcryptPasswordHasher(cfg.BcryptCost)

	// Application.
	userService := application.NewUserService(userRepository, passwordHasher, tokenManager)

	// gRPC listener is opened before any server starts so a bad address
	// fails fast without leaving the HTTP server running.
	grpcListener, err := net.Listen("tcp", cfg.GRPCAddr)
	if err != nil {
		return fmt.Errorf("listen grpc: %w", err)
	}
	grpcServer := grpcadapter.NewServer(userService, tokenManager, logger)

	// Background jobs.
	var background sync.WaitGroup
	reporter := worker.NewUserCountReporter(userService, cfg.UserCountInterval, logger)
	background.Add(1)
	go func() {
		defer background.Done()
		reporter.Run(ctx)
	}()

	// HTTP server.
	httpServer := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           httpadapter.NewRouter(httpadapter.NewUserHandler(userService, logger), tokenManager, logger),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	serverErrors := make(chan error, 2)
	go func() {
		logger.Info("grpc server listening", slog.String("addr", cfg.GRPCAddr))
		if err := grpcServer.Serve(grpcListener); err != nil {
			serverErrors <- fmt.Errorf("grpc server: %w", err)
		}
	}()
	go func() {
		logger.Info("http server listening", slog.String("addr", cfg.HTTPAddr))
		if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			serverErrors <- fmt.Errorf("http server: %w", err)
		}
	}()

	// Wait for a shutdown signal or a fatal server error.
	var runErr error
	select {
	case <-ctx.Done():
		logger.Info("shutdown signal received")
	case runErr = <-serverErrors:
		stop()
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
	defer cancel()
	if err := httpServer.Shutdown(shutdownCtx); err != nil {
		logger.Error("http server shutdown", slog.Any("error", err))
	}
	stopGRPCServer(shutdownCtx, grpcServer)
	background.Wait()

	logger.Info("shutdown complete")
	return runErr
}

// stopGRPCServer waits for in-flight RPCs to finish, forcing the stop when
// ctx expires.
func stopGRPCServer(ctx context.Context, server *grpc.Server) {
	stopped := make(chan struct{})
	go func() {
		server.GracefulStop()
		close(stopped)
	}()
	select {
	case <-stopped:
	case <-ctx.Done():
		server.Stop()
	}
}

// newLogger returns a JSON structured logger at the requested level.
func newLogger(level string) *slog.Logger {
	var lvl slog.Level
	switch strings.ToLower(level) {
	case "debug":
		lvl = slog.LevelDebug
	case "warn":
		lvl = slog.LevelWarn
	case "error":
		lvl = slog.LevelError
	default:
		lvl = slog.LevelInfo
	}
	return slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: lvl}))
}
