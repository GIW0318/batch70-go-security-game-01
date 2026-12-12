package task

import (
	"errors"
	"sync"
	"testing"

	impl "gsb/batch70-go-game-loot-table-quota"
)

func testLootLimits() impl.LootLimits {
	return impl.LootLimits{
		MaxTables:              8,
		MaxItemsPerTable:       4,
		MaxWeightPerItem:       20,
		MaxRollsPerBatch:       10,
		MaxOpenBatchesPerTable: 16,
		MaxTombstones:          4,
	}
}

func newTestBook() *impl.LootTableBook {
	return impl.NewLootTableBook(testLootLimits())
}

func openTable(t *testing.T, book *impl.LootTableBook, id string, generation uint64, weightBudget int) impl.TableView {
	t.Helper()
	view, err := book.Open(id, generation, weightBudget)
	if err != nil {
		t.Fatalf("Open(%q, %d, %d) failed: %v", id, generation, weightBudget, err)
	}
	return view
}

func attachItem(t *testing.T, book *impl.LootTableBook, tableID, itemID string, weight int) impl.ItemView {
	t.Helper()
	item, err := book.Attach(tableID, itemID, weight)
	if err != nil {
		t.Fatalf("Attach(%q, %q, %d) failed: %v", tableID, itemID, weight, err)
	}
	return item
}

func settleBatch(t *testing.T, book *impl.LootTableBook, tableID, itemID, batchID string, rolls int) impl.BatchView {
	t.Helper()
	batch, err := book.Commit(tableID, itemID, batchID, rolls)
	if err != nil {
		t.Fatalf("Commit(%q, %q, %q, %d) failed: %v", tableID, itemID, batchID, rolls, err)
	}
	return batch
}

// Construction and limits.

func TestNewBookStartsEmpty(t *testing.T) {
	book := newTestBook()
	if got := len(book.TableIDs()); got != 0 {
		t.Fatalf("len(TableIDs()) = %d, want 0", got)
	}
	if view, ok := book.Table("table-a"); ok {
		t.Fatalf("Table() = %+v, want no table", view)
	}
	if got := book.Generation("table-a"); got != 0 {
		t.Fatalf("Generation() = %d, want 0", got)
	}
	if got := book.CachedBytes(); got != 0 {
		t.Fatalf("CachedBytes() = %d, want 0", got)
	}
	view := openTable(t, book, "table-a", 1, 100)
	if view.Items != 0 || view.OpenBatches != 0 || view.Consumed != 0 || view.Retired {
		t.Fatalf("table view = %+v, want an empty fresh table", view)
	}
}

