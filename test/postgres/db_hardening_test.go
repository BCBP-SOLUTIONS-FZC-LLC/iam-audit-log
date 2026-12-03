//go:build integration

package postgres_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Migration 000012 (DB hardening): definer search_path, TEMP, the
// log_rls_violation grant, and case-insensitive redaction.

const hardenedSearchPath = "search_path=public, pg_catalog, pg_temp"

func TestHardening_FunctionSearchPath(t *testing.T) {
	db := setupTestDB(t, dbOpts{})
	rows, err := db.raw.Query(context.Background(), `
		SELECT p.proname, p.prosecdef, coalesce(p.proconfig, '{}')
		  FROM pg_proc p JOIN pg_namespace n ON n.oid = p.pronamespace
		 WHERE n.nspname = 'public'`)
	require.NoError(t, err)
	defer rows.Close()
	definers := map[string]bool{}
	for rows.Next() {
		var name string
		var definer bool
		var cfg []string
		require.NoError(t, rows.Scan(&name, &definer, &cfg))
		if definer {
			definers[name] = true
			assert.Contains(t, cfg, hardenedSearchPath, "SECURITY DEFINER %s", name)
		}
		for _, c := range cfg {
			if strings.HasPrefix(c, "search_path=") {
				assert.Equal(t, hardenedSearchPath, c, "%s", name)
			}
		}
	}
	require.NoError(t, rows.Err())
	for _, fn := range []string{"app_tenant_id", "log_rls_violation", "rls_check_tenant", "audit_ensure_partitions",
		"apply_redaction", "claim_export_job", "audit_drop_partition", "audit_reopen_partition",
		"audit_ops_stats", "audit_rls_violation_counts"} {
		assert.True(t, definers[fn], "%s must be a SECURITY DEFINER function", fn)
	}
}

func TestHardening_RevokedGrants(t *testing.T) {
	db := setupTestDB(t, dbOpts{})
	ctx := context.Background()
	_, err := db.raw.Exec(ctx, `CREATE ROLE stranger NOLOGIN`)
	require.NoError(t, err)

	fnPriv := func(role, fn string) bool {
		var ok bool
		require.NoError(t, db.raw.QueryRow(ctx, `SELECT has_function_privilege($1, $2, 'EXECUTE')`, role, fn).Scan(&ok))
		return ok
	}
	// log_rls_violation is reached only through rls_check_tenant (definer).
	assert.False(t, fnPriv("audit_app", "log_rls_violation(text,uuid,text)"))
	assert.False(t, fnPriv("stranger", "log_rls_violation(text,uuid,text)"))
	assert.True(t, fnPriv("audit_app", "rls_check_tenant(uuid,text)"), "policies still need it")
	// apply_redaction stays on audit_app: the server applies D-1 immediately.
	assert.True(t, fnPriv("audit_app", "apply_redaction(uuid)"))

	for _, role := range []string{"audit_app", "audit_reconciler", "stranger"} {
		var ok bool
		require.NoError(t, db.raw.QueryRow(ctx, `SELECT has_database_privilege($1, current_database(), 'TEMP')`, role).Scan(&ok))
		assert.False(t, ok, "%s must not have TEMP", role)
	}

	// RLS violation counting still works: a missing GUC denies and the
	// definer chain logs (sampled, so loop until one lands).
	seedEvent(t, db, newEvent(tenantA, monthStart(0).Add(time.Hour)))
	for i := 0; i < 1500; i++ { // 1% sampling
		_ = countVisible(t, ctx, db.appPool)
	}
	var n int
	require.NoError(t, db.raw.QueryRow(ctx, `SELECT count(*) FROM rls_violation_log`).Scan(&n))
	assert.Positive(t, n, "rls_check_tenant must still log violations without audit_app EXECUTE on log_rls_violation")
}

// Uppercase target_id must still be erased (case-insensitive compare); a
// compliance_7y row is never touched (AL-INV-7).
func TestHardening_RedactionCaseInsensitiveTarget(t *testing.T) {
	db := setupTestDB(t, dbOpts{})
	ctx := context.Background()
	subject := uuid.NewString()
	upper := strings.ToUpper(subject)

	hot := seedRedactRow(t, db, redactRow{Tenant: tenantA, Tier: "security_3y", ActorID: uuid.NewString(), TargetType: "user", TargetID: upper})
	comp := seedRedactRow(t, db, redactRow{Tenant: tenantA, Tier: "compliance_7y", ActorID: uuid.NewString(), TargetType: "user", TargetID: upper})

	taskID, out := scheduleAndApply(t, db, tenantA, subject)
	assert.EqualValues(t, "applied", out.Status)
	assertMarker(t, readRow(t, db, hot.ID), taskID)
	assert.NotContains(t, readRow(t, db, comp.ID).RawMetadata, "_redacted", "AL-INV-7")

	// sweep_redactions picks up a later uppercase row too.
	late := seedRedactRow(t, db, redactRow{Tenant: tenantA, Tier: "security_3y", ActorID: uuid.NewString(), TargetType: "user", TargetID: upper})
	var n int64
	require.NoError(t, inTx(ctx, db.reconPool, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT sweep_redactions('30 days')`).Scan(&n)
	}))
	assert.EqualValues(t, 1, n)
	assert.Equal(t, true, readRow(t, db, late.ID).Metadata["_redacted"])
	assert.NotContains(t, readRow(t, db, comp.ID).RawMetadata, "_redacted", "AL-INV-7")
}
