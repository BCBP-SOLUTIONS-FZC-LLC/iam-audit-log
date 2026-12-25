//go:build e2e

package e2e_test

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Producer contract for platform-token-issuer (D-35, LLD rev 0.54): the shapes
// its outbox (internal/adapter/outbound/postgres/audit.go) and exception relay
// (exception_events.go) send through platform-audit v0.1.4, with the library's
// default iam-system caller headers.

const tokenIssuer = "platform-token-issuer"

type tokenEntry struct {
	entryType, action, sourceEventType, tenant, actor, metadata string
}

func tokenEntries() []tokenEntry {
	const (
		system = `{"type":"iam_system","id":"` + systemActor + `"}`
		user   = `{"type":"user","id":"` + adminUser + `"}`
		req    = `{"request_id":"7f3c2d1e-9a8b-4c5d-8e7f-0a1b2c3d4e5f","caller":"spiffe://cluster.local/ns/tender/sa/tender-api",`
		exc    = `{"exception_id":"7f3c2d1e-9a8b-4c5d-8e7f-0a1b2c3d4e5f","workload":"spiffe://cluster.local/ns/tender/sa/tender-api",` +
			`"audience":"tender-api","scopes":["tender:read"],"purpose":"export","approved_by":"cfo","approval_ref":"APR-1",` +
			`"max_ttl_seconds":300,"valid_from":"2026-12-20T10:00:00+00:00","expires_at":"2026-12-27T10:00:00+00:00"`
		deny = `{"changed_by":"ops@example.com","reason":"incident","version":2}`
	)
	return []tokenEntry{
		{"iam.token.issued", "issue", "token_request", tenantA, user,
			req + `"grant":"user","audience":"tender-api","requested_scopes":["tender:read"],"granted_scopes":["tender:read"],"outcome":"issued","reason":"","policy_version":"1","kid":"platform-token:1"}`},
		// A refusal before any tenant or user is known: nil slices are JSON null.
		{"iam.token.refused", "refuse", "token_request", platformTen, system,
			req + `"grant":"system","audience":"tender-api","requested_scopes":["tender:read"],"granted_scopes":null,"outcome":"refused","reason":"unknown_caller","policy_version":"1","kid":"","suppressed":3,"requested_tenant_id":"` + tenantB + `"}`},
		{"iam.token.exception_granted", "grant", "exception_change", tenantA, system, exc + `}`},
		{"iam.token.exception_revoked", "revoke", "exception_change", tenantA, system, exc + `,"revoked_by":"cfo"}`},
		{"iam.token.exception_deny_set", "deny", "exception_change", platformTen, system, deny},
		{"iam.token.exception_deny_cleared", "allow", "exception_change", platformTen, system, deny},
	}
}

func (c tokenEntry) body(source, extra string) string {
	return `{"tenant_id":"` + c.tenant + `","entry_type":"` + c.entryType + `","action":"` + c.action + `",` +
		`"actor":` + c.actor + `,"occurred_at":"2026-12-25T10:00:00.123456Z","source_service":"` + source + `",` +
		`"source_event_type":"` + c.sourceEventType + `",` + extra + `"metadata":` + c.metadata + `}`
}

func issuerHeaders(tenant, key string) map[string]string {
	h := map[string]string{
		"Content-Type": "application/json",
		"x-user-id":    systemActor, "x-tenant-id": tenant, "x-tenant-roles": "iam-system",
	}
	if key != "" {
		h["Idempotency-Key"] = key
	}
	return h
}

func TestProducerContract_TokenIssuer_AL5(t *testing.T) {
	e := newE2EEnv(t)
	for _, c := range tokenEntries() {
		h := issuerHeaders(c.tenant, uuid.NewString())
		opts := reqOpts{method: http.MethodPost, path: "/api/v1/internal/audit-entries", body: c.body(tokenIssuer, ""), headers: h}
		code, _, resp := e.do(t, opts)
		require.Equal(t, http.StatusCreated, code, "%s: %s", c.entryType, resp)
		got := decodeEntry(t, resp)
		assert.Equal(t, c.tenant, got.TenantID, c.entryType)
		assert.Equal(t, "compliance_7y", got.RetentionTier, c.entryType)
		assert.JSONEq(t, c.metadata, string(got.Metadata), c.entryType)

		code, _, resp = e.do(t, opts)
		assert.Equal(t, http.StatusOK, code, "%s replay: %s", c.entryType, resp)
	}
}