func TestApplyLimitsReplacesBounds(t *testing.T) {
	book := newTestBook()
	limits := impl.LootLimits{
		MaxTables:              4,
		MaxItemsPerTable:       2,
		MaxWeightPerItem:       10,
		MaxRollsPerBatch:       5,
		MaxOpenBatchesPerTable: 4,
		MaxTombstones:          2,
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
	openTable(t, book, "table-a", 1, 40)
}

func TestApplyLimitsRejectsInvalidAndKeepsOld(t *testing.T) {
	book := newTestBook()
	cases := []impl.LootLimits{
		{MaxTables: 0, MaxItemsPerTable: 2, MaxWeightPerItem: 10, MaxRollsPerBatch: 5, MaxOpenBatchesPerTable: 4, MaxTombstones: 2},
		{MaxTables: 4, MaxItemsPerTable: 0, MaxWeightPerItem: 10, MaxRollsPerBatch: 5, MaxOpenBatchesPerTable: 4, MaxTombstones: 2},
		{MaxTables: 4, MaxItemsPerTable: 2, MaxWeightPerItem: 0, MaxRollsPerBatch: 5, MaxOpenBatchesPerTable: 4, MaxTombstones: 2},
		{MaxTables: 4, MaxItemsPerTable: 2, MaxWeightPerItem: 10, MaxRollsPerBatch: 0, MaxOpenBatchesPerTable: 4, MaxTombstones: 2},
		{MaxTables: 4, MaxItemsPerTable: 2, MaxWeightPerItem: 10, MaxRollsPerBatch: 5, MaxOpenBatchesPerTable: 0, MaxTombstones: 2},
		{MaxTables: 4, MaxItemsPerTable: 2, MaxWeightPerItem: 10, MaxRollsPerBatch: 5, MaxOpenBatchesPerTable: 4, MaxTombstones: 0},
	}
	for i, limits := range cases {
		if _, err := book.ApplyLimits(limits); !errors.Is(err, impl.ErrInvalidArgument) {
			t.Fatalf("case %d: ApplyLimits error = %v, want ErrInvalidArgument", i, err)
		}
	}
	if got := book.Limits(); got != testLootLimits() {
		t.Fatalf("Limits() = %+v, want the original bounds", got)
	}
}

// Main lifecycle.

func TestOpenRegistersTableBudget(t *testing.T) {
	book := newTestBook()
	view := openTable(t, book, "table-a", 1, 100)
	if view.ID != "table-a" || view.Generation != 1 || view.WeightBudget != 100 || view.Consumed != 0 || view.Items != 0 || view.OpenBatches != 0 || view.Retired {
		t.Fatalf("table view = %+v, want generation 1 with a budget of 100", view)
	}
	stored, ok := book.Table("table-a")
	if !ok || stored.WeightBudget != 100 || stored.Generation != 1 {
		t.Fatalf("Table() = %+v/%v, want the registered table", stored, ok)
	}
	if got := book.Generation("table-a"); got != 1 {
		t.Fatalf("Generation() = %d, want 1", got)
	}
	if got := book.TableIDs(); len(got) != 1 || got[0] != "table-a" {
		t.Fatalf("TableIDs() = %v, want [table-a]", got)
	}
	if stats := book.Stats(); stats.Tables != 1 || stats.Items != 0 || stats.Committed != 0 {
		t.Fatalf("stats = %+v, want one table without activity", stats)
	}
}

func TestAttachRegistersItemWeight(t *testing.T) {
	book := newTestBook()
	openTable(t, book, "table-a", 1, 100)
	item := attachItem(t, book, "table-a", "sword", 3)
	if item.Table != "table-a" || item.Item != "sword" || item.Weight != 3 || item.Generation != 1 {
		t.Fatalf("item = %+v, want the sword with weight 3", item)
	}
	attachItem(t, book, "table-a", "shield", 2)
	if stored, ok := book.Item("table-a", "shield"); !ok || stored.Weight != 2 {
		t.Fatalf("Item() = %+v/%v, want the shield with weight 2", stored, ok)
	}
	if got := book.ItemWeight("table-a", "sword"); got != 3 {
		t.Fatalf("ItemWeight() = %d, want 3", got)
	}
	if items := book.Items("table-a"); len(items) != 2 {
		t.Fatalf("Items() = %+v, want two items", items)
	}
	if stats := book.Stats(); stats.Items != 2 {
		t.Fatalf("stats = %+v, want two items", stats)
	}
}

func TestCommitDeductsRemainingWeight(t *testing.T) {
	book := newTestBook()
	openTable(t, book, "table-a", 1, 100)
	attachItem(t, book, "table-a", "sword", 3)
	batch := settleBatch(t, book, "table-a", "sword", "batch-1", 5)
	if batch.Table != "table-a" || batch.Batch != "batch-1" || batch.Item != "sword" || batch.Rolls != 5 || batch.Cost != 15 || batch.Generation != 1 {
		t.Fatalf("batch = %+v, want five sword rolls costing 15", batch)
	}
	if got := book.Remaining("table-a"); got != 85 {
		t.Fatalf("Remaining() = %d, want 85", got)
	}
	if got := book.Consumed("table-a"); got != 15 {
		t.Fatalf("Consumed() = %d, want 15", got)
	}
	if stored, ok := book.Batch("table-a", "batch-1"); !ok || stored.Cost != 15 {
		t.Fatalf("Batch() = %+v/%v, want the settled batch", stored, ok)
	}
	if batches := book.Batches("table-a"); len(batches) != 1 || batches[0].Batch != "batch-1" {
		t.Fatalf("Batches() = %+v, want batch-1", batches)
	}
	if view, ok := book.Table("table-a"); !ok || view.Consumed != 15 || view.OpenBatches != 1 {
		t.Fatalf("Table() = %+v/%v, want one open batch holding 15", view, ok)
	}
	if stats := book.Stats(); stats.Committed != 1 || stats.Consumed != 15 {
		t.Fatalf("stats = %+v, want one settlement holding 15", stats)
	}
}

func TestRollbackReturnsWeightToQuota(t *testing.T) {
	book := newTestBook()
	openTable(t, book, "table-a", 1, 100)
	attachItem(t, book, "table-a", "sword", 2)
	settleBatch(t, book, "table-a", "sword", "batch-1", 6)
	if err := book.Rollback("table-a", "batch-1"); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if _, ok := book.Batch("table-a", "batch-1"); ok {
		t.Fatalf("Batch() still reports the rolled back batch")
	}
	if got := book.Consumed("table-a"); got != 0 {
		t.Fatalf("Consumed() = %d, want 0", got)
	}
	if got := book.Remaining("table-a"); got != 100 {
		t.Fatalf("Remaining() = %d, want 100", got)
	}
	if batches := book.Batches("table-a"); len(batches) != 0 {
		t.Fatalf("Batches() = %+v, want none", batches)
	}
	if stats := book.Stats(); stats.RolledBack != 1 || stats.Committed != 1 {
		t.Fatalf("stats = %+v, want one rollback after one settlement", stats)
	}
	if err := book.Rollback("table-a", "batch-1"); !errors.Is(err, impl.ErrBatchNotFound) {
		t.Fatalf("second rollback error = %v, want ErrBatchNotFound", err)
	}
}

func TestOpenNextGenerationResetsConsumedAndBatches(t *testing.T) {
	book := newTestBook()
	openTable(t, book, "table-a", 1, 100)
	attachItem(t, book, "table-a", "sword", 3)
	settleBatch(t, book, "table-a", "sword", "batch-1", 2)
	settleBatch(t, book, "table-a", "sword", "batch-2", 3)
	if got := book.Consumed("table-a"); got != 15 {
		t.Fatalf("Consumed() = %d, want 15", got)
	}
	next := openTable(t, book, "table-a", 2, 120)
	if next.Generation != 2 || next.WeightBudget != 120 || next.Consumed != 0 || next.OpenBatches != 0 || next.Items != 1 {
		t.Fatalf("table view = %+v, want generation 2 with one item and no batches", next)
	}
	if batches := book.Batches("table-a"); len(batches) != 0 {
		t.Fatalf("Batches() = %+v, want the old batches dropped", batches)
	}
	if got := book.Remaining("table-a"); got != 120 {
		t.Fatalf("Remaining() = %d, want 120", got)
	}
	if got := book.ItemWeight("table-a", "sword"); got != 3 {
		t.Fatalf("ItemWeight() = %d, want the item to survive the switch", got)
	}
	if got := len(book.Tombstones()); got != 0 {
		t.Fatalf("len(Tombstones()) = %d, want none for a generation switch", got)
	}
	settleBatch(t, book, "table-a", "sword", "batch-3", 1)
	if got := book.Consumed("table-a"); got != 3 {
		t.Fatalf("Consumed() = %d, want 3 on the new generation", got)
	}
}

// Rejections.

func TestOpenRejectsDuplicateAndStaleGeneration(t *testing.T) {
	book := newTestBook()
	openTable(t, book, "table-a", 1, 100)
	if _, err := book.Open("table-a", 1, 100); !errors.Is(err, impl.ErrTableExists) {
		t.Fatalf("duplicate generation error = %v, want ErrTableExists", err)
	}
	if _, err := book.Open("table-a", 0, 100); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero generation error = %v, want ErrInvalidArgument", err)
	}
	if _, err := book.Open("table-b", 1, 0); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero budget error = %v, want ErrInvalidArgument", err)
	}
	if _, err := book.Open("table-b", 1, -5); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("negative budget error = %v, want ErrInvalidArgument", err)
	}
	openTable(t, book, "table-a", 2, 120)
	if _, err := book.Open("table-a", 1, 100); !errors.Is(err, impl.ErrStaleGeneration) {
		t.Fatalf("stale generation error = %v, want ErrStaleGeneration", err)
	}
}

