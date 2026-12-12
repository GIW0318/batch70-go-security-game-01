package task

import (
	"errors"
	"sync"
	"testing"

	impl "gsb/batch70-go-game-broadcast-tombstone"
)

func testBroadcastLimits() impl.BroadcastLimits {
	return impl.BroadcastLimits{
		MaxBroadcasts:          8,
		MaxTargetsPerBroadcast: 4,
		MaxPayloadPerBroadcast: 1000,
		MaxReclaimBatch:        64,
		MaxOutstandingReclaim:  16,
		MaxTombstones:          8,
	}
}

func newTestLedger() *impl.BroadcastTombstoneLedger {
	return impl.NewBroadcastTombstoneLedger(testBroadcastLimits())
}

func openBroadcast(t *testing.T, ledger *impl.BroadcastTombstoneLedger, id, channel string, payload int) impl.BroadcastView {
	t.Helper()
	view, err := ledger.Open(id, channel, payload)
	if err != nil {
		t.Fatalf("Open(%q, %q, %d) failed: %v", id, channel, payload, err)
	}
	return view
}

func attachTarget(t *testing.T, ledger *impl.BroadcastTombstoneLedger, id, node string, weight int) impl.TargetView {
	t.Helper()
	view, err := ledger.Attach(id, node, weight)
	if err != nil {
		t.Fatalf("Attach(%q, %q, %d) failed: %v", id, node, weight, err)
	}
	return view
}

func commitReclaim(t *testing.T, ledger *impl.BroadcastTombstoneLedger, id string, batch uint64, replicas int) impl.ReclaimView {
	t.Helper()
	marked, err := ledger.Commit(id, batch, replicas)
	if err != nil {
		t.Fatalf("Commit(%q, %d, %d) failed: %v", id, batch, replicas, err)
	}
	return marked
}

// Construction.

func TestNewLedgerStartsEmpty(t *testing.T) {
	ledger := newTestLedger()
	if got := len(ledger.BroadcastIDs()); got != 0 {
		t.Fatalf("len(BroadcastIDs()) = %d, want 0", got)
	}
	if got := ledger.Limits(); got != testBroadcastLimits() {
		t.Fatalf("Limits() = %+v, want %+v", got, testBroadcastLimits())
	}
	if got := ledger.Reclaimed("broadcast-a"); got != 0 {
		t.Fatalf("Reclaimed() = %d, want 0", got)
	}
	if got := len(ledger.Tombstones()); got != 0 {
		t.Fatalf("len(Tombstones()) = %d, want 0", got)
	}
	if got := ledger.Outstanding("broadcast-a"); got != 0 {
		t.Fatalf("Outstanding() = %d, want 0", got)
	}
	if got := ledger.CachedBytes(); got != 0 {
		t.Fatalf("CachedBytes() = %d, want 0", got)
	}
	if got := ledger.EncodedSize(); got != 0 {
		t.Fatalf("EncodedSize() = %d, want 0", got)
	}
}

func TestApplyLimitsReplacesAndRejectsInvalid(t *testing.T) {
	ledger := newTestLedger()
	limits := impl.BroadcastLimits{
		MaxBroadcasts:          3,
		MaxTargetsPerBroadcast: 2,
		MaxPayloadPerBroadcast: 50,
		MaxReclaimBatch:        8,
		MaxOutstandingReclaim:  4,
		MaxTombstones:          2,
	}
	applied, err := ledger.ApplyLimits(limits)
	if err != nil {
		t.Fatalf("ApplyLimits failed: %v", err)
	}
	if applied != limits {
		t.Fatalf("applied limits = %+v, want %+v", applied, limits)
	}
	if got := ledger.Limits(); got != limits {
		t.Fatalf("Limits() = %+v, want %+v", got, limits)
	}
	cases := []impl.BroadcastLimits{
		{MaxBroadcasts: 0, MaxTargetsPerBroadcast: 2, MaxPayloadPerBroadcast: 50, MaxReclaimBatch: 8, MaxOutstandingReclaim: 4, MaxTombstones: 2},
		{MaxBroadcasts: 3, MaxTargetsPerBroadcast: 0, MaxPayloadPerBroadcast: 50, MaxReclaimBatch: 8, MaxOutstandingReclaim: 4, MaxTombstones: 2},
		{MaxBroadcasts: 3, MaxTargetsPerBroadcast: 2, MaxPayloadPerBroadcast: 0, MaxReclaimBatch: 8, MaxOutstandingReclaim: 4, MaxTombstones: 2},
		{MaxBroadcasts: 3, MaxTargetsPerBroadcast: 2, MaxPayloadPerBroadcast: 50, MaxReclaimBatch: 0, MaxOutstandingReclaim: 4, MaxTombstones: 2},
		{MaxBroadcasts: 3, MaxTargetsPerBroadcast: 2, MaxPayloadPerBroadcast: 50, MaxReclaimBatch: 8, MaxOutstandingReclaim: 0, MaxTombstones: 2},
		{MaxBroadcasts: 3, MaxTargetsPerBroadcast: 2, MaxPayloadPerBroadcast: 50, MaxReclaimBatch: 8, MaxOutstandingReclaim: 4, MaxTombstones: 0},
	}
	for i, invalid := range cases {
		if _, err := ledger.ApplyLimits(invalid); !errors.Is(err, impl.ErrInvalidArgument) {
			t.Fatalf("case %d: ApplyLimits error = %v, want ErrInvalidArgument", i, err)
		}
	}
	if got := ledger.Limits(); got != limits {
		t.Fatalf("Limits() = %+v, want the accepted bounds", got)
	}
}

