# iam-audit-log — Release Checklist

Deployment prerequisites before the first `helm install -n iam`. Each item
explains what breaks when it is missing. Background: `BUILD_PLAN.md` §C.

**Legend:** `[x]` = implemented in this repo (apply or verify); `[ ]` = cluster/AWS action required.

---

## Database roles (Terraform)

IaC: **`deploy/terraform/postgres-roles.tf`** — apply this in your platform
Terraform workspace before running migrations.

- [ ] **Apply `deploy/terraform/postgres-roles.tf`** (items below). This grants
      `audit_migrator` membership in `audit_reconciler` and creates/asserts all
      three runtime roles.

- [ ] **`audit_migrator` is a member of `audit_reconciler`** (gap 34; first
      needed by migration `000007`, Phase 6).
      `000007` runs `ALTER FUNCTION apply_redaction(uuid) OWNER TO
      audit_reconciler`. PostgreSQL only lets the migrating role hand ownership
      to a role it can `SET ROLE` to.
      **If missing:** startup migration fails (`must be able to SET ROLE
      "audit_reconciler"`), and the server does not start.

- [ ] **Runtime roles exist with the correct attributes:**
      `audit_app` (LOGIN, NOBYPASSRLS), `audit_reconciler` (LOGIN, BYPASSRLS),
      `audit_migrator` (LOGIN, BYPASSRLS, owns the schema) (LLD §4.3).
      **If missing:** server and reconciler refuse to boot.

---

## Archive / export bucket (S3)

IaC: **`deploy/terraform/s3-lifecycle.tf`** — apply in the platform Terraform
workspace that owns the `iam-audit-archive` bucket.

- [ ] **No default Object Lock retention on `AUDIT_ARCHIVE_BUCKET`** (gap 30).
      Archive objects receive per-object COMPLIANCE retention from the archiver.
      Verify: `aws s3api get-object-lock-configuration --bucket iam-audit-archive`.
      Expected: no default mode, or `Mode=COMPLIANCE` with `Days=0`.
      **If missing:** every `exports/` object is locked by the bucket default
      and cannot expire.

- [ ] **Apply `deploy/terraform/s3-lifecycle.tf`**. It **replaces the bucket's
      whole lifecycle configuration**: run
      `aws s3api get-bucket-lifecycle-configuration --bucket iam-audit-archive`
      first and move any existing rule into the file. It sets:
      - `exports/`: expiry (default 7 days, ≥ `EXPORT_SIGNED_URL_TTL`),
        noncurrent versions after 1 day, expired delete markers removed;
      - per-tier archive expiry (LLD §8.6): `security_3y/` 1096 days,
        `compliance_7y/` 2557 days from object creation, which is never earlier
        than the Object Lock retain-until.
      **If missing:** export objects accumulate and archived rows are kept past
      their retention tier.

---

## Queues and DLQs (platform Terraform)

The 14 inbound queues are `{auth,user,membership,tenant,delegation,serviceaccount,tender,billing,usage,entitlement,wf-workflow,wf-template,llm-generation,llm-index}-audit-q`.

- [ ] **Create the 14 queues and their 14 DLQs** (`<queue>-dlq`), with a redrive
      policy of `maxReceiveCount` 5 on each queue (equal to
      `SQS_MAX_RECEIVE_COUNT`), 14 days message retention on each DLQ, and
      server-side encryption on all 28 (SSE-SQS, or SSE-KMS with the SNS service
      and the IRSA role allowed to use the key).
      **If missing:** the server cannot consume, or poison messages are lost
      or loop.
- [ ] **Fill the 14 `*_AUDIT_QUEUE_URL` values** in `serverEnv` of the
      environment values file. **If missing:** the server refuses to start.

---

## Database, Secrets and TLS

- [ ] **PostgreSQL 19 is available on RDS** (or the chosen managed service) in
      the target region. Dev and tests run PostgreSQL 19; do not assume an older
      major version works without running the test suites against it.
