package task

import (
	"errors"
	"sync"
	"testing"

	impl "gsb/batch70-go-infra-topic-partition-index"
)

func testLimits() impl.PartitionLimits {
	return impl.PartitionLimits{
		MaxTopics:             4,
		MaxPartitionsPerTopic: 3,
		MaxSpansPerPartition:  4,
		MaxSpanWidth:          64,
		MaxBatchWidth:         32,
		MaxOutstandingBatch:   4,
		MaxTombstones:         6,
	}
}

func newTestIndex() *impl.TopicPartitionIndex {
	return impl.NewTopicPartitionIndex(testLimits())
}

func openPartition(t *testing.T, index *impl.TopicPartitionIndex, topic string, partition int, generation uint64, capacity int64) impl.PartitionView {
	t.Helper()
	view, err := index.Open(topic, partition, generation, capacity)
	if err != nil {
		t.Fatalf("Open(%q, %d, %d, %d) failed: %v", topic, partition, generation, capacity, err)
	}
	return view
}

func attachSpan(t *testing.T, index *impl.TopicPartitionIndex, topic string, partition int, start, end int64) impl.SpanView {
	t.Helper()
	span, err := index.Attach(topic, partition, start, end)
	if err != nil {
		t.Fatalf("Attach(%q, %d, %d, %d) failed: %v", topic, partition, start, end, err)
	}
	return span
}

func commitBatch(t *testing.T, index *impl.TopicPartitionIndex, topic string, partition int, generation uint64, batch uint64, start, end int64) impl.CommitView {
	t.Helper()
	view, err := index.Commit(topic, partition, generation, batch, start, end)
	if err != nil {
		t.Fatalf("Commit(%q, %d, %d, %d, %d, %d) failed: %v", topic, partition, generation, batch, start, end, err)
	}
	return view
}

// Construction and limits.

func TestNewIndexStartsEmptyAndOpensPartition(t *testing.T) {
	index := newTestIndex()
	if got := len(index.PartitionIDs()); got != 0 {
		t.Fatalf("len(PartitionIDs()) = %d, want 0", got)
	}
	if got := index.Limits(); got != testLimits() {
		t.Fatalf("Limits() = %+v, want %+v", got, testLimits())
	}
	view := openPartition(t, index, "orders", 0, 1, 500)
	if view.Topic != "orders" || view.Partition != 0 || view.Generation != 1 || view.Capacity != 500 || view.High != 0 || view.Spans != 0 || view.Retired {
		t.Fatalf("partition view = %+v, want generation 1 with a capacity of 500", view)
	}
	if got := index.Remaining("orders", 0); got != 500 {
		t.Fatalf("Remaining() = %d, want 500", got)
	}
	if stats := index.Stats(); stats.Topics != 1 || stats.Partitions != 1 || stats.Batches != 0 {
		t.Fatalf("stats = %+v, want one topic without batches", stats)
	}
}