func TestOpenRegistersBroadcast(t *testing.T) {
	ledger := newTestLedger()
	view := openBroadcast(t, ledger, "broadcast-a", "world", 40)
	if view.ID != "broadcast-a" || view.Channel != "world" || view.Payload != 40 || view.Reclaimed != 0 || view.Targets != 0 || view.Generation != 1 || view.Retired {
		t.Fatalf("broadcast view = %+v, want a fresh broadcast of forty replicas", view)
	}
	if got := ledger.Generation("broadcast-a"); got != 1 {
		t.Fatalf("Generation() = %d, want 1", got)
	}
	if stats := ledger.Stats(); stats.Broadcasts != 1 || stats.Reclaimed != 0 || stats.Commits != 0 {
		t.Fatalf("stats = %+v, want one broadcast without reclaims", stats)
	}
}

func TestOpenRejectsDuplicateAndBadPayload(t *testing.T) {
	ledger := newTestLedger()
	openBroadcast(t, ledger, "broadcast-a", "world", 40)
	if _, err := ledger.Open("broadcast-a", "guild", 40); !errors.Is(err, impl.ErrBroadcastExists) {
		t.Fatalf("duplicate broadcast error = %v, want ErrBroadcastExists", err)
	}
	if _, err := ledger.Open("broadcast-b", "world", 0); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero payload error = %v, want ErrInvalidArgument", err)
	}
	if _, err := ledger.Open("broadcast-c", "", 10); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("empty channel error = %v, want ErrInvalidArgument", err)
	}
	if got := len(ledger.BroadcastIDs()); got != 1 {
		t.Fatalf("len(BroadcastIDs()) = %d, want 1", got)
	}
}

// Main lifecycle.

func TestAttachRegistersTargetNode(t *testing.T) {
	ledger := newTestLedger()
	openBroadcast(t, ledger, "broadcast-a", "world", 60)
	view := attachTarget(t, ledger, "broadcast-a", "edge-a", 2)
	if view.Broadcast != "broadcast-a" || view.Node != "edge-a" || view.Weight != 2 || view.Generation != 1 {
		t.Fatalf("target = %+v, want edge-a weighted at two", view)
	}
	attachTarget(t, ledger, "broadcast-a", "edge-b", 1)
	if stats := ledger.Stats(); stats.Targets != 2 {
		t.Fatalf("stats = %+v, want two target nodes", stats)
	}
	if view, ok := ledger.Broadcast("broadcast-a"); !ok || view.Targets != 2 {
		t.Fatalf("Broadcast() = %+v/%v, want two targets on the broadcast", view, ok)
	}
}

