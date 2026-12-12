package task

import (
	"errors"
	"testing"

	impl "gsb/batch70-go-game-asset-bundle-quota"
)

func testBundleLimits() impl.BundleLimits {
	return impl.BundleLimits{
		MaxBundles:        8,
		MaxPartsPerBundle: 4,
		MaxBytesPerBundle: 64,
		MaxPartRatio:      4,
		MaxChargeBytes:    16,
		MaxOutstanding:    4,
		MaxTombstones:     8,
	}
}

func newTestBook() *impl.AssetBundleBook {
	return impl.NewAssetBundleBook(testBundleLimits())
}

func openBundle(t *testing.T, book *impl.AssetBundleBook, id string, generation uint64, capacity int) impl.BundleView {
	t.Helper()
	view, err := book.Open(id, generation, capacity)
	if err != nil {
		t.Fatalf("Open(%q, %d, %d) failed: %v", id, generation, capacity, err)
	}
	return view
}

func attachPart(t *testing.T, book *impl.AssetBundleBook, bundle, part string, ratio int) impl.PartView {
	t.Helper()
	view, err := book.Attach(bundle, part, ratio)
	if err != nil {
		t.Fatalf("Attach(%q, %q, %d) failed: %v", bundle, part, ratio, err)
	}
	return view
}

func commitCharge(t *testing.T, book *impl.AssetBundleBook, bundle string, batch uint64, part string, units int) impl.ChargeView {
	t.Helper()
	view, err := book.Commit(bundle, batch, part, units)
	if err != nil {
		t.Fatalf("Commit(%q, %d, %q, %d) failed: %v", bundle, batch, part, units, err)
	}
	return view
}

// Construction and limits.

func TestNewBookStartsEmptyAndRegistersBundle(t *testing.T) {
	book := newTestBook()
	if got := len(book.BundleIDs()); got != 0 {
		t.Fatalf("len(BundleIDs()) = %d, want 0", got)
	}
	if got := book.Limits(); got != testBundleLimits() {
		t.Fatalf("Limits() = %+v, want %+v", got, testBundleLimits())
	}
	view := openBundle(t, book, "bundle-a", 1, 40)
	if view.ID != "bundle-a" || view.Generation != 1 || view.Capacity != 40 || view.Occupied != 0 || view.Parts != 0 || view.Retired {
		t.Fatalf("bundle view = %+v, want generation 1 with a budget of 40", view)
	}
	if got := book.Occupied("bundle-a"); got != 0 {
		t.Fatalf("Occupied() = %d, want 0", got)
	}
	if got := book.Available("bundle-a"); got != 40 {
		t.Fatalf("Available() = %d, want 40", got)
	}
	if stats := book.Stats(); stats.Bundles != 1 || stats.Parts != 0 || stats.Committed != 0 {
		t.Fatalf("stats = %+v, want one bundle without charges", stats)
	}
}

