//go:build integration

package postgres_test

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	pgadapter "github.com/BCBP-SOLUTIONS-FZC-LLC/iam-audit-log/internal/adapter/outbound/postgres"
	"github.com/BCBP-SOLUTIONS-FZC-LLC/iam-audit-log/internal/core/domain"
)

// AL-INV-12: a redaction that rewrites rows while a tier is being uploaded
// must keep that upload from being recorded as archived.
func TestArchive_RedactionDuringUploadIsNotFinished_ALINV12(t *testing.T) {
	db := setupTestDB(t, dbOpts{})
	repo := pgadapter.NewArchiveRepository(db.reconPool)
	ctx := context.Background()
	p, month := oldPartition(t, db)

	require.NoError(t, repo.MarkArchiving(ctx, p, domain.TierSecurity3y, month))
	_, err := db.raw.Exec(ctx, `SELECT invalidate_security_archive(ARRAY[$1])`, p)
	require.NoError(t, err)

	err = repo.FinishArchive(ctx, p, domain.TierSecurity3y, nil, 1, "sha", "security_3y/")
	require.ErrorContains(t, err, "no longer archiving")
	st, err := repo.States(ctx, p)
	require.NoError(t, err)
	assert.Equal(t, domain.ArchivePending, st[domain.TierSecurity3y].Status)
}

// The other ordering: an uncommitted redaction holds the archiver back, so
// its snapshot cannot predate the redacted rows.
func TestArchive_MarkArchivingWaitsForRedaction_ALINV12(t *testing.T) {
	db := setupTestDB(t, dbOpts{})
	repo := pgadapter.NewArchiveRepository(db.reconPool)
	ctx := context.Background()
	p, month := oldPartition(t, db)

	locked, release, done := make(chan struct{}), make(chan struct{}), make(chan error, 1)
	go func() {
		done <- inTx(ctx, db.reconPool, func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx, `SELECT invalidate_security_archive(ARRAY[$1])`, p)
			close(locked)
			<-release
			return err
		})
	}()
	<-locked

	short, cancel := context.WithTimeout(ctx, 500*time.Millisecond)
	defer cancel()
	assert.Error(t, repo.MarkArchiving(short, p, domain.TierSecurity3y, month), "must wait for the redaction")
	close(release)
	require.NoError(t, <-done)
	require.NoError(t, repo.MarkArchiving(ctx, p, domain.TierSecurity3y, month))
}
