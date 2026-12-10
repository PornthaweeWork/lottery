// Package worker contains background jobs that run alongside the servers.
package worker

import (
	"context"
	"log/slog"
	"time"
)

// DefaultReportInterval is how often the user count is logged.
const DefaultReportInterval = 10 * time.Second

// UserCounter returns the total number of users.
// *application.UserService satisfies it.
type UserCounter interface {
	CountUsers(ctx context.Context) (int64, error)
}

// UserCountReporter periodically logs the total number of users.
type UserCountReporter struct {
	counter  UserCounter
	interval time.Duration
	logger   *slog.Logger
}

// NewUserCountReporter creates a reporter. An interval <= 0 uses
// DefaultReportInterval.
func NewUserCountReporter(counter UserCounter, interval time.Duration, logger *slog.Logger) *UserCountReporter {
	if interval <= 0 {
		interval = DefaultReportInterval
	}
	return &UserCountReporter{counter: counter, interval: interval, logger: logger}
}

// Run logs the user count every interval until ctx is cancelled.
// It is meant to be started in its own goroutine: go reporter.Run(ctx).
func (r *UserCountReporter) Run(ctx context.Context) {
	ticker := time.NewTicker(r.interval)
	defer ticker.Stop()

	r.logger.Info("user count reporter started", slog.Duration("interval", r.interval))
	for {
		select {
		case <-ctx.Done():
			r.logger.Info("user count reporter stopped")
			return
		case <-ticker.C:
			r.reportOnce(ctx)
		}
	}
}

// reportOnce queries and logs the current user count. The query is bounded
// by the interval so a slow database cannot pile up overlapping queries.
func (r *UserCountReporter) reportOnce(ctx context.Context) {
	queryCtx, cancel := context.WithTimeout(ctx, r.interval)
	defer cancel()

	count, err := r.counter.CountUsers(queryCtx)
	if err != nil {
		if ctx.Err() == nil {
			r.logger.Error("count users failed", slog.Any("error", err))
		}
		return
	}
	r.logger.Info("total users", slog.Int64("count", count))
}
