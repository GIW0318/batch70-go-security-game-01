package task

import (
	"errors"
	"sync"
	"testing"

	impl "gsb/batch70-go-game-codex-entry-index"
)

func testLimits() impl.CodexLimits {
	return impl.CodexLimits{
		MaxEntries:        8,
		MaxFacetsPerEntry: 4,
		MaxWeightPerEntry: 1000,
		MaxRecordWeight:   256,
		MaxTombstones:     8,
	}
}

func newTestIndex() *impl.CodexEntryIndex {
	return impl.NewCodexEntryIndex(testLimits())
}

func openEntry(t *testing.T, index *impl.CodexEntryIndex, id string, generation uint64, category string, capacity int) impl.EntryView {
	t.Helper()
	view, err := index.Open(id, generation, category, capacity)
	if err != nil {
		t.Fatalf("Open(%q, %d, %q, %d) failed: %v", id, generation, category, capacity, err)
	}
	return view
}

func attachFacet(t *testing.T, index *impl.CodexEntryIndex, id, facet, value string) impl.FacetView {
	t.Helper()
	view, err := index.Attach(id, facet, value)
	if err != nil {
		t.Fatalf("Attach(%q, %q, %q) failed: %v", id, facet, value, err)
	}
	return view
}

func commitRecord(t *testing.T, index *impl.CodexEntryIndex, id string, generation uint64, weight int, digest string) impl.RecordView {
	t.Helper()
	record, err := index.Commit(id, generation, weight, digest)
	if err != nil {
		t.Fatalf("Commit(%q, %d, %d, %q) failed: %v", id, generation, weight, digest, err)
	}
	return record
}

// Construction and limits.

func TestNewIndexStartsEmptyAndOpensEntry(t *testing.T) {
	index := newTestIndex()
	if got := len(index.EntryIDs()); got != 0 {
		t.Fatalf("len(EntryIDs()) = %d, want 0", got)
	}
	if got := index.Limits(); got != testLimits() {
		t.Fatalf("Limits() = %+v, want %+v", got, testLimits())
	}
	view := openEntry(t, index, "entry-a", 1, "beast", 120)
	if view.ID != "entry-a" || view.Generation != 1 || view.Category != "beast" ||
		view.Capacity != 120 || view.Facets != 0 || view.Weight != 0 || view.Retired {
		t.Fatalf("entry view = %+v, want generation 1 of category beast with a capacity of 120", view)
	}
	if got := index.Remaining("entry-a"); got != 120 {
		t.Fatalf("Remaining() = %d, want 120", got)
	}
	if stats := index.Stats(); stats.Entries != 1 || stats.Facets != 0 || stats.Records != 0 {
		t.Fatalf("stats = %+v, want one entry without records", stats)
	}
}