func TestApplyLimitsReplacesAndReportsLimits(t *testing.T) {
	book := newTestBook()
	limits := impl.BundleLimits{
		MaxBundles:        3,
		MaxPartsPerBundle: 2,
		MaxBytesPerBundle: 20,
		MaxPartRatio:      2,
		MaxChargeBytes:    8,
		MaxOutstanding:    2,
		MaxTombstones:     2,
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
	openBundle(t, book, "bundle-a", 1, 20)
	if view, ok := book.Bundle("bundle-a"); !ok || view.Capacity != 20 {
		t.Fatalf("Bundle() = %+v/%v, want a bundle with a budget of 20", view, ok)
	}
}

func TestApplyLimitsRejectsInvalidAndKeepsOld(t *testing.T) {
	book := newTestBook()
	cases := []impl.BundleLimits{
		{MaxBundles: 0, MaxPartsPerBundle: 2, MaxBytesPerBundle: 20, MaxPartRatio: 2, MaxChargeBytes: 8, MaxOutstanding: 2, MaxTombstones: 2},
		{MaxBundles: 3, MaxPartsPerBundle: 0, MaxBytesPerBundle: 20, MaxPartRatio: 2, MaxChargeBytes: 8, MaxOutstanding: 2, MaxTombstones: 2},
		{MaxBundles: 3, MaxPartsPerBundle: 2, MaxBytesPerBundle: 0, MaxPartRatio: 2, MaxChargeBytes: 8, MaxOutstanding: 2, MaxTombstones: 2},
		{MaxBundles: 3, MaxPartsPerBundle: 2, MaxBytesPerBundle: 20, MaxPartRatio: 0, MaxChargeBytes: 8, MaxOutstanding: 2, MaxTombstones: 2},
		{MaxBundles: 3, MaxPartsPerBundle: 2, MaxBytesPerBundle: 20, MaxPartRatio: 2, MaxChargeBytes: 0, MaxOutstanding: 2, MaxTombstones: 2},
		{MaxBundles: 3, MaxPartsPerBundle: 2, MaxBytesPerBundle: 20, MaxPartRatio: 2, MaxChargeBytes: 8, MaxOutstanding: 0, MaxTombstones: 2},
		{MaxBundles: 3, MaxPartsPerBundle: 2, MaxBytesPerBundle: 20, MaxPartRatio: 2, MaxChargeBytes: 8, MaxOutstanding: 2, MaxTombstones: 0},
	}
	for i, limits := range cases {
		if _, err := book.ApplyLimits(limits); !errors.Is(err, impl.ErrInvalidArgument) {
			t.Fatalf("case %d: ApplyLimits error = %v, want ErrInvalidArgument", i, err)
		}
	}
	if got := book.Limits(); got != testBundleLimits() {
		t.Fatalf("Limits() = %+v, want the original bounds", got)
	}
}

// Main lifecycle.

func TestOpenRegistersBundleGeneration(t *testing.T) {
	book := newTestBook()
	view := openBundle(t, book, "bundle-a", 3, 30)
	if view.ID != "bundle-a" || view.Generation != 3 || view.Capacity != 30 || view.Occupied != 0 || view.Parts != 0 || view.Retired {
		t.Fatalf("bundle view = %+v, want generation 3 with a budget of 30", view)
	}
	openBundle(t, book, "bundle-b", 1, 10)
	ids := book.BundleIDs()
	if len(ids) != 2 || ids[0] != "bundle-a" || ids[1] != "bundle-b" {
		t.Fatalf("BundleIDs() = %v, want bundle-a then bundle-b", ids)
	}
	if got := book.Generation("bundle-a"); got != 3 {
		t.Fatalf("Generation() = %d, want 3", got)
	}
	if stats := book.Stats(); stats.Bundles != 2 || stats.Retired != 0 {
		t.Fatalf("stats = %+v, want two active bundles", stats)
	}
}

func TestAttachRegistersBundlePart(t *testing.T) {
	book := newTestBook()
	openBundle(t, book, "bundle-a", 1, 40)
	part := attachPart(t, book, "bundle-a", "textures", 3)
	if part.Bundle != "bundle-a" || part.Part != "textures" || part.Ratio != 3 || part.Generation != 1 {
		t.Fatalf("part view = %+v, want textures with a ratio of 3", part)
	}
	if view, ok := book.Bundle("bundle-a"); !ok || view.Parts != 1 || view.Occupied != 0 {
		t.Fatalf("Bundle() = %+v/%v, want one part without occupied bytes", view, ok)
	}
	if stats := book.Stats(); stats.Parts != 1 || stats.Occupied != 0 {
		t.Fatalf("stats = %+v, want one part without occupied bytes", stats)
	}
}

func TestCommitOccupiesDecompressedBytes(t *testing.T) {
	book := newTestBook()
	openBundle(t, book, "bundle-a", 1, 40)
	attachPart(t, book, "bundle-a", "mesh", 3)
	charge := commitCharge(t, book, "bundle-a", 7, "mesh", 4)
	if charge.Bundle != "bundle-a" || charge.Part != "mesh" || charge.Batch != 7 || charge.Units != 4 || charge.Bytes != 12 || charge.Generation != 1 {
		t.Fatalf("charge view = %+v, want four units of mesh at twelve bytes", charge)
	}
	if got := book.Occupied("bundle-a"); got != 12 {
		t.Fatalf("Occupied() = %d, want 12", got)
	}
	if got := book.Available("bundle-a"); got != 28 {
		t.Fatalf("Available() = %d, want 28", got)
	}
	if stored, ok := book.Charge("bundle-a", 7); !ok || stored.Bytes != 12 {
		t.Fatalf("Charge() = %+v/%v, want the recorded batch", stored, ok)
	}
	if charges := book.Charges("bundle-a"); len(charges) != 1 || charges[0].Batch != 7 {
		t.Fatalf("Charges() = %+v, want one batch", charges)
	}
	if stats := book.Stats(); stats.Committed != 1 || stats.Occupied != 12 {
		t.Fatalf("stats = %+v, want one commit holding twelve bytes", stats)
	}
}

func TestRollbackReleasesBytes(t *testing.T) {
	book := newTestBook()
	openBundle(t, book, "bundle-a", 1, 40)
	attachPart(t, book, "bundle-a", "mesh", 3)
	commitCharge(t, book, "bundle-a", 1, "mesh", 4)
	commitCharge(t, book, "bundle-a", 2, "mesh", 2)
	if got := book.Occupied("bundle-a"); got != 18 {
		t.Fatalf("Occupied() = %d, want 18", got)
	}
	if err := book.Rollback("bundle-a", 1); err != nil {
		t.Fatalf("Rollback(1) failed: %v", err)
	}
	if got := book.Occupied("bundle-a"); got != 6 {
		t.Fatalf("Occupied() after rollback = %d, want 6", got)
	}
	if _, ok := book.Charge("bundle-a", 1); ok {
		t.Fatalf("Charge(1) still reports the released batch")
	}
	if err := book.Rollback("bundle-a", 9); !errors.Is(err, impl.ErrChargeNotFound) {
		t.Fatalf("unknown batch error = %v, want ErrChargeNotFound", err)
	}
	if stats := book.Stats(); stats.RolledBack != 1 || stats.Committed != 2 {
		t.Fatalf("stats = %+v, want two commits and one rollback", stats)
	}
}

func TestOccupiedAndAvailableTrackCharges(t *testing.T) {
	book := newTestBook()
	openBundle(t, book, "bundle-a", 1, 20)
	attachPart(t, book, "bundle-a", "audio", 2)
	commitCharge(t, book, "bundle-a", 1, "audio", 3)
	commitCharge(t, book, "bundle-a", 2, "audio", 4)
	if got := book.Occupied("bundle-a"); got != 14 {
		t.Fatalf("Occupied() = %d, want 14", got)
	}
	if got := book.Available("bundle-a"); got != 6 {
		t.Fatalf("Available() = %d, want 6", got)
	}
	if charges := book.Charges("bundle-a"); len(charges) != 2 || charges[0].Batch != 1 || charges[1].Batch != 2 {
		t.Fatalf("Charges() = %+v, want batches 1 and 2 in commit order", charges)
	}
	if got := book.Occupied("bundle-missing"); got != 0 {
		t.Fatalf("Occupied(missing) = %d, want 0", got)
	}
	if got := book.Available("bundle-missing"); got != 0 {
		t.Fatalf("Available(missing) = %d, want 0", got)
	}
}

// Rejections.

func TestOpenRejectsDuplicateAndStaleGeneration(t *testing.T) {
	book := newTestBook()
	if _, err := book.Open("", 1, 10); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("empty identifier error = %v, want ErrInvalidArgument", err)
	}
	if _, err := book.Open("bundle-a", 0, 10); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero generation error = %v, want ErrInvalidArgument", err)
	}
	if _, err := book.Open("bundle-a", 1, 0); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero capacity error = %v, want ErrInvalidArgument", err)
	}
	openBundle(t, book, "bundle-a", 1, 30)
	attachPart(t, book, "bundle-a", "mesh", 2)
	commitCharge(t, book, "bundle-a", 1, "mesh", 2)
	if _, err := book.Open("bundle-a", 1, 30); !errors.Is(err, impl.ErrBundleExists) {
		t.Fatalf("duplicate generation error = %v, want ErrBundleExists", err)
	}
	next := openBundle(t, book, "bundle-a", 2, 30)
	if next.Generation != 2 || next.Parts != 0 || next.Occupied != 0 {
		t.Fatalf("next generation = %+v, want a clean generation 2", next)
	}
	if got := book.Occupied("bundle-a"); got != 0 {
		t.Fatalf("Occupied() after the generation advance = %d, want 0", got)
	}
	if _, ok := book.Charge("bundle-a", 1); ok {
		t.Fatalf("Charge(1) still reports a charge of the superseded generation")
	}
	if _, err := book.Open("bundle-a", 1, 30); !errors.Is(err, impl.ErrStaleGeneration) {
		t.Fatalf("stale generation error = %v, want ErrStaleGeneration", err)
	}
	if stats := book.Stats(); stats.Rejected < 4 {
		t.Fatalf("stats = %+v, want at least four rejections", stats)
	}
}

