package task

import (
	"errors"
	"sync"
	"testing"

	impl "gsb/batch70-go-game-crafting-recipe-ledger"
)

func testLimits() impl.RecipeLimits {
	return impl.RecipeLimits{
		MaxRecipes:            8,
		MaxMaterialsPerRecipe: 4,
		MaxMaterialUnits:      100,
		MaxProductUnits:       200,
		MaxBatchUnits:         256,
		MaxTombstones:         8,
	}
}

func newTestLedger() *impl.CraftingRecipeLedger {
	return impl.NewCraftingRecipeLedger(testLimits())
}

func openRecipe(t *testing.T, ledger *impl.CraftingRecipeLedger, id string, generation uint64) impl.RecipeView {
	t.Helper()
	view, err := ledger.Open(id, generation)
	if err != nil {
		t.Fatalf("Open(%q, %d) failed: %v", id, generation, err)
	}
	return view
}

func attachMaterial(t *testing.T, ledger *impl.CraftingRecipeLedger, id, material string, quantity int) impl.MaterialView {
	t.Helper()
	view, err := ledger.Attach(id, material, quantity)
	if err != nil {
		t.Fatalf("Attach(%q, %q, %d) failed: %v", id, material, quantity, err)
	}
	return view
}

func commitBatch(t *testing.T, ledger *impl.CraftingRecipeLedger, id string, batch uint64, units int) impl.ProductView {
	t.Helper()
	view, err := ledger.Commit(id, batch, units)
	if err != nil {
		t.Fatalf("Commit(%q, %d, %d) failed: %v", id, batch, units, err)
	}
	return view
}

// Construction and limits.

func TestNewLedgerStartsEmptyAndOpensRecipe(t *testing.T) {
	ledger := newTestLedger()
	if got := len(ledger.RecipeIDs()); got != 0 {
		t.Fatalf("len(RecipeIDs()) = %d, want 0", got)
	}
	if got := ledger.Limits(); got != testLimits() {
		t.Fatalf("Limits() = %+v, want %+v", got, testLimits())
	}
	view := openRecipe(t, ledger, "recipe-a", 1)
	if view.ID != "recipe-a" || view.Generation != 1 || view.Materials != 0 ||
		view.MaterialUnits != 0 || view.Units != 0 || view.Batches != 0 || view.Retired {
		t.Fatalf("recipe view = %+v, want generation 1 without materials or batches", view)
	}
	if got := ledger.Remaining("recipe-a"); got != 200 {
		t.Fatalf("Remaining() = %d, want 200", got)
	}
	if stats := ledger.Stats(); stats.Recipes != 1 || stats.Materials != 0 || stats.Batches != 0 {
		t.Fatalf("stats = %+v, want one recipe without batches", stats)
	}
}

