# CLAUDE.md

Guidance for Claude Code working in **`iam-audit-log`**: the Tender Management SaaS platform's compliance system of record. It is a Go service in the IAM subsystem, module `github.com/BCBP-SOLUTIONS-FZC-LLC/iam-audit-log`.

- **Spec:** `docs/lld/iam-lld-audit-log-service.md` (revision table at the top; latest rev 0.55).
- **Build trace, decisions and gaps:** `docs/implementation/BUILD_PLAN.md`.
- Where the LLD and a BUILD_PLAN decision (D-n) disagree, the decision is the implemented behavior, and the LLD note it needs is recorded in BUILD_PLAN §C.

Topic files in this directory: [architecture.md](architecture.md), [database-schema.md](database-schema.md), [api-caching-events.md](api-caching-events.md), [request-flows.md](request-flows.md), [operations.md](operations.md).

## What this service is

A single append-only, tenant-scoped store answering *who did what, to what, when, from where* across every IAM and domain service.

- **Ingests** 14 SNS topics via SQS (one queue each, catch-all except `usage-audit-q`, which takes only the quota types (D-33); at-least-once, deduplicated). It also takes non-bus entries via mesh-only direct-write: AL-5/AL-6 `POST /api/v1/internal/audit-entries[:batch]`.
- **Serves** tenant-admin query and export (AL-1..AL-4) within a plan-gated window, plus a mesh-only provenance read (AL-7).
- **Archives** months past the hot window to S3 (SSE-KMS, Object Lock COMPLIANCE, per-tenant objects). It drops a partition only when it is provably archived, and it applies GDPR redaction to `security_3y` rows.
- **Publishes nothing** (AL-INV-10): no SNS publisher, no outbox.

**Status:** build phases 0–8, the platform-library confinement (gaps 43–45) and the observability standard (gap 46) are complete. Since then (LLD rev 0.34): platform-gincommon/v2 v2.7.0, platform-events/v2 v2.3.0, platform-pgcommon/v2 v2.0.2, Go 1.26.11 (GO-2026-6859 + GO-2026-5932), AWS SDK v2 updated, production-readiness hardening (D-22/D-23), taxonomy additions for Commercial Phase 1 (IAM-7/IAM-8/IAM-11: `billing.token_addon.*` bus + direct-write types, `legal.terms.accepted`, CD-21/CD-17 Commercial domain), Entitlements (`commercial-entitlements`, ns `commercial`) admitted to Helm mesh allow-lists, D-25..D-28 (AL-5/AL-6 admit `commercial-system`, AL-6 `Idempotency-Key` header optional, UPPER_SNAKE per-index codes, `X-Max-Metadata-Bytes`), taxonomy 101 + `api/taxonomy.json` (`config.plan.trial_profile.updated`, CAT-I2 port 8081: release v0.2.0, 2026-11-18), Billing (`commercial-billing`, ns `billing`) admitted, observability governance docs added, CI runs on every branch push, `.claude/` hooks + `invariant-reviewer` and `docs-consistency-reviewer` agents + `add-entry-type` skill added. Since v0.2.0: Billing operator types A-9 (b) / A-10 (c) and `billing.token_addon.refunded` (taxonomy 104), D-30 (automated Commercial bus events as `{service_account, …00c1}`), platform-gincommon/v2 v2.7.0, `contract-checker` agent (LLD rev 0.38). Since v0.3.0: `billing.trial_addon_cap.changed` (Billing B-O18, BL-OQ-31; taxonomy 105, LLD rev 0.39); D-31 (no cross-tenant read for Billing). Since v0.4.0: every `tender.events` type registered (Tender TND-Q7; taxonomy 152, LLD rev 0.40). Since v0.5.0: Entitlements `billing.token_addon.expiry_deferred` / `shortfall_resolved` / `config.trial_assignment.set`, Usage & Metering admitted to AL-5 + `commercial.usage.corrected`, D-33 `usage-audit-q` filter, `tenant_entitlements_changed` wire mapping (taxonomy 156, LLD rev 0.45), `deploy/monitoring` renamed `deploy/observability`. Since v0.6.0: security and production hardening (migration 000012, mesh AL-7 reader split, egress values, consumer restart), Go 1.27.4, platform-gincommon v2.8.0 / platform-events v2.4.0 / platform-pgcommon v2.1.0, PostgreSQL 19 in dev/tests, debian13 runtime, merged coverage 98.1% (gate 98%). **Released as v0.7.0 (2026-12-04; first published release v0.1.1, 2026-11-16), not deployed** (the release deploy gate is opt-in via `vars.DEPLOY_GATE_ENABLED`, D-29). The `v0.1.0` tag has no published release: its run failed in the release scripts, and every release job runs `.github/scripts` from the tag's checkout, so a script fix always needs a new tag. Remaining deploy prerequisites are in `docs/implementation/RELEASE_CHECKLIST.md`. **Unreleased since v0.7.0:** Go 1.27.5, the library upgrade, D-34 LLM queues, Notification and token-issuer admissions (D-35, taxonomy 185) and D-36 (migration 000013, caller bindings; LLD rev 0.55).