func TestAttachRejectsDuplicatePartAndBadRatio(t *testing.T) {
	book := newTestBook()
	openBundle(t, book, "bundle-a", 1, 20)
	attachPart(t, book, "bundle-a", "mesh", 2)
	if _, err := book.Attach("bundle-a", "mesh", 2); !errors.Is(err, impl.ErrPartExists) {
		t.Fatalf("duplicate part error = %v, want ErrPartExists", err)
	}
	for _, ratio := range []int{0, -1, 5} {
		if _, err := book.Attach("bundle-a", "audio", ratio); !errors.Is(err, impl.ErrInvalidArgument) {
			t.Fatalf("ratio %d error = %v, want ErrInvalidArgument", ratio, err)
		}
	}
	if _, err := book.Attach("bundle-missing", "mesh", 1); !errors.Is(err, impl.ErrBundleNotFound) {
		t.Fatalf("unknown bundle error = %v, want ErrBundleNotFound", err)
	}
	if view, ok := book.Bundle("bundle-a"); !ok || view.Parts != 1 {
		t.Fatalf("Bundle() = %+v/%v, want one part", view, ok)
	}
}

func TestCommitRejectsUnknownPartAndOversize(t *testing.T) {
	book := newTestBook()
	openBundle(t, book, "bundle-a", 1, 20)
	attachPart(t, book, "bundle-a", "mesh", 3)
	if _, err := book.Commit("bundle-a", 1, "audio", 1); !errors.Is(err, impl.ErrPartNotFound) {
		t.Fatalf("unknown part error = %v, want ErrPartNotFound", err)
	}
	if _, err := book.Commit("bundle-a", 1, "mesh", 0); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero units error = %v, want ErrInvalidArgument", err)
	}
	if _, err := book.Commit("bundle-a", 1, "mesh", 6); !errors.Is(err, impl.ErrChargeTooBig) {
		t.Fatalf("oversize charge error = %v, want ErrChargeTooBig", err)
	}
	commitCharge(t, book, "bundle-a", 1, "mesh", 4)
	if _, err := book.Commit("bundle-a", 2, "mesh", 4); !errors.Is(err, impl.ErrBytesExhausted) {
		t.Fatalf("byte quota error = %v, want ErrBytesExhausted", err)
	}
	if _, err := book.Commit("bundle-a", 1, "mesh", 1); !errors.Is(err, impl.ErrBatchExists) {
		t.Fatalf("duplicate batch error = %v, want ErrBatchExists", err)
	}
	if got := book.Occupied("bundle-a"); got != 12 {
		t.Fatalf("Occupied() = %d, want 12 after the rejections", got)
	}
}