func TestAttachRejectsDuplicateZeroWeightAndUnknownTable(t *testing.T) {
	book := newTestBook()
	openTable(t, book, "table-a", 1, 100)
	attachItem(t, book, "table-a", "sword", 3)
	if _, err := book.Attach("table-a", "sword", 3); !errors.Is(err, impl.ErrItemExists) {
		t.Fatalf("duplicate item error = %v, want ErrItemExists", err)
	}
	if _, err := book.Attach("table-a", "shield", 0); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero weight error = %v, want ErrInvalidArgument", err)
	}
	if _, err := book.Attach("table-a", "shield", 21); !errors.Is(err, impl.ErrWeightRange) {
		t.Fatalf("heavy item error = %v, want ErrWeightRange", err)
	}
	if _, err := book.Attach("table-missing", "sword", 3); !errors.Is(err, impl.ErrTableNotFound) {
		t.Fatalf("unknown table error = %v, want ErrTableNotFound", err)
	}
	if err := book.Retire("table-a"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if _, err := book.Attach("table-a", "shield", 2); !errors.Is(err, impl.ErrTableRetired) {
		t.Fatalf("retired table error = %v, want ErrTableRetired", err)
	}
	if items := book.Items("table-a"); len(items) != 1 {
		t.Fatalf("Items() = %+v, want the one attached item", items)
	}
}