## Binding rules

Invariants (LLD §2.4; the test map is BUILD_PLAN §B):
- **AL-INV-1** — `audit_app` has exactly INSERT+SELECT on `audit_events`; a trigger rejects UPDATE/DELETE from anyone but `audit_reconciler`.
- **AL-INV-2** — one write path, `AuditWriter.Append`, for the bus and direct-write.
- **AL-INV-3** — tenant isolation by FORCE RLS with a fail-closed `app.tenant_id` GUC. It is bound only transaction-locally, and the app pool forces PgBouncer mode.
- **AL-INV-4** — dedup: the `processed_events` ledger plus the `uq_audit_events_source_id` backstop.
- **AL-INV-5** — provenance columns are NOT NULL.
- **AL-INV-6** — the retention tier is derived from `entry_type`; durations are compiled constants.
- **AL-INV-7** — redaction never touches `compliance_7y` (e.g. `legal.terms.accepted`, the owner's terms acceptance: actor, ip_address, user_agent and metadata all survive erasure).
- **AL-INV-8** — the plan window is a service-layer clamp and never shortens storage.
- **AL-INV-9** — a partition is dropped only when every retained tier is verified (`audit_drop_partition()`).
- **AL-INV-10** — no publisher or outbox. The one SQS writer is platform-events' DLQ publisher, wired once in `cmd/server/main.go` for `WithDLQForwarding` (D-22); it moves poison messages to their queue's own DLQ and never publishes an event.
- **AL-INV-11** — a caller-supplied tier is ignored.
- **AL-INV-12** — redact on consume, and refuse to archive a partition with a pending redaction.

Platform-library confinement (each rule is a CI gate in `make ci`):

| Concern | Only through | Enforced by |
|---|---|---|
| Logs, metrics, traces | platform-gincommon/v2 v2.13.1. Nothing imports OTel or promhttp; `internal/adapter/outbound/telemetry` only wraps gincommon's `NewSpanTracer` / `SpanTraceID` / `MetricsHandler` (gap 43). Metrics: Tier 1/2 via `NewShared*Vec`, Tier 3 via `gincommon.NewCounterVec`/`NewGauge`/`NewHistogramVec`. | `.github/scripts/check-observability-confinement.sh` |
| DB connection, config, operations | platform-pgcommon/v2 v2.2.1: `NewPool`, `ConfigFromEnv`, `RunInTx*`, `Is*`, `pkg/migrate` (gap 44) | `arch-lint.sh` database invariant |
| Events, SQS config, dedup | platform-events/v2 v2.7.0: `NewSQSConsumer`, `config.LoadSQS`; dedup keyed on `Envelope.ID` (gap 45) | `check-forbidden-events-bypass.sh` |

Other gates: `.go-arch-lint.yml` (the core is vendor-free), `check-grants.sh`, `check-asyncapi-receive-only.sh`, `check-metric-naming.sh`, `metrics-registry-lint.sh`, `metricslint.sh` (`make metrics-lint`), and the contract tests in `test/unit` (Helm: per-root secrets, the mesh `AuthorizationPolicy` + NetworkPolicy caller allow-list; IAM least privilege; alert `runbook_url` anchors).

Internal-route identity (D-23): `/api/v1/internal/*` trusts the `iam-system` role header (and `commercial-system` on AL-5/AL-6, D-25; `notification-system` on AL-5 only, for `config.tenant_setting.changed`, `email.suppression_removed` and `config.integration.*` only, else 403, rev 0.49) only because the chart's Istio `AuthorizationPolicy` (`deploy/helm/templates/mesh.yaml`) admits only the listed caller principals. Never widen `networkPolicy.internalCallers` to the whole namespace or drop the policy; `APP_ENV=prod` refuses to render without it. Each AL-5/AL-6 principal is also bound to its role and `source_service` (`INTERNAL_CALLER_BINDINGS`, D-36), so a new writer needs a `mesh.authorizationPolicy.callerBindings` entry.

## Common commands

```bash
make setup                      # .env from .env-example + git hooks
make docker-up / docker-down    # local Postgres (5548) + floci (4573)
make run                        # cmd/server (sources .env)
make run-reconciler JOB=<name>  # reconcile | redaction-retry | redaction-sweep | processed-events-prune
make test-unit                  # no Docker
make test-postgres              # testcontainers PG19: RLS, grants, partitions, repositories
make test-integration           # floci SQS/Glue/S3 + PG: consumer fleet, reconciler
make test-e2e                   # HTTP e2e, real binaries (E2E_BINARY_DIR=$PWD/bin reuses make build output, as CI's e2e job does)
make test-ci                    # unit + postgres + integration, -race, merged coverage (gate 98%)
make lint / arch-lint / invariant-lint / fmt-check / vet
make swag / swag-check          # docs/swagger
make metrics-lint               # gincommon metricslint (scrape, refs) + inventory drift
make metrics-inventory          # regenerate docs/observability/metric-registry.md
make ci                         # tidy fmt-check vet lint arch-lint invariant-lint metrics-lint test-ci build
```

`make test-ci` plus `make test-e2e` together take more than 10 minutes, so run them in the background. Run only one `make test-ci` per working tree at a time: concurrent runs write the same `.coverage/*.out` files and corrupt the merged profile (use a second worktree instead).

## Layout

```
cmd/server, cmd/reconciler (+ jobs/)  composition roots (one DB role each)
internal/core/{domain,port,service}   hexagonal core; domain is stdlib-only, port has no vendor deps
internal/adapter/inbound/{http,consumer}
internal/adapter/outbound/{postgres,s3,glue,catalog,metrics,telemetry}
internal/config                       env → typed config (library-owned PG_*/SQS_*/OTEL_* excluded)
api/                                  asyncapi.yaml (receive-only) + embedded specs
deploy/{helm,iam,observability}       chart (incl. mesh.yaml, NetworkPolicy), IRSA policy, alert/SLO rules + metric registry (PrometheusRule mirror)
docs/{lld,implementation,observability,runbook.md,swagger}
test/{unit,postgres,integration,e2e,fixtures,dbseed}
```

## Conventions

- **Layers:** `.go-arch-lint.yml`. Adapters never import each other, and only `cmd/*` wires them together.
- **Errors:** the §17 codes live in `internal/core/domain/errors.go`, rendered by `inbound/http/errors.go`. A new code needs tests in both `domain/errors_test.go` and `test/unit/domain_contract_test.go`.
- **Logging:** IDs only, never `metadata` or payload. `TestLogHygiene_NoPayloadFields` enforces a denylist.
- **DB roles:** `cmd/server` uses only `audit_app` (plus the migrator DSN for startup migrations); `cmd/reconciler` uses only `audit_reconciler`.
- **Definer functions:** anything a role can't do by grant goes through a narrow SECURITY DEFINER function, e.g. partition DDL, the export claim, redaction, the drop/re-open gate and ops stats. `app_tenant_id` / RLS helpers are separate.
- **jsonb binding:** bind as `string`, never `[]byte` (PgBouncer mode, gap 28).
- **Decisions:** D-1..D-36 live in BUILD_PLAN §C, and each has a date and "user" when the user chose it. Don't invent behavior; if the spec is silent, raise a gap and ask.

### How to add…

- **An entry_type:** add a row in `domain/taxonomy.go` (tier included), the matching message in `api/asyncapi.yaml` (bus types only), an LLD §7.1 row and the §25 frozen-vocabulary line, then run `make taxonomy-json` and commit `api/taxonomy.json` (read by platform-audit; `TestTaxonomyExport_MatchesCode` fails while stale). `test/unit/taxonomy_contract_test.go` parses the LLD. A `usage.events` type also goes into the `usage-audit-q` filter in `config.InboundQueues` and `scripts/init-floci.sh`, plus the RELEASE_CHECKLIST Terraform policy (D-33).
- **A producer for a producer-restricted direct-write type:** a taxonomy row's `producers` list (`legal.terms.accepted` → `termsAcceptedProducers`, today `iam-realm-provisioner`; `config.group_mapping.purged` → `groupMappingPurgedProducers`, `iam-group-mapping`) is the closed set of `source_service` values AL-5/AL-6 accept it from; anything else is 422 `unknown_entry_type`. A future terms re-acceptance flow (e.g. `iam-org-membership`) is one entry in that list, plus the Helm internal-caller lists and `callerBindings` if missing, plus the LLD §7.1 note.
- **A metric** (Enterprise Platform Observability Standard, LLD §11):
  - Pick the tier by the decision tree. A new `platform_*` or `iam_*` name needs registry ratification first (standard rules 11–12), so default to Tier-3 `iam_audit_log_*`.
  - Register it in `buildCollectors` (`internal/adapter/outbound/metrics/business.go`) with `must(gincommon.NewCounterVec/NewCounter/NewGauge/NewHistogramVec(...))` (Tier 3) or `gincommon.NewShared*Vec` (registry names). gincommon injects `domain`/`service`/`environment`; never set them at a call site. Bound every label value; never use tenant, user, request or event ids as labels.
  - Add it to `deploy/observability/metric-registry.yaml` (shared names also to `registry.go`) and give it an LLD §11 row. `TestMetricRegistry_*` and `TestMetrics_LLDTier3Registered` check this.
  - Record a sample in `gatherAll` (`test/unit/metrics_registry_test.go`), then run `make metrics-inventory` and commit `docs/observability/metric-registry.md` (`make metrics-lint` fails when it is stale). An alert also gets an entry in `docs/observability/runbooks.md`.
  - To rename, keep the old name as `status: deprecated` with `replaced_by`/`sunset`, emit both, and move every rule, SLO, dashboard and HPA reference in the same change; CI rejects references to deprecated names. (Nothing has been deployed yet, so the gap-46 twins were removed outright; record any rename in `docs/observability/migration.md`.)
- **An alert, recording rule or SLO:** edit `deploy/observability/{app-alerts,recording-rules,slo-rules}.yml`, then run `make prometheusrule` (`scripts/gen-prometheusrule.py`) to regenerate the Helm `PrometheusRule` (a test keeps them identical). Every alert needs an absolute `runbook_url` (`https://github.com/BCBP-SOLUTIONS-FZC-LLC/iam-audit-log/blob/main/docs/...#<heading-slug>`) that `TestAlerts_RunbookURLsResolve` can resolve, and an entry in `docs/observability/runbooks.md`.
- **A migration:** use the next `NNNNNN_name.{up,down}.sql` under `internal/adapter/outbound/postgres/migrations/`. Bump the version in `test/postgres/migrations_test.go`, and put grants in guarded `DO $$ … $$` blocks.
- **A reconciler job:** write the function in `cmd/reconciler/jobs`, register it in `Registry()`, and add a Helm `cronjobs` entry. Update the registry test and `test/unit/deploy_contract_test.go`. The run is serialized per job name by `reconciler_job_lease` automatically.
- **An env var:** add it to `internal/config` (with validation), `.env-example`, the Helm `env` / `serverEnv` / `reconcilerEnv`, the README table and LLD §12. A variable a platform library reads goes in Helm only, never read by this repo.

## Testing notes

- **Shared floci:** the integration package shares one floci per run (`test/integration/harness_test.go`). A test that asserts on a queue or DLQ must purge it first and filter to its own event ids.
- **Postgres tests** seed as superuser through `test/dbseed`, which wraps `pgcommon`.
- **Archived objects:** manifest seeds representing archived data need `sealed=true`.
- **Coverage:** merged coverage is 98.1% against a 98% gate.
- **One metrics identity per process:** gincommon rejects a second `domain`/`service`/`environment`. A test needing `APP_ENV=prod` wraps its body in `if !fixtures.InOwnProcess(t) { return }`; the child forwards `-test.gocoverdir` so its coverage counts.
- **Slow / loaded hosts:** the postgres package takes 6–7 min under `-race` (`TEST_POSTGRES_TIMEOUT`, 1500 s). The floci fixture waits 360 s for `init-floci.sh` (floci kills the init hook after FLOCI_INIT_HOOKS_TIMEOUT_SECONDS=300 and then the registries never appear), and the Postgres fixture waits for the published port and retries; `init-floci.sh did not finish` or `port "5432/tcp" not found` means a saturated Docker host, not a code failure.
