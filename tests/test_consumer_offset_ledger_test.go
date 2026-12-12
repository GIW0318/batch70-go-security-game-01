package task

import (
	"errors"
	"sync"
	"testing"

	impl "gsb/batch70-go-infra-consumer-offset-ledger"
)

func testLimits() impl.OffsetLimits {
	return impl.OffsetLimits{
		MaxAssignments:              6,
		MaxCheckpointsPerAssignment: 4,
		MaxOffsetSpan:               64,
		MaxPendingCheckpoint:        3,
		MaxTombstones:               8,
	}
}

func newTestLedger() *impl.ConsumerOffsetLedger {
	return impl.NewConsumerOffsetLedger(testLimits())
}

func openAssignment(t *testing.T, ledger *impl.ConsumerOffsetLedger, consumer, topic string, partition int, generation uint64) impl.AssignmentView {
	t.Helper()
	view, err := ledger.Open(consumer, topic, partition, generation)
	if err != nil {
		t.Fatalf("Open(%q, %q, %d, %d) failed: %v", consumer, topic, partition, generation, err)
	}
	return view
}

func attachCheckpoint(t *testing.T, ledger *impl.ConsumerOffsetLedger, consumer, topic string, partition int, batch uint64, offset, span int64) impl.CheckpointView {
	t.Helper()
	view, err := ledger.Attach(consumer, topic, partition, batch, offset, span)
	if err != nil {
		t.Fatalf("Attach(%q, %q, %d, %d, %d, %d) failed: %v", consumer, topic, partition, batch, offset, span, err)
	}
	return view
}

func commitCheckpoint(t *testing.T, ledger *impl.ConsumerOffsetLedger, consumer, topic string, partition int, generation uint64, batch uint64) impl.CheckpointView {
	t.Helper()
	view, err := ledger.Commit(consumer, topic, partition, generation, batch)
	if err != nil {
		t.Fatalf("Commit(%q, %q, %d, %d, %d) failed: %v", consumer, topic, partition, generation, batch, err)
	}
	return view
}

// Construction and limits.

func TestNewLedgerStartsEmptyAndOpensAssignment(t *testing.T) {
	ledger := newTestLedger()
	if got := len(ledger.AssignmentIDs()); got != 0 {
		t.Fatalf("len(AssignmentIDs()) = %d, want 0", got)
	}
	if got := ledger.Limits(); got != testLimits() {
		t.Fatalf("Limits() = %+v, want %+v", got, testLimits())
	}
	view := openAssignment(t, ledger, "group-a", "orders", 0, 1)
	if view.Consumer != "group-a" || view.Topic != "orders" || view.Partition != 0 || view.Generation != 1 || view.Committed != 0 || view.Pending != 0 || view.Checkpoints != 0 || view.Retired {
		t.Fatalf("assignment view = %+v, want generation 1 without checkpoints", view)
	}
	if got := ledger.Committed("group-a", "orders", 0); got != 0 {
		t.Fatalf("Committed() = %d, want 0", got)
	}
	if got := ledger.Pending("group-a", "orders", 0); got != 0 {
		t.Fatalf("Pending() = %d, want 0", got)
	}
	if stats := ledger.Stats(); stats.Assignments != 1 || stats.Checkpoints != 0 {
		t.Fatalf("stats = %+v, want one assignment without checkpoints", stats)
	}
}

