package task

import (
	"errors"
	"sync"
	"testing"

	impl "gsb/batch70-go-game-ability-cooldown-ledger"
)

func testCooldownLimits() impl.CooldownLimits {
	return impl.CooldownLimits{
		MaxAbilities:          8,
		MaxChargesPerAbility:  4,
		MaxCapacityPerAbility: 1000,
		MaxBatchSize:          64,
		MaxOutstandingBatch:   16,
		MaxTombstones:         8,
	}
}

func newTestLedger() *impl.AbilityCooldownLedger {
	return impl.NewAbilityCooldownLedger(testCooldownLimits())
}

func openAbility(t *testing.T, ledger *impl.AbilityCooldownLedger, id string, generation uint64, capacity int) impl.AbilityView {
	t.Helper()
	view, err := ledger.Open(id, generation, capacity)
	if err != nil {
		t.Fatalf("Open(%q, %d, %d) failed: %v", id, generation, capacity, err)
	}
	return view
}

func attachCharge(t *testing.T, ledger *impl.AbilityCooldownLedger, id, charge string, weight int) impl.ChargeView {
	t.Helper()
	view, err := ledger.Attach(id, charge, weight)
	if err != nil {
		t.Fatalf("Attach(%q, %q, %d) failed: %v", id, charge, weight, err)
	}
	return view
}

func commitCast(t *testing.T, ledger *impl.AbilityCooldownLedger, id, charge string, batch uint64, count int) impl.CastView {
	t.Helper()
	sealed, err := ledger.Commit(id, charge, batch, count)
	if err != nil {
		t.Fatalf("Commit(%q, %q, %d, %d) failed: %v", id, charge, batch, count, err)
	}
	return sealed
}

// Construction and limits.

func TestNewLedgerStartsEmptyAndOpensAbility(t *testing.T) {
	ledger := newTestLedger()
	if got := len(ledger.AbilityIDs()); got != 0 {
		t.Fatalf("len(AbilityIDs()) = %d, want 0", got)
	}
	if got := ledger.Spent("ability-a"); got != 0 {
		t.Fatalf("Spent() = %d, want 0", got)
	}
	view := openAbility(t, ledger, "ability-a", 1, 40)
	if view.ID != "ability-a" || view.Generation != 1 || view.Capacity != 40 || view.Spent != 0 || view.Charges != 0 || view.Retired {
		t.Fatalf("ability view = %+v, want generation 1 with a capacity of 40", view)
	}
	if got := ledger.Generation("ability-a"); got != 1 {
		t.Fatalf("Generation() = %d, want 1", got)
	}
	if got := ledger.Remaining("ability-a"); got != 40 {
		t.Fatalf("Remaining() = %d, want 40", got)
	}
	if stats := ledger.Stats(); stats.Abilities != 1 || stats.Spent != 0 || stats.Sealed != 0 {
		t.Fatalf("stats = %+v, want one ability with no casts", stats)
	}
}

