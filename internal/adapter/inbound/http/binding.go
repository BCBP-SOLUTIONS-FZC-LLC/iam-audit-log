package http

import (
	"slices"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/BCBP-SOLUTIONS-FZC-LLC/iam-audit-log/internal/core/domain"
	"github.com/BCBP-SOLUTIONS-FZC-LLC/iam-audit-log/pkg/requestctx"
)

// xfccHeader is set by the Istio sidecar from the peer's mTLS certificate.
const xfccHeader = "X-Forwarded-Client-Cert"

// boundSourcesKey holds the caller's allowed source_service values.
const boundSourcesKey = "audit.bound_sources"

// peerPrincipal returns the SPIFFE principal (without the scheme) of the
// last XFCC element: the sidecar appends its own after anything the client
// sent, so earlier elements are not trusted.
func peerPrincipal(c *gin.Context) string {
	v := strings.Join(c.Request.Header.Values(xfccHeader), ",")
	i := strings.LastIndex(v, "URI=")
	if i < 0 {
		return ""
	}
	v = v[i+len("URI="):]
	if j := strings.IndexAny(v, ";,"); j >= 0 {
		v = v[:j]
	}
	return strings.TrimPrefix(strings.Trim(v, `"`), "spiffe://")
}

// EnforceCallerBinding binds the mesh identity of an internal writer to the
// roles it may present and the source_service values it may write, so neither
// is self-declared. With no bindings configured it does nothing (local dev,
// where there is no sidecar).
func EnforceCallerBinding(bindings map[string]domain.CallerBinding) gin.HandlerFunc {
	return func(c *gin.Context) {
		if len(bindings) == 0 {
			c.Next()
			return
		}
		b, ok := bindings[peerPrincipal(c)]
		if !ok {
			abort(c, domain.ErrForbiddenPeer, "caller identity is not a registered audit writer")
			return
		}
		rc, ok := requestctx.FromContext(c.Request.Context())
		if !ok {
			abort(c, domain.ErrForbiddenPeer, "internal route requires a recognized mesh peer identity")
			return
		}
		for _, r := range rc.Roles {
			if slices.Contains(requestctx.SystemRoles, r) && !slices.Contains(b.Roles, r) {
				abort(c, domain.ErrForbiddenPeer, "caller may not present the role "+r)
				return
			}
		}
		c.Set(boundSourcesKey, b.Sources)
		c.Next()
	}
}

// sourceAllowed reports whether the bound caller may write as source.
func sourceAllowed(c *gin.Context, source string) bool {
	v, ok := c.Get(boundSourcesKey)
	if !ok {
		return true
	}
	sources, ok := v.([]string)
	return ok && slices.Contains(sources, source)
}
