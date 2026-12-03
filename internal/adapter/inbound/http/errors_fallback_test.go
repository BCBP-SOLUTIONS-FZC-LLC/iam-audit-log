package http

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/BCBP-SOLUTIONS-FZC-LLC/platform-gincommon/v2/pkg/gincommon"

	"github.com/BCBP-SOLUTIONS-FZC-LLC/iam-audit-log/internal/core/domain"
	"github.com/BCBP-SOLUTIONS-FZC-LLC/iam-audit-log/internal/core/service"
)

func TestWireCodeAndToProblem_UnregisteredCodeFallsBackToInternal(t *testing.T) {
	unknown := domain.ErrorCode("not_in_registry")
	assert.Equal(t, "INTERNAL_ERROR", wireCode(unknown))
	assert.Equal(t, "UNKNOWN_ENTRY_TYPE", wireCode(domain.ErrUnknownEntryType), "registered codes keep their UPPER_SNAKE wire code")

	p := toProblem(domain.NewError(unknown, "secret detail"))
	assert.Equal(t, http.StatusInternalServerError, p.Status())

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/", nil)
	HandleError(c, domain.NewError(unknown, "secret detail"))
	assert.Equal(t, http.StatusInternalServerError, w.Code)
	assert.NotContains(t, w.Body.String(), "secret detail", "the cause is never sent to the client")
}

type captureLogger struct {
	mu   sync.Mutex
	errs []map[string]any
}

func (l *captureLogger) Debug(string, map[string]any) {}
func (l *captureLogger) Info(string, map[string]any)  {}
func (l *captureLogger) Warn(string, map[string]any)  {}
func (l *captureLogger) Error(_ string, f map[string]any) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.errs = append(l.errs, f)
}

func TestCreateBatch_UnexpectedEntryErrorIsLoggedWithoutPayload(t *testing.T) {
	prev := errorLogger
	t.Cleanup(func() { errorLogger = prev })
	lg := &captureLogger{}

	f := &fakeWriter{batch: []service.BatchResult{{Index: 0, Err: errors.New("db exploded")}}}
	r := NewRouter(RouterConfig{
		GinConfig: gincommon.Config{Domain: "iam", Environment: "test", ServiceName: "iam-audit-log", BuildVersion: "test", Logger: lg},
		Ingest:    NewIngestHandler(f).WithMaxMetadataBytes(8192),
	})
	w := post(t, r, "/api/v1/internal/audit-entries:batch",
		`{"entries":[{"idempotency_key":"e","entry_type":"x","metadata":{"pii":"alice@example.com"}}]}`,
		map[string]string{"Idempotency-Key": "b1"})
	require.Equal(t, http.StatusMultiStatus, w.Code, w.Body.String())

	var resp BatchResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	require.Len(t, resp.Results, 1)
	assert.Equal(t, http.StatusInternalServerError, resp.Results[0].Status)
	assert.Equal(t, "internal error", resp.Results[0].Message, "internal cause never leaks to the caller")

	require.Len(t, lg.errs, 1)
	assert.Equal(t, 0, lg.errs[0]["index"])
	assert.Equal(t, "db exploded", lg.errs[0]["error"])
	for k, v := range lg.errs[0] {
		assert.False(t, strings.Contains(k, "metadata"), "no payload fields in logs")
		if s, ok := v.(string); ok {
			assert.NotContains(t, s, "alice@example.com")
		}
	}
}
