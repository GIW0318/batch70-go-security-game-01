package task

import (
	"errors"
	"testing"

	impl "gsb/batch70-go-game-material-variant-index"
)

func testVariantLimits() impl.VariantLimits {
	return impl.VariantLimits{
		MaxMaterials:           8,
		MaxVariantsPerMaterial: 4,
		MaxParamsPerVariant:    4,
		MaxTombstones:          8,
	}
}

func newTestIndex() *impl.MaterialVariantIndex {
	return impl.NewMaterialVariantIndex(testVariantLimits())
}

func openMaterial(t *testing.T, index *impl.MaterialVariantIndex, id string, generation uint64) impl.MaterialView {
	t.Helper()
	view, err := index.Open(id, generation)
	if err != nil {
		t.Fatalf("Open(%q, %d) failed: %v", id, generation, err)
	}
	return view
}

func attachVariant(t *testing.T, index *impl.MaterialVariantIndex, materialID, variantID string, params map[string]string) impl.VariantView {
	t.Helper()
	view, err := index.Attach(materialID, variantID, params)
	if err != nil {
		t.Fatalf("Attach(%q, %q, %v) failed: %v", materialID, variantID, params, err)
	}
	return view
}

func commitVariant(t *testing.T, index *impl.MaterialVariantIndex, materialID, variantID string) impl.VariantView {
	t.Helper()
	view, err := index.Commit(materialID, variantID)
	if err != nil {
		t.Fatalf("Commit(%q, %q) failed: %v", materialID, variantID, err)
	}
	return view
}

// Construction.

func TestNewIndexStartsEmptyAndHoldsLimits(t *testing.T) {
	index := newTestIndex()
	if got := len(index.Materials()); got != 0 {
		t.Fatalf("len(Materials()) = %d, want 0", got)
	}
	if got := index.Generation("metal"); got != 0 {
		t.Fatalf("Generation() = %d, want 0", got)
	}
	if got := index.Limits(); got != testVariantLimits() {
		t.Fatalf("Limits() = %+v, want the construction bounds", got)
	}
	view := openMaterial(t, index, "metal", 1)
	if view.ID != "metal" || view.Generation != 1 || view.Variants != 0 || view.Retired {
		t.Fatalf("material view = %+v, want generation 1 without variants", view)
	}
}

