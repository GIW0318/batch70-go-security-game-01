package task

import (
	"errors"
	"fmt"
	"sync"
	"testing"

	impl "gsb/batch70-go-security-finding-dedup-index"
)

func testDedupLimits() impl.DedupLimits {
	return impl.DedupLimits{
		MaxFindings:           8,
		MaxOccurrencesPerItem: 4,
		MaxWeightPerItem:      1000,
		MaxBatchWeight:        64,
		MaxOutstandingBatch:   16,
		MaxTombstones:         8,
	}
}

func newTestIndex() *impl.FindingDedupIndex {
	return impl.NewFindingDedupIndex(testDedupLimits())
}

func openFinding(t *testing.T, index *impl.FindingDedupIndex, id, fingerprint string, generation uint64, severity int) impl.FindingView {
	t.Helper()
	view, err := index.Open(id, fingerprint, generation, severity)
	if err != nil {
		t.Fatalf("Open(%q, %q, %d, %d) failed: %v", id, fingerprint, generation, severity, err)
	}
	return view
}

func attachOccurrence(t *testing.T, index *impl.FindingDedupIndex, id, occurrence string, weight int) impl.OccurrenceView {
	t.Helper()
	view, err := index.Attach(id, occurrence, weight)
	if err != nil {
		t.Fatalf("Attach(%q, %q, %d) failed: %v", id, occurrence, weight, err)
	}
	return view
}

func commitMerge(t *testing.T, index *impl.FindingDedupIndex, id, occurrence string, batch uint64, weight int) impl.MergeView {
	t.Helper()
	sealed, err := index.Commit(id, occurrence, batch, weight)
	if err != nil {
		t.Fatalf("Commit(%q, %q, %d, %d) failed: %v", id, occurrence, batch, weight, err)
	}
	return sealed
}

// Construction and limits.

func TestNewIndexStartsEmptyAndOpensFinding(t *testing.T) {
	index := newTestIndex()
	if got := len(index.FindingIDs()); got != 0 {
		t.Fatalf("len(FindingIDs()) = %d, want 0", got)
	}
	if got := index.Merged("fp-a"); got != 0 {
		t.Fatalf("Merged() = %d, want 0", got)
	}
	view := openFinding(t, index, "finding-a", "fp-a", 1, 3)
	if view.ID != "finding-a" || view.Fingerprint != "fp-a" || view.Generation != 1 || view.Severity != 3 || view.Occurrences != 0 || view.Merged != 0 || view.Retired {
		t.Fatalf("finding view = %+v, want generation 1 on fingerprint fp-a", view)
	}
	if got := index.Generation("finding-a"); got != 1 {
		t.Fatalf("Generation() = %d, want 1", got)
	}
	if got := index.Fingerprint("finding-a"); got != "fp-a" {
		t.Fatalf("Fingerprint() = %q, want fp-a", got)
	}
	if stats := index.Stats(); stats.Findings != 1 || stats.Merged != 0 || stats.Sealed != 0 {
		t.Fatalf("stats = %+v, want one finding without merges", stats)
	}
}

