package consumer

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/BCBP-SOLUTIONS-FZC-LLC/platform-events/v2/pkg/events"
)

// countingBuilder counts builds and delegates each to mk with its 1-based index.
func countingBuilder(builds *atomic.Int32, mk func(n int32) (events.Consumer, error)) Builder {
	return func(string, events.Handler, ...events.ConsumerOption) (events.Consumer, error) {
		return mk(builds.Add(1))
	}
}

func startFleet(ctx context.Context, t *testing.T, b Builder, init, maxBackoff, healthy time.Duration, onExit func(string, error)) *Fleet {
	t.Helper()
	f, err := NewFleet([]Queue{{Name: "q", URL: "u"}}, b, nil, nil, func(Queue) events.Handler { return nil })
	if err != nil {
		t.Fatal(err)
	}
	f.initialBackoff, f.maxBackoff, f.healthyAfter = init, maxBackoff, healthy
	f.Start(ctx, onExit)
	return f
}

func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(2 * time.Millisecond)
	}
}

// A run that lasted at least healthyAfter resets the backoff, and the backoff
// otherwise doubles up to (and is capped at) maxBackoff: with a 1ns
// healthyAfter every restart waits only initialBackoff; with a huge one it
// is capped.
func TestFleet_BackoffResetAndCap(t *testing.T) {
	for _, tc := range []struct {
		name    string
		healthy time.Duration
	}{
		{"healthy run resets backoff", time.Nanosecond},
		{"unhealthy runs cap backoff", time.Hour},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var builds atomic.Int32
			b := countingBuilder(&builds, func(int32) (events.Consumer, error) {
				return &fakeConsumer{startErr: errors.New("boom"), stopped: make(chan struct{})}, nil
			})
			f := startFleet(context.Background(), t, b, 2*time.Millisecond, 3*time.Millisecond, tc.healthy, nil)
			waitFor(t, "several restarts", func() bool { return builds.Load() >= 5 })
			if err := f.Stop(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

// Canceling the context (or calling Stop) while the supervisor sleeps in its
// backoff ends supervision promptly instead of waiting out the delay.
func TestFleet_StopDuringBackoff(t *testing.T) {
	for _, viaCtx := range []bool{true, false} {
		name := "stop"
		if viaCtx {
			name = "context cancel"
		}
		t.Run(name, func(t *testing.T) {
			var builds atomic.Int32
			b := countingBuilder(&builds, func(int32) (events.Consumer, error) {
				return &fakeConsumer{startErr: errors.New("boom"), stopped: make(chan struct{})}, nil
			})
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			exited := make(chan struct{}, 1)
			f := startFleet(ctx, t, b, time.Hour, time.Hour, time.Hour, func(string, error) { exited <- struct{}{} })
			<-exited // now sleeping in the hour-long backoff
			done := make(chan error, 1)
			go func() {
				if viaCtx {
					cancel()
				}
				done <- f.Stop()
			}()
			select {
			case err := <-done:
				if err != nil {
					t.Fatal(err)
				}
			case <-time.After(3 * time.Second):
				t.Fatal("supervisor did not leave its backoff")
			}
			if n := builds.Load(); n != 1 {
				t.Errorf("builds = %d, want 1 (no restart after shutdown)", n)
			}
		})
	}
}

// A rebuild that keeps failing reports each failure through onExit, keeps the
// consumer marked down, and is abandoned on shutdown (ctx or Stop) mid-retry.
func TestFleet_RebuildRetryAbandonedOnShutdown(t *testing.T) {
	for _, viaCtx := range []bool{true, false} {
		name := "stop"
		if viaCtx {
			name = "context cancel"
		}
		t.Run(name, func(t *testing.T) {
			var builds atomic.Int32
			b := countingBuilder(&builds, func(n int32) (events.Consumer, error) {
				if n == 1 {
					return &fakeConsumer{startErr: errors.New("boom"), stopped: make(chan struct{})}, nil
				}
				return nil, errors.New("sqs down")
			})
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			var mu sync.Mutex
			var errs []error
			f := startFleet(ctx, t, b, time.Millisecond, 3*time.Millisecond, time.Hour, func(_ string, err error) {
				mu.Lock()
				errs = append(errs, err)
				mu.Unlock()
			})
			waitFor(t, "repeated rebuild failures", func() bool { return builds.Load() >= 4 })
			if err := f.Health(context.Background()); err == nil {
				t.Error("a consumer that cannot be rebuilt must not be ready")
			}
			if viaCtx {
				cancel()
			}
			done := make(chan error, 1)
			go func() { done <- f.Stop() }()
			select {
			case err := <-done:
				if err != nil {
					t.Fatal(err)
				}
			case <-time.After(3 * time.Second):
				t.Fatal("rebuild retry loop did not stop")
			}
			mu.Lock()
			defer mu.Unlock()
			if len(errs) < 2 || errs[0].Error() != "boom" || errs[1].Error() != "sqs down" {
				t.Errorf("onExit errors = %v, want the start error then the rebuild error", errs)
			}
		})
	}
}