func TestApplyLimitsReplacesAndReportsLimits(t *testing.T) {
	index := newTestIndex()
	limits := impl.VariantLimits{
		MaxMaterials:           3,
		MaxVariantsPerMaterial: 2,
		MaxParamsPerVariant:    2,
		MaxTombstones:          2,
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
	openMaterial(t, index, "metal", 1)
	if got := index.Generation("metal"); got != 1 {
		t.Fatalf("Generation() = %d, want 1", got)
	}
}

func TestApplyLimitsRejectsInvalidAndKeepsOld(t *testing.T) {
	index := newTestIndex()
	cases := []impl.VariantLimits{
		{MaxMaterials: 0, MaxVariantsPerMaterial: 2, MaxParamsPerVariant: 2, MaxTombstones: 2},
		{MaxMaterials: 3, MaxVariantsPerMaterial: 0, MaxParamsPerVariant: 2, MaxTombstones: 2},
		{MaxMaterials: 3, MaxVariantsPerMaterial: 2, MaxParamsPerVariant: 0, MaxTombstones: 2},
		{MaxMaterials: 3, MaxVariantsPerMaterial: 2, MaxParamsPerVariant: 2, MaxTombstones: 0},
	}
	for i, limits := range cases {
		if _, err := index.ApplyLimits(limits); !errors.Is(err, impl.ErrInvalidArgument) {
			t.Fatalf("case %d: ApplyLimits error = %v, want ErrInvalidArgument", i, err)
		}
	}
	if got := index.Limits(); got != testVariantLimits() {
		t.Fatalf("Limits() = %+v, want the original bounds", got)
	}
}

// Main lifecycle.

func TestOpenRegistersMaterialGeneration(t *testing.T) {
	index := newTestIndex()
	view := openMaterial(t, index, "metal", 1)
	if view.ID != "metal" || view.Generation != 1 || view.Variants != 0 || view.Retired {
		t.Fatalf("material view = %+v, want generation 1 without variants", view)
	}
	if stored, ok := index.Material("metal"); !ok || stored.Generation != 1 || stored.Variants != 0 {
		t.Fatalf("Material() = %+v/%v, want the registered material", stored, ok)
	}
	if got := index.Generation("metal"); got != 1 {
		t.Fatalf("Generation() = %d, want 1", got)
	}
	if got := index.Materials(); len(got) != 1 || got[0] != "metal" {
		t.Fatalf("Materials() = %+v, want [metal]", got)
	}
	if stats := index.Stats(); stats.Materials != 1 || stats.Variants != 0 || stats.Staged != 0 {
		t.Fatalf("stats = %+v, want one material without variants", stats)
	}
}

func TestAttachStagesVariant(t *testing.T) {
	index := newTestIndex()
	openMaterial(t, index, "metal", 1)
	variant := attachVariant(t, index, "metal", "rust", map[string]string{"rough": "0.5"})
	if variant.Material != "metal" || variant.ID != "rust" || variant.Signature != "rough=0.5" || variant.Params != 1 || variant.Generation != 1 {
		t.Fatalf("variant = %+v, want rust staged with the rough=0.5 signature", variant)
	}
	if got := index.Variants("metal"); len(got) != 0 {
		t.Fatalf("Variants() = %+v, want no committed variant", got)
	}
	if _, ok := index.Variant("metal", "rust"); ok {
		t.Fatalf("Variant() reports a staged variant as committed")
	}
	if stats := index.Stats(); stats.Staged != 1 || stats.Variants != 0 {
		t.Fatalf("stats = %+v, want one staged variant and a recorded comparison", stats)
	}
}

func TestCommitMergesVariantParameters(t *testing.T) {
	index := newTestIndex()
	openMaterial(t, index, "metal", 1)
	attachVariant(t, index, "metal", "rust", map[string]string{"tint": "red", "rough": "0.5"})
	committed := commitVariant(t, index, "metal", "rust")
	if committed.Material != "metal" || committed.ID != "rust" || committed.Signature != "rough=0.5;tint=red" || committed.Params != 2 || committed.Generation != 2 {
		t.Fatalf("committed variant = %+v, want the two-parameter signature in generation 2", committed)
	}
	if got := index.Generation("metal"); got != 2 {
		t.Fatalf("Generation() = %d, want 2", got)
	}
	if stored, ok := index.Variant("metal", "rust"); !ok || stored.Signature != "rough=0.5;tint=red" {
		t.Fatalf("Variant() = %+v/%v, want the committed rust variant", stored, ok)
	}
	if variants := index.Variants("metal"); len(variants) != 1 || variants[0].ID != "rust" {
		t.Fatalf("Variants() = %+v, want [rust]", variants)
	}
	if view, ok := index.Material("metal"); !ok || view.Variants != 1 || view.Generation != 2 {
		t.Fatalf("Material() = %+v/%v, want one variant in generation 2", view, ok)
	}
	if stats := index.Stats(); stats.Commits != 1 || stats.Variants != 1 || stats.Staged != 0 {
		t.Fatalf("stats = %+v, want one commit and no staged variant", stats)
	}
}

func TestRollbackDiscardsStagedVariant(t *testing.T) {
	index := newTestIndex()
	openMaterial(t, index, "metal", 1)
	attachVariant(t, index, "metal", "rust", map[string]string{"rough": "0.5"})
	if err := index.Rollback("metal", "rust"); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if _, ok := index.Variant("metal", "rust"); ok {
		t.Fatalf("Variant() still reports the rolled back variant")
	}
	if got := index.Generation("metal"); got != 1 {
		t.Fatalf("Generation() after the rollback = %d, want 1", got)
	}
	if stats := index.Stats(); stats.Rollbacks != 1 || stats.Commits != 0 || stats.Staged != 0 {
		t.Fatalf("stats = %+v, want one rollback without commits", stats)
	}
	if err := index.Rollback("metal", "rust"); !errors.Is(err, impl.ErrVariantNotStaged) {
		t.Fatalf("rollback of a missing variant error = %v, want ErrVariantNotStaged", err)
	}
}

// Rejections.

func TestOpenRejectsDuplicateBlankAndStaleGeneration(t *testing.T) {
	index := newTestIndex()
	openMaterial(t, index, "metal", 1)
	if _, err := index.Open("metal", 1); !errors.Is(err, impl.ErrMaterialExists) {
		t.Fatalf("duplicate generation error = %v, want ErrMaterialExists", err)
	}
	if _, err := index.Open("metal", 0); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero generation error = %v, want ErrInvalidArgument", err)
	}
	if _, err := index.Open("", 1); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("blank identifier error = %v, want ErrInvalidArgument", err)
	}
	next := openMaterial(t, index, "metal", 2)
	if next.Generation != 2 {
		t.Fatalf("next generation = %d, want 2", next.Generation)
	}
	if _, err := index.Open("metal", 1); !errors.Is(err, impl.ErrStaleGeneration) {
		t.Fatalf("stale generation error = %v, want ErrStaleGeneration", err)
	}
}