// The serving pod delivers with AL-6 (audit.batch: true), one tenant a call.
func TestProducerContract_TokenIssuer_AL6(t *testing.T) {
	e := newE2EEnv(t)
	c := tokenEntries()[0]
	item := func(source, entryType string) string {
		x := c
		x.entryType = entryType
		return x.body(source, `"idempotency_key":"`+uuid.NewString()+`",`)
	}
	body := `{"entries":[` + item(tokenIssuer, "iam.token.issued") + `,` +
		item("iam-org-membership", "iam.token.issued") + `,` +
		item(tokenIssuer, "invitation.created") + `]}`
	code, _, resp := e.do(t, reqOpts{method: http.MethodPost, path: "/api/v1/internal/audit-entries:batch", body: body, headers: issuerHeaders(tenantA, "")})
	require.Equal(t, http.StatusMultiStatus, code, resp)
	var out struct {
		Results []struct {
			Status int    `json:"status"`
			Code   string `json:"code"`
		} `json:"results"`
	}
	require.NoError(t, json.Unmarshal([]byte(resp), &out))
	require.Len(t, out.Results, 3)
	assert.Equal(t, http.StatusCreated, out.Results[0].Status)
	for _, r := range out.Results[1:] {
		assert.Equal(t, http.StatusUnprocessableEntity, r.Status)
		assert.Equal(t, "UNKNOWN_ENTRY_TYPE", r.Code)
	}
}

func TestProducerContract_TokenIssuer_Rejected(t *testing.T) {
	e := newE2EEnv(t)
	post := func(body string, h map[string]string) (int, string) {
		code, _, resp := e.do(t, reqOpts{method: http.MethodPost, path: "/api/v1/internal/audit-entries", body: body, headers: h})
		return code, resp
	}
	for _, c := range tokenEntries() {
		for _, source := range []string{"iam-org-membership", "iam-token-service"} {
			code, resp := post(c.body(source, ""), issuerHeaders(c.tenant, uuid.NewString()))
			assert.Equal(t, http.StatusUnprocessableEntity, code, "%s from %s: %s", c.entryType, source, resp)
		}
	}
	// The issuer may write nothing else: restricted, unrestricted, the
	// library's own delivery types, or a bus type.
	for _, et := range []string{
		"invitation.created", "security.cross_tenant_access", "legal.terms.accepted",
		"config.audit_delivery.purged", "serviceaccount.credential.issued", "iam.token.unheard_of",
	} {
		c := tokenEntries()[0]
		c.entryType = et
		code, resp := post(c.body(tokenIssuer, ""), issuerHeaders(tenantA, uuid.NewString()))
		assert.Equal(t, http.StatusUnprocessableEntity, code, "%s: %s", et, resp)
	}
	// A caller without a writer role is refused before the body is read.
	c := tokenEntries()[0]
	h := issuerHeaders(tenantA, uuid.NewString())
	h["x-tenant-roles"] = "tenant_admin"
	h["x-user-id"] = adminUser
	code, resp := post(c.body(tokenIssuer, ""), h)
	assert.Equal(t, http.StatusForbidden, code, resp)
}

// Exception keys are "exception-event-<id>", not namespaced: the same key for
// another tenant is refused rather than aliased to the first tenant's entry.
func TestProducerContract_TokenIssuer_ReusedRelayKey(t *testing.T) {
	e := newE2EEnv(t)
	c := tokenEntries()[2]
	post := func(tenant string) (int, string) {
		c.tenant = tenant
		code, _, resp := e.do(t, reqOpts{method: http.MethodPost, path: "/api/v1/internal/audit-entries",
			body: c.body(tokenIssuer, ""), headers: issuerHeaders(tenant, "exception-event-1")})
		return code, resp
	}
	code, resp := post(tenantA)
	require.Equal(t, http.StatusCreated, code, resp)
	code, resp = post(tenantB)
	assert.Equal(t, http.StatusBadRequest, code, resp)
}
