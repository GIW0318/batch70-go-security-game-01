package task

import (
	"errors"
	"testing"

	impl "gsb/batch70-go-infra-topic-partition-index"
)

// Generation, retirement and export.

func TestOpenNextGenerationClearsSpansAndBatches(t *testing.T) {
	index := newTestIndex()
	openPartition(t, index, "orders", 0, 1, 100)
	attachSpan(t, index, "orders", 0, 0, 9)
	commitBatch(t, index, "orders", 0, 1, 1, 10, 19)
	next := openPartition(t, index, "orders", 0, 2, 60)
	if next.Generation != 2 || next.Capacity != 60 || next.High != 0 || next.Spans != 0 || next.Batches != 0 {
		t.Fatalf("partition view = %+v, want a clean generation 2 with a capacity of 60", next)
	}
	if ranges := index.OffsetRanges("orders", 0); len(ranges) != 0 {
		t.Fatalf("OffsetRanges() = %+v, want the old spans to be gone", ranges)
	}
	if _, err := index.Commit("orders", 0, 1, 2, 20, 29); !errors.Is(err, impl.ErrStaleGeneration) {
		t.Fatalf("commit on the old generation error = %v, want ErrStaleGeneration", err)
	}
	span := attachSpan(t, index, "orders", 0, 0, 9)
	if span.Generation != 2 {
		t.Fatalf("span generation = %d, want 2", span.Generation)
	}
	commitBatch(t, index, "orders", 0, 2, 2, 0, 4)
	if got := index.Remaining("orders", 0); got != 55 {
		t.Fatalf("Remaining() = %d, want 55", got)
	}
	if stats := index.Stats(); stats.Spans != 1 || stats.Batches != 1 || stats.High != 5 {
		t.Fatalf("stats = %+v, want one span and one batch at a high watermark of five", stats)
	}
}