func TestApplyLimitsReplacesAndRejectsInvalid(t *testing.T) {
	ledger := newTestLedger()
	limits := impl.RecipeLimits{
		MaxRecipes:            3,
		MaxMaterialsPerRecipe: 2,
		MaxMaterialUnits:      20,
		MaxProductUnits:       40,
		MaxBatchUnits:         16,
		MaxTombstones:         2,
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
	openRecipe(t, ledger, "recipe-a", 1)
	if got := ledger.Remaining("recipe-a"); got != 40 {
		t.Fatalf("Remaining() = %d, want 40", got)
	}
	cases := []impl.RecipeLimits{
		{MaxRecipes: 0, MaxMaterialsPerRecipe: 2, MaxMaterialUnits: 20, MaxProductUnits: 40, MaxBatchUnits: 16, MaxTombstones: 2},
		{MaxRecipes: 3, MaxMaterialsPerRecipe: 0, MaxMaterialUnits: 20, MaxProductUnits: 40, MaxBatchUnits: 16, MaxTombstones: 2},
		{MaxRecipes: 3, MaxMaterialsPerRecipe: 2, MaxMaterialUnits: 0, MaxProductUnits: 40, MaxBatchUnits: 16, MaxTombstones: 2},
		{MaxRecipes: 3, MaxMaterialsPerRecipe: 2, MaxMaterialUnits: 20, MaxProductUnits: 0, MaxBatchUnits: 16, MaxTombstones: 2},
		{MaxRecipes: 3, MaxMaterialsPerRecipe: 2, MaxMaterialUnits: 20, MaxProductUnits: 40, MaxBatchUnits: 0, MaxTombstones: 2},
		{MaxRecipes: 3, MaxMaterialsPerRecipe: 2, MaxMaterialUnits: 20, MaxProductUnits: 40, MaxBatchUnits: 16, MaxTombstones: 0},
	}
	for i, invalid := range cases {
		if _, err := ledger.ApplyLimits(invalid); !errors.Is(err, impl.ErrInvalidArgument) {
			t.Fatalf("case %d: ApplyLimits error = %v, want ErrInvalidArgument", i, err)
		}
	}
	if got := ledger.Limits(); got != limits {
		t.Fatalf("Limits() = %+v, want the applied bounds to survive rejected replacements", got)
	}
}

// Main lifecycle.

func TestOpenRegistersRecipeGeneration(t *testing.T) {
	ledger := newTestLedger()
	first := openRecipe(t, ledger, "recipe-a", 3)
	if first.ID != "recipe-a" || first.Generation != 3 || first.Materials != 0 || first.Units != 0 {
		t.Fatalf("recipe view = %+v, want generation 3 without materials", first)
	}
	openRecipe(t, ledger, "recipe-b", 1)
	ids := ledger.RecipeIDs()
	if len(ids) != 2 || ids[0] != "recipe-a" || ids[1] != "recipe-b" {
		t.Fatalf("RecipeIDs() = %v, want recipe-a then recipe-b", ids)
	}
	if got := ledger.Generation("recipe-a"); got != 3 {
		t.Fatalf("Generation() = %d, want 3", got)
	}
	if stats := ledger.Stats(); stats.Recipes != 2 || stats.Retired != 0 {
		t.Fatalf("stats = %+v, want two active recipes", stats)
	}
}

func TestAttachRegistersMaterialAndConsumesUnits(t *testing.T) {
	ledger := newTestLedger()
	openRecipe(t, ledger, "recipe-a", 1)
	first := attachMaterial(t, ledger, "recipe-a", "iron", 12)
	if first.Recipe != "recipe-a" || first.Material != "iron" || first.Quantity != 12 || first.Generation != 1 {
		t.Fatalf("material = %+v, want iron of quantity 12 in generation 1", first)
	}
	second := attachMaterial(t, ledger, "recipe-a", "coal", 3)
	if second.Material != "coal" || second.Quantity != 3 {
		t.Fatalf("material = %+v, want coal of quantity 3", second)
	}
	materials := ledger.Materials("recipe-a")
	if len(materials) != 2 || materials[0].Material != "iron" || materials[1].Material != "coal" {
		t.Fatalf("Materials() = %+v, want iron then coal", materials)
	}
	if view, ok := ledger.Recipe("recipe-a"); !ok || view.Materials != 2 || view.MaterialUnits != 15 {
		t.Fatalf("Recipe() = %+v/%v, want two material lines of fifteen units", view, ok)
	}
	if stats := ledger.Stats(); stats.Materials != 2 || stats.MaterialUnits != 15 {
		t.Fatalf("stats = %+v, want two material lines of fifteen units", stats)
	}
}

func TestCommitStoresBatchAndConsumesUnits(t *testing.T) {
	ledger := newTestLedger()
	openRecipe(t, ledger, "recipe-a", 1)
	attachMaterial(t, ledger, "recipe-a", "iron", 12)
	product := commitBatch(t, ledger, "recipe-a", 7, 30)
	if product.Recipe != "recipe-a" || product.Batch != 7 || product.Units != 30 || product.Generation != 1 {
		t.Fatalf("product = %+v, want batch 7 of thirty units in generation 1", product)
	}
	if got := ledger.Remaining("recipe-a"); got != 170 {
		t.Fatalf("Remaining() = %d, want 170", got)
	}
	if view, ok := ledger.Recipe("recipe-a"); !ok || view.Units != 30 || view.Batches != 1 {
		t.Fatalf("Recipe() = %+v/%v, want one batch holding thirty units", view, ok)
	}
	if stats := ledger.Stats(); stats.Batches != 1 || stats.Units != 30 {
		t.Fatalf("stats = %+v, want one batch holding thirty units", stats)
	}
}

func TestRollbackReturnsProductUnits(t *testing.T) {
	ledger := newTestLedger()
	openRecipe(t, ledger, "recipe-a", 1)
	commitBatch(t, ledger, "recipe-a", 4, 25)
	if err := ledger.Rollback("recipe-a", 4); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if got := ledger.Remaining("recipe-a"); got != 200 {
		t.Fatalf("Remaining() = %d, want 200", got)
	}
	if view, ok := ledger.Recipe("recipe-a"); !ok || view.Units != 0 || view.Batches != 0 {
		t.Fatalf("Recipe() = %+v/%v, want no committed batch", view, ok)
	}
	if stats := ledger.Stats(); stats.RolledBack != 1 || stats.Batches != 0 || stats.Units != 0 {
		t.Fatalf("stats = %+v, want one rollback and no active batches", stats)
	}
}

func TestLookupUsesMaterialIndex(t *testing.T) {
	ledger := newTestLedger()
	openRecipe(t, ledger, "recipe-a", 1)
	openRecipe(t, ledger, "recipe-b", 1)
	attachMaterial(t, ledger, "recipe-a", "iron", 5)
	attachMaterial(t, ledger, "recipe-b", "iron", 2)
	attachMaterial(t, ledger, "recipe-b", "coal", 1)
	if found := ledger.Lookup("iron"); len(found) != 2 || found[0] != "recipe-a" || found[1] != "recipe-b" {
		t.Fatalf("Lookup(iron) = %+v, want [recipe-a recipe-b]", found)
	}
	if found := ledger.Lookup("coal"); len(found) != 1 || found[0] != "recipe-b" {
		t.Fatalf("Lookup(coal) = %+v, want [recipe-b]", found)
	}
	if found := ledger.Lookup("gold"); len(found) != 0 {
		t.Fatalf("Lookup(gold) = %+v, want no recipe", found)
	}
}

// Rejections.

func TestOpenRejectsDuplicateStaleAndInvalid(t *testing.T) {
	ledger := newTestLedger()
	if _, err := ledger.Open("", 1); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("empty identifier error = %v, want ErrInvalidArgument", err)
	}
	if _, err := ledger.Open("recipe-a", 0); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero generation error = %v, want ErrInvalidArgument", err)
	}
	openRecipe(t, ledger, "recipe-a", 1)
	attachMaterial(t, ledger, "recipe-a", "iron", 5)
	commitBatch(t, ledger, "recipe-a", 1, 10)
	if _, err := ledger.Open("recipe-a", 1); !errors.Is(err, impl.ErrRecipeExists) {
		t.Fatalf("duplicate generation error = %v, want ErrRecipeExists", err)
	}
	next := openRecipe(t, ledger, "recipe-a", 2)
	if next.Generation != 2 || next.Materials != 0 || next.Units != 0 || next.Batches != 0 {
		t.Fatalf("next generation = %+v, want a clean generation 2", next)
	}
	if materials := ledger.Materials("recipe-a"); len(materials) != 0 {
		t.Fatalf("Materials() = %+v, want the old generation materials to be gone", materials)
	}
	if found := ledger.Lookup("iron"); len(found) != 0 {
		t.Fatalf("Lookup(iron) = %+v, want the old generation to leave the index", found)
	}
	if _, err := ledger.Open("recipe-a", 1); !errors.Is(err, impl.ErrStaleGeneration) {
		t.Fatalf("stale generation error = %v, want ErrStaleGeneration", err)
	}
	if err := ledger.Retire("recipe-a"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if _, err := ledger.Open("recipe-a", 3); !errors.Is(err, impl.ErrRecipeExists) {
		t.Fatalf("reopen retired identifier error = %v, want ErrRecipeExists", err)
	}
}

