package task

import (
	"errors"
	"sync"
	"testing"

	impl "gsb/batch70-go-game-codec-segment-generation"
)

func testSegmentLimits() impl.SegmentLimits {
	return impl.SegmentLimits{
		MaxSegments:           8,
		MaxPassesPerSegment:   4,
		MaxCapacityPerSegment: 1000,
		MaxRoundSize:          64,
		MaxOutstandingRound:   16,
		MaxTombstones:         8,
	}
}

func newTestLedger() *impl.CodecSegmentLedger {
	return impl.NewCodecSegmentLedger(testSegmentLimits())
}

func openSegment(t *testing.T, ledger *impl.CodecSegmentLedger, id string, generation uint64, capacity int) impl.SegmentView {
	t.Helper()
	view, err := ledger.Open(id, generation, capacity)
	if err != nil {
		t.Fatalf("Open(%q, %d, %d) failed: %v", id, generation, capacity, err)
	}
	return view
}

func attachPass(t *testing.T, ledger *impl.CodecSegmentLedger, id, pass string, weight int) impl.PassView {
	t.Helper()
	view, err := ledger.Attach(id, pass, weight)
	if err != nil {
		t.Fatalf("Attach(%q, %q, %d) failed: %v", id, pass, weight, err)
	}
	return view
}

func commitRound(t *testing.T, ledger *impl.CodecSegmentLedger, id, pass string, round uint64, count int) impl.RoundView {
	t.Helper()
	sealed, err := ledger.Commit(id, pass, round, count)
	if err != nil {
		t.Fatalf("Commit(%q, %q, %d, %d) failed: %v", id, pass, round, count, err)
	}
	return sealed
}

// Construction and limits.

func TestNewLedgerStartsEmptyAndOpensSegment(t *testing.T) {
	ledger := newTestLedger()
	if got := len(ledger.SegmentIDs()); got != 0 {
		t.Fatalf("len(SegmentIDs()) = %d, want 0", got)
	}
	if got := ledger.Spent("segment-a"); got != 0 {
		t.Fatalf("Spent() = %d, want 0", got)
	}
	view := openSegment(t, ledger, "segment-a", 1, 640)
	if view.ID != "segment-a" || view.Generation != 1 || view.Capacity != 640 || view.Spent != 0 || view.Passes != 0 || view.Retired {
		t.Fatalf("segment view = %+v, want generation 1 with a capacity of 640", view)
	}
	if got := ledger.Remaining("segment-a"); got != 640 {
		t.Fatalf("Remaining() = %d, want 640", got)
	}
	if stats := ledger.Stats(); stats.Segments != 1 || stats.Passes != 0 || stats.Sealed != 0 {
		t.Fatalf("stats = %+v, want one segment without rounds", stats)
	}
}

