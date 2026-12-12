package task

import (
	"errors"
	"sync"
	"testing"

	impl "gsb/batch70-go-game-loot-tombstone"
)

func testLootLimits() impl.LootLimits {
	return impl.LootLimits{
		MaxDrops:             8,
		MaxSharesPerDrop:     4,
		MaxQuantityPerDrop:   1000,
		MaxPickupBatch:       64,
		MaxOutstandingPickup: 16,
		MaxTombstones:        8,
	}
}

func newTestIndex() *impl.LootTombstoneIndex {
	return impl.NewLootTombstoneIndex(testLootLimits())
}

func openDrop(t *testing.T, index *impl.LootTombstoneIndex, id, table string, quantity int) impl.DropView {
	t.Helper()
	view, err := index.Open(id, table, quantity)
	if err != nil {
		t.Fatalf("Open(%q, %q, %d) failed: %v", id, table, quantity, err)
	}
	return view
}

func attachShare(t *testing.T, index *impl.LootTombstoneIndex, id, recipient string, share int) impl.ShareView {
	t.Helper()
	view, err := index.Attach(id, recipient, share)
	if err != nil {
		t.Fatalf("Attach(%q, %q, %d) failed: %v", id, recipient, share, err)
	}
	return view
}

func commitPickup(t *testing.T, index *impl.LootTombstoneIndex, id string, batch uint64, quantity int) impl.PickupView {
	t.Helper()
	marked, err := index.Commit(id, batch, quantity)
	if err != nil {
		t.Fatalf("Commit(%q, %d, %d) failed: %v", id, batch, quantity, err)
	}
	return marked
}

// Construction.

func TestNewIndexOpensDrop(t *testing.T) {
	index := newTestIndex()
	if got := len(index.DropIDs()); got != 0 {
		t.Fatalf("len(DropIDs()) = %d, want 0", got)
	}
	if got := index.Picked("drop-a"); got != 0 {
		t.Fatalf("Picked() = %d, want 0", got)
	}
	view := openDrop(t, index, "drop-a", "boss-a", 40)
	if view.ID != "drop-a" || view.Table != "boss-a" || view.Quantity != 40 || view.Picked != 0 || view.Shares != 0 || view.Generation != 1 || view.Retired {
		t.Fatalf("drop view = %+v, want a fresh drop of forty items", view)
	}
	if got := index.Generation("drop-a"); got != 1 {
		t.Fatalf("Generation() = %d, want 1", got)
	}
	if stats := index.Stats(); stats.Drops != 1 || stats.Picked != 0 || stats.Committed != 0 {
		t.Fatalf("stats = %+v, want one drop without pickups", stats)
	}
}

func TestEmptyIndexReportsZeroState(t *testing.T) {
	index := newTestIndex()
	if got := index.Limits(); got != testLootLimits() {
		t.Fatalf("Limits() = %+v, want %+v", got, testLootLimits())
	}
	if stats := index.Stats(); stats != (impl.LootStats{}) {
		t.Fatalf("stats = %+v, want zero counters", stats)
	}
	if got := len(index.DropIDs()); got != 0 {
		t.Fatalf("len(DropIDs()) = %d, want 0", got)
	}
	if got := len(index.Tombstones()); got != 0 {
		t.Fatalf("len(Tombstones()) = %d, want 0", got)
	}
	if got := index.Outstanding("drop-a"); got != 0 {
		t.Fatalf("Outstanding() = %d, want 0", got)
	}
	if got := index.CachedBytes(); got != 0 {
		t.Fatalf("CachedBytes() = %d, want 0", got)
	}
	if got := index.EncodedSize(); got != 0 {
		t.Fatalf("EncodedSize() = %d, want 0", got)
	}
}