func TestAttachRejectsDuplicateAndOverBudget(t *testing.T) {
	limits := testLimits()
	limits.MaxMaterialsPerRecipe = 3
	limits.MaxMaterialUnits = 10
	ledger := impl.NewCraftingRecipeLedger(limits)
	openRecipe(t, ledger, "recipe-a", 1)
	attachMaterial(t, ledger, "recipe-a", "iron", 6)
	attachMaterial(t, ledger, "recipe-a", "coal", 4)
	if _, err := ledger.Attach("recipe-a", "iron", 1); !errors.Is(err, impl.ErrMaterialExists) {
		t.Fatalf("duplicate material error = %v, want ErrMaterialExists", err)
	}
	if _, err := ledger.Attach("recipe-a", "gold", 1); !errors.Is(err, impl.ErrMaterialUnits) {
		t.Fatalf("material over unit budget error = %v, want ErrMaterialUnits", err)
	}
	for _, quantity := range []int{0, -1} {
		if _, err := ledger.Attach("recipe-a", "silver", quantity); !errors.Is(err, impl.ErrInvalidArgument) {
			t.Fatalf("quantity %d error = %v, want ErrInvalidArgument", quantity, err)
		}
	}
	if _, err := ledger.Attach("recipe-missing", "iron", 1); !errors.Is(err, impl.ErrRecipeNotFound) {
		t.Fatalf("unknown recipe error = %v, want ErrRecipeNotFound", err)
	}
	if got := len(ledger.Materials("recipe-a")); got != 2 {
		t.Fatalf("len(Materials()) = %d, want 2", got)
	}
	lineLimits := testLimits()
	lineLimits.MaxMaterialsPerRecipe = 2
	lineLedger := impl.NewCraftingRecipeLedger(lineLimits)
	openRecipe(t, lineLedger, "recipe-a", 1)
	attachMaterial(t, lineLedger, "recipe-a", "iron", 1)
	attachMaterial(t, lineLedger, "recipe-a", "coal", 1)
	if _, err := lineLedger.Attach("recipe-a", "gold", 1); !errors.Is(err, impl.ErrMaterialCap) {
		t.Fatalf("material over line capacity error = %v, want ErrMaterialCap", err)
	}
}