func TestApplyLimitsReplacesAndReportsLimits(t *testing.T) {
	index := newTestIndex()
	limits := impl.CodexLimits{
		MaxEntries:        3,
		MaxFacetsPerEntry: 2,
		MaxWeightPerEntry: 50,
		MaxRecordWeight:   16,
		MaxTombstones:     2,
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
	openEntry(t, index, "entry-a", 1, "beast", 50)
	if got := index.Remaining("entry-a"); got != 50 {
		t.Fatalf("Remaining() = %d, want 50", got)
	}
}

func TestApplyLimitsRejectsInvalidAndKeepsOld(t *testing.T) {
	index := newTestIndex()
	cases := []impl.CodexLimits{
		{MaxEntries: 0, MaxFacetsPerEntry: 2, MaxWeightPerEntry: 50, MaxRecordWeight: 16, MaxTombstones: 2},
		{MaxEntries: 3, MaxFacetsPerEntry: 0, MaxWeightPerEntry: 50, MaxRecordWeight: 16, MaxTombstones: 2},
		{MaxEntries: 3, MaxFacetsPerEntry: 2, MaxWeightPerEntry: 0, MaxRecordWeight: 16, MaxTombstones: 2},
		{MaxEntries: 3, MaxFacetsPerEntry: 2, MaxWeightPerEntry: 50, MaxRecordWeight: 0, MaxTombstones: 2},
		{MaxEntries: 3, MaxFacetsPerEntry: 2, MaxWeightPerEntry: 50, MaxRecordWeight: 16, MaxTombstones: 0},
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

func TestOpenRegistersEntryGeneration(t *testing.T) {
	index := newTestIndex()
	view := openEntry(t, index, "entry-a", 1, "beast", 90)
	if view.ID != "entry-a" || view.Generation != 1 || view.Category != "beast" || view.Capacity != 90 {
		t.Fatalf("entry view = %+v, want generation 1 of category beast with a capacity of 90", view)
	}
	if stored, ok := index.Entry("entry-a"); !ok || stored.Capacity != 90 || stored.Generation != 1 {
		t.Fatalf("Entry() = %+v/%v, want the registered entry", stored, ok)
	}
	if ids := index.EntryIDs(); len(ids) != 1 || ids[0] != "entry-a" {
		t.Fatalf("EntryIDs() = %+v, want [entry-a]", ids)
	}
	if got := index.Generation("entry-a"); got != 1 {
		t.Fatalf("Generation() = %d, want 1", got)
	}
	if stats := index.Stats(); stats.Entries != 1 || stats.Retired != 0 || stats.Weight != 0 {
		t.Fatalf("stats = %+v, want one active entry without weight", stats)
	}
}

func TestAttachMergesFacetsAndReindexes(t *testing.T) {
	index := newTestIndex()
	openEntry(t, index, "entry-a", 1, "beast", 120)
	first := attachFacet(t, index, "entry-a", "habitat", "forest")
	if first.Entry != "entry-a" || first.Facet != "habitat" || first.Value != "forest" || first.Generation != 1 {
		t.Fatalf("facet = %+v, want habitat=forest of generation 1", first)
	}
	merged := attachFacet(t, index, "entry-a", "habitat", "cavern")
	if merged.Value != "cavern" || merged.Generation != 1 {
		t.Fatalf("merged facet = %+v, want habitat=cavern", merged)
	}
	if facets := index.Facets("entry-a"); len(facets) != 1 || facets[0].Value != "cavern" {
		t.Fatalf("Facets() = %+v, want one merged facet", facets)
	}
	if value, ok := index.FacetValue("entry-a", "habitat"); !ok || value != "cavern" {
		t.Fatalf("FacetValue() = %q/%v, want cavern", value, ok)
	}
	if found := index.Lookup("habitat", "forest"); len(found) != 0 {
		t.Fatalf("Lookup(habitat, forest) = %+v, want the stale value to be gone", found)
	}
	if stats := index.Stats(); stats.Facets != 1 {
		t.Fatalf("stats = %+v, want one facet", stats)
	}
}

func TestCommitStoresRecordAndConsumesWeight(t *testing.T) {
	index := newTestIndex()
	openEntry(t, index, "entry-a", 1, "beast", 100)
	attachFacet(t, index, "entry-a", "habitat", "forest")
	record := commitRecord(t, index, "entry-a", 1, 40, "digest-a")
	if record.Entry != "entry-a" || record.Generation != 1 || record.Weight != 40 || record.Digest != "digest-a" {
		t.Fatalf("record = %+v, want a forty weight record of generation 1", record)
	}
	if got := index.Remaining("entry-a"); got != 60 {
		t.Fatalf("Remaining() = %d, want 60", got)
	}
	if view, ok := index.Entry("entry-a"); !ok || view.Weight != 40 || view.Facets != 1 {
		t.Fatalf("Entry() = %+v/%v, want forty used weight and one facet", view, ok)
	}
	if stats := index.Stats(); stats.Records != 1 || stats.Weight != 40 {
		t.Fatalf("stats = %+v, want one record holding forty weight", stats)
	}
}

func TestRollbackReleasesWeight(t *testing.T) {
	index := newTestIndex()
	openEntry(t, index, "entry-a", 1, "beast", 100)
	commitRecord(t, index, "entry-a", 1, 30, "digest-a")
	if err := index.Rollback("entry-a", 1); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if got := index.Remaining("entry-a"); got != 100 {
		t.Fatalf("Remaining() = %d, want 100", got)
	}
	if view, ok := index.Entry("entry-a"); !ok || view.Weight != 0 {
		t.Fatalf("Entry() = %+v/%v, want zero used weight", view, ok)
	}
	if stats := index.Stats(); stats.RolledBack != 1 || stats.Records != 0 || stats.Weight != 0 {
		t.Fatalf("stats = %+v, want one rollback and no active records", stats)
	}
}

func TestRetireWritesTombstoneAndPrunes(t *testing.T) {
	index := newTestIndex()
	openEntry(t, index, "entry-a", 1, "beast", 80)
	attachFacet(t, index, "entry-a", "habitat", "forest")
	commitRecord(t, index, "entry-a", 1, 20, "digest-a")
	if err := index.Retire("entry-a"); !errors.Is(err, impl.ErrEntryBusy) {
		t.Fatalf("retire with a committed record error = %v, want ErrEntryBusy", err)
	}
	if err := index.Rollback("entry-a", 1); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if err := index.Retire("entry-a"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if !index.Retired("entry-a") {
		t.Fatalf("Retired() = false, want true")
	}
	if view, ok := index.Entry("entry-a"); !ok || !view.Retired || view.Weight != 0 || view.Facets != 0 {
		t.Fatalf("Entry() = %+v/%v, want a clean retired entry", view, ok)
	}
	tombstone, ok := index.Tombstone("entry-a")
	if !ok || tombstone.ID != "entry-a" || tombstone.Generation != 1 || tombstone.Facets != 1 || tombstone.Weight != 0 {
		t.Fatalf("Tombstone() = %+v/%v, want a tombstone of generation 1 with one facet", tombstone, ok)
	}
	if found := index.Lookup("habitat", "forest"); len(found) != 0 {
		t.Fatalf("Lookup() = %+v, want retired entries removed from the index", found)
	}
	if _, err := index.Commit("entry-a", 1, 1, "digest-b"); !errors.Is(err, impl.ErrEntryRetired) {
		t.Fatalf("commit after retire error = %v, want ErrEntryRetired", err)
	}
	if _, err := index.Attach("entry-a", "habitat", "cave"); !errors.Is(err, impl.ErrEntryRetired) {
		t.Fatalf("attach after retire error = %v, want ErrEntryRetired", err)
	}
	for _, id := range []string{"entry-b", "entry-c"} {
		openEntry(t, index, id, 1, "item", 20)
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
	if _, ok := index.Tombstone("entry-a"); ok {
		t.Fatalf("Tombstone() still reports the pruned entry")
	}
	if got := index.PruneTombstones(0); got != 2 {
		t.Fatalf("PruneTombstones(0) = %d, want 2", got)
	}
}

func TestLookupUsesFacetIndex(t *testing.T) {
	index := newTestIndex()
	openEntry(t, index, "entry-a", 1, "beast", 50)
	openEntry(t, index, "entry-b", 1, "beast", 50)
	attachFacet(t, index, "entry-a", "habitat", "forest")
	attachFacet(t, index, "entry-b", "habitat", "forest")
	attachFacet(t, index, "entry-b", "habitat", "cavern")
	if found := index.Lookup("habitat", "forest"); len(found) != 1 || found[0] != "entry-a" {
		t.Fatalf("Lookup(habitat, forest) = %+v, want [entry-a]", found)
	}
	if found := index.Lookup("habitat", "cavern"); len(found) != 1 || found[0] != "entry-b" {
		t.Fatalf("Lookup(habitat, cavern) = %+v, want [entry-b]", found)
	}
	if found := index.Lookup("habitat", "missing"); len(found) != 0 {
		t.Fatalf("Lookup(habitat, missing) = %+v, want no entry", found)
	}
}

// Rejections.

func TestOpenRejectsDuplicateStaleAndInvalid(t *testing.T) {
	index := newTestIndex()
	if _, err := index.Open("", 1, "beast", 20); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("empty identifier error = %v, want ErrInvalidArgument", err)
	}
	if _, err := index.Open("entry-a", 0, "beast", 20); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero generation error = %v, want ErrInvalidArgument", err)
	}
	if _, err := index.Open("entry-a", 1, "", 20); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("empty category error = %v, want ErrInvalidArgument", err)
	}
	if _, err := index.Open("entry-a", 1, "beast", 0); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero capacity error = %v, want ErrInvalidArgument", err)
	}
	openEntry(t, index, "entry-a", 1, "beast", 50)
	if _, err := index.Open("entry-a", 1, "beast", 50); !errors.Is(err, impl.ErrEntryExists) {
		t.Fatalf("duplicate generation error = %v, want ErrEntryExists", err)
	}
	next := openEntry(t, index, "entry-a", 2, "beast", 70)
	if next.Generation != 2 || next.Capacity != 70 {
		t.Fatalf("next generation = %+v, want generation 2 with a capacity of 70", next)
	}
	if _, err := index.Open("entry-a", 1, "beast", 50); !errors.Is(err, impl.ErrStaleGeneration) {
		t.Fatalf("stale generation error = %v, want ErrStaleGeneration", err)
	}
	if err := index.Retire("entry-a"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if _, err := index.Open("entry-a", 3, "beast", 50); !errors.Is(err, impl.ErrEntryExists) {
		t.Fatalf("reopen retired identifier error = %v, want ErrEntryExists", err)
	}
}

func TestOpenNextGenerationClearsFacetsAndRecord(t *testing.T) {
	index := newTestIndex()
	openEntry(t, index, "entry-a", 1, "beast", 100)
	attachFacet(t, index, "entry-a", "habitat", "forest")
	commitRecord(t, index, "entry-a", 1, 40, "digest-a")
	next := openEntry(t, index, "entry-a", 2, "beast", 80)
	if next.Generation != 2 || next.Capacity != 80 || next.Facets != 0 || next.Weight != 0 {
		t.Fatalf("next generation = %+v, want a clean generation 2 with a capacity of 80", next)
	}
	if facets := index.Facets("entry-a"); len(facets) != 0 {
		t.Fatalf("Facets() = %+v, want the old generation facets to be gone", facets)
	}
	if _, ok := index.FacetValue("entry-a", "habitat"); ok {
		t.Fatalf("FacetValue() still reports the old generation facet")
	}
	if found := index.Lookup("habitat", "forest"); len(found) != 0 {
		t.Fatalf("Lookup() = %+v, want the old generation to leave the index", found)
	}
	if got := index.Remaining("entry-a"); got != 80 {
		t.Fatalf("Remaining() = %d, want 80", got)
	}
	if stats := index.Stats(); stats.Facets != 0 || stats.Records != 0 || stats.Weight != 0 {
		t.Fatalf("stats = %+v, want a clean generation", stats)
	}
	if _, err := index.Commit("entry-a", 1, 10, "digest-b"); !errors.Is(err, impl.ErrStaleGeneration) {
		t.Fatalf("commit against the superseded generation error = %v, want ErrStaleGeneration", err)
	}
}

func TestCommitRejectsDuplicateStaleAndOversize(t *testing.T) {
	index := newTestIndex()
	openEntry(t, index, "entry-a", 1, "beast", 100)
	commitRecord(t, index, "entry-a", 1, 10, "digest-a")
	if _, err := index.Commit("entry-a", 1, 10, "digest-a"); !errors.Is(err, impl.ErrRecordExists) {
		t.Fatalf("duplicate record error = %v, want ErrRecordExists", err)
	}
	if _, err := index.Commit("entry-a", 2, 10, "digest-b"); !errors.Is(err, impl.ErrStaleGeneration) {
		t.Fatalf("stale generation error = %v, want ErrStaleGeneration", err)
	}
	if _, err := index.Commit("entry-a", 1, 300, "digest-c"); !errors.Is(err, impl.ErrRecordTooLarge) {
		t.Fatalf("oversize record error = %v, want ErrRecordTooLarge", err)
	}
	if _, err := index.Commit("entry-a", 1, 200, "digest-d"); !errors.Is(err, impl.ErrWeightExhausted) {
		t.Fatalf("over quota error = %v, want ErrWeightExhausted", err)
	}
	if got := index.Remaining("entry-a"); got != 90 {
		t.Fatalf("Remaining() after rejections = %d, want 90", got)
	}
}

func TestAttachRejectsUnknownAndRetiredEntry(t *testing.T) {
	index := newTestIndex()
	if _, err := index.Attach("entry-missing", "habitat", "forest"); !errors.Is(err, impl.ErrEntryNotFound) {
		t.Fatalf("unknown entry error = %v, want ErrEntryNotFound", err)
	}
	openEntry(t, index, "entry-a", 1, "beast", 20)
	if err := index.Retire("entry-a"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if _, err := index.Attach("entry-a", "habitat", "forest"); !errors.Is(err, impl.ErrEntryRetired) {
		t.Fatalf("attach after retire error = %v, want ErrEntryRetired", err)
	}
	if _, err := index.Commit("entry-a", 1, 5, "digest-a"); !errors.Is(err, impl.ErrEntryRetired) {
		t.Fatalf("commit after retire error = %v, want ErrEntryRetired", err)
	}
	if err := index.Rollback("entry-a", 1); !errors.Is(err, impl.ErrEntryRetired) {
		t.Fatalf("rollback after retire error = %v, want ErrEntryRetired", err)
	}
}

// Quotas.

func TestEntryQuotaRejectsExtraEntry(t *testing.T) {
	limits := testLimits()
	limits.MaxEntries = 2
	index := impl.NewCodexEntryIndex(limits)
	openEntry(t, index, "entry-a", 1, "beast", 20)
	openEntry(t, index, "entry-b", 1, "beast", 20)
	if _, err := index.Open("entry-c", 1, "beast", 20); !errors.Is(err, impl.ErrEntryCap) {
		t.Fatalf("entry over capacity error = %v, want ErrEntryCap", err)
	}
	if got := len(index.EntryIDs()); got != 2 {
		t.Fatalf("len(EntryIDs()) = %d, want 2", got)
	}
	if err := index.Retire("entry-a"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	openEntry(t, index, "entry-d", 1, "beast", 20)
	if got := len(index.EntryIDs()); got != 2 {
		t.Fatalf("len(EntryIDs()) = %d, want 2 active entries after a retirement", got)
	}
}

func TestFacetQuotaRejectsExtraFacet(t *testing.T) {
	limits := testLimits()
	limits.MaxFacetsPerEntry = 2
	index := impl.NewCodexEntryIndex(limits)
	openEntry(t, index, "entry-a", 1, "beast", 50)
	attachFacet(t, index, "entry-a", "habitat", "forest")
	attachFacet(t, index, "entry-a", "rarity", "rare")
	if _, err := index.Attach("entry-a", "region", "north"); !errors.Is(err, impl.ErrFacetCap) {
		t.Fatalf("facet over capacity error = %v, want ErrFacetCap", err)
	}
	attachFacet(t, index, "entry-a", "habitat", "cavern")
	if facets := index.Facets("entry-a"); len(facets) != 2 {
		t.Fatalf("Facets() = %+v, want two facets after a merge", facets)
	}
	if value, ok := index.FacetValue("entry-a", "habitat"); !ok || value != "cavern" {
		t.Fatalf("FacetValue(habitat) = %q/%v, want cavern", value, ok)
	}
}

// Export and load.

func TestExportLoadRoundTripRestoresIndex(t *testing.T) {
	index := newTestIndex()
	openEntry(t, index, "entry-a", 1, "beast", 90)
	attachFacet(t, index, "entry-a", "habitat", "forest")
	commitRecord(t, index, "entry-a", 1, 25, "digest-a")
	openEntry(t, index, "entry-b", 1, "item", 40)
	attachFacet(t, index, "entry-b", "habitat", "cavern")
	if err := index.Retire("entry-b"); err != nil {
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
	restored := impl.NewCodexEntryIndex(testLimits())
	if err := restored.LoadLedger(snapshot); err != nil {
		t.Fatalf("LoadLedger failed: %v", err)
	}
	if got := restored.Limits(); got != testLimits() {
		t.Fatalf("restored Limits() = %+v, want %+v", got, testLimits())
	}
	if view, ok := restored.Entry("entry-a"); !ok || view.Generation != 1 || view.Weight != 25 || view.Category != "beast" {
		t.Fatalf("restored Entry() = %+v/%v, want generation 1 with twenty-five used weight", view, ok)
	}
	if value, ok := restored.FacetValue("entry-a", "habitat"); !ok || value != "forest" {
		t.Fatalf("restored FacetValue() = %q/%v, want forest", value, ok)
	}
	if tombstones := restored.Tombstones(); len(tombstones) != 1 || tombstones[0] != "entry-b" {
		t.Fatalf("restored Tombstones() = %+v, want [entry-b]", tombstones)
	}
	if stats := restored.Stats(); stats.Entries != 1 || stats.Weight != 25 || stats.Tombstones != 1 {
		t.Fatalf("restored stats = %+v, want one active entry, twenty-five weight and one tombstone", stats)
	}
	commitRecord(t, restored, "entry-a", 1, 15, "digest-b")
	if got := restored.Remaining("entry-a"); got != 50 {
		t.Fatalf("Remaining() after restore and commit = %d, want 50", got)
	}
}

func TestLoadRejectsMalformedAndKeepsState(t *testing.T) {
	index := newTestIndex()
	openEntry(t, index, "entry-a", 1, "beast", 60)
	attachFacet(t, index, "entry-a", "habitat", "forest")
	commitRecord(t, index, "entry-a", 1, 12, "digest-a")
	if err := index.LoadLedger(impl.CodexSnapshot{}); !errors.Is(err, impl.ErrBadSnapshot) {
		t.Fatalf("empty snapshot error = %v, want ErrBadSnapshot", err)
	}
	if got := index.Remaining("entry-a"); got != 48 {
		t.Fatalf("Remaining() after rejected load = %d, want 48", got)
	}
	if view, ok := index.Entry("entry-a"); !ok || view.Weight != 12 {
		t.Fatalf("Entry() after rejected load = %+v/%v, want twelve used weight", view, ok)
	}
	if value, ok := index.FacetValue("entry-a", "habitat"); !ok || value != "forest" {
		t.Fatalf("FacetValue() after rejected load = %q/%v, want forest", value, ok)
	}
	if got := len(index.EntryIDs()); got != 1 {
		t.Fatalf("len(EntryIDs()) after rejected load = %d, want 1", got)
	}
}

// Concurrency.

func TestConcurrentCommitDifferentEntries(t *testing.T) {
	index := newTestIndex()
	const workers = 8
	for i := 0; i < workers; i++ {
		openEntry(t, index, entryID(i), 1, "beast", 100)
	}
	var wg sync.WaitGroup
	errs := make([]error, workers)
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func(i int) {
			defer wg.Done()
			_, errs[i] = index.Commit(entryID(i), 1, 10, "digest")
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("entry %d commit failed: %v", i, err)
		}
	}
	for i := 0; i < workers; i++ {
		if view, ok := index.Entry(entryID(i)); !ok || view.Weight != 10 {
			t.Fatalf("Entry(%q) = %+v/%v, want ten used weight", entryID(i), view, ok)
		}
	}
	if stats := index.Stats(); stats.Records != workers || stats.Weight != workers*10 {
		t.Fatalf("stats = %+v, want %d records holding %d weight", stats, workers, workers*10)
	}
}

func entryID(i int) string {
	return "entry-" + string(rune('a'+i))
}
