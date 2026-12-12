package task

import (
	"errors"
	"testing"

	impl "gsb/batch70-go-security-finding-dedup-index"
)

// Generation, tombstone, export and load.

func TestOpenNextGenerationClearsMerges(t *testing.T) {
	index := newTestIndex()
	openFinding(t, index, "finding-a", "fp-a", 1, 2)
	attachOccurrence(t, index, "finding-a", "host-17", 1)
	commitMerge(t, index, "finding-a", "host-17", 1, 5)
	commitMerge(t, index, "finding-a", "host-17", 2, 5)
	if got := index.Merged("fp-a"); got != 10 {
		t.Fatalf("Merged() = %d, want 10", got)
	}
	next := openFinding(t, index, "finding-a", "fp-a", 2, 3)
	if next.Generation != 2 || next.Severity != 3 || next.Merged != 0 || next.Occurrences != 1 {
		t.Fatalf("finding view = %+v, want generation 2 without merges and one occurrence", next)
	}
	if got := index.Merged("fp-a"); got != 0 {
		t.Fatalf("Merged() after the switch = %d, want 0", got)
	}
	if _, ok := index.Batch("finding-a", 1); ok {
		t.Fatalf("Batch() still reports a merge of the old generation")
	}
	if occurrences := index.Occurrences("finding-a"); len(occurrences) != 1 || occurrences[0].Debited {
		t.Fatalf("Occurrences() = %+v, want the occurrence to survive the switch in pending state", occurrences)
	}
	commitMerge(t, index, "finding-a", "host-17", 3, 4)
	if got := index.Merged("fp-a"); got != 4 {
		t.Fatalf("Merged() = %d, want 4", got)
	}
}