func TestCommitRejectsDuplicateBatchAndOversize(t *testing.T) {
	ledger := newTestLedger()
	openRecipe(t, ledger, "recipe-a", 1)
	commitBatch(t, ledger, "recipe-a", 1, 30)
	if _, err := ledger.Commit("recipe-a", 1, 5); !errors.Is(err, impl.ErrBatchExists) {
		t.Fatalf("duplicate batch error = %v, want ErrBatchExists", err)
	}
	if _, err := ledger.Commit("recipe-a", 2, 300); !errors.Is(err, impl.ErrBatchTooLarge) {
		t.Fatalf("oversize batch error = %v, want ErrBatchTooLarge", err)
	}
	if _, err := ledger.Commit("recipe-a", 2, 200); !errors.Is(err, impl.ErrUnitsExhausted) {
		t.Fatalf("over quota error = %v, want ErrUnitsExhausted", err)
	}
	if _, err := ledger.Commit("recipe-a", 2, 0); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero unit error = %v, want ErrInvalidArgument", err)
	}
	if _, err := ledger.Commit("recipe-missing", 3, 1); !errors.Is(err, impl.ErrRecipeNotFound) {
		t.Fatalf("unknown recipe error = %v, want ErrRecipeNotFound", err)
	}
	if got := ledger.Remaining("recipe-a"); got != 170 {
		t.Fatalf("Remaining() after rejections = %d, want 170", got)
	}
	if err := ledger.Rollback("recipe-a", 9); !errors.Is(err, impl.ErrBatchNotFound) {
		t.Fatalf("unknown batch rollback error = %v, want ErrBatchNotFound", err)
	}
}

