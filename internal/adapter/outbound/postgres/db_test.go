package postgres

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"syscall"
	"testing"
	"testing/fstest"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/puddle/v2"

	"github.com/BCBP-SOLUTIONS-FZC-LLC/iam-audit-log/internal/core/domain"
	pgdomain "github.com/BCBP-SOLUTIONS-FZC-LLC/platform-pgcommon/v2/pkg/domain"
	"github.com/BCBP-SOLUTIONS-FZC-LLC/platform-pgcommon/v2/pkg/pgcommon"
)

func isUnavailable(err error) bool {
	var de *domain.Error
	return errors.As(err, &de) && de.Code == domain.ErrDependencyUnavailable
}

// Connectivity-class failures map to 503 dependency_unavailable (§17);
// integrity and business errors pass through unchanged.
func TestWrapConnErr(t *testing.T) {
	unavailable := []error{
		&pgconn.PgError{Code: "08006", Message: "connection failure"},
		&pgconn.PgError{Code: "53300", Message: "too many connections"},
		&pgconn.PgError{Code: "57P01", Message: "admin shutdown"},
		&pgconn.PgError{Code: "58030", Message: "io error"},
		&pgconn.PgError{Code: "57014", Message: "canceling statement due to statement timeout"},
		puddle.ErrClosedPool,
		io.EOF,
		fmt.Errorf("read: %w", io.ErrUnexpectedEOF),
		&net.OpError{Op: "dial", Err: errors.New("x")},
		fmt.Errorf("w: %w", syscall.ECONNRESET),
		errors.New("dial tcp: connection refused"),
		errors.New("write: broken pipe"),
		errors.New("read: connection reset by peer"),
	}
	for _, err := range unavailable {
		if !isUnavailable(wrapConnErr(err)) {
			t.Errorf("%v: want dependency_unavailable", err)
		}
	}

	passthrough := []error{
		&pgconn.PgError{Code: "23505", Message: "unique_violation"},
		&pgconn.PgError{Code: "42501", Message: "insufficient_privilege"},
		errors.New("business rule"),
		fmt.Errorf("w: %w", syscall.ENOENT),
	}
	for _, err := range passthrough {
		if got := wrapConnErr(err); got != err || isUnavailable(got) {
			t.Errorf("%v: must pass through unchanged, got %v", err, got)
		}
	}

	de := domain.NewError(domain.ErrUnknownEntryType, "x")
	if wrapConnErr(de) != de {
		t.Error("domain errors must pass through")
	}
	if wrapConnErr(nil) != nil {
		t.Error("nil must stay nil")
	}
}

// AL-INV-3: the app pool always takes pgcommon's transaction-local GUC path,
// even when PG_BOUNCER_MODE=false (direct Postgres in dev).
func TestAppPoolConfig_ForcesTransactionLocalGUC_ALINV3(t *testing.T) {
	t.Setenv("PG_BOUNCER_MODE", "false")
	cfg, _ := AppPoolConfig("postgres://app", nil, nil)
	if !cfg.PGBouncerMode {
		t.Fatal("PGBouncerMode must be forced true so app.tenant_id is set_config(..., true)")
	}
}

func TestPoolConfigs(t *testing.T) {
	log := &recLogger{}
	tr := stubTracer{}

	app, _ := AppPoolConfig("postgres://app", log, tr)
	if app.DSN != "postgres://app" || app.GUCProvider == nil || !app.PGBouncerMode || app.Tracer == nil || app.Logger == nil {
		t.Errorf("app pool config: %+v", app)
	}
	appNoTracer, _ := AppPoolConfig("postgres://app", nil, nil)
	if appNoTracer.Tracer != nil || appNoTracer.Logger != nil {
		t.Error("nil tracer/logger must stay unset")
	}

	rec, _ := ReconcilerPoolConfig("postgres://recon", log, tr)
	if rec.DSN != "postgres://recon" || rec.GUCProvider != nil || !rec.PGBouncerMode || rec.Tracer == nil || rec.Logger == nil {
		t.Errorf("reconciler pool config must bind no GUC and force PgBouncer mode: %+v", rec)
	}
	recBare, _ := ReconcilerPoolConfig("postgres://recon", nil, nil)
	if recBare.Tracer != nil || recBare.Logger != nil {
		t.Error("nil tracer/logger must stay unset")
	}
}

