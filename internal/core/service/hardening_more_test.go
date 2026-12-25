package service

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/BCBP-SOLUTIONS-FZC-LLC/iam-audit-log/internal/core/domain"
)

// A far-future event time must not outrank later plan changes.
func TestIngestBus_FutureEventTimeIsNotProjected(t *testing.T) {
	plans := &fakePlans{}
	svc := NewIngestService(&fakeStore{}, seqIDs(), 8192, 500, nil).WithBus(BusIngestConfig{Plans: plans, DefaultWindowDays: 365})
	ev := busEv(domain.TopicTenant, "TenantCreated", `{"plan":"pro"}`)
	ev.Time = time.Now().Add(10 * 365 * 24 * time.Hour)
	res, err := svc.IngestBus(context.Background(), ev, "tenant")
	if err != nil {
		t.Fatal(err)
	}
	if plans.calls != 1 || !plans.at.Equal(res.Entry.OccurredAt) {
		t.Errorf("projected at %v, entry at %v", plans.at, res.Entry.OccurredAt)
	}
}

// Under a run deadline each month gets a share, and the run still works.
func TestArchive_RunWithDeadline(t *testing.T) {
	fx := newArchFixture(t)
	seedHappy(fx.repo)
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	sum, err := fx.svc.Run(ctx)
	if err != nil || sum.Dropped != 1 {
		t.Fatalf("sum = %+v err = %v", sum, err)
	}
}

func TestCappedWriter(t *testing.T) {
	var buf bytes.Buffer
	w := &cappedWriter{w: &buf, left: 3}
	if _, err := w.Write([]byte("ab")); err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write([]byte("cd")); err == nil || buf.String() != "ab" {
		t.Errorf("cap not enforced: %q %v", buf.String(), err)
	}
}

// AL-2's archive fallback waits for an archive-read slot and gives up with
// its caller.
func TestGet_ArchiveFallbackRespectsSlots(t *testing.T) {
	const id = "0190f000-0000-7000-8000-000000000001"
	r := &fakeReader{objects: []domain.ArchiveObject{{MinID: id, MaxID: id}}}
	svc := newQuery(r, &fakeArchive{}, QueryConfig{ArchiveReadConcurrency: 1})
	svc.archiveSlots <- struct{}{} // another archived read holds the only slot
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	if _, err := svc.Get(ctx, "11111111-1111-1111-1111-111111111111", id); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("err = %v", err)
	}
}

// stuckStore never finishes uploading one month: it blocks until that
// month's budget runs out.
type stuckStore struct {
	*fakeArchStore
	month string
}

func (s stuckStore) PutArchive(ctx context.Context, key string, body io.ReadSeeker, size int64, until time.Time) error {
	if strings.Contains(key, s.month) {
		<-ctx.Done()
		return ctx.Err()
	}
	return s.fakeArchStore.PutArchive(ctx, key, body, size, until)
}

// An oversized month must not use up the run and block the months after it.
func TestArchive_StuckMonthDoesNotBlockTheNext(t *testing.T) {
	fx := newArchFixture(t)
	seedHappy(fx.repo)
	fx.repo.partitions = []string{"audit_events_2026_02", "audit_events_2026_03"}
	svc := NewArchiveService(fx.repo, stuckStore{fx.store, "audit_events_2026_02"}, fx.metrics, ArchiveConfig{
		HotWindowDays: 90, WritableTrailingMonths: 3, PartMaxRows: 2, WorkDir: fx.dir,
		Now: func() time.Time { return aNow },
	}, fx.log)
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	sum, err := svc.Run(ctx)
	if err != nil || sum.Stalled != 1 || sum.Dropped != 1 {
		t.Fatalf("sum = %+v err = %v", sum, err)
	}
}

// Metadata that is not a JSON object carries no markers.
func TestEntryMarkers_NotAnObject(t *testing.T) {
	for _, raw := range []string{``, `[1]`, `{`} {
		if m := entryMarkers(domain.AuditEntry{Metadata: []byte(raw)}); m != nil {
			t.Errorf("%q: markers = %v", raw, m)
		}
	}
}
