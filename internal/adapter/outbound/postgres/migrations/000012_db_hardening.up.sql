-- 000012_db_hardening (DB hardening findings).
--
-- 1. search_path: every SECURITY DEFINER function (and the helper
--    invalidate_security_archive / sweep_redactions) used `SET search_path =
--    public`, which leaves pg_temp implicitly FIRST for relations. They now
--    use `public, pg_catalog, pg_temp`: pg_temp is searched last, so a
--    temporary object can never shadow a public or built-in one. `public` stays
--    first (not pg_catalog first) because the partition DDL functions create
--    tables unqualified and the first schema is the creation target; the
--    audit roles cannot create objects in public, so built-ins stay safe. Also: REVOKE TEMP ON
--    DATABASE FROM PUBLIC (current_database(), dynamic SQL) so the unprivileged
--    roles cannot create temp objects at all. The owner/migrator and
--    superusers keep TEMP (owners hold it implicitly via the database ACL
--    owner entry; superusers bypass ACLs); the test harness never uses temp
--    tables.
-- 2. log_rls_violation(): investigated. It is only called from
--    rls_check_tenant(), itself SECURITY DEFINER, so the call executes as the
--    function owner and audit_app does NOT need EXECUTE on it (policy
--    expressions need EXECUTE only on rls_check_tenant, which stays granted).
--    EXECUTE is revoked from audit_app (and PUBLIC); a direct call by
--    audit_app could previously insert noise into rls_violation_log (RLS-exempt).
--    Violation counting is unaffected.
-- 3. Redaction: target_id comparisons are now case-insensitive
--    (lower(e.target_id) = lower(subject::text)) in apply_redaction and
--    sweep_redactions, so an upper-case UUID target_id is still erased. No
--    functional index is added: the existing (tenant_id, target_type,
--    target_id, ...) index cannot serve lower(), the predicate sits in an OR
--    with actor_id, and a non-concurrent expression index across every
--    partition of a large audit_events is not cheap. Redaction is tier- and
--    tenant-filtered and runs off the request path. compliance_7y is still
--    never touched (AL-INV-7) and the '_redacted' / archive invalidation
--    behaviour (AL-INV-12) is unchanged.
-- 4. apply_redaction(uuid): investigated and KEPT executable by audit_app.
--    The server's consumer calls it right after the UserDeleted task commits
--    (D-1, cmd/server), and audit_reconciler's redaction-retry job also
--    calls it. The function is bounded: it takes only a task id, acts only on
--    that task's own tenant and subject, is idempotent, and runs only
--    security_3y rows. Revoking would break D-1; no grant change.

CREATE OR REPLACE FUNCTION apply_redaction(p_task_id uuid)
RETURNS TABLE (task_status text, task_rows_redacted bigint)
    LANGUAGE plpgsql SECURITY DEFINER
    SET search_path = public, pg_catalog, pg_temp AS $$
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
                OR (e.target_type = 'user' AND lower(e.target_id) = lower(t.subject_actor_id::text)))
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
    SET search_path = public, pg_catalog, pg_temp AS $$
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
                OR (e.target_type = 'user' AND lower(e.target_id) = lower(r.subject_id::text)))
           AND NOT (e.metadata ? '_redacted')
        RETURNING e.tableoid)
    SELECT count(*), array_agg(DISTINCT tableoid::regclass::text) INTO n, parts FROM upd;
    PERFORM invalidate_security_archive(parts);
    RETURN n;
END;
$$;

-- Every other function still on `search_path = public` (all remaining
-- definers plus invalidate_security_archive). Loud failure if the migrator
-- cannot alter one: a silent skip would leave the hardening incomplete.
DO $$
DECLARE f record;
BEGIN
    FOR f IN
        SELECT p.oid::regprocedure AS sig
          FROM pg_proc p JOIN pg_namespace n ON n.oid = p.pronamespace
         WHERE n.nspname = 'public'
           AND p.proconfig @> ARRAY['search_path=public']
    LOOP
        EXECUTE format('ALTER FUNCTION %s SET search_path = public, pg_catalog, pg_temp', f.sig);
    END LOOP;
END$$;

REVOKE EXECUTE ON FUNCTION log_rls_violation(text, uuid, text) FROM PUBLIC;
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'audit_app') THEN
        REVOKE EXECUTE ON FUNCTION log_rls_violation(text, uuid, text) FROM audit_app;
    END IF;
    EXECUTE format('REVOKE TEMP ON DATABASE %I FROM PUBLIC', current_database());
END$$;
