package task

import (
	"errors"
	"testing"

	impl "gsb/batch70-go-infra-datagram-queue-quota"
)

// Generation, tombstone, export and load.

func TestOpenNextGenerationDropsOutstanding(t *testing.T) {
	book := newTestBook()
	openQueue(t, book, "queue-a", 1, 10)
	attachFlow(t, book, "queue-a", "api", 256)
	commitDatagram(t, book, "queue-a", "api", 1, 64)
	commitDatagram(t, book, "queue-a", "api", 2, 64)
	if got := book.Remaining("queue-a"); got != 8 {
		t.Fatalf("Remaining() = %d, want 8", got)
	}
	next := openQueue(t, book, "queue-a", 2, 20)
	if next.Generation != 2 || next.Depth != 20 || next.Used != 0 || next.Bytes != 0 || next.Flows != 1 || next.Enqueued != 2 || next.Discarded != 2 {
		t.Fatalf("queue view = %+v, want a clean generation 2 that keeps its flow and counters", next)
	}
	if got := book.Remaining("queue-a"); got != 20 {
		t.Fatalf("Remaining() after the switch = %d, want 20", got)
	}
	if batches := book.Datagrams("queue-a"); len(batches) != 0 {
		t.Fatalf("Datagrams() after the switch = %+v, want none", batches)
	}
	records := book.Discards("queue-a")
	if len(records) != 2 || records[0].Batch != 1 || records[1].Batch != 2 {
		t.Fatalf("Discards() = %+v, want batches 1 and 2", records)
	}
	if records[0].Reason != "generation rollover" || records[0].Generation != 1 || records[0].Bytes != 64 {
		t.Fatalf("discard = %+v, want a generation rollover of the old batch", records[0])
	}
	if stats := book.Stats(); stats.Discarded != 2 || stats.Enqueued != 2 {
		t.Fatalf("stats = %+v, want two enqueues and two discards", stats)
	}
	commitDatagram(t, book, "queue-a", "api", 3, 32)
	if got := book.Remaining("queue-a"); got != 19 {
		t.Fatalf("Remaining() = %d, want 19", got)
	}
}