func TestApplyLimitsReplacesAndRejectsInvalid(t *testing.T) {
	index := newTestIndex()
	limits := impl.DedupLimits{
		MaxFindings:           3,
		MaxOccurrencesPerItem: 2,
		MaxWeightPerItem:      50,
		MaxBatchWeight:        8,
		MaxOutstandingBatch:   4,
		MaxTombstones:         2,
	}
	applied, err := index.ApplyLimits(limits)
	if err != nil {
		t.Fatalf("ApplyLimits failed: %v", err)
	}
	if applied != limits {
		t.Fatalf("applied limits = %+v, want %+v", applied, limits)
	}
	if got := index.Limits(); got != limits {
		t.Fatalf("Limits() = %+v, want %+v", got, limits)
	}
	cases := []impl.DedupLimits{
		{MaxFindings: 0, MaxOccurrencesPerItem: 2, MaxWeightPerItem: 50, MaxBatchWeight: 8, MaxOutstandingBatch: 4, MaxTombstones: 2},
		{MaxFindings: 3, MaxOccurrencesPerItem: 0, MaxWeightPerItem: 50, MaxBatchWeight: 8, MaxOutstandingBatch: 4, MaxTombstones: 2},
		{MaxFindings: 3, MaxOccurrencesPerItem: 2, MaxWeightPerItem: 0, MaxBatchWeight: 8, MaxOutstandingBatch: 4, MaxTombstones: 2},
		{MaxFindings: 3, MaxOccurrencesPerItem: 2, MaxWeightPerItem: 50, MaxBatchWeight: 0, MaxOutstandingBatch: 4, MaxTombstones: 2},
		{MaxFindings: 3, MaxOccurrencesPerItem: 2, MaxWeightPerItem: 50, MaxBatchWeight: 8, MaxOutstandingBatch: 0, MaxTombstones: 2},
		{MaxFindings: 3, MaxOccurrencesPerItem: 2, MaxWeightPerItem: 50, MaxBatchWeight: 8, MaxOutstandingBatch: 4, MaxTombstones: 0},
	}
	for i, invalid := range cases {
		if _, err := index.ApplyLimits(invalid); !errors.Is(err, impl.ErrInvalidArgument) {
			t.Fatalf("case %d: ApplyLimits error = %v, want ErrInvalidArgument", i, err)
		}
	}
	if got := index.Limits(); got != limits {
		t.Fatalf("Limits() = %+v, want the accepted bounds", got)
	}
}

// Main lifecycle.

func TestAttachRegistersOccurrenceWeight(t *testing.T) {
	index := newTestIndex()
	openFinding(t, index, "finding-a", "fp-a", 1, 2)
	view := attachOccurrence(t, index, "finding-a", "host-17", 3)
	if view.Finding != "finding-a" || view.Occurrence != "host-17" || view.Weight != 3 || view.Generation != 1 {
		t.Fatalf("occurrence = %+v, want host-17 with weight 3", view)
	}
	if stored, ok := index.Occurrence("finding-a", "host-17"); !ok || stored.Weight != 3 {
		t.Fatalf("Occurrence() = %+v/%v, want the attached occurrence", stored, ok)
	}
	if occurrences := index.Occurrences("finding-a"); len(occurrences) != 1 || occurrences[0].Occurrence != "host-17" {
		t.Fatalf("Occurrences() = %+v, want one host-17 occurrence", occurrences)
	}
	if stored, ok := index.Finding("finding-a"); !ok || stored.Occurrences != 1 {
		t.Fatalf("Finding() = %+v/%v, want one occurrence", stored, ok)
	}
	if stats := index.Stats(); stats.Occurrences != 1 {
		t.Fatalf("stats = %+v, want one occurrence", stats)
	}
}

func TestCommitSealsMergeAndCountsFingerprint(t *testing.T) {
	index := newTestIndex()
	openFinding(t, index, "finding-a", "fp-a", 1, 4)
	attachOccurrence(t, index, "finding-a", "host-17", 3)
	sealed := commitMerge(t, index, "finding-a", "host-17", 7, 3)
	if sealed.Finding != "finding-a" || sealed.Fingerprint != "fp-a" || sealed.Batch != 7 || sealed.Occurrences != 1 || sealed.Weight != 3 || sealed.Generation != 1 {
		t.Fatalf("merge = %+v, want one occurrence of weight 3 in batch 7", sealed)
	}
	if got := index.Merged("fp-a"); got != 3 {
		t.Fatalf("Merged() = %d, want 3", got)
	}
	if stored, ok := index.Batch("finding-a", 7); !ok || stored.Weight != 3 {
		t.Fatalf("Batch() = %+v/%v, want the sealed merge", stored, ok)
	}
	if stored, ok := index.Finding("finding-a"); !ok || stored.Merged != 3 {
		t.Fatalf("Finding() = %+v/%v, want three merged weight", stored, ok)
	}
	if stored, ok := index.Occurrence("finding-a", "host-17"); !ok || !stored.Debited {
		t.Fatalf("Occurrence() = %+v/%v, want a merged occurrence", stored, ok)
	}
	if stats := index.Stats(); stats.Sealed != 1 || stats.Merged != 3 {
		t.Fatalf("stats = %+v, want one sealed merge holding 3", stats)
	}
}

