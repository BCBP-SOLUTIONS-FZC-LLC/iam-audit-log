# IAM Audit Log — Error Code Catalog

All error responses use `Content-Type: application/problem+json` (RFC 9457).  
The wire format is owned by `platform-gincommon`; this service defines only the codes and type URIs below.

Type URI base: `https://errors.company.com/iam-audit-log`

## Service error codes

| `errorCode` | HTTP status | `type` URI | Meaning |
|---|---|---|---|
| `INVALID_REQUEST` | 400 | `.../invalid-request` | Malformed JSON body, missing required field, parameter out of range, oversized body, missing or too-long `Idempotency-Key`. |
| `MISSING_IDENTITY_HEADERS` | 401 | `.../missing-identity-headers` | Gateway identity headers (`x-tenant-id`, `x-user-id`, `x-tenant-roles`) are absent or not parseable as expected types (UUID, role list). |
| `INSUFFICIENT_PERMISSIONS` | 403 | `.../insufficient-permissions` | Caller is authenticated but does not hold `tenant_admin` or `tenant_owner` on the query routes (AL-1..AL-4). |
| `FORBIDDEN_PEER` | 403 | `.../forbidden-peer` | Mesh-only internal routes (`/api/v1/internal/*`) require the `iam-system` role (or `commercial-system` on AL-5/AL-6; `notification-system` on AL-5 for `config.tenant_setting.changed` only); any other peer is rejected. |
| `AUDIT_ENTRY_NOT_FOUND` | 404 | `.../audit-entry-not-found` | No audit entry with the requested id exists within the caller's tenant and plan window (AL-2). |
| `EXPORT_NOT_FOUND` | 404 | `.../export-not-found` | No export job with the requested id exists within the caller's tenant (AL-4). |
| `UNKNOWN_ENTRY_TYPE` | 422 | `.../unknown-entry-type` | The `entry_type` supplied on AL-5/AL-6 is not in the taxonomy, or the caller's `source_service` is not in the type's producer allow-list. |
| `INVALID_ACTOR` | 422 | `.../invalid-actor` | The `actor` object is missing required fields or contains a malformed UUID / unknown `actor_type`. |
| `METADATA_TOO_LARGE` | 422 | `.../metadata-too-large` | The serialised `metadata` object exceeds `MAX_METADATA_BYTES` (default 8 KiB). The effective limit is advertised in the `X-Max-Metadata-Bytes` response header on every AL-5/AL-6 response (D-28). |
| `BATCH_TOO_LARGE` | 422 | `.../batch-too-large` | The AL-6 batch contains more than `MAX_INGEST_BATCH` entries (default 500). |
| `RANGE_TOO_LARGE` | 422 | `.../range-too-large` | The AL-7 provenance query spans an archived range that exceeds `ARCHIVE_SYNC_MAX_ROWS` / `ARCHIVE_SYNC_MAX_BYTES`; narrow the `from`/`to` window (D-14). |
| `RATE_LIMITED` | 429 | `.../rate-limited` | Per-tenant export rate limit exceeded (AL-3, §10.5) or AL-6 batch rate limit exceeded (D-5). Retry after the number of seconds in the `Retry-After` response header. |
| `DEPENDENCY_UNAVAILABLE` | 503 | `.../dependency-unavailable` | A downstream dependency (database, S3) is unreachable or returned a connectivity-class error. Retry with exponential back-off. |

## Platform-managed codes

The following codes are produced by `platform-gincommon` itself and may appear on any route:

| `errorCode` | HTTP status | Trigger |
|---|---|---|
| (none; `title: "Internal Server Error"`) | 500 | Unexpected error or unhandled panic — no internal detail is exposed. |
| (none; `title: "Not Found"`) | 404 | No route matches the requested path. |
| (none; `title: "Method Not Allowed"`) | 405 | A route exists for the path but not for the requested HTTP method. |
| `REQUEST_TIMEOUT` | 503 | The 30-second per-request deadline was exceeded. |

## Notes

- The `traceId` and `tenantId` fields are injected by `platform-gincommon` from the active span and gateway identity; services never set them manually.
- 5xx responses never include stack traces, SQL, internal hostnames or wrapped error strings in the `detail` field.
- Cross-tenant access attempts return `FORBIDDEN_PEER` (internal routes) or `INSUFFICIENT_PERMISSIONS` (public routes) — never a 404 that would leak existence.
- Error codes are defined as package-level constants in `internal/adapter/inbound/http/errorcodes.go`.