func TestApplyLimitsReplacesAndRejectsInvalid(t *testing.T) {
	ledger := newTestLedger()
	limits := impl.OffsetLimits{
		MaxAssignments:              3,
		MaxCheckpointsPerAssignment: 2,
		MaxOffsetSpan:               32,
		MaxPendingCheckpoint:        1,
		MaxTombstones:               2,
	}
	applied, err := ledger.ApplyLimits(limits)
	if err != nil {
		t.Fatalf("ApplyLimits failed: %v", err)
	}
	if applied != limits {
		t.Fatalf("applied limits = %+v, want %+v", applied, limits)
	}
	if got := ledger.Limits(); got != limits {
		t.Fatalf("Limits() = %+v, want %+v", got, limits)
	}
	cases := []impl.OffsetLimits{
		{MaxAssignments: 0, MaxCheckpointsPerAssignment: 2, MaxOffsetSpan: 32, MaxPendingCheckpoint: 1, MaxTombstones: 2},
		{MaxAssignments: 3, MaxCheckpointsPerAssignment: 0, MaxOffsetSpan: 32, MaxPendingCheckpoint: 1, MaxTombstones: 2},
		{MaxAssignments: 3, MaxCheckpointsPerAssignment: 2, MaxOffsetSpan: 0, MaxPendingCheckpoint: 1, MaxTombstones: 2},
		{MaxAssignments: 3, MaxCheckpointsPerAssignment: 2, MaxOffsetSpan: 32, MaxPendingCheckpoint: 0, MaxTombstones: 2},
		{MaxAssignments: 3, MaxCheckpointsPerAssignment: 2, MaxOffsetSpan: 32, MaxPendingCheckpoint: 1, MaxTombstones: 0},
	}
	for i, invalid := range cases {
		if _, err := ledger.ApplyLimits(invalid); !errors.Is(err, impl.ErrInvalidArgument) {
			t.Fatalf("case %d: ApplyLimits error = %v, want ErrInvalidArgument", i, err)
		}
	}
	if got := ledger.Limits(); got != limits {
		t.Fatalf("Limits() = %+v, want the accepted bounds", got)
	}
}

// Main lifecycle.

func TestOpenRegistersAssignmentGeneration(t *testing.T) {
	ledger := newTestLedger()
	view := openAssignment(t, ledger, "group-a", "orders", 2, 3)
	if view.Consumer != "group-a" || view.Topic != "orders" || view.Partition != 2 || view.Generation != 3 || view.Retired {
		t.Fatalf("assignment view = %+v, want generation 3 of partition 2", view)
	}
	if stored, ok := ledger.Assignment("group-a", "orders", 2); !ok || stored.Generation != 3 {
		t.Fatalf("Assignment() = %+v/%v, want the registered assignment", stored, ok)
	}
	if got := ledger.Generation("group-a", "orders", 2); got != 3 {
		t.Fatalf("Generation() = %d, want 3", got)
	}
	if ids := ledger.AssignmentIDs(); len(ids) != 1 || ids[0] != "group-a/orders/2" {
		t.Fatalf("AssignmentIDs() = %+v, want [group-a/orders/2]", ids)
	}
	if stats := ledger.Stats(); stats.Assignments != 1 || stats.Pending != 0 {
		t.Fatalf("stats = %+v, want one assignment without pending checkpoints", stats)
	}
}

func TestAttachRecordsPendingCheckpoint(t *testing.T) {
	ledger := newTestLedger()
	openAssignment(t, ledger, "group-a", "orders", 0, 1)
	view := attachCheckpoint(t, ledger, "group-a", "orders", 0, 5, 100, 10)
	if view.Consumer != "group-a" || view.Topic != "orders" || view.Partition != 0 || view.Generation != 1 || view.Batch != 5 || view.Offset != 100 || view.Span != 10 || view.Committed {
		t.Fatalf("checkpoint = %+v, want a pending checkpoint at offset 100", view)
	}
	if got := ledger.Pending("group-a", "orders", 0); got != 1 {
		t.Fatalf("Pending() = %d, want 1", got)
	}
	if stored, ok := ledger.Checkpoint("group-a", "orders", 0, 5); !ok || stored.Offset != 100 || stored.Committed {
		t.Fatalf("Checkpoint() = %+v/%v, want the pending checkpoint", stored, ok)
	}
	if got := ledger.Committed("group-a", "orders", 0); got != 0 {
		t.Fatalf("Committed() = %d, want 0 before any commit", got)
	}
	if stats := ledger.Stats(); stats.Checkpoints != 1 || stats.Pending != 1 || stats.Committed != 0 {
		t.Fatalf("stats = %+v, want one pending checkpoint", stats)
	}
}

