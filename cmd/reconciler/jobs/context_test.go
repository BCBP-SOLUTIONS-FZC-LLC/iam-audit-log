package jobs

import (
	"testing"
	"time"
)

// LLD §12: reconcile, processed-events-prune (Phase 7), redaction-retry and
// redaction-sweep (Phase 6, D-18) are registered.
func TestRegistry_JobsForThisPhase(t *testing.T) {
	r := Registry()
	for _, name := range []string{"reconcile", "processed-events-prune", "redaction-retry", "redaction-sweep"} {
		if _, ok := r[name]; !ok {
			t.Errorf("job %q missing", name)
		}
	}
	if len(r) != 4 {
		t.Fatalf("registry = %v; update this test as jobs land", r)
	}
}

func TestJobDeadlineAndLeaseTTL(t *testing.T) {
	def := 30 * time.Minute
	if got := JobDeadline("reconcile", def); got != def {
		t.Errorf("reconcile = %v", got)
	}
	if got := JobDeadline("redaction-retry", def); got != 9*time.Minute {
		t.Errorf("redaction-retry = %v", got)
	}
	if got := LeaseTTL("redaction-retry", def); got != 10*time.Minute {
		t.Errorf("redaction-retry lease = %v", got)
	}
	// A short RECONCILER_TIMEOUT is never raised to the cap.
	if got := JobDeadline("redaction-sweep", 5*time.Minute); got != 5*time.Minute {
		t.Errorf("sweep with short timeout = %v", got)
	}
	if got := LeaseTTL("reconcile", def); got != 31*time.Minute {
		t.Errorf("reconcile lease = %v", got)
	}
}