func TestCommitMarksReclaimBatch(t *testing.T) {
	ledger := newTestLedger()
	openBroadcast(t, ledger, "broadcast-a", "world", 100)
	marked := commitReclaim(t, ledger, "broadcast-a", 7, 5)
	if marked.Broadcast != "broadcast-a" || marked.Batch != 7 || marked.Replicas != 5 || marked.Generation != 2 {
		t.Fatalf("reclaim = %+v, want batch 7 marking five replicas at generation 2", marked)
	}
	if got := ledger.Reclaimed("broadcast-a"); got != 5 {
		t.Fatalf("Reclaimed() = %d, want 5", got)
	}
	if stored, ok := ledger.Reclaim("broadcast-a", 7); !ok || stored.Replicas != 5 {
		t.Fatalf("Reclaim() = %+v/%v, want the marked batch", stored, ok)
	}
	if marks := ledger.Reclaims("broadcast-a"); len(marks) != 1 || marks[0].Batch != 7 {
		t.Fatalf("Reclaims() = %+v, want batch 7", marks)
	}
	if view, ok := ledger.Broadcast("broadcast-a"); !ok || view.Reclaimed != 5 {
		t.Fatalf("Broadcast() = %+v/%v, want five reclaimed replicas", view, ok)
	}
	if got := ledger.Generation("broadcast-a"); got != 2 {
		t.Fatalf("Generation() = %d, want 2 after one reclaim", got)
	}
	if stats := ledger.Stats(); stats.Commits != 1 || stats.Reclaimed != 5 {
		t.Fatalf("stats = %+v, want one reclaim of five replicas", stats)
	}
}

func TestRollbackReleasesReclaimBatch(t *testing.T) {
	ledger := newTestLedger()
	openBroadcast(t, ledger, "broadcast-a", "world", 100)
	commitReclaim(t, ledger, "broadcast-a", 4, 6)
	if err := ledger.Rollback("broadcast-a", 4); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if _, ok := ledger.Reclaim("broadcast-a", 4); ok {
		t.Fatalf("Reclaim() still reports the rolled back batch")
	}
	if got := ledger.Reclaimed("broadcast-a"); got != 0 {
		t.Fatalf("Reclaimed() = %d, want 0", got)
	}
	if got := ledger.Outstanding("broadcast-a"); got != 0 {
		t.Fatalf("Outstanding() = %d, want 0", got)
	}
	if got := ledger.Generation("broadcast-a"); got != 2 {
		t.Fatalf("Generation() = %d, want the reclaim generation to survive a rollback", got)
	}
	if stats := ledger.Stats(); stats.Rollbacks != 1 || stats.Commits != 1 {
		t.Fatalf("stats = %+v, want one rollback after one reclaim", stats)
	}
}

func TestReclaimsReconcileWithBroadcastView(t *testing.T) {
	ledger := newTestLedger()
	openBroadcast(t, ledger, "broadcast-a", "world", 20)
	commitReclaim(t, ledger, "broadcast-a", 1, 3)
	commitReclaim(t, ledger, "broadcast-a", 2, 5)
	if got := ledger.Reclaimed("broadcast-a"); got != 8 {
		t.Fatalf("Reclaimed() = %d, want 8", got)
	}
	if got := ledger.Outstanding("broadcast-a"); got != 2 {
		t.Fatalf("Outstanding() = %d, want 2", got)
	}
	if view, ok := ledger.Broadcast("broadcast-a"); !ok || view.Reclaimed != 8 || view.Payload != 20 {
		t.Fatalf("Broadcast() = %+v/%v, want eight of twenty replicas reclaimed", view, ok)
	}
	if marks := ledger.Reclaims("broadcast-a"); len(marks) != 2 {
		t.Fatalf("Reclaims() = %+v, want two marks", marks)
	}
	if got := ledger.Generation("broadcast-a"); got != 3 {
		t.Fatalf("Generation() = %d, want 3 after two reclaims", got)
	}
	if stats := ledger.Stats(); stats.Commits != 2 || stats.Reclaimed != 8 {
		t.Fatalf("stats = %+v, want two marks of eight replicas", stats)
	}
}

// Rejections.

func TestAttachRejectsDuplicateAndZeroWeight(t *testing.T) {
	ledger := newTestLedger()
	openBroadcast(t, ledger, "broadcast-a", "world", 60)
	attachTarget(t, ledger, "broadcast-a", "edge-a", 2)
	if _, err := ledger.Attach("broadcast-a", "edge-a", 2); !errors.Is(err, impl.ErrTargetExists) {
		t.Fatalf("duplicate target error = %v, want ErrTargetExists", err)
	}
	if _, err := ledger.Attach("broadcast-a", "edge-b", 0); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero weight error = %v, want ErrInvalidArgument", err)
	}
	if _, err := ledger.Attach("broadcast-missing", "edge-a", 1); !errors.Is(err, impl.ErrBroadcastNotFound) {
		t.Fatalf("unknown broadcast error = %v, want ErrBroadcastNotFound", err)
	}
	if stats := ledger.Stats(); stats.Targets != 1 {
		t.Fatalf("stats = %+v, want one target after the rejections", stats)
	}
}

