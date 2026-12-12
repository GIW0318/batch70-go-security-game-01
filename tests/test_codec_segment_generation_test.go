package task

import (
	"errors"
	"testing"

	impl "gsb/batch70-go-game-codec-segment-generation"
)

// Generation, tombstone, export and load.

func TestOpenNextGenerationClearsOutstanding(t *testing.T) {
	ledger := newTestLedger()
	openSegment(t, ledger, "segment-a", 1, 500)
	attachPass(t, ledger, "segment-a", "keyframe", 1)
	commitRound(t, ledger, "segment-a", "keyframe", 1, 5)
	commitRound(t, ledger, "segment-a", "keyframe", 2, 4)
	if got := ledger.Spent("segment-a"); got != 9 {
		t.Fatalf("Spent() = %d, want 9", got)
	}
	next := openSegment(t, ledger, "segment-a", 2, 800)
	if next.Generation != 2 || next.Capacity != 800 || next.Spent != 0 || next.Passes != 1 || next.Retired {
		t.Fatalf("segment view = %+v, want a clean generation 2 with the pass kept", next)
	}
	if got := ledger.Spent("segment-a"); got != 0 {
		t.Fatalf("Spent() after the switch = %d, want 0", got)
	}
	if got := ledger.Outstanding("segment-a"); got != 0 {
		t.Fatalf("Outstanding() after the switch = %d, want 0", got)
	}
	if got := ledger.Remaining("segment-a"); got != 800 {
		t.Fatalf("Remaining() after the switch = %d, want 800", got)
	}
	commitRound(t, ledger, "segment-a", "keyframe", 3, 7)
	if got := ledger.Spent("segment-a"); got != 7 {
		t.Fatalf("Spent() = %d, want 7", got)
	}
}