func TestRetireWritesTombstoneAndPrune(t *testing.T) {
	index := newTestIndex()
	openPartition(t, index, "orders", 0, 1, 60)
	attachSpan(t, index, "orders", 0, 0, 9)
	commitBatch(t, index, "orders", 0, 1, 1, 0, 4)
	if err := index.Retire("orders", 0); !errors.Is(err, impl.ErrPartitionBusy) {
		t.Fatalf("retire with a committed batch error = %v, want ErrPartitionBusy", err)
	}
	if err := index.Rollback("orders", 0, 1); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if err := index.Retire("orders", 0); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if !index.Retired("orders", 0) {
		t.Fatalf("Retired() = false, want true")
	}
	if view, ok := index.Partition("orders", 0); !ok || !view.Retired || view.Spans != 0 || view.High != 0 {
		t.Fatalf("Partition() = %+v/%v, want a clean retired partition", view, ok)
	}
	tombstones := index.Tombstones()
	if len(tombstones) != 1 || tombstones[0].Topic != "orders" || tombstones[0].Partition != 0 || tombstones[0].Spans != 1 || tombstones[0].High != 0 {
		t.Fatalf("Tombstones() = %+v, want one tombstone of the merged span", tombstones)
	}
	if _, err := index.Commit("orders", 0, 1, 2, 0, 1); !errors.Is(err, impl.ErrPartitionRetired) {
		t.Fatalf("commit after retire error = %v, want ErrPartitionRetired", err)
	}
	if _, err := index.Attach("orders", 0, 30, 39); !errors.Is(err, impl.ErrPartitionRetired) {
		t.Fatalf("attach after retire error = %v, want ErrPartitionRetired", err)
	}
	for _, id := range []struct {
		topic     string
		partition int
	}{{"orders", 1}, {"orders", 2}} {
		openPartition(t, index, id.topic, id.partition, 1, 20)
		if err := index.Retire(id.topic, id.partition); err != nil {
			t.Fatalf("Retire(%q, %d) failed: %v", id.topic, id.partition, err)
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
	if got := len(index.Tombstones()); got != 0 {
		t.Fatalf("len(Tombstones()) = %d, want 0", got)
	}
}

func TestRetireRejectsUnknownAndRetired(t *testing.T) {
	index := newTestIndex()
	if err := index.Retire("orders", 7); !errors.Is(err, impl.ErrPartitionNotFound) {
		t.Fatalf("unknown retire error = %v, want ErrPartitionNotFound", err)
	}
	openPartition(t, index, "orders", 7, 1, 20)
	if err := index.Retire("orders", 7); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if err := index.Retire("orders", 7); !errors.Is(err, impl.ErrPartitionRetired) {
		t.Fatalf("repeated retire error = %v, want ErrPartitionRetired", err)
	}
	if got := len(index.Tombstones()); got != 1 {
		t.Fatalf("len(Tombstones()) = %d, want 1", got)
	}
}

// Quotas.

func TestTombstoneQuotaRejectsExtraRetire(t *testing.T) {
	limits := testLimits()
	limits.MaxTopics = 2
	limits.MaxTombstones = 1
	index := impl.NewTopicPartitionIndex(limits)
	openPartition(t, index, "orders", 0, 1, 20)
	if err := index.Retire("orders", 0); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	openPartition(t, index, "billing", 0, 1, 20)
	if err := index.Retire("billing", 0); !errors.Is(err, impl.ErrTombstoneCap) {
		t.Fatalf("tombstone over capacity error = %v, want ErrTombstoneCap", err)
	}
	if index.Retired("billing", 0) {
		t.Fatalf("Retired() = true after a rejected retire")
	}
	if got := index.PruneTombstones(0); got != 1 {
		t.Fatalf("PruneTombstones(0) = %d, want 1", got)
	}
	if err := index.Retire("billing", 0); err != nil {
		t.Fatalf("Retire after pruning failed: %v", err)
	}
}

// Export and load.

func TestExportLoadRoundTripRestoresIndex(t *testing.T) {
	index := newTestIndex()
	openPartition(t, index, "orders", 0, 1, 90)
	attachSpan(t, index, "orders", 0, 0, 9)
	commitBatch(t, index, "orders", 0, 1, 1, 0, 4)
	openPartition(t, index, "orders", 1, 1, 40)
	attachSpan(t, index, "orders", 1, 100, 119)
	if err := index.Retire("orders", 1); err != nil {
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
	restored := impl.NewTopicPartitionIndex(testLimits())
	if err := restored.LoadLedger(snapshot); err != nil {
		t.Fatalf("LoadLedger failed: %v", err)
	}
	if got := restored.Limits(); got != testLimits() {
		t.Fatalf("restored Limits() = %+v, want %+v", got, testLimits())
	}
	view, ok := restored.Partition("orders", 0)
	if !ok || view.Generation != 1 || view.Capacity != 90 || view.High != 5 || view.Spans != 1 || view.Batches != 1 {
		t.Fatalf("restored Partition() = %+v/%v, want generation 1 with five committed offsets", view, ok)
	}
	if ranges := restored.OffsetRanges("orders", 0); len(ranges) != 1 || ranges[0].Start != 0 || ranges[0].End != 9 {
		t.Fatalf("restored OffsetRanges() = %+v, want the merged span", ranges)
	}
	if got := restored.Remaining("orders", 0); got != 85 {
		t.Fatalf("restored Remaining() = %d, want 85", got)
	}
	if tombstones := restored.Tombstones(); len(tombstones) != 1 || tombstones[0].Topic != "orders" || tombstones[0].Partition != 1 || tombstones[0].Spans != 1 {
		t.Fatalf("restored Tombstones() = %+v, want the retired partition", tombstones)
	}
	if stats := restored.Stats(); stats.Partitions != 1 || stats.Batches != 1 || stats.Tombstones != 1 || stats.High != 5 {
		t.Fatalf("restored stats = %+v, want one active partition, one batch and one tombstone", stats)
	}
	commitBatch(t, restored, "orders", 0, 1, 2, 5, 9)
	if got := restored.Remaining("orders", 0); got != 80 {
		t.Fatalf("Remaining() after restore and commit = %d, want 80", got)
	}
}

func TestLoadLedgerRejectsMalformedAndKeepsState(t *testing.T) {
	index := newTestIndex()
	openPartition(t, index, "orders", 0, 1, 60)
	attachSpan(t, index, "orders", 0, 0, 9)
	commitBatch(t, index, "orders", 0, 1, 1, 0, 4)
	if err := index.LoadLedger(impl.PartitionSnapshot{}); !errors.Is(err, impl.ErrBadSnapshot) {
		t.Fatalf("empty snapshot error = %v, want ErrBadSnapshot", err)
	}
	if got := index.Remaining("orders", 0); got != 55 {
		t.Fatalf("Remaining() after rejected load = %d, want 55", got)
	}
	if ranges := index.OffsetRanges("orders", 0); len(ranges) != 1 {
		t.Fatalf("OffsetRanges() after rejected load = %+v, want one span", ranges)
	}
	if view, ok := index.Partition("orders", 0); !ok || view.High != 5 {
		t.Fatalf("Partition() after rejected load = %+v/%v, want a high watermark of five", view, ok)
	}
	if got := len(index.PartitionIDs()); got != 1 {
		t.Fatalf("len(PartitionIDs()) after rejected load = %d, want 1", got)
	}
}