func TestCommitAdvancesCommittedOffset(t *testing.T) {
	ledger := newTestLedger()
	openAssignment(t, ledger, "group-a", "orders", 0, 1)
	attachCheckpoint(t, ledger, "group-a", "orders", 0, 7, 200, 20)
	view := commitCheckpoint(t, ledger, "group-a", "orders", 0, 1, 7)
	if view.Batch != 7 || view.Offset != 200 || view.Span != 20 || !view.Committed {
		t.Fatalf("commit = %+v, want the checkpoint of batch 7 to be committed", view)
	}
	if got := ledger.Committed("group-a", "orders", 0); got != 220 {
		t.Fatalf("Committed() = %d, want 220", got)
	}
	if got := ledger.Pending("group-a", "orders", 0); got != 0 {
		t.Fatalf("Pending() = %d, want 0", got)
	}
	attachCheckpoint(t, ledger, "group-a", "orders", 0, 8, 230, 10)
	commitCheckpoint(t, ledger, "group-a", "orders", 0, 1, 8)
	if got := ledger.Committed("group-a", "orders", 0); got != 240 {
		t.Fatalf("Committed() after the second batch = %d, want 240", got)
	}
	if stats := ledger.Stats(); stats.Sealed != 2 || stats.Committed != 240 || stats.Checkpoints != 2 {
		t.Fatalf("stats = %+v, want two sealed checkpoints at offset 240", stats)
	}
}

func TestRollbackRebuildsCommittedOffset(t *testing.T) {
	ledger := newTestLedger()
	openAssignment(t, ledger, "group-a", "orders", 0, 1)
	attachCheckpoint(t, ledger, "group-a", "orders", 0, 1, 100, 20)
	commitCheckpoint(t, ledger, "group-a", "orders", 0, 1, 1)
	attachCheckpoint(t, ledger, "group-a", "orders", 0, 2, 120, 20)
	commitCheckpoint(t, ledger, "group-a", "orders", 0, 1, 2)
	if err := ledger.Rollback("group-a", "orders", 0, 2); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if got := ledger.Committed("group-a", "orders", 0); got != 120 {
		t.Fatalf("Committed() after one rollback = %d, want 120", got)
	}
	if _, ok := ledger.Checkpoint("group-a", "orders", 0, 2); ok {
		t.Fatalf("Checkpoint() still reports the rolled back batch")
	}
	if err := ledger.Rollback("group-a", "orders", 0, 1); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if got := ledger.Committed("group-a", "orders", 0); got != 0 {
		t.Fatalf("Committed() after both rollbacks = %d, want 0", got)
	}
	if err := ledger.Rollback("group-a", "orders", 0, 9); !errors.Is(err, impl.ErrCheckpointNotFound) {
		t.Fatalf("unknown batch rollback error = %v, want ErrCheckpointNotFound", err)
	}
	if stats := ledger.Stats(); stats.RolledBack != 2 || stats.Sealed != 2 || stats.Pending != 0 {
		t.Fatalf("stats = %+v, want two seals and two rollbacks", stats)
	}
}

// Generation and retirement.

func TestOpenNextGenerationClearsPending(t *testing.T) {
	ledger := newTestLedger()
	openAssignment(t, ledger, "group-a", "orders", 0, 1)
	attachCheckpoint(t, ledger, "group-a", "orders", 0, 1, 40, 10)
	commitCheckpoint(t, ledger, "group-a", "orders", 0, 1, 1)
	next := openAssignment(t, ledger, "group-a", "orders", 0, 2)
	if next.Generation != 2 || next.Committed != 0 || next.Pending != 0 || next.Checkpoints != 0 {
		t.Fatalf("assignment view = %+v, want a clean generation 2", next)
	}
	if got := ledger.Committed("group-a", "orders", 0); got != 0 {
		t.Fatalf("Committed() after the switch = %d, want 0", got)
	}
	if _, ok := ledger.Checkpoint("group-a", "orders", 0, 1); ok {
		t.Fatalf("Checkpoint() still reports a batch of the old generation")
	}
	if _, err := ledger.Commit("group-a", "orders", 0, 1, 2); !errors.Is(err, impl.ErrStaleGeneration) {
		t.Fatalf("commit on the old generation error = %v, want ErrStaleGeneration", err)
	}
	attachCheckpoint(t, ledger, "group-a", "orders", 0, 2, 50, 10)
	commitCheckpoint(t, ledger, "group-a", "orders", 0, 2, 2)
	if got := ledger.Committed("group-a", "orders", 0); got != 60 {
		t.Fatalf("Committed() = %d, want 60", got)
	}
}