func TestRollbackReturnsMergedWeight(t *testing.T) {
	index := newTestIndex()
	openFinding(t, index, "finding-a", "fp-a", 1, 2)
	attachOccurrence(t, index, "finding-a", "host-17", 2)
	commitMerge(t, index, "finding-a", "host-17", 4, 6)
	if err := index.Rollback("finding-a", 4); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if _, ok := index.Batch("finding-a", 4); ok {
		t.Fatalf("Batch() still reports the rolled back merge")
	}
	if got := index.Merged("fp-a"); got != 0 {
		t.Fatalf("Merged() = %d, want 0", got)
	}
	if stored, ok := index.Finding("finding-a"); !ok || stored.Merged != 0 || stored.Occurrences != 1 {
		t.Fatalf("Finding() = %+v/%v, want the occurrence without merged weight", stored, ok)
	}
	if stored, ok := index.Occurrence("finding-a", "host-17"); !ok || stored.Debited {
		t.Fatalf("Occurrence() = %+v/%v, want the occurrence returned to pending", stored, ok)
	}
	if stats := index.Stats(); stats.RolledBack != 1 || stats.Sealed != 1 {
		t.Fatalf("stats = %+v, want one rollback after one seal", stats)
	}
}

// Rejections.

func TestOpenRejectsDuplicateAndStaleGeneration(t *testing.T) {
	index := newTestIndex()
	openFinding(t, index, "finding-a", "fp-a", 1, 2)
	if _, err := index.Open("finding-a", "fp-a", 1, 2); !errors.Is(err, impl.ErrFindingExists) {
		t.Fatalf("duplicate generation error = %v, want ErrFindingExists", err)
	}
	if _, err := index.Open("finding-a", "fp-a", 0, 2); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero generation error = %v, want ErrInvalidArgument", err)
	}
	next := openFinding(t, index, "finding-a", "fp-a", 2, 3)
	if next.Generation != 2 {
		t.Fatalf("next generation = %d, want 2", next.Generation)
	}
	if _, err := index.Open("finding-a", "fp-a", 1, 2); !errors.Is(err, impl.ErrStaleGeneration) {
		t.Fatalf("stale generation error = %v, want ErrStaleGeneration", err)
	}
}

func TestAttachRejectsDuplicateAndZeroWeight(t *testing.T) {
	index := newTestIndex()
	openFinding(t, index, "finding-a", "fp-a", 1, 2)
	attachOccurrence(t, index, "finding-a", "host-17", 2)
	if _, err := index.Attach("finding-a", "host-17", 2); !errors.Is(err, impl.ErrOccurrenceExists) {
		t.Fatalf("duplicate occurrence error = %v, want ErrOccurrenceExists", err)
	}
	if _, err := index.Attach("finding-a", "host-18", 0); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero weight error = %v, want ErrInvalidArgument", err)
	}
	if _, err := index.Attach("finding-missing", "host-17", 1); !errors.Is(err, impl.ErrFindingNotFound) {
		t.Fatalf("unknown finding error = %v, want ErrFindingNotFound", err)
	}
	if occurrences := index.Occurrences("finding-a"); len(occurrences) != 1 {
		t.Fatalf("Occurrences() = %+v, want one occurrence", occurrences)
	}
}

func TestCommitRejectsDuplicateAndExhausted(t *testing.T) {
	limits := testDedupLimits()
	limits.MaxWeightPerItem = 10
	index := impl.NewFindingDedupIndex(limits)
	openFinding(t, index, "finding-a", "fp-a", 1, 2)
	attachOccurrence(t, index, "finding-a", "host-17", 2)
	attachOccurrence(t, index, "finding-a", "host-18", 7)
	commitMerge(t, index, "finding-a", "host-17", 1, 4)
	if _, err := index.Commit("finding-a", "host-17", 1, 4); !errors.Is(err, impl.ErrBatchExists) {
		t.Fatalf("duplicate batch error = %v, want ErrBatchExists", err)
	}
	if _, err := index.Commit("finding-a", "host-17", 2, 1); !errors.Is(err, impl.ErrOccurrenceDebited) {
		t.Fatalf("already merged occurrence error = %v, want ErrOccurrenceDebited", err)
	}
	if _, err := index.Commit("finding-a", "host-18", 3, 7); !errors.Is(err, impl.ErrWeightExhausted) {
		t.Fatalf("exhausted weight error = %v, want ErrWeightExhausted", err)
	}
	if _, err := index.Commit("finding-a", "host-99", 4, 1); !errors.Is(err, impl.ErrOccurrenceMissing) {
		t.Fatalf("unknown occurrence error = %v, want ErrOccurrenceMissing", err)
	}
	if got := index.Merged("fp-a"); got != 4 {
		t.Fatalf("Merged() after rejections = %d, want 4", got)
	}
	if stats := index.Stats(); stats.Sealed != 1 || stats.Rejected == 0 {
		t.Fatalf("stats = %+v, want one seal and recorded rejections", stats)
	}
}

