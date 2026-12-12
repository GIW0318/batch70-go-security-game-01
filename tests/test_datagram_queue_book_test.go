package task

import (
	"errors"
	"sync"
	"testing"

	impl "gsb/batch70-go-infra-datagram-queue-quota"
)

func testQueueLimits() impl.QueueLimits {
	return impl.QueueLimits{
		MaxQueues:          8,
		MaxFlowsPerQueue:   4,
		MaxDepthPerQueue:   1000,
		MaxPacketBytes:     512,
		MaxBatchesPerQueue: 16,
		MaxTombstones:      8,
	}
}

func newTestBook() *impl.DatagramQueueBook {
	return impl.NewDatagramQueueBook(testQueueLimits())
}

func openQueue(t *testing.T, book *impl.DatagramQueueBook, id string, generation uint64, depth int) impl.QueueView {
	t.Helper()
	view, err := book.Open(id, generation, depth)
	if err != nil {
		t.Fatalf("Open(%q, %d, %d) failed: %v", id, generation, depth, err)
	}
	return view
}

func attachFlow(t *testing.T, book *impl.DatagramQueueBook, queue, flow string, maxBytes int) impl.FlowView {
	t.Helper()
	view, err := book.Attach(queue, flow, maxBytes)
	if err != nil {
		t.Fatalf("Attach(%q, %q, %d) failed: %v", queue, flow, maxBytes, err)
	}
	return view
}

func commitDatagram(t *testing.T, book *impl.DatagramQueueBook, queue, flow string, batch uint64, bytes int) impl.DatagramView {
	t.Helper()
	view, err := book.Commit(queue, flow, batch, bytes)
	if err != nil {
		t.Fatalf("Commit(%q, %q, %d, %d) failed: %v", queue, flow, batch, bytes, err)
	}
	return view
}

// Construction and limits.

func TestNewBookStartsEmptyAndOpensQueue(t *testing.T) {
	book := newTestBook()
	if got := len(book.QueueIDs()); got != 0 {
		t.Fatalf("len(QueueIDs()) = %d, want 0", got)
	}
	if got := book.Remaining("queue-a"); got != 0 {
		t.Fatalf("Remaining() = %d, want 0", got)
	}
	view := openQueue(t, book, "queue-a", 1, 40)
	if view.ID != "queue-a" || view.Generation != 1 || view.Depth != 40 || view.Used != 0 || view.Bytes != 0 || view.Flows != 0 || view.Enqueued != 0 || view.Discarded != 0 || view.Retired {
		t.Fatalf("queue view = %+v, want generation 1 with a depth of 40", view)
	}
	if got := book.Remaining("queue-a"); got != 40 {
		t.Fatalf("Remaining() = %d, want 40", got)
	}
	if stats := book.Stats(); stats.Queues != 1 || stats.Enqueued != 0 || stats.Bytes != 0 {
		t.Fatalf("stats = %+v, want one queue without datagrams", stats)
	}
}

func TestApplyLimitsReplacesAndRejectsInvalid(t *testing.T) {
	book := newTestBook()
	limits := impl.QueueLimits{
		MaxQueues:          3,
		MaxFlowsPerQueue:   2,
		MaxDepthPerQueue:   50,
		MaxPacketBytes:     64,
		MaxBatchesPerQueue: 4,
		MaxTombstones:      2,
	}
	applied, err := book.ApplyLimits(limits)
	if err != nil {
		t.Fatalf("ApplyLimits failed: %v", err)
	}
	if applied != limits {
		t.Fatalf("applied limits = %+v, want %+v", applied, limits)
	}
	if got := book.Limits(); got != limits {
		t.Fatalf("Limits() = %+v, want %+v", got, limits)
	}
	openQueue(t, book, "queue-a", 1, 50)
	if got := book.Remaining("queue-a"); got != 50 {
		t.Fatalf("Remaining() = %d, want 50", got)
	}
	cases := []impl.QueueLimits{
		{MaxQueues: 0, MaxFlowsPerQueue: 2, MaxDepthPerQueue: 50, MaxPacketBytes: 64, MaxBatchesPerQueue: 4, MaxTombstones: 2},
		{MaxQueues: 3, MaxFlowsPerQueue: 0, MaxDepthPerQueue: 50, MaxPacketBytes: 64, MaxBatchesPerQueue: 4, MaxTombstones: 2},
		{MaxQueues: 3, MaxFlowsPerQueue: 2, MaxDepthPerQueue: 0, MaxPacketBytes: 64, MaxBatchesPerQueue: 4, MaxTombstones: 2},
		{MaxQueues: 3, MaxFlowsPerQueue: 2, MaxDepthPerQueue: 50, MaxPacketBytes: 0, MaxBatchesPerQueue: 4, MaxTombstones: 2},
		{MaxQueues: 3, MaxFlowsPerQueue: 2, MaxDepthPerQueue: 50, MaxPacketBytes: 64, MaxBatchesPerQueue: 0, MaxTombstones: 2},
		{MaxQueues: 3, MaxFlowsPerQueue: 2, MaxDepthPerQueue: 50, MaxPacketBytes: 64, MaxBatchesPerQueue: 4, MaxTombstones: 0},
	}
	for i, invalid := range cases {
		if _, err := book.ApplyLimits(invalid); !errors.Is(err, impl.ErrInvalidArgument) {
			t.Fatalf("case %d: ApplyLimits error = %v, want ErrInvalidArgument", i, err)
		}
	}
	if got := book.Limits(); got != limits {
		t.Fatalf("Limits() = %+v, want the accepted bounds", got)
	}
}

