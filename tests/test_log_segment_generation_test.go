package task

import (
	"errors"
	"testing"

	impl "gsb/batch70-go-infra-log-segment-tombstone"
)

// Generation, retirement, export and load.

func TestOpenNextGenerationClearsSegmentsAndBatches(t *testing.T) {
	index := newTestIndex()
	openStream(t, index, "log-edge", 1, 200)
	attachSegment(t, index, "log-edge", "seg-0001", 50)
	commitSegment(t, index, "log-edge", 1, "seg-0001")
	next := openStream(t, index, "log-edge", 2, 120)
	if next.Generation != 2 || next.Capacity != 120 || next.Used != 0 || next.Segments != 0 || next.Batches != 0 {
		t.Fatalf("stream view = %+v, want a clean generation 2 with 120 bytes", next)
	}
	if _, ok := index.Segment("log-edge", "seg-0001"); ok {
		t.Fatalf("Segment() still reports a segment of the old generation")
	}
	if got := index.Outstanding("log-edge"); got != 0 {
		t.Fatalf("Outstanding() after the switch = %d, want 0", got)
	}
	attachSegment(t, index, "log-edge", "seg-0002", 20)
	commitSegment(t, index, "log-edge", 2, "seg-0002")
	if got := index.Remaining("log-edge"); got != 100 {
		t.Fatalf("Remaining() = %d, want 100", got)
	}
	if stats := index.Stats(); stats.Segments != 1 || stats.Bytes != 20 || stats.Sealed != 1 {
		t.Fatalf("stats = %+v, want one segment and one seal", stats)
	}
}