func TestRetireWritesTombstoneAndPrune(t *testing.T) {
	ledger := newTestLedger()
	openSegment(t, ledger, "segment-a", 1, 100)
	attachPass(t, ledger, "segment-a", "keyframe", 1)
	commitRound(t, ledger, "segment-a", "keyframe", 1, 2)
	if err := ledger.Retire("segment-a"); !errors.Is(err, impl.ErrSegmentBusy) {
		t.Fatalf("retire with sealed rounds error = %v, want ErrSegmentBusy", err)
	}
	if err := ledger.Rollback("segment-a", 1); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if err := ledger.Retire("segment-a"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if !ledger.Retired("segment-a") {
		t.Fatalf("Retired() = false, want true")
	}
	if view, ok := ledger.Segment("segment-a"); !ok || !view.Retired {
		t.Fatalf("Segment() = %+v/%v, want a retired segment", view, ok)
	}
	tombstone, ok := ledger.Tombstone("segment-a")
	if !ok || tombstone.ID != "segment-a" || tombstone.Generation != 1 || tombstone.Rounds != 1 || tombstone.Spent != 0 {
		t.Fatalf("Tombstone() = %+v/%v, want one sealed round and no held budget", tombstone, ok)
	}
	if _, err := ledger.Attach("segment-a", "inter", 1); !errors.Is(err, impl.ErrSegmentRetired) {
		t.Fatalf("attach after retire error = %v, want ErrSegmentRetired", err)
	}
	if _, err := ledger.Commit("segment-a", "keyframe", 2, 1); !errors.Is(err, impl.ErrSegmentRetired) {
		t.Fatalf("commit after retire error = %v, want ErrSegmentRetired", err)
	}
	for _, id := range []string{"segment-b", "segment-c"} {
		openSegment(t, ledger, id, 1, 100)
		if err := ledger.Retire(id); err != nil {
			t.Fatalf("Retire(%q) failed: %v", id, err)
		}
	}
	if got := len(ledger.Tombstones()); got != 3 {
		t.Fatalf("len(Tombstones()) = %d, want 3", got)
	}
	if got := ledger.PruneTombstones(2); got != 1 {
		t.Fatalf("PruneTombstones(2) = %d, want 1", got)
	}
	if _, ok := ledger.Tombstone("segment-a"); ok {
		t.Fatalf("Tombstone() still reports the pruned segment")
	}
	if got := ledger.PruneTombstones(0); got != 2 {
		t.Fatalf("PruneTombstones(0) = %d, want 2", got)
	}
}

func TestExportLoadRoundTripRestoresLedger(t *testing.T) {
	ledger := newTestLedger()
	openSegment(t, ledger, "segment-a", 1, 800)
	attachPass(t, ledger, "segment-a", "keyframe", 2)
	commitRound(t, ledger, "segment-a", "keyframe", 5, 4)
	openSegment(t, ledger, "segment-b", 1, 400)
	attachPass(t, ledger, "segment-b", "inter", 1)
	commitRound(t, ledger, "segment-b", "inter", 6, 3)
	if err := ledger.Rollback("segment-b", 6); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if err := ledger.Retire("segment-b"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	snapshot, err := ledger.ExportLedger()
	if err != nil {
		t.Fatalf("ExportLedger failed: %v", err)
	}
	restored := impl.NewCodecSegmentLedger(testSegmentLimits())
	if err := restored.LoadLedger(snapshot); err != nil {
		t.Fatalf("LoadLedger failed: %v", err)
	}
	if got := restored.Limits(); got != testSegmentLimits() {
		t.Fatalf("restored Limits() = %+v, want %+v", got, testSegmentLimits())
	}
	if segment, ok := restored.Segment("segment-a"); !ok || segment.Generation != 1 || segment.Spent != 8 || segment.Passes != 1 {
		t.Fatalf("restored Segment() = %+v/%v, want generation 1 holding 8", segment, ok)
	}
	if passes := restored.Passes("segment-a"); len(passes) != 1 || passes[0].Weight != 2 {
		t.Fatalf("restored Passes() = %+v, want the keyframe pass with weight 2", passes)
	}
	if got := restored.Outstanding("segment-a"); got != 1 {
		t.Fatalf("restored Outstanding() = %d, want 1", got)
	}
	if tombstones := restored.Tombstones(); len(tombstones) != 1 || tombstones[0] != "segment-b" {
		t.Fatalf("restored Tombstones() = %+v, want [segment-b]", tombstones)
	}
	commitRound(t, restored, "segment-a", "keyframe", 7, 2)
	if got := restored.Spent("segment-a"); got != 12 {
		t.Fatalf("Spent() after restore and commit = %d, want 12", got)
	}
}

func TestLoadLedgerRejectsMalformedAndKeepsState(t *testing.T) {
	ledger := newTestLedger()
	openSegment(t, ledger, "segment-a", 1, 500)
	attachPass(t, ledger, "segment-a", "keyframe", 1)
	commitRound(t, ledger, "segment-a", "keyframe", 1, 3)
	if err := ledger.LoadLedger(impl.SegmentSnapshot{}); !errors.Is(err, impl.ErrBadSnapshot) {
		t.Fatalf("empty snapshot error = %v, want ErrBadSnapshot", err)
	}
	if got := ledger.Spent("segment-a"); got != 3 {
		t.Fatalf("Spent() after rejected load = %d, want 3", got)
	}
	if passes := ledger.Passes("segment-a"); len(passes) != 1 {
		t.Fatalf("Passes() after rejected load = %+v, want one pass", passes)
	}
	if got := len(ledger.SegmentIDs()); got != 1 {
		t.Fatalf("len(SegmentIDs()) after rejected load = %d, want 1", got)
	}
}

func TestRetireRejectsUnknownAndRetired(t *testing.T) {
	ledger := newTestLedger()
	if err := ledger.Retire("segment-missing"); !errors.Is(err, impl.ErrSegmentNotFound) {
		t.Fatalf("unknown retire error = %v, want ErrSegmentNotFound", err)
	}
	openSegment(t, ledger, "segment-a", 1, 100)
	if err := ledger.Retire("segment-a"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if err := ledger.Retire("segment-a"); !errors.Is(err, impl.ErrSegmentRetired) {
		t.Fatalf("repeated retire error = %v, want ErrSegmentRetired", err)
	}
	if got := len(ledger.Tombstones()); got != 1 {
		t.Fatalf("len(Tombstones()) = %d, want 1", got)
	}
}