func TestRetireWritesTombstoneAndPrunes(t *testing.T) {
	ledger := newTestLedger()
	openRecipe(t, ledger, "recipe-a", 1)
	attachMaterial(t, ledger, "recipe-a", "iron", 6)
	commitBatch(t, ledger, "recipe-a", 1, 20)
	if err := ledger.Retire("recipe-a"); !errors.Is(err, impl.ErrRecipeBusy) {
		t.Fatalf("retire with a committed batch error = %v, want ErrRecipeBusy", err)
	}
	if err := ledger.Rollback("recipe-a", 1); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if err := ledger.Retire("recipe-a"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if !ledger.Retired("recipe-a") {
		t.Fatalf("Retired() = false, want true")
	}
	if view, ok := ledger.Recipe("recipe-a"); !ok || !view.Retired || view.Materials != 0 || view.Units != 0 {
		t.Fatalf("Recipe() = %+v/%v, want a clean retired recipe", view, ok)
	}
	tombstone, ok := ledger.Tombstone("recipe-a")
	if !ok || tombstone.ID != "recipe-a" || tombstone.Generation != 1 ||
		tombstone.Materials != 1 || tombstone.MaterialUnits != 6 || tombstone.Units != 0 {
		t.Fatalf("Tombstone() = %+v/%v, want one material line of six units and no products", tombstone, ok)
	}
	if found := ledger.Lookup("iron"); len(found) != 0 {
		t.Fatalf("Lookup() = %+v, want retired recipes removed from the index", found)
	}
	if _, err := ledger.Commit("recipe-a", 2, 1); !errors.Is(err, impl.ErrRecipeRetired) {
		t.Fatalf("commit after retire error = %v, want ErrRecipeRetired", err)
	}
	if _, err := ledger.Attach("recipe-a", "coal", 1); !errors.Is(err, impl.ErrRecipeRetired) {
		t.Fatalf("attach after retire error = %v, want ErrRecipeRetired", err)
	}
	for _, id := range []string{"recipe-b", "recipe-c"} {
		openRecipe(t, ledger, id, 1)
		if err := ledger.Retire(id); err != nil {
			t.Fatalf("Retire(%q) failed: %v", id, err)
		}
	}
	if got := len(ledger.Tombstones()); got != 3 {
		t.Fatalf("len(Tombstones()) = %d, want 3", got)
	}
	if got := ledger.PruneTombstones(2); got != 1 {
		t.Fatalf("PruneTombstones(2) = %d, want 1", got)
	}
	if got := len(ledger.Tombstones()); got != 2 {
		t.Fatalf("len(Tombstones()) = %d, want 2", got)
	}
	if _, ok := ledger.Tombstone("recipe-a"); ok {
		t.Fatalf("Tombstone() still reports the pruned recipe")
	}
	if got := ledger.PruneTombstones(0); got != 2 {
		t.Fatalf("PruneTombstones(0) = %d, want 2", got)
	}
	if got := ledger.TombstoneBytes(); got < 0 {
		t.Fatalf("TombstoneBytes() = %d, want a non-negative byte count", got)
	}
}

// Quotas.

func TestRecipeQuotaRejectsExtraRecipe(t *testing.T) {
	limits := testLimits()
	limits.MaxRecipes = 2
	ledger := impl.NewCraftingRecipeLedger(limits)
	openRecipe(t, ledger, "recipe-a", 1)
	openRecipe(t, ledger, "recipe-b", 1)
	if _, err := ledger.Open("recipe-c", 1); !errors.Is(err, impl.ErrRecipeCap) {
		t.Fatalf("recipe over capacity error = %v, want ErrRecipeCap", err)
	}
	if got := len(ledger.RecipeIDs()); got != 2 {
		t.Fatalf("len(RecipeIDs()) = %d, want 2", got)
	}
	if err := ledger.Retire("recipe-a"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	openRecipe(t, ledger, "recipe-d", 1)
	if got := len(ledger.RecipeIDs()); got != 2 {
		t.Fatalf("len(RecipeIDs()) = %d, want 2 active recipes after a retirement", got)
	}
}

// Export and load.

func TestExportLoadRoundTripRestoresLedger(t *testing.T) {
	ledger := newTestLedger()
	openRecipe(t, ledger, "recipe-a", 1)
	attachMaterial(t, ledger, "recipe-a", "iron", 6)
	attachMaterial(t, ledger, "recipe-a", "coal", 3)
	commitBatch(t, ledger, "recipe-a", 5, 25)
	openRecipe(t, ledger, "recipe-b", 1)
	attachMaterial(t, ledger, "recipe-b", "leather", 2)
	if err := ledger.Retire("recipe-b"); err != nil {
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
	restored := impl.NewCraftingRecipeLedger(testLimits())
	if err := restored.LoadLedger(snapshot); err != nil {
		t.Fatalf("LoadLedger failed: %v", err)
	}
	if got := restored.Limits(); got != testLimits() {
		t.Fatalf("restored Limits() = %+v, want %+v", got, testLimits())
	}
	if view, ok := restored.Recipe("recipe-a"); !ok || view.Generation != 1 ||
		view.Materials != 2 || view.MaterialUnits != 9 || view.Units != 25 || view.Batches != 1 {
		t.Fatalf("restored Recipe() = %+v/%v, want two material lines and one batch of twenty-five units", view, ok)
	}
	materials := restored.Materials("recipe-a")
	if len(materials) != 2 || materials[0].Material != "iron" || materials[1].Material != "coal" {
		t.Fatalf("restored Materials() = %+v, want iron then coal", materials)
	}
	if found := restored.Lookup("iron"); len(found) != 1 || found[0] != "recipe-a" {
		t.Fatalf("restored Lookup(iron) = %+v, want [recipe-a]", found)
	}
	if tombstones := restored.Tombstones(); len(tombstones) != 1 || tombstones[0] != "recipe-b" {
		t.Fatalf("restored Tombstones() = %+v, want [recipe-b]", tombstones)
	}
	if stats := restored.Stats(); stats.Recipes != 1 || stats.Units != 25 || stats.Tombstones != 1 {
		t.Fatalf("restored stats = %+v, want one recipe, twenty-five units and one tombstone", stats)
	}
	commitBatch(t, restored, "recipe-a", 6, 15)
	if got := restored.Remaining("recipe-a"); got != 160 {
		t.Fatalf("Remaining() after restore and commit = %d, want 160", got)
	}
}

func TestLoadRejectsMalformedAndKeepsState(t *testing.T) {
	ledger := newTestLedger()
	openRecipe(t, ledger, "recipe-a", 1)
	attachMaterial(t, ledger, "recipe-a", "iron", 4)
	commitBatch(t, ledger, "recipe-a", 2, 12)
	if err := ledger.LoadLedger(impl.RecipeSnapshot{}); !errors.Is(err, impl.ErrBadSnapshot) {
		t.Fatalf("empty snapshot error = %v, want ErrBadSnapshot", err)
	}
	if got := ledger.Remaining("recipe-a"); got != 188 {
		t.Fatalf("Remaining() after rejected load = %d, want 188", got)
	}
	if view, ok := ledger.Recipe("recipe-a"); !ok || view.Units != 12 || view.Batches != 1 {
		t.Fatalf("Recipe() after rejected load = %+v/%v, want one batch of twelve units", view, ok)
	}
	if found := ledger.Lookup("iron"); len(found) != 1 {
		t.Fatalf("Lookup(iron) after rejected load = %+v, want one recipe", found)
	}
	if got := len(ledger.RecipeIDs()); got != 1 {
		t.Fatalf("len(RecipeIDs()) after rejected load = %d, want 1", got)
	}
}

// Concurrency.

func TestConcurrentCommitDifferentRecipes(t *testing.T) {
	ledger := newTestLedger()
	const workers = 8
	var wg sync.WaitGroup
	errs := make([]error, workers)
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func(i int) {
			defer wg.Done()
			id := recipeID(i)
			if _, err := ledger.Open(id, 1); err != nil {
				errs[i] = err
				return
			}
			if _, err := ledger.Attach(id, "iron", 1); err != nil {
				errs[i] = err
				return
			}
			_, errs[i] = ledger.Commit(id, 1, 10)
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("recipe %d failed: %v", i, err)
		}
	}
	if stats := ledger.Stats(); stats.Batches != workers || stats.Units != workers*10 || stats.Materials != workers {
		t.Fatalf("stats = %+v, want %d batches holding %d units", stats, workers, workers*10)
	}
	for i := 0; i < workers; i++ {
		view, ok := ledger.Recipe(recipeID(i))
		if !ok || view.Units != 10 || view.Batches != 1 {
			t.Fatalf("recipe %s = %+v/%v, want one batch of ten units", recipeID(i), view, ok)
		}
	}
}

func recipeID(i int) string {
	return "recipe-" + string(rune('a'+i))
}