func TestAttachRejectsUnknownAndInvalidParameters(t *testing.T) {
	index := newTestIndex()
	openMaterial(t, index, "metal", 1)
	attachVariant(t, index, "metal", "rust", map[string]string{"rough": "0.5"})
	if _, err := index.Attach("metal", "rust", map[string]string{"rough": "0.6"}); !errors.Is(err, impl.ErrVariantExists) {
		t.Fatalf("duplicate variant error = %v, want ErrVariantExists", err)
	}
	if _, err := index.Attach("metal", "", map[string]string{"rough": "0.5"}); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("blank variant error = %v, want ErrInvalidArgument", err)
	}
	if _, err := index.Attach("metal", "brass", nil); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("nil parameters error = %v, want ErrInvalidArgument", err)
	}
	if _, err := index.Attach("metal", "brass", map[string]string{"": "x"}); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("blank parameter key error = %v, want ErrInvalidArgument", err)
	}
	over := map[string]string{"a": "1", "b": "2", "c": "3", "d": "4", "e": "5"}
	if _, err := index.Attach("metal", "brass", over); !errors.Is(err, impl.ErrParamCap) {
		t.Fatalf("parameter over capacity error = %v, want ErrParamCap", err)
	}
	if _, err := index.Attach("alloy", "rust", map[string]string{"rough": "0.5"}); !errors.Is(err, impl.ErrMaterialNotFound) {
		t.Fatalf("unknown material error = %v, want ErrMaterialNotFound", err)
	}
	if got := index.Variants("metal"); len(got) != 0 {
		t.Fatalf("Variants() = %+v, want no committed variant", got)
	}
}

func TestCommitRejectsUnstagedAndDuplicateSignature(t *testing.T) {
	index := newTestIndex()
	openMaterial(t, index, "metal", 1)
	attachVariant(t, index, "metal", "rust", map[string]string{"rough": "0.5"})
	commitVariant(t, index, "metal", "rust")
	attachVariant(t, index, "metal", "brass", map[string]string{"rough": "0.5"})
	if _, err := index.Commit("metal", "brass"); !errors.Is(err, impl.ErrSignatureExists) {
		t.Fatalf("duplicate signature error = %v, want ErrSignatureExists", err)
	}
	if _, err := index.Commit("metal", "steel"); !errors.Is(err, impl.ErrVariantNotStaged) {
		t.Fatalf("commit of a missing variant error = %v, want ErrVariantNotStaged", err)
	}
	attachVariant(t, index, "metal", "chrome", map[string]string{"rough": "0.9"})
	commitVariant(t, index, "metal", "chrome")
	if got := index.Generation("metal"); got != 3 {
		t.Fatalf("Generation() = %d, want 3", got)
	}
	if stats := index.Stats(); stats.Commits != 2 || stats.Variants != 2 || stats.Staged != 1 {
		t.Fatalf("stats = %+v, want two commits and one rejected signature still staged", stats)
	}
}

// Quotas.

func TestMaterialQuotaRejectsExtraMaterial(t *testing.T) {
	limits := testVariantLimits()
	limits.MaxMaterials = 2
	index := impl.NewMaterialVariantIndex(limits)
	openMaterial(t, index, "metal", 1)
	openMaterial(t, index, "alloy", 1)
	if _, err := index.Open("steel", 1); !errors.Is(err, impl.ErrMaterialCap) {
		t.Fatalf("material over capacity error = %v, want ErrMaterialCap", err)
	}
	if got := len(index.Materials()); got != 2 {
		t.Fatalf("len(Materials()) = %d, want 2", got)
	}
	if err := index.Retire("metal"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	openMaterial(t, index, "steel", 1)
	if got := index.Materials(); len(got) != 2 || got[0] != "alloy" || got[1] != "steel" {
		t.Fatalf("Materials() after retiring one = %+v, want [alloy steel]", got)
	}
}

func TestVariantQuotaRejectsExtraVariant(t *testing.T) {
	limits := testVariantLimits()
	limits.MaxVariantsPerMaterial = 2
	index := impl.NewMaterialVariantIndex(limits)
	openMaterial(t, index, "metal", 1)
	attachVariant(t, index, "metal", "rust", map[string]string{"rough": "0.1"})
	attachVariant(t, index, "metal", "brass", map[string]string{"rough": "0.2"})
	if _, err := index.Attach("metal", "steel", map[string]string{"rough": "0.3"}); !errors.Is(err, impl.ErrVariantCap) {
		t.Fatalf("variant over capacity error = %v, want ErrVariantCap", err)
	}
	commitVariant(t, index, "metal", "rust")
	if _, err := index.Attach("metal", "steel", map[string]string{"rough": "0.3"}); !errors.Is(err, impl.ErrVariantCap) {
		t.Fatalf("variant over capacity after a commit error = %v, want ErrVariantCap", err)
	}
	if got := len(index.Variants("metal")); got != 1 {
		t.Fatalf("len(Variants()) = %d, want 1", got)
	}
	if stats := index.Stats(); stats.Staged != 1 || stats.Variants != 1 {
		t.Fatalf("stats = %+v, want one staged and one committed variant", stats)
	}
}
