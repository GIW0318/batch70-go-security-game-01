package task

import (
	"errors"
	"sync"
	"testing"

	impl "gsb/batch70-go-game-save-slot-index"
)

func testLimits() impl.SlotLimits {
	return impl.SlotLimits{
		MaxSlots:           8,
		MaxMetadataPerSlot: 4,
		MaxBytesPerSlot:    1000,
		MaxSaveSize:        256,
		MaxTombstones:      8,
	}
}

func newTestIndex() *impl.SaveSlotIndex {
	return impl.NewSaveSlotIndex(testLimits())
}

func openSlot(t *testing.T, index *impl.SaveSlotIndex, id string, generation uint64, capacity int) impl.SlotView {
	t.Helper()
	view, err := index.Open(id, generation, capacity)
	if err != nil {
		t.Fatalf("Open(%q, %d, %d) failed: %v", id, generation, capacity, err)
	}
	return view
}

func attachMetadata(t *testing.T, index *impl.SaveSlotIndex, id, key, value string) impl.MetadataView {
	t.Helper()
	entry, err := index.Attach(id, key, value)
	if err != nil {
		t.Fatalf("Attach(%q, %q, %q) failed: %v", id, key, value, err)
	}
	return entry
}

func commitSave(t *testing.T, index *impl.SaveSlotIndex, id string, generation uint64, bytes int, checksum string) impl.SaveView {
	t.Helper()
	save, err := index.Commit(id, generation, bytes, checksum)
	if err != nil {
		t.Fatalf("Commit(%q, %d, %d, %q) failed: %v", id, generation, bytes, checksum, err)
	}
	return save
}

// Construction and limits.

func TestNewIndexStartsEmptyAndRegistersSlot(t *testing.T) {
	index := newTestIndex()
	if got := len(index.SlotIDs()); got != 0 {
		t.Fatalf("len(SlotIDs()) = %d, want 0", got)
	}
	if got := index.Limits(); got != testLimits() {
		t.Fatalf("Limits() = %+v, want %+v", got, testLimits())
	}
	view := openSlot(t, index, "slot-a", 1, 120)
	if view.ID != "slot-a" || view.Generation != 1 || view.Capacity != 120 || view.Used != 0 || view.Metadata != 0 || view.Retired {
		t.Fatalf("slot view = %+v, want generation 1 with a capacity of 120", view)
	}
	if got := index.Remaining("slot-a"); got != 120 {
		t.Fatalf("Remaining() = %d, want 120", got)
	}
	if stats := index.Stats(); stats.Slots != 1 || stats.Metadata != 0 || stats.Saves != 0 {
		t.Fatalf("stats = %+v, want one slot without saves", stats)
	}
}

