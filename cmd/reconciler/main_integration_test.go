//go:build integration

package main

import (
	"context"
	"errors"
	"github.com/BCBP-SOLUTIONS-FZC-LLC/platform-pgcommon/v2/pkg/pgcommon"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"
	"os"
	"testing"
	"time"

	"github.com/BCBP-SOLUTIONS-FZC-LLC/iam-audit-log/cmd/reconciler/jobs"
	pgadapter "github.com/BCBP-SOLUTIONS-FZC-LLC/iam-audit-log/internal/adapter/outbound/postgres"
	"github.com/BCBP-SOLUTIONS-FZC-LLC/iam-audit-log/test/fixtures"
)

// Drives the real run() against PostgreSQL 19 with stub jobs: the job gets
// the audit_reconciler pool and the configured knobs, and its outcome maps
// to the CronJob exit code.
func TestRun_DispatchesJobAgainstPostgres(t *testing.T) {
	dsn := fixtures.StartPostgres(t)
	// cmd/server migrates in production; the run claims its job lease in
	// reconciler_job_lease (migration 000011).
	if err := pgadapter.RunMigrations(context.Background(), dsn, nil); err != nil {
		t.Fatal(err)
	}
	t.Setenv("RECONCILER_DATABASE_URL", dsn)

	var got *jobs.Context
	stubRegistry(t, map[string]jobs.Func{
		"ok": func(ctx context.Context, jctx *jobs.Context) (jobs.Result, error) {
			got = jctx
			return jobs.Result{Attempted: 1, Succeeded: 1}, jctx.Pool.Ping(ctx)
		},
		"fail": func(context.Context, *jobs.Context) (jobs.Result, error) {
			return jobs.Result{}, errors.New("job failed")
		},
	})

	t.Run("dev: role mismatch tolerated, job succeeds → exit 0", func(t *testing.T) {
		t.Setenv("APP_ENV", "test")
		withArgs(t, "--job=ok")
		if code := run(); code != 0 {
			t.Fatalf("exit %d, want 0", code)
		}
		if got == nil || got.Pool == nil || got.HotWindowDays != 90 || got.ProcessedEventsTTLDays != 8 {
			t.Fatalf("job context = %+v", got)
		}
	})

	t.Run("job error → exit 1", func(t *testing.T) {
		t.Setenv("APP_ENV", "test")
		withArgs(t, "--job=fail")
		if code := run(); code != 1 {
			t.Fatalf("exit %d, want 1", code)
		}
	})

	// APP_ENV=prod is a different metrics identity: its own process.
	t.Run("production: wrong DB role is fatal (rule 5)", func(t *testing.T) {
		if !fixtures.InOwnProcess(t) {
			return
		}
		t.Setenv("APP_ENV", "prod")
		withArgs(t, "--job=ok")
		if code := run(); code != 1 {
			t.Fatalf("exit %d, want 1 — superuser is not audit_reconciler", code)
		}
	})

	t.Run("unreachable database → exit 1", func(t *testing.T) {
		t.Setenv("APP_ENV", "test")
		t.Setenv("RECONCILER_DATABASE_URL", "postgres://nobody:x@127.0.0.1:1/audit?sslmode=disable&connect_timeout=2")
		withArgs(t, "--job=ok")
		if code := run(); code != 1 {
			t.Fatalf("exit %d, want 1", code)
		}
	})
}

