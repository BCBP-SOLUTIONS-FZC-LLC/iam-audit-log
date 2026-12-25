package http

import (
	"sync"

	"github.com/gin-gonic/gin"
	"golang.org/x/time/rate"

	"github.com/BCBP-SOLUTIONS-FZC-LLC/iam-audit-log/internal/core/domain"
	"github.com/BCBP-SOLUTIONS-FZC-LLC/iam-audit-log/pkg/requestctx"
)

// maxBuckets bounds the limiter map: the key is a caller-supplied tenant id.
const maxBuckets = 10000

// TenantRateLimiter is an in-process per-tenant token bucket (LLD §10.5;
// decision D-5), keyed on the caller's x-tenant-id. Each replica limits
// independently; idle buckets are evicted once maxBuckets is reached.
type TenantRateLimiter struct {
	mu      sync.Mutex
	buckets map[string]*rate.Limiter
	rps     rate.Limit
	burst   int
}

// NewTenantRateLimiter allows rps sustained with the given burst per tenant.
func NewTenantRateLimiter(rps, burst int) *TenantRateLimiter {
	return &TenantRateLimiter{buckets: map[string]*rate.Limiter{}, rps: rate.Limit(rps), burst: burst}
}

// NewTenantRateLimiterPerMinute allows perMinute sustained with the given
// burst per tenant (AL-3 export creation, §10.5).
func NewTenantRateLimiterPerMinute(perMinute, burst int) *TenantRateLimiter {
	return &TenantRateLimiter{buckets: map[string]*rate.Limiter{}, rps: rate.Limit(float64(perMinute) / 60), burst: burst}
}

// Allow consumes one token from tenant's bucket.
func (l *TenantRateLimiter) Allow(tenant string) bool { return l.bucket(tenant).Allow() }

func (l *TenantRateLimiter) bucket(tenant string) *rate.Limiter {
	l.mu.Lock()
	defer l.mu.Unlock()
	b, ok := l.buckets[tenant]
	if !ok {
		if len(l.buckets) >= maxBuckets {
			l.evict()
		}
		b = rate.NewLimiter(l.rps, l.burst)
		l.buckets[tenant] = b
	}
	return b
}

// evict drops full (idle) buckets, or everything if none is idle. The caller
// holds l.mu.
func (l *TenantRateLimiter) evict() {
	for k, b := range l.buckets {
		if b.Tokens() >= float64(l.burst) {
			delete(l.buckets, k)
		}
	}
	if len(l.buckets) >= maxBuckets {
		clear(l.buckets)
	}
}

// Middleware answers 429 rate_limited once a tenant's bucket is empty.
func (l *TenantRateLimiter) Middleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		key := ""
		if rc, ok := requestctx.FromContext(c.Request.Context()); ok {
			key = rc.TenantID.String()
		}
		if !l.bucket(key).Allow() {
			c.Header("Retry-After", "1")
			abort(c, domain.ErrRateLimited, "rate limit exceeded for this tenant")
			return
		}
		c.Next()
	}
}