func TestCommitRejectsDuplicateUnknownAndOverQuota(t *testing.T) {
	book := newTestBook()
	openTable(t, book, "table-a", 1, 100)
	attachItem(t, book, "table-a", "sword", 3)
	attachItem(t, book, "table-a", "relic", 20)
	settleBatch(t, book, "table-a", "sword", "batch-1", 2)
	if _, err := book.Commit("table-a", "sword", "batch-1", 2); !errors.Is(err, impl.ErrBatchExists) {
		t.Fatalf("duplicate batch error = %v, want ErrBatchExists", err)
	}
	if _, err := book.Commit("table-a", "missing", "batch-2", 1); !errors.Is(err, impl.ErrItemNotFound) {
		t.Fatalf("unknown item error = %v, want ErrItemNotFound", err)
	}
	if _, err := book.Commit("table-a", "sword", "batch-2", 0); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero rolls error = %v, want ErrInvalidArgument", err)
	}
	if _, err := book.Commit("table-a", "sword", "batch-2", 11); !errors.Is(err, impl.ErrRollsRange) {
		t.Fatalf("too many rolls error = %v, want ErrRollsRange", err)
	}
	if _, err := book.Commit("table-a", "relic", "batch-2", 5); !errors.Is(err, impl.ErrQuotaExhausted) {
		t.Fatalf("over quota error = %v, want ErrQuotaExhausted", err)
	}
	if got := book.Consumed("table-a"); got != 6 {
		t.Fatalf("Consumed() after rejections = %d, want 6", got)
	}
	if stats := book.Stats(); stats.Committed != 1 || stats.Rejected == 0 {
		t.Fatalf("stats = %+v, want one settlement and recorded rejections", stats)
	}
}