func TestApplyLimitsReplacesAndRejectsInvalid(t *testing.T) {
	ledger := newTestLedger()
	limits := impl.SegmentLimits{
		MaxSegments:           3,
		MaxPassesPerSegment:   2,
		MaxCapacityPerSegment: 200,
		MaxRoundSize:          8,
		MaxOutstandingRound:   4,
		MaxTombstones:         2,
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
	cases := []impl.SegmentLimits{
		{MaxSegments: 0, MaxPassesPerSegment: 2, MaxCapacityPerSegment: 200, MaxRoundSize: 8, MaxOutstandingRound: 4, MaxTombstones: 2},
		{MaxSegments: 3, MaxPassesPerSegment: 0, MaxCapacityPerSegment: 200, MaxRoundSize: 8, MaxOutstandingRound: 4, MaxTombstones: 2},
		{MaxSegments: 3, MaxPassesPerSegment: 2, MaxCapacityPerSegment: 0, MaxRoundSize: 8, MaxOutstandingRound: 4, MaxTombstones: 2},
		{MaxSegments: 3, MaxPassesPerSegment: 2, MaxCapacityPerSegment: 200, MaxRoundSize: 0, MaxOutstandingRound: 4, MaxTombstones: 2},
		{MaxSegments: 3, MaxPassesPerSegment: 2, MaxCapacityPerSegment: 200, MaxRoundSize: 8, MaxOutstandingRound: 0, MaxTombstones: 2},
		{MaxSegments: 3, MaxPassesPerSegment: 2, MaxCapacityPerSegment: 200, MaxRoundSize: 8, MaxOutstandingRound: 4, MaxTombstones: 0},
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

// Main lifecycle.

func TestOpenRegistersSegmentCapacity(t *testing.T) {
	ledger := newTestLedger()
	view := openSegment(t, ledger, "segment-a", 1, 900)
	if view.ID != "segment-a" || view.Generation != 1 || view.Capacity != 900 || view.Spent != 0 || view.Passes != 0 || view.Retired {
		t.Fatalf("segment view = %+v, want generation 1 with a capacity of 900", view)
	}
	if stored, ok := ledger.Segment("segment-a"); !ok || stored.Capacity != 900 || stored.Generation != 1 {
		t.Fatalf("Segment() = %+v/%v, want the registered segment", stored, ok)
	}
	if stats := ledger.Stats(); stats.Segments != 1 || stats.Passes != 0 || stats.Spent != 0 {
		t.Fatalf("stats = %+v, want one segment without passes", stats)
	}
}

func TestAttachRegistersEncodingPass(t *testing.T) {
	ledger := newTestLedger()
	openSegment(t, ledger, "segment-a", 1, 900)
	view := attachPass(t, ledger, "segment-a", "keyframe", 3)
	if view.Segment != "segment-a" || view.Pass != "keyframe" || view.Weight != 3 || view.Generation != 1 {
		t.Fatalf("pass = %+v, want keyframe with a weight of 3", view)
	}
	if passes := ledger.Passes("segment-a"); len(passes) != 1 || passes[0].Weight != 3 {
		t.Fatalf("Passes() = %+v, want one keyframe pass", passes)
	}
	if stats := ledger.Stats(); stats.Passes != 1 || stats.Segments != 1 {
		t.Fatalf("stats = %+v, want one pass on one segment", stats)
	}
}

func TestCommitSealsRoundAndConsumesBudget(t *testing.T) {
	ledger := newTestLedger()
	openSegment(t, ledger, "segment-a", 1, 1000)
	attachPass(t, ledger, "segment-a", "keyframe", 3)
	first := commitRound(t, ledger, "segment-a", "keyframe", 7, 5)
	if first.Segment != "segment-a" || first.Pass != "keyframe" || first.Round != 7 || first.Count != 5 || first.Cost != 15 || first.Generation != 1 {
		t.Fatalf("round = %+v, want round 7 costing 15", first)
	}
	if got := ledger.Spent("segment-a"); got != 15 {
		t.Fatalf("Spent() = %d, want 15", got)
	}
	if got := ledger.Remaining("segment-a"); got != 985 {
		t.Fatalf("Remaining() = %d, want 985", got)
	}
	if got := ledger.Outstanding("segment-a"); got != 1 {
		t.Fatalf("Outstanding() = %d, want 1", got)
	}
	commitRound(t, ledger, "segment-a", "keyframe", 8, 4)
	if got := ledger.Spent("segment-a"); got != 27 {
		t.Fatalf("Spent() = %d, want 27", got)
	}
	if stats := ledger.Stats(); stats.Sealed != 2 || stats.Spent != 27 {
		t.Fatalf("stats = %+v, want two sealed rounds holding 27", stats)
	}
}

func TestRollbackReturnsBudget(t *testing.T) {
	ledger := newTestLedger()
	openSegment(t, ledger, "segment-a", 1, 500)
	attachPass(t, ledger, "segment-a", "inter", 2)
	commitRound(t, ledger, "segment-a", "inter", 4, 6)
	if err := ledger.Rollback("segment-a", 4); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if got := ledger.Spent("segment-a"); got != 0 {
		t.Fatalf("Spent() = %d, want 0", got)
	}
	if got := ledger.Remaining("segment-a"); got != 500 {
		t.Fatalf("Remaining() = %d, want 500", got)
	}
	if got := ledger.Outstanding("segment-a"); got != 0 {
		t.Fatalf("Outstanding() = %d, want 0", got)
	}
	if stats := ledger.Stats(); stats.RolledBack != 1 || stats.Sealed != 1 {
		t.Fatalf("stats = %+v, want one rollback after one seal", stats)
	}
}

// Rejections.

func TestOpenRejectsStaleAndDuplicateGeneration(t *testing.T) {
	ledger := newTestLedger()
	openSegment(t, ledger, "segment-a", 1, 300)
	if _, err := ledger.Open("segment-a", 1, 300); !errors.Is(err, impl.ErrSegmentExists) {
		t.Fatalf("duplicate generation error = %v, want ErrSegmentExists", err)
	}
	if _, err := ledger.Open("segment-a", 0, 300); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero generation error = %v, want ErrInvalidArgument", err)
	}
	next := openSegment(t, ledger, "segment-a", 2, 400)
	if next.Generation != 2 {
		t.Fatalf("next generation = %d, want 2", next.Generation)
	}
	if _, err := ledger.Open("segment-a", 1, 300); !errors.Is(err, impl.ErrStaleGeneration) {
		t.Fatalf("stale generation error = %v, want ErrStaleGeneration", err)
	}
}

func TestAttachRejectsDuplicatePassAndZeroWeight(t *testing.T) {
	ledger := newTestLedger()
	openSegment(t, ledger, "segment-a", 1, 300)
	attachPass(t, ledger, "segment-a", "keyframe", 2)
	if _, err := ledger.Attach("segment-a", "keyframe", 2); !errors.Is(err, impl.ErrPassExists) {
		t.Fatalf("duplicate pass error = %v, want ErrPassExists", err)
	}
	if _, err := ledger.Attach("segment-a", "inter", 0); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero weight error = %v, want ErrInvalidArgument", err)
	}
	if _, err := ledger.Attach("segment-missing", "keyframe", 1); !errors.Is(err, impl.ErrSegmentNotFound) {
		t.Fatalf("unknown segment error = %v, want ErrSegmentNotFound", err)
	}
	if passes := ledger.Passes("segment-a"); len(passes) != 1 {
		t.Fatalf("Passes() = %+v, want one pass", passes)
	}
}

func TestCommitRejectsDuplicateRoundAndExhausted(t *testing.T) {
	ledger := newTestLedger()
	openSegment(t, ledger, "segment-a", 1, 20)
	attachPass(t, ledger, "segment-a", "keyframe", 2)
	commitRound(t, ledger, "segment-a", "keyframe", 1, 5)
	if _, err := ledger.Commit("segment-a", "keyframe", 1, 5); !errors.Is(err, impl.ErrRoundExists) {
		t.Fatalf("duplicate round error = %v, want ErrRoundExists", err)
	}
	if _, err := ledger.Commit("segment-a", "keyframe", 2, 6); !errors.Is(err, impl.ErrBudgetExhausted) {
		t.Fatalf("exhausted budget error = %v, want ErrBudgetExhausted", err)
	}
	if _, err := ledger.Commit("segment-a", "keyframe", 2, 65); !errors.Is(err, impl.ErrRoundTooLarge) {
		t.Fatalf("oversized round error = %v, want ErrRoundTooLarge", err)
	}
	if _, err := ledger.Commit("segment-a", "keyframe", 2, 0); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero count error = %v, want ErrInvalidArgument", err)
	}
	if _, err := ledger.Commit("segment-a", "inter", 2, 1); !errors.Is(err, impl.ErrPassNotFound) {
		t.Fatalf("unknown pass error = %v, want ErrPassNotFound", err)
	}
	if got := ledger.Spent("segment-a"); got != 10 {
		t.Fatalf("Spent() after rejections = %d, want 10", got)
	}
	if got := ledger.Outstanding("segment-a"); got != 1 {
		t.Fatalf("Outstanding() after rejections = %d, want 1", got)
	}
	if stats := ledger.Stats(); stats.Sealed != 1 || stats.Rejected == 0 {
		t.Fatalf("stats = %+v, want one seal and recorded rejections", stats)
	}
}

