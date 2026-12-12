package task

import (
	"errors"
	"testing"

	impl "gsb/batch70-go-game-achievement-progress-ledger"
)

// Generation and tombstone lifecycle.

func TestOpenNextGenerationClearsProgress(t *testing.T) {
	ledger := newTestLedger()
	openAchievement(t, ledger, "achievement-a", 1, 50)
	attachPlayer(t, ledger, "achievement-a", "player-a")
	commitDelta(t, ledger, "achievement-a", "player-a", 61, 20)
	next := openAchievement(t, ledger, "achievement-a", 2, 80)
	if next.Generation != 2 || next.Target != 80 || next.Players != 0 || next.Retired {
		t.Fatalf("achievement view = %+v, want generation 2 with a target of 80 and no players", next)
	}
	if got := ledger.Generation("achievement-a"); got != 2 {
		t.Fatalf("Generation() = %d, want 2", got)
	}
	if _, ok := ledger.Progress("achievement-a", "player-a"); ok {
		t.Fatalf("Progress() still reports a record of the old generation")
	}
	if found := ledger.Lookup("player-a"); len(found) != 0 {
		t.Fatalf("Lookup(player-a) = %+v, want the old record removed", found)
	}
	if stats := ledger.Stats(); stats.Players != 0 || stats.Progress != 0 {
		t.Fatalf("stats = %+v, want a clean generation", stats)
	}
	attachPlayer(t, ledger, "achievement-a", "player-a")
	commitDelta(t, ledger, "achievement-a", "player-a", 62, 10)
	if stored, ok := ledger.Progress("achievement-a", "player-a"); !ok || stored.Progress != 10 || stored.Generation != 2 {
		t.Fatalf("Progress() = %+v/%v, want ten points of generation 2", stored, ok)
	}
}

func TestRetireWritesTombstoneAndPrune(t *testing.T) {
	ledger := newTestLedger()
	openAchievement(t, ledger, "achievement-a", 1, 30)
	attachPlayer(t, ledger, "achievement-a", "player-a")
	commitDelta(t, ledger, "achievement-a", "player-a", 71, 10)
	if err := ledger.Retire("achievement-a"); !errors.Is(err, impl.ErrAchievementBusy) {
		t.Fatalf("retire with progress error = %v, want ErrAchievementBusy", err)
	}
	if err := ledger.Rollback("achievement-a", "player-a", 71); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if err := ledger.Retire("achievement-a"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if !ledger.Retired("achievement-a") {
		t.Fatalf("Retired() = false, want true")
	}
	if view, ok := ledger.Achievement("achievement-a"); !ok || !view.Retired || view.Players != 0 {
		t.Fatalf("Achievement() = %+v/%v, want a clean retired achievement", view, ok)
	}
	tombstone, ok := ledger.Tombstone("achievement-a")
	if !ok || tombstone.ID != "achievement-a" || tombstone.Generation != 1 || tombstone.Progress != 0 {
		t.Fatalf("Tombstone() = %+v/%v, want a clean tombstone of generation 1", tombstone, ok)
	}
	if _, err := ledger.Commit("achievement-a", "player-a", 72, 1); !errors.Is(err, impl.ErrAchievementRetired) {
		t.Fatalf("commit after retire error = %v, want ErrAchievementRetired", err)
	}
	if err := ledger.Retire("achievement-a"); !errors.Is(err, impl.ErrAchievementRetired) {
		t.Fatalf("second retire error = %v, want ErrAchievementRetired", err)
	}
	for _, id := range []string{"achievement-b", "achievement-c"} {
		openAchievement(t, ledger, id, 1, 20)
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
	if _, ok := ledger.Tombstone("achievement-a"); ok {
		t.Fatalf("Tombstone() still reports the pruned achievement")
	}
	if got := ledger.PruneTombstones(0); got != 2 {
		t.Fatalf("PruneTombstones(0) = %d, want 2", got)
	}
}

// Rejections.

func TestOpenRejectsStaleAndDuplicateGeneration(t *testing.T) {
	ledger := newTestLedger()
	openAchievement(t, ledger, "achievement-a", 1, 50)
	if _, err := ledger.Open("achievement-a", 1, 50); !errors.Is(err, impl.ErrAchievementExists) {
		t.Fatalf("duplicate generation error = %v, want ErrAchievementExists", err)
	}
	if _, err := ledger.Open("achievement-a", 0, 50); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero generation error = %v, want ErrInvalidArgument", err)
	}
	if _, err := ledger.Open("achievement-a", 2, 0); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero target error = %v, want ErrInvalidArgument", err)
	}
	next := openAchievement(t, ledger, "achievement-a", 2, 70)
	if next.Generation != 2 || next.Target != 70 {
		t.Fatalf("next generation = %+v, want generation 2 with a target of 70", next)
	}
	if _, err := ledger.Open("achievement-a", 1, 50); !errors.Is(err, impl.ErrStaleGeneration) {
		t.Fatalf("stale generation error = %v, want ErrStaleGeneration", err)
	}
}