// cmd/reconciler has no DATABASE_URL: ConfigFromEnv's "PG_USER/PG_DBNAME
// required" warning describes a DSN the pool never uses and is dropped;
// pool-tuning warnings are kept.
func TestReconcilerPoolConfig_DropsDSNSourceWarnings(t *testing.T) {
	for _, k := range []string{"DATABASE_URL", "PG_USER", "PG_DBNAME", "PG_HOST"} {
		t.Setenv(k, "")
	}
	t.Setenv("PG_MAX_CONNS", "not-a-number")
	_, appWarnings := AppPoolConfig("postgres://app", nil, nil)
	if !hasWarning(appWarnings, "PG_USER/PG_DBNAME") {
		t.Fatalf("precondition: ConfigFromEnv should warn without DATABASE_URL, got %+v", appWarnings)
	}
	_, warnings := ReconcilerPoolConfig("postgres://recon", nil, nil)
	if hasWarning(warnings, "PG_USER/PG_DBNAME") {
		t.Errorf("DSN-source warning kept: %+v", warnings)
	}
	if !hasWarning(warnings, "PG_MAX_CONNS") {
		t.Errorf("pool-tuning warning dropped: %+v", warnings)
	}
}

func hasWarning(ws []pgcommon.ConfigWarning, key string) bool {
	for _, w := range ws {
		if w.Key == key {
			return true
		}
	}
	return false
}

func TestLoggerAdapter_ForwardsAllLevels(t *testing.T) {
	rec := &recLogger{}
	a := NewLoggerAdapter(rec)
	f := pgdomain.Field{Key: "k", Value: 1}
	a.Debug("d", f)
	a.Info("i", f)
	a.Warn("w", f)
	a.Error("e", f)
	want := []string{"debug:d", "info:i", "warn:w", "error:e"}
	for i, w := range want {
		if rec.entries[i] != w {
			t.Errorf("entry %d = %s, want %s", i, rec.entries[i], w)
		}
	}
	if m := fieldMap([]pgdomain.Field{f}); m["k"] != 1 {
		t.Errorf("fieldMap = %v", m)
	}
}

// stubTracer satisfies port.Tracer; real spans come from the telemetry
// adapter (gincommon's TracerProvider).
type stubTracer struct{}

func (stubTracer) StartSpan(ctx context.Context, _ string) (context.Context, func()) {
	return ctx, func() {}
}

func TestWithTx_RoundTrip(t *testing.T) {
	if _, ok := TxFromContext(context.Background()); ok {
		t.Fatal("empty ctx must carry no tx")
	}
	ctx := WithTx(context.Background(), nil)
	if _, ok := TxFromContext(ctx); ok {
		t.Fatal("a nil tx must not be reported as present")
	}
}

// An empty migration set is a logged no-op, not a runner error (pgcommon's
// runner rejects an empty source); it never touches the database.
func TestRunMigrations_EmptySetIsNoOp(t *testing.T) {
	log := &recLogger{}
	if err := runMigrations(context.Background(), fstest.MapFS{}, "postgres://unused", log); err != nil {
		t.Fatal(err)
	}
	if len(log.entries) != 1 || log.entries[0] != "info:migrations: none embedded — nothing to apply" {
		t.Fatalf("log = %v", log.entries)
	}
	if err := runMigrations(context.Background(), fstest.MapFS{}, "postgres://unused", nil); err != nil {
		t.Fatal(err)
	}
}