func TestRetireWritesTombstoneAndPrune(t *testing.T) {
	index := newTestIndex()
	openFinding(t, index, "finding-a", "fp-a", 1, 2)
	attachOccurrence(t, index, "finding-a", "host-17", 1)
	commitMerge(t, index, "finding-a", "host-17", 1, 2)
	if err := index.Retire("finding-a"); !errors.Is(err, impl.ErrMergeBusy) {
		t.Fatalf("retire with sealed merges error = %v, want ErrMergeBusy", err)
	}
	if err := index.Rollback("finding-a", 1); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if err := index.Retire("finding-a"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if !index.Retired("finding-a") {
		t.Fatalf("Retired() = false, want true")
	}
	if view, ok := index.Finding("finding-a"); !ok || !view.Retired {
		t.Fatalf("Finding() = %+v/%v, want a retired finding", view, ok)
	}
	tombstone, ok := index.Tombstone("finding-a")
	if !ok || tombstone.ID != "finding-a" || tombstone.Fingerprint != "fp-a" || tombstone.Generation != 1 || tombstone.Merged != 0 {
		t.Fatalf("Tombstone() = %+v/%v, want a clean tombstone of generation 1", tombstone, ok)
	}
	if got := len(index.Tombstones()); got != 1 {
		t.Fatalf("len(Tombstones()) = %d, want 1", got)
	}
	if _, err := index.Commit("finding-a", "host-17", 2, 1); !errors.Is(err, impl.ErrFindingRetired) {
		t.Fatalf("commit after retire error = %v, want ErrFindingRetired", err)
	}
	for _, id := range []string{"finding-b", "finding-c"} {
		openFinding(t, index, id, "fp-"+id, 1, 2)
		if err := index.Retire(id); err != nil {
			t.Fatalf("Retire(%q) failed: %v", id, err)
		}
	}
	if got := len(index.Tombstones()); got != 3 {
		t.Fatalf("len(Tombstones()) = %d, want 3", got)
	}
	if got := index.PruneTombstones(2); got != 1 {
		t.Fatalf("PruneTombstones(2) = %d, want 1", got)
	}
	if got := len(index.Tombstones()); got != 2 {
		t.Fatalf("len(Tombstones()) = %d, want 2", got)
	}
	if _, ok := index.Tombstone("finding-a"); ok {
		t.Fatalf("Tombstone() still reports the pruned finding")
	}
	if got := index.PruneTombstones(0); got != 2 {
		t.Fatalf("PruneTombstones(0) = %d, want 2", got)
	}
	if got := len(index.Tombstones()); got != 0 {
		t.Fatalf("len(Tombstones()) = %d, want 0", got)
	}
}

func TestExportLoadRoundTripRestoresIndex(t *testing.T) {
	index := newTestIndex()
	openFinding(t, index, "finding-a", "fp-a", 1, 2)
	attachOccurrence(t, index, "finding-a", "host-17", 2)
	commitMerge(t, index, "finding-a", "host-17", 5, 4)
	openFinding(t, index, "finding-b", "fp-b", 1, 3)
	attachOccurrence(t, index, "finding-b", "host-3", 1)
	commitMerge(t, index, "finding-b", "host-3", 6, 3)
	if err := index.Rollback("finding-b", 6); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if err := index.Retire("finding-b"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	snapshot, err := index.ExportLedger()
	if err != nil {
		t.Fatalf("ExportLedger failed: %v", err)
	}
	if got := index.EncodedSize(); got <= 0 {
		t.Fatalf("EncodedSize() = %d, want a positive byte count", got)
	}
	if got := index.CachedBytes(); got <= 0 {
		t.Fatalf("CachedBytes() = %d, want a positive byte count", got)
	}
	restored := impl.NewFindingDedupIndex(testDedupLimits())
	if err := restored.LoadLedger(snapshot); err != nil {
		t.Fatalf("LoadLedger failed: %v", err)
	}
	if got := restored.Limits(); got != testDedupLimits() {
		t.Fatalf("restored Limits() = %+v, want %+v", got, testDedupLimits())
	}
	if got := restored.Generation("finding-a"); got != 1 {
		t.Fatalf("restored Generation() = %d, want 1", got)
	}
	if got := restored.Merged("fp-a"); got != 4 {
		t.Fatalf("restored Merged() = %d, want 4", got)
	}
	if occurrences := restored.Occurrences("finding-a"); len(occurrences) != 1 || occurrences[0].Occurrence != "host-17" || !occurrences[0].Debited {
		t.Fatalf("restored Occurrences() = %+v, want the merged host-17 occurrence", occurrences)
	}
	if merge, ok := restored.Batch("finding-a", 5); !ok || merge.Weight != 4 {
		t.Fatalf("restored Batch() = %+v/%v, want the four-point merge", merge, ok)
	}
	if tombstones := restored.Tombstones(); len(tombstones) != 1 || tombstones[0].ID != "finding-b" {
		t.Fatalf("restored Tombstones() = %+v, want [finding-b]", tombstones)
	}
	if stats := restored.Stats(); stats.Merged != 4 || stats.Tombstones != 1 {
		t.Fatalf("restored stats = %+v, want four merged and one tombstone", stats)
	}
	commitMerge(t, restored, "finding-a", "host-17", 7, 2)
	if got := restored.Merged("fp-a"); got != 6 {
		t.Fatalf("Merged() after restore and commit = %d, want 6", got)
	}
}

func TestLoadLedgerRejectsMalformedAndKeepsState(t *testing.T) {
	index := newTestIndex()
	openFinding(t, index, "finding-a", "fp-a", 1, 2)
	attachOccurrence(t, index, "finding-a", "host-17", 1)
	commitMerge(t, index, "finding-a", "host-17", 1, 2)
	if err := index.LoadLedger(impl.DedupSnapshot{}); !errors.Is(err, impl.ErrBadSnapshot) {
		t.Fatalf("empty snapshot error = %v, want ErrBadSnapshot", err)
	}
	if got := index.Merged("fp-a"); got != 2 {
		t.Fatalf("Merged() after rejected load = %d, want 2", got)
	}
	if _, ok := index.Batch("finding-a", 1); !ok {
		t.Fatalf("Batch() missing after rejected load")
	}
	if got := len(index.FindingIDs()); got != 1 {
		t.Fatalf("len(FindingIDs()) after rejected load = %d, want 1", got)
	}
}

func TestRetireReleasesCapacityAndTombstoneQuota(t *testing.T) {
	limits := testDedupLimits()
	limits.MaxFindings = 2
	limits.MaxTombstones = 1
	index := impl.NewFindingDedupIndex(limits)
	openFinding(t, index, "finding-a", "fp-a", 1, 2)
	openFinding(t, index, "finding-b", "fp-b", 1, 2)
	if _, err := index.Open("finding-c", "fp-c", 1, 2); !errors.Is(err, impl.ErrFindingCap) {
		t.Fatalf("finding cap error = %v, want ErrFindingCap", err)
	}
	if err := index.Retire("finding-a"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if got := len(index.FindingIDs()); got != 1 {
		t.Fatalf("len(FindingIDs()) after retire = %d, want 1", got)
	}
	openFinding(t, index, "finding-c", "fp-c", 1, 2)
	if err := index.Retire("finding-b"); !errors.Is(err, impl.ErrTombstoneCap) {
		t.Fatalf("tombstone over capacity error = %v, want ErrTombstoneCap", err)
	}
	if index.Retired("finding-b") {
		t.Fatalf("Retired() = true after a rejected retire")
	}
	if got := index.PruneTombstones(0); got != 1 {
		t.Fatalf("PruneTombstones(0) = %d, want 1", got)
	}
	if err := index.Retire("finding-b"); err != nil {
		t.Fatalf("Retire after pruning failed: %v", err)
	}
}