// Export and load.

func TestExportLoadRoundTripRestoresLedger(t *testing.T) {
	ledger := newTestLedger()
	openAchievement(t, ledger, "achievement-a", 1, 60)
	attachPlayer(t, ledger, "achievement-a", "player-a")
	commitDelta(t, ledger, "achievement-a", "player-a", 81, 20)
	commitDelta(t, ledger, "achievement-a", "player-a", 82, 40)
	openAchievement(t, ledger, "achievement-b", 1, 30)
	attachPlayer(t, ledger, "achievement-b", "player-b")
	if err := ledger.Retire("achievement-b"); err != nil {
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
	restored := impl.NewAchievementLedger(testLimits())
	if err := restored.LoadLedger(snapshot); err != nil {
		t.Fatalf("LoadLedger failed: %v", err)
	}
	if got := restored.Limits(); got != testLimits() {
		t.Fatalf("restored Limits() = %+v, want %+v", got, testLimits())
	}
	if got := restored.Generation("achievement-a"); got != 1 {
		t.Fatalf("restored Generation() = %d, want 1", got)
	}
	if view, ok := restored.Progress("achievement-a", "player-a"); !ok || view.Progress != 60 || view.Events != 2 || !view.Milestone {
		t.Fatalf("restored Progress() = %+v/%v, want sixty points over two events with a milestone", view, ok)
	}
	if milestone, ok := restored.Milestone("achievement-a", "player-a"); !ok || milestone.Progress != 60 || milestone.Seq == 0 {
		t.Fatalf("restored Milestone() = %+v/%v, want the sealed milestone", milestone, ok)
	}
	if got := restored.Remaining("achievement-a", "player-a"); got != 0 {
		t.Fatalf("restored Remaining() = %d, want 0", got)
	}
	if got := restored.Outstanding("achievement-a", "player-a"); got != 2 {
		t.Fatalf("restored Outstanding() = %d, want 2", got)
	}
	if tombstones := restored.Tombstones(); len(tombstones) != 1 || tombstones[0] != "achievement-b" {
		t.Fatalf("restored Tombstones() = %+v, want [achievement-b]", tombstones)
	}
	if stats := restored.Stats(); stats.Progress != 60 || stats.Milestones != 1 || stats.Tombstones != 1 {
		t.Fatalf("restored stats = %+v, want sixty points, one milestone and one tombstone", stats)
	}
}

func TestLoadLedgerRejectsMalformedAndKeepsState(t *testing.T) {
	ledger := newTestLedger()
	openAchievement(t, ledger, "achievement-a", 1, 40)
	attachPlayer(t, ledger, "achievement-a", "player-a")
	commitDelta(t, ledger, "achievement-a", "player-a", 91, 12)
	if err := ledger.LoadLedger(impl.LedgerSnapshot{}); !errors.Is(err, impl.ErrBadSnapshot) {
		t.Fatalf("empty snapshot error = %v, want ErrBadSnapshot", err)
	}
	if stored, ok := ledger.Progress("achievement-a", "player-a"); !ok || stored.Progress != 12 {
		t.Fatalf("Progress() after rejected load = %+v/%v, want twelve points", stored, ok)
	}
	if got := ledger.Outstanding("achievement-a", "player-a"); got != 1 {
		t.Fatalf("Outstanding() after rejected load = %d, want 1", got)
	}
	if got := len(ledger.AchievementIDs()); got != 1 {
		t.Fatalf("len(AchievementIDs()) after rejected load = %d, want 1", got)
	}
}

// Index queries.

func TestLookupReturnsPlayerAchievements(t *testing.T) {
	ledger := newTestLedger()
	openAchievement(t, ledger, "achievement-a", 1, 40)
	openAchievement(t, ledger, "achievement-b", 1, 20)
	attachPlayer(t, ledger, "achievement-a", "player-a")
	attachPlayer(t, ledger, "achievement-b", "player-a")
	attachPlayer(t, ledger, "achievement-a", "player-b")
	if found := ledger.Lookup("player-a"); len(found) != 2 {
		t.Fatalf("Lookup(player-a) = %+v, want two achievements", found)
	}
	if found := ledger.Lookup("player-b"); len(found) != 1 || found[0] != "achievement-a" {
		t.Fatalf("Lookup(player-b) = %+v, want [achievement-a]", found)
	}
	if err := ledger.Retire("achievement-b"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if found := ledger.Lookup("player-a"); len(found) != 1 || found[0] != "achievement-a" {
		t.Fatalf("Lookup(player-a) after retire = %+v, want [achievement-a]", found)
	}
}