// Quotas.

func TestFindingQuotaRejectsExtraFinding(t *testing.T) {
	limits := testDedupLimits()
	limits.MaxFindings = 2
	index := impl.NewFindingDedupIndex(limits)
	openFinding(t, index, "finding-a", "fp-a", 1, 2)
	openFinding(t, index, "finding-b", "fp-b", 1, 2)
	if _, err := index.Open("finding-c", "fp-c", 1, 2); !errors.Is(err, impl.ErrFindingCap) {
		t.Fatalf("finding over capacity error = %v, want ErrFindingCap", err)
	}
	if got := len(index.FindingIDs()); got != 2 {
		t.Fatalf("len(FindingIDs()) = %d, want 2", got)
	}
}

func TestOccurrenceAndBatchQuotaRejectsExtra(t *testing.T) {
	limits := testDedupLimits()
	limits.MaxOccurrencesPerItem = 3
	limits.MaxOutstandingBatch = 2
	index := impl.NewFindingDedupIndex(limits)
	openFinding(t, index, "finding-a", "fp-a", 1, 2)
	attachOccurrence(t, index, "finding-a", "host-17", 1)
	attachOccurrence(t, index, "finding-a", "host-18", 1)
	attachOccurrence(t, index, "finding-a", "host-19", 1)
	if _, err := index.Attach("finding-a", "host-20", 1); !errors.Is(err, impl.ErrOccurrenceCap) {
		t.Fatalf("occurrence over capacity error = %v, want ErrOccurrenceCap", err)
	}
	commitMerge(t, index, "finding-a", "host-17", 1, 1)
	commitMerge(t, index, "finding-a", "host-18", 2, 1)
	if _, err := index.Commit("finding-a", "host-19", 3, 1); !errors.Is(err, impl.ErrBatchCap) {
		t.Fatalf("batch over capacity error = %v, want ErrBatchCap", err)
	}
	if got := len(index.Occurrences("finding-a")); got != 3 {
		t.Fatalf("len(Occurrences()) = %d, want 3", got)
	}
}

// Concurrency.

func TestConcurrentCommitDifferentBatches(t *testing.T) {
	limits := testDedupLimits()
	limits.MaxOccurrencesPerItem = 16
	index := impl.NewFindingDedupIndex(limits)
	openFinding(t, index, "finding-a", "fp-a", 1, 2)
	const workers = 8
	for i := 0; i < workers; i++ {
		attachOccurrence(t, index, "finding-a", fmt.Sprintf("host-%02d", i), 1)
	}
	var wg sync.WaitGroup
	errs := make([]error, workers)
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func(i int) {
			defer wg.Done()
			_, errs[i] = index.Commit("finding-a", fmt.Sprintf("host-%02d", i), uint64(i+1), 1)
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("batch %d failed: %v", i, err)
		}
	}
	if got := index.Merged("fp-a"); got != workers {
		t.Fatalf("Merged() = %d, want %d", got, workers)
	}
	if stats := index.Stats(); stats.Sealed != workers {
		t.Fatalf("stats = %+v, want %d seals", stats, workers)
	}
	for i := 0; i < workers; i++ {
		if _, ok := index.Batch("finding-a", uint64(i+1)); !ok {
			t.Fatalf("batch %d missing from the index", i+1)
		}
		if stored, ok := index.Occurrence("finding-a", fmt.Sprintf("host-%02d", i)); !ok || !stored.Debited {
			t.Fatalf("occurrence %d = %+v/%v, want a merged occurrence", i, stored, ok)
		}
	}
}