- [ ] **Pre-create the two Secrets** in `iam` and point
      `secrets.{server,reconciler}.existingSecret` at them (the release gate
      uses these names): `iam-audit-log-server-secrets` (`DATABASE_URL`,
      `MIGRATION_DATABASE_URL`) and `iam-audit-log-reconciler-secrets`
      (`RECONCILER_DATABASE_URL`).
- [ ] **Every DSN uses `sslmode=verify-full`** (or `verify-ca`; `APP_ENV=prod`
      requires it) with `sslrootcert=<path>`, and the CA is mounted with
      `extraVolumes` / `extraVolumeMounts` (see
      `deploy/helm/values-prod.example.yaml`). Through PgBouncer, the
      certificate must name the PgBouncer host.

---

## IAM role (IRSA)

- [ ] **Substitute the real KMS key ARN** in `deploy/iam/policy.json`
      `ArchiveKMS.Resource`. The file currently contains the placeholder
      `arn:aws:kms:ap-south-1:ACCOUNT_ID:key/REPLACE_WITH_KMS_KEY_ID`. Alias
      ARNs (`alias/…`) grant nothing in IAM identity policies. Look up the ARN:
      ```bash
      aws kms describe-key --key-id alias/iam-audit-archive \
        --query 'KeyMetadata.Arn' --output text
      ```
      Replace `REPLACE_WITH_KMS_KEY_ID` with the returned key ID, and replace
      `ACCOUNT_ID` everywhere in the file.
      **If missing:** every SSE-KMS `PutObject`/`GetObject` returns
      `AccessDenied`; archival stalls (RB-2); archived reads and exports return
      503.

- [x] **`sqs:SendMessage` on the 14 audit DLQs** (listed by name) — statement
      `ForwardPoisonToOwnDLQ` in `deploy/iam/policy.json`. platform-events
      forwards malformed/undecodable messages there (D-22).
      **Action needed:** attach the policy to the IRSA role and substitute
      `ACCOUNT_ID` before deploying.

---

## SNS subscriptions (platform Terraform)

- [ ] **Subscribe the 14 `*-audit-q` queues to their topics with
      `RawMessageDelivery=true`.** Every subscription is catch-all (no
      `FilterPolicy`, AL-EVT-2) **except `usage-audit-q`** (D-33), which needs:
      ```json
      {"EventType":["TenantQuotaWarning","TenantQuotaExceeded","TenantQuotaRestored"]}
      ```
      The authoritative value is `config.InboundQueues` (`FilterPolicy()`);
      `scripts/init-floci.sh` applies the same locally.
      **If missing:** Usage & Metering's monthly `UsagePeriodClosed` is stored
      as `usage.unknown` (`security_3y`) and fires
      `IAMAuditLogUnknownEventTypes`. Nothing is lost, but set it before Usage &
      Metering publishes period closes in that environment.

## Backup, restore and DR

