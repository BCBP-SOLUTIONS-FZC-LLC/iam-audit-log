-- Reverses 000012_db_hardening: search_path back to `public`, the original
-- case-sensitive redaction comparison, TEMP and log_rls_violation grants.
CREATE OR REPLACE FUNCTION apply_redaction(p_task_id uuid)
RETURNS TABLE (task_status text, task_rows_redacted bigint)
    LANGUAGE plpgsql SECURITY DEFINER
    SET search_path = public AS $$
DECLARE
    t        audit_redaction_tasks%ROWTYPE;
    n        bigint;
    parts    text[];
    archived boolean;
    outcome  audit_redaction_status;
BEGIN
    SELECT * INTO t FROM audit_redaction_tasks WHERE id = p_task_id FOR UPDATE;
    IF NOT FOUND THEN
        RAISE EXCEPTION 'apply_redaction: task % not found', p_task_id USING ERRCODE = 'no_data_found';
    END IF;
    IF t.status <> 'pending' THEN
        RETURN QUERY SELECT t.status::text, t.rows_redacted;
        RETURN;
    END IF;

    WITH upd AS (
        UPDATE audit_events e
           SET metadata = redaction_marker(t.id),
               actor_display = CASE WHEN e.actor_id = t.subject_actor_id THEN NULL ELSE e.actor_display END
         WHERE e.tenant_id = t.tenant_id
           AND e.retention_tier = 'security_3y'
           AND (e.actor_id = t.subject_actor_id
                OR (e.target_type = 'user' AND e.target_id = t.subject_actor_id::text))
           AND NOT (e.metadata ? '_redacted')
        RETURNING e.tableoid)
    SELECT count(*), array_agg(DISTINCT tableoid::regclass::text) INTO n, parts FROM upd;
    PERFORM invalidate_security_archive(parts);

    SELECT EXISTS (
        SELECT 1 FROM audit_archive_objects o
         WHERE o.tenant_id = t.tenant_id
           AND o.retention_tier = 'security_3y'
           AND o.sealed
           AND o.subject_ids @> ARRAY[t.subject_actor_id]
    ) INTO archived;

    outcome := CASE WHEN archived THEN 'missed'::audit_redaction_status
                    WHEN n > 0    THEN 'applied'::audit_redaction_status
                    ELSE               'not_applicable'::audit_redaction_status END;
    UPDATE audit_redaction_tasks
       SET status = outcome, applied_at = now(), rows_redacted = n, error = NULL
     WHERE id = t.id;
    INSERT INTO redacted_subjects (tenant_id, subject_id, task_id, redaction_completed_at)
    VALUES (t.tenant_id, t.subject_actor_id, t.id, now())
    ON CONFLICT (tenant_id, subject_id)
        DO UPDATE SET task_id = EXCLUDED.task_id, redaction_completed_at = EXCLUDED.redaction_completed_at;
    RETURN QUERY SELECT outcome::text, n;
END;
$$;

CREATE OR REPLACE FUNCTION sweep_redactions(p_window interval)
RETURNS bigint
    LANGUAGE plpgsql
    SET search_path = public AS $$
DECLARE
    n     bigint;
    parts text[];
BEGIN
    IF p_window IS NULL OR p_window < interval '1 day' OR p_window > interval '400 days' THEN
        RAISE EXCEPTION 'sweep_redactions: window must be between 1 day and 400 days'
            USING ERRCODE = 'invalid_parameter_value';
    END IF;
    WITH upd AS (
        UPDATE audit_events e
           SET metadata = redaction_marker(r.task_id),
               actor_display = CASE WHEN e.actor_id = r.subject_id THEN NULL ELSE e.actor_display END
          FROM redacted_subjects r
         WHERE r.redaction_completed_at > now() - p_window
           AND e.tenant_id = r.tenant_id
           AND e.retention_tier = 'security_3y'
           AND (e.actor_id = r.subject_id
                OR (e.target_type = 'user' AND e.target_id = r.subject_id::text))
           AND NOT (e.metadata ? '_redacted')
        RETURNING e.tableoid)
    SELECT count(*), array_agg(DISTINCT tableoid::regclass::text) INTO n, parts FROM upd;
    PERFORM invalidate_security_archive(parts);
    RETURN n;
END;
$$;

DO $$
DECLARE f record;
BEGIN
    FOR f IN
        SELECT p.oid::regprocedure AS sig
          FROM pg_proc p JOIN pg_namespace n ON n.oid = p.pronamespace
         WHERE n.nspname = 'public'
           AND p.proconfig @> ARRAY['search_path=public, pg_catalog, pg_temp']
    LOOP
        EXECUTE format('ALTER FUNCTION %s SET search_path = public', f.sig);
    END LOOP;
    EXECUTE format('GRANT TEMP ON DATABASE %I TO PUBLIC', current_database());
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'audit_app') THEN
        GRANT EXECUTE ON FUNCTION log_rls_violation(text, uuid, text) TO audit_app;
    END IF;
END$$;
