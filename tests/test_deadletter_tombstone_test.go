package task

import (
	"errors"
	"sync"
	"testing"

	impl "gsb/batch70-go-infra-deadletter-tombstone"
)

func testLimits() impl.DeadLetterLimits {
	return impl.DeadLetterLimits{
		MaxQueues:           5,
		MaxLettersPerQueue:  4,
		MaxBytesPerQueue:    1000,
		MaxOutstandingBatch: 4,
		MaxTombstones:       6,
	}
}

func newTestBook() *impl.DeadLetterBook {
	return impl.NewDeadLetterBook(testLimits())
}

func openQueue(t *testing.T, book *impl.DeadLetterBook, queue string, generation uint64, capacity int) impl.QueueView {
	t.Helper()
	view, err := book.Open(queue, generation, capacity)
	if err != nil {
		t.Fatalf("Open(%q, %d, %d) failed: %v", queue, generation, capacity, err)
	}
	return view
}

func attachLetter(t *testing.T, book *impl.DeadLetterBook, queue, message, reason string, size int) impl.LetterView {
	t.Helper()
	letter, err := book.Attach(queue, message, reason, size)
	if err != nil {
		t.Fatalf("Attach(%q, %q, %q, %d) failed: %v", queue, message, reason, size, err)
	}
	return letter
}

func commitLetter(t *testing.T, book *impl.DeadLetterBook, queue string, generation uint64, batch uint64, message string) impl.BatchView {
	t.Helper()
	sealed, err := book.Commit(queue, generation, batch, message)
	if err != nil {
		t.Fatalf("Commit(%q, %d, %d, %q) failed: %v", queue, generation, batch, message, err)
	}
	return sealed
}

// Construction and limits.

func TestNewBookStartsEmptyAndOpensQueue(t *testing.T) {
	book := newTestBook()
	if got := len(book.QueueIDs()); got != 0 {
		t.Fatalf("len(QueueIDs()) = %d, want 0", got)
	}
	if got := book.Limits(); got != testLimits() {
		t.Fatalf("Limits() = %+v, want %+v", got, testLimits())
	}
	view := openQueue(t, book, "dlq-orders", 1, 200)
	if view.ID != "dlq-orders" || view.Generation != 1 || view.Capacity != 200 || view.Used != 0 || view.Letters != 0 || view.Batches != 0 || view.Retired {
		t.Fatalf("queue view = %+v, want generation 1 with a capacity of 200", view)
	}
	if got := book.Remaining("dlq-orders"); got != 200 {
		t.Fatalf("Remaining() = %d, want 200", got)
	}
	if stats := book.Stats(); stats.Queues != 1 || stats.Letters != 0 || stats.Bytes != 0 || stats.Batches != 0 {
		t.Fatalf("stats = %+v, want one queue without dead letters", stats)
	}
}