func TestApplyLimitsReplacesAndRejectsInvalid(t *testing.T) {
	index := newTestIndex()
	limits := impl.LootLimits{
		MaxDrops:             3,
		MaxSharesPerDrop:     2,
		MaxQuantityPerDrop:   50,
		MaxPickupBatch:       8,
		MaxOutstandingPickup: 4,
		MaxTombstones:        2,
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
	cases := []impl.LootLimits{
		{MaxDrops: 0, MaxSharesPerDrop: 2, MaxQuantityPerDrop: 50, MaxPickupBatch: 8, MaxOutstandingPickup: 4, MaxTombstones: 2},
		{MaxDrops: 3, MaxSharesPerDrop: 0, MaxQuantityPerDrop: 50, MaxPickupBatch: 8, MaxOutstandingPickup: 4, MaxTombstones: 2},
		{MaxDrops: 3, MaxSharesPerDrop: 2, MaxQuantityPerDrop: 0, MaxPickupBatch: 8, MaxOutstandingPickup: 4, MaxTombstones: 2},
		{MaxDrops: 3, MaxSharesPerDrop: 2, MaxQuantityPerDrop: 50, MaxPickupBatch: 0, MaxOutstandingPickup: 4, MaxTombstones: 2},
		{MaxDrops: 3, MaxSharesPerDrop: 2, MaxQuantityPerDrop: 50, MaxPickupBatch: 8, MaxOutstandingPickup: 0, MaxTombstones: 2},
		{MaxDrops: 3, MaxSharesPerDrop: 2, MaxQuantityPerDrop: 50, MaxPickupBatch: 8, MaxOutstandingPickup: 4, MaxTombstones: 0},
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

func TestOpenRejectsDuplicateAndInvalidQuantity(t *testing.T) {
	index := newTestIndex()
	openDrop(t, index, "drop-a", "boss-a", 40)
	if _, err := index.Open("drop-a", "boss-b", 40); !errors.Is(err, impl.ErrDropExists) {
		t.Fatalf("duplicate drop error = %v, want ErrDropExists", err)
	}
	if _, err := index.Open("drop-b", "boss-a", 0); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero quantity error = %v, want ErrInvalidArgument", err)
	}
	if _, err := index.Open("drop-c", "", 10); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("empty table error = %v, want ErrInvalidArgument", err)
	}
	if got := len(index.DropIDs()); got != 1 {
		t.Fatalf("len(DropIDs()) = %d, want 1", got)
	}
}

// Main lifecycle.

func TestAttachRegistersRecipientShare(t *testing.T) {
	index := newTestIndex()
	openDrop(t, index, "drop-a", "boss-a", 60)
	view := attachShare(t, index, "drop-a", "player-a", 2)
	if view.Drop != "drop-a" || view.Recipient != "player-a" || view.Share != 2 || view.Generation != 1 {
		t.Fatalf("share = %+v, want player-a holding two shares", view)
	}
	attachShare(t, index, "drop-a", "player-b", 1)
	if stats := index.Stats(); stats.Shares != 2 {
		t.Fatalf("stats = %+v, want two recipient shares", stats)
	}
	if view, ok := index.Drop("drop-a"); !ok || view.Shares != 2 {
		t.Fatalf("Drop() = %+v/%v, want two shares on the drop", view, ok)
	}
}

func TestCommitMarksPickup(t *testing.T) {
	index := newTestIndex()
	openDrop(t, index, "drop-a", "boss-a", 100)
	marked := commitPickup(t, index, "drop-a", 7, 5)
	if marked.Drop != "drop-a" || marked.Batch != 7 || marked.Quantity != 5 || marked.Generation != 1 {
		t.Fatalf("pickup = %+v, want batch 7 marking five items", marked)
	}
	if got := index.Picked("drop-a"); got != 5 {
		t.Fatalf("Picked() = %d, want 5", got)
	}
	if stored, ok := index.Pickup("drop-a", 7); !ok || stored.Quantity != 5 {
		t.Fatalf("Pickup() = %+v/%v, want the marked batch", stored, ok)
	}
	if pickups := index.Pickups("drop-a"); len(pickups) != 1 || pickups[0].Batch != 7 {
		t.Fatalf("Pickups() = %+v, want batch 7", pickups)
	}
	if view, ok := index.Drop("drop-a"); !ok || view.Picked != 5 {
		t.Fatalf("Drop() = %+v/%v, want five picked items", view, ok)
	}
	if stats := index.Stats(); stats.Committed != 1 || stats.Picked != 5 {
		t.Fatalf("stats = %+v, want one pickup marking five items", stats)
	}
}

func TestRollbackUnmarksPickup(t *testing.T) {
	index := newTestIndex()
	openDrop(t, index, "drop-a", "boss-a", 100)
	commitPickup(t, index, "drop-a", 4, 6)
	if err := index.Rollback("drop-a", 4); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if _, ok := index.Pickup("drop-a", 4); ok {
		t.Fatalf("Pickup() still reports the rolled back batch")
	}
	if got := index.Picked("drop-a"); got != 0 {
		t.Fatalf("Picked() = %d, want 0", got)
	}
	if got := index.Outstanding("drop-a"); got != 0 {
		t.Fatalf("Outstanding() = %d, want 0", got)
	}
	if stats := index.Stats(); stats.RolledBack != 1 || stats.Committed != 1 {
		t.Fatalf("stats = %+v, want one rollback after one pickup", stats)
	}
}

func TestPickupsReconcileWithDropView(t *testing.T) {
	index := newTestIndex()
	openDrop(t, index, "drop-a", "boss-a", 20)
	commitPickup(t, index, "drop-a", 1, 3)
	commitPickup(t, index, "drop-a", 2, 5)
	if got := index.Picked("drop-a"); got != 8 {
		t.Fatalf("Picked() = %d, want 8", got)
	}
	if got := index.Outstanding("drop-a"); got != 2 {
		t.Fatalf("Outstanding() = %d, want 2", got)
	}
	if view, ok := index.Drop("drop-a"); !ok || view.Picked != 8 || view.Quantity != 20 {
		t.Fatalf("Drop() = %+v/%v, want eight of twenty items picked", view, ok)
	}
	if pickups := index.Pickups("drop-a"); len(pickups) != 2 {
		t.Fatalf("Pickups() = %+v, want two marks", pickups)
	}
	if stats := index.Stats(); stats.Committed != 2 || stats.Picked != 8 {
		t.Fatalf("stats = %+v, want two marks of eight items", stats)
	}
}

func TestRetireWritesTombstoneAndPrune(t *testing.T) {
	index := newTestIndex()
	openDrop(t, index, "drop-a", "boss-a", 20)
	commitPickup(t, index, "drop-a", 1, 2)
	if err := index.Retire("drop-a"); !errors.Is(err, impl.ErrDropBusy) {
		t.Fatalf("retire with picked quantity error = %v, want ErrDropBusy", err)
	}
	if err := index.Rollback("drop-a", 1); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if err := index.Retire("drop-a"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if !index.Retired("drop-a") {
		t.Fatalf("Retired() = false, want true")
	}
	if view, ok := index.Drop("drop-a"); !ok || !view.Retired {
		t.Fatalf("Drop() = %+v/%v, want a retired drop", view, ok)
	}
	tombstone, ok := index.Tombstone("drop-a")
	if !ok || tombstone.ID != "drop-a" || tombstone.Generation != 1 || tombstone.Picked != 0 {
		t.Fatalf("Tombstone() = %+v/%v, want a clean tombstone of generation 1", tombstone, ok)
	}
	if got := len(index.Tombstones()); got != 1 {
		t.Fatalf("len(Tombstones()) = %d, want 1", got)
	}
	if _, err := index.Commit("drop-a", 2, 1); !errors.Is(err, impl.ErrDropRetired) {
		t.Fatalf("commit after retire error = %v, want ErrDropRetired", err)
	}
	for _, id := range []string{"drop-b", "drop-c"} {
		openDrop(t, index, id, "boss-b", 20)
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
	if _, ok := index.Tombstone("drop-a"); ok {
		t.Fatalf("Tombstone() still reports the pruned drop")
	}
	if got := index.PruneTombstones(0); got != 2 {
		t.Fatalf("PruneTombstones(0) = %d, want 2", got)
	}
	if got := len(index.Tombstones()); got != 0 {
		t.Fatalf("len(Tombstones()) = %d, want 0", got)
	}
	if got := index.TombstoneBytes(); got != 0 {
		t.Fatalf("TombstoneBytes() = %d, want 0 after pruning", got)
	}
}

// Rejections.

func TestAttachRejectsDuplicateAndZeroShare(t *testing.T) {
	index := newTestIndex()
	openDrop(t, index, "drop-a", "boss-a", 60)
	attachShare(t, index, "drop-a", "player-a", 2)
	if _, err := index.Attach("drop-a", "player-a", 2); !errors.Is(err, impl.ErrShareExists) {
		t.Fatalf("duplicate share error = %v, want ErrShareExists", err)
	}
	if _, err := index.Attach("drop-a", "player-b", 0); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero share error = %v, want ErrInvalidArgument", err)
	}
	if _, err := index.Attach("drop-missing", "player-a", 1); !errors.Is(err, impl.ErrDropNotFound) {
		t.Fatalf("unknown drop error = %v, want ErrDropNotFound", err)
	}
	if stats := index.Stats(); stats.Shares != 1 {
		t.Fatalf("stats = %+v, want one share after the rejections", stats)
	}
}

func TestCommitRejectsDuplicateAndOverPickup(t *testing.T) {
	index := newTestIndex()
	openDrop(t, index, "drop-a", "boss-a", 10)
	commitPickup(t, index, "drop-a", 1, 5)
	if _, err := index.Commit("drop-a", 1, 5); !errors.Is(err, impl.ErrPickupExists) {
		t.Fatalf("duplicate pickup error = %v, want ErrPickupExists", err)
	}
	if _, err := index.Commit("drop-a", 2, 6); !errors.Is(err, impl.ErrQuantityExhausted) {
		t.Fatalf("over pickup error = %v, want ErrQuantityExhausted", err)
	}
	if got := index.Picked("drop-a"); got != 5 {
		t.Fatalf("Picked() after rejections = %d, want 5", got)
	}
	if stats := index.Stats(); stats.Committed != 1 || stats.Rejected == 0 {
		t.Fatalf("stats = %+v, want one pickup and recorded rejections", stats)
	}
}

func TestCommitRejectsUnknownAndRetiredDrop(t *testing.T) {
	index := newTestIndex()
	if _, err := index.Commit("drop-missing", 1, 1); !errors.Is(err, impl.ErrDropNotFound) {
		t.Fatalf("unknown drop error = %v, want ErrDropNotFound", err)
	}
	openDrop(t, index, "drop-a", "boss-a", 10)
	commitPickup(t, index, "drop-a", 1, 1)
	if err := index.Rollback("drop-a", 1); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if err := index.Retire("drop-a"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if _, err := index.Commit("drop-a", 2, 1); !errors.Is(err, impl.ErrDropRetired) {
		t.Fatalf("commit after retire error = %v, want ErrDropRetired", err)
	}
	if got := index.Picked("drop-a"); got != 0 {
		t.Fatalf("Picked() = %d, want 0", got)
	}
}

// Quotas.

func TestDropQuotaRejectsExtra(t *testing.T) {
	limits := testLootLimits()
	limits.MaxDrops = 2
	index := impl.NewLootTombstoneIndex(limits)
	openDrop(t, index, "drop-a", "boss-a", 10)
	openDrop(t, index, "drop-b", "boss-a", 10)
	if _, err := index.Open("drop-c", "boss-a", 10); !errors.Is(err, impl.ErrDropCap) {
		t.Fatalf("drop over capacity error = %v, want ErrDropCap", err)
	}
	if got := len(index.DropIDs()); got != 2 {
		t.Fatalf("len(DropIDs()) = %d, want 2", got)
	}
}

func TestShareAndPickupQuotaRejectsExtra(t *testing.T) {
	limits := testLootLimits()
	limits.MaxSharesPerDrop = 2
	limits.MaxOutstandingPickup = 2
	index := impl.NewLootTombstoneIndex(limits)
	openDrop(t, index, "drop-a", "boss-a", 100)
	attachShare(t, index, "drop-a", "player-a", 1)
	attachShare(t, index, "drop-a", "player-b", 1)
	if _, err := index.Attach("drop-a", "player-c", 1); !errors.Is(err, impl.ErrShareCap) {
		t.Fatalf("share over capacity error = %v, want ErrShareCap", err)
	}
	commitPickup(t, index, "drop-a", 1, 1)
	commitPickup(t, index, "drop-a", 2, 1)
	if _, err := index.Commit("drop-a", 3, 1); !errors.Is(err, impl.ErrPickupCap) {
		t.Fatalf("pickup over capacity error = %v, want ErrPickupCap", err)
	}
	if got := index.Picked("drop-a"); got != 2 {
		t.Fatalf("Picked() = %d, want 2", got)
	}
}

func TestRetireRejectsBusyAndTombstoneCap(t *testing.T) {
	limits := testLootLimits()
	limits.MaxDrops = 2
	limits.MaxTombstones = 1
	index := impl.NewLootTombstoneIndex(limits)
	openDrop(t, index, "drop-a", "boss-a", 10)
	openDrop(t, index, "drop-b", "boss-a", 10)
	if err := index.Retire("drop-a"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	openDrop(t, index, "drop-c", "boss-a", 10)
	if err := index.Retire("drop-b"); !errors.Is(err, impl.ErrTombstoneCap) {
		t.Fatalf("tombstone over capacity error = %v, want ErrTombstoneCap", err)
	}
	if index.Retired("drop-b") {
		t.Fatalf("Retired() = true after a rejected retire")
	}
	if got := index.PruneTombstones(0); got != 1 {
		t.Fatalf("PruneTombstones(0) = %d, want 1", got)
	}
	if err := index.Retire("drop-b"); err != nil {
		t.Fatalf("Retire after pruning failed: %v", err)
	}
}

// Export and load.

func TestExportLoadRoundTripRestoresIndex(t *testing.T) {
	index := newTestIndex()
	openDrop(t, index, "drop-a", "boss-a", 60)
	attachShare(t, index, "drop-a", "player-a", 2)
	commitPickup(t, index, "drop-a", 5, 4)
	openDrop(t, index, "drop-b", "boss-b", 30)
	attachShare(t, index, "drop-b", "player-b", 1)
	commitPickup(t, index, "drop-b", 6, 3)
	if err := index.Rollback("drop-b", 6); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if err := index.Retire("drop-b"); err != nil {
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
	restored := impl.NewLootTombstoneIndex(testLootLimits())
	if err := restored.LoadLedger(snapshot); err != nil {
		t.Fatalf("LoadLedger failed: %v", err)
	}
	if got := restored.Limits(); got != testLootLimits() {
		t.Fatalf("restored Limits() = %+v, want %+v", got, testLootLimits())
	}
	if got := restored.Generation("drop-a"); got != 1 {
		t.Fatalf("restored Generation() = %d, want 1", got)
	}
	if got := restored.Picked("drop-a"); got != 4 {
		t.Fatalf("restored Picked() = %d, want 4", got)
	}
	if view, ok := restored.Drop("drop-a"); !ok || view.Quantity != 60 || view.Picked != 4 {
		t.Fatalf("restored Drop() = %+v/%v, want four of sixty items picked", view, ok)
	}
	if pickup, ok := restored.Pickup("drop-a", 5); !ok || pickup.Quantity != 4 {
		t.Fatalf("restored Pickup() = %+v/%v, want the four-item batch", pickup, ok)
	}
	if tombstones := restored.Tombstones(); len(tombstones) != 1 || tombstones[0] != "drop-b" {
		t.Fatalf("restored Tombstones() = %+v, want [drop-b]", tombstones)
	}
	if stats := restored.Stats(); stats.Picked != 4 || stats.Tombstones != 1 {
		t.Fatalf("restored stats = %+v, want four picked and one tombstone", stats)
	}
	commitPickup(t, restored, "drop-a", 7, 2)
	if got := restored.Picked("drop-a"); got != 6 {
		t.Fatalf("Picked() after restore and commit = %d, want 6", got)
	}
}

func TestLoadLedgerRejectsMalformedAndKeepsState(t *testing.T) {
	index := newTestIndex()
	openDrop(t, index, "drop-a", "boss-a", 40)
	attachShare(t, index, "drop-a", "player-a", 1)
	commitPickup(t, index, "drop-a", 1, 2)
	if err := index.LoadLedger(impl.LootSnapshot{}); !errors.Is(err, impl.ErrBadSnapshot) {
		t.Fatalf("empty snapshot error = %v, want ErrBadSnapshot", err)
	}
	if got := index.Picked("drop-a"); got != 2 {
		t.Fatalf("Picked() after rejected load = %d, want 2", got)
	}
	if _, ok := index.Pickup("drop-a", 1); !ok {
		t.Fatalf("Pickup() missing after rejected load")
	}
	if got := len(index.DropIDs()); got != 1 {
		t.Fatalf("len(DropIDs()) after rejected load = %d, want 1", got)
	}
}

// Concurrency.

func TestConcurrentCommitDifferentPickups(t *testing.T) {
	index := newTestIndex()
	openDrop(t, index, "drop-a", "boss-a", 1000)
	const workers = 8
	var wg sync.WaitGroup
	errs := make([]error, workers)
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func(i int) {
			defer wg.Done()
			_, errs[i] = index.Commit("drop-a", uint64(i+1), 1)
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("batch %d failed: %v", i, err)
		}
	}
	if got := index.Picked("drop-a"); got != workers {
		t.Fatalf("Picked() = %d, want %d", got, workers)
	}
	if stats := index.Stats(); stats.Committed != workers {
		t.Fatalf("stats = %+v, want %d pickups", stats, workers)
	}
	for i := 0; i < workers; i++ {
		if _, ok := index.Pickup("drop-a", uint64(i+1)); !ok {
			t.Fatalf("batch %d missing from the index", i+1)
		}
	}
}
