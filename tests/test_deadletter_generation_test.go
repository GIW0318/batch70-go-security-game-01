package task

import (
	"errors"
	"testing"

	impl "gsb/batch70-go-infra-deadletter-tombstone"
)

// Generation, retirement and export.

func TestOpenNextGenerationClearsLettersAndBatches(t *testing.T) {
	book := newTestBook()
	openQueue(t, book, "dlq-orders", 1, 200)
	attachLetter(t, book, "dlq-orders", "msg-1", "lease expired", 30)
	commitLetter(t, book, "dlq-orders", 1, 1, "msg-1")
	next := openQueue(t, book, "dlq-orders", 2, 120)
	if next.Generation != 2 || next.Capacity != 120 || next.Used != 0 || next.Letters != 0 || next.Batches != 0 {
		t.Fatalf("queue view = %+v, want a clean generation 2 with a capacity of 120", next)
	}
	if _, ok := book.Letter("dlq-orders", "msg-1"); ok {
		t.Fatalf("Letter() still reports a dead letter of the old generation")
	}
	if got := book.Outstanding("dlq-orders"); got != 0 {
		t.Fatalf("Outstanding() after the switch = %d, want 0", got)
	}
	if _, err := book.Commit("dlq-orders", 1, 2, "msg-2"); !errors.Is(err, impl.ErrStaleGeneration) {
		t.Fatalf("commit on the old generation error = %v, want ErrStaleGeneration", err)
	}
	attachLetter(t, book, "dlq-orders", "msg-2", "poison payload", 20)
	commitLetter(t, book, "dlq-orders", 2, 2, "msg-2")
	if got := book.Remaining("dlq-orders"); got != 100 {
		t.Fatalf("Remaining() = %d, want 100", got)
	}
	if stats := book.Stats(); stats.Letters != 1 || stats.Bytes != 20 || stats.Batches != 1 {
		t.Fatalf("stats = %+v, want one dead letter and one batch", stats)
	}
}