func TestApplyLimitsReplacesAndRejectsInvalid(t *testing.T) {
	index := newTestIndex()
	limits := impl.PartitionLimits{
		MaxTopics:             2,
		MaxPartitionsPerTopic: 2,
		MaxSpansPerPartition:  2,
		MaxSpanWidth:          16,
		MaxBatchWidth:         8,
		MaxOutstandingBatch:   2,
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
	cases := []impl.PartitionLimits{
		{MaxTopics: 0, MaxPartitionsPerTopic: 2, MaxSpansPerPartition: 2, MaxSpanWidth: 16, MaxBatchWidth: 8, MaxOutstandingBatch: 2, MaxTombstones: 2},
		{MaxTopics: 2, MaxPartitionsPerTopic: 0, MaxSpansPerPartition: 2, MaxSpanWidth: 16, MaxBatchWidth: 8, MaxOutstandingBatch: 2, MaxTombstones: 2},
		{MaxTopics: 2, MaxPartitionsPerTopic: 2, MaxSpansPerPartition: 0, MaxSpanWidth: 16, MaxBatchWidth: 8, MaxOutstandingBatch: 2, MaxTombstones: 2},
		{MaxTopics: 2, MaxPartitionsPerTopic: 2, MaxSpansPerPartition: 2, MaxSpanWidth: 0, MaxBatchWidth: 8, MaxOutstandingBatch: 2, MaxTombstones: 2},
		{MaxTopics: 2, MaxPartitionsPerTopic: 2, MaxSpansPerPartition: 2, MaxSpanWidth: 16, MaxBatchWidth: 0, MaxOutstandingBatch: 2, MaxTombstones: 2},
		{MaxTopics: 2, MaxPartitionsPerTopic: 2, MaxSpansPerPartition: 2, MaxSpanWidth: 16, MaxBatchWidth: 8, MaxOutstandingBatch: 0, MaxTombstones: 2},
		{MaxTopics: 2, MaxPartitionsPerTopic: 2, MaxSpansPerPartition: 2, MaxSpanWidth: 16, MaxBatchWidth: 8, MaxOutstandingBatch: 2, MaxTombstones: 0},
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

func TestOpenRegistersPartitionGeneration(t *testing.T) {
	index := newTestIndex()
	view := openPartition(t, index, "orders", 0, 2, 300)
	if view.Topic != "orders" || view.Partition != 0 || view.Generation != 2 || view.Capacity != 300 || view.High != 0 || view.Spans != 0 || view.Retired {
		t.Fatalf("partition view = %+v, want generation 2 with a capacity of 300", view)
	}
	if stored, ok := index.Partition("orders", 0); !ok || stored.Capacity != 300 || stored.Generation != 2 {
		t.Fatalf("Partition() = %+v/%v, want the registered partition", stored, ok)
	}
	if got := index.Generation("orders", 0); got != 2 {
		t.Fatalf("Generation() = %d, want 2", got)
	}
	if ids := index.PartitionIDs(); len(ids) != 1 || ids[0] != "orders/0" {
		t.Fatalf("PartitionIDs() = %+v, want [orders/0]", ids)
	}
	if stats := index.Stats(); stats.Topics != 1 || stats.Partitions != 1 || stats.Spans != 0 {
		t.Fatalf("stats = %+v, want one partition without spans", stats)
	}
}

func TestAttachMergesOffsetSpans(t *testing.T) {
	index := newTestIndex()
	openPartition(t, index, "orders", 0, 1, 500)
	first := attachSpan(t, index, "orders", 0, 10, 19)
	if first.Topic != "orders" || first.Partition != 0 || first.Generation != 1 || first.Start != 10 || first.End != 19 {
		t.Fatalf("span = %+v, want the ten to nineteen offset span", first)
	}
	merged := attachSpan(t, index, "orders", 0, 20, 29)
	if merged.Start != 10 || merged.End != 29 {
		t.Fatalf("merged span = %+v, want the adjacent span to merge into ten to twenty-nine", merged)
	}
	attachSpan(t, index, "orders", 0, 12, 15)
	if ranges := index.OffsetRanges("orders", 0); len(ranges) != 1 || ranges[0].Start != 10 || ranges[0].End != 29 {
		t.Fatalf("OffsetRanges() = %+v, want one span from ten to twenty-nine", ranges)
	}
	if stats := index.Stats(); stats.Spans != 1 || stats.Compares == 0 {
		t.Fatalf("stats = %+v, want one merged span with recorded comparisons", stats)
	}
	if view, ok := index.Partition("orders", 0); !ok || view.Spans != 1 {
		t.Fatalf("Partition() = %+v/%v, want one merged span", view, ok)
	}
}

func TestCommitAdvancesHighWatermark(t *testing.T) {
	index := newTestIndex()
	openPartition(t, index, "orders", 0, 1, 100)
	view := commitBatch(t, index, "orders", 0, 1, 7, 0, 9)
	if view.Topic != "orders" || view.Partition != 0 || view.Generation != 1 || view.Batch != 7 || view.Start != 0 || view.End != 9 {
		t.Fatalf("commit = %+v, want batch 7 covering zero to nine", view)
	}
	if got := index.Remaining("orders", 0); got != 90 {
		t.Fatalf("Remaining() = %d, want 90", got)
	}
	if stored, ok := index.Partition("orders", 0); !ok || stored.High != 10 || stored.Batches != 1 {
		t.Fatalf("Partition() = %+v/%v, want a high watermark of ten and one batch", stored, ok)
	}
	if stats := index.Stats(); stats.Batches != 1 || stats.High != 10 {
		t.Fatalf("stats = %+v, want one batch at a high watermark of ten", stats)
	}
}

func TestRollbackRebuildsHighWatermark(t *testing.T) {
	index := newTestIndex()
	openPartition(t, index, "orders", 0, 1, 100)
	commitBatch(t, index, "orders", 0, 1, 7, 0, 9)
	commitBatch(t, index, "orders", 0, 1, 8, 10, 19)
	if err := index.Rollback("orders", 0, 8); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if got := index.Remaining("orders", 0); got != 90 {
		t.Fatalf("Remaining() after one rollback = %d, want 90", got)
	}
	if view, ok := index.Partition("orders", 0); !ok || view.High != 10 || view.Batches != 1 {
		t.Fatalf("Partition() = %+v/%v, want a high watermark of ten and one batch", view, ok)
	}
	if err := index.Rollback("orders", 0, 7); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if got := index.Remaining("orders", 0); got != 100 {
		t.Fatalf("Remaining() after both rollbacks = %d, want 100", got)
	}
	if err := index.Rollback("orders", 0, 9); !errors.Is(err, impl.ErrCommitNotFound) {
		t.Fatalf("unknown batch rollback error = %v, want ErrCommitNotFound", err)
	}
	if stats := index.Stats(); stats.RolledBack != 2 || stats.Batches != 0 {
		t.Fatalf("stats = %+v, want two rollbacks without batches", stats)
	}
}

// Rejections.

func TestOpenRejectsStaleAndDuplicateGeneration(t *testing.T) {
	index := newTestIndex()
	openPartition(t, index, "orders", 0, 1, 50)
	if _, err := index.Open("orders", 0, 1, 50); !errors.Is(err, impl.ErrPartitionExists) {
		t.Fatalf("duplicate generation error = %v, want ErrPartitionExists", err)
	}
	if _, err := index.Open("orders", 0, 0, 50); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero generation error = %v, want ErrInvalidArgument", err)
	}
	next := openPartition(t, index, "orders", 0, 2, 70)
	if next.Generation != 2 || next.Capacity != 70 {
		t.Fatalf("next generation = %+v, want generation 2 with a capacity of 70", next)
	}
	if _, err := index.Open("orders", 0, 1, 50); !errors.Is(err, impl.ErrStaleGeneration) {
		t.Fatalf("stale generation error = %v, want ErrStaleGeneration", err)
	}
	if _, err := index.Open("orders", 0, 2, 70); !errors.Is(err, impl.ErrPartitionExists) {
		t.Fatalf("repeated generation error = %v, want ErrPartitionExists", err)
	}
}

func TestCommitRejectsDuplicateAndExhausted(t *testing.T) {
	index := newTestIndex()
	openPartition(t, index, "orders", 0, 1, 20)
	commitBatch(t, index, "orders", 0, 1, 1, 0, 9)
	if _, err := index.Commit("orders", 0, 1, 1, 0, 9); !errors.Is(err, impl.ErrCommitExists) {
		t.Fatalf("duplicate batch error = %v, want ErrCommitExists", err)
	}
	if _, err := index.Commit("orders", 0, 1, 2, 0, 40); !errors.Is(err, impl.ErrBatchTooWide) {
		t.Fatalf("oversize batch error = %v, want ErrBatchTooWide", err)
	}
	if _, err := index.Commit("orders", 0, 1, 3, 10, 30); !errors.Is(err, impl.ErrOffsetExhausted) {
		t.Fatalf("over capacity batch error = %v, want ErrOffsetExhausted", err)
	}
	if _, err := index.Commit("orders", 0, 2, 4, 10, 15); !errors.Is(err, impl.ErrStaleGeneration) {
		t.Fatalf("stale generation error = %v, want ErrStaleGeneration", err)
	}
	if got := index.Remaining("orders", 0); got != 10 {
		t.Fatalf("Remaining() after rejections = %d, want 10", got)
	}
	if stats := index.Stats(); stats.Rejected == 0 {
		t.Fatalf("stats = %+v, want recorded rejections", stats)
	}
}

// Quotas.

func TestQuotaRejectsExtraTopicPartitionAndSpan(t *testing.T) {
	limits := testLimits()
	limits.MaxTopics = 2
	limits.MaxPartitionsPerTopic = 2
	limits.MaxSpansPerPartition = 2
	index := impl.NewTopicPartitionIndex(limits)
	openPartition(t, index, "orders", 0, 1, 100)
	openPartition(t, index, "orders", 1, 1, 100)
	if _, err := index.Open("orders", 2, 1, 100); !errors.Is(err, impl.ErrPartitionCap) {
		t.Fatalf("partition over capacity error = %v, want ErrPartitionCap", err)
	}
	openPartition(t, index, "billing", 0, 1, 100)
	if _, err := index.Open("audit", 0, 1, 100); !errors.Is(err, impl.ErrTopicCap) {
		t.Fatalf("topic over capacity error = %v, want ErrTopicCap", err)
	}
	attachSpan(t, index, "orders", 0, 0, 9)
	attachSpan(t, index, "orders", 0, 20, 29)
	if _, err := index.Attach("orders", 0, 40, 49); !errors.Is(err, impl.ErrSpanCap) {
		t.Fatalf("span over capacity error = %v, want ErrSpanCap", err)
	}
	if _, err := index.Attach("orders", 1, 30, 29); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("reversed span error = %v, want ErrInvalidArgument", err)
	}
	if _, err := index.Attach("orders", 1, 0, 99); !errors.Is(err, impl.ErrSpanTooWide) {
		t.Fatalf("wide span error = %v, want ErrSpanTooWide", err)
	}
}

// Concurrency.

func TestConcurrentCommitDifferentBatches(t *testing.T) {
	index := newTestIndex()
	openPartition(t, index, "orders", 0, 1, 1000)
	const workers = 8
	var wg sync.WaitGroup
	errs := make([]error, workers)
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func(i int) {
			defer wg.Done()
			start := int64(i * 10)
			_, errs[i] = index.Commit("orders", 0, 1, uint64(i+1), start, start+9)
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("batch %d commit failed: %v", i+1, err)
		}
	}
	if got := index.Remaining("orders", 0); got != 1000-workers*10 {
		t.Fatalf("Remaining() = %d, want %d", got, 1000-workers*10)
	}
	if view, ok := index.Partition("orders", 0); !ok || view.High != workers*10 || view.Batches != workers {
		t.Fatalf("Partition() = %+v/%v, want %d batches at a high watermark of %d", view, ok, workers, workers*10)
	}
	if stats := index.Stats(); stats.Batches != workers || stats.Rejected != 0 {
		t.Fatalf("stats = %+v, want %d batches without rejections", stats, workers)
	}
}
