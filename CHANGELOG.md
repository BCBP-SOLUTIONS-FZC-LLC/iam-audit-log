# Changelog

All notable changes to this service. Format: [Keep a Changelog](https://keepachangelog.com/en/1.1.0/); versioning: see `VERSIONING.md`.

## [Unreleased]

### Changed (2026-12-25: dependencies)

- platform-gincommon/v2 v2.13.1, platform-events/v2 v2.7.0 (platform-pgcommon/v2 v2.2.1 unchanged), AWS SDK v2 core v1.51.2, pgx v5.14.0, golangci-lint v2.16.0, and all other modules at their latest release. Go stays 1.27.5.

### Fixed (2026-12-25: production-readiness review; D-36, LLD rev 0.55, migration 000013)

- **Erasure during archival (AL-INV-12):** a redaction landing while a tier uploaded could be overwritten by the archive result. `MarkArchiving` now waits for in-flight redactions and `FinishArchive` requires the tier to still be `archiving`.
- **Writer identity:** each mesh principal is bound to its role and `source_service` (`INTERNAL_CALLER_BINDINGS`); outside the binding is 403. `tender-worker` is an AL-7 reader only.
- **Ingest:** a reused direct-write `Idempotency-Key` for a different source, type or target is 400, not a replay; `occurred_at` more than 24 h ahead is refused (direct-write) or stored at receipt time (bus); producer `_redacted*` keys are stripped; large integers keep their value; invalid UTF-8 is refused; metadata numbers with an exponent beyond ±100 are refused (direct-write) or stored as text (bus).
- **Limits:** archived AL-2 lookups share the archive-read slots; exports are capped at 4 GiB and fail after three lapsed leases; at most 100 `entry_type` filters; the rate-limiter map is bounded.
- **Operations:** `APP_ENV=prod` requires `sslmode=verify-full|verify-ca`; emulator endpoints are dev-only; a failed listener exits 1; a month blocked by DEFAULT rows fails the reconcile job; one month gets at most half of a run; new gauges, counter and alerts.
- **Deployment:** Kubernetes >= 1.30; server-only selectors; `image.digest`, `extraVolumes`, scratch limits, SQS retry backoff; prod refuses to render without gateway identification; release scans before push and deploys by digest; S3 lifecycle covers archive tiers and versioned `exports/`; Dependabot re-enabled.

### Added (2026-12-25: platform token issuer admitted; D-35, LLD rev 0.54)

- **Six direct-write entry types** (`compliance_7y`, AL-5/AL-6, producer-restricted to `platform-token-issuer`): `iam.token.issued`, `iam.token.refused`, `iam.token.exception_granted`, `iam.token.exception_revoked`, `iam.token.exception_deny_set`, `iam.token.exception_deny_cleared`. Taxonomy 185; `api/taxonomy.json` regenerated.
- **`source_service` `platform-token-issuer` is confined to those types**; any other type from it is `422 unknown_entry_type`.
- **Mesh and NetworkPolicy:** `cluster.local/ns/platform-token-issuer/sa/platform-token-issuer` and `…-relay` admitted as writers, not AL-7 readers.

### Changed (2026-12-11: Go 1.27.5, golang.org/x/net v0.64.0 — govulncheck GO-2026-7051/7052 + CVE-2026-97053)

- **Go 1.27.5** (was 1.27.4): fixes GO-2026-7052 (excessive CPU in `net/http/httputil` ReverseProxy trailer forwarding), GO-2026-7051 (excessive CPU in IDNA processing in `net/http`), and CVE-2026-97053 (`net/http` HTTPS-proxy request content exposure). Builder image updated to `golang:1.27.5-trixie` (SHA-pinned). **`golang.org/x/net` → v0.64.0** (fixes the same GO-2026-7051/7052 in the x/net copy of the http2 and IDNA code). No API, schema, migration or behavior change.

### Added (2026-12-15: Notification integration lifecycle entry types; NA-OQ-4, LLD rev 0.53)

- **Four new direct-write entry types for third-party integration lifecycle** (`compliance_7y`, AL-5, producer-restricted to `notification-api`): `config.integration.slack.installed`, `config.integration.slack.uninstalled`, `config.integration.teams.installed`, `config.integration.teams.uninstalled`. Resolves NA-OQ-4: notification-api writes these on tenant-admin install/uninstall of Slack and Teams integrations. The `notification-system` role gate on AL-5 is extended via a new `domain.IsNotificationSystemEntryType()` helper (replaces the two-constant `&&` chain); all six notification-system types are now covered. Four sentinel constants added to `domain/sentinels.go`. Vocabulary 175 → 179. `api/taxonomy.json` regenerated. No Helm, NetworkPolicy, schema, migration, queue or metric change — `notification-api`'s SPIFFE principal is already admitted (rev 0.48). LLD rev 0.53.

### Added (2026-12-11: `email.suppression_removed` for Notification O-3 DELETE; NA-OQ-3, LLD rev 0.52)

- **New direct-write entry type `email.suppression_removed`** (`security_3y`, AL-5, producer-restricted to `notification-api`). Resolves NA-OQ-3: notification-api writes this type on every successful operator suppression removal (`DELETE /api/v1/operator/email-suppressions`, O-3), best-effort after the DB removal commits. The `notification-system` role gate on AL-5 is widened from `config.tenant_setting.changed` only to also permit `email.suppression_removed`; any other `entry_type` from that role remains `403 forbidden_peer`. New sentinel `EmailSuppressionRemovedEntryType` in `domain/sentinels.go`. Vocabulary 174 → 175. `api/taxonomy.json` regenerated. No Helm, NetworkPolicy, schema, migration, queue or metric change — `notification-api`'s SPIFFE principal is already admitted (rev 0.48/0.49). LLD rev 0.52.

### Added (2026-12-11: tender-worker admitted to AL-7 provenance read; Tender B3, §20.6)

- **`tender-app/tender-worker` admitted to AL-7:** added to `networkPolicy.internalCallers` (namespace `tender-app`, pod label `app.kubernetes.io/name: tender-worker`), `mesh.authorizationPolicy.internalCallerPrincipals`, and `mesh.authorizationPolicy.provenanceReaderPrincipals`. The Tender restore job can now call `GET /api/v1/internal/audit/events*` through the Istio `AuthorizationPolicy` (Tender Service open item B3, §20.6). No taxonomy, route, schema or migration change.
- Superseded 2026-12-25 (D-36): `tender-worker` is no longer in `internalCallerPrincipals`.

### Added (2026-12-07: Tender entry types gap 5 + B3, §16.8; LLD rev 0.50–0.51)

- **7 new bus-sourced entry types on `tender.events`** closing Tender Service open items gap 5 and B3 (§16.8). Rev 0.50 (+2, vocabulary 169): `tender.stage.trigger_met` (`access_90d`) — stage trigger condition satisfied; `tender.tenant_export.ready` (`compliance_7y`) — export package prepared and ready for download. Rev 0.51 (+5, vocabulary 174): `tender.erasure.requested` (`compliance_7y`) — GDPR erasure request (7-year retention so the request outlives the subject's deletion); `tender.outcome.recorded` and `tender.details_changed` (`security_3y`) — final outcome and core metadata changes; `tender.deliverable.changed` and `tender.section.source_removed` (`access_90d`) — operational edits. Without this change these events land as `tender.unknown` at `security_3y`; `tender.erasure.requested` would silently lose its 7-year compliance tier. No route, schema, migration, queue, metric or mesh change. Tender Service must not publish these types to a deployed environment until this version (or later) is running there.

### Added (2026-12-05: `notification-system` role on AL-5, C-IAM-12; LLD rev 0.49)

- **Role gate:** AL-5 now admits `x-tenant-roles: notification-system` (`RequireEntryWriterRole`), for `config.tenant_setting.changed` only; any other `entry_type` from that role is `403 forbidden_peer`. AL-6, AL-7 and every other internal route still refuse it. `x-user-id` may be the literal `notification-system` or `00000000-0000-0000-0000-0000000000e1` (both map to `…00e1`). A caller also holding `iam-system` or `commercial-system` keeps that role's reach. No taxonomy, schema or migration change. Unit tests added.

### Added (2026-12-05: Notification admitted to AL-5, C-IAM-12; LLD rev 0.48)

- **Mesh identity admitted:** Notification (`notification-api`, SPIFFE `cluster.local/ns/notification/sa/notification-api`) added to `mesh.authorizationPolicy.internalCallerPrincipals` and `networkPolicy.internalCallers` (namespace `notification`, pod label `app.kubernetes.io/name: notification-api`). It writes `config.tenant_setting.changed` (tenant-admin notification settings), already direct-write and not producer-restricted by `source_service`; the role gate is in the entry above. No AL-7 read, so not added to `provenanceReaderPrincipals`. No taxonomy, route, schema or migration change. LLD §10.2/§18.2 and README updated.

### Documentation (2026-12-04: operator actors, LLD rev 0.47)

- LLD §10.3 and a rev 0.47 row record how a platform operator appears in the audit trail (`{user, <platform-realm sub>}`, no new actor type), which operator actions are audited and visible to the tenant Owner in E7, and the open limits (no operator label in E7, operator IP/user agent visible to the tenant). No code, taxonomy or schema change.

### Added

- **LLM audit queues (D-34, taxonomy 167):** two new SQS consumers — `llm-generation-audit-q` (topic `llm-generation-events`) and `llm-index-audit-q` (topic `llm-index-events`) — consuming events from the LLM Retrieval & Generation service (AI team 2026-12-01, HLD v1.60 §9.4). Eight new taxonomy entry types: `llm.generation.completed`, `llm.section.regenerated`, `llm.fact_conflict.resolved`, `llm.artefact.purged`, `llm.generation.failed`, `llm.generation.cancelled`, `llm.artefact.archived`, `llm.section.flagged`. AsyncAPI spec, Helm `serverEnv`, IRSA policy and `scripts/init-floci.sh` updated. The queue decision was originally numbered D-33 (a duplicate); renumbered to **D-34** to avoid collision with the existing `usage-audit-q` filter decision (also D-33). No schema, route, metric or mesh change.
- **RFC 9457 Problem Details compliance documentation** (`docs/errors.md`): full error code catalog listing every `errorCode`, HTTP status, type URI and meaning. The wire format and middleware were already owned by `platform-gincommon`; this change documents the service's error contract and extracts all error code and type URI string literals into a single constants file (`internal/adapter/inbound/http/errorcodes.go`) so they are defined once and referenced everywhere. No client-visible behavior change.
- **RFC 9457 router-level tests**: three new tests assert that unknown routes (404), wrong-method requests (405) and panicking handlers (500) all return `Content-Type: application/problem+json` with no internal detail in the body, exercising the `ObservabilityMiddlewares` global error boundary end-to-end.

### Changed

- **`platform-gincommon/v2` v2.8.0 → v2.9.0** (additive): `StartSpan`/`PushMetrics`/`SwaggerDefinitions` APIs added; `validationErrors` JSON field names are now deterministic regardless of build order. No call-site changes.
- **`platform-pgcommon/v2` v2.1.0 → v2.2.0** (additive): `IsInsufficientPrivilege` and `IsRLSViolation` helpers added. No call-site changes.
- **Postgres volume mount path** updated from `/var/lib/postgresql/data` to `/var/lib/postgresql` in `docker-compose.yml`, required by PostgreSQL 18+ Docker images.

## [0.7.0] - 2026-12-04

> **Versioning:** MINOR. Security and production hardening, a toolchain and dependency refresh, and a coverage gate raise. Migration `000012_db_hardening` is additive (function `search_path`, grants, case-insensitive redaction). **Deploy actions:** (1) set `networkPolicy.egress.*` (or `allowUnrestricted`) per environment: the chart no longer renders in prod without them; (2) review `mesh.authorizationPolicy.provenanceReaderPrincipals` (AL-7 readers; Commercial and Billing excluded, D-31); (3) confirm the platform RDS major version supports PostgreSQL 19 (the service is only tested against 19 now); (4) the `preStop` sleep needs Kubernetes 1.30+; (5) apply the `usage-audit-q` FilterPolicy in Terraform (RELEASE_CHECKLIST item 12) if not already done. No route, queue or metric change.

### Changed (2026-12-04: test coverage)

- **Merged test coverage 95.8% to 98.1%**; the CI coverage gate (`COVERAGE_THRESHOLD`) is raised from 95% to **98%**. Tests only, no production change: failure and fallback paths of `cmd/server` and `cmd/reconciler` (exit codes, drain, pool failures), sanitization and fleet-restart edge cases, repository error mapping against a damaged schema, S3 archive-put retry limits, export row limits. Remaining uncovered statements are defensive branches with no reachable trigger (for example `main()`, marshal errors on valid data).

### Changed (2026-12-03: dependencies, images, Postgres 19)

- **Go 1.27.4**; `platform-events/v2` v2.4.0, `platform-gincommon/v2` v2.8.0, `platform-pgcommon/v2` v2.1.0 and every other direct and indirect module updated to latest.
- **Images:** builder `golang:1.27.4-trixie`, runtime `distroless/static-debian13:nonroot` (digest-pinned), floci `2.6.0-compat`, **PostgreSQL 19** (`postgres:19-alpine`) for local dev and every test tier. Deploy action: confirm the platform RDS major version supports 19 before deploying; the service itself is only tested against 19 now.
- **floci 2.6.0 behavior:** an overwrite of a COMPLIANCE-locked key is stored as a new version, as in S3 (`TestReconciler_FlociObjectLockSupport` pins it; gap 16 divergence no longer applies).
- **Local stack:** new `floci-ui` service (`make docker-up`, port 4673). `init-floci.sh` provisions topics, queues and registries concurrently (about 260 s to 25 s on a loaded host) and floci's init-hook timeout is 300 s (the fixture waits 360 s).
- `.trivyignore` still names debian12 tzdata advisories; they no longer apply to the debian13 runtime and can be removed after `make trivy` is clean.

### Security and production hardening (2026-12-03)

- **Mesh (D-31):** the AuthorizationPolicy now splits AL-5/AL-6 writes (`internalCallerPrincipals`) from the AL-7 provenance read (new `mesh.authorizationPolicy.provenanceReaderPrincipals`, `iam` namespace principals only; Commercial and Billing excluded). Deploy action: review the reader list per environment.
- **Helm:** NetworkPolicy egress destinations are values-driven (`networkPolicy.egress.*`; required in prod unless `allowUnrestricted`), soft zone topology spread, `preStop` sleep (Kubernetes 1.30+), startup probe budget 300 s. Deploy action: set the egress values before the next prod render.
- **Consumer:** a failed queue consumer restarts with capped exponential backoff instead of leaving the pod permanently unready.
- **Redaction:** user target ids are lowercased on ingest and redaction compares `lower(target_id)` (migration 000012), so uppercase-UUID producers are no longer missed. Migration 000012 also moves definer `search_path` to `public, pg_catalog, pg_temp`, revokes TEMP from PUBLIC and `log_rls_violation` from `audit_app`.
- **Validation:** direct-write rejects over-long text fields and NUL bytes (400); query filters reject NUL / over-long values (400, was 500); the bus builder sanitizes (strip NUL, truncate, `_sanitized` marker).
- **Server:** prod refuses `DOCS_ENABLED` without `DOCS_AUTH_TOKEN`; `SHUTDOWN_DRAIN` flips `/readyz` before the listener closes and background waits are bounded; DLQ URLs validated (optional `<NAME>_AUDIT_DLQ_URL`).
- **Archive:** reads reject records of another tenant and cap decompressed object size at 2 GiB.
- **Reconciler:** per-job deadline and lease TTL (deadline + 1 m); `redaction-retry` lease 35 m to 10 m.
- **CI:** actions pinned to commit SHAs; dispatch inputs moved to `env:`. Docs: runbook RB-11 (backup, restore, DR), release checklist DR section, migration-safety and pool-sizing notes.

## [0.6.0] - 2026-12-03

> **Versioning:** MINOR. New entry types (vocabulary 152 to 156) and a corrected Entitlements wire mapping; additive. `usage-audit-q` now has an SNS `FilterPolicy` (D-33): apply it in platform Terraform before Usage & Metering publishes `UsagePeriodClosed` (RELEASE_CHECKLIST item 12). `deploy/monitoring/` is renamed `deploy/observability/` (repo layout only). Entitlements' `FEATURE_AUDIT_EXPIRY_DEFERRED` / `FEATURE_AUDIT_SHORTFALL_RESOLVED` flags and Usage & Metering's AL-5 writes need this release deployed first.

### Changed (2026-12-03: directory rename)

- `deploy/monitoring/` renamed `deploy/observability/` to match `docs/observability/`; every path reference updated. No behavior change.

### Added (2026-12-01 — Entitlements: add-on shortfall disposition ENT-D11; LLD rev 0.45)

- **New direct-write entry type `billing.token_addon.shortfall_resolved`** (`security_3y`, AL-5/AL-6, any producer like the other `billing.token_addon.*` types). Written by Entitlements once per add-on shortfall when it is resolved: by an operator (ENT-O7, actor `{user, <operator sub>}`) or auto-accepted within tolerance (ENT-I3, actor `{service_account, …00c1}`). Target `{quota_addon_shortfall, <shortfall_id>}`; metadata includes `resolution`, `disposition_owner` and `disposition_ref` (Usage & Metering's `correction_id` for a `metering_correction`).
- Vocabulary 155 → 156. `api/taxonomy.json` regenerated. LLD §7.1 and §25 updated (rev 0.45). No route, schema, migration, queue, metric or mesh change: Entitlements is already admitted.

### Fixed (2026-12-01 — Entitlements event type on the wire; LLD rev 0.44)

- **`entitlement.events` now maps `tenant_entitlements_changed`**, the type Entitlements actually publishes (envelope `type`, SNS `EventType`, Glue schema name), to `entitlement.tenant_changed` (`security_3y`). The old key was the HLD name `TenantEntitlementsChanged`, which never appears on the wire, so every Entitlements event would have been stored as `entitlement.unknown` and raised `IAMAuditLogUnknownEventTypes`. The PascalCase key is dropped; nothing was deployed, so no rows are affected.
- AsyncAPI message `name` follows the wire type. `entitlement-audit-q` stays catch-all (AL-EVT-2). No entry type, vocabulary count, route, schema, migration, metric or mesh change.

### Changed (2026-12-01 — `usage-audit-q` filter, Usage & Metering note; LLD rev 0.43)

- **D-33: `usage-audit-q` is filtered to the audited quota types.** Its SNS subscription takes only `TenantQuotaWarning`, `TenantQuotaExceeded` and `TenantQuotaRestored` (`FilterPolicy` on the `EventType` message attribute). Usage & Metering's monthly `UsagePeriodClosed` is Billing's input, not an audit event; without the filter each one would be stored as `usage.unknown` for 3 years and fire `IAMAuditLogUnknownEventTypes`. Every other subscription stays catch-all (AL-EVT-2, amended).
- `config.InboundQueues` carries the filter (`FilterEventTypes`); `scripts/init-floci.sh` applies it locally. New `TestQueueCatalog_FilterPolicies_D33` keeps the filter equal to the types mapped on `usage.events`, and `TestQueueCatalog_InitFlociFilterPolicies` keeps the script in step.
- **Deploy action:** set the same `FilterPolicy` on the `usage-audit-q` subscription in platform Terraform in each environment (RELEASE_CHECKLIST item 12), before Usage & Metering publishes `UsagePeriodClosed` there. No entry type, route, schema, migration, metric or mesh change.

### Added (2026-11-30 — Usage & Metering admitted to AL-5, UM-OQ-10; LLD rev 0.42)

- **Mesh identity admitted:** Usage & Metering (`commercial-usage-metering`, SPIFFE `cluster.local/ns/commercial/sa/commercial-usage-metering`) added to `mesh.authorizationPolicy.internalCallerPrincipals` and `networkPolicy.internalCallers` (namespace `commercial`, pod label `app.kubernetes.io/name: commercial-usage-metering`). It writes through `platform-audit` in outbox mode as `commercial-system` (D-25).
- **New direct-write entry type `commercial.usage.corrected`** (`security_3y`, any producer). Written for each UM-O4 operator metering correction, under the corrected tenant, with the operator as actor. Metadata: month, resource, signed delta, reason, correction id.
- **Confirmed, no change:** `commercial.cross_tenant_job.ran` is not producer-restricted, so Usage & Metering's per-run job entries under `platform_tenant` are accepted once the admission is deployed.
- Vocabulary 154 → 155. `api/taxonomy.json` regenerated. LLD §7.1, §13, §18.2 and §25 updated (rev 0.42).

### Added (2026-11-30 — Entitlements: deferred add-on pack expiry ENT-D8, trial assignment ENT-O3; LLD rev 0.41)

- **New direct-write entry type `billing.token_addon.expiry_deferred`** (`security_3y`, AL-5/AL-6, any producer like the other `billing.token_addon.*` types). Written by Entitlements once per pack per due date when Usage & Metering's settlement fails and the pack stays active past its `expires_at`. Target `{quota_addon, <addon_id>}`; metadata `limit_key`, `expires_at`, `remaining_tokens`, `reason`.
- **New direct-write entry type `config.trial_assignment.set`** (`security_3y`, any producer like the other `config.*` types). Written by Entitlements when an operator sets or replaces a tenant's trial assignment (ENT-O3). Distinct from Catalog's `config.plan.trial_profile.updated`.
- **D-32:** trial-only limit overrides (E-8) are audited as `config.entitlement_override.set` / `.removed` with metadata `scope: "trial"`; their automatic deletion at conversion or purge is not audited. No code change.
- Vocabulary 152 → 154. `api/taxonomy.json` regenerated. LLD §7.1 and §25 updated (rev 0.41). No route, schema, migration, queue, metric or mesh change: Entitlements is already admitted.

## [0.5.0] - 2026-11-29

> **Versioning:** MINOR. 47 new bus-derived entry types for `tender.events` (Tender TND-Q7) take the vocabulary from 105 to 152; all are additive. Tender events of these types were stored as `tender.unknown` at `security_3y` before; nothing has been deployed, so no such rows exist. No route, schema, migration, queue, metric or mesh change. The Tender Service may publish these types to an environment once `v0.5.0` or later is deployed there.

### Added (2026-11-29 — Tender taxonomy, TND-Q7; LLD rev 0.40)

- **47 new bus-derived entry types for `tender.events`** (Tender HLD v0.14 §13.5), so every Tender event type has a row before Tender's first production publication. Tiers proposed by Tender and confirmed by Audit Log (AL-D2); names agreed with Tender. 10 at `compliance_7y` (access revocation, Deliverable approval, submissions and responses, decision records, accepted gaps, `tender.submitted`, `tender.contracted`, purges), 30 at `security_3y` (lifecycle, outcomes, documents, Section review, gaps, clarifications, `tender.deliverable.abandoned`), 7 at `access_90d` (operational signals). Before this, each was stored as `tender.unknown` at `security_3y`.
- `tender.section.approved` stays registered: Tender is retiring `TenderSectionApproved` in favour of `TenderDeliverableApproved`, and stored rows keep the type.
- Vocabulary 105 → 152. AsyncAPI: 47 messages on the `tenderAudit` channel; `internal/eventschema` gains 47 open schemas. `api/taxonomy.json` regenerated. LLD §7.1, §25 and §7.3 updated (rev 0.40). No route, schema, migration, queue, metric or mesh change.

## [0.4.0] - 2026-11-29

> **Versioning:** MINOR. One new direct-write entry type (`billing.trial_addon_cap.changed`, Billing B-O18, BL-OQ-31) takes the vocabulary from 104 to 105; it is additive. No route, schema, migration, queue, metric or mesh change. Billing should move its pinned Audit Log release to `v0.4.0` (re-vendor `api/taxonomy.json`) before turning on `FEATURE_TRIAL_CAP_OVERRIDE` in an environment where `v0.4.0` is deployed.

### Decided (2026-11-29 — Commercial open items AL-3)

- **D-31: no cross-tenant read for Billing's trial-cost report.** AL-7 stays `iam-system`-only and single-tenant. Billing keeps the trial cap-override history it needs for the BL-OQ-32 report in its own database, written in the same transaction as the cap change and its audit entry. No code change.

### Added (2026-11-29 — trial token add-on cap override, Billing BL-OQ-31 AL-1; LLD rev 0.39)

- **New direct-write entry type `billing.trial_addon_cap.changed`** (`security_3y`, AL-5/AL-6, any producer). Written by Billing operator route B-O18 when a `platform_operator` overrides a trial tenant's token add-on cap (Commercial HLD v0.69 P-5). `source_event_type` `TrialAddonCapChanged`; target `{tenant, <tenant_id>}`; metadata `old_/new_max_packs`, `old_/new_max_amount_minor`, `reason`, `operator_id` (not validated: metadata is open JSON).
- Vocabulary 104 → 105. `api/taxonomy.json` regenerated. LLD §7.1 and §25 updated (rev 0.39). No route, schema, migration, queue, metric or mesh change: Billing is already admitted (D-25).

## [0.3.0] - 2026-11-28

> **Versioning:** MINOR. Two new direct-write entry types (`billing.invoice.suspension_disposition`, `billing.provider.certification_reviewed`) and one new bus-derived type (`billing.token_addon.refunded`) take the vocabulary from 101 to 104; all are additive. Automated Commercial bus events are now attributed to `{service_account, …00c1}` instead of `{iam_system, …00a1}` (D-30); no rows exist under the old attribution because nothing has been deployed. Dependencies updated (platform-gincommon/v2 v2.7.0, AWS SDK v2). No route, schema, migration, queue or metric change. Producers on platform-audit should move their pinned Audit Log release to `v0.3.0` to pick up the new types.

### Fixed (2026-11-27 — Billing compatibility hand-off AU-1, AU-3, AU-4; LLD rev 0.38)

- **Automated Commercial bus events are recorded as `{service_account, …00c1}` (D-30, AU-1).** An envelope whose actor is the commercial-system sentinel `00000000-0000-0000-0000-0000000000c1` (or the literal `commercial-system`) was stored as `{iam_system, …00a1}` when it carried `ip_address: "system"`. It now gets the actor LLD §10.3 and AL-5 use for the same producer; the ip is still stored as NULL. IAM cron envelopes are unchanged.
- **AU-3:** the add-on refund classification lives only in the taxonomy's `payloadRefinements`; the duplicate check in `BuildBusEntry` is removed. No behaviour change.
- **AU-4 (docs):** LLD rev 0.38 row; Billing's `source_event_type` values corrected in §7.1 (`ConversionStubbed`, `CollectionPauseChanged`, `HeldInvoiceDisposed`, `ProviderCertificationSubmitted`, `ReconciliationRunFinished`; stored verbatim, no wire effect); "seven" → "nine" Billing BL-OQ-10-family types in §18.2; Billing's target types and the metadata of the two new types recorded.

### Changed (2026-11-27 — dependency updates)

- `platform-gincommon/v2` v2.6.0 → v2.7.0 (additive: `commercial` added to the registry's `domain` values; no change for this service). `platform-events/v2` v2.3.0 and `platform-pgcommon/v2` v2.0.2 are already the latest releases.
- AWS SDK v2 patch/minor updates: core v1.48.1, `config` v1.33.22, `credentials` v1.21.4, `glue` v1.177.1, `s3` v1.116.1, `sns` v1.48.1, `sqs` v1.53.1, `smithy-go` v1.28.11; `jackc/puddle/v2` v2.2.4.
- Tooling: `golangci-lint` v2.14.0 → v2.15.0. Its `exhaustive` linter (v0.15) renames the `map` check to `mapliteral` (`.golangci.yml` updated) and no longer skips empty map literals, so seven empty `RetentionTier`-keyed accumulator maps now use `make(...)`. No behaviour change.
- Go stays on 1.26.11 (the latest 1.26 patch); Go 1.27 is a separate upgrade.

### Added (2026-11-24 — Billing operator audit types, BL-OQ-25/BL-OQ-26)

- **New direct-write entry type `billing.invoice.suspension_disposition`** (`security_3y`, AL-5). Written by Billing operator route B-O16 when charging or voiding invoices held during a suspension (A-9b/BL-OQ-25).
- `billing.collection.paused` (direct-write since LLD rev 0.34) accepts B-O10's new `paused` metadata field unchanged: metadata is open JSON (A-9b/BL-OQ-25).
- **New direct-write entry type `billing.provider.certification_reviewed`** (`security_3y`, AL-5). Written by Billing when a PCI reviewer approves or rejects a provider certification run via B-O17 (A-10c/BL-OQ-26).
- Vocabulary 102 → 104 (after merging main at 102). `api/taxonomy.json` regenerated. LLD §7.1 and §25 updated; recorded as LLD rev 0.38 (it was cited as rev 0.35, which is the Group Mapping revision).

### Added (2026-11-19 — token add-on refund, Billing BL-OQ-23)

- **New entry type `billing.token_addon.refunded`** (`security_3y`, bus-sourced, not direct-write). Billing's `TenantQuotaAddOnChanged` on `billing.events` now carries `reason: purchase | refund` (Billing LLD rev 0.8, TL decision BL-OQ-20); a refund has a negative `delta` and a `purchase_ref`. Vocabulary 101 → 102.
- **Payload refinement** (`ClassifyBusPayload`, used by `BuildBusEntry`): for `TenantQuotaAddOnChanged`, `data.reason == "refund"` maps to `billing.token_addon.refunded`; `purchase`, a missing or any other reason keeps `billing.token_addon.purchased`, so a new reason is never dropped. `source_event_type` stays verbatim (AL-INV-5).
- `api/taxonomy.json` regenerated. Tests: `TestTaxonomy_TokenAddOnReasonRefinement`, `TestBuildBusEntry_TokenAddOnRefund_BLOQ23`.
- No queue, filter, route, schema migration or metric change. `billing-audit-q` already receives every `billing.events` type (no filter policy, AL-EVT-2).

## [0.2.0] - 2026-11-18

> **Versioning:** MINOR. A new taxonomy row (`config.plan.trial_profile.updated`, vocabulary 101) and a new optional Helm value (`networkPolicy.catalogPort`) are backward-compatible additions; the Catalog port correction is a fix. No route, schema, migration, queue or metric change. Producers on platform-audit should move their pinned Audit Log release to `v0.2.0` to pick up the new type.

### Changed — docs: Group Mapping as built (LLD rev 0.35, 2026-11-18)

Documentation only; no code, contract or taxonomy change. Group Mapping adopted `platform-audit` v0.1.0 (outbox mode).
- LLD §7.1: GM-2/GM-4/GM-5 `source_event_type` is `GroupMappingChanged`, the value Group Mapping confirmed and froze; the three per-table names proposed earlier are withdrawn. `source_event_type` is stored verbatim and not validated, so ingest is unaffected.
- Group Mapping sends one AL-5 entry per reconcile `PUT`, not AL-6: README (AL-6 example and producer table), the `networkPolicy.internalCallers` comment in `deploy/helm/values.yaml`, and LLD §18.2, which now records the entry shape, key and admission identity.
- `RELEASE_CHECKLIST.md`: Group Mapping's chart now sets `serviceAccount.name: iam-group-mapping`, matching the admitted principal.

### Changed — local port for side-by-side runs with direct-write callers (2026-11-18)

- **`.env-example` `APP_PORT` 8080 → 8088, compose host port `8088:8080`.** Locally this service collided with iam-org-membership on 8080 (its `APP_PORT`). 8088 is free next to every direct-write caller (catalog-admin 8081, group-mapping 8085, tender-acl 8086) and is the URL iam-org-membership and iam-tender-acl already use for `AUDIT_LOG_BASE_URL`. The code and Helm default stays 8080 (in-cluster base URL unchanged).
- **`.env-example` documents the direct-write callers' side**, with iam-tender-acl (platform-audit outbox mode) as the example: its `AUDIT_LOG_BASE_URL`, `AUDIT_SOURCE_SERVICE`, `config.tender_acl.*` types and chart admission (already present in `deploy/helm/values.yaml`).
- README's local `curl` examples use 8088; `make docs-serve` prints URLs on `APP_PORT`.

### Added — `config.plan.trial_profile.updated` (2026-11-18, LLD rev 0.36)

- **New direct-write entry type `config.plan.trial_profile.updated`** (`security_3y`), for Catalog's CAT-5a trial-profile edits (Catalog CD-51, `source_event_type` `TrialProfileUpdated`, platform tenant). Catalog already sends it; until now Audit Log answered 422 `UNKNOWN_ENTRY_TYPE`, so the entries waited at Catalog as `skew`. Vocabulary 100 → 101; `api/taxonomy.json` regenerated (`make taxonomy-json`); `TestProducerContract_Catalog` covers it.

### Fixed — CAT-I2 plans poller pointed at the wrong Catalog port (2026-11-18)

- **`CATALOG_BASE_URL` default and Helm value `…iam-catalog-admin.iam.svc.cluster.local:8080` → `:8081`.** iam-catalog-admin's Service and pods listen on 8081 (`APP_PORT`), so the plans poller (AL-D15) could never reach it and every tenant fell back to `AUDIT_DEFAULT_QUERY_WINDOW_DAYS`. The NetworkPolicy egress rule to Catalog opened 8080 too; its port is now `networkPolicy.catalogPort` (default 8081). The local `.env-example` `CATALOG_BASE_URL` pointed at `localhost:8085` (iam-group-mapping's local port); it is now `localhost:8081`, Catalog's `APP_PORT`.

## [0.1.1] - 2026-11-16

First published release. Same service code as `0.1.0`; only the release pipeline changed. The `v0.1.0` tag never produced a GitHub release or a signed image, because its release scripts were broken and every release job runs the scripts checked out at the tag. **Not deployed** (D-29): this release ships a signed, scanned image and Helm chart `0.1.1` only.

### Fixed — release pipeline: provenance export, release notes, image revision (2026-11-16)

- `export-image-provenance.sh` reads the BuildKit-native SLSA provenance with `docker buildx imagetools inspect`, as iam-authz-enrichment does. `cosign download attestation` only finds attestations made by `cosign attest`, so the v0.1.0 re-run failed with "found no attestations".
- `extract-release-notes.sh` writes with `>` instead of `| tee … | true`, which under `pipefail` exits 141 and leaves the notes file empty on Linux.
- `release.yml`'s Docker metadata step uses `context: git`, so the image's `org.opencontainers.image.revision` is the tag's commit on a `workflow_dispatch` re-run, not main's HEAD.

### Fixed — release pipeline: reusable validate jobs get secrets (2026-11-16)

- `release.yml` now passes `secrets: inherit` to `validate-test.yml` and `validate-quality.yml`, as `ci.yml` does. Without it `GO_PRIVATE_TOKEN` was empty inside the reusable workflow, so the v0.1.0 tag run failed installing `platform-schemagov`. The v0.1.0 run was then re-run via `workflow_dispatch` (`tag: v0.1.0`) and failed in the release scripts fixed above.

## [0.1.0] - 2026-11-16

First tagged release. **Tag only, never published:** its release run failed in the pipeline's own scripts (fixed in `0.1.1`), so there is no GitHub release or signed image for `0.1.0`; use `0.1.1`. The deploy gate is opt-in (D-29) and no cluster is configured yet. Before a first deployment, complete `docs/implementation/RELEASE_CHECKLIST.md` (Terraform roles incl. gap 34, Object Lock bucket, Istio, KMS ARN, `iam` namespace).

What it is: the platform's audit system of record, built through Phases 0–8 (LLD rev 0.34).
- **Ingest:** 12 SQS audit queues and the mesh-only direct-write API (AL-5/AL-6).
- **Query and export:** tenant-admin query and export (AL-1..AL-4), plus the compliance read AL-7.
- **Reconciler:** archive to S3 with Object Lock, partition drop gated on verified archives, GDPR redaction.
- **Taxonomy:** 100 entry types, published as `api/taxonomy.json`.

Contract notes for callers, from the latest changes below:
- AL-5/AL-6 also accept the `commercial-system` role.
- The AL-6 `Idempotency-Key` header is optional.
- AL-6 per-entry codes are UPPER_SNAKE.
- Responses carry `X-Max-Metadata-Bytes`.

### Changed — release pipeline: opt-in deploy gate (D-29) (2026-11-16)

- `release.yml`'s `deploy-gate` runs only when the repository variable `DEPLOY_GATE_ENABLED` is `true`, as in iam-realm-provisioner. `publish` accepts a skipped gate, so a tag releases the signed image without a cluster; a gate that runs and fails still blocks the release. Helm chart `appVersion` `"1.0.0"` → `"0.1.0"`.

### Changed — platform-events/v2 v2.3.0, platform-gincommon/v2 v2.6.0 (2026-11-16)

- **platform-events v2.2.1 → v2.3.0, platform-gincommon → v2.6.0** (governance decision PA-D34): the outbox oldest-pending-age gauge is now `platform_outbox_oldest_pending_age_seconds`. v2.3.0 emits it alongside the deprecated `platform_outbox_oldest_pending_age` (same value) until the sunset (not before 2026-12-15); gincommon v2.6.0's registry has the new entry and flags the old name as deprecated. `docs/observability/metric-registry.md` regenerated (`make metrics-inventory`).

### Fixed — documentation consistency with D-25..D-28 and the code (2026-11-15)

- **New `.claude/agents/docs-consistency-reviewer.md`:** a read-only agent that checks the docs a diff touches, or should have touched, against the code and the other docs. Its first run on this PR found the fixes below.
- **Wire contract (D-25..D-28):**
  - README, ARCHITECTURE, VERSIONING, LLD §3.3.1/§5.1/§5.3/§25, `.claude/api-caching-events.md`, `docs/runbook.md` and the swagger info now say that AL-5/AL-6 admit `commercial-system` and AL-7 admits only `iam-system`.
  - The same docs now say that the AL-6 `Idempotency-Key` header is optional.
  - The direct-write count is 38, Billing (ns `billing`) is admitted, and the outbox is the recommended caller pattern.
  - The LLD limits-header note now says the non-JSON `400` lacks the header too.
- **Earlier drift:**
  - The queue count is 12, not 11 (VERSIONING, LLD, `init-floci.sh`, `.claude/operations.md`, a diagram).
  - Go is 1.26.11 in ARCHITECTURE.
  - The library versions in `.claude/CLAUDE.md` were updated.
  - The LLD is cited as rev 0.34 and decisions as D-1..D-28 everywhere.
  - VERSIONING no longer calls the service "deployed".
  - The README describes the schema-governance targets correctly.
  - The error-envelope and runbook code casing now match RFC 9457 / UPPER_SNAKE.
  - LLD §7.1 has the six CD-21 rows it was missing.
  - Three `docs/architecture/mermaid/*.mmd` files were synced to their ARCHITECTURE.md copies.

### Changed — platform-audit open items: direct-write contract (D-25..D-28, LLD rev 0.34) (2026-11-15)

- **Commercial callers (D-25):** AL-5/AL-6 accept `x-tenant-roles: commercial-system` as well as `iam-system` (CD-19). `x-user-id` may be `…00c1` or the literal `commercial-system`. AL-7 and every other internal route still accept only `iam-system`. An automated action by a non-IAM producer is recorded as actor `{service_account, …00c1}`.
- **AL-6 `Idempotency-Key` header optional (D-26, supersedes D-4's header rule):** if sent, it must be 1..256 chars, and it is never stored. Each entry's `idempotency_key` is still required and is the dedup key. AL-5 is unchanged.
- **AL-6 per-index `code` is UPPER_SNAKE (D-27):** for example `UNKNOWN_ENTRY_TYPE`, or `INTERNAL_ERROR` for an unexpected failure. This matches AL-5's `errorCode`.
- **`X-Max-Metadata-Bytes` (D-28):** the AL-5/AL-6 route chain advertises the effective `MAX_METADATA_BYTES`.

### Added — taxonomy +11, machine-readable taxonomy, Billing admission (LLD rev 0.34) (2026-11-15)

- `config.audit_delivery.requeued` and `config.audit_delivery.discarded` (`compliance_7y`), sent by the platform-audit operator helpers.
- Billing's BL-OQ-10 types (`security_3y`): `billing.conversion.stub`, `billing.conversion.reverted`, `billing.saga.resolved`, `billing.collection.paused`, `billing.price_book.changed`, `billing.provider.certified`, `billing.provider.certification_revoked`. The vocabulary grows from 88 to 97 with these.
- `config.audit_delivery.resolved` and `config.audit_delivery.purged` (`compliance_7y`), for platform-audit's parked-row lifecycle (PA-OQ-15). The vocabulary is now 99.
- **`api/taxonomy.json`:** the taxonomy in machine-readable form, one record per `entry_type` with `tier`, `direct_write` and `producers`. Regenerate it with `make taxonomy-json`; `TestTaxonomyExport_MatchesCode` fails while it is stale (PA-OQ-16).
- `config.group_mapping.purged` (`security_3y`), Group Mapping's tenant-purge cascade, accepted only from `source_service` `iam-group-mapping` (PA-OQ-19). The vocabulary is now 100.
- Helm: Billing is admitted as `cluster.local/ns/billing/sa/commercial-billing`. The NetworkPolicy allows namespace `billing` with label `commercial-billing`.

### Fixed — Trivy: extend DLA-4792-1 + add DLA-4867-1 (2026-11-14)

- **DLA-4792-1** (`tzdata` refresh) expiry extended to 2027-01-31 — the pinned distroless digest (`sha256:afa5c872`) still ships tzdata 2026b; suppression remains valid.
- **DLA-4867-1** added: a new `tzdata 2026b → 2026f` refresh advisory, same package and situation (Trivy: UNKNOWN, not a security flaw). The service never loads a timezone (no `time.LoadLocation`, no `time/tzdata`, no `time.Local`; all timestamps are UTC). Suppressed until distroless ships tzdata ≥ 2026f.

### Fixed — Dockerfile builder `golang:1.26.11-bookworm` (2026-11-14)

- Builder image updated from `golang:1.26.10-bookworm` to `golang:1.26.11-bookworm` (new digest `sha256:dc40a13b…`). `go.mod` already required `go 1.26.11`; without this the Docker build failed with `GOTOOLCHAIN=local` rejecting the module. `.docker-digests` updated.

### Fixed — event schema filename `addon` → `add_on` (2026-11-13)

- `internal/eventschema/billing_audit_tenant_quota_addon_changed.json` renamed to `billing_audit_tenant_quota_add_on_changed.json`. The schema-gov tool derives `add_on` (two words) from `AddOn` in the AsyncAPI message name `TenantQuotaAddOnChanged`; the CI event-schema sync check failed until this was corrected.

### Security — `golang.org/x/crypto` v0.58.0 → v0.59.0 (GO-2026-5932) (2026-11-13)

- **GO-2026-5932** fixed in v0.59.0: `golang.org/x/crypto/openpgp` is unmaintained and unsafe by design. The service does not use `openpgp`, but Trivy's binary scan flags the package's presence at UNKNOWN severity, which the CI gate treats as a failure. Upgraded to remove it. `govulncheck`: no vulnerabilities found. Note: an earlier CHANGELOG entry (2026-09-28) recorded this CVE as "has no fix yet" — v0.59.0 is now that fix.
- Also upgraded transitively: `x/sync` v0.24.0 → v0.25.0, `x/sys` v0.49.0 → v0.50.0, `x/text` v0.43.0 → v0.44.0.

### Added — CI runs on every branch push (2026-11-13)

- `.github/workflows/ci.yml` push trigger no longer restricts to `branches: [main, master]`. Every push to any branch now runs the full CI pipeline automatically, without needing an open PR. `workflow_dispatch` and `pull_request` triggers are unchanged.

### Added — Claude Code automation: hooks, invariant-reviewer, add-entry-type skill (2026-11-13)

- **`.claude/hooks/guard-invariants.sh`** (PreToolUse): blocks edits that CI would reject — `.env` edits, immutable migrations (MIG-1), session-level `SET app.tenant_id` (AL-INV-3), raw DB connections, publisher wiring (AL-INV-10), OTel/promhttp outside the telemetry adapter, adapter imports in `internal/core/`.
- **`.claude/hooks/gofmt.sh`** (PostToolUse): auto-runs `gofmt -w` on every edited Go file so `fmt-check` never fails on Claude's edits.
- **`.claude/agents/invariant-reviewer.md`**: read-only subagent that reviews a diff against all 12 AL-INV-* invariants before a PR. Invoke with the diff file path.
- **`.claude/skills/add-entry-type/SKILL.md`**: guided multi-file workflow for adding a new `entry_type` — walks through `taxonomy.go`, `asyncapi.yaml`, event schema, LLD §7.1/§25, and `taxonomy_test.go` in the correct order.
- **`.claude/settings.json`** wires both hooks (same pattern as `iam-org-membership`).

### Security — Go 1.26.11 + dependency updates (2026-11-13)

- **Go 1.26.10 → 1.26.11** (`go.mod`): fixes govulncheck **GO-2026-6859** (`net/http` MaxBytesReader header race, reachable via the ingest and S3/catalog HTTP paths). `govulncheck` is clean after the upgrade. Dockerfile builder image needs `make pin-base-images` to follow.
- **AWS SDK v2 patch/minor:** `aws-sdk-go-v2` v1.47.3 → v1.48.0, `config` v1.33.9 → v1.33.18, `credentials` v1.20.9 → v1.21.0, `smithy-go` v1.28.5 → v1.28.9, `glue` v1.171.0 → v1.175.1, `s3` v1.114.3 → v1.114.10, `sns` v1.47.5 → v1.48.0, `sqs` v1.52.4 → v1.53.0.
- **`jackc/pgx/v5`** v5.11.0 → v5.13.0.
- **`prometheus/common`** v0.72.1 → v0.74.0.
- **`testcontainers-go`** v0.44.0 → v0.45.0 (+ `modules/postgres`).
- Platform libs (`platform-events/v2`, `platform-gincommon/v2`, `platform-pgcommon/v2`) unchanged — registry ratification required before bumping.

### Added — `billing.token_addon.expired` (2026-11-13, LLD rev 0.33, IAM-11, CD-55)

- **Taxonomy:** direct-write `TokenAddonExpired` → `billing.token_addon.expired`, tier `security_3y`. Entitlements (`commercial-entitlements`, ns `commercial`) writes this via AL-5 when a token add-on pack reaches 12 months after purchase with tokens unused; actor `commercial-system`.
- **Mesh identity admitted:** `commercial-entitlements` (SPIFFE `cluster.local/ns/commercial/sa/commercial-entitlements`) added to `mesh.authorizationPolicy.internalCallerPrincipals` and `networkPolicy.internalCallers` (cross-namespace selector). This also retroactively covers IAM-8's `billing.token_addon.granted/adjusted/revoked` types which had the same gap.
- LLD §7.1 row and §25 vocabulary updated (87 → 88 `entry_type` values). Vocabulary count assertion updated in `taxonomy_test.go`.

### Added — `billing.token_addon.*` bus and direct-write entry types (2026-11-12, LLD rev 0.32, IAM-7/IAM-8, CD-55)

- **IAM-7 — bus row:** `billing.events` `TenantQuotaAddOnChanged` → `billing.token_addon.purchased` (`security_3y`). `billing-audit-q` SNS filter extended. `api/asyncapi.yaml` channel and operation updated; event schema `billing_audit_tenant_quota_addon_changed.json` added.
- **IAM-8 — three direct-write rows:** `billing.token_addon.granted`, `.adjusted`, `.revoked` (all `security_3y`), written by Entitlements via AL-5 for operator corrections and forfeiture at offboarding.
- LLD §7.1 table and §25 vocabulary updated (83 → 87 `entry_type` values).

### Added — `legal.terms.accepted` (2026-10-22, LLD rev 0.31)

- **Taxonomy:** direct-write `TermsAccepted` → `legal.terms.accepted`, tier `compliance_7y` (7 years, kept through a GDPR erasure — AL-INV-7). Added to the LLD §7.1 table and the §25 frozen vocabulary (82 → 83). Signup BFF open gap A-4: Realm Provisioner records the tenant owner's terms-of-service acceptance (version, time, user id, IP address, user agent) at RP-1/RP-2.
- **Producer restriction (new):** a taxonomy row may name the `source_service` values AL-5/AL-6 accept it from. `legal.terms.accepted` accepts only `iam-realm-provisioner`; any other source is `422 unknown_entry_type`. Every other direct-write type is unchanged (any mesh-admitted caller). A future re-acceptance producer (e.g. `iam-org-membership`) is one entry in `termsAcceptedProducers`.
- **Redaction:** no code change needed — `apply_redaction()`, `sweep_redactions()` and the ingest-time D-18 check already touch `security_3y` only, and never `ip_address`/`user_agent`/`actor_id`. New Postgres test proves a `legal.terms.accepted` row is byte-identical after its actor's erasure, including one delivered after the erasure.
- **Tests:** taxonomy, domain build, service + handler `201`/replay `200`/wrong-producer `422`, redaction skip, e2e Realm Provisioner producer contract.

### Changed — platform-events/v2 v2.2.1 (2026-10-22)

- **`platform-events/v2` v2.1.0 → v2.2.1**: handler-initiated dead-letters are settled once — after a successful `SendToDLQ` (handler ctx) the consumer deletes the message whatever the handler returns; a nil return after a *failed* `SendToDLQ` now leaves the message visible for retry (`platform_messages_failed_total{reason="dead_letter_error"}`) instead of deleting it; a message forwarded to the DLQ whose `DeleteMessage` fails is retried 3× and, if still undeleted, its redelivery to the same replica is deleted (12 h memory) instead of being forwarded again. v2.2.1 is the same code released with the go1.26.10 toolchain. This service never calls `SendToDLQ` itself — it relies on `WithDLQForwarding` after its dead-letter handler, which now also gets the delete retry. No code change.

### Changed — deploy: platform namespace names gateway / observability (2026-10-22)

- Helm NetworkPolicy ingress selector `envoy-gateway-system` → `gateway` (Envoy Gateway data plane) and metrics-ingress selector `monitoring` → `observability` (Prometheus), matching the platform namespace list (AWS dev environment HLD). Release-checklist example updated.

### Fixed — Helm SecurityPolicy merges with the Gateway policy (2026-10-22)
- **Helm: the route SecurityPolicy now merges with the Gateway-level policy** (`ingress.securityPolicy.mergeType`, default `StrategicMerge`, rendered into the SecurityPolicy spec only when non-empty). Without `mergeType`, Envoy Gateway applies only the most specific SecurityPolicy, so enabling this chart's HTTPRoute policy REPLACED the Gateway's on these routes — dropping its JWT validation and ext_authz (AuthZ Enrichment, which sets the trusted identity headers; IAM HLD §11.1). `mergeType` requires Envoy Gateway ≥ v1.8; set `""` only on an older gateway, and there leave the policy disabled. Dormant by default (`securityPolicy.enabled: false`).

### Changed — platform-gincommon/v2 v2.1.0 (2026-10-21)
- **`platform-gincommon/v2` v2.0.0 → v2.1.0**: additive only — RFC 9457 extension members (`Error.WithExtension`/`WithExtensions`, `Builder.Extension`/`Extensions`, `Problem.Extension`, `ValidExtensionName`); a `Problem` with no extensions serialises byte-identically, so error responses are unchanged. No code change, no new dependencies (only the gincommon line in `go.mod`/`go.sum` moved); the extension API is not adopted yet. Current-state version references updated (README, VERSIONING matrix, LLD §3.1, `docs/observability/`).

### Changed — `TenantIdentityProvisioned` replaces `TrialTenantProvisioned` (2026-10-21, LLD rev 0.30)
- **Taxonomy:** `iam.tenant.events` `TenantIdentityProvisioned` → `tenant.identity_provisioned` (`security_3y`); `TrialTenantProvisioned` / `tenant.trial_provisioned` removed. Realm Provisioner no longer publishes the old event (RP LLD rev 1.33, RP-D16; IAM HLD v1.56). Nothing is deployed, so no stored rows use the old entry type.
- **Contract:** `api/asyncapi.yaml` `tenantAudit` message renamed to `tenantAuditTenantIdentityProvisioned` with `x-audit-entry-type: tenant.identity_provisioned`; `internal/eventschema/tenant_audit_tenant_identity_provisioned.json` replaces the old extract.

### Security — Go 1.26.10 and patched CA bundle (2026-10-21)
- **Go 1.26.9 → 1.26.10** (`go.mod`, digest-pinned builder, docs): govulncheck **GO-2026-6809** (`crypto/x509`, reachable via the outbound TLS path).
- **Trivy DLA-4845-1** (`ca-certificates` deb12u1 → deb12u2, removes two distrusted roots): the runtime image now ships the builder's patched CA bundle over distroless's; `.trivyignore` entry expires 2026-11-21, pending a distroless rebuild.

### Fixed — LLD gap notes: 9 BUILD_PLAN §C decisions documented (2026-10-19)
All gaps below were already implemented in code; these are the required LLD documentation notes.
- **D-2** (§4.2): `audit_export_jobs` — corrected export worker location from `cmd/reconciler` to `cmd/server` (runs as `audit_app` via `claim_export_job()` SECURITY DEFINER; reconciler is BYPASSRLS and must not read tenant-scoped export rows).
- **D-16** (§4.2): `audit_redaction_tasks` — corrected factual error: `TenantOffboarded` raises **no** redaction task; per-user redaction arrives through User Profile's `UserDeleted` fan-out (AL-Q14). The `TenantOffboarded` trigger value is reserved but never inserted.
- **D-6** (§5.4): AL-5/AL-6 accept only direct-write taxonomy types; bus-sourced types (e.g. `auth.login.succeeded`) must arrive on their owning topic and return `422 UNKNOWN_ENTRY_TYPE` if sent via the ingest endpoint.
- **D-11** (§5.3 AL-4): presigned URL model corrected — export object retained for `EXPORT_SIGNED_URL_TTL` (7 days); each AL-4 poll issues a fresh short-lived URL (`EXPORT_DOWNLOAD_URL_TTL`, default 15 m); a literal 7-day IRSA presigned URL is impossible.
- **D-7** (§7.1): added note on Workflow Engine real wire type names (`workflow.task.created`, `workflow.task.sla-warning`, etc.); both LLD names and wire names accepted; unrecognised workflow types fall to `workflow.unknown`.
- **D-24** (§7.3): added note that `internal/eventschema/*.json` are CI artefacts only (generated by `make extract-schemas`), not embedded/runtime-validated/Glue-registered.
- **D-1 + D-15** (§8.7): corrected sequence diagram — redaction runs via `apply_redaction(task_id)` SECURITY DEFINER (owned by `audit_reconciler`, called by `cmd/server` as `audit_app`, never acquiring the reconciler role). Added D-15 scope note: rows are selected where subject is **actor OR user target** (`target_type='user' AND target_id=sub`), not actor-only; `actor_id`/`target_id` never touched.
- **D-19** (§24 RB-3): added automatic reconciler re-open behaviour for late arrivals into dropped months (`audit_reopen_partition()` D-19) — this goes beyond the old manual RB-3 step; no operator action needed for legitimate late arrivals into archived months.
- **§3.1**: updated library version refs from rev 0.29 values (gincommon v1.6.0, pgcommon/v2 v2.0.1) to rev 0.30 (gincommon/v2 v2.0.0, pgcommon/v2 v2.0.2).

### Fixed — production prerequisites: KMS ARN bug, Terraform IaC, checklist (2026-10-19)
- **`deploy/iam/policy.json` KMS ARN fixed** (critical bug). `ArchiveKMS.Resource` had `alias/iam-audit-archive`; alias ARNs grant nothing in IAM identity policies. Changed to `key/REPLACE_WITH_KMS_KEY_ID` (the real key ID must be substituted before attaching the policy). Without this fix every SSE-KMS `PutObject`/`GetObject` returns `AccessDenied` in production.
- **`deploy/iam/README.md`** updated: 11 → 12 queues (CD-21 added `entitlement-audit-q`).
- **`deploy/terraform/` created** with two IaC files covering the database and S3 blockers:
  - `postgres-roles.tf`: `postgresql_grant_role` for `audit_migrator` → `audit_reconciler` (RELEASE_CHECKLIST item 1); runtime role attribute assertions for `audit_app` (NOBYPASSRLS), `audit_reconciler` (BYPASSRLS), `audit_migrator` (item 2).
  - `s3-lifecycle.tf`: S3 lifecycle expiration rule on the `exports/` prefix (default 7 days; item 4).
  - `README.md`: operator guide for applying the Terraform and substituting placeholders.
- **`RELEASE_CHECKLIST.md` overhauled**: items 6 (DLQ SendMessage already in policy.json), 8 (mesh principals already in values.yaml), and 11 (reconciler CronJob alerts already in app-alerts.yml) marked `[x]`; items 1/2/4 point to the new Terraform files; item 5 documents the KMS fix; summary table added.

### Changed — RFC 9457 Problem Details adoption + platform-gincommon v2.0.0 (2026-10-19)
- **platform-gincommon bumped v1.6.0 → v2.0.0** (major version, new module path `platform-gincommon/v2`). All 20 `.go` files importing the old path updated; `metricslint.sh` `GINCOMMON` variable updated to the `/v2` path.
- **RFC 9457 Problem Details standardization.** Every HTTP error response is now `Content-Type: application/problem+json` with the platform-standard shape (`type`, `title`, `status`, `detail`, `instance`, `traceId`, `errorCode`, `tenantId`, `timestamp`). Breaking change for clients that parsed the old `{ "error", "code", "message", "status", "trace_id", "request_id", "details" }` shape:
  - `errorCode` (UPPER_SNAKE_CASE) replaces the old `code`/`error` fields.
  - `detail` (string) replaces `message`.
  - `traceId` replaces `trace_id`; `errorCode` replaces `request_id`.
  - The structured `details` map is no longer sent in HTTP responses (internal logging only).
  - Type URIs follow `https://errors.company.com/iam-audit-log/{name}` (e.g., `…/invalid-request`, `…/metadata-too-large`).
- **Removed**: `ErrorResponse` struct, `newErrorResponse()`, custom `abort()` and `HandleError()` that assembled ad-hoc JSON. Replaced by `toProblem(de *domain.Error) *problem.Error`, a package-init `codeToType` registry mapping all §17 codes to `problem.MustType(...)` entries, and thin wrappers around `gincommon.AbortWithProblem`.
- **Swag annotations** on all `@Failure` lines updated from `{object} ErrorResponse` to `{object} ProblemResponse` (a `= problem.Problem` alias). OpenAPI schema regenerated to reflect the RFC 9457 shape (`errorCode`, `traceId`, `validationErrors`).
- **Tests** updated: `["code"]` → `["errorCode"]` (UPPER_SNAKE_CASE values), `["message"]` → `["detail"]`, `contains("code":"…")` → `contains("errorCode":"…")`. `TestNewErrorResponse_RequestIDFallbacks` replaced by `TestAbort_ProducesRFC9457Problem` (verifies Content-Type and problem shape). `TestHandleError_CarriesDetails` replaced by `TestHandleError_DomainError_MapsToCorrectType` (verifies `errorCode` and `detail`; structured details are no longer in the HTTP body).
- **docs**: README Input validation section, §17 LLD error taxonomy, `.claude/architecture.md`, and CLAUDE.md notes updated to reflect the RFC 9457 contract.

### Changed — platform-pgcommon/v2 v2.0.1 → v2.0.2 (2026-10-19)
- Patch bump; no API changes.

### Changed — OTel and transitive dependency patches (2026-10-19)
- **OTel v1.46.0 → v1.47.0**: `otel/sdk`, `otel/sdk/metric`, `otel/exporters/otlp/otlptrace`, `otel/exporters/otlp/otlptrace/otlptracegrpc`, `otel/proto/otlp` — aligns with the `otel/trace` direct dependency already at v1.47.0.
- `golang.org/x/arch` v0.31.0 → v0.32.0, `golang.org/x/mod` v0.41.0 → v0.42.0, `golang.org/x/tools` v0.51.0 → v0.52.0 (all tools/linter-used packages; no runtime impact).
- `google.golang.org/genproto/googleapis/{api,rpc}` patched to latest.
- **govulncheck**: 0 vulnerabilities found in production packages. 0 directly reachable in transitive modules.

### Fixed — Schema Registry `schema-gov validate` (2026-10-15)
- **`schema-registry.yml` failed with 70 errors** (Pass 1: no schema files; Pass 7: 69 messages without a JSON file), because every AsyncAPI message shared `ProducerPayload`. Aligned with iam-org-membership (D-24):
  - Each message has its own open `<Name>Payload` and `x-lifecycle: {status: active}`.
  - `internal/eventschema/*.json` (69) are derived by the new `make extract-schemas`, and `make schema-validate` mirrors CI.
  - Message keys lost their underscore (`authAudit_LoginSuccess` → `authAuditLoginSuccess`; `MFA`/`SLA` → `Mfa`/`Sla`), so that schema-gov's `extract` and `validate` agree on file names.
  - No payload contract or Glue registration is added (AL-INV-10).

### Added — Commercial domain support: CD-17 source constants + CD-21 entitlement queue (2026-10-15)
- **CD-17: `CommercialSource*` constants** in new `internal/core/domain/commercial_sources.go` — canonical envelope source names for `commercial-billing`, `commercial-entitlements` and `commercial-usage-metering` (Commercial HLD §9.3). Tests `TestBuildBusEntry_CommercialSources_CD17` and `TestIngestBus_CommercialSources_CD17` verify each agreed name is stored verbatim as `source_service` and triggers correct entry-type classification.
- **CD-21: 12th inbound queue `entitlement-audit-q`** for `entitlement.events` (Commercial Entitlements service):
  - `internal/config/config.go`: `ENTITLEMENT_AUDIT_QUEUE_URL` added as 12th queue.
  - `api/asyncapi.yaml`: `entitlementAudit` channel + `entitlementAuditQueue` server added; `TenantSeatsChanged` (billing), `TenantQuotaRestored` (usage) and `TenantEntitlementsChanged` (entitlement) messages added. Total receive operations 11 → **12**; total messages 65 → **69**.
  - `internal/core/domain/taxonomy.go`: 10 new entry types — `entitlement.tenant_changed` (security_3y), `tenant.seats_changed` (security_3y), `usage.quota.restored` (access_90d), `config.entitlement_override.{set,removed,expired}` (security_3y direct-write), `billing.adjustment.issued`, `billing.refund.issued` (security_3y direct-write), `commercial.cross_tenant_job.ran` (security_3y direct-write). Vocabulary 73 → **82**.
  - `deploy/helm/values.yaml`, `deploy/iam/policy.json`, `.env-example`: entitlement queue wired and the IRSA ARN added.
  - `test/unit/queue_catalog_test.go`: queue count 11 → 12; `taxonomy_test.go`: new bus and direct-write entries; vocabulary assertion 72 → 82.
- **Integration test `TestBus_CommercialEntitlementSource_CD17`** pins the `commercial-entitlements` source name on `entitlement-audit-q`.

### Fixed — production hardening (2026-10-15)
- **Archive crash ordering:** `archive_service.go` now writes the manifest row (`UpsertObject`) **before** the S3 `PutArchive` call. A crash between the two previously left an Object-Lock-held S3 version with no manifest row — permanently untrackable for 3–7 years. The reversed order leaves an orphaned unsealed manifest row, which `FinishArchive` removes on the next successful reconcile run.
- **S3 `PutArchive` retry:** up to 3 attempts with exponential backoff (1 s, 2 s) on `ErrDependencyUnavailable`; body rewound with `Seek(0)` on each retry; permanent errors returned immediately without retry.
- **Export max-rows cap:** `ExportService` enforces `DefaultExportMaxRows` (5 000 000). An unbounded export query could previously exhaust ephemeral storage; it now returns an error and marks the job failed.
- **Per-stage graceful shutdown:** `cmd/server/main.go` uses separate `context.WithTimeout` calls — HTTP 20 s, metrics 5 s, pool 30 s — instead of a single shared 30 s context. `terminationGracePeriodSeconds` bumped 45 → **80** in `deploy/helm/values.yaml`.
- **Plan poller startup jitter:** `PlanPoller.Run` waits a random `[0, Interval/2)` delay before the first poll, derived from `UnixNano`. Prevents all replicas from stampeding `iam-catalog-admin` (CAT-I2) simultaneously on a rolling restart.
- **Deterministic validation error field order:** `BuildDirectWriteEntry` iterates required-field checks as an ordered struct array instead of a `map[string]string`. When multiple fields are missing, the first error returned is now always `entry_type → action → source_service → source_event_type`, not random.

### Changed — dependency update (2026-10-15)
- **`github.com/klauspost/compress` v1.20.1 → v1.20.3** (patch; used transitively by AWS SDK v2 and platform-events SQS client).
- **govulncheck:** 0 vulnerabilities found across all production packages. One transitive module has a vulnerability in code this service does not call (reported as informational).

### Added — user.status.changed entry type (2026-10-13)
- **New `user.status.changed` (security_3y) entry type added to taxonomy** (compatibility fix UP-AL-GAP-004 — iam-user-profile bilateral check).
  - `internal/core/domain/taxonomy.go`: `user.status.changed` added to `entryTypes` and `{TopicUser,"UserStatusChanged"}` added to `busTypes`.
  - `internal/core/domain/taxonomy_test.go`: `UserStatusChanged` row added to `lldTable`; vocabulary count bumped 72 → 73.
  - `api/asyncapi.yaml`: `userAudit_UserStatusChanged` message added to `userAudit` channel and `components/messages`.
  - `docs/lld/iam-lld-audit-log-service.md`: §7.1 table row and §25 frozen vocabulary entry added.

### Changed — library upgrades (2026-10-13)
- **`platform-events/v2` bumped v2.0.0 → v2.1.0** (compatibility fix UP-AL-GAP-005 / DLG-AL-GAP-004 / EC-AL-GAP-001): aligns with all IAM producer services now on v2.1.0.
- **`platform-pgcommon/v2` bumped v2.0.0 → v2.0.1** (compatibility fix OM-AL-GAP-007 / RP-GAP-021): patch-level alignment with iam-org-membership, iam-realm-provisioner, and iam-delegation.

### Changed — asyncapi.yaml topic name documentation (2026-10-13)
- **`membership-audit-q` and `tenant-audit-q` channel titles and descriptions corrected** to use the actual SNS topic naming convention (`iam-membership-events`, `iam-tenant-events` — hyphen, owned by iam-org-membership and iam-realm-provisioner). Infrastructure verification note added. `TopicMembership`/`TopicTenant` taxonomy constants (internal lookup keys) unchanged. Tracked as OM-AL-GAP-005 (Infra Gap).
- **`auth-audit-q` channel title and description corrected** to use actual SNS topic name `iam-auth-events` (hyphen, owned by iam-event-consumer). Tracked as EC-AL-GAP-004 Infra note.

### Changed — e2e runs as its own CI job (2026-10-04)
- **`validate-test.yml` has two parallel jobs, `test` and `e2e`, as in iam-authz-enrichment.**
  - Before, e2e was a step after `make test-ci` inside the 40-minute `test` job.
  - Now the `e2e` job checks out, runs `make build`, then `make test-e2e` with `E2E_BINARY_DIR` pointing at `bin/`, so the process tests run the exact binaries the image ships.
  - A process or network failure shows up under its own job.
  - `needs: validate-test` in `ci.yml` and `release.yml` waits for both jobs, so e2e still gates trivy, smoke, push and release.
- **Fixed (CI):** the dashboard panel "RLS violations by type" queries `iam_rls_violations_total`, which is *proposed* since it is built from its registry entry, so it is now marked `(Proposed)` (`metrics-registry-lint.sh`).
  - `make invariant-lint` now also runs `metrics-registry-lint.sh` and `check-outbox-access.sh`, so `make ci` locally runs every `.github/scripts` gate CI runs.
- `test/e2e` `buildBinary` uses `E2E_BINARY_DIR` when it is set, and fails with a clear message if the binary is missing; locally it still compiles `./cmd/<name>`.

### Added — tests for previously uncovered behavior (2026-10-04)
- `TestReconcilerRepositories_RefusedAsAuditApp` (postgres): rule 5 / AL-INV-1.
  - Every archival, prune, redaction-retry and drop step run as `audit_app` is refused with 42501, and the error surfaces.
  - What `audit_app` may read stays fail-closed (no rows without a tenant GUC).
- `TestRun_JobLease` (cmd/reconciler): a run whose lease is held is skipped with exit 0 and never runs the job; a free run releases its lease; a database without `000011` fails the run instead of running unguarded.
- `TestServer_BootsWithConsumerFleetAndDrains` (cmd/server): with queues configured, the fleet is built (Glue endpoint override, DLQ forwarding), the server stays live while SQS is unreachable, and SIGTERM drains to exit 0.
- Unit tests:
  - A truncated zlib body is rejected by the Glue codec.
  - The bus `tenant.*` membership target, and the no-target delegation case.
  - The `source_topic` mapping on AL-1/AL-2 responses.
  - A nil `NextParts` map starts parts at 0.
  - `partWriter.discard` is idempotent.
- The floci fixture waits up to 240 s for `init-floci.sh` (it exceeded 120 s on a loaded Docker host).
- The Postgres fixture waits for the published 5432 port as well as the ready log line, and retries a container whose DSN cannot be resolved. On a loaded Docker host, `TestConstraint_AnonymousActor_ALD11` failed with `postgres dsn: port "5432/tcp" not found` before any SQL ran.

### Fixed — production-readiness review (2026-10-04)
- **Security: `/api/v1/internal/*` is identity-checked by the mesh.** Before, it was only a header check (`x-tenant-roles: iam-system`) behind a NetworkPolicy that admitted every pod in the namespace. Any such pod could forge AL-5/AL-6 entries for any tenant, or read any tenant through AL-7.
  - New `templates/mesh.yaml`: an Istio `AuthorizationPolicy` allows `/api/v1/internal/*` only from `mesh.authorizationPolicy.internalCallerPrincipals`, and `/api/v1/audit/*` only from the gateway. A `PeerAuthentication` is added too.
  - The NetworkPolicy admits only `networkPolicy.internalCallers`, and the Catalog egress only Catalog Admin's pods.
  - Server pods are labelled for sidecar injection; CronJob pods opt out.
  - `APP_ENV=prod` refuses to render without the policy unless `mesh.acknowledgeNoMesh=true`. An empty caller list fails too.
  - Checked by `TestHelm_InternalRoutesRequireMeshIdentity`.
- **Malformed and undecodable messages go to the DLQ** (decision D-22, supersedes D-3). `events.WithDLQForwarding` with platform-events' SQS DLQ publisher, wired once in `cmd/server`. IAM: `sqs:SendMessage`/`GetQueueUrl` on the audit DLQs only. The alert, RB-10 and runbooks are updated. `TestWire_MalformedEnvelopeForwardedToDLQ_D22` replaces the test that pinned the delete.
- **Database timeouts:**
  - Helm server: `PG_STATEMENT_TIMEOUT=30s`, `PG_LOCK_TIMEOUT=5s`.
  - Helm reconciler: `25m` / `10s`. The month scan fits under `RECONCILER_TIMEOUT`, and a partition lock gives up rather than queue ingest behind it.
- **Archived reads are bounded:** `ARCHIVE_READ_CONCURRENCY` (default 2, 1–32) synchronous archived reads per replica. Each can hold up to the sync bounds in memory against the 512Mi limit. The rest wait within their request deadline.
- **One reconciler run per job:** migration `000011_reconciler_lease`. A run claims a lease row (released at the end, or expiring after the run deadline), so a manually created Job no longer overlaps a scheduled one. Covered by `TestJobLease_OneRunPerJob`.
- **Background loops survive a panic:** the catalog poller, export worker and ops monitor run under `supervise`, which recovers, logs the stack and restarts the loop after 5 s.
- **Alert runbook links:** every alert has an absolute `runbook_url` whose anchor is a real heading. Four alerts had none, and the relative `docs/runbook.md#rb-N` anchors matched no GitHub heading. Checked by `TestAlerts_RunbookURLsResolve`.
- **Tests:**
  - `TEST_POSTGRES_TIMEOUT` (1500s). The postgres package needs about 6–7 min under `-race`, and the old 300 s limit timed it out on every run.
  - The child-process tests forward `-test.gocoverdir`, so their coverage counts again.
- **Release checklist:** the KMS key ARN (the alias placeholder grants nothing), the DLQ send permission, and the Istio prerequisites.

### Changed — platform-library environment aligned with iam-org-membership (2026-10-04)
- **Helm `env` and `.env-example` now pass every variable the libraries read on this service's paths:**
  - gincommon tracing: `OTEL_EXPORTER_OTLP_INSECURE` (`false`), `OTEL_TRACES_SAMPLER_RATIO` (`0.1`), `OTEL_PROPAGATOR_BAGGAGE` (`false`), `OTEL_TRACES_IGNORE_REMOTE_PARENT_SAMPLED` (`false`);
  - gincommon logger: `LOG_LEVEL` (`info`) and `LOG_SAMPLING` (`false`);
  - platform-events `config.LoadSQS`: `SQS_HANDLER_TIMEOUT` (`20s`, below the 30 s visibility timeout) and `SQS_DRAIN_TIMEOUT` (`15s`). Before, the drain used the library's 30 s default per queue.
- **Removed, never read:**
  - `OTEL_SERVICE_NAME` (Helm `serverEnv` and `reconcilerEnv`): both binaries pass the service name to `InitTracingWithConfig`, and the trace names are unchanged;
  - `APP_NAME` (`.env-example`, the Makefile export);
  - `PG_SSLMODE` (`.env-example`, tests): every pool gets an explicit DSN, which carries sslmode.
- **`Fleet.Stop` stops the 11 consumers concurrently.** Sequentially, the later queues kept receiving while the earlier ones drained, and a shutdown could take up to 11 drain timeouts against the 45 s grace period. Covered by `TestFleet_StopsConsumersConcurrently`.
- **Reconciler startup:** `ReconcilerPoolConfig` drops pgcommon's "PG_USER/PG_DBNAME required … connections will fail" warning. `cmd/reconciler` has no `DATABASE_URL` (rule 5), so the warning fired on every run although the pool uses `RECONCILER_DATABASE_URL`. Pool-tuning warnings are kept.

### Added — docs/observability and metricslint in CI (2026-10-04)
- **`docs/observability/`**, mirroring iam-org-membership:
  - `README.md`: the standard as implemented here (identity, tiers, who counts what, proposed metrics in live rules, adding a metric, CI checks, SLOs, HPA).
  - `metric-registry.md`: the inventory of every emitted metric, **generated** from the pinned gincommon registry and a real scrape.
  - `migration.md`: renamed and removed names across gap 46, the library migration and gincommon v1.6.0.
  - `runbooks.md`: per-alert triage for all 30 alerts, linking the full RB procedures in `docs/runbook.md`.
- **`make metrics-lint` / `make metrics-inventory`** (`.github/scripts/metricslint.sh`, `metrics-inventory.py`), in `make ci` and Validate / Quality. They run platform-gincommon's `metricslint check` on the full scrape, `metricslint refs` on `deploy/` and the operator Markdown, and the inventory drift check.
  - `refs` walks directories for rule and dashboard extensions only, so the Markdown files are named explicitly.
- **Fixed stale operator docs:** `docs/runbook.md`, `deploy/observability/README.md`, `README.md` and `.claude/` still described `service="audit-log"`, the removed deprecated gauges and the pre-v1.4.0 label sets.
- **`business.go`:** collectors are built in `buildCollectors` with `must(...)`, and one recover point (`build`) turns a constructor error into `Register`'s error. This replaces one `if err != nil` per collector, and is tested once (`TestBuild_MustAbortsWithError`).

### Changed — platform-gincommon v1.6.0 and full gincommon API adoption (2026-10-03)
- **Shared libraries at their latest release:** `platform-gincommon` v1.4.0 → **v1.6.0**. `platform-events/v2` v2.0.0 and `platform-pgcommon/v2` v2.0.0 were already the latest.
- **Tier 2 from the registry:** gincommon v1.5.0 adds `iam_rls_violations_total{violation_type}` to the central Platform Observability Registry (status `proposed`). The collector is now built with `gincommon.NewSharedCounterVec`, as in iam-org-membership, instead of `prometheus.NewCounterVec`. The ledger (`registry.go`, `metric-registry.yaml`) says `proposed`, and `IAMAuditLogCrossTenantAccess` / `IAMAuditLogMissingGUC` carry `metric_status: proposed`. `TestRegistryLedger_MatchesPlatformRegistry` now also checks the Tier-2 ledger. The scrape test no longer accepts a registry finding for it.
- **Tier 3 through gincommon's validating constructors:** every `iam_audit_log_*` collector is built with `gincommon.NewCounterVec` / `NewCounter` / `NewGauge` / `NewHistogramVec`. These check the prefix, suffixes and prohibited labels, and inject the identity const labels. The one exception is the `iam_audit_log_catalog_plans_stale_seconds` GaugeFunc, which gincommon has no constructor for. Series names, labels and buckets are unchanged. `check-metric-naming.sh` checks the new shape.
- **No direct OpenTelemetry/promhttp imports left:** `outbound/telemetry` wraps gincommon's own `NewSpanTracer`, `SpanTraceID` and `MetricsHandler`, so `/metrics` now continues past a failing collector instead of blanking the scrape. `check-observability-confinement.sh` forbids OTel and promhttp imports everywhere, the telemetry adapter included (gap 43's seam is retired).
- **Reconciler metrics identity:** the reconciler's metrics now carry `service="iam-audit-log"` (`MetricsServiceName`), like iam-org-membership's reconciler, so its `iam_audit_log_*` collectors pass gincommon's prefix check. Its trace `service.name` stays `iam-audit-log-reconciler`. Its metrics are not scraped (D-21), so no rule or dashboard changes.
- **pgcommon v2 error helpers:** `wrapConnErr` classifies with `pgcommon.IsPoolClosed`, `IsOperatorIntervention`, `IsQueryCanceled` and `IsSystemError`, replacing the local SQLSTATE-57/58 string match and the `puddle.ErrClosedPool` check. This fixes a regression from the v2 migration: pgcommon v2 returns its own closed-pool error, which mapped to 500 instead of 503 `dependency_unavailable` (`TestPostgresAdapter_Integration`, `TestDatabaseOutage503`).
- **Tests, one metrics identity per process:** the two `APP_ENV=prod` startup tests (`cmd/server`, `cmd/reconciler`) run in a re-executed child process (`fixtures.InOwnProcess`), because gincommon rejects a second metrics identity in one process. They had panicked since the v1.4.0 migration.
- **Tracing init:** both roots use `gincommon.InitTracingWithConfig` with the metrics identity (service, version, `domain=iam`, `APP_ENV`) and the gincommon logger, replacing `InitTracingFromEnv`. `OTEL_EXPORTER_OTLP_ENDPOINT=none` or `OTEL_TRACES_EXPORTER=none` turns export off (v1.6.0).

### Fixed — trace service name and dependency CVEs (2026-09-28)
- **Helm: `OTEL_SERVICE_NAME` is now set per composition root** (`serverEnv` `iam-audit-log`, `reconcilerEnv` `iam-audit-log-reconciler`, matching each root's `cfg.ServiceName`). Without it, gincommon's `InitTracingFromEnv` fell back to `APP_NAME`, which the chart never set, and then to `"platform-gincommon"`. Every span would have carried the library's name as its `service.name`.
- **Dependencies (govulncheck):** `google.golang.org/grpc` v1.83.0 → v1.83.2 fixes GO-2026-6348, which the service calls: an HTTP/2 DATA-frame memory exhaustion reached through the gincommon OTel exporter. The same bump fixes GO-2026-6443, which it does not call. `golang.org/x/crypto` v0.54.0 → v0.56.0 fixes GO-2026-6355, -6354 and -6303, none of them called. GO-2026-5932 (x/crypto) had no fix at the time of this entry — fixed in v0.59.0 (see 2026-11-13 entry above).

### Changed — dependencies upgraded to latest (2026-09-28)
- **AWS SDK v2:** core v1.47.1, `config` v1.33.6, `credentials` v1.20.6, `glue` v1.164.0, `s3` v1.113.4, `sns` v1.47.2 and `sqs` v1.52.1, plus `smithy-go` v1.28.2.
- **Other direct dependencies:**
  - `pgx/v5` v5.11.0;
  - `otel` and `otel/trace` v1.46.0;
  - `prometheus/client_model` v0.6.3;
  - `jsonschema/v6` v6.0.3;
  - `testify` v1.12.1;
  - `x/time` v0.16.0.
- **Tooling:** golangci-lint v2.14.0. Transitive dependencies were refreshed for every build tag.
- **pgx v5.11 adds `TypeMap()` to `pgx.Rows`.** `test/dbseed`'s `bufferedRows` now implements it; it's test-only code.
- **Already latest:** platform-events v1.4.0, platform-gincommon v1.3.0 and platform-pgcommon v1.3.0. gin, uuid, puddle, client_golang, swag, testcontainers and yaml.v3 had no newer release.

### Changed — developer tooling (2026-09-28)
- **CI Trivy gate:** new `.trivyignore`, wired into `ci.yml`'s table and SARIF scans. Its one entry is DLA-4792-1 (`tzdata` 2026b → 2026c in the distroless base, UNKNOWN), expiring 2026-10-31. Upstream `:nonroot` has not been rebuilt yet, so `make pin-base-images` changes nothing, and the service loads no time zone. Every entry must carry a reason and an `exp:` date.
- **`Makefile`:** mirrors iam-org-membership's structure. Adds `godoc`, `test-smoke`, `prometheusrule` and `docs-serve`, runs a parallel `make test`, and prints a summary of failing postgres tests (06c65e5).
- **`.env-example`:** mirrors iam-org-membership's sectioned layout. Adds `APP_NAME` and `OTEL_SERVICE_NAME`, plus the OTel exporter and pool-tuning settings with notes on which library reads each. `PG_BOUNCER_MODE` changes from `false` to `true` to match the chart; both pools force it on regardless.

### Changed — metrics aligned with the Enterprise Platform Observability Standard (gap 46; e578208, 2026-09-28)
- **Tier 1:** the full Canonical `platform_*` set, with the ratified label vocabulary (`queue`, `event_type` bounded to the taxonomy, `reason`, `dependency`, `operation`, `outcome`). Adds `platform_retry_total`, `platform_duplicate_messages_total`, `platform_event_propagation_seconds`, `platform_queue_depth` and `platform_dlq_depth`. `platform_dependency_request_seconds` is relabelled to `{dependency,operation,outcome}` and now also times S3.
- **Labels:** `service="audit-log"` and `domain="iam"` are injected centrally on every series.
- **Tier 2:** `iam_rls_violations_total` is now fed (migration `000010`, `audit_rls_violation_counts()`, exactly once fleet-wide).
- **Tier-3 gauge renames, compatibility period:** `default_partition_rows_total` → `default_partition_rows`, `archive_stalled` → `archive_stalled_partitions`, and `iam_audit_log_dlq_messages_total` → `platform_dlq_depth`. The old names are still emitted, marked deprecated.
- **Registry and CI:** `deploy/observability/metric-registry.yaml` (inventory and label vocabulary), `metric-lint.yaml`, `metrics/registry.go`, and `test/unit/metrics_registry_test.go`. `TestAlerts_ReferenceKnownMetrics` now covers every artifact and bans deprecated names.
- **Artifacts:**
  - alerts migrated to the new names, with new failure-ratio, retry-spike, backlog, dead-lettered and dependency-error alerts;
  - new `recording-rules.yml`; `slo-rules.yml` for ingest lag, propagation, availability and DLQ, with burn-rate alerts;
  - new `dashboard-audit-log.json` and `prometheus-adapter-rule.yaml`;
  - the HPA has an optional `targetQueueDepthPerReplica`;
  - the Helm `PrometheusRule` is generated by `scripts/gen-prometheusrule.py`.
- Runbook, `deploy/observability/README.md`, LLD §11 and §25 (rev 0.26) and the `.claude` docs are updated.

### Changed — platform-library confinement (gaps 43–45; e578208, 2026-09-28)
- **Logs, metrics and traces go only through platform-gincommon (gap 43):**
  - New `internal/adapter/outbound/telemetry` is the single OTel/promhttp seam: `NewTracer`, `TraceID`, `MetricsHandler`, `HTTPErrorLog`, `QuietGin`.
  - `/metrics` serves exactly gincommon's registry.
  - Both roots build the gincommon logger first, so config and job-name errors are logged through it.
  - `SlogStyleLogger` no longer falls back to `log/slog`.
  - net/http error lines are forwarded to the gincommon logger, and gin writes nothing itself.
  - `core/port` imports no vendor package.
  - Enforced by the new `check-observability-confinement.sh` (in `make invariant-lint`).
- **Database only through platform-pgcommon (gap 44):**
  - `test/dbseed` drops its `pgxpool.ParseConfig`.
  - The `arch-lint.sh` database invariant now also scans `cmd/`, and forbids raw `Begin`/`Acquire`, direct `Connect`/`ParseConfig`, `pgconn.PgError` classification in production, hand-built `pgcommon.Config{}`, and `PG_*` reads.
- **Events only through platform-events (gap 45):**
  - Consumers are built by `events.NewSQSConsumer`, so the library owns the SQS client.
  - Every `SQS_*` setting now comes from platform-events `config.LoadSQS` (new `SQS_CONCURRENCY=4`); the service's own reads are removed.
  - The dead-letter threshold is `DeadLetterObserveAt(SQS_MAX_RECEIVE_COUNT)`.
  - Dedup stays keyed on `Envelope.ID` in the single `processed_events` writer.
  - Enforced by `check-forbidden-events-bypass.sh` §4.
- `TestReconcilerBinary_RejectsUnknownJob` now asserts the structured gincommon log line.

### Added — Phase 8: observability & hardening (b64f932, 2026-09-27)
- **D-21:** `cmd/server` exports DB/SQS-derived alert gauges every `OPS_STATS_INTERVAL`, from `audit_ops_stats()` (migration `000009`, aggregate numbers only) plus DLQ depth: `archive_stalled`, `archive_lag_seconds`, `default_partition_rows_total`, `redaction_pending_tasks`, `dlq_messages_total{queue}`.
- **Full LLD §11 Tier-3 set:**
  - write path: ingested, duplicates, unknown, ingest lag, direct-write outcomes;
  - read path: plan-window clamps, archived reads, export lifecycle.
  Caller-supplied label values are bounded.
- **Alerts:** a Helm `PrometheusRule` plus the static `deploy/observability/app-alerts.yml`, 19 rules, each with a `runbook_url`.
- **Runbook:** `docs/runbook.md` covers RB-1..RB-10.
- **Contract tests:** LLD §11 ↔ registry, alerts ↔ metrics, static ↔ Helm, and an AST log-hygiene check.
- **Fixed:** schema-validation errors no longer quote payload values into logs.

### Added — Phase 7: reconciler (c96ad3c, 2026-09-27)
- `reconcile` archives each retained tier to per-tenant `jsonl.gz` parts (SSE-KMS, Object Lock retain-until = max_occurred_at + tier), verifies checksums, the manifest and the lock, and drops the partition only through `audit_drop_partition()` (the AL-INV-9 gate).
- Automatic re-open of dropped months with late rows (`audit_reopen_partition()`, D-19).
- A `sealed` manifest flag with sealed-only archive routing (D-20). Redaction invalidates stale uploaded archives.
- The `processed-events-prune` job, with its CronJob enabled.
- **Fixed:** the reconciler reads partitions through the parent (grants don't extend to partitions); the DLQ wire test was isolated from shared-queue leftovers.

### Added — Phases 5–6: CAT-I2 poller, AL-7, GDPR redaction (612ccd6, 2026-09-26)
- **Poller:** the CAT-I2 `PlanPoller`, stale-if-error, swapping the map only on a `record_versions` change (AL-D15, D-13).
- **AL-7:** `GET /api/v1/internal/audit/events` (mesh-only, no plan clamp; `422 range_too_large`, D-14).
- **Immediate redaction:** `UserDeleted` → a task in the same transaction → `apply_redaction()` (D-1, D-15). `missed` is detected via the manifest's `subject_ids` (D-17) and treated as routine under AL-Q15 Option A.
- **Late rows (D-18):** the `redacted_subjects` ingest-time check, plus the `redaction-retry` and `redaction-sweep` jobs.
- **Fixed:** the redaction task insert uses a target-less `ON CONFLICT` (`audit_app` has INSERT only).

### Added — Phase 4: query + export (9d62133, 2026-09-26)
- **AL-1/AL-2:** a keyset query clamped to the plan window, merging hot rows with archived S3 objects. An oversized archived range becomes a `202` export (D-10, D-12). AL-2 has an archive fallback by id range.
- **AL-3/AL-4:** exports through an in-server worker (`claim_export_job()`, D-2), with SSE-KMS objects and a fresh presigned URL on every poll (D-11).
- Per-object archive manifest `audit_archive_objects` (migration `000006`).

### Added — Phases 0–3 (13c96bd)
- **Phase 3 — bus consumer fleet (LLD §7):**
  - One platform-events consumer per inbound queue.
  - A decode-only Glue codec that validates every payload against the
    producer's registered schema version (AL-D12, §7.3.1).
  - `BuildBusEntry` with the D-8 actor/target rules and the D-9
    truncation marker.
  - Unknown types persisted as `<domain>.unknown` (AL-EVT-4).
  - `tenant_plan_window` projection with a recency guard.
  - Workflow wire-type aliases (D-7).
  - AsyncAPI now lists all 65 consumed messages with their classification.
  - floci + Postgres integration tests covering the whole pipeline,
    including Glue decode and DLQ redrive.
- **Phase 2 — ingest core + direct-write (LLD §5.4, §7.1, §10.3, §17):**
  - The compiled §7.1 taxonomy (72 entry types, CI-checked against the LLD
    §25 text).
  - The §10.3 actor model (AL-D11 anonymous semantics, iam_system sentinel).
  - `IngestService` + `AuditRepository.Append` (ledger + backstop dedup,
    body-tenant RLS binding).
  - `POST /api/v1/internal/audit-entries` (AL-5, 201/200) and
    `…:batch` (AL-6, 207 per-index, D-4), with per-tenant rate limiting
    (D-5, new `INGEST_BATCH_RATE_LIMIT_RPS` / `_BURST`).
  - Direct-write restricted to §7.1 direct-write types (D-6).
  - Producer contract tests for the realm-provisioner and Catalog clients.
- **Phase 1 — schema & migrations (LLD §4, §19):**
  - `000001_schema` (enums, partitioned `audit_events` + DEFAULT, archive
    state, ledger, plan window, export jobs, redaction tasks).
  - `000002_rls` (fail-closed `tenant_isolation`, FORCE RLS, sampled
    violation log).
  - `000003_roles` (least-privilege matrix; `audit_app` =
    INSERT+SELECT on `audit_events`).
  - `000004_triggers` (append-only backstop).
  - `000005_partition_bootstrap` (`audit_ensure_partitions()` definer
    function + current month ±3).
  - `PartitionService` runs at server startup and in the new `reconcile`
    CronJob (enabled in Helm).
  - Postgres-tier tests: RLS Cases 1–4, grant matrix, triggers,
    constraints, partitions, migration round trip.
- Test tiers mirroring iam-org-membership/test:
  - `test/dbseed`: O&M's seed pool.
  - `test/fixtures`: PG15, audit_app/audit_reconciler roles, and floci
    booted with `scripts/init-floci.sh`.
  - `test/postgres`: role separation and tenant-GUC isolation on a reused
    backend (AL-INV-3), migrations idempotent, no outbox tables
    (AL-INV-10).
  - `test/e2e`: the real router over HTTP on Postgres, plus the real
    binaries run as processes (production boot as audit_app, refusing the
    reconciler role, drain on SIGTERM).
  - `test/integration`: floci topology vs LLD §7.1, raw SNS → platform-events
    wire path, DLQ redrive at maxReceiveCount=5, and the pinned D-3
    malformed-envelope behaviour.
  - `test/unit`: black-box consistency checks across the queue catalog,
    AsyncAPI, init-floci.sh, IAM policy, Helm, `.env-example`, migrations,
    the Dockerfile, and the §17/§10.3 constants.
- Test coverage raised to 96.8% merged (unit + postgres + integration); the
  CI gate is back at 95%, matching iam-org-membership.
- Phase 0 scaffolding (LLD §3, §12, §13): `cmd/server` + `cmd/reconciler`
  composition roots, config loading, two DB pools on separate roles
  (`audit_app` RLS-bound with transaction-local `app.tenant_id` GUC binding;
  `audit_reconciler` BYPASSRLS), migration runner, `/healthz` `/readyz`
  `/metrics`, receive-only AsyncAPI skeleton (11 channels), Dockerfile (both
  binaries), Helm chart (per-root Secrets), IRSA policy, floci dev stack.
- CI gates: `go-arch-lint` (§3.2, deny-by-default vendors for the core),
  `check-grants.sh` (AL-INV-1), `check-forbidden-events-bypass.sh`
  (AL-INV-10), `check-asyncapi-receive-only.sh` (AL-EVT-1),
  `check-metric-naming.sh` (§11).
- `.github/` aligned with iam-org-membership: its `ci.yml`,
  `validate-test.yml`, `validate-quality.yml`, `release.yml` and
  `changelog-check.yml` are the base, with only service-specific deltas
  (two binaries, `go_private_token` build secret, `production-data-migrations`
  deploy environment, per-root Helm Secrets, `iam` namespace). Also imported
  its `check-metric-naming.sh` (business.go / tier-label rules),
  `metrics-registry-lint.sh`, `check-outbox-access.sh` (made strict: no outbox
  at all), `dependabot.yml.disabled`, and its governance-template structure.
  Added `make cover-func`, `make pin-base-images` and `.docker-digests`.
- `internal/adapter/outbound/metrics/business.go` (O&M pattern): Tier-1
  `platform_*` consumer/DLQ/dependency collectors and Tier-2
  `iam_rls_violations_total`, with centrally injected tier ConstLabels.

### Fixed — Phases 0–3 (13c96bd)
- **AL-INV-3:** the audit_app pool now forces pgcommon's PgBouncer
  (transaction-local) GUC path. With `PG_BOUNCER_MODE=false` (the dev
  default), pgcommon set `app.tenant_id` session-level in a PrepareConn
  hook, so one tenant's GUC survived COMMIT and leaked to the next checkout
  of that backend. Caught by `test/postgres` TestGUC_*.
- `cmd/reconciler`: `--job` used the global flag set, so a second `run()` in
  one process panicked ("flag redefined"); now a local `FlagSet`.
- `cmd/server`: platform-events / pgmetrics metric init is guarded by
  `sync.Once` (a repeated init panicked on duplicate registration).
