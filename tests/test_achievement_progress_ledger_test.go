package task

import (
	"errors"
	"sync"
	"testing"

	impl "gsb/batch70-go-game-achievement-progress-ledger"
)

func testLimits() impl.ProgressLimits {
	return impl.ProgressLimits{
		MaxAchievements:          8,
		MaxPlayersPerAchievement: 4,
		MaxProgressPerPlayer:     1000,
		MaxDelta:                 100,
		MaxEventsPerPlayer:       16,
		MaxTombstones:            8,
	}
}

func newTestLedger() *impl.AchievementLedger {
	return impl.NewAchievementLedger(testLimits())
}

func openAchievement(t *testing.T, ledger *impl.AchievementLedger, id string, generation uint64, target int) impl.AchievementView {
	t.Helper()
	view, err := ledger.Open(id, generation, target)
	if err != nil {
		t.Fatalf("Open(%q, %d, %d) failed: %v", id, generation, target, err)
	}
	return view
}

func attachPlayer(t *testing.T, ledger *impl.AchievementLedger, id, player string) impl.ProgressView {
	t.Helper()
	view, err := ledger.Attach(id, player)
	if err != nil {
		t.Fatalf("Attach(%q, %q) failed: %v", id, player, err)
	}
	return view
}

func commitDelta(t *testing.T, ledger *impl.AchievementLedger, id, player string, event uint64, delta int) impl.ProgressView {
	t.Helper()
	view, err := ledger.Commit(id, player, event, delta)
	if err != nil {
		t.Fatalf("Commit(%q, %q, %d, %d) failed: %v", id, player, event, delta, err)
	}
	return view
}

// Construction and limits.

func TestNewLedgerStartsEmptyAndRegistersAchievement(t *testing.T) {
	ledger := newTestLedger()
	if got := len(ledger.AchievementIDs()); got != 0 {
		t.Fatalf("len(AchievementIDs()) = %d, want 0", got)
	}
	if got := ledger.Limits(); got != testLimits() {
		t.Fatalf("Limits() = %+v, want %+v", got, testLimits())
	}
	view := openAchievement(t, ledger, "achievement-a", 1, 50)
	if view.ID != "achievement-a" || view.Generation != 1 || view.Target != 50 || view.Players != 0 || view.Retired {
		t.Fatalf("achievement view = %+v, want generation 1 with a target of 50", view)
	}
	if got := ledger.Generation("achievement-a"); got != 1 {
		t.Fatalf("Generation() = %d, want 1", got)
	}
	if stats := ledger.Stats(); stats.Achievements != 1 || stats.Players != 0 || stats.Progress != 0 {
		t.Fatalf("stats = %+v, want one achievement without progress", stats)
	}
}