func TestApplyLimitsReplacesAndReportsLimits(t *testing.T) {
	index := newTestIndex()
	limits := impl.SlotLimits{
		MaxSlots:           3,
		MaxMetadataPerSlot: 2,
		MaxBytesPerSlot:    50,
		MaxSaveSize:        16,
		MaxTombstones:      2,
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
	openSlot(t, index, "slot-a", 1, 50)
	if got := index.Remaining("slot-a"); got != 50 {
		t.Fatalf("Remaining() = %d, want 50", got)
	}
}

func TestApplyLimitsRejectsInvalidAndKeepsOld(t *testing.T) {
	index := newTestIndex()
	cases := []impl.SlotLimits{
		{MaxSlots: 0, MaxMetadataPerSlot: 2, MaxBytesPerSlot: 50, MaxSaveSize: 16, MaxTombstones: 2},
		{MaxSlots: 3, MaxMetadataPerSlot: 0, MaxBytesPerSlot: 50, MaxSaveSize: 16, MaxTombstones: 2},
		{MaxSlots: 3, MaxMetadataPerSlot: 2, MaxBytesPerSlot: 0, MaxSaveSize: 16, MaxTombstones: 2},
		{MaxSlots: 3, MaxMetadataPerSlot: 2, MaxBytesPerSlot: 50, MaxSaveSize: 0, MaxTombstones: 2},
		{MaxSlots: 3, MaxMetadataPerSlot: 2, MaxBytesPerSlot: 50, MaxSaveSize: 16, MaxTombstones: 0},
	}
	for i, limits := range cases {
		if _, err := index.ApplyLimits(limits); !errors.Is(err, impl.ErrInvalidArgument) {
			t.Fatalf("case %d: ApplyLimits error = %v, want ErrInvalidArgument", i, err)
		}
	}
	if got := index.Limits(); got != testLimits() {
		t.Fatalf("Limits() = %+v, want the original bounds", got)
	}
}

// Main lifecycle.

func TestOpenRegistersSlotGeneration(t *testing.T) {
	index := newTestIndex()
	view := openSlot(t, index, "slot-a", 1, 90)
	if view.ID != "slot-a" || view.Generation != 1 || view.Capacity != 90 || view.Used != 0 || view.Metadata != 0 || view.Retired {
		t.Fatalf("slot view = %+v, want generation 1 with a capacity of 90", view)
	}
	if stored, ok := index.Slot("slot-a"); !ok || stored.Capacity != 90 || stored.Generation != 1 {
		t.Fatalf("Slot() = %+v/%v, want the registered slot", stored, ok)
	}
	if ids := index.SlotIDs(); len(ids) != 1 || ids[0] != "slot-a" {
		t.Fatalf("SlotIDs() = %+v, want [slot-a]", ids)
	}
	if stats := index.Stats(); stats.Slots != 1 || stats.Retired != 0 || stats.Bytes != 0 {
		t.Fatalf("stats = %+v, want one active slot without bytes", stats)
	}
}

func TestAttachMergesMetadataEntries(t *testing.T) {
	index := newTestIndex()
	openSlot(t, index, "slot-a", 1, 120)
	first := attachMetadata(t, index, "slot-a", "chapter", "intro")
	if first.Slot != "slot-a" || first.Key != "chapter" || first.Value != "intro" || first.Generation != 1 {
		t.Fatalf("metadata = %+v, want chapter=intro of generation 1", first)
	}
	merged := attachMetadata(t, index, "slot-a", "chapter", "prologue")
	if merged.Value != "prologue" || merged.Generation != 1 {
		t.Fatalf("merged metadata = %+v, want chapter=prologue", merged)
	}
	if entries := index.Metadata("slot-a"); len(entries) != 1 || entries[0].Value != "prologue" {
		t.Fatalf("Metadata() = %+v, want one merged entry", entries)
	}
	if value, ok := index.MetadataValue("slot-a", "chapter"); !ok || value != "prologue" {
		t.Fatalf("MetadataValue() = %q/%v, want prologue", value, ok)
	}
	if stats := index.Stats(); stats.Metadata != 1 {
		t.Fatalf("stats = %+v, want one metadata entry", stats)
	}
	if found := index.Lookup("chapter", "intro"); len(found) != 0 {
		t.Fatalf("Lookup(chapter, intro) = %+v, want the stale value to be gone", found)
	}
}

func TestCommitStoresSaveAndConsumesCapacity(t *testing.T) {
	index := newTestIndex()
	openSlot(t, index, "slot-a", 1, 100)
	attachMetadata(t, index, "slot-a", "chapter", "intro")
	save := commitSave(t, index, "slot-a", 1, 40, "sum-a")
	if save.Slot != "slot-a" || save.Generation != 1 || save.Bytes != 40 || save.Checksum != "sum-a" {
		t.Fatalf("save = %+v, want a forty byte save of generation 1", save)
	}
	if got := index.Remaining("slot-a"); got != 60 {
		t.Fatalf("Remaining() = %d, want 60", got)
	}
	if stored, ok := index.Save("slot-a"); !ok || stored.Bytes != 40 || stored.Checksum != "sum-a" {
		t.Fatalf("Save() = %+v/%v, want the committed save", stored, ok)
	}
	if view, ok := index.Slot("slot-a"); !ok || view.Used != 40 || view.Metadata != 1 {
		t.Fatalf("Slot() = %+v/%v, want forty used bytes and one metadata entry", view, ok)
	}
	if stats := index.Stats(); stats.Saves != 1 || stats.Bytes != 40 {
		t.Fatalf("stats = %+v, want one save holding forty bytes", stats)
	}
}

func TestRollbackReleasesSaveCapacity(t *testing.T) {
	index := newTestIndex()
	openSlot(t, index, "slot-a", 1, 100)
	commitSave(t, index, "slot-a", 1, 30, "sum-a")
	if err := index.Rollback("slot-a", 1); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if _, ok := index.Save("slot-a"); ok {
		t.Fatalf("Save() still reports the rolled back save")
	}
	if got := index.Remaining("slot-a"); got != 100 {
		t.Fatalf("Remaining() = %d, want 100", got)
	}
	if view, ok := index.Slot("slot-a"); !ok || view.Used != 0 {
		t.Fatalf("Slot() = %+v/%v, want zero used bytes", view, ok)
	}
	if stats := index.Stats(); stats.RolledBack != 1 || stats.Saves != 0 || stats.Bytes != 0 {
		t.Fatalf("stats = %+v, want one rollback and no active saves", stats)
	}
}

func TestRetireWritesTombstoneAndPrunes(t *testing.T) {
	index := newTestIndex()
	openSlot(t, index, "slot-a", 1, 80)
	attachMetadata(t, index, "slot-a", "chapter", "intro")
	commitSave(t, index, "slot-a", 1, 20, "sum-a")
	if err := index.Retire("slot-a"); !errors.Is(err, impl.ErrSlotBusy) {
		t.Fatalf("retire with a committed save error = %v, want ErrSlotBusy", err)
	}
	if err := index.Rollback("slot-a", 1); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if err := index.Retire("slot-a"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if !index.Retired("slot-a") {
		t.Fatalf("Retired() = false, want true")
	}
	if view, ok := index.Slot("slot-a"); !ok || !view.Retired || view.Used != 0 || view.Metadata != 0 {
		t.Fatalf("Slot() = %+v/%v, want a clean retired slot", view, ok)
	}
	tombstone, ok := index.Tombstone("slot-a")
	if !ok || tombstone.ID != "slot-a" || tombstone.Generation != 1 || tombstone.Bytes != 0 {
		t.Fatalf("Tombstone() = %+v/%v, want a clean tombstone of generation 1", tombstone, ok)
	}
	if found := index.Lookup("chapter", "intro"); len(found) != 0 {
		t.Fatalf("Lookup() = %+v, want retired slots removed from the index", found)
	}
	if _, err := index.Commit("slot-a", 1, 1, "sum-b"); !errors.Is(err, impl.ErrSlotRetired) {
		t.Fatalf("commit after retire error = %v, want ErrSlotRetired", err)
	}
	for _, id := range []string{"slot-b", "slot-c"} {
		openSlot(t, index, id, 1, 20)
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
	if _, ok := index.Tombstone("slot-a"); ok {
		t.Fatalf("Tombstone() still reports the pruned slot")
	}
	if got := index.PruneTombstones(0); got != 2 {
		t.Fatalf("PruneTombstones(0) = %d, want 2", got)
	}
}

func TestLookupUsesMetadataIndex(t *testing.T) {
	index := newTestIndex()
	openSlot(t, index, "slot-a", 1, 50)
	openSlot(t, index, "slot-b", 1, 50)
	attachMetadata(t, index, "slot-a", "chapter", "intro")
	attachMetadata(t, index, "slot-b", "chapter", "intro")
	attachMetadata(t, index, "slot-b", "chapter", "finale")
	if found := index.Lookup("chapter", "intro"); len(found) != 1 || found[0] != "slot-a" {
		t.Fatalf("Lookup(chapter, intro) = %+v, want [slot-a]", found)
	}
	if found := index.Lookup("chapter", "finale"); len(found) != 1 || found[0] != "slot-b" {
		t.Fatalf("Lookup(chapter, finale) = %+v, want [slot-b]", found)
	}
	if found := index.Lookup("chapter", "missing"); len(found) != 0 {
		t.Fatalf("Lookup(chapter, missing) = %+v, want no slot", found)
	}
}

// Rejections.

func TestOpenRejectsStaleAndDuplicateGeneration(t *testing.T) {
	index := newTestIndex()
	openSlot(t, index, "slot-a", 1, 50)
	if _, err := index.Open("slot-a", 1, 50); !errors.Is(err, impl.ErrSlotExists) {
		t.Fatalf("duplicate generation error = %v, want ErrSlotExists", err)
	}
	if _, err := index.Open("slot-a", 0, 50); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero generation error = %v, want ErrInvalidArgument", err)
	}
	next := openSlot(t, index, "slot-a", 2, 70)
	if next.Generation != 2 || next.Capacity != 70 {
		t.Fatalf("next generation = %+v, want generation 2 with a capacity of 70", next)
	}
	if _, err := index.Open("slot-a", 1, 50); !errors.Is(err, impl.ErrStaleGeneration) {
		t.Fatalf("stale generation error = %v, want ErrStaleGeneration", err)
	}
}

func TestCommitRejectsDuplicateAndOversizeSave(t *testing.T) {
	index := newTestIndex()
	openSlot(t, index, "slot-a", 1, 100)
	commitSave(t, index, "slot-a", 1, 10, "sum-a")
	if _, err := index.Commit("slot-a", 1, 10, "sum-a"); !errors.Is(err, impl.ErrSaveExists) {
		t.Fatalf("duplicate save error = %v, want ErrSaveExists", err)
	}
	if _, err := index.Commit("slot-a", 2, 10, "sum-b"); !errors.Is(err, impl.ErrStaleGeneration) {
		t.Fatalf("stale generation error = %v, want ErrStaleGeneration", err)
	}
	if _, err := index.Commit("slot-a", 1, 300, "sum-c"); !errors.Is(err, impl.ErrSaveTooLarge) {
		t.Fatalf("oversize save error = %v, want ErrSaveTooLarge", err)
	}
	if _, err := index.Commit("slot-a", 1, 200, "sum-d"); !errors.Is(err, impl.ErrQuotaExhausted) {
		t.Fatalf("over quota error = %v, want ErrQuotaExhausted", err)
	}
	if got := index.Remaining("slot-a"); got != 90 {
		t.Fatalf("Remaining() after rejections = %d, want 90", got)
	}
}

// Quotas.

func TestSlotQuotaRejectsExtraSlot(t *testing.T) {
	limits := testLimits()
	limits.MaxSlots = 2
	index := impl.NewSaveSlotIndex(limits)
	openSlot(t, index, "slot-a", 1, 20)
	openSlot(t, index, "slot-b", 1, 20)
	if _, err := index.Open("slot-c", 1, 20); !errors.Is(err, impl.ErrSlotCap) {
		t.Fatalf("slot over capacity error = %v, want ErrSlotCap", err)
	}
	if got := len(index.SlotIDs()); got != 2 {
		t.Fatalf("len(SlotIDs()) = %d, want 2", got)
	}
	if err := index.Retire("slot-a"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	openSlot(t, index, "slot-d", 1, 20)
	if got := len(index.SlotIDs()); got != 2 {
		t.Fatalf("len(SlotIDs()) = %d, want 2 active slots after a retirement", got)
	}
}

func TestMetadataQuotaRejectsExtraEntry(t *testing.T) {
	limits := testLimits()
	limits.MaxMetadataPerSlot = 2
	index := impl.NewSaveSlotIndex(limits)
	openSlot(t, index, "slot-a", 1, 50)
	attachMetadata(t, index, "slot-a", "chapter", "intro")
	attachMetadata(t, index, "slot-a", "difficulty", "hard")
	if _, err := index.Attach("slot-a", "region", "north"); !errors.Is(err, impl.ErrMetadataCap) {
		t.Fatalf("metadata over capacity error = %v, want ErrMetadataCap", err)
	}
	attachMetadata(t, index, "slot-a", "chapter", "finale")
	if entries := index.Metadata("slot-a"); len(entries) != 2 {
		t.Fatalf("Metadata() = %+v, want two entries after a merge", entries)
	}
	if value, ok := index.MetadataValue("slot-a", "chapter"); !ok || value != "finale" {
		t.Fatalf("MetadataValue(chapter) = %q/%v, want finale", value, ok)
	}
}

// Export and load.

func TestExportLoadRoundTripRestoresIndex(t *testing.T) {
	index := newTestIndex()
	openSlot(t, index, "slot-a", 1, 90)
	attachMetadata(t, index, "slot-a", "chapter", "intro")
	commitSave(t, index, "slot-a", 1, 25, "sum-a")
	openSlot(t, index, "slot-b", 1, 40)
	attachMetadata(t, index, "slot-b", "chapter", "finale")
	if err := index.Retire("slot-b"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	snapshot, err := index.ExportIndex()
	if err != nil {
		t.Fatalf("ExportIndex failed: %v", err)
	}
	if got := index.EncodedSize(); got <= 0 {
		t.Fatalf("EncodedSize() = %d, want a positive byte count", got)
	}
	if got := index.CachedBytes(); got <= 0 {
		t.Fatalf("CachedBytes() = %d, want a positive byte count", got)
	}
	restored := impl.NewSaveSlotIndex(testLimits())
	if err := restored.LoadIndex(snapshot); err != nil {
		t.Fatalf("LoadIndex failed: %v", err)
	}
	if got := restored.Limits(); got != testLimits() {
		t.Fatalf("restored Limits() = %+v, want %+v", got, testLimits())
	}
	if view, ok := restored.Slot("slot-a"); !ok || view.Generation != 1 || view.Used != 25 {
		t.Fatalf("restored Slot() = %+v/%v, want generation 1 with twenty-five used bytes", view, ok)
	}
	if save, ok := restored.Save("slot-a"); !ok || save.Bytes != 25 || save.Checksum != "sum-a" {
		t.Fatalf("restored Save() = %+v/%v, want the twenty-five byte save", save, ok)
	}
	if value, ok := restored.MetadataValue("slot-a", "chapter"); !ok || value != "intro" {
		t.Fatalf("restored MetadataValue() = %q/%v, want intro", value, ok)
	}
	if tombstones := restored.Tombstones(); len(tombstones) != 1 || tombstones[0] != "slot-b" {
		t.Fatalf("restored Tombstones() = %+v, want [slot-b]", tombstones)
	}
	if stats := restored.Stats(); stats.Slots != 1 || stats.Bytes != 25 || stats.Tombstones != 1 {
		t.Fatalf("restored stats = %+v, want one active slot, twenty-five bytes and one tombstone", stats)
	}
	commitSave(t, restored, "slot-a", 1, 15, "sum-b")
	if got := restored.Remaining("slot-a"); got != 50 {
		t.Fatalf("Remaining() after restore and commit = %d, want 50", got)
	}
}

func TestLoadIndexRejectsMalformedAndKeepsState(t *testing.T) {
	index := newTestIndex()
	openSlot(t, index, "slot-a", 1, 60)
	attachMetadata(t, index, "slot-a", "chapter", "intro")
	commitSave(t, index, "slot-a", 1, 12, "sum-a")
	if err := index.LoadIndex(impl.IndexSnapshot{}); !errors.Is(err, impl.ErrBadSnapshot) {
		t.Fatalf("empty snapshot error = %v, want ErrBadSnapshot", err)
	}
	if got := index.Remaining("slot-a"); got != 48 {
		t.Fatalf("Remaining() after rejected load = %d, want 48", got)
	}
	if _, ok := index.Save("slot-a"); !ok {
		t.Fatalf("Save() missing after rejected load")
	}
	if value, ok := index.MetadataValue("slot-a", "chapter"); !ok || value != "intro" {
		t.Fatalf("MetadataValue() after rejected load = %q/%v, want intro", value, ok)
	}
	if got := len(index.SlotIDs()); got != 1 {
		t.Fatalf("len(SlotIDs()) after rejected load = %d, want 1", got)
	}
}

// Concurrency.

func TestConcurrentCommitDifferentSlots(t *testing.T) {
	index := newTestIndex()
	const workers = 8
	for i := 0; i < workers; i++ {
		openSlot(t, index, slotID(i), 1, 100)
	}
	var wg sync.WaitGroup
	errs := make([]error, workers)
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func(i int) {
			defer wg.Done()
			_, errs[i] = index.Commit(slotID(i), 1, 10, "sum")
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("slot %d commit failed: %v", i, err)
		}
	}
	for i := 0; i < workers; i++ {
		if view, ok := index.Slot(slotID(i)); !ok || view.Used != 10 {
			t.Fatalf("Slot(%q) = %+v/%v, want ten used bytes", slotID(i), view, ok)
		}
	}
	if stats := index.Stats(); stats.Saves != workers || stats.Bytes != workers*10 {
		t.Fatalf("stats = %+v, want %d saves holding %d bytes", stats, workers, workers*10)
	}
}

func slotID(i int) string {
	return "slot-" + string(rune('a'+i))
}
