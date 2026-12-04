package http

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/BCBP-SOLUTIONS-FZC-LLC/platform-gincommon/v2/pkg/problem"
)

// TestErrorCodes_TypeURIsMatchRegistry verifies that every type URI constant in
// errorcodes.go matches the URI produced by its registered problem.Type entry.
// This pins the constants to the registry so a slug rename in one place but not
// the other is caught at test time.
func TestErrorCodes_TypeURIsMatchRegistry(t *testing.T) {
	base := problem.DefaultTypeBase
	pairs := []struct {
		constURI    string
		registryURI string
	}{
		{typeURIInvalidRequest, typeInvalidRequest.URI(base)},
		{typeURIMissingIdentityHeaders, typeMissingIdentityHeaders.URI(base)},
		{typeURIInsufficientPermissions, typeInsufficientPermissions.URI(base)},
		{typeURIForbiddenPeer, typeForbiddenPeer.URI(base)},
		{typeURIAuditEntryNotFound, typeAuditEntryNotFound.URI(base)},
		{typeURIExportNotFound, typeExportNotFound.URI(base)},
		{typeURIUnknownEntryType, typeUnknownEntryType.URI(base)},
		{typeURIInvalidActor, typeInvalidActor.URI(base)},
		{typeURIMetadataTooLarge, typeMetadataTooLarge.URI(base)},
		{typeURIBatchTooLarge, typeBatchTooLarge.URI(base)},
		{typeURIRangeTooLarge, typeRangeTooLarge.URI(base)},
		{typeURIRateLimited, typeRateLimited.URI(base)},
		{typeURIDependencyUnavailable, typeDependencyUnavailable.URI(base)},
	}
	for _, p := range pairs {
		assert.Equal(t, p.registryURI, p.constURI, "typeURI constant does not match the registered Type slug")
	}
}

// TestErrorCodes_WireCodesMatchRegistry verifies that every code constant matches
// the Code field of its registered problem.Type entry.
func TestErrorCodes_WireCodesMatchRegistry(t *testing.T) {
	pairs := []struct {
		constCode    string
		registryCode string
	}{
		{codeInvalidRequest, typeInvalidRequest.Code},
		{codeMissingIdentityHeaders, typeMissingIdentityHeaders.Code},
		{codeInsufficientPermissions, typeInsufficientPermissions.Code},
		{codeForbiddenPeer, typeForbiddenPeer.Code},
		{codeAuditEntryNotFound, typeAuditEntryNotFound.Code},
		{codeExportNotFound, typeExportNotFound.Code},
		{codeUnknownEntryType, typeUnknownEntryType.Code},
		{codeInvalidActor, typeInvalidActor.Code},
		{codeMetadataTooLarge, typeMetadataTooLarge.Code},
		{codeBatchTooLarge, typeBatchTooLarge.Code},
		{codeRangeTooLarge, typeRangeTooLarge.Code},
		{codeRateLimited, typeRateLimited.Code},
		{codeDependencyUnavailable, typeDependencyUnavailable.Code},
	}
	for _, p := range pairs {
		assert.Equal(t, p.registryCode, p.constCode, "code constant does not match the registered Type Code field")
	}
}