// Main lifecycle.

func TestOpenRegistersQueueDepth(t *testing.T) {
	book := newTestBook()
	view := openQueue(t, book, "queue-a", 1, 60)
	if view.ID != "queue-a" || view.Generation != 1 || view.Depth != 60 || view.Used != 0 || view.Bytes != 0 || view.Flows != 0 || view.Retired {
		t.Fatalf("queue view = %+v, want generation 1 with a depth of 60", view)
	}
	if stored, ok := book.Queue("queue-a"); !ok || stored.Depth != 60 || stored.Generation != 1 {
		t.Fatalf("Queue() = %+v/%v, want the registered queue", stored, ok)
	}
	if ids := book.QueueIDs(); len(ids) != 1 || ids[0] != "queue-a" {
		t.Fatalf("QueueIDs() = %+v, want [queue-a]", ids)
	}
	if stats := book.Stats(); stats.Queues != 1 || stats.Retired != 0 || stats.Discarded != 0 {
		t.Fatalf("stats = %+v, want one active queue without discards", stats)
	}
}

func TestAttachRegistersFlowLimits(t *testing.T) {
	book := newTestBook()
	openQueue(t, book, "queue-a", 1, 60)
	view := attachFlow(t, book, "queue-a", "api", 256)
	if view.Queue != "queue-a" || view.Flow != "api" || view.MaxBytes != 256 || view.Generation != 1 {
		t.Fatalf("flow = %+v, want api with a 256 byte limit", view)
	}
	if stored, ok := book.Flow("queue-a", "api"); !ok || stored.MaxBytes != 256 {
		t.Fatalf("Flow() = %+v/%v, want the attached flow", stored, ok)
	}
	if flows := book.Flows("queue-a"); len(flows) != 1 || flows[0].Flow != "api" {
		t.Fatalf("Flows() = %+v, want one api flow", flows)
	}
	if stats := book.Stats(); stats.Flows != 1 {
		t.Fatalf("stats = %+v, want one flow", stats)
	}
	if got := book.Remaining("queue-a"); got != 60 {
		t.Fatalf("Remaining() = %d, want the flow to leave the depth alone", got)
	}
}

func TestCommitEnqueuesDatagramAndDebitsDepth(t *testing.T) {
	book := newTestBook()
	openQueue(t, book, "queue-a", 1, 40)
	attachFlow(t, book, "queue-a", "api", 256)
	datagram := commitDatagram(t, book, "queue-a", "api", 7, 128)
	if datagram.Queue != "queue-a" || datagram.Flow != "api" || datagram.Batch != 7 || datagram.Bytes != 128 || datagram.Generation != 1 {
		t.Fatalf("datagram = %+v, want 128 bytes in batch 7 of generation 1", datagram)
	}
	if got := book.Remaining("queue-a"); got != 39 {
		t.Fatalf("Remaining() = %d, want 39", got)
	}
	if stored, ok := book.Datagram("queue-a", 7); !ok || stored.Bytes != 128 {
		t.Fatalf("Datagram() = %+v/%v, want the enqueued batch", stored, ok)
	}
	if batches := book.Datagrams("queue-a"); len(batches) != 1 || batches[0].Batch != 7 {
		t.Fatalf("Datagrams() = %+v, want batch 7", batches)
	}
	if view, ok := book.Queue("queue-a"); !ok || view.Used != 1 || view.Bytes != 128 || view.Enqueued != 1 {
		t.Fatalf("Queue() = %+v/%v, want one enqueued datagram holding 128 bytes", view, ok)
	}
	if stats := book.Stats(); stats.Enqueued != 1 || stats.Bytes != 128 {
		t.Fatalf("stats = %+v, want one datagram holding 128 bytes", stats)
	}
}

