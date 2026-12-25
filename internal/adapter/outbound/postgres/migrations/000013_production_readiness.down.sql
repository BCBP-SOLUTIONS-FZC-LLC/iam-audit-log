DROP FUNCTION IF EXISTS audit_archive_failed_partitions();

CREATE OR REPLACE FUNCTION claim_export_job(p_lease interval)
RETURNS TABLE (job_id uuid, job_tenant_id uuid, job_requested_by uuid, job_filter jsonb)
    LANGUAGE plpgsql SECURITY DEFINER
    SET search_path = public, pg_catalog, pg_temp AS $$
BEGIN
    IF p_lease IS NULL OR p_lease < interval '1 minute' OR p_lease > interval '1 day' THEN
        RAISE EXCEPTION 'claim_export_job: lease must be between 1 minute and 1 day'
            USING ERRCODE = 'invalid_parameter_value';
    END IF;
    RETURN QUERY
    UPDATE audit_export_jobs j
       SET status = 'running', error = NULL, updated_at = now()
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

ALTER TABLE audit_export_jobs DROP COLUMN IF EXISTS attempts;

CREATE OR REPLACE FUNCTION invalidate_security_archive(p_partitions text[])
RETURNS void LANGUAGE sql
    SET search_path = public, pg_catalog, pg_temp AS $$
    UPDATE audit_event_archive_state
       SET status = 'pending', error = NULL
     WHERE retention_tier = 'security_3y'
       AND status IN ('archiving', 'archived', 'verified', 'failed')
       AND partition_name = ANY(coalesce(p_partitions, '{}'))
$$;
