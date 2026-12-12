package task

import (
	"errors"
	"testing"

	impl "gsb/batch70-go-game-ability-cooldown-ledger"
)

// Generation, tombstone, export and load.

func TestOpenNextGenerationClearsOutstanding(t *testing.T) {
	ledger := newTestLedger()
	openAbility(t, ledger, "ability-a", 1, 50)
	attachCharge(t, ledger, "ability-a", "fireball", 1)
	commitCast(t, ledger, "ability-a", "fireball", 1, 5)
	commitCast(t, ledger, "ability-a", "fireball", 2, 5)
	if got := ledger.Spent("ability-a"); got != 10 {
		t.Fatalf("Spent() = %d, want 10", got)
	}
	next := openAbility(t, ledger, "ability-a", 2, 80)
	if next.Generation != 2 || next.Capacity != 80 || next.Spent != 0 || next.Charges != 1 {
		t.Fatalf("ability view = %+v, want generation 2 with a capacity of 80 and one charge", next)
	}
	if got := ledger.Spent("ability-a"); got != 0 {
		t.Fatalf("Spent() after the switch = %d, want 0", got)
	}
	if got := ledger.Remaining("ability-a"); got != 80 {
		t.Fatalf("Remaining() after the switch = %d, want 80", got)
	}
	if got := ledger.Outstanding("ability-a"); got != 0 {
		t.Fatalf("Outstanding() after the switch = %d, want 0", got)
	}
	if _, ok := ledger.Cast("ability-a", 1); ok {
		t.Fatalf("Cast() still reports a batch of the old generation")
	}
	if charges := ledger.Charges("ability-a"); len(charges) != 1 {
		t.Fatalf("Charges() = %+v, want the charge to survive the switch", charges)
	}
	commitCast(t, ledger, "ability-a", "fireball", 3, 4)
	if got := ledger.Remaining("ability-a"); got != 76 {
		t.Fatalf("Remaining() = %d, want 76", got)
	}
}