// Quotas.

func TestSegmentQuotaRejectsExtraSegment(t *testing.T) {
	limits := testSegmentLimits()
	limits.MaxSegments = 2
	ledger := impl.NewCodecSegmentLedger(limits)
	openSegment(t, ledger, "segment-a", 1, 100)
	openSegment(t, ledger, "segment-b", 1, 100)
	if _, err := ledger.Open("segment-c", 1, 100); !errors.Is(err, impl.ErrSegmentCap) {
		t.Fatalf("segment over capacity error = %v, want ErrSegmentCap", err)
	}
	if got := len(ledger.SegmentIDs()); got != 2 {
		t.Fatalf("len(SegmentIDs()) = %d, want 2", got)
	}
}

func TestPassAndRoundQuotaRejectsExtra(t *testing.T) {
	limits := testSegmentLimits()
	limits.MaxPassesPerSegment = 2
	limits.MaxOutstandingRound = 2
	ledger := impl.NewCodecSegmentLedger(limits)
	openSegment(t, ledger, "segment-a", 1, 1000)
	attachPass(t, ledger, "segment-a", "keyframe", 1)
	attachPass(t, ledger, "segment-a", "inter", 1)
	if _, err := ledger.Attach("segment-a", "bipred", 1); !errors.Is(err, impl.ErrPassCap) {
		t.Fatalf("pass over capacity error = %v, want ErrPassCap", err)
	}
	commitRound(t, ledger, "segment-a", "keyframe", 1, 1)
	commitRound(t, ledger, "segment-a", "inter", 2, 1)
	if _, err := ledger.Commit("segment-a", "keyframe", 3, 1); !errors.Is(err, impl.ErrRoundCap) {
		t.Fatalf("round over capacity error = %v, want ErrRoundCap", err)
	}
	if got := ledger.Outstanding("segment-a"); got != 2 {
		t.Fatalf("Outstanding() = %d, want 2", got)
	}
}