func TestRollbackDiscardsDatagram(t *testing.T) {
	book := newTestBook()
	openQueue(t, book, "queue-a", 1, 40)
	attachFlow(t, book, "queue-a", "api", 256)
	commitDatagram(t, book, "queue-a", "api", 4, 64)
	if err := book.Rollback("queue-a", 4); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if got := book.Remaining("queue-a"); got != 40 {
		t.Fatalf("Remaining() = %d, want 40", got)
	}
	if _, ok := book.Datagram("queue-a", 4); ok {
		t.Fatalf("Datagram() still reports the rolled back batch")
	}
	if view, ok := book.Queue("queue-a"); !ok || view.Used != 0 || view.Bytes != 0 || view.Enqueued != 1 || view.Discarded != 1 {
		t.Fatalf("Queue() = %+v/%v, want one enqueued and one discarded datagram", view, ok)
	}
	discard, ok := book.Discard("queue-a", 4)
	if !ok || discard.Queue != "queue-a" || discard.Batch != 4 || discard.Bytes != 64 || discard.Reason != "rolled back" {
		t.Fatalf("Discard() = %+v/%v, want a rolled back record of 64 bytes", discard, ok)
	}
	if records := book.Discards("queue-a"); len(records) != 1 {
		t.Fatalf("Discards() = %+v, want one discard record", records)
	}
	if stats := book.Stats(); stats.RolledBack != 1 || stats.Discarded != 1 {
		t.Fatalf("stats = %+v, want one rollback and one discard", stats)
	}
	commitDatagram(t, book, "queue-a", "api", 4, 32)
	if got := book.Remaining("queue-a"); got != 39 {
		t.Fatalf("Remaining() after reusing the batch number = %d, want 39", got)
	}
	if err := book.Rollback("queue-a", 9); !errors.Is(err, impl.ErrBatchNotFound) {
		t.Fatalf("unknown batch error = %v, want ErrBatchNotFound", err)
	}
}

// Rejections.

func TestOpenRejectsStaleAndDuplicateGeneration(t *testing.T) {
	book := newTestBook()
	openQueue(t, book, "queue-a", 1, 50)
	if _, err := book.Open("queue-a", 1, 50); !errors.Is(err, impl.ErrQueueExists) {
		t.Fatalf("duplicate generation error = %v, want ErrQueueExists", err)
	}
	if _, err := book.Open("queue-a", 0, 50); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero generation error = %v, want ErrInvalidArgument", err)
	}
	if _, err := book.Open("queue-a", 2, 0); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero depth error = %v, want ErrInvalidArgument", err)
	}
	if _, err := book.Open("queue-b", 1, 1001); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("over depth error = %v, want ErrInvalidArgument", err)
	}
	next := openQueue(t, book, "queue-a", 2, 60)
	if next.Generation != 2 || next.Depth != 60 {
		t.Fatalf("next generation = %+v, want generation 2 with a depth of 60", next)
	}
	if _, err := book.Open("queue-a", 1, 50); !errors.Is(err, impl.ErrStaleGeneration) {
		t.Fatalf("stale generation error = %v, want ErrStaleGeneration", err)
	}
}

func TestCommitRejectsDuplicateBatch(t *testing.T) {
	book := newTestBook()
	openQueue(t, book, "queue-a", 1, 10)
	attachFlow(t, book, "queue-a", "api", 128)
	commitDatagram(t, book, "queue-a", "api", 1, 64)
	if _, err := book.Commit("queue-a", "api", 1, 64); !errors.Is(err, impl.ErrBatchExists) {
		t.Fatalf("duplicate batch error = %v, want ErrBatchExists", err)
	}
	if _, err := book.Commit("queue-a", "api", 2, 0); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero bytes error = %v, want ErrInvalidArgument", err)
	}
	if _, err := book.Commit("queue-a", "api", 3, 200); !errors.Is(err, impl.ErrDatagramTooBig) {
		t.Fatalf("over flow limit error = %v, want ErrDatagramTooBig", err)
	}
	if _, err := book.Commit("queue-a", "", 4, 16); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("empty flow error = %v, want ErrInvalidArgument", err)
	}
	if _, err := book.Commit("queue-a", "cdn", 5, 16); !errors.Is(err, impl.ErrFlowNotFound) {
		t.Fatalf("unknown flow error = %v, want ErrFlowNotFound", err)
	}
	if _, err := book.Commit("queue-missing", "api", 6, 16); !errors.Is(err, impl.ErrQueueNotFound) {
		t.Fatalf("unknown queue error = %v, want ErrQueueNotFound", err)
	}
	if got := book.Outstanding("queue-a"); got != 1 {
		t.Fatalf("Outstanding() after rejections = %d, want 1", got)
	}
	if stats := book.Stats(); stats.Enqueued != 1 || stats.Rejected == 0 {
		t.Fatalf("stats = %+v, want one enqueue and recorded rejections", stats)
	}
}

