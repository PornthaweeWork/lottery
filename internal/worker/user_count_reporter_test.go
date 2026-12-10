package worker

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type counterFunc func(ctx context.Context) (int64, error)

func (f counterFunc) CountUsers(ctx context.Context) (int64, error) { return f(ctx) }

// syncBuffer is a goroutine-safe bytes.Buffer for capturing logs.
type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func TestUserCountReporter_LogsCountPeriodicallyAndStops(t *testing.T) {
	var calls atomic.Int32
	counter := counterFunc(func(context.Context) (int64, error) {
		calls.Add(1)
		return 7, nil
	})
	logs := &syncBuffer{}
	reporter := NewUserCountReporter(counter, 10*time.Millisecond, slog.New(slog.NewTextHandler(logs, nil)))

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		reporter.Run(ctx)
		close(done)
	}()

	deadline := time.After(2 * time.Second)
	for calls.Load() < 3 {
		select {
		case <-deadline:
			t.Fatalf("expected at least 3 reports, got %d", calls.Load())
		case <-time.After(5 * time.Millisecond):
		}
	}
	cancel()

	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("Run did not return after context cancellation")
	}

	if out := logs.String(); !strings.Contains(out, "total users") || !strings.Contains(out, "count=7") {
		t.Fatalf("unexpected logs: %s", out)
	}
}

func TestUserCountReporter_LogsErrors(t *testing.T) {
	logs := &syncBuffer{}
	reporter := NewUserCountReporter(
		counterFunc(func(context.Context) (int64, error) { return 0, errors.New("db down") }),
		time.Second,
		slog.New(slog.NewTextHandler(logs, nil)),
	)
	reporter.reportOnce(context.Background())

	if !strings.Contains(logs.String(), "count users failed") {
		t.Fatalf("expected error log, got %s", logs.String())
	}
}

func TestNewUserCountReporter_DefaultInterval(t *testing.T) {
	r := NewUserCountReporter(nil, 0, slog.Default())
	if r.interval != DefaultReportInterval {
		t.Fatalf("interval = %v, want %v", r.interval, DefaultReportInterval)
	}
}
