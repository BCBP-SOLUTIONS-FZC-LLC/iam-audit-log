-- 000013_production_readiness.
--
-- 1. Redaction versus archival (AL-INV-12). invalidate_security_archive now
--    takes a shared transaction advisory lock before it flips the tier back to
--    'pending'; the archiver takes the exclusive form of the same lock when it
--    marks a tier 'archiving'. A redaction therefore either commits before that
--    mark (and the archive snapshot reads the redacted rows) or runs its
--    invalidation after it (and sees 'archiving'). The archiver finishes only
--    a tier that is still 'archiving'. plpgsql, so the UPDATE takes a fresh
--    snapshot after the lock is granted.
CREATE OR REPLACE FUNCTION invalidate_security_archive(p_partitions text[])
RETURNS void LANGUAGE plpgsql
    SET search_path = public, pg_catalog, pg_temp AS $$
BEGIN
    PERFORM pg_advisory_xact_lock_shared(hashtext('audit_archive_snapshot'));
    UPDATE audit_event_archive_state
       SET status = 'pending', error = NULL
     WHERE retention_tier = 'security_3y'
       AND status IN ('archiving', 'archived', 'verified', 'failed')
       AND partition_name = ANY(coalesce(p_partitions, '{}'));
END;
$$;

-- 2. Export jobs stop being re-claimed after three lapsed leases (a job that
--    kills its worker would otherwise be retried for ever).
ALTER TABLE audit_export_jobs ADD COLUMN IF NOT EXISTS attempts int NOT NULL DEFAULT 0;

CREATE OR REPLACE FUNCTION claim_export_job(p_lease interval)
RETURNS TABLE (job_id uuid, job_tenant_id uuid, job_requested_by uuid, job_filter jsonb)
    LANGUAGE plpgsql SECURITY DEFINER
    SET search_path = public, pg_catalog, pg_temp AS $$
BEGIN
    IF p_lease IS NULL OR p_lease < interval '1 minute' OR p_lease > interval '1 day' THEN
        RAISE EXCEPTION 'claim_export_job: lease must be between 1 minute and 1 day'
            USING ERRCODE = 'invalid_parameter_value';
    END IF;
    UPDATE audit_export_jobs
       SET status = 'failed', error = 'internal_error', completed_at = now()
     WHERE status = 'running' AND updated_at < now() - p_lease AND attempts >= 3;
    RETURN QUERY
    UPDATE audit_export_jobs j
       SET status = 'running', error = NULL, attempts = j.attempts + 1, updated_at = now()
     WHERE j.id = (
            SELECT c.id FROM audit_export_jobs c
             WHERE c.status = 'pending'
                OR (c.status = 'running' AND c.updated_at < now() - p_lease)
             ORDER BY c.created_at
             FOR UPDATE SKIP LOCKED
             LIMIT 1)
    RETURNING j.id, j.tenant_id, j.requested_by, j.filter;
END;
$$;

-- 3. Partitions with a failed archive tier, for the server's gauge: the reconciler CronJob is
--    not scraped, so its own counter cannot drive an alert.
CREATE OR REPLACE FUNCTION audit_archive_failed_partitions()
RETURNS bigint LANGUAGE sql SECURITY DEFINER STABLE
    SET search_path = public, pg_catalog, pg_temp AS $$
    SELECT count(DISTINCT partition_name) FROM audit_event_archive_state WHERE status = 'failed'
$$;
REVOKE ALL ON FUNCTION audit_archive_failed_partitions() FROM PUBLIC;

DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'audit_app') THEN
        GRANT EXECUTE ON FUNCTION audit_archive_failed_partitions() TO audit_app;
    END IF;
END$$;