func TestRetireRejectsBusyTableAndBlocksFurtherWork(t *testing.T) {
	book := newTestBook()
	openTable(t, book, "table-a", 1, 100)
	attachItem(t, book, "table-a", "sword", 2)
	settleBatch(t, book, "table-a", "sword", "batch-1", 2)
	if err := book.Retire("table-a"); !errors.Is(err, impl.ErrTableBusy) {
		t.Fatalf("retire with an open batch error = %v, want ErrTableBusy", err)
	}
	if err := book.Rollback("table-a", "batch-1"); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if err := book.Retire("table-a"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if !book.Retired("table-a") {
		t.Fatalf("Retired() = false, want true")
	}
	if view, ok := book.Table("table-a"); !ok || !view.Retired {
		t.Fatalf("Table() = %+v/%v, want a retired table", view, ok)
	}
	if _, err := book.Commit("table-a", "sword", "batch-2", 1); !errors.Is(err, impl.ErrTableRetired) {
		t.Fatalf("commit after retire error = %v, want ErrTableRetired", err)
	}
	if _, err := book.Attach("table-a", "shield", 2); !errors.Is(err, impl.ErrTableRetired) {
		t.Fatalf("attach after retire error = %v, want ErrTableRetired", err)
	}
	if err := book.Retire("table-a"); !errors.Is(err, impl.ErrTableRetired) {
		t.Fatalf("second retire error = %v, want ErrTableRetired", err)
	}
}

func TestRetireWritesTombstone(t *testing.T) {
	book := newTestBook()
	openTable(t, book, "table-a", 1, 100)
	attachItem(t, book, "table-a", "sword", 3)
	attachItem(t, book, "table-a", "shield", 2)
	settleBatch(t, book, "table-a", "sword", "batch-1", 2)
	if err := book.Rollback("table-a", "batch-1"); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if err := book.Retire("table-a"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	tombstone, ok := book.Tombstone("table-a")
	if !ok || tombstone.ID != "table-a" || tombstone.Generation != 1 || tombstone.Items != 2 || tombstone.Batches != 1 || tombstone.Consumed != 0 {
		t.Fatalf("Tombstone() = %+v/%v, want items and one settled batch in the tombstone", tombstone, ok)
	}
	if tombstones := book.Tombstones(); len(tombstones) != 1 || tombstones[0] != "table-a" {
		t.Fatalf("Tombstones() = %+v, want [table-a]", tombstones)
	}
	if stats := book.Stats(); stats.Retired != 1 || stats.Tombstones != 1 {
		t.Fatalf("stats = %+v, want one retired table", stats)
	}
}

// Quotas.

func TestTableQuotaRejectsExtraTable(t *testing.T) {
	limits := testLootLimits()
	limits.MaxTables = 2
	book := impl.NewLootTableBook(limits)
	openTable(t, book, "table-a", 1, 50)
	openTable(t, book, "table-b", 1, 50)
	if _, err := book.Open("table-c", 1, 50); !errors.Is(err, impl.ErrTableCap) {
		t.Fatalf("table over capacity error = %v, want ErrTableCap", err)
	}
	if got := len(book.TableIDs()); got != 2 {
		t.Fatalf("len(TableIDs()) = %d, want 2", got)
	}
}

func TestItemAndBatchQuotaRejectsExtra(t *testing.T) {
	limits := testLootLimits()
	limits.MaxItemsPerTable = 2
	limits.MaxOpenBatchesPerTable = 2
	book := impl.NewLootTableBook(limits)
	openTable(t, book, "table-a", 1, 100)
	attachItem(t, book, "table-a", "sword", 1)
	attachItem(t, book, "table-a", "shield", 1)
	if _, err := book.Attach("table-a", "relic", 1); !errors.Is(err, impl.ErrItemCap) {
		t.Fatalf("item over capacity error = %v, want ErrItemCap", err)
	}
	settleBatch(t, book, "table-a", "sword", "batch-1", 1)
	settleBatch(t, book, "table-a", "shield", "batch-2", 1)
	if _, err := book.Commit("table-a", "sword", "batch-3", 1); !errors.Is(err, impl.ErrBatchCap) {
		t.Fatalf("batch over capacity error = %v, want ErrBatchCap", err)
	}
	if batches := book.Batches("table-a"); len(batches) != 2 {
		t.Fatalf("Batches() = %+v, want two open batches", batches)
	}
}

// Export and load.

func TestExportLoadRoundTripRestoresBook(t *testing.T) {
	book := newTestBook()
	openTable(t, book, "table-a", 1, 100)
	attachItem(t, book, "table-a", "sword", 3)
	attachItem(t, book, "table-a", "shield", 2)
	settleBatch(t, book, "table-a", "sword", "batch-1", 4)
	openTable(t, book, "table-c", 1, 50)
	attachItem(t, book, "table-c", "potion", 1)
	settleBatch(t, book, "table-c", "potion", "batch-9", 3)
	if err := book.Rollback("table-c", "batch-9"); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if err := book.Retire("table-c"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	snapshot, err := book.ExportLedger()
	if err != nil {
		t.Fatalf("ExportLedger failed: %v", err)
	}
	if got := book.CachedBytes(); got <= 0 {
		t.Fatalf("CachedBytes() = %d, want a positive byte count", got)
	}
	restored := impl.NewLootTableBook(testLootLimits())
	if err := restored.LoadLedger(snapshot); err != nil {
		t.Fatalf("LoadLedger failed: %v", err)
	}
	if got := restored.Limits(); got != testLootLimits() {
		t.Fatalf("restored Limits() = %+v, want %+v", got, testLootLimits())
	}
	if got := restored.Generation("table-a"); got != 1 {
		t.Fatalf("restored Generation() = %d, want 1", got)
	}
	if got := restored.Remaining("table-a"); got != 88 {
		t.Fatalf("restored Remaining() = %d, want 88", got)
	}
	if got := restored.Consumed("table-a"); got != 12 {
		t.Fatalf("restored Consumed() = %d, want 12", got)
	}
	if got := restored.ItemWeight("table-a", "sword"); got != 3 {
		t.Fatalf("restored ItemWeight() = %d, want 3", got)
	}
	if batch, ok := restored.Batch("table-a", "batch-1"); !ok || batch.Cost != 12 {
		t.Fatalf("restored Batch() = %+v/%v, want the twelve-point batch", batch, ok)
	}
	if tombstones := restored.Tombstones(); len(tombstones) != 1 || tombstones[0] != "table-c" {
		t.Fatalf("restored Tombstones() = %+v, want [table-c]", tombstones)
	}
	if stats := restored.Stats(); stats.Committed != 1 || stats.Tombstones != 1 || stats.Consumed != 12 {
		t.Fatalf("restored stats = %+v, want one batch and one tombstone", stats)
	}
	settleBatch(t, restored, "table-a", "sword", "batch-2", 1)
	if got := restored.Consumed("table-a"); got != 15 {
		t.Fatalf("Consumed() after restore and commit = %d, want 15", got)
	}
}

func TestLoadLedgerRejectsMalformedAndKeepsState(t *testing.T) {
	book := newTestBook()
	openTable(t, book, "table-a", 1, 100)
	attachItem(t, book, "table-a", "sword", 3)
	settleBatch(t, book, "table-a", "sword", "batch-1", 1)
	if err := book.LoadLedger(impl.LedgerSnapshot{}); !errors.Is(err, impl.ErrBadSnapshot) {
		t.Fatalf("empty snapshot error = %v, want ErrBadSnapshot", err)
	}
	if got := book.Generation("table-a"); got != 1 {
		t.Fatalf("Generation() after rejected load = %d, want 1", got)
	}
	if got := book.Remaining("table-a"); got != 97 {
		t.Fatalf("Remaining() after rejected load = %d, want 97", got)
	}
	if _, ok := book.Batch("table-a", "batch-1"); !ok {
		t.Fatalf("Batch() missing after rejected load")
	}
	if items := book.Items("table-a"); len(items) != 1 {
		t.Fatalf("Items() after rejected load = %+v, want one item", items)
	}
}

// Concurrency.

func TestConcurrentCommitDifferentBatches(t *testing.T) {
	limits := testLootLimits()
	limits.MaxTables = 1
	limits.MaxOpenBatchesPerTable = 16
	book := impl.NewLootTableBook(limits)
	openTable(t, book, "table-a", 1, 1000)
	attachItem(t, book, "table-a", "sword", 1)
	const workers = 8
	var wg sync.WaitGroup
	errs := make([]error, workers)
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func(i int) {
			defer wg.Done()
			_, errs[i] = book.Commit("table-a", "sword", batchName(i), 1)
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("batch %d failed: %v", i, err)
		}
	}
	if got := book.Consumed("table-a"); got != workers {
		t.Fatalf("Consumed() = %d, want %d", got, workers)
	}
	if got := len(book.Batches("table-a")); got != workers {
		t.Fatalf("len(Batches()) = %d, want %d", got, workers)
	}
	for i := 0; i < workers; i++ {
		if _, ok := book.Batch("table-a", batchName(i)); !ok {
			t.Fatalf("batch %d missing from the book", i)
		}
	}
	if stats := book.Stats(); stats.Committed != workers || stats.Consumed != workers {
		t.Fatalf("stats = %+v, want %d settlements", stats, workers)
	}
}

func batchName(i int) string {
	return "batch-" + string(rune('a'+i))
}