Procedure: [RB-11](../runbook.md#rb-11--disaster-recovery-postgres-restore-archive-kms).

- [ ] **Postgres PITR is on and the targets are written down.** Set the PITR
      retention window, RPO and RTO in RB-11 (the LLD baseline is RPO < 5 min,
      RTO < 1 h). Rehearse one restore into a scratch instance before go-live.
- [ ] **Archive bucket has versioning on and cross-region replication** to a
      bucket with its own KMS key. Verify with
      `aws s3api get-bucket-versioning` and `get-bucket-replication`.
      **If missing:** a regional loss makes the archived (7-year) tier unreadable.
- [ ] **Archive KMS key has deletion protection**: 30-day deletion window and a
      policy/SCP denying `kms:ScheduleKeyDeletion` except break-glass.
      **If missing:** deleting the key makes every archived object unreadable.
- [ ] **Connection budget fits PgBouncer:** `replicas (or HPA max) × PG_MAX_CONNS`
      plus reconciler jobs is below the PgBouncer per-database limit and Postgres
      `max_connections`; `SQS_CONCURRENCY` × 14 queues is sized against `PG_MAX_CONNS`
      (README, "Migration safety").
- [ ] **Migrations follow expand/contract** (README, "Migration safety"): each
      release's migration works with the previous release's code.

---

## Network egress

- [ ] **`networkPolicy.egress.{aws,postgres,otel}` are set per environment**:
      CIDRs (ideally the VPC endpoints for SQS, S3, KMS, Glue and STS), the
      database or PgBouncer, and the OTLP collector (`cidrs` and/or raw `peers`).
      `APP_ENV=prod` (the chart default) refuses to render with any of them
      empty unless `networkPolicy.egress.allowUnrestricted=true` is recorded
      as a security exception.
      **If open:** a compromised pod can reach any host on 443/5432/6432/4317.

## Service mesh (Istio)

- [ ] **Istio (security.istio.io/v1, 1.22+) is installed and the `iam`
      namespace is meshed** (`istio-injection: enabled` label or revision label).
      The chart renders an `AuthorizationPolicy` + `PeerAuthentication`
      (`templates/mesh.yaml`) and requests sidecar injection. `APP_ENV=prod`
      refuses to render without the policy.
      **If missing:** `helm install` fails on unknown CRD kinds. Without the
      policy any pod admitted by the NetworkPolicy can forge AL-5/AL-6 entries
      or read any tenant through AL-7.

- [x] **Callers are pre-populated** in `deploy/helm/values.yaml`:
      - **AL-5/AL-6 writers (11 principals):** Catalog Admin, Realm Provisioner,
        Org & Membership, Group Mapping, Tender ACL (ns `iam`); Entitlements and
        Usage & Metering (ns `commercial`); Billing (ns `billing`); Notification
        (ns `notification`); the platform token issuer's serving and relay
        accounts (ns `platform-token-issuer`).
      - **AL-7 readers (6 principals):** the five `iam` services above and the
        Tender restore job `tender-app/tender-worker`, which **cannot write**.
        Never a Commercial service (D-31). Narrow the list to the compliance
        caller once that service exists.
      - `networkPolicy.internalCallers` (12 pod selectors) covers both lists.
      **Action needed:** confirm each name matches the actual `ServiceAccount`
      and pod labels in your cluster. Tender ACL derives its ServiceAccount from
      the Helm release name unless `serviceAccount.name` is set; ask it to set
      it. Group Mapping's chart sets `iam-group-mapping` (2026-11-18). Add
      Platform cross-tenant jobs via `networkPolicy.additionalIngressRules` and
      `mesh.authorizationPolicy.additionalRules` once they deploy. Every writer,
      however admitted, also needs a `mesh.authorizationPolicy.callerBindings`
      entry (its role and `source_service`), or AL-5/AL-6 answer 403.
      **If wrong:** a caller not listed gets `403 RBAC: access denied`; its
      entries wait in its own retry queue.

- [ ] **The `platform-token-issuer` namespace is meshed** (as are `tender-app`,
      `notification` and every other caller namespace). A principal exists only
      on mTLS traffic, so a caller without a sidecar is refused with 403.

- [ ] **Identify the gateway.** Set
      `networkPolicy.ingressControllerPodSelector` to the gateway proxy pods'
      labels, or `mesh.authorizationPolicy.gatewayPrincipals` for a
      mesh-injected gateway. `APP_ENV=prod` refuses to render without one.
      **If wrong:** tenant-admin requests are blocked.

- [ ] **Enable the gateway route and supply gateway coordinates.** Set in
      `values.yaml` (or an override file):
      ```yaml
      ingress:
        enabled: true
        hosts:
          - host: <your-actual-hostname>   # e.g. api.company.com
            paths:
              - path: /api/v1/audit
                pathType: PathPrefix
        gateway:
          name: <gateway-name>             # e.g. platform-gateway
          namespace: <gateway-namespace>   # e.g. gateway
          sectionName: <listener-name>     # e.g. https
      ```
      If Envoy Gateway is mesh-injected also set:
      ```yaml
      mesh:
        authorizationPolicy:
          gatewayPrincipals:
            - cluster.local/ns/<gw-ns>/sa/<gw-serviceaccount>
        peerAuthentication:
          apiPortMode: STRICT
      ```
      **If missing:** `/api/v1/audit/*` is unreachable; tenant admins get
      connection refused or `404` from the gateway.

---

## Cluster

- [ ] **Kubernetes 1.30 or newer** (the chart's `kubeVersion`; native
      `preStop.sleep`).
- [ ] **Deploy into the `iam` namespace** (`helm install -n iam …`).
      Catalog's same-namespace NetworkPolicy controls the CAT-I2 plans poll
      egress. Deploying in a different namespace isolates the pod from that
      NetworkPolicy and the plan poller falls back to
      `AUDIT_DEFAULT_QUERY_WINDOW_DAYS` indefinitely (RB-8).

---

## Release deploy gate (opt-in, D-29)

- [ ] When `vars.DEPLOY_GATE_ENABLED` is `true`, also set the `KUBECONFIG_B64`
      secret, `vars.PROMETHEUS_URL` and `vars.DEPLOY_VALUES_FILE` (a committed
      values file, present at the released tag). The gate fails closed: a
      missing input, a failed or empty error-rate query, or no traffic at all
      fails the release.

---

## Operations

- [x] **Reconciler CronJob failure alerts are implemented** in
      `deploy/observability/app-alerts.yml`:
      - `IAMAuditLogReconcileJobFailed` (critical) — fires when any
        `iam-audit-log-reconcile-*` Job exits non-zero.
      - `IAMAuditLogMaintenanceJobFailed` (warning) — fires when
        `redaction-retry`, `redaction-sweep` or `processed-events-prune` fails.
      Both link to [RB-9](../../docs/runbook.md#rb-9--reconciler-cronjob-failed--service-down).
      **Action needed:** ensure `prometheusRule.enabled: true` (default) and
      that the `PrometheusRule` is picked up by your Prometheus operator
      (check `prometheusRule.additionalLabels`).

---

## Summary

| # | Item | Status | Action |
|---|---|---|---|
| 1 | `audit_migrator` member of `audit_reconciler` | Terraform IaC ready | `terraform apply deploy/terraform/postgres-roles.tf` |
| 2 | Runtime roles with correct attributes | Terraform IaC ready | Same apply |
| 3 | S3 bucket: no default Object Lock | Platform Terraform | Verify with `aws s3api get-object-lock-configuration` |
| 4 | S3 lifecycle: `exports/` and per-tier archive expiry | Terraform IaC ready (replaces the whole configuration) | Check existing rules, then `terraform apply deploy/terraform/s3-lifecycle.tf` |
| 5 | KMS key ARN in `policy.json` | **Code fix done** (placeholder → key ARN format) | Substitute real key ID before attaching |
| 6 | DLQ `SendMessage` in `policy.json` | **Done** in repo | Substitute `ACCOUNT_ID` and attach policy |
| 7 | Istio 1.22+ installed, `iam` namespace meshed | External cluster ops | Platform/infra team |
| 8 | Mesh principals populated in `values.yaml` | **Done** (writers pre-populated, incl. Entitlements, Usage & Metering, Billing and the platform token issuer's two accounts) | Confirm service account names; add Platform cross-tenant jobs later |
| 9 | Gateway ingress configured | **Values ready**, coordinates needed | Set `ingress.enabled`, hostname, gateway name/namespace |
| 10 | Deploy in `iam` namespace | Helm flag | `helm install -n iam …` |
| 11 | Reconciler CronJob alerts | **Done** in `app-alerts.yml` | Confirm `prometheusRule.enabled: true` and operator labels |
| 12 | `usage-audit-q` SNS `FilterPolicy` (D-33) | Platform Terraform | Set the policy above; every other subscription catch-all |
| 13 | 14 queues and 14 DLQs (redrive 5, DLQ retention 14 d, encryption) | Platform Terraform | Create, then fill the 14 queue URLs |
| 14 | Pre-created server and reconciler Secrets | Cluster | Create with `sslmode=verify-full` DSNs and mount the CA |
| 15 | PostgreSQL 19 on RDS | External | Confirm availability |
| 16 | Gateway identified | Values | Pod selector or gateway principal |
| 17 | Caller namespaces meshed, incl. `platform-token-issuer` | Cluster | Platform/infra team |
| 18 | Kubernetes >= 1.30 | Cluster | Confirm |