// Migration 000011: a run whose job lease is held by another run (e.g. a
// manual Job beside the scheduled one) is skipped, exits 0 so the CronJob is
// not marked failed, and never runs the job; without the lease table the run
// fails instead of running unguarded.
func TestRun_JobLease(t *testing.T) {
	dsn := fixtures.StartPostgres(t)
	if err := pgadapter.RunMigrations(context.Background(), dsn, nil); err != nil {
		t.Fatal(err)
	}
	t.Setenv("APP_ENV", "test")
	t.Setenv("RECONCILER_DATABASE_URL", dsn)
	ran := false
	stubRegistry(t, map[string]jobs.Func{
		"guarded": func(context.Context, *jobs.Context) (jobs.Result, error) { ran = true; return jobs.Result{}, nil },
	})

	cfg, _ := pgadapter.ReconcilerPoolConfig(dsn, nil, nil)
	pool, err := pgcommon.NewPool(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	lease := pgadapter.NewJobLease(pool)

	t.Run("held by another run → skipped, exit 0", func(t *testing.T) {
		if ok, err := lease.Claim(context.Background(), "guarded", "other-run", time.Hour); err != nil || !ok {
			t.Fatalf("pre-claim: %v %v", ok, err)
		}
		withArgs(t, "--job=guarded")
		if code := run(); code != 0 {
			t.Fatalf("exit %d, want 0", code)
		}
		if ran {
			t.Fatal("the job ran while another run held its lease")
		}
		require.NoError(t, lease.Release(context.Background(), "guarded", "other-run"))
	})

	t.Run("free → runs and releases", func(t *testing.T) {
		withArgs(t, "--job=guarded")
		if code := run(); code != 0 || !ran {
			t.Fatalf("exit %d, ran %v", code, ran)
		}
		ok, err := lease.Claim(context.Background(), "guarded", "next-run", time.Minute)
		if err != nil || !ok {
			t.Fatalf("the finished run must release its lease: %v %v", ok, err)
		}
	})

	t.Run("lease table missing → exit 1", func(t *testing.T) {
		bare := fixtures.StartPostgres(t) // never migrated
		t.Setenv("RECONCILER_DATABASE_URL", bare)
		ran = false
		withArgs(t, "--job=guarded")
		if code := run(); code != 1 || ran {
			t.Fatalf("exit %d ran %v, want 1 and not run", code, ran)
		}
	})
}

// An explicitly selected AWS profile that does not exist fails the SDK config
// load: the run exits 1 before the job (or its lease) is touched.
func TestRun_AWSConfigFailureExits1(t *testing.T) {
	dsn := fixtures.StartPostgres(t)
	if err := pgadapter.RunMigrations(context.Background(), dsn, nil); err != nil {
		t.Fatal(err)
	}
	t.Setenv("APP_ENV", "test")
	t.Setenv("RECONCILER_DATABASE_URL", dsn)
	empty := t.TempDir() + "/aws"
	require.NoError(t, os.WriteFile(empty, nil, 0o600))
	t.Setenv("AWS_CONFIG_FILE", empty)
	t.Setenv("AWS_SHARED_CREDENTIALS_FILE", empty)
	t.Setenv("AWS_PROFILE", "no-such-profile")
	ran := false
	stubRegistry(t, map[string]jobs.Func{
		"x": func(context.Context, *jobs.Context) (jobs.Result, error) { ran = true; return jobs.Result{}, nil },
	})
	withArgs(t, "--job=x")
	if code := run(); code != 1 || ran {
		t.Fatalf("exit %d ran %v, want 1 and not run", code, ran)
	}
}

// A malformed pool-tuning variable is a warning, not a failure: the run still
// completes and the job runs on the default pool settings.
func TestRun_PoolConfigWarningIsNotFatal(t *testing.T) {
	dsn := fixtures.StartPostgres(t)
	if err := pgadapter.RunMigrations(context.Background(), dsn, nil); err != nil {
		t.Fatal(err)
	}
	t.Setenv("APP_ENV", "test")
	t.Setenv("RECONCILER_DATABASE_URL", dsn)
	t.Setenv("PG_MAX_CONNS", "not-a-number")
	ran := false
	stubRegistry(t, map[string]jobs.Func{
		"x": func(ctx context.Context, jctx *jobs.Context) (jobs.Result, error) {
			ran = true
			return jobs.Result{}, jctx.Pool.Ping(ctx)
		},
	})
	withArgs(t, "--job=x")
	if code := run(); code != 0 || !ran {
		t.Fatalf("exit %d ran %v, want 0 and run", code, ran)
	}
}

// A lease that cannot be released (here its table vanished mid-run) only
// warns: the job already succeeded, so the CronJob must not be marked failed.
func TestRun_LeaseReleaseFailureIsNotFatal(t *testing.T) {
	dsn := fixtures.StartPostgres(t)
	if err := pgadapter.RunMigrations(context.Background(), dsn, nil); err != nil {
		t.Fatal(err)
	}
	t.Setenv("APP_ENV", "test")
	t.Setenv("RECONCILER_DATABASE_URL", dsn)
	stubRegistry(t, map[string]jobs.Func{
		"x": func(ctx context.Context, jctx *jobs.Context) (jobs.Result, error) {
			err := jctx.Pool.WithConn(ctx, func(ctx context.Context, c *pgxpool.Conn) error {
				_, err := c.Exec(ctx, `DROP TABLE reconciler_job_lease`)
				return err
			})
			return jobs.Result{Attempted: 1, Succeeded: 1}, err
		},
	})
	withArgs(t, "--job=x")
	if code := run(); code != 0 {
		t.Fatalf("exit %d, want 0", code)
	}
}

// A connection still checked out when the job returns makes the pool drain
// time out; that is logged and does not change the successful exit code.
func TestRun_PoolDrainTimeoutIsNotFatal(t *testing.T) {
	dsn := fixtures.StartPostgres(t)
	if err := pgadapter.RunMigrations(context.Background(), dsn, nil); err != nil {
		t.Fatal(err)
	}
	t.Setenv("APP_ENV", "test")
	t.Setenv("RECONCILER_DATABASE_URL", dsn)
	release := make(chan struct{})
	t.Cleanup(func() { close(release) })
	stubRegistry(t, map[string]jobs.Func{
		"x": func(ctx context.Context, jctx *jobs.Context) (jobs.Result, error) {
			held := make(chan struct{})
			go func() {
				_ = jctx.Pool.WithConn(ctx, func(context.Context, *pgxpool.Conn) error {
					close(held)
					<-release
					return nil
				})
			}()
			<-held
			return jobs.Result{}, nil
		},
	})
	withArgs(t, "--job=x")
	start := time.Now()
	if code := run(); code != 0 {
		t.Fatalf("exit %d, want 0", code)
	}
	if time.Since(start) < 10*time.Second {
		t.Fatalf("run returned after %v: the drain did not wait for the held connection", time.Since(start))
	}
}
