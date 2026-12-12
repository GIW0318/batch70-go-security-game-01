package task

import (
	"errors"
	"fmt"
	"sync"
	"testing"

	impl "gsb/batch70-go-game-material-variant-index"
)

// Generation and tombstone.

func TestRetireWritesTombstonesAndCompacts(t *testing.T) {
	limits := testVariantLimits()
	limits.MaxTombstones = 2
	index := impl.NewMaterialVariantIndex(limits)
	openMaterial(t, index, "metal", 1)
	attachVariant(t, index, "metal", "rust", map[string]string{"rough": "0.5"})
	commitVariant(t, index, "metal", "rust")
	attachVariant(t, index, "metal", "brass", map[string]string{"tint": "red"})
	commitVariant(t, index, "metal", "brass")
	attachVariant(t, index, "metal", "steel", map[string]string{"rough": "0.9"})
	if err := index.Retire("metal"); !errors.Is(err, impl.ErrStagedBusy) {
		t.Fatalf("retire with staged variants error = %v, want ErrStagedBusy", err)
	}
	if err := index.Rollback("metal", "steel"); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if err := index.Retire("metal"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if !index.Retired("metal") {
		t.Fatalf("Retired() = false, want true")
	}
	if view, ok := index.Material("metal"); !ok || !view.Retired || view.Variants != 0 {
		t.Fatalf("Material() = %+v/%v, want a retired material without variants", view, ok)
	}
	if _, ok := index.Variant("metal", "rust"); ok {
		t.Fatalf("Variant() still reports a variant of the retired material")
	}
	if got := index.Variants("metal"); len(got) != 0 {
		t.Fatalf("Variants() = %+v, want no variant after retirement", got)
	}
	if got := index.Tombstones(); len(got) != 2 || got[0] != "rust" || got[1] != "brass" {
		t.Fatalf("Tombstones() = %+v, want [rust brass]", got)
	}
	if tombstone, ok := index.Tombstone("rust"); !ok || tombstone.Material != "metal" || tombstone.Generation != 2 || tombstone.Params != 1 {
		t.Fatalf("Tombstone(rust) = %+v/%v, want generation 2 with one parameter", tombstone, ok)
	}
	if _, err := index.Attach("metal", "steel", map[string]string{"rough": "0.9"}); !errors.Is(err, impl.ErrMaterialRetired) {
		t.Fatalf("attach after retire error = %v, want ErrMaterialRetired", err)
	}
	if _, err := index.Open("metal", 4); !errors.Is(err, impl.ErrMaterialRetired) {
		t.Fatalf("open after retire error = %v, want ErrMaterialRetired", err)
	}
	openMaterial(t, index, "alloy", 1)
	attachVariant(t, index, "alloy", "chrome", map[string]string{"tint": "blue"})
	commitVariant(t, index, "alloy", "chrome")
	if err := index.Retire("alloy"); !errors.Is(err, impl.ErrTombstoneCap) {
		t.Fatalf("retire over the tombstone bound error = %v, want ErrTombstoneCap", err)
	}
	if index.Retired("alloy") {
		t.Fatalf("Retired(alloy) = true after a rejected retirement")
	}
	if _, ok := index.Variant("alloy", "chrome"); !ok {
		t.Fatalf("Variant() missing after a rejected retirement")
	}
	if got := index.CompactTombstones(1); got != 1 {
		t.Fatalf("CompactTombstones(1) = %d, want 1", got)
	}
	if got := index.Tombstones(); len(got) != 1 || got[0] != "brass" {
		t.Fatalf("Tombstones() after compaction = %+v, want [brass]", got)
	}
	if _, ok := index.Tombstone("rust"); ok {
		t.Fatalf("Tombstone() still reports the compacted rust record")
	}
	if err := index.Retire("alloy"); err != nil {
		t.Fatalf("Retire after compaction failed: %v", err)
	}
	if got := len(index.Tombstones()); got != 2 {
		t.Fatalf("len(Tombstones()) = %d, want 2", got)
	}
	if got := index.CompactTombstones(0); got != 2 {
		t.Fatalf("CompactTombstones(0) = %d, want 2", got)
	}
	if got := len(index.Tombstones()); got != 0 {
		t.Fatalf("len(Tombstones()) = %d, want 0", got)
	}
	if stats := index.Stats(); stats.Materials != 0 || stats.Retired != 2 || stats.Tombstones != 0 {
		t.Fatalf("stats = %+v, want two retired materials and no tombstone", stats)
	}
}

// Export and load.

func TestExportLoadRoundTripRestoresIndex(t *testing.T) {
	index := newTestIndex()
	openMaterial(t, index, "metal", 1)
	attachVariant(t, index, "metal", "rust", map[string]string{"rough": "0.5", "tint": "red"})
	commitVariant(t, index, "metal", "rust")
	openMaterial(t, index, "alloy", 1)
	attachVariant(t, index, "alloy", "chrome", map[string]string{"tint": "blue"})
	commitVariant(t, index, "alloy", "chrome")
	attachVariant(t, index, "alloy", "brass", map[string]string{"tint": "green"})
	if err := index.Rollback("alloy", "brass"); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if err := index.Retire("alloy"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	snapshot, err := index.ExportLedger()
	if err != nil {
		t.Fatalf("ExportLedger failed: %v", err)
	}
	restored := impl.NewMaterialVariantIndex(testVariantLimits())
	if err := restored.LoadLedger(snapshot); err != nil {
		t.Fatalf("LoadLedger failed: %v", err)
	}
	if got := restored.Limits(); got != testVariantLimits() {
		t.Fatalf("restored Limits() = %+v, want %+v", got, testVariantLimits())
	}
	if got := restored.Generation("metal"); got != 2 {
		t.Fatalf("restored Generation() = %d, want 2", got)
	}
	if variant, ok := restored.Variant("metal", "rust"); !ok || variant.Signature != "rough=0.5;tint=red" || variant.Params != 2 || variant.Generation != 2 {
		t.Fatalf("restored Variant() = %+v/%v, want the two-parameter rust variant", variant, ok)
	}
	if got := restored.Variants("metal"); len(got) != 1 || got[0].ID != "rust" {
		t.Fatalf("restored Variants() = %+v, want [rust]", got)
	}
	if tombstones := restored.Tombstones(); len(tombstones) != 1 || tombstones[0] != "chrome" {
		t.Fatalf("restored Tombstones() = %+v, want [chrome]", tombstones)
	}
	if tombstone, ok := restored.Tombstone("chrome"); !ok || tombstone.Material != "alloy" || tombstone.Generation != 2 || tombstone.Params != 1 {
		t.Fatalf("restored Tombstone() = %+v/%v, want the alloy tombstone of generation 2", tombstone, ok)
	}
	if stats := restored.Stats(); stats.Materials != 1 || stats.Retired != 1 || stats.Variants != 1 || stats.Tombstones != 1 {
		t.Fatalf("restored stats = %+v, want one active material, one retired material and one tombstone", stats)
	}
	if got := restored.CachedBytes(); got <= 0 {
		t.Fatalf("CachedBytes() = %d, want a positive byte count", got)
	}
	attachVariant(t, restored, "metal", "steel", map[string]string{"rough": "0.9"})
	commitVariant(t, restored, "metal", "steel")
	if got := restored.Generation("metal"); got != 3 {
		t.Fatalf("Generation() after restore and commit = %d, want 3", got)
	}
	if got := len(restored.Variants("metal")); got != 2 {
		t.Fatalf("len(Variants()) after restore and commit = %d, want 2", got)
	}
	if err := restored.LoadLedger(impl.LedgerSnapshot{}); !errors.Is(err, impl.ErrBadSnapshot) {
		t.Fatalf("empty snapshot error = %v, want ErrBadSnapshot", err)
	}
	if got := restored.Generation("metal"); got != 3 {
		t.Fatalf("Generation() after rejected load = %d, want 3", got)
	}
	if got := len(restored.Tombstones()); got != 1 {
		t.Fatalf("len(Tombstones()) after rejected load = %d, want 1", got)
	}
}

func TestLoadRejectsMalformedAndKeepsState(t *testing.T) {
	index := newTestIndex()
	openMaterial(t, index, "metal", 1)
	attachVariant(t, index, "metal", "rust", map[string]string{"rough": "0.5"})
	commitVariant(t, index, "metal", "rust")
	if err := index.LoadLedger(impl.LedgerSnapshot{}); !errors.Is(err, impl.ErrBadSnapshot) {
		t.Fatalf("empty snapshot error = %v, want ErrBadSnapshot", err)
	}
	if got := index.Generation("metal"); got != 2 {
		t.Fatalf("Generation() after rejected load = %d, want 2", got)
	}
	if _, ok := index.Variant("metal", "rust"); !ok {
		t.Fatalf("Variant() missing after rejected load")
	}
	if got := len(index.Materials()); got != 1 {
		t.Fatalf("len(Materials()) after rejected load = %d, want 1", got)
	}
	if stats := index.Stats(); stats.Commits != 1 || stats.Variants != 1 {
		t.Fatalf("stats = %+v, want the original commit to survive", stats)
	}
}

// Concurrency.

func TestConcurrentCommitDifferentVariants(t *testing.T) {
	index := newTestIndex()
	openMaterial(t, index, "metal", 1)
	const workers = 8
	var wg sync.WaitGroup
	errs := make([]error, workers)
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func(i int) {
			defer wg.Done()
			variantID := fmt.Sprintf("v%d", i)
			if _, err := index.Attach("metal", variantID, map[string]string{"seed": fmt.Sprintf("%d", i)}); err != nil {
				errs[i] = err
				return
			}
			_, errs[i] = index.Commit("metal", variantID)
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("variant %d failed: %v", i, err)
		}
	}
	if got := len(index.Variants("metal")); got != workers {
		t.Fatalf("len(Variants()) = %d, want %d", got, workers)
	}
	if got := index.Generation("metal"); got != workers+1 {
		t.Fatalf("Generation() = %d, want %d", got, workers+1)
	}
	if stats := index.Stats(); stats.Commits != workers || stats.Variants != workers {
		t.Fatalf("stats = %+v, want %d commits and variants", stats, workers)
	}
	for i := 0; i < workers; i++ {
		if _, ok := index.Variant("metal", fmt.Sprintf("v%d", i)); !ok {
			t.Fatalf("variant v%d missing from the index", i)
		}
	}
}
