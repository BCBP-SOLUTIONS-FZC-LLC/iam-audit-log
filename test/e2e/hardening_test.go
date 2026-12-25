//go:build e2e

package e2e_test

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Production-hardening behavior over real HTTP and Postgres (D-36).
func TestHardening_DirectWriteAndQuery(t *testing.T) {
	e := newE2EEnv(t)
	entry := func(entryType, occurred, metadata string) string {
		return `{"tenant_id":"` + tenantA + `","entry_type":"` + entryType + `","action":"update",` +
			`"actor":{"type":"user","id":"` + adminUser + `"},"occurred_at":"` + occurred + `",` +
			`"source_service":"iam-org-membership","source_event_type":"X","metadata":` + metadata + `}`
	}
	post := func(key, body string) (int, string) {
		code, _, resp := e.do(t, reqOpts{method: http.MethodPost, path: "/api/v1/internal/audit-entries",
			body: body, headers: issuerHeaders(tenantA, key)})
		return code, resp
	}
	now := time.Now().UTC().Format(time.RFC3339)

	// A producer cannot mark its own row as already redacted, and a large
	// integer keeps every digit.
	key := uuid.NewString()
	code, resp := post(key, entry("config.tenant_setting.changed", now, `{"_redacted":true,"n":9007199254740993}`))
	require.Equal(t, http.StatusCreated, code, resp)
	got := decodeEntry(t, resp)
	assert.NotContains(t, string(got.Metadata), "_redacted")
	assert.Contains(t, string(got.Metadata), "9007199254740993")

	// The same key for a different entry is refused, not answered as a replay.
	code, resp = post(key, entry("config.idp.changed", now, `{}`))
	assert.Equal(t, http.StatusBadRequest, code, resp)
	assert.Contains(t, resp, "already used")

	future := time.Now().Add(48 * time.Hour).UTC().Format(time.RFC3339)
	code, resp = post(uuid.NewString(), entry("config.idp.changed", future, `{}`))
	assert.Equal(t, http.StatusBadRequest, code, resp)
	assert.Contains(t, resp, "future")

	types := strings.TrimSuffix(strings.Repeat("user.updated,", 101), ",")
	code, _, resp = e.do(t, reqOpts{path: "/api/v1/audit/events?entry_type=" + types, headers: adminHeaders(tenantA)})
	assert.Equal(t, http.StatusBadRequest, code, resp)
}