func TestApplyLimitsReplacesAndRejectsInvalid(t *testing.T) {
	ledger := newTestLedger()
	limits := impl.CooldownLimits{
		MaxAbilities:          3,
		MaxChargesPerAbility:  2,
		MaxCapacityPerAbility: 50,
		MaxBatchSize:          8,
		MaxOutstandingBatch:   4,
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
	cases := []impl.CooldownLimits{
		{MaxAbilities: 0, MaxChargesPerAbility: 2, MaxCapacityPerAbility: 50, MaxBatchSize: 8, MaxOutstandingBatch: 4, MaxTombstones: 2},
		{MaxAbilities: 3, MaxChargesPerAbility: 0, MaxCapacityPerAbility: 50, MaxBatchSize: 8, MaxOutstandingBatch: 4, MaxTombstones: 2},
		{MaxAbilities: 3, MaxChargesPerAbility: 2, MaxCapacityPerAbility: 0, MaxBatchSize: 8, MaxOutstandingBatch: 4, MaxTombstones: 2},
		{MaxAbilities: 3, MaxChargesPerAbility: 2, MaxCapacityPerAbility: 50, MaxBatchSize: 0, MaxOutstandingBatch: 4, MaxTombstones: 2},
		{MaxAbilities: 3, MaxChargesPerAbility: 2, MaxCapacityPerAbility: 50, MaxBatchSize: 8, MaxOutstandingBatch: 0, MaxTombstones: 2},
		{MaxAbilities: 3, MaxChargesPerAbility: 2, MaxCapacityPerAbility: 50, MaxBatchSize: 8, MaxOutstandingBatch: 4, MaxTombstones: 0},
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

func TestOpenRegistersAbilityCapacity(t *testing.T) {
	ledger := newTestLedger()
	view := openAbility(t, ledger, "ability-a", 1, 60)
	if view.ID != "ability-a" || view.Generation != 1 || view.Capacity != 60 || view.Spent != 0 || view.Charges != 0 || view.Retired {
		t.Fatalf("ability view = %+v, want generation 1 with a capacity of 60", view)
	}
	if stored, ok := ledger.Ability("ability-a"); !ok || stored.Capacity != 60 || stored.Generation != 1 {
		t.Fatalf("Ability() = %+v/%v, want the registered ability", stored, ok)
	}
	if got := ledger.Generation("ability-a"); got != 1 {
		t.Fatalf("Generation() = %d, want 1", got)
	}
	if stats := ledger.Stats(); stats.Abilities != 1 || stats.Charges != 0 || stats.Spent != 0 {
		t.Fatalf("stats = %+v, want one ability without charges", stats)
	}
}

func TestAttachRegistersChargeWeight(t *testing.T) {
	ledger := newTestLedger()
	openAbility(t, ledger, "ability-a", 1, 60)
	view := attachCharge(t, ledger, "ability-a", "fireball", 3)
	if view.Ability != "ability-a" || view.Charge != "fireball" || view.Weight != 3 || view.Generation != 1 {
		t.Fatalf("charge = %+v, want fireball with weight 3", view)
	}
	if got := ledger.ChargeWeight("ability-a", "fireball"); got != 3 {
		t.Fatalf("ChargeWeight() = %d, want 3", got)
	}
	if stored, ok := ledger.Charge("ability-a", "fireball"); !ok || stored.Weight != 3 {
		t.Fatalf("Charge() = %+v/%v, want the attached charge", stored, ok)
	}
	if charges := ledger.Charges("ability-a"); len(charges) != 1 || charges[0].Charge != "fireball" {
		t.Fatalf("Charges() = %+v, want one fireball charge", charges)
	}
	if stats := ledger.Stats(); stats.Charges != 1 {
		t.Fatalf("stats = %+v, want one charge", stats)
	}
}

func TestCommitSealsCastAndConsumesCooldown(t *testing.T) {
	ledger := newTestLedger()
	openAbility(t, ledger, "ability-a", 1, 100)
	attachCharge(t, ledger, "ability-a", "fireball", 3)
	sealed := commitCast(t, ledger, "ability-a", "fireball", 7, 5)
	if sealed.Ability != "ability-a" || sealed.Charge != "fireball" || sealed.Batch != 7 || sealed.Count != 5 || sealed.Cost != 15 || sealed.Generation != 1 {
		t.Fatalf("cast = %+v, want five fireball casts costing 15", sealed)
	}
	if got := ledger.Spent("ability-a"); got != 15 {
		t.Fatalf("Spent() = %d, want 15", got)
	}
	if got := ledger.Remaining("ability-a"); got != 85 {
		t.Fatalf("Remaining() = %d, want 85", got)
	}
	if got := ledger.Outstanding("ability-a"); got != 1 {
		t.Fatalf("Outstanding() = %d, want 1", got)
	}
	if stored, ok := ledger.Cast("ability-a", 7); !ok || stored.Cost != 15 {
		t.Fatalf("Cast() = %+v/%v, want the sealed batch", stored, ok)
	}
	if casts := ledger.Casts("ability-a"); len(casts) != 1 || casts[0].Batch != 7 {
		t.Fatalf("Casts() = %+v, want batch 7", casts)
	}
	if stats := ledger.Stats(); stats.Sealed != 1 || stats.Spent != 15 {
		t.Fatalf("stats = %+v, want one sealed batch holding 15", stats)
	}
}

func TestRollbackReturnsCooldown(t *testing.T) {
	ledger := newTestLedger()
	openAbility(t, ledger, "ability-a", 1, 100)
	attachCharge(t, ledger, "ability-a", "fireball", 2)
	commitCast(t, ledger, "ability-a", "fireball", 4, 6)
	if err := ledger.Rollback("ability-a", 4); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if _, ok := ledger.Cast("ability-a", 4); ok {
		t.Fatalf("Cast() still reports the rolled back batch")
	}
	if got := ledger.Spent("ability-a"); got != 0 {
		t.Fatalf("Spent() = %d, want 0", got)
	}
	if got := ledger.Remaining("ability-a"); got != 100 {
		t.Fatalf("Remaining() = %d, want 100", got)
	}
	if got := ledger.Outstanding("ability-a"); got != 0 {
		t.Fatalf("Outstanding() = %d, want 0", got)
	}
	if stats := ledger.Stats(); stats.RolledBack != 1 || stats.Sealed != 1 {
		t.Fatalf("stats = %+v, want one rollback after one seal", stats)
	}
}

// Rejections.

func TestOpenRejectsStaleAndDuplicateGeneration(t *testing.T) {
	ledger := newTestLedger()
	openAbility(t, ledger, "ability-a", 1, 50)
	if _, err := ledger.Open("ability-a", 1, 50); !errors.Is(err, impl.ErrAbilityExists) {
		t.Fatalf("duplicate generation error = %v, want ErrAbilityExists", err)
	}
	if _, err := ledger.Open("ability-a", 0, 50); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero generation error = %v, want ErrInvalidArgument", err)
	}
	next := openAbility(t, ledger, "ability-a", 2, 60)
	if next.Generation != 2 {
		t.Fatalf("next generation = %d, want 2", next.Generation)
	}
	if _, err := ledger.Open("ability-a", 1, 50); !errors.Is(err, impl.ErrStaleGeneration) {
		t.Fatalf("stale generation error = %v, want ErrStaleGeneration", err)
	}
}

func TestAttachRejectsDuplicateAndZeroWeight(t *testing.T) {
	ledger := newTestLedger()
	openAbility(t, ledger, "ability-a", 1, 60)
	attachCharge(t, ledger, "ability-a", "fireball", 2)
	if _, err := ledger.Attach("ability-a", "fireball", 2); !errors.Is(err, impl.ErrChargeExists) {
		t.Fatalf("duplicate charge error = %v, want ErrChargeExists", err)
	}
	if _, err := ledger.Attach("ability-a", "frost", 0); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero weight error = %v, want ErrInvalidArgument", err)
	}
	if _, err := ledger.Attach("ability-missing", "fireball", 1); !errors.Is(err, impl.ErrAbilityNotFound) {
		t.Fatalf("unknown ability error = %v, want ErrAbilityNotFound", err)
	}
	if charges := ledger.Charges("ability-a"); len(charges) != 1 {
		t.Fatalf("Charges() = %+v, want one charge", charges)
	}
}

func TestCommitRejectsDuplicateAndExhausted(t *testing.T) {
	ledger := newTestLedger()
	openAbility(t, ledger, "ability-a", 1, 10)
	attachCharge(t, ledger, "ability-a", "fireball", 2)
	commitCast(t, ledger, "ability-a", "fireball", 1, 5)
	if _, err := ledger.Commit("ability-a", "fireball", 1, 5); !errors.Is(err, impl.ErrBatchExists) {
		t.Fatalf("duplicate batch error = %v, want ErrBatchExists", err)
	}
	if _, err := ledger.Commit("ability-a", "fireball", 2, 1); !errors.Is(err, impl.ErrCooldownExhausted) {
		t.Fatalf("exhausted cooldown error = %v, want ErrCooldownExhausted", err)
	}
	if got := ledger.Spent("ability-a"); got != 10 {
		t.Fatalf("Spent() after rejections = %d, want 10", got)
	}
	if got := ledger.Outstanding("ability-a"); got != 1 {
		t.Fatalf("Outstanding() after rejections = %d, want 1", got)
	}
	if stats := ledger.Stats(); stats.Sealed != 1 || stats.Rejected == 0 {
		t.Fatalf("stats = %+v, want one seal and recorded rejections", stats)
	}
}

// Quotas.

func TestAbilityQuotaRejectsExtraAbility(t *testing.T) {
	limits := testCooldownLimits()
	limits.MaxAbilities = 2
	ledger := impl.NewAbilityCooldownLedger(limits)
	openAbility(t, ledger, "ability-a", 1, 20)
	openAbility(t, ledger, "ability-b", 1, 20)
	if _, err := ledger.Open("ability-c", 1, 20); !errors.Is(err, impl.ErrAbilityCap) {
		t.Fatalf("ability over capacity error = %v, want ErrAbilityCap", err)
	}
	if got := len(ledger.AbilityIDs()); got != 2 {
		t.Fatalf("len(AbilityIDs()) = %d, want 2", got)
	}
}

func TestChargeAndBatchQuotaRejectsExtra(t *testing.T) {
	limits := testCooldownLimits()
	limits.MaxChargesPerAbility = 2
	limits.MaxOutstandingBatch = 2
	ledger := impl.NewAbilityCooldownLedger(limits)
	openAbility(t, ledger, "ability-a", 1, 100)
	attachCharge(t, ledger, "ability-a", "fireball", 1)
	attachCharge(t, ledger, "ability-a", "frost", 1)
	if _, err := ledger.Attach("ability-a", "arcane", 1); !errors.Is(err, impl.ErrChargeCap) {
		t.Fatalf("charge over capacity error = %v, want ErrChargeCap", err)
	}
	commitCast(t, ledger, "ability-a", "fireball", 1, 1)
	commitCast(t, ledger, "ability-a", "frost", 2, 1)
	if _, err := ledger.Commit("ability-a", "fireball", 3, 1); !errors.Is(err, impl.ErrBatchCap) {
		t.Fatalf("batch over capacity error = %v, want ErrBatchCap", err)
	}
	if got := ledger.Outstanding("ability-a"); got != 2 {
		t.Fatalf("Outstanding() = %d, want 2", got)
	}
}

// Concurrency.

func TestConcurrentCommitDifferentBatches(t *testing.T) {
	ledger := newTestLedger()
	openAbility(t, ledger, "ability-a", 1, 1000)
	attachCharge(t, ledger, "ability-a", "fireball", 1)
	const workers = 8
	var wg sync.WaitGroup
	errs := make([]error, workers)
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func(i int) {
			defer wg.Done()
			_, errs[i] = ledger.Commit("ability-a", "fireball", uint64(i+1), 1)
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("batch %d failed: %v", i, err)
		}
	}
	if got := ledger.Spent("ability-a"); got != workers {
		t.Fatalf("Spent() = %d, want %d", got, workers)
	}
	if got := ledger.Outstanding("ability-a"); got != workers {
		t.Fatalf("Outstanding() = %d, want %d", got, workers)
	}
	if stats := ledger.Stats(); stats.Sealed != workers {
		t.Fatalf("stats = %+v, want %d seals", stats, workers)
	}
	for i := 0; i < workers; i++ {
		if _, ok := ledger.Cast("ability-a", uint64(i+1)); !ok {
			t.Fatalf("batch %d missing from the ledger", i+1)
		}
	}
}
