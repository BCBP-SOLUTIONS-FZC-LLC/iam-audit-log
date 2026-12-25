package http

import (
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/BCBP-SOLUTIONS-FZC-LLC/iam-audit-log/internal/core/domain"
	"github.com/BCBP-SOLUTIONS-FZC-LLC/iam-audit-log/pkg/requestctx"
)

func TestEnforceCallerBinding(t *testing.T) {
	gin.SetMode(gin.TestMode)
	const writer = "cluster.local/ns/notification/sa/notification-api"
	bindings := map[string]domain.CallerBinding{
		writer: {Roles: []string{requestctx.RoleNotificationSystem}, Sources: []string{"notification-api"}},
	}
	self := "By=spiffe://cluster.local/ns/iam/sa/audit;Hash=ab;URI=spiffe://" + writer
	forged := "URI=spiffe://" + writer + ",By=spiffe://x;URI=spiffe://cluster.local/ns/other/sa/other"

	for name, tc := range map[string]struct {
		xfcc, role string
		allowed    bool
	}{
		"bound caller":                    {self, requestctx.RoleNotificationSystem, true},
		"client element before sidecar's": {forged, requestctx.RoleNotificationSystem, false},
		"role outside the binding":        {self, requestctx.RoleSystem, false},
		"no mesh identity":                {"", requestctx.RoleNotificationSystem, false},
	} {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest("POST", "/", nil)
		if tc.xfcc != "" {
			c.Request.Header.Set(xfccHeader, tc.xfcc)
		}
		c.Request = c.Request.WithContext(requestctx.WithContext(c.Request.Context(), &requestctx.RequestContext{
			TenantID: uuid.New(), Roles: []string{tc.role},
		}))
		EnforceCallerBinding(bindings)(c)
		if got := !c.IsAborted(); got != tc.allowed {
			t.Errorf("%s: allowed = %v, want %v", name, got, tc.allowed)
		}
		if tc.allowed && (!sourceAllowed(c, "notification-api") || sourceAllowed(c, "iam-org-membership")) {
			t.Errorf("%s: sources not bound", name)
		}
	}
}

func TestTenantRateLimiter_Evicts(t *testing.T) {
	l := NewTenantRateLimiter(1, 1)
	for i := range maxBuckets + 1 {
		l.bucket(strconv.Itoa(i)) // idle (full) buckets are dropped at the cap
	}
	if n := len(l.buckets); n != 1 {
		t.Errorf("idle eviction left %d buckets", n)
	}
	l = NewTenantRateLimiterPerMinute(1, 1)
	for i := range maxBuckets + 1 {
		l.Allow(strconv.Itoa(i)) // none idle: the map is reset
	}
	if n := len(l.buckets); n != 1 {
		t.Errorf("reset left %d buckets", n)
	}
}

// A writer outside its binding is refused on AL-5 and, for the whole batch,
// on AL-6.
func TestIngest_SourceOutsideBinding(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewIngestHandler(nil)
	for name, tc := range map[string]struct {
		body   string
		handle gin.HandlerFunc
	}{
		"AL-5": {`{"source_service":"other"}`, h.CreateEntry},
		"AL-6": {`{"entries":[{"source_service":"mine"},{"source_service":"other"}]}`, h.CreateBatch},
	} {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest("POST", "/", strings.NewReader(tc.body))
		c.Set(boundSourcesKey, []string{"mine"})
		tc.handle(c)
		if w.Code != 403 {
			t.Errorf("%s: status %d, want 403", name, w.Code)
		}
	}
}

// With no bindings (local dev) the check is off; a bound caller with no
// request identity is still refused.
func TestEnforceCallerBinding_Edges(t *testing.T) {
	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest("POST", "/", nil)
	EnforceCallerBinding(nil)(c)
	if c.IsAborted() || !sourceAllowed(c, "anything") {
		t.Error("no bindings must not restrict")
	}
	c.Request.Header.Set(xfccHeader, `URI="spiffe://p";By=x`)
	EnforceCallerBinding(map[string]domain.CallerBinding{"p": {}})(c)
	if !c.IsAborted() {
		t.Error("a caller without a request identity must be refused")
	}
}
