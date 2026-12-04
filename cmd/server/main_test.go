package main

import (
	"context"
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
)

type warnRec struct{ msgs []string }

func (w *warnRec) Warn(msg string, _ map[string]any) { w.msgs = append(w.msgs, msg) }

func TestRun_MissingConfigExits1(t *testing.T) {
	t.Setenv("APP_ENV", "test")
	t.Setenv("DATABASE_URL", "")
	if code := run(); code != 1 {
		t.Fatalf("exit %d, want 1", code)
	}
}

// AL-INV-10: publisher-side config is never read, only warned about.
func TestWarnForbiddenPublisherConfig_ALINV10(t *testing.T) {
	t.Setenv("SNS_TOPIC_ARN", "")
	t.Setenv("OUTBOX_DATABASE_URL", "")
	w := &warnRec{}
	warnForbiddenPublisherConfig(w)
	if len(w.msgs) != 0 {
		t.Fatalf("unexpected warnings: %v", w.msgs)
	}

	t.Setenv("SNS_TOPIC_ARN", "arn:aws:sns:ap-south-1:1:t")
	t.Setenv("OUTBOX_DATABASE_URL", "postgres://x")
	warnForbiddenPublisherConfig(w)
	if len(w.msgs) != 2 || !strings.Contains(w.msgs[0], "AL-INV-10") {
		t.Fatalf("warnings = %v", w.msgs)
	}
}

// LLD §4.2: audit_events.id is a UUIDv7 (time-ordered).
func TestNewUUIDv7(t *testing.T) {
	id, err := newUUIDv7()
	if err != nil {
		t.Fatal(err)
	}
	if len(id) != 36 || id[14] != '7' {
		t.Fatalf("%q is not a UUIDv7", id)
	}
}

type panicLog struct {
	mu   sync.Mutex
	msgs []map[string]any
}

func (l *panicLog) Error(_ string, f map[string]any) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.msgs = append(l.msgs, f)
}

// count is safe to call while a supervised loop is still logging.
func (l *panicLog) count() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.msgs)
}

// A panicking background loop is recovered, logged with its stack and
// restarted; a loop that returns because ctx ended is not restarted.
func TestSupervise_RestartsAfterPanic(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	log := &panicLog{}
	runs := 0
	supervise(ctx, log, "probe", time.Millisecond, func(ctx context.Context) {
		runs++
		if runs < 3 {
			panic("boom")
		}
		cancel() // third run: a normal exit on shutdown
	})
	if runs != 3 {
		t.Fatalf("runs = %d, want 3 (two panics restarted, then a normal exit)", runs)
	}
	if len(log.msgs) != 2 || log.msgs[0]["loop"] != "probe" || log.msgs[0]["panic"] != "boom" || log.msgs[0]["stack"] == "" {
		t.Fatalf("logged = %v", log.msgs)
	}

	ctx2, cancel2 := context.WithCancel(context.Background())
	cancel2()
	calls := 0
	supervise(ctx2, log, "probe", time.Hour, func(context.Context) { calls++; panic("late") })
	if calls != 1 {
		t.Fatalf("a panic after shutdown must not restart, calls = %d", calls)
	}
}

type failReader struct{}

func (failReader) Read([]byte) (int, error) { return 0, errors.New("entropy exhausted") }

// An exhausted entropy source surfaces as an error from the id minter (the
// ingest path then rejects the entry instead of writing a zero id).
func TestNewUUIDv7_EntropyFailure(t *testing.T) {
	uuid.SetRand(failReader{})
	t.Cleanup(func() { uuid.SetRand(nil) })
	id, err := newUUIDv7()
	if err == nil || id != "" {
		t.Fatalf("newUUIDv7() = %q, %v; want empty id and an error", id, err)
	}
}

// Shutdown arriving during the restart backoff after a panic ends the loop
// without another run.
func TestSupervise_ShutdownDuringBackoff(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	log := &panicLog{}
	var runs atomic.Int32
	done := make(chan struct{})
	go func() {
		defer close(done)
		supervise(ctx, log, "probe", time.Hour, func(context.Context) { runs.Add(1); panic("boom") })
	}()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if log.count() == 1 {
			break
		}
		time.Sleep(time.Millisecond)
	}
	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("supervise did not return when ctx ended during backoff")
	}
	if n := runs.Load(); n != 1 {
		t.Fatalf("runs = %d, want 1", n)
	}
}