func TestRetireWritesTombstoneAndPrune(t *testing.T) {
	ledger := newTestLedger()
	openAssignment(t, ledger, "group-a", "orders", 0, 1)
	attachCheckpoint(t, ledger, "group-a", "orders", 0, 1, 100, 20)
	if err := ledger.Retire("group-a", "orders", 0); !errors.Is(err, impl.ErrAssignmentBusy) {
		t.Fatalf("retire with a pending checkpoint error = %v, want ErrAssignmentBusy", err)
	}
	commitCheckpoint(t, ledger, "group-a", "orders", 0, 1, 1)
	if err := ledger.Retire("group-a", "orders", 0); !errors.Is(err, impl.ErrAssignmentBusy) {
		t.Fatalf("retire with a sealed checkpoint error = %v, want ErrAssignmentBusy", err)
	}
	if err := ledger.Rollback("group-a", "orders", 0, 1); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if err := ledger.Retire("group-a", "orders", 0); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if !ledger.Retired("group-a", "orders", 0) {
		t.Fatalf("Retired() = false, want true")
	}
	if view, ok := ledger.Assignment("group-a", "orders", 0); !ok || !view.Retired || view.Committed != 0 || view.Checkpoints != 0 {
		t.Fatalf("Assignment() = %+v/%v, want a clean retired assignment", view, ok)
	}
	tombstones := ledger.Tombstones()
	if len(tombstones) != 1 || tombstones[0].Consumer != "group-a" || tombstones[0].Partition != 0 || tombstones[0].Generation != 1 || tombstones[0].Committed != 0 || tombstones[0].Checkpoints != 0 {
		t.Fatalf("Tombstones() = %+v, want one clean tombstone of generation 1", tombstones)
	}
	if _, err := ledger.Commit("group-a", "orders", 0, 1, 2); !errors.Is(err, impl.ErrAssignmentRetired) {
		t.Fatalf("commit after retire error = %v, want ErrAssignmentRetired", err)
	}
	if _, err := ledger.Attach("group-a", "orders", 0, 2, 0, 1); !errors.Is(err, impl.ErrAssignmentRetired) {
		t.Fatalf("attach after retire error = %v, want ErrAssignmentRetired", err)
	}
	for partition := 1; partition <= 2; partition++ {
		openAssignment(t, ledger, "group-a", "orders", partition, 1)
		if err := ledger.Retire("group-a", "orders", partition); err != nil {
			t.Fatalf("Retire(partition %d) failed: %v", partition, err)
		}
	}
	if got := len(ledger.Tombstones()); got != 3 {
		t.Fatalf("len(Tombstones()) = %d, want 3", got)
	}
	if got := ledger.PruneTombstones(2); got != 1 {
		t.Fatalf("PruneTombstones(2) = %d, want 1", got)
	}
	if got := ledger.PruneTombstones(0); got != 2 {
		t.Fatalf("PruneTombstones(0) = %d, want 2", got)
	}
}

// Rejections.

func TestOpenRejectsStaleAndDuplicateGeneration(t *testing.T) {
	ledger := newTestLedger()
	openAssignment(t, ledger, "group-a", "orders", 0, 1)
	if _, err := ledger.Open("group-a", "orders", 0, 1); !errors.Is(err, impl.ErrAssignmentExists) {
		t.Fatalf("duplicate generation error = %v, want ErrAssignmentExists", err)
	}
	if _, err := ledger.Open("group-a", "orders", 0, 0); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero generation error = %v, want ErrInvalidArgument", err)
	}
	next := openAssignment(t, ledger, "group-a", "orders", 0, 2)
	if next.Generation != 2 {
		t.Fatalf("next generation = %d, want 2", next.Generation)
	}
	if _, err := ledger.Open("group-a", "orders", 0, 1); !errors.Is(err, impl.ErrStaleGeneration) {
		t.Fatalf("stale generation error = %v, want ErrStaleGeneration", err)
	}
}