func TestApplyLimitsReplacesAndReportsLimits(t *testing.T) {
	ledger := newTestLedger()
	limits := impl.ProgressLimits{
		MaxAchievements:          3,
		MaxPlayersPerAchievement: 2,
		MaxProgressPerPlayer:     40,
		MaxDelta:                 10,
		MaxEventsPerPlayer:       4,
		MaxTombstones:            2,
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
	openAchievement(t, ledger, "achievement-a", 1, 40)
	attachPlayer(t, ledger, "achievement-a", "player-a")
	if got := ledger.Remaining("achievement-a", "player-a"); got != 40 {
		t.Fatalf("Remaining() = %d, want 40", got)
	}
}

func TestApplyLimitsRejectsInvalidAndKeepsOld(t *testing.T) {
	ledger := newTestLedger()
	cases := []impl.ProgressLimits{
		{MaxAchievements: 0, MaxPlayersPerAchievement: 2, MaxProgressPerPlayer: 40, MaxDelta: 10, MaxEventsPerPlayer: 4, MaxTombstones: 2},
		{MaxAchievements: 3, MaxPlayersPerAchievement: 0, MaxProgressPerPlayer: 40, MaxDelta: 10, MaxEventsPerPlayer: 4, MaxTombstones: 2},
		{MaxAchievements: 3, MaxPlayersPerAchievement: 2, MaxProgressPerPlayer: 0, MaxDelta: 10, MaxEventsPerPlayer: 4, MaxTombstones: 2},
		{MaxAchievements: 3, MaxPlayersPerAchievement: 2, MaxProgressPerPlayer: 40, MaxDelta: 0, MaxEventsPerPlayer: 4, MaxTombstones: 2},
		{MaxAchievements: 3, MaxPlayersPerAchievement: 2, MaxProgressPerPlayer: 40, MaxDelta: 10, MaxEventsPerPlayer: 0, MaxTombstones: 2},
		{MaxAchievements: 3, MaxPlayersPerAchievement: 2, MaxProgressPerPlayer: 40, MaxDelta: 10, MaxEventsPerPlayer: 4, MaxTombstones: 0},
	}
	for i, limits := range cases {
		if _, err := ledger.ApplyLimits(limits); !errors.Is(err, impl.ErrInvalidArgument) {
			t.Fatalf("case %d: ApplyLimits error = %v, want ErrInvalidArgument", i, err)
		}
	}
	if got := ledger.Limits(); got != testLimits() {
		t.Fatalf("Limits() = %+v, want the original bounds", got)
	}
}

// Main lifecycle.

func TestOpenRegistersAchievementTarget(t *testing.T) {
	ledger := newTestLedger()
	view := openAchievement(t, ledger, "achievement-a", 1, 70)
	if view.ID != "achievement-a" || view.Generation != 1 || view.Target != 70 || view.Players != 0 || view.Retired {
		t.Fatalf("achievement view = %+v, want generation 1 with a target of 70", view)
	}
	if stored, ok := ledger.Achievement("achievement-a"); !ok || stored.Target != 70 || stored.Generation != 1 {
		t.Fatalf("Achievement() = %+v/%v, want the registered achievement", stored, ok)
	}
	if ids := ledger.AchievementIDs(); len(ids) != 1 || ids[0] != "achievement-a" {
		t.Fatalf("AchievementIDs() = %+v, want [achievement-a]", ids)
	}
	if stats := ledger.Stats(); stats.Achievements != 1 || stats.Milestones != 0 {
		t.Fatalf("stats = %+v, want one achievement without milestones", stats)
	}
}

func TestAttachBindsPlayerProgress(t *testing.T) {
	ledger := newTestLedger()
	openAchievement(t, ledger, "achievement-a", 1, 60)
	view := attachPlayer(t, ledger, "achievement-a", "player-a")
	if view.Achievement != "achievement-a" || view.Player != "player-a" || view.Generation != 1 || view.Progress != 0 || view.Events != 0 || view.Milestone {
		t.Fatalf("progress view = %+v, want a fresh record of generation 1", view)
	}
	if stored, ok := ledger.Progress("achievement-a", "player-a"); !ok || stored.Player != "player-a" || stored.Progress != 0 {
		t.Fatalf("Progress() = %+v/%v, want the attached record", stored, ok)
	}
	if players := ledger.Players("achievement-a"); len(players) != 1 || players[0] != "player-a" {
		t.Fatalf("Players() = %+v, want [player-a]", players)
	}
	if stats := ledger.Stats(); stats.Players != 1 || stats.Progress != 0 {
		t.Fatalf("stats = %+v, want one player without progress", stats)
	}
	if got := ledger.Remaining("achievement-a", "player-a"); got != 60 {
		t.Fatalf("Remaining() = %d, want 60", got)
	}
}

func TestCommitAccumulatesProgress(t *testing.T) {
	ledger := newTestLedger()
	openAchievement(t, ledger, "achievement-a", 1, 60)
	attachPlayer(t, ledger, "achievement-a", "player-a")
	first := commitDelta(t, ledger, "achievement-a", "player-a", 11, 20)
	if first.Progress != 20 || first.Events != 1 || first.Milestone {
		t.Fatalf("progress view = %+v, want twenty points over one event", first)
	}
	second := commitDelta(t, ledger, "achievement-a", "player-a", 12, 15)
	if second.Progress != 35 || second.Events != 2 || second.Milestone {
		t.Fatalf("progress view = %+v, want thirty-five points over two events", second)
	}
	if stored, ok := ledger.Progress("achievement-a", "player-a"); !ok || stored.Progress != 35 || stored.Events != 2 {
		t.Fatalf("Progress() = %+v/%v, want thirty-five points over two events", stored, ok)
	}
	if got := ledger.Remaining("achievement-a", "player-a"); got != 25 {
		t.Fatalf("Remaining() = %d, want 25", got)
	}
	if got := ledger.Outstanding("achievement-a", "player-a"); got != 2 {
		t.Fatalf("Outstanding() = %d, want 2", got)
	}
	if got := ledger.TotalProgress("achievement-a"); got != 35 {
		t.Fatalf("TotalProgress() = %d, want 35", got)
	}
	if stats := ledger.Stats(); stats.Commits != 2 || stats.Progress != 35 {
		t.Fatalf("stats = %+v, want two commits holding thirty-five points", stats)
	}
}

func TestCommitSealsMilestoneAtTarget(t *testing.T) {
	ledger := newTestLedger()
	openAchievement(t, ledger, "achievement-a", 1, 30)
	attachPlayer(t, ledger, "achievement-a", "player-a")
	commitDelta(t, ledger, "achievement-a", "player-a", 21, 20)
	sealed := commitDelta(t, ledger, "achievement-a", "player-a", 22, 15)
	if sealed.Progress != 30 || !sealed.Milestone {
		t.Fatalf("progress view = %+v, want thirty capped points with a milestone", sealed)
	}
	milestone, ok := ledger.Milestone("achievement-a", "player-a")
	if !ok || milestone.Achievement != "achievement-a" || milestone.Player != "player-a" || milestone.Progress != 30 || milestone.Seq == 0 {
		t.Fatalf("Milestone() = %+v/%v, want a sealed milestone of thirty points", milestone, ok)
	}
	if got := ledger.Remaining("achievement-a", "player-a"); got != 0 {
		t.Fatalf("Remaining() = %d, want 0", got)
	}
	extra := commitDelta(t, ledger, "achievement-a", "player-a", 23, 5)
	if extra.Progress != 30 || !extra.Milestone {
		t.Fatalf("progress after the target = %+v, want thirty capped points", extra)
	}
	if stats := ledger.Stats(); stats.Milestones != 1 {
		t.Fatalf("stats = %+v, want one milestone", stats)
	}
	if err := ledger.Rollback("achievement-a", "player-a", 21); !errors.Is(err, impl.ErrMilestoneSealed) {
		t.Fatalf("rollback after the milestone error = %v, want ErrMilestoneSealed", err)
	}
}

func TestRollbackRevertsIncrement(t *testing.T) {
	ledger := newTestLedger()
	openAchievement(t, ledger, "achievement-a", 1, 100)
	attachPlayer(t, ledger, "achievement-a", "player-a")
	commitDelta(t, ledger, "achievement-a", "player-a", 31, 10)
	commitDelta(t, ledger, "achievement-a", "player-a", 32, 5)
	if err := ledger.Rollback("achievement-a", "player-a", 31); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if stored, ok := ledger.Progress("achievement-a", "player-a"); !ok || stored.Progress != 5 || stored.Events != 1 {
		t.Fatalf("Progress() = %+v/%v, want five points over one event", stored, ok)
	}
	if got := ledger.Remaining("achievement-a", "player-a"); got != 95 {
		t.Fatalf("Remaining() = %d, want 95", got)
	}
	if got := ledger.Outstanding("achievement-a", "player-a"); got != 1 {
		t.Fatalf("Outstanding() = %d, want 1", got)
	}
	if stats := ledger.Stats(); stats.RolledBack != 1 || stats.Progress != 5 {
		t.Fatalf("stats = %+v, want one rollback holding five points", stats)
	}
}

// Rejections.

func TestCommitRejectsDuplicateEventAndBadDelta(t *testing.T) {
	ledger := newTestLedger()
	openAchievement(t, ledger, "achievement-a", 1, 100)
	attachPlayer(t, ledger, "achievement-a", "player-a")
	commitDelta(t, ledger, "achievement-a", "player-a", 41, 10)
	if _, err := ledger.Commit("achievement-a", "player-a", 41, 10); !errors.Is(err, impl.ErrEventExists) {
		t.Fatalf("duplicate event error = %v, want ErrEventExists", err)
	}
	if _, err := ledger.Commit("achievement-a", "player-a", 0, 10); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero event error = %v, want ErrInvalidArgument", err)
	}
	if _, err := ledger.Commit("achievement-a", "player-a", 42, 0); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero delta error = %v, want ErrInvalidArgument", err)
	}
	if _, err := ledger.Commit("achievement-a", "player-a", 43, 200); !errors.Is(err, impl.ErrDeltaTooLarge) {
		t.Fatalf("oversize delta error = %v, want ErrDeltaTooLarge", err)
	}
	if _, err := ledger.Commit("achievement-a", "player-missing", 44, 1); !errors.Is(err, impl.ErrPlayerNotFound) {
		t.Fatalf("unknown player error = %v, want ErrPlayerNotFound", err)
	}
	if got := ledger.Outstanding("achievement-a", "player-a"); got != 1 {
		t.Fatalf("Outstanding() after rejections = %d, want 1", got)
	}
	if stats := ledger.Stats(); stats.Commits != 1 || stats.Rejected == 0 {
		t.Fatalf("stats = %+v, want one commit and a recorded rejection", stats)
	}
}