func TestCommitRejectsFullQueueAndOversizePacket(t *testing.T) {
	book := newTestBook()
	openQueue(t, book, "queue-a", 1, 2)
	attachFlow(t, book, "queue-a", "api", 512)
	commitDatagram(t, book, "queue-a", "api", 1, 100)
	commitDatagram(t, book, "queue-a", "api", 2, 100)
	if _, err := book.Commit("queue-a", "api", 3, 100); !errors.Is(err, impl.ErrQueueFull) {
		t.Fatalf("full queue error = %v, want ErrQueueFull", err)
	}
	if _, err := book.Commit("queue-a", "api", 4, 600); !errors.Is(err, impl.ErrDatagramTooBig) {
		t.Fatalf("over packet limit error = %v, want ErrDatagramTooBig", err)
	}
	if got := book.Remaining("queue-a"); got != 0 {
		t.Fatalf("Remaining() = %d, want 0", got)
	}
	if err := book.Rollback("queue-a", 1); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	commitDatagram(t, book, "queue-a", "api", 3, 100)
	if got := book.Remaining("queue-a"); got != 0 {
		t.Fatalf("Remaining() after the reused slot = %d, want 0", got)
	}
	if got := book.Outstanding("queue-a"); got != 2 {
		t.Fatalf("Outstanding() = %d, want 2", got)
	}
}

// Quotas.

func TestQueueAndFlowQuotaRejectsExtra(t *testing.T) {
	small := impl.NewDatagramQueueBook(impl.QueueLimits{
		MaxQueues:          2,
		MaxFlowsPerQueue:   2,
		MaxDepthPerQueue:   100,
		MaxPacketBytes:     64,
		MaxBatchesPerQueue: 2,
		MaxTombstones:      1,
	})
	openQueue(t, small, "queue-a", 1, 20)
	openQueue(t, small, "queue-b", 1, 20)
	if _, err := small.Open("queue-c", 1, 20); !errors.Is(err, impl.ErrQueueCap) {
		t.Fatalf("queue over capacity error = %v, want ErrQueueCap", err)
	}
	if err := small.Retire("queue-a"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	openQueue(t, small, "queue-d", 1, 20)
	if got := len(small.QueueIDs()); got != 2 {
		t.Fatalf("len(QueueIDs()) = %d, want 2 active queues", got)
	}
	attachFlow(t, small, "queue-d", "api", 32)
	attachFlow(t, small, "queue-d", "cdn", 32)
	if _, err := small.Attach("queue-d", "mail", 32); !errors.Is(err, impl.ErrFlowCap) {
		t.Fatalf("flow over capacity error = %v, want ErrFlowCap", err)
	}
	commitDatagram(t, small, "queue-d", "api", 1, 16)
	commitDatagram(t, small, "queue-d", "cdn", 2, 16)
	if _, err := small.Commit("queue-d", "api", 3, 16); !errors.Is(err, impl.ErrBatchCap) {
		t.Fatalf("batch over capacity error = %v, want ErrBatchCap", err)
	}
	if err := small.Rollback("queue-d", 1); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	commitDatagram(t, small, "queue-d", "api", 3, 16)
	if err := small.Retire("queue-b"); !errors.Is(err, impl.ErrTombstoneCap) {
		t.Fatalf("tombstone over capacity error = %v, want ErrTombstoneCap", err)
	}
	if small.Retired("queue-b") {
		t.Fatalf("Retired() = true after a rejected retire")
	}
	if got := small.PruneTombstones(0); got != 1 {
		t.Fatalf("PruneTombstones(0) = %d, want 1", got)
	}
	if err := small.Retire("queue-b"); err != nil {
		t.Fatalf("Retire after pruning failed: %v", err)
	}
}

// Concurrency.

func TestConcurrentCommitDifferentBatches(t *testing.T) {
	book := newTestBook()
	openQueue(t, book, "queue-a", 1, 1000)
	attachFlow(t, book, "queue-a", "api", 512)
	const workers = 8
	var wg sync.WaitGroup
	errs := make([]error, workers)
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func(i int) {
			defer wg.Done()
			_, errs[i] = book.Commit("queue-a", "api", uint64(i+1), 64)
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("batch %d failed: %v", i+1, err)
		}
	}
	if got := book.Remaining("queue-a"); got != 1000-workers {
		t.Fatalf("Remaining() = %d, want %d", got, 1000-workers)
	}
	if batches := book.Datagrams("queue-a"); len(batches) != workers {
		t.Fatalf("Datagrams() = %d, want %d", len(batches), workers)
	}
	for i := 0; i < workers; i++ {
		if _, ok := book.Datagram("queue-a", uint64(i+1)); !ok {
			t.Fatalf("batch %d missing from the book", i+1)
		}
	}
	if stats := book.Stats(); stats.Enqueued != workers || stats.Bytes != workers*64 {
		t.Fatalf("stats = %+v, want %d datagrams holding %d bytes", stats, workers, workers*64)
	}
}
