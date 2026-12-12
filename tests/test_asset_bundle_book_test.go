package task

import (
	"errors"
	"sync"
	"testing"

	impl "gsb/batch70-go-game-asset-bundle-quota"
)

// Quotas and retirement.

func TestCommitRejectsRetiredBundle(t *testing.T) {
	book := newTestBook()
	openBundle(t, book, "bundle-a", 1, 20)
	attachPart(t, book, "bundle-a", "mesh", 2)
	if err := book.Retire("bundle-a"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if _, err := book.Commit("bundle-a", 1, "mesh", 1); !errors.Is(err, impl.ErrBundleRetired) {
		t.Fatalf("commit after retire error = %v, want ErrBundleRetired", err)
	}
	if _, err := book.Attach("bundle-a", "audio", 1); !errors.Is(err, impl.ErrBundleRetired) {
		t.Fatalf("attach after retire error = %v, want ErrBundleRetired", err)
	}
	if _, err := book.Open("bundle-a", 2, 20); !errors.Is(err, impl.ErrBundleExists) {
		t.Fatalf("reopen tombstoned identifier error = %v, want ErrBundleExists", err)
	}
	if err := book.Rollback("bundle-a", 1); !errors.Is(err, impl.ErrChargeNotFound) {
		t.Fatalf("rollback of an unknown batch error = %v, want ErrChargeNotFound", err)
	}
}

func TestBundleQuotaRejectsExtraBundle(t *testing.T) {
	limits := testBundleLimits()
	limits.MaxBundles = 2
	book := impl.NewAssetBundleBook(limits)
	openBundle(t, book, "bundle-a", 1, 10)
	openBundle(t, book, "bundle-b", 1, 10)
	if _, err := book.Open("bundle-c", 1, 10); !errors.Is(err, impl.ErrBundleCap) {
		t.Fatalf("bundle over capacity error = %v, want ErrBundleCap", err)
	}
	if err := book.Retire("bundle-a"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	openBundle(t, book, "bundle-c", 1, 10)
	if ids := book.BundleIDs(); len(ids) != 2 || ids[0] != "bundle-b" || ids[1] != "bundle-c" {
		t.Fatalf("BundleIDs() = %v, want bundle-b then bundle-c", ids)
	}
}

func TestPartQuotaRejectsExtraPart(t *testing.T) {
	limits := testBundleLimits()
	limits.MaxPartsPerBundle = 2
	book := impl.NewAssetBundleBook(limits)
	openBundle(t, book, "bundle-a", 1, 20)
	attachPart(t, book, "bundle-a", "mesh", 1)
	attachPart(t, book, "bundle-a", "audio", 1)
	if _, err := book.Attach("bundle-a", "textures", 1); !errors.Is(err, impl.ErrPartCap) {
		t.Fatalf("part over capacity error = %v, want ErrPartCap", err)
	}
	if view, ok := book.Bundle("bundle-a"); !ok || view.Parts != 2 {
		t.Fatalf("Bundle() = %+v/%v, want two parts", view, ok)
	}
}

func TestChargeQuotaRejectsExtraCharge(t *testing.T) {
	limits := testBundleLimits()
	limits.MaxOutstanding = 2
	book := impl.NewAssetBundleBook(limits)
	openBundle(t, book, "bundle-a", 1, 20)
	attachPart(t, book, "bundle-a", "mesh", 1)
	commitCharge(t, book, "bundle-a", 1, "mesh", 2)
	commitCharge(t, book, "bundle-a", 2, "mesh", 2)
	if _, err := book.Commit("bundle-a", 3, "mesh", 1); !errors.Is(err, impl.ErrOutstandingCap) {
		t.Fatalf("outstanding charge over capacity error = %v, want ErrOutstandingCap", err)
	}
	if charges := book.Charges("bundle-a"); len(charges) != 2 {
		t.Fatalf("Charges() = %+v, want two recorded batches", charges)
	}
}

func TestRetireWritesTombstoneAndPrune(t *testing.T) {
	book := newTestBook()
	openBundle(t, book, "bundle-a", 1, 20)
	attachPart(t, book, "bundle-a", "mesh", 2)
	commitCharge(t, book, "bundle-a", 1, "mesh", 3)
	if err := book.Retire("bundle-a"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if !book.Retired("bundle-a") {
		t.Fatalf("Retired() = false, want true")
	}
	if view, ok := book.Bundle("bundle-a"); !ok || !view.Retired || view.Parts != 0 || view.Occupied != 0 {
		t.Fatalf("Bundle() = %+v/%v, want a retired bundle without occupancy", view, ok)
	}
	tombstone, ok := book.Tombstone("bundle-a")
	if !ok || tombstone.ID != "bundle-a" || tombstone.Generation != 1 || tombstone.Charges != 1 || tombstone.Occupied != 6 {
		t.Fatalf("Tombstone() = %+v/%v, want one charge of six bytes", tombstone, ok)
	}
	if err := book.Retire("bundle-a"); !errors.Is(err, impl.ErrBundleRetired) {
		t.Fatalf("second retire error = %v, want ErrBundleRetired", err)
	}
	for _, id := range []string{"bundle-b", "bundle-c"} {
		openBundle(t, book, id, 1, 10)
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
	if got := len(book.Tombstones()); got != 2 {
		t.Fatalf("len(Tombstones()) = %d, want 2", got)
	}
	if _, ok := book.Tombstone("bundle-a"); ok {
		t.Fatalf("Tombstone() still reports the pruned bundle")
	}
	if got := book.PruneTombstones(0); got != 2 {
		t.Fatalf("PruneTombstones(0) = %d, want 2", got)
	}
}

// Export and load.

func TestExportLoadRoundTripRestoresBook(t *testing.T) {
	book := newTestBook()
	openBundle(t, book, "bundle-a", 1, 40)
	attachPart(t, book, "bundle-a", "mesh", 3)
	commitCharge(t, book, "bundle-a", 7, "mesh", 4)
	openBundle(t, book, "bundle-b", 1, 20)
	attachPart(t, book, "bundle-b", "audio", 2)
	commitCharge(t, book, "bundle-b", 3, "audio", 2)
	if err := book.Retire("bundle-b"); err != nil {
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
	restored := impl.NewAssetBundleBook(testBundleLimits())
	if err := restored.LoadLedger(snapshot); err != nil {
		t.Fatalf("LoadLedger failed: %v", err)
	}
	if got := restored.Limits(); got != testBundleLimits() {
		t.Fatalf("restored Limits() = %+v, want %+v", got, testBundleLimits())
	}
	if view, ok := restored.Bundle("bundle-a"); !ok || view.Generation != 1 || view.Occupied != 12 || view.Capacity != 40 {
		t.Fatalf("restored Bundle() = %+v/%v, want twelve occupied of forty bytes", view, ok)
	}
	if charge, ok := restored.Charge("bundle-a", 7); !ok || charge.Bytes != 12 || charge.Units != 4 {
		t.Fatalf("restored Charge() = %+v/%v, want batch 7 holding twelve bytes", charge, ok)
	}
	if view, ok := restored.Bundle("bundle-b"); !ok || !view.Retired {
		t.Fatalf("restored Bundle() = %+v/%v, want the retired bundle", view, ok)
	}
	if tombstone, ok := restored.Tombstone("bundle-b"); !ok || tombstone.Charges != 1 || tombstone.Occupied != 4 {
		t.Fatalf("restored Tombstone() = %+v/%v, want one charge of four bytes", tombstone, ok)
	}
	if restored.Stats() != book.Stats() {
		t.Fatalf("restored stats = %+v, want %+v", restored.Stats(), book.Stats())
	}
	commitCharge(t, restored, "bundle-a", 8, "mesh", 2)
	if got := restored.Occupied("bundle-a"); got != 18 {
		t.Fatalf("Occupied() after restore and commit = %d, want 18", got)
	}
	if err := book.LoadLedger(impl.BundleSnapshot{}); !errors.Is(err, impl.ErrBadSnapshot) {
		t.Fatalf("empty snapshot error = %v, want ErrBadSnapshot", err)
	}
	if got := book.Occupied("bundle-a"); got != 12 {
		t.Fatalf("Occupied() after rejected load = %d, want 12", got)
	}
}

// Concurrency.

func TestConcurrentCommitDifferentBatches(t *testing.T) {
	limits := testBundleLimits()
	limits.MaxBundles = 1
	limits.MaxPartsPerBundle = 8
	limits.MaxOutstanding = 8
	book := impl.NewAssetBundleBook(limits)
	openBundle(t, book, "bundle-a", 1, 32)
	const workers = 8
	parts := make([]string, workers)
	for i := 0; i < workers; i++ {
		parts[i] = partID(i)
		attachPart(t, book, "bundle-a", parts[i], 1)
	}
	var wg sync.WaitGroup
	errs := make([]error, workers)
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func(i int) {
			defer wg.Done()
			_, errs[i] = book.Commit("bundle-a", uint64(i+1), parts[i], 1)
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("batch %d commit failed: %v", i+1, err)
		}
	}
	if got := book.Occupied("bundle-a"); got != workers {
		t.Fatalf("Occupied() = %d, want %d", got, workers)
	}
	if stats := book.Stats(); stats.Committed != workers || stats.Occupied != workers {
		t.Fatalf("stats = %+v, want %d commits holding %d bytes", stats, workers, workers)
	}
	if charges := book.Charges("bundle-a"); len(charges) != workers {
		t.Fatalf("len(Charges()) = %d, want %d", len(charges), workers)
	}
}

func partID(i int) string {
	return "part-" + string(rune('a'+i))
}