// Quotas.

func TestProgressQuotaRejectsExtraPlayer(t *testing.T) {
	limits := testLimits()
	limits.MaxPlayersPerAchievement = 2
	ledger := impl.NewAchievementLedger(limits)
	openAchievement(t, ledger, "achievement-a", 1, 50)
	attachPlayer(t, ledger, "achievement-a", "player-a")
	attachPlayer(t, ledger, "achievement-a", "player-b")
	if _, err := ledger.Attach("achievement-a", "player-c"); !errors.Is(err, impl.ErrPlayerCap) {
		t.Fatalf("player over capacity error = %v, want ErrPlayerCap", err)
	}
	if players := ledger.Players("achievement-a"); len(players) != 2 {
		t.Fatalf("Players() = %+v, want two records", players)
	}
	if view, ok := ledger.Achievement("achievement-a"); !ok || view.Players != 2 {
		t.Fatalf("Achievement() = %+v/%v, want two players", view, ok)
	}
}

// Concurrency.

func TestConcurrentCommitDifferentEvents(t *testing.T) {
	ledger := newTestLedger()
	openAchievement(t, ledger, "achievement-a", 1, 100)
	attachPlayer(t, ledger, "achievement-a", "player-a")
	const workers = 8
	var wg sync.WaitGroup
	errs := make([]error, workers)
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func(i int) {
			defer wg.Done()
			_, errs[i] = ledger.Commit("achievement-a", "player-a", uint64(i+1), 1)
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("event %d failed: %v", i, err)
		}
	}
	if stored, ok := ledger.Progress("achievement-a", "player-a"); !ok || stored.Progress != workers || stored.Events != workers {
		t.Fatalf("Progress() = %+v/%v, want %d points over %d events", stored, ok, workers, workers)
	}
	if got := ledger.Outstanding("achievement-a", "player-a"); got != workers {
		t.Fatalf("Outstanding() = %d, want %d", got, workers)
	}
	if stats := ledger.Stats(); stats.Commits != workers || stats.Progress != workers {
		t.Fatalf("stats = %+v, want %d commits holding %d points", stats, workers, workers)
	}
}