func TestAttachRejectsDuplicateAndBadSpan(t *testing.T) {
	ledger := newTestLedger()
	openAssignment(t, ledger, "group-a", "orders", 0, 1)
	attachCheckpoint(t, ledger, "group-a", "orders", 0, 1, 10, 10)
	if _, err := ledger.Attach("group-a", "orders", 0, 1, 20, 10); !errors.Is(err, impl.ErrCheckpointExists) {
		t.Fatalf("duplicate batch error = %v, want ErrCheckpointExists", err)
	}
	if _, err := ledger.Attach("group-a", "orders", 0, 2, 20, 0); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero span error = %v, want ErrInvalidArgument", err)
	}
	if _, err := ledger.Attach("group-a", "orders", 0, 2, 20, 65); !errors.Is(err, impl.ErrSpanTooWide) {
		t.Fatalf("wide span error = %v, want ErrSpanTooWide", err)
	}
	if _, err := ledger.Attach("group-a", "orders", 0, 2, -1, 5); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("negative offset error = %v, want ErrInvalidArgument", err)
	}
	if _, err := ledger.Attach("group-b", "orders", 0, 2, 20, 5); !errors.Is(err, impl.ErrAssignmentNotFound) {
		t.Fatalf("unknown assignment error = %v, want ErrAssignmentNotFound", err)
	}
	if got := ledger.Pending("group-a", "orders", 0); got != 1 {
		t.Fatalf("Pending() after rejections = %d, want 1", got)
	}
}

func TestCommitRejectsDuplicateAndUnregistered(t *testing.T) {
	ledger := newTestLedger()
	openAssignment(t, ledger, "group-a", "orders", 0, 1)
	attachCheckpoint(t, ledger, "group-a", "orders", 0, 1, 100, 10)
	if _, err := ledger.Commit("group-a", "orders", 0, 2, 1); !errors.Is(err, impl.ErrStaleGeneration) {
		t.Fatalf("stale generation error = %v, want ErrStaleGeneration", err)
	}
	if _, err := ledger.Commit("group-a", "orders", 0, 1, 9); !errors.Is(err, impl.ErrCheckpointNotFound) {
		t.Fatalf("unknown batch error = %v, want ErrCheckpointNotFound", err)
	}
	commitCheckpoint(t, ledger, "group-a", "orders", 0, 1, 1)
	if _, err := ledger.Commit("group-a", "orders", 0, 1, 1); !errors.Is(err, impl.ErrCheckpointCommitted) {
		t.Fatalf("repeated commit error = %v, want ErrCheckpointCommitted", err)
	}
	if got := ledger.Committed("group-a", "orders", 0); got != 110 {
		t.Fatalf("Committed() after rejections = %d, want 110", got)
	}
	if stats := ledger.Stats(); stats.Rejected == 0 {
		t.Fatalf("stats = %+v, want recorded rejections", stats)
	}
}

func TestRetireRejectsUnknownAndRetired(t *testing.T) {
	ledger := newTestLedger()
	if err := ledger.Retire("group-a", "orders", 9); !errors.Is(err, impl.ErrAssignmentNotFound) {
		t.Fatalf("unknown retire error = %v, want ErrAssignmentNotFound", err)
	}
	openAssignment(t, ledger, "group-a", "orders", 9, 1)
	if err := ledger.Retire("group-a", "orders", 9); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if err := ledger.Retire("group-a", "orders", 9); !errors.Is(err, impl.ErrAssignmentRetired) {
		t.Fatalf("repeated retire error = %v, want ErrAssignmentRetired", err)
	}
	if got := len(ledger.Tombstones()); got != 1 {
		t.Fatalf("len(Tombstones()) = %d, want 1", got)
	}
}

// Quotas.

func TestAssignmentQuotaRejectsExtraAssignment(t *testing.T) {
	limits := testLimits()
	limits.MaxAssignments = 2
	ledger := impl.NewConsumerOffsetLedger(limits)
	openAssignment(t, ledger, "group-a", "orders", 0, 1)
	openAssignment(t, ledger, "group-a", "orders", 1, 1)
	if _, err := ledger.Open("group-a", "orders", 2, 1); !errors.Is(err, impl.ErrAssignmentCap) {
		t.Fatalf("assignment over capacity error = %v, want ErrAssignmentCap", err)
	}
	if err := ledger.Retire("group-a", "orders", 0); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	openAssignment(t, ledger, "group-a", "orders", 2, 1)
	if got := len(ledger.AssignmentIDs()); got != 2 {
		t.Fatalf("len(AssignmentIDs()) = %d, want 2 active assignments", got)
	}
}