func TestCommitRejectsDuplicateAndOverReclaim(t *testing.T) {
	ledger := newTestLedger()
	openBroadcast(t, ledger, "broadcast-a", "world", 10)
	commitReclaim(t, ledger, "broadcast-a", 1, 5)
	if _, err := ledger.Commit("broadcast-a", 1, 5); !errors.Is(err, impl.ErrReclaimExists) {
		t.Fatalf("duplicate reclaim error = %v, want ErrReclaimExists", err)
	}
	if _, err := ledger.Commit("broadcast-a", 2, 6); !errors.Is(err, impl.ErrReplicasExhausted) {
		t.Fatalf("over reclaim error = %v, want ErrReplicasExhausted", err)
	}
	if _, err := ledger.Commit("broadcast-a", 3, 65); !errors.Is(err, impl.ErrReclaimTooLarge) {
		t.Fatalf("oversized batch error = %v, want ErrReclaimTooLarge", err)
	}
	if got := ledger.Reclaimed("broadcast-a"); got != 5 {
		t.Fatalf("Reclaimed() after rejections = %d, want 5", got)
	}
	if got := ledger.Generation("broadcast-a"); got != 2 {
		t.Fatalf("Generation() after rejections = %d, want 2", got)
	}
	if stats := ledger.Stats(); stats.Commits != 1 || stats.Rejected == 0 {
		t.Fatalf("stats = %+v, want one reclaim and recorded rejections", stats)
	}
}

// Quotas.

func TestQuotasRejectExtraBroadcastsTargetsAndReclaims(t *testing.T) {
	limits := testBroadcastLimits()
	limits.MaxBroadcasts = 2
	limits.MaxTargetsPerBroadcast = 2
	limits.MaxOutstandingReclaim = 2
	ledger := impl.NewBroadcastTombstoneLedger(limits)
	openBroadcast(t, ledger, "broadcast-a", "world", 100)
	openBroadcast(t, ledger, "broadcast-b", "world", 10)
	if _, err := ledger.Open("broadcast-c", "world", 10); !errors.Is(err, impl.ErrBroadcastCap) {
		t.Fatalf("broadcast over capacity error = %v, want ErrBroadcastCap", err)
	}
	if got := len(ledger.BroadcastIDs()); got != 2 {
		t.Fatalf("len(BroadcastIDs()) = %d, want 2", got)
	}
	attachTarget(t, ledger, "broadcast-a", "edge-a", 1)
	attachTarget(t, ledger, "broadcast-a", "edge-b", 1)
	if _, err := ledger.Attach("broadcast-a", "edge-c", 1); !errors.Is(err, impl.ErrTargetCap) {
		t.Fatalf("target over capacity error = %v, want ErrTargetCap", err)
	}
	commitReclaim(t, ledger, "broadcast-a", 1, 1)
	commitReclaim(t, ledger, "broadcast-a", 2, 1)
	if _, err := ledger.Commit("broadcast-a", 3, 1); !errors.Is(err, impl.ErrReclaimCap) {
		t.Fatalf("reclaim over capacity error = %v, want ErrReclaimCap", err)
	}
	if got := ledger.Reclaimed("broadcast-a"); got != 2 {
		t.Fatalf("Reclaimed() = %d, want 2", got)
	}
}

// Concurrency.

func TestConcurrentCommitDifferentReclaims(t *testing.T) {
	ledger := newTestLedger()
	openBroadcast(t, ledger, "broadcast-a", "world", 1000)
	const workers = 8
	var wg sync.WaitGroup
	errs := make([]error, workers)
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func(i int) {
			defer wg.Done()
			_, errs[i] = ledger.Commit("broadcast-a", uint64(i+1), 1)
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("batch %d failed: %v", i, err)
		}
	}
	if got := ledger.Reclaimed("broadcast-a"); got != workers {
		t.Fatalf("Reclaimed() = %d, want %d", got, workers)
	}
	if got := ledger.Generation("broadcast-a"); got != workers+1 {
		t.Fatalf("Generation() = %d, want %d", got, workers+1)
	}
	if stats := ledger.Stats(); stats.Commits != workers {
		t.Fatalf("stats = %+v, want %d reclaims", stats, workers)
	}
	for i := 0; i < workers; i++ {
		if _, ok := ledger.Reclaim("broadcast-a", uint64(i+1)); !ok {
			t.Fatalf("batch %d missing from the ledger", i+1)
		}
	}
}