// Concurrency.

func TestConcurrentCommitDifferentRounds(t *testing.T) {
	ledger := newTestLedger()
	openSegment(t, ledger, "segment-a", 1, 1000)
	attachPass(t, ledger, "segment-a", "keyframe", 1)
	const workers = 8
	var wg sync.WaitGroup
	errs := make([]error, workers)
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func(i int) {
			defer wg.Done()
			_, errs[i] = ledger.Commit("segment-a", "keyframe", uint64(i+1), 1)
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("round %d failed: %v", i, err)
		}
	}
	if got := ledger.Spent("segment-a"); got != workers {
		t.Fatalf("Spent() = %d, want %d", got, workers)
	}
	if got := ledger.Outstanding("segment-a"); got != workers {
		t.Fatalf("Outstanding() = %d, want %d", got, workers)
	}
	if stats := ledger.Stats(); stats.Sealed != workers {
		t.Fatalf("stats = %+v, want %d seals", stats, workers)
	}
}

func TestConcurrentAttachDifferentPasses(t *testing.T) {
	limits := testSegmentLimits()
	limits.MaxPassesPerSegment = 8
	ledger := impl.NewCodecSegmentLedger(limits)
	openSegment(t, ledger, "segment-a", 1, 1000)
	const workers = 8
	var wg sync.WaitGroup
	errs := make([]error, workers)
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func(i int) {
			defer wg.Done()
			_, errs[i] = ledger.Attach("segment-a", "pass-"+string(rune('a'+i)), 1)
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("pass %d failed: %v", i, err)
		}
	}
	if passes := ledger.Passes("segment-a"); len(passes) != workers {
		t.Fatalf("Passes() = %+v, want %d passes", passes, workers)
	}
	if stats := ledger.Stats(); stats.Passes != workers {
		t.Fatalf("stats = %+v, want %d passes", stats, workers)
	}
}