func TestCheckpointQuotaRejectsExtra(t *testing.T) {
	limits := testLimits()
	limits.MaxCheckpointsPerAssignment = 2
	limits.MaxPendingCheckpoint = 1
	ledger := impl.NewConsumerOffsetLedger(limits)
	openAssignment(t, ledger, "group-a", "orders", 0, 1)
	attachCheckpoint(t, ledger, "group-a", "orders", 0, 1, 10, 5)
	if _, err := ledger.Attach("group-a", "orders", 0, 2, 20, 5); !errors.Is(err, impl.ErrPendingCap) {
		t.Fatalf("pending over capacity error = %v, want ErrPendingCap", err)
	}
	commitCheckpoint(t, ledger, "group-a", "orders", 0, 1, 1)
	attachCheckpoint(t, ledger, "group-a", "orders", 0, 2, 20, 5)
	commitCheckpoint(t, ledger, "group-a", "orders", 0, 1, 2)
	if _, err := ledger.Attach("group-a", "orders", 0, 3, 30, 5); !errors.Is(err, impl.ErrCheckpointCap) {
		t.Fatalf("checkpoint over capacity error = %v, want ErrCheckpointCap", err)
	}
	if got := ledger.Pending("group-a", "orders", 0); got != 0 {
		t.Fatalf("Pending() = %d, want 0", got)
	}
	if got := ledger.Committed("group-a", "orders", 0); got != 25 {
		t.Fatalf("Committed() = %d, want 25", got)
	}
}

func TestTombstoneQuotaRejectsExtraRetire(t *testing.T) {
	limits := testLimits()
	limits.MaxAssignments = 3
	limits.MaxTombstones = 1
	ledger := impl.NewConsumerOffsetLedger(limits)
	openAssignment(t, ledger, "group-a", "orders", 0, 1)
	openAssignment(t, ledger, "group-a", "orders", 1, 1)
	if err := ledger.Retire("group-a", "orders", 0); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if err := ledger.Retire("group-a", "orders", 1); !errors.Is(err, impl.ErrTombstoneCap) {
		t.Fatalf("tombstone over capacity error = %v, want ErrTombstoneCap", err)
	}
	if ledger.Retired("group-a", "orders", 1) {
		t.Fatalf("Retired() = true after a rejected retire")
	}
	if got := ledger.PruneTombstones(0); got != 1 {
		t.Fatalf("PruneTombstones(0) = %d, want 1", got)
	}
	if err := ledger.Retire("group-a", "orders", 1); err != nil {
		t.Fatalf("Retire after pruning failed: %v", err)
	}
}

// Export and load.

func TestExportLoadRoundTripRestoresLedger(t *testing.T) {
	ledger := newTestLedger()
	openAssignment(t, ledger, "group-a", "orders", 0, 1)
	attachCheckpoint(t, ledger, "group-a", "orders", 0, 1, 100, 20)
	commitCheckpoint(t, ledger, "group-a", "orders", 0, 1, 1)
	openAssignment(t, ledger, "group-b", "orders", 0, 1)
	if err := ledger.Retire("group-b", "orders", 0); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	snapshot, err := ledger.ExportLedger()
	if err != nil {
		t.Fatalf("ExportLedger failed: %v", err)
	}
	if got := ledger.EncodedSize(); got <= 0 {
		t.Fatalf("EncodedSize() = %d, want a positive byte count", got)
	}
	if got := ledger.CachedBytes(); got <= 0 {
		t.Fatalf("CachedBytes() = %d, want a positive byte count", got)
	}
	restored := impl.NewConsumerOffsetLedger(testLimits())
	if err := restored.LoadLedger(snapshot); err != nil {
		t.Fatalf("LoadLedger failed: %v", err)
	}
	if got := restored.Limits(); got != testLimits() {
		t.Fatalf("restored Limits() = %+v, want %+v", got, testLimits())
	}
	view, ok := restored.Assignment("group-a", "orders", 0)
	if !ok || view.Generation != 1 || view.Committed != 120 || view.Pending != 0 || view.Checkpoints != 1 {
		t.Fatalf("restored Assignment() = %+v/%v, want generation 1 at offset 120", view, ok)
	}
	if got := restored.Committed("group-a", "orders", 0); got != 120 {
		t.Fatalf("restored Committed() = %d, want 120", got)
	}
	checkpoint, ok := restored.Checkpoint("group-a", "orders", 0, 1)
	if !ok || checkpoint.Offset != 100 || checkpoint.Span != 20 || !checkpoint.Committed {
		t.Fatalf("restored Checkpoint() = %+v/%v, want the committed batch", checkpoint, ok)
	}
	if tombstones := restored.Tombstones(); len(tombstones) != 1 || tombstones[0].Consumer != "group-b" || tombstones[0].Partition != 0 {
		t.Fatalf("restored Tombstones() = %+v, want the retired assignment", tombstones)
	}
	if stats := restored.Stats(); stats.Assignments != 1 || stats.Checkpoints != 1 || stats.Committed != 120 || stats.Tombstones != 1 {
		t.Fatalf("restored stats = %+v, want one assignment at offset 120 and one tombstone", stats)
	}
	attachCheckpoint(t, restored, "group-a", "orders", 0, 2, 130, 10)
	commitCheckpoint(t, restored, "group-a", "orders", 0, 1, 2)
	if got := restored.Committed("group-a", "orders", 0); got != 140 {
		t.Fatalf("Committed() after restore and commit = %d, want 140", got)
	}
}