func TestApplyLimitsReplacesAndRejectsInvalid(t *testing.T) {
	book := newTestBook()
	limits := impl.DeadLetterLimits{
		MaxQueues:           2,
		MaxLettersPerQueue:  2,
		MaxBytesPerQueue:    60,
		MaxOutstandingBatch: 2,
		MaxTombstones:       2,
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
	cases := []impl.DeadLetterLimits{
		{MaxQueues: 0, MaxLettersPerQueue: 2, MaxBytesPerQueue: 60, MaxOutstandingBatch: 2, MaxTombstones: 2},
		{MaxQueues: 2, MaxLettersPerQueue: 0, MaxBytesPerQueue: 60, MaxOutstandingBatch: 2, MaxTombstones: 2},
		{MaxQueues: 2, MaxLettersPerQueue: 2, MaxBytesPerQueue: 0, MaxOutstandingBatch: 2, MaxTombstones: 2},
		{MaxQueues: 2, MaxLettersPerQueue: 2, MaxBytesPerQueue: 60, MaxOutstandingBatch: 0, MaxTombstones: 2},
		{MaxQueues: 2, MaxLettersPerQueue: 2, MaxBytesPerQueue: 60, MaxOutstandingBatch: 2, MaxTombstones: 0},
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

func TestOpenRegistersQueueGeneration(t *testing.T) {
	book := newTestBook()
	view := openQueue(t, book, "dlq-orders", 2, 300)
	if view.ID != "dlq-orders" || view.Generation != 2 || view.Capacity != 300 || view.Used != 0 || view.Letters != 0 || view.Batches != 0 || view.Retired {
		t.Fatalf("queue view = %+v, want generation 2 with a capacity of 300", view)
	}
	if stored, ok := book.Queue("dlq-orders"); !ok || stored.Capacity != 300 || stored.Generation != 2 {
		t.Fatalf("Queue() = %+v/%v, want the registered queue", stored, ok)
	}
	if got := book.Generation("dlq-orders"); got != 2 {
		t.Fatalf("Generation() = %d, want 2", got)
	}
	if ids := book.QueueIDs(); len(ids) != 1 || ids[0] != "dlq-orders" {
		t.Fatalf("QueueIDs() = %+v, want [dlq-orders]", ids)
	}
	if stats := book.Stats(); stats.Queues != 1 || stats.Letters != 0 {
		t.Fatalf("stats = %+v, want one queue without dead letters", stats)
	}
}

func TestAttachRegistersDeadLetter(t *testing.T) {
	book := newTestBook()
	openQueue(t, book, "dlq-orders", 1, 200)
	letter := attachLetter(t, book, "dlq-orders", "msg-1", "lease expired", 40)
	if letter.Queue != "dlq-orders" || letter.Message != "msg-1" || letter.Reason != "lease expired" || letter.Size != 40 || letter.Generation != 1 || letter.Committed {
		t.Fatalf("letter = %+v, want a pending forty byte dead letter", letter)
	}
	if stored, ok := book.Letter("dlq-orders", "msg-1"); !ok || stored.Size != 40 || stored.Committed {
		t.Fatalf("Letter() = %+v/%v, want the registered dead letter", stored, ok)
	}
	if letters := book.Letters("dlq-orders"); len(letters) != 1 || letters[0].Message != "msg-1" {
		t.Fatalf("Letters() = %+v, want one dead letter", letters)
	}
	if got := book.Remaining("dlq-orders"); got != 160 {
		t.Fatalf("Remaining() = %d, want 160", got)
	}
	if stats := book.Stats(); stats.Letters != 1 || stats.Bytes != 40 {
		t.Fatalf("stats = %+v, want one dead letter holding forty bytes", stats)
	}
}

func TestCommitSealsBatchAndRollbackUnseals(t *testing.T) {
	book := newTestBook()
	openQueue(t, book, "dlq-orders", 1, 300)
	attachLetter(t, book, "dlq-orders", "msg-1", "lease expired", 40)
	sealed := commitLetter(t, book, "dlq-orders", 1, 9, "msg-1")
	if sealed.Queue != "dlq-orders" || sealed.Batch != 9 || sealed.Message != "msg-1" || sealed.Size != 40 || sealed.Generation != 1 {
		t.Fatalf("batch = %+v, want batch 9 sealing msg-1", sealed)
	}
	if got := book.Outstanding("dlq-orders"); got != 1 {
		t.Fatalf("Outstanding() = %d, want 1", got)
	}
	if letter, ok := book.Letter("dlq-orders", "msg-1"); !ok || !letter.Committed {
		t.Fatalf("Letter() = %+v/%v, want a sealed dead letter", letter, ok)
	}
	if stored, ok := book.Batch("dlq-orders", 9); !ok || stored.Size != 40 {
		t.Fatalf("Batch() = %+v/%v, want the sealed batch", stored, ok)
	}
	if err := book.Rollback("dlq-orders", 9); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if letter, ok := book.Letter("dlq-orders", "msg-1"); !ok || letter.Committed {
		t.Fatalf("Letter() after rollback = %+v/%v, want a pending dead letter", letter, ok)
	}
	if got := book.Outstanding("dlq-orders"); got != 0 {
		t.Fatalf("Outstanding() after rollback = %d, want 0", got)
	}
	if batches := book.Batches("dlq-orders"); len(batches) != 0 {
		t.Fatalf("Batches() after rollback = %+v, want none", batches)
	}
	if err := book.Rollback("dlq-orders", 10); !errors.Is(err, impl.ErrBatchNotFound) {
		t.Fatalf("unknown batch rollback error = %v, want ErrBatchNotFound", err)
	}
	if stats := book.Stats(); stats.RolledBack != 1 || stats.Batches != 0 || stats.Bytes != 40 {
		t.Fatalf("stats = %+v, want one rollback with the letter still holding forty bytes", stats)
	}
}

// Rejections.

func TestOpenRejectsStaleAndDuplicateGeneration(t *testing.T) {
	book := newTestBook()
	openQueue(t, book, "dlq-orders", 1, 100)
	if _, err := book.Open("dlq-orders", 1, 100); !errors.Is(err, impl.ErrQueueExists) {
		t.Fatalf("duplicate generation error = %v, want ErrQueueExists", err)
	}
	if _, err := book.Open("dlq-orders", 0, 100); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero generation error = %v, want ErrInvalidArgument", err)
	}
	next := openQueue(t, book, "dlq-orders", 2, 120)
	if next.Generation != 2 || next.Capacity != 120 {
		t.Fatalf("next generation = %+v, want generation 2 with a capacity of 120", next)
	}
	if _, err := book.Open("dlq-orders", 1, 100); !errors.Is(err, impl.ErrStaleGeneration) {
		t.Fatalf("stale generation error = %v, want ErrStaleGeneration", err)
	}
}

func TestAttachRejectsDuplicateAndZeroSize(t *testing.T) {
	book := newTestBook()
	openQueue(t, book, "dlq-orders", 1, 200)
	attachLetter(t, book, "dlq-orders", "msg-1", "lease expired", 40)
	if _, err := book.Attach("dlq-orders", "msg-1", "poison payload", 10); !errors.Is(err, impl.ErrLetterExists) {
		t.Fatalf("duplicate letter error = %v, want ErrLetterExists", err)
	}
	if _, err := book.Attach("dlq-orders", "msg-2", "lease expired", 0); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero size error = %v, want ErrInvalidArgument", err)
	}
	if _, err := book.Attach("dlq-orders", "msg-2", "", 10); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("empty reason error = %v, want ErrInvalidArgument", err)
	}
	if _, err := book.Attach("dlq-orders", "", "lease expired", 10); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("empty message error = %v, want ErrInvalidArgument", err)
	}
	if _, err := book.Attach("dlq-missing", "msg-2", "lease expired", 10); !errors.Is(err, impl.ErrQueueNotFound) {
		t.Fatalf("unknown queue error = %v, want ErrQueueNotFound", err)
	}
	if got := len(book.Letters("dlq-orders")); got != 1 {
		t.Fatalf("len(Letters()) after rejections = %d, want 1", got)
	}
}