func TestRetireWritesTombstoneAndPrune(t *testing.T) {
	ledger := newTestLedger()
	openAbility(t, ledger, "ability-a", 1, 20)
	attachCharge(t, ledger, "ability-a", "fireball", 1)
	commitCast(t, ledger, "ability-a", "fireball", 1, 2)
	if err := ledger.Retire("ability-a"); !errors.Is(err, impl.ErrCooldownBusy) {
		t.Fatalf("retire with sealed batches error = %v, want ErrCooldownBusy", err)
	}
	if err := ledger.Rollback("ability-a", 1); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if err := ledger.Retire("ability-a"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if !ledger.Retired("ability-a") {
		t.Fatalf("Retired() = false, want true")
	}
	if view, ok := ledger.Ability("ability-a"); !ok || !view.Retired {
		t.Fatalf("Ability() = %+v/%v, want a retired ability", view, ok)
	}
	tombstone, ok := ledger.Tombstone("ability-a")
	if !ok || tombstone.ID != "ability-a" || tombstone.Generation != 1 || tombstone.Spent != 0 {
		t.Fatalf("Tombstone() = %+v/%v, want a clean tombstone of generation 1", tombstone, ok)
	}
	if got := len(ledger.Tombstones()); got != 1 {
		t.Fatalf("len(Tombstones()) = %d, want 1", got)
	}
	if _, err := ledger.Commit("ability-a", "fireball", 2, 1); !errors.Is(err, impl.ErrAbilityRetired) {
		t.Fatalf("commit after retire error = %v, want ErrAbilityRetired", err)
	}
	for _, id := range []string{"ability-b", "ability-c"} {
		openAbility(t, ledger, id, 1, 20)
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
	if _, ok := ledger.Tombstone("ability-a"); ok {
		t.Fatalf("Tombstone() still reports the pruned ability")
	}
	if got := ledger.PruneTombstones(0); got != 2 {
		t.Fatalf("PruneTombstones(0) = %d, want 2", got)
	}
	if got := len(ledger.Tombstones()); got != 0 {
		t.Fatalf("len(Tombstones()) = %d, want 0", got)
	}
}

func TestExportLoadRoundTripRestoresLedger(t *testing.T) {
	ledger := newTestLedger()
	openAbility(t, ledger, "ability-a", 1, 60)
	attachCharge(t, ledger, "ability-a", "fireball", 2)
	commitCast(t, ledger, "ability-a", "fireball", 5, 4)
	openAbility(t, ledger, "ability-b", 1, 30)
	attachCharge(t, ledger, "ability-b", "frost", 1)
	commitCast(t, ledger, "ability-b", "frost", 6, 3)
	if err := ledger.Rollback("ability-b", 6); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if err := ledger.Retire("ability-b"); err != nil {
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
	restored := impl.NewAbilityCooldownLedger(testCooldownLimits())
	if err := restored.LoadLedger(snapshot); err != nil {
		t.Fatalf("LoadLedger failed: %v", err)
	}
	if got := restored.Limits(); got != testCooldownLimits() {
		t.Fatalf("restored Limits() = %+v, want %+v", got, testCooldownLimits())
	}
	if got := restored.Generation("ability-a"); got != 1 {
		t.Fatalf("restored Generation() = %d, want 1", got)
	}
	if got := restored.Spent("ability-a"); got != 8 {
		t.Fatalf("restored Spent() = %d, want 8", got)
	}
	if got := restored.Remaining("ability-a"); got != 52 {
		t.Fatalf("restored Remaining() = %d, want 52", got)
	}
	if cast, ok := restored.Cast("ability-a", 5); !ok || cast.Cost != 8 {
		t.Fatalf("restored Cast() = %+v/%v, want the eight-point batch", cast, ok)
	}
	if tombstones := restored.Tombstones(); len(tombstones) != 1 || tombstones[0] != "ability-b" {
		t.Fatalf("restored Tombstones() = %+v, want [ability-b]", tombstones)
	}
	if stats := restored.Stats(); stats.Spent != 8 || stats.Tombstones != 1 {
		t.Fatalf("restored stats = %+v, want eight spent and one tombstone", stats)
	}
	commitCast(t, restored, "ability-a", "fireball", 7, 2)
	if got := restored.Spent("ability-a"); got != 12 {
		t.Fatalf("Spent() after restore and commit = %d, want 12", got)
	}
}

func TestLoadLedgerRejectsMalformedAndKeepsState(t *testing.T) {
	ledger := newTestLedger()
	openAbility(t, ledger, "ability-a", 1, 40)
	attachCharge(t, ledger, "ability-a", "fireball", 1)
	commitCast(t, ledger, "ability-a", "fireball", 1, 2)
	if err := ledger.LoadLedger(impl.CooldownSnapshot{}); !errors.Is(err, impl.ErrBadSnapshot) {
		t.Fatalf("empty snapshot error = %v, want ErrBadSnapshot", err)
	}
	if got := ledger.Spent("ability-a"); got != 2 {
		t.Fatalf("Spent() after rejected load = %d, want 2", got)
	}
	if _, ok := ledger.Cast("ability-a", 1); !ok {
		t.Fatalf("Cast() missing after rejected load")
	}
	if got := len(ledger.AbilityIDs()); got != 1 {
		t.Fatalf("len(AbilityIDs()) after rejected load = %d, want 1", got)
	}
}

func TestRetireReleasesCapacityAndTombstoneQuota(t *testing.T) {
	limits := testCooldownLimits()
	limits.MaxAbilities = 2
	limits.MaxTombstones = 1
	ledger := impl.NewAbilityCooldownLedger(limits)
	openAbility(t, ledger, "ability-a", 1, 20)
	openAbility(t, ledger, "ability-b", 1, 20)
	if _, err := ledger.Open("ability-c", 1, 20); !errors.Is(err, impl.ErrAbilityCap) {
		t.Fatalf("ability cap error = %v, want ErrAbilityCap", err)
	}
	if err := ledger.Retire("ability-a"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if got := len(ledger.AbilityIDs()); got != 1 {
		t.Fatalf("len(AbilityIDs()) after retire = %d, want 1", got)
	}
	openAbility(t, ledger, "ability-c", 1, 20)
	if err := ledger.Retire("ability-b"); !errors.Is(err, impl.ErrTombstoneCap) {
		t.Fatalf("tombstone over capacity error = %v, want ErrTombstoneCap", err)
	}
	if ledger.Retired("ability-b") {
		t.Fatalf("Retired() = true after a rejected retire")
	}
	if got := ledger.PruneTombstones(0); got != 1 {
		t.Fatalf("PruneTombstones(0) = %d, want 1", got)
	}
	if err := ledger.Retire("ability-b"); err != nil {
		t.Fatalf("Retire after pruning failed: %v", err)
	}
}

func TestRetireRejectsUnknownAndRetired(t *testing.T) {
	ledger := newTestLedger()
	if err := ledger.Retire("ability-missing"); !errors.Is(err, impl.ErrAbilityNotFound) {
		t.Fatalf("unknown retire error = %v, want ErrAbilityNotFound", err)
	}
	openAbility(t, ledger, "ability-a", 1, 20)
	if err := ledger.Retire("ability-a"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if err := ledger.Retire("ability-a"); !errors.Is(err, impl.ErrAbilityRetired) {
		t.Fatalf("repeated retire error = %v, want ErrAbilityRetired", err)
	}
	if got := len(ledger.Tombstones()); got != 1 {
		t.Fatalf("len(Tombstones()) = %d, want 1", got)
	}
}