func TestRetireWritesTombstoneAndRejectsBusy(t *testing.T) {
	book := newTestBook()
	openQueue(t, book, "queue-a", 1, 20)
	attachFlow(t, book, "queue-a", "api", 256)
	commitDatagram(t, book, "queue-a", "api", 1, 64)
	if err := book.Retire("queue-a"); !errors.Is(err, impl.ErrQueueBusy) {
		t.Fatalf("retire with an enqueued batch error = %v, want ErrQueueBusy", err)
	}
	if err := book.Rollback("queue-a", 1); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if err := book.Retire("queue-a"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if !book.Retired("queue-a") {
		t.Fatalf("Retired() = false, want true")
	}
	if view, ok := book.Queue("queue-a"); !ok || !view.Retired || view.Used != 0 || view.Bytes != 0 {
		t.Fatalf("Queue() = %+v/%v, want a clean retired queue", view, ok)
	}
	tombstone, ok := book.Tombstone("queue-a")
	if !ok || tombstone.ID != "queue-a" || tombstone.Generation != 1 || tombstone.Enqueued != 1 || tombstone.Discarded != 1 {
		t.Fatalf("Tombstone() = %+v/%v, want one enqueue and one discard", tombstone, ok)
	}
	if got := len(book.Tombstones()); got != 1 {
		t.Fatalf("len(Tombstones()) = %d, want 1", got)
	}
	if _, err := book.Commit("queue-a", "api", 2, 16); !errors.Is(err, impl.ErrQueueRetired) {
		t.Fatalf("commit after retire error = %v, want ErrQueueRetired", err)
	}
	if err := book.Retire("queue-a"); !errors.Is(err, impl.ErrQueueRetired) {
		t.Fatalf("repeated retire error = %v, want ErrQueueRetired", err)
	}
	if err := book.Retire("queue-missing"); !errors.Is(err, impl.ErrQueueNotFound) {
		t.Fatalf("unknown retire error = %v, want ErrQueueNotFound", err)
	}
	for _, id := range []string{"queue-b", "queue-c"} {
		openQueue(t, book, id, 1, 20)
		if err := book.Retire(id); err != nil {
			t.Fatalf("Retire(%q) failed: %v", id, err)
		}
	}
	if got := len(book.Tombstones()); got != 3 {
		t.Fatalf("len(Tombstones()) = %d, want 3", got)
	}
	if got := book.PruneTombstones(2); got != 1 {
		t.Fatalf("PruneTombstones(2) = %d, want 1", got)
	}
	if _, ok := book.Tombstone("queue-a"); ok {
		t.Fatalf("Tombstone() still reports the pruned queue")
	}
	if got := book.PruneTombstones(0); got != 2 {
		t.Fatalf("PruneTombstones(0) = %d, want 2", got)
	}
}

func TestPruneTombstonesKeepsNewest(t *testing.T) {
	book := newTestBook()
	for _, id := range []string{"queue-a", "queue-b", "queue-c"} {
		openQueue(t, book, id, 1, 10)
		if err := book.Retire(id); err != nil {
			t.Fatalf("Retire(%q) failed: %v", id, err)
		}
	}
	if tombstones := book.Tombstones(); len(tombstones) != 3 || tombstones[0] != "queue-a" || tombstones[2] != "queue-c" {
		t.Fatalf("Tombstones() = %+v, want [queue-a queue-b queue-c]", tombstones)
	}
	if got := book.PruneTombstones(2); got != 1 {
		t.Fatalf("PruneTombstones(2) = %d, want 1", got)
	}
	if tombstones := book.Tombstones(); len(tombstones) != 2 || tombstones[0] != "queue-b" {
		t.Fatalf("Tombstones() = %+v, want [queue-b queue-c]", tombstones)
	}
	if _, ok := book.Tombstone("queue-b"); !ok {
		t.Fatalf("Tombstone() lost the newest record")
	}
	if _, ok := book.Tombstone("queue-a"); ok {
		t.Fatalf("Tombstone() still reports the pruned queue")
	}
	if got := book.PruneTombstones(0); got != 2 {
		t.Fatalf("PruneTombstones(0) = %d, want 2", got)
	}
	if got := book.PruneTombstones(4); got != 0 {
		t.Fatalf("PruneTombstones(4) on an empty table = %d, want 0", got)
	}
}

func TestExportLoadRoundTripRestoresBook(t *testing.T) {
	book := newTestBook()
	openQueue(t, book, "queue-a", 1, 90)
	attachFlow(t, book, "queue-a", "api", 256)
	commitDatagram(t, book, "queue-a", "api", 1, 100)
	openQueue(t, book, "queue-b", 1, 40)
	attachFlow(t, book, "queue-b", "cdn", 128)
	commitDatagram(t, book, "queue-b", "cdn", 2, 50)
	if err := book.Rollback("queue-b", 2); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if err := book.Retire("queue-b"); err != nil {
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
	restored := impl.NewDatagramQueueBook(testQueueLimits())
	if err := restored.LoadLedger(snapshot); err != nil {
		t.Fatalf("LoadLedger failed: %v", err)
	}
	if got := restored.Limits(); got != testQueueLimits() {
		t.Fatalf("restored Limits() = %+v, want %+v", got, testQueueLimits())
	}
	if view, ok := restored.Queue("queue-a"); !ok || view.Generation != 1 || view.Depth != 90 || view.Used != 1 || view.Bytes != 100 || view.Flows != 1 {
		t.Fatalf("restored Queue() = %+v/%v, want one datagram holding 100 bytes", view, ok)
	}
	if datagram, ok := restored.Datagram("queue-a", 1); !ok || datagram.Bytes != 100 || datagram.Flow != "api" {
		t.Fatalf("restored Datagram() = %+v/%v, want the 100 byte batch", datagram, ok)
	}
	if got := restored.Remaining("queue-a"); got != 89 {
		t.Fatalf("restored Remaining() = %d, want 89", got)
	}
	if got := restored.Outstanding("queue-a"); got != 1 {
		t.Fatalf("restored Outstanding() = %d, want 1", got)
	}
	records := restored.Discards("queue-b")
	if len(records) != 1 || records[0].Batch != 2 || records[0].Reason != "rolled back" {
		t.Fatalf("restored Discards() = %+v, want the rolled back batch 2", records)
	}
	if tombstones := restored.Tombstones(); len(tombstones) != 1 || tombstones[0] != "queue-b" {
		t.Fatalf("restored Tombstones() = %+v, want [queue-b]", tombstones)
	}
	if tombstone, ok := restored.Tombstone("queue-b"); !ok || tombstone.Enqueued != 1 || tombstone.Discarded != 1 {
		t.Fatalf("restored Tombstone() = %+v/%v, want one enqueue and one discard", tombstone, ok)
	}
	if stats := restored.Stats(); stats.Enqueued != 2 || stats.Discarded != 1 || stats.Tombstones != 1 {
		t.Fatalf("restored stats = %+v, want two enqueues, one discard and one tombstone", stats)
	}
	commitDatagram(t, restored, "queue-a", "api", 3, 20)
	if got := restored.Remaining("queue-a"); got != 88 {
		t.Fatalf("Remaining() after restore and enqueue = %d, want 88", got)
	}
}

func TestLoadLedgerRejectsMalformedAndKeepsState(t *testing.T) {
	book := newTestBook()
	openQueue(t, book, "queue-a", 1, 40)
	attachFlow(t, book, "queue-a", "api", 256)
	commitDatagram(t, book, "queue-a", "api", 1, 32)
	if err := book.LoadLedger(impl.QueueSnapshot{}); !errors.Is(err, impl.ErrBadSnapshot) {
		t.Fatalf("empty snapshot error = %v, want ErrBadSnapshot", err)
	}
	if got := book.Remaining("queue-a"); got != 39 {
		t.Fatalf("Remaining() after rejected load = %d, want 39", got)
	}
	if _, ok := book.Datagram("queue-a", 1); !ok {
		t.Fatalf("Datagram() missing after rejected load")
	}
	if flows := book.Flows("queue-a"); len(flows) != 1 {
		t.Fatalf("Flows() after rejected load = %+v, want one flow", flows)
	}
	if got := len(book.QueueIDs()); got != 1 {
		t.Fatalf("len(QueueIDs()) after rejected load = %d, want 1", got)
	}
}