func TestCommitRejectsDuplicateBatchAndMessage(t *testing.T) {
	book := newTestBook()
	openQueue(t, book, "dlq-orders", 1, 200)
	attachLetter(t, book, "dlq-orders", "msg-1", "lease expired", 20)
	attachLetter(t, book, "dlq-orders", "msg-2", "lease expired", 20)
	if _, err := book.Commit("dlq-orders", 2, 1, "msg-1"); !errors.Is(err, impl.ErrStaleGeneration) {
		t.Fatalf("stale generation error = %v, want ErrStaleGeneration", err)
	}
	if _, err := book.Commit("dlq-orders", 1, 1, "msg-9"); !errors.Is(err, impl.ErrLetterNotFound) {
		t.Fatalf("unknown letter error = %v, want ErrLetterNotFound", err)
	}
	commitLetter(t, book, "dlq-orders", 1, 1, "msg-1")
	if _, err := book.Commit("dlq-orders", 1, 1, "msg-2"); !errors.Is(err, impl.ErrBatchExists) {
		t.Fatalf("duplicate batch error = %v, want ErrBatchExists", err)
	}
	if _, err := book.Commit("dlq-orders", 1, 2, "msg-1"); !errors.Is(err, impl.ErrLetterCommitted) {
		t.Fatalf("repeated letter error = %v, want ErrLetterCommitted", err)
	}
	if got := book.Remaining("dlq-orders"); got != 160 {
		t.Fatalf("Remaining() after rejections = %d, want 160", got)
	}
	if stats := book.Stats(); stats.Rejected == 0 || stats.Batches != 1 {
		t.Fatalf("stats = %+v, want one batch and recorded rejections", stats)
	}
}

// Quotas.

func TestQueueQuotaRejectsExtraQueue(t *testing.T) {
	limits := testLimits()
	limits.MaxQueues = 2
	book := impl.NewDeadLetterBook(limits)
	openQueue(t, book, "dlq-a", 1, 50)
	openQueue(t, book, "dlq-b", 1, 50)
	if _, err := book.Open("dlq-c", 1, 50); !errors.Is(err, impl.ErrQueueCap) {
		t.Fatalf("queue over capacity error = %v, want ErrQueueCap", err)
	}
	if err := book.Retire("dlq-a"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	openQueue(t, book, "dlq-c", 1, 50)
	if got := len(book.QueueIDs()); got != 2 {
		t.Fatalf("len(QueueIDs()) = %d, want 2 active queues", got)
	}
}

// Concurrency.

func TestConcurrentCommitDifferentBatches(t *testing.T) {
	limits := testLimits()
	limits.MaxLettersPerQueue = 8
	limits.MaxBytesPerQueue = 1000
	limits.MaxOutstandingBatch = 8
	book := impl.NewDeadLetterBook(limits)
	openQueue(t, book, "dlq-orders", 1, 800)
	const workers = 8
	for i := 0; i < workers; i++ {
		attachLetter(t, book, "dlq-orders", messageID(i), "lease expired", 10)
	}
	var wg sync.WaitGroup
	errs := make([]error, workers)
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func(i int) {
			defer wg.Done()
			_, errs[i] = book.Commit("dlq-orders", 1, uint64(i+1), messageID(i))
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("batch %d commit failed: %v", i+1, err)
		}
	}
	if got := book.Outstanding("dlq-orders"); got != workers {
		t.Fatalf("Outstanding() = %d, want %d", got, workers)
	}
	if got := book.Remaining("dlq-orders"); got != 800-workers*10 {
		t.Fatalf("Remaining() = %d, want %d", got, 800-workers*10)
	}
	for i := 0; i < workers; i++ {
		if sealed, ok := book.Batch("dlq-orders", uint64(i+1)); !ok || sealed.Message != messageID(i) || sealed.Size != 10 {
			t.Fatalf("batch %d = %+v/%v, want the sealed dead letter", i+1, sealed, ok)
		}
	}
	if stats := book.Stats(); stats.Batches != workers || stats.Rejected != 0 {
		t.Fatalf("stats = %+v, want %d sealed batches", stats, workers)
	}
}

func messageID(i int) string {
	return "msg-" + string(rune('a'+i))
}
