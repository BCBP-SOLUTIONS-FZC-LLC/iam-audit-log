//go:build integration

package postgres_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	pgadapter "github.com/BCBP-SOLUTIONS-FZC-LLC/iam-audit-log/internal/adapter/outbound/postgres"
	"github.com/BCBP-SOLUTIONS-FZC-LLC/iam-audit-log/internal/core/domain"
)

// D-35 (LLD rev 0.54): the token issuer's entries persist at compliance_7y,
// under their tenant or the platform_tenant sentinel, and RLS keeps each
// visible to that tenant only.
func TestIngest_TokenIssuerEntries(t *testing.T) {
	db := setupTestDB(t, dbOpts{})
	repo := pgadapter.NewAuditRepository(db.appPool)
	ctx := context.Background()
	for entryType, tenant := range map[string]string{
		"iam.token.issued":                 tenantA,
		"iam.token.refused":                platformTenant,
		"iam.token.exception_granted":      tenantA,
		"iam.token.exception_revoked":      tenantA,
		"iam.token.exception_deny_set":     platformTenant,
		"iam.token.exception_deny_cleared": platformTenant,
	} {
		key := uuid.NewString()
		e, err := domain.BuildDirectWriteEntry(domain.DirectWriteCommand{
			IdempotencyKey: key, TenantID: tenant, EntryType: entryType, Action: "issue",
			Actor:      domain.ActorRef{Type: domain.ActorIAMSystem, ID: domain.IAMSystemActorID},
			OccurredAt: time.Now().UTC().Truncate(time.Microsecond), SourceService: "platform-token-issuer",
			SourceEventType: "token_request", Metadata: json.RawMessage(`{"granted_scopes":null}`),
		}, 8192)
		require.NoError(t, err, entryType)
		e.ID = uuid.Must(uuid.NewV7()).String()

		stored, created, err := repo.Append(ctx, e, domain.ConsumerDirectWrite)
		require.NoError(t, err, entryType)
		require.True(t, created, entryType)
		assert.Equal(t, domain.TierCompliance7y, stored.RetentionTier, entryType)
		assert.Equal(t, 1, rowCount(t, db, key), entryType)
	}
	assert.Equal(t, 3, countVisible(t, withTenant(ctx, tenantA), db.appPool))
	assert.Equal(t, 3, countVisible(t, withTenant(ctx, platformTenant), db.appPool))
	assert.Equal(t, 0, countVisible(t, withTenant(ctx, tenantB), db.appPool))
}