func TestRetireWritesTombstoneAndPrune(t *testing.T) {
	book := newTestBook()
	if err := book.Retire("dlq-missing"); !errors.Is(err, impl.ErrQueueNotFound) {
		t.Fatalf("unknown retire error = %v, want ErrQueueNotFound", err)
	}
	openQueue(t, book, "dlq-orders", 1, 200)
	attachLetter(t, book, "dlq-orders", "msg-1", "lease expired", 30)
	commitLetter(t, book, "dlq-orders", 1, 1, "msg-1")
	if err := book.Retire("dlq-orders"); !errors.Is(err, impl.ErrQueueBusy) {
		t.Fatalf("retire with a sealed batch error = %v, want ErrQueueBusy", err)
	}
	if err := book.Rollback("dlq-orders", 1); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if err := book.Retire("dlq-orders"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if !book.Retired("dlq-orders") {
		t.Fatalf("Retired() = false, want true")
	}
	if view, ok := book.Queue("dlq-orders"); !ok || !view.Retired || view.Used != 0 || view.Letters != 0 || view.Batches != 0 {
		t.Fatalf("Queue() = %+v/%v, want a clean retired queue", view, ok)
	}
	tombstone, ok := book.Tombstone("dlq-orders")
	if !ok || tombstone.Queue != "dlq-orders" || tombstone.Generation != 1 || tombstone.Letters != 1 || tombstone.Bytes != 30 || tombstone.Batches != 1 {
		t.Fatalf("Tombstone() = %+v/%v, want one tombstone holding the purged dead letter", tombstone, ok)
	}
	if _, err := book.Commit("dlq-orders", 1, 2, "msg-2"); !errors.Is(err, impl.ErrQueueRetired) {
		t.Fatalf("commit after retire error = %v, want ErrQueueRetired", err)
	}
	if _, err := book.Attach("dlq-orders", "msg-2", "lease expired", 10); !errors.Is(err, impl.ErrQueueRetired) {
		t.Fatalf("attach after retire error = %v, want ErrQueueRetired", err)
	}
	if err := book.Retire("dlq-orders"); !errors.Is(err, impl.ErrQueueRetired) {
		t.Fatalf("repeated retire error = %v, want ErrQueueRetired", err)
	}
	for _, queue := range []string{"dlq-b", "dlq-c"} {
		openQueue(t, book, queue, 1, 20)
		if err := book.Retire(queue); err != nil {
			t.Fatalf("Retire(%q) failed: %v", queue, err)
		}
	}
	if got := len(book.Tombstones()); got != 3 {
		t.Fatalf("len(Tombstones()) = %d, want 3", got)
	}
	if got := book.PruneTombstones(2); got != 1 {
		t.Fatalf("PruneTombstones(2) = %d, want 1", got)
	}
	if got := len(book.Tombstones()); got != 2 {
		t.Fatalf("len(Tombstones()) = %d, want 2", got)
	}
	if got := book.PruneTombstones(0); got != 2 {
		t.Fatalf("PruneTombstones(0) = %d, want 2", got)
	}
	if _, ok := book.Tombstone("dlq-orders"); ok {
		t.Fatalf("Tombstone() still reports the pruned queue")
	}
}

// Quotas.

func TestLetterAndBatchQuotaRejectsExtra(t *testing.T) {
	limits := testLimits()
	limits.MaxLettersPerQueue = 2
	limits.MaxBytesPerQueue = 25
	limits.MaxOutstandingBatch = 1
	book := impl.NewDeadLetterBook(limits)
	openQueue(t, book, "dlq-orders", 1, 100)
	attachLetter(t, book, "dlq-orders", "msg-1", "lease expired", 10)
	attachLetter(t, book, "dlq-orders", "msg-2", "lease expired", 10)
	if _, err := book.Attach("dlq-orders", "msg-3", "lease expired", 5); !errors.Is(err, impl.ErrLetterCap) {
		t.Fatalf("letter over capacity error = %v, want ErrLetterCap", err)
	}
	commitLetter(t, book, "dlq-orders", 1, 1, "msg-1")
	if _, err := book.Commit("dlq-orders", 1, 2, "msg-2"); !errors.Is(err, impl.ErrBatchCap) {
		t.Fatalf("batch over capacity error = %v, want ErrBatchCap", err)
	}
	if err := book.Rollback("dlq-orders", 1); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	commitLetter(t, book, "dlq-orders", 1, 2, "msg-2")
	openQueue(t, book, "dlq-audit", 1, 100)
	attachLetter(t, book, "dlq-audit", "msg-9", "poison payload", 10)
	if _, err := book.Attach("dlq-audit", "msg-10", "poison payload", 20); !errors.Is(err, impl.ErrQuotaExhausted) {
		t.Fatalf("byte quota error = %v, want ErrQuotaExhausted", err)
	}
	if got := book.Outstanding("dlq-orders"); got != 1 {
		t.Fatalf("Outstanding() = %d, want 1", got)
	}
}

// Export and load.

func TestExportLoadRoundTripRestoresLedger(t *testing.T) {
	book := newTestBook()
	openQueue(t, book, "dlq-orders", 1, 300)
	attachLetter(t, book, "dlq-orders", "msg-1", "lease expired", 40)
	commitLetter(t, book, "dlq-orders", 1, 1, "msg-1")
	openQueue(t, book, "dlq-billing", 1, 100)
	attachLetter(t, book, "dlq-billing", "msg-9", "poison payload", 10)
	if err := book.Retire("dlq-billing"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	snapshot, err := book.ExportLedger()
	if err != nil {
		t.Fatalf("ExportLedger failed: %v", err)
	}
	if got := book.EncodedSize(); got <= 0 {
		t.Fatalf("EncodedSize() = %d, want a positive byte count", got)
	}
	if got := book.CachedBytes(); got <= 0 {
		t.Fatalf("CachedBytes() = %d, want a positive byte count", got)
	}
	restored := impl.NewDeadLetterBook(testLimits())
	if err := restored.LoadLedger(snapshot); err != nil {
		t.Fatalf("LoadLedger failed: %v", err)
	}
	if got := restored.Limits(); got != testLimits() {
		t.Fatalf("restored Limits() = %+v, want %+v", got, testLimits())
	}
	view, ok := restored.Queue("dlq-orders")
	if !ok || view.Generation != 1 || view.Capacity != 300 || view.Used != 40 || view.Letters != 1 || view.Batches != 1 {
		t.Fatalf("restored Queue() = %+v/%v, want one sealed dead letter holding forty bytes", view, ok)
	}
	if letter, ok := restored.Letter("dlq-orders", "msg-1"); !ok || !letter.Committed || letter.Size != 40 {
		t.Fatalf("restored Letter() = %+v/%v, want the sealed dead letter", letter, ok)
	}
	if sealed, ok := restored.Batch("dlq-orders", 1); !ok || sealed.Message != "msg-1" || sealed.Size != 40 {
		t.Fatalf("restored Batch() = %+v/%v, want the sealed batch", sealed, ok)
	}
	if got := restored.Outstanding("dlq-orders"); got != 1 {
		t.Fatalf("restored Outstanding() = %d, want 1", got)
	}
	if got := restored.Remaining("dlq-orders"); got != 260 {
		t.Fatalf("restored Remaining() = %d, want 260", got)
	}
	if tombstones := restored.Tombstones(); len(tombstones) != 1 || tombstones[0].Queue != "dlq-billing" || tombstones[0].Letters != 1 || tombstones[0].Bytes != 10 {
		t.Fatalf("restored Tombstones() = %+v, want the retired queue tombstone", tombstones)
	}
	if stats := restored.Stats(); stats.Queues != 1 || stats.Retired != 1 || stats.Letters != 1 || stats.Bytes != 40 || stats.Batches != 1 || stats.Tombstones != 1 {
		t.Fatalf("restored stats = %+v, want one active queue and one tombstone", stats)
	}
	attachLetter(t, restored, "dlq-orders", "msg-2", "lane closed", 20)
	commitLetter(t, restored, "dlq-orders", 1, 2, "msg-2")
	if got := restored.Outstanding("dlq-orders"); got != 2 {
		t.Fatalf("Outstanding() after restore and commit = %d, want 2", got)
	}
}

func TestLoadLedgerRejectsMalformedAndKeepsState(t *testing.T) {
	book := newTestBook()
	openQueue(t, book, "dlq-orders", 1, 100)
	attachLetter(t, book, "dlq-orders", "msg-1", "lease expired", 25)
	commitLetter(t, book, "dlq-orders", 1, 1, "msg-1")
	if err := book.LoadLedger(impl.DeadLetterSnapshot{}); !errors.Is(err, impl.ErrBadSnapshot) {
		t.Fatalf("empty snapshot error = %v, want ErrBadSnapshot", err)
	}
	if got := book.Remaining("dlq-orders"); got != 75 {
		t.Fatalf("Remaining() after rejected load = %d, want 75", got)
	}
	if letter, ok := book.Letter("dlq-orders", "msg-1"); !ok || !letter.Committed {
		t.Fatalf("Letter() after rejected load = %+v/%v, want the sealed dead letter", letter, ok)
	}
	if got := book.Outstanding("dlq-orders"); got != 1 {
		t.Fatalf("Outstanding() after rejected load = %d, want 1", got)
	}
	if got := len(book.QueueIDs()); got != 1 {
		t.Fatalf("len(QueueIDs()) after rejected load = %d, want 1", got)
	}
}