func TestLoadLedgerRejectsMalformedAndKeepsState(t *testing.T) {
	ledger := newTestLedger()
	openAssignment(t, ledger, "group-a", "orders", 0, 1)
	attachCheckpoint(t, ledger, "group-a", "orders", 0, 1, 80, 10)
	commitCheckpoint(t, ledger, "group-a", "orders", 0, 1, 1)
	if err := ledger.LoadLedger(impl.OffsetSnapshot{}); !errors.Is(err, impl.ErrBadSnapshot) {
		t.Fatalf("empty snapshot error = %v, want ErrBadSnapshot", err)
	}
	if got := ledger.Committed("group-a", "orders", 0); got != 90 {
		t.Fatalf("Committed() after rejected load = %d, want 90", got)
	}
	if _, ok := ledger.Checkpoint("group-a", "orders", 0, 1); !ok {
		t.Fatalf("Checkpoint() missing after rejected load")
	}
	if value, ok := ledger.Assignment("group-a", "orders", 0); !ok || value.Generation != 1 {
		t.Fatalf("Assignment() after rejected load = %+v/%v, want generation 1", value, ok)
	}
	if got := len(ledger.AssignmentIDs()); got != 1 {
		t.Fatalf("len(AssignmentIDs()) after rejected load = %d, want 1", got)
	}
}

// Concurrency.

func TestConcurrentCommitDifferentBatches(t *testing.T) {
	limits := testLimits()
	limits.MaxCheckpointsPerAssignment = 8
	limits.MaxPendingCheckpoint = 8
	ledger := impl.NewConsumerOffsetLedger(limits)
	openAssignment(t, ledger, "group-a", "orders", 0, 1)
	const workers = 8
	for i := 0; i < workers; i++ {
		attachCheckpoint(t, ledger, "group-a", "orders", 0, uint64(i+1), int64(i*10), 10)
	}
	var wg sync.WaitGroup
	errs := make([]error, workers)
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func(i int) {
			defer wg.Done()
			_, errs[i] = ledger.Commit("group-a", "orders", 0, 1, uint64(i+1))
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("batch %d commit failed: %v", i+1, err)
		}
	}
	if got := ledger.Committed("group-a", "orders", 0); got != workers*10 {
		t.Fatalf("Committed() = %d, want %d", got, workers*10)
	}
	if got := ledger.Pending("group-a", "orders", 0); got != 0 {
		t.Fatalf("Pending() = %d, want 0", got)
	}
	for i := 0; i < workers; i++ {
		if checkpoint, ok := ledger.Checkpoint("group-a", "orders", 0, uint64(i+1)); !ok || !checkpoint.Committed {
			t.Fatalf("checkpoint %d = %+v/%v, want a committed checkpoint", i+1, checkpoint, ok)
		}
	}
	if stats := ledger.Stats(); stats.Sealed != workers || stats.Rejected != 0 {
		t.Fatalf("stats = %+v, want %d sealed checkpoints", stats, workers)
	}
}
