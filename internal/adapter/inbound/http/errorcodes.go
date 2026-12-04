package http

import "github.com/BCBP-SOLUTIONS-FZC-LLC/platform-gincommon/v2/pkg/problem"

// §17 error taxonomy — wire codes (errorCode field, UPPER_SNAKE_CASE) and
// type URIs (type field) for every problem body this service sends.
//
// All names are unexported because they are only needed within this package;
// tests in package http reference them directly.  External callers that need
// to match against an errorCode value should read docs/errors.md.
const (
	// Wire codes — the errorCode field clients branch on.
	codeInvalidRequest          = "INVALID_REQUEST"
	codeMissingIdentityHeaders  = "MISSING_IDENTITY_HEADERS"
	codeInsufficientPermissions = "INSUFFICIENT_PERMISSIONS"
	codeForbiddenPeer           = "FORBIDDEN_PEER"
	codeAuditEntryNotFound      = "AUDIT_ENTRY_NOT_FOUND"
	codeExportNotFound          = "EXPORT_NOT_FOUND"
	codeUnknownEntryType        = "UNKNOWN_ENTRY_TYPE"
	codeInvalidActor            = "INVALID_ACTOR"
	codeMetadataTooLarge        = "METADATA_TOO_LARGE"
	codeBatchTooLarge           = "BATCH_TOO_LARGE"
	codeRangeTooLarge           = "RANGE_TOO_LARGE"
	codeRateLimited             = "RATE_LIMITED"
	codeDependencyUnavailable   = "DEPENDENCY_UNAVAILABLE"
	codeInternalError           = "INTERNAL_ERROR"

	// Type URI base — https://errors.company.com/iam-audit-log
	typeURIBase = problem.DefaultTypeBase + "/iam-audit-log"

	// Type URIs — the type field in every problem body.
	typeURIInvalidRequest          = typeURIBase + "/invalid-request"
	typeURIMissingIdentityHeaders  = typeURIBase + "/missing-identity-headers"
	typeURIInsufficientPermissions = typeURIBase + "/insufficient-permissions"
	typeURIForbiddenPeer           = typeURIBase + "/forbidden-peer"
	typeURIAuditEntryNotFound      = typeURIBase + "/audit-entry-not-found"
	typeURIExportNotFound          = typeURIBase + "/export-not-found"
	typeURIUnknownEntryType        = typeURIBase + "/unknown-entry-type"
	typeURIInvalidActor            = typeURIBase + "/invalid-actor"
	typeURIMetadataTooLarge        = typeURIBase + "/metadata-too-large"
	typeURIBatchTooLarge           = typeURIBase + "/batch-too-large"
	typeURIRangeTooLarge           = typeURIBase + "/range-too-large"
	typeURIRateLimited             = typeURIBase + "/rate-limited"
	typeURIDependencyUnavailable   = typeURIBase + "/dependency-unavailable"
)