func TestRetireWritesTombstoneAndPrune(t *testing.T) {
	index := newTestIndex()
	if err := index.Retire("log-missing"); !errors.Is(err, impl.ErrStreamNotFound) {
		t.Fatalf("unknown retire error = %v, want ErrStreamNotFound", err)
	}
	openStream(t, index, "log-edge", 1, 200)
	attachSegment(t, index, "log-edge", "seg-0001", 30)
	commitSegment(t, index, "log-edge", 1, "seg-0001")
	if err := index.Retire("log-edge"); !errors.Is(err, impl.ErrStreamBusy) {
		t.Fatalf("retire with a sealed compaction error = %v, want ErrStreamBusy", err)
	}
	if err := index.Rollback("log-edge", "seg-0001"); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if err := index.Retire("log-edge"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if !index.Retired("log-edge") {
		t.Fatalf("Retired() = false, want true")
	}
	if view, ok := index.Stream("log-edge"); !ok || !view.Retired || view.Used != 0 || view.Segments != 0 || view.Batches != 0 {
		t.Fatalf("Stream() = %+v/%v, want a clean retired stream", view, ok)
	}
	tombstone, ok := index.Tombstone("log-edge")
	if !ok || tombstone.Stream != "log-edge" || tombstone.Generation != 1 || tombstone.Segments != 1 || tombstone.Bytes != 30 || tombstone.Batches != 1 {
		t.Fatalf("Tombstone() = %+v/%v, want one tombstone holding the purged segment", tombstone, ok)
	}
	if _, err := index.Commit("log-edge", 1, "seg-0001"); !errors.Is(err, impl.ErrStreamRetired) {
		t.Fatalf("commit after retire error = %v, want ErrStreamRetired", err)
	}
	if _, err := index.Attach("log-edge", "seg-0002", 10); !errors.Is(err, impl.ErrStreamRetired) {
		t.Fatalf("attach after retire error = %v, want ErrStreamRetired", err)
	}
	for _, stream := range []string{"log-b", "log-c"} {
		openStream(t, index, stream, 1, 20)
		if err := index.Retire(stream); err != nil {
			t.Fatalf("Retire(%q) failed: %v", stream, err)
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
	if got := index.PruneTombstones(0); got != 2 {
		t.Fatalf("PruneTombstones(0) = %d, want 2", got)
	}
	if _, ok := index.Tombstone("log-edge"); ok {
		t.Fatalf("Tombstone() still reports the pruned stream")
	}
}

func TestRetireRejectsUnknownAndRetired(t *testing.T) {
	index := newTestIndex()
	if err := index.Retire("log-missing"); !errors.Is(err, impl.ErrStreamNotFound) {
		t.Fatalf("unknown retire error = %v, want ErrStreamNotFound", err)
	}
	openStream(t, index, "log-edge", 1, 20)
	if err := index.Retire("log-edge"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if err := index.Retire("log-edge"); !errors.Is(err, impl.ErrStreamRetired) {
		t.Fatalf("repeated retire error = %v, want ErrStreamRetired", err)
	}
	if got := len(index.Tombstones()); got != 1 {
		t.Fatalf("len(Tombstones()) = %d, want 1", got)
	}
}

func TestRetireRejectsBusy(t *testing.T) {
	index := newTestIndex()
	openStream(t, index, "log-edge", 1, 200)
	attachSegment(t, index, "log-edge", "seg-0001", 30)
	attachSegment(t, index, "log-edge", "seg-0002", 30)
	commitSegment(t, index, "log-edge", 1, "seg-0001")
	if err := index.Retire("log-edge"); !errors.Is(err, impl.ErrStreamBusy) {
		t.Fatalf("busy retire error = %v, want ErrStreamBusy", err)
	}
	if index.Retired("log-edge") {
		t.Fatalf("Retired() = true after a rejected retire")
	}
	if got := index.Outstanding("log-edge"); got != 1 {
		t.Fatalf("Outstanding() after a rejected retire = %d, want 1", got)
	}
	if err := index.Rollback("log-edge", "seg-0001"); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if err := index.Retire("log-edge"); err != nil {
		t.Fatalf("Retire after rollback failed: %v", err)
	}
}

func TestExportLoadRoundTripRestoresIndex(t *testing.T) {
	index := newTestIndex()
	openStream(t, index, "log-edge", 1, 300)
	attachSegment(t, index, "log-edge", "seg-0001", 40)
	attachSegment(t, index, "log-edge", "seg-0002", 20)
	commitSegment(t, index, "log-edge", 1, "seg-0001")
	openStream(t, index, "log-audit", 1, 100)
	attachSegment(t, index, "log-audit", "seg-0009", 10)
	if err := index.Retire("log-audit"); err != nil {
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
	restored := impl.NewLogSegmentIndex(testSegmentLimits())
	if err := restored.LoadLedger(snapshot); err != nil {
		t.Fatalf("LoadLedger failed: %v", err)
	}
	if got := restored.Limits(); got != testSegmentLimits() {
		t.Fatalf("restored Limits() = %+v, want %+v", got, testSegmentLimits())
	}
	view, ok := restored.Stream("log-edge")
	if !ok || view.Generation != 1 || view.Capacity != 300 || view.Used != 60 || view.Segments != 2 || view.Batches != 1 {
		t.Fatalf("restored Stream() = %+v/%v, want two segments and one sealed compaction", view, ok)
	}
	if segment, ok := restored.Segment("log-edge", "seg-0001"); !ok || !segment.Compacted || segment.Size != 40 {
		t.Fatalf("restored Segment() = %+v/%v, want the compacted forty-byte segment", segment, ok)
	}
	if got := restored.Outstanding("log-edge"); got != 1 {
		t.Fatalf("restored Outstanding() = %d, want 1", got)
	}
	if got := restored.Remaining("log-edge"); got != 240 {
		t.Fatalf("restored Remaining() = %d, want 240", got)
	}
	if tombstones := restored.Tombstones(); len(tombstones) != 1 || tombstones[0].Stream != "log-audit" || tombstones[0].Bytes != 10 {
		t.Fatalf("restored Tombstones() = %+v, want the retired audit stream", tombstones)
	}
	if stats := restored.Stats(); stats.Streams != 1 || stats.Retired != 1 || stats.Segments != 2 || stats.Bytes != 60 || stats.Sealed != 1 {
		t.Fatalf("restored stats = %+v, want one active stream and one tombstone", stats)
	}
	commitSegment(t, restored, "log-edge", 1, "seg-0002")
	if got := restored.Outstanding("log-edge"); got != 2 {
		t.Fatalf("Outstanding() after restore and commit = %d, want 2", got)
	}
}

func TestLoadLedgerRejectsMalformedAndKeepsState(t *testing.T) {
	index := newTestIndex()
	openStream(t, index, "log-edge", 1, 100)
	attachSegment(t, index, "log-edge", "seg-0001", 25)
	commitSegment(t, index, "log-edge", 1, "seg-0001")
	if err := index.LoadLedger(impl.SegmentSnapshot{}); !errors.Is(err, impl.ErrBadSnapshot) {
		t.Fatalf("empty snapshot error = %v, want ErrBadSnapshot", err)
	}
	if got := index.Remaining("log-edge"); got != 75 {
		t.Fatalf("Remaining() after rejected load = %d, want 75", got)
	}
	if segment, ok := index.Segment("log-edge", "seg-0001"); !ok || !segment.Compacted {
		t.Fatalf("Segment() after rejected load = %+v/%v, want the compacted segment", segment, ok)
	}
	if got := index.Outstanding("log-edge"); got != 1 {
		t.Fatalf("Outstanding() after rejected load = %d, want 1", got)
	}
	if got := len(index.StreamIDs()); got != 1 {
		t.Fatalf("len(StreamIDs()) after rejected load = %d, want 1", got)
	}
}
