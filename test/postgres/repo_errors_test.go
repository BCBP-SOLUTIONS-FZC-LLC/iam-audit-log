//go:build integration

package postgres_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	pgadapter "github.com/BCBP-SOLUTIONS-FZC-LLC/iam-audit-log/internal/adapter/outbound/postgres"
	"github.com/BCBP-SOLUTIONS-FZC-LLC/iam-audit-log/internal/core/domain"
)

// The repositories must surface a database-side failure (malformed row,
// missing relation) as an error instead of an empty result or a panic. Each
// subtest damages one object as superuser and asserts the affected
// repository method returns an error; they are independent of one another,
// so one container serves them all.
func TestRepositories_DatabaseFailuresSurfaceAsErrors(t *testing.T) {
	db := setupTestDB(t, dbOpts{})
	ctx := context.Background()
	exec := func(sql string, args ...any) {
		t.Helper()
		_, err := db.raw.Exec(ctx, sql, args...)
		require.NoError(t, err, sql)
	}
	part, month := oldPartition(t, db)

	archive := pgadapter.NewArchiveRepository(db.reconPool)
	queries := pgadapter.NewQueryRepository(db.appPool)
	audits := pgadapter.NewAuditRepository(db.appPool)

	// A NULL in a column the repository scans into a plain string.
	t.Run("entry scan: NULL source_service", func(t *testing.T) {
		exec(`ALTER TABLE audit_events ALTER COLUMN source_service DROP NOT NULL`)
		for _, at := range []time.Time{month.Add(time.Hour), time.Now().UTC().Add(-time.Minute)} {
			e := newEvent(tenantA, at)
			exec(`INSERT INTO audit_events (id, occurred_at, tenant_id, entry_type, action, actor_type, actor_id,
    source_service, source_event_type, source_event_id, retention_tier, ingest_mode, metadata)
VALUES ($1, $2, $3, 'user.updated', 'update', 'user', $4, NULL, 'UserUpdated', $5, 'security_3y', 'bus', '{}')`,
				e.ID, e.OccurredAt, e.Tenant, e.ActorID, e.SourceID)
		}
		_, err := queries.Page(ctx, tenantA, domain.QueryFilter{}, month.Add(-time.Hour), time.Now().Add(time.Hour), nil, 10)
		assert.Error(t, err)
		err = archive.StreamTier(ctx, part, domain.TierSecurity3y, func(domain.AuditEntry) error { return nil })
		assert.Error(t, err)
	})

	t.Run("archive state scan: NULL status", func(t *testing.T) {
		exec(`ALTER TABLE audit_event_archive_state ALTER COLUMN status DROP NOT NULL`)
		exec(`INSERT INTO audit_event_archive_state (partition_name, retention_tier, period_month, status)
VALUES ($1, 'security_3y', $2, NULL)`, part, month)
		_, err := archive.States(ctx, part)
		assert.Error(t, err)
	})

	// part is relaxed to nullable: a NULL cannot be scanned into the int field.
	t.Run("archive object scans: NULL part", func(t *testing.T) {
		exec(`ALTER TABLE audit_archive_objects DROP CONSTRAINT audit_archive_objects_pkey`)
		exec(`ALTER TABLE audit_archive_objects DROP CONSTRAINT chk_archive_objects_counts`)
		exec(`ALTER TABLE audit_archive_objects ALTER COLUMN part DROP NOT NULL`)
		insert := func(sealed bool, key string) {
			exec(`INSERT INTO audit_archive_objects
    (partition_name, retention_tier, tenant_id, part, period_month, s3_bucket, s3_key, row_count, byte_size,
     min_occurred_at, max_occurred_at, min_id, max_id, sha256, sealed)
VALUES ($1, 'security_3y', $2, NULL, $3::date, 'b', $4, 1, 1, $3::timestamptz, $3::timestamptz,
        '00000000-0000-0000-0000-000000000000', 'ffffffff-ffff-ffff-ffff-ffffffffffff', 'sha', $5)`,
				part, tenantA, month, key, sealed)
		}
		insert(true, "k-sealed")
		_, err := archive.NextParts(ctx, part, domain.TierSecurity3y)
		assert.Error(t, err, "NextParts scans max(part)+1 into an int")
		_, err = queries.ArchivedObjects(ctx, tenantA, month.Add(-time.Hour), month.Add(time.Hour), "")
		assert.Error(t, err)
		exec(`DELETE FROM audit_archive_objects`)
		insert(false, "k-unsealed")
		_, err = archive.UnsealedObjects(ctx, part, domain.TierSecurity3y)
		assert.Error(t, err)
		exec(`DELETE FROM audit_archive_objects`)
	})

	t.Run("plan window scan: NULL plan_code", func(t *testing.T) {
		exec(`ALTER TABLE tenant_plan_window ALTER COLUMN plan_code DROP NOT NULL`)
		exec(`INSERT INTO tenant_plan_window (tenant_id, plan_code, query_window_days, last_event_at) VALUES ($1, NULL, 30, now())`, tenantA)
		_, err := queries.PlanWindow(ctx, tenantA)
		assert.Error(t, err)
	})

	t.Run("export filter that is not a filter object", func(t *testing.T) {
		repo := pgadapter.NewExportRepository(db.appPool)
		id := uuid.NewString()
		exec(`INSERT INTO audit_export_jobs (id, tenant_id, requested_by, filter) VALUES ($1, $2, $3, '[1,2]'::jsonb)`,
			id, tenantA, uuid.NewString())
		_, err := repo.Get(ctx, tenantA, id)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "decode export filter")
		_, err = repo.Claim(ctx, 10*time.Minute)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "decode export filter")
	})

	t.Run("replaced definer functions returning NULL names", func(t *testing.T) {
		exec(`CREATE OR REPLACE FUNCTION audit_rls_violation_counts() RETURNS TABLE (violation_type text, violations bigint)
LANGUAGE sql AS $$ SELECT NULL::text, 1::bigint $$`)
		_, err := pgadapter.NewOpsRepository(db.appPool).RLSViolations(ctx)
		assert.Error(t, err)

		exec(`CREATE OR REPLACE FUNCTION audit_ensure_partitions(p_ahead int, p_trailing int)
RETURNS TABLE (partition_name text, range_start timestamptz, range_end timestamptz, action text)
LANGUAGE sql AS $$ SELECT 'p'::text, now(), now(), NULL::text $$`)
		_, err = pgadapter.NewPartitionRepository(db.reconPool).EnsurePartitions(ctx, 1, 1)
		assert.Error(t, err)
	})

	t.Run("redaction task scan: NULL id", func(t *testing.T) {
		exec(`ALTER TABLE audit_redaction_tasks DROP CONSTRAINT audit_redaction_tasks_pkey`)
		exec(`ALTER TABLE audit_redaction_tasks ALTER COLUMN id DROP NOT NULL`)
		exec(`INSERT INTO audit_redaction_tasks (id, tenant_id, subject_actor_id, trigger_event_type, trigger_source_event_id,
    requested_at) VALUES (NULL, $1, $2, 'UserDeleted', 'trig-1', now() - interval '1 hour')`, tenantA, uuid.NewString())
		_, err := pgadapter.NewRedactionRepository(db.reconPool).PendingTasks(ctx, time.Now(), 10)
		assert.Error(t, err)
	})

	t.Run("append: empty metadata is stored as {}", func(t *testing.T) {
		e := directEntry(t, tenantA, uuid.NewString())
		e.Metadata = nil
		stored, created, err := audits.Append(ctx, e, domain.ConsumerDirectWrite)
		require.NoError(t, err)
		assert.True(t, created)
		assert.Equal(t, e.SourceEventID, stored.SourceEventID)
		var meta string
		require.NoError(t, db.raw.QueryRow(ctx, `SELECT metadata::text FROM audit_events WHERE source_event_id = $1`, e.SourceEventID).Scan(&meta))
		assert.JSONEq(t, `{}`, meta)
	})

	t.Run("append: insert failure is returned", func(t *testing.T) {
		e := directEntry(t, tenantA, uuid.NewString())
		e.Actor.Type = "no-such-actor-type"
		_, _, err := audits.Append(ctx, e, domain.ConsumerDirectWrite)
		assert.Error(t, err)

		e2 := directEntry(t, tenantA, uuid.NewString())
		e2.Actor.Type = "no-such-actor-type"
		_, _, _, err = audits.AppendWithRedaction(ctx, e2, domain.ConsumerDirectWrite, domain.RedactionRequest{
			TaskID: uuid.NewString(), TenantID: tenantA, SubjectID: uuid.NewString(),
			TriggerEventType: "UserDeleted", TriggerSourceEventID: uuid.NewString(),
		})
		assert.Error(t, err, "AppendWithRedaction surfaces the Append failure")
	})

	t.Run("append: erased-subject lookup failure is returned", func(t *testing.T) {
		exec(`ALTER TABLE redacted_subjects RENAME TO redacted_subjects_gone`)
		_, _, err := audits.Append(ctx, directEntry(t, tenantA, uuid.NewString()), domain.ConsumerDirectWrite)
		assert.Error(t, err)
		exec(`ALTER TABLE redacted_subjects_gone RENAME TO redacted_subjects`)
	})

	t.Run("append: ledger failure is returned", func(t *testing.T) {
		exec(`ALTER TABLE processed_events RENAME TO processed_events_gone`)
		_, _, err := audits.Append(ctx, directEntry(t, tenantA, uuid.NewString()), domain.ConsumerDirectWrite)
		assert.Error(t, err)
		exec(`ALTER TABLE processed_events_gone RENAME TO processed_events`)
	})

	// Missing relations make the query itself fail.
	t.Run("queries against missing relations", func(t *testing.T) {
		exec(`ALTER TABLE audit_archive_objects RENAME TO audit_archive_objects_gone`)
		_, err := archive.NextParts(ctx, part, domain.TierSecurity3y)
		assert.Error(t, err)
		_, err = archive.UnsealedObjects(ctx, part, domain.TierSecurity3y)
		assert.Error(t, err)
		_, err = queries.ArchivedObjects(ctx, tenantA, month, month.Add(time.Hour), "")
		assert.Error(t, err)
		_, err = queries.ArchivedObjectsForID(ctx, tenantA, uuid.NewString(), month)
		assert.Error(t, err)
		exec(`ALTER TABLE audit_archive_objects_gone RENAME TO audit_archive_objects`)

		exec(`ALTER TABLE audit_events RENAME TO audit_events_gone`)
		_, err = queries.Page(ctx, tenantA, domain.QueryFilter{}, month, month.Add(time.Hour), nil, 10)
		assert.Error(t, err)
		err = archive.StreamTier(ctx, part, domain.TierSecurity3y, func(domain.AuditEntry) error { return nil })
		assert.Error(t, err)
		exec(`ALTER TABLE audit_events_gone RENAME TO audit_events`)
	})

	t.Run("finish archive: bucket lookup failure rolls back", func(t *testing.T) {
		exec(`ALTER TABLE audit_archive_objects DROP COLUMN s3_bucket`)
		err := archive.FinishArchive(ctx, part, domain.TierSecurity3y, nil, 1, "sha", "prefix")
		assert.Error(t, err)
	})

}

// A filter that cannot be encoded never reaches the database (time.Time
// refuses years beyond 9999).
func TestExportCreate_UnencodableFilterRejected(t *testing.T) {
	repo := pgadapter.NewExportRepository(nil)
	bad := time.Date(10000, 1, 1, 0, 0, 0, 0, time.UTC)
	_, err := repo.Create(context.Background(), domain.ExportJob{
		ID: uuid.NewString(), TenantID: tenantA, RequestedBy: uuid.NewString(),
		Filter: domain.QueryFilter{From: &bad},
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "encode export filter")
}
