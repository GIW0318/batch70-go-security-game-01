package task

import (
	"errors"
	"sync"
	"testing"

	impl "gsb/batch70-go-game-patrol-route-index"
)

func testRouteLimits() impl.RouteLimits {
	return impl.RouteLimits{
		MaxRoutes:            8,
		MaxWaypointsPerRoute: 8,
		MaxStagedPerRoute:    4,
		MaxPosition:          64,
		MaxTombstones:        8,
	}
}

func newTestIndex() *impl.PatrolRouteIndex {
	return impl.NewPatrolRouteIndex(testRouteLimits())
}

func openRoute(t *testing.T, index *impl.PatrolRouteIndex, id, zone string) impl.RouteView {
	t.Helper()
	view, err := index.Open(id, zone)
	if err != nil {
		t.Fatalf("Open(%q, %q) failed: %v", id, zone, err)
	}
	return view
}

func attachWaypoint(t *testing.T, index *impl.PatrolRouteIndex, routeID, key string, position int) impl.WaypointView {
	t.Helper()
	view, err := index.Attach(routeID, key, position)
	if err != nil {
		t.Fatalf("Attach(%q, %q, %d) failed: %v", routeID, key, position, err)
	}
	return view
}

func commitWaypoint(t *testing.T, index *impl.PatrolRouteIndex, routeID, key string) impl.WaypointView {
	t.Helper()
	view, err := index.Commit(routeID, key)
	if err != nil {
		t.Fatalf("Commit(%q, %q) failed: %v", routeID, key, err)
	}
	return view
}

// Construction.

func TestNewIndexStartsEmpty(t *testing.T) {
	index := newTestIndex()
	if got := len(index.Routes()); got != 0 {
		t.Fatalf("len(Routes()) = %d, want 0", got)
	}
	if got := index.Limits(); got != testRouteLimits() {
		t.Fatalf("Limits() = %+v, want %+v", got, testRouteLimits())
	}
	if got := index.Generation("route-a"); got != 0 {
		t.Fatalf("Generation() = %d, want 0", got)
	}
	if got := index.Outstanding("route-a"); got != 0 {
		t.Fatalf("Outstanding() = %d, want 0", got)
	}
	if got := index.Compares(); got != 0 {
		t.Fatalf("Compares() = %d, want 0", got)
	}
	if got := index.CachedBytes(); got != 0 {
		t.Fatalf("CachedBytes() = %d, want 0", got)
	}
	if got := index.EncodedSize(); got != 0 {
		t.Fatalf("EncodedSize() = %d, want 0", got)
	}
}

func TestApplyLimitsReplacesAndRejectsInvalid(t *testing.T) {
	index := newTestIndex()
	limits := impl.RouteLimits{
		MaxRoutes:            3,
		MaxWaypointsPerRoute: 4,
		MaxStagedPerRoute:    2,
		MaxPosition:          16,
		MaxTombstones:        2,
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
	cases := []impl.RouteLimits{
		{MaxRoutes: 0, MaxWaypointsPerRoute: 4, MaxStagedPerRoute: 2, MaxPosition: 16, MaxTombstones: 2},
		{MaxRoutes: 3, MaxWaypointsPerRoute: 0, MaxStagedPerRoute: 2, MaxPosition: 16, MaxTombstones: 2},
		{MaxRoutes: 3, MaxWaypointsPerRoute: 4, MaxStagedPerRoute: 0, MaxPosition: 16, MaxTombstones: 2},
		{MaxRoutes: 3, MaxWaypointsPerRoute: 4, MaxStagedPerRoute: 2, MaxPosition: 0, MaxTombstones: 2},
		{MaxRoutes: 3, MaxWaypointsPerRoute: 4, MaxStagedPerRoute: 2, MaxPosition: 16, MaxTombstones: 0},
	}
	for i, invalid := range cases {
		if _, err := index.ApplyLimits(invalid); !errors.Is(err, impl.ErrInvalidArgument) {
			t.Fatalf("case %d: ApplyLimits error = %v, want ErrInvalidArgument", i, err)
		}
	}
	if got := index.Limits(); got != limits {
		t.Fatalf("Limits() = %+v, want the accepted bounds", got)
	}
}

func TestOpenRegistersRoute(t *testing.T) {
	index := newTestIndex()
	view := openRoute(t, index, "route-a", "north-gate")
	if view.ID != "route-a" || view.Zone != "north-gate" || view.Waypoints != 0 || view.Staged != 0 || view.Generation != 1 || view.Retired {
		t.Fatalf("route view = %+v, want a fresh route in the north gate", view)
	}
	if got := index.Generation("route-a"); got != 1 {
		t.Fatalf("Generation() = %d, want 1", got)
	}
	if stats := index.Stats(); stats.Routes != 1 || stats.Waypoints != 0 || stats.Commits != 0 {
		t.Fatalf("stats = %+v, want one route without waypoints", stats)
	}
}

func TestOpenRejectsDuplicateAndEmptyZone(t *testing.T) {
	index := newTestIndex()
	openRoute(t, index, "route-a", "north-gate")
	if _, err := index.Open("route-a", "south-gate"); !errors.Is(err, impl.ErrRouteExists) {
		t.Fatalf("duplicate route error = %v, want ErrRouteExists", err)
	}
	if _, err := index.Open("route-b", ""); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("empty zone error = %v, want ErrInvalidArgument", err)
	}
	if _, err := index.Open("", "north-gate"); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("empty identifier error = %v, want ErrInvalidArgument", err)
	}
	if got := len(index.Routes()); got != 1 {
		t.Fatalf("len(Routes()) = %d, want 1", got)
	}
}

// Main lifecycle.

func TestAttachStagesWaypoint(t *testing.T) {
	index := newTestIndex()
	openRoute(t, index, "route-a", "north-gate")
	view := attachWaypoint(t, index, "route-a", "wp-a", 10)
	if view.Route != "route-a" || view.Key != "wp-a" || view.Position != 10 || view.Generation != 1 {
		t.Fatalf("staged waypoint = %+v, want wp-a at position 10 of generation 1", view)
	}
	attachWaypoint(t, index, "route-a", "wp-b", 20)
	if got := index.Staged("route-a"); got != 2 {
		t.Fatalf("Staged() = %d, want 2", got)
	}
	if got := index.Outstanding("route-a"); got != 0 {
		t.Fatalf("Outstanding() = %d, want 0 before any commit", got)
	}
	if view, ok := index.Route("route-a"); !ok || view.Staged != 2 || view.Waypoints != 0 {
		t.Fatalf("Route() = %+v/%v, want two staged waypoints", view, ok)
	}
	if stats := index.Stats(); stats.Staged != 2 || stats.Commits != 0 {
		t.Fatalf("stats = %+v, want two staged waypoints", stats)
	}
}

func TestCommitMergesWaypointInOrder(t *testing.T) {
	index := newTestIndex()
	openRoute(t, index, "route-a", "north-gate")
	attachWaypoint(t, index, "route-a", "wp-c", 30)
	attachWaypoint(t, index, "route-a", "wp-a", 10)
	attachWaypoint(t, index, "route-a", "wp-b", 20)
	commitWaypoint(t, index, "route-a", "wp-c")
	commitWaypoint(t, index, "route-a", "wp-a")
	merged := commitWaypoint(t, index, "route-a", "wp-b")
	if merged.Generation != 4 {
		t.Fatalf("commit generation = %d, want 4 after three merges", merged.Generation)
	}
	waypoints := index.Waypoints("route-a")
	if len(waypoints) != 3 || waypoints[0].Key != "wp-a" || waypoints[1].Key != "wp-b" || waypoints[2].Key != "wp-c" {
		t.Fatalf("Waypoints() = %+v, want wp-a, wp-b, wp-c in position order", waypoints)
	}
	if position, ok := index.Position("route-a", "wp-b"); !ok || position != 20 {
		t.Fatalf("Position() = %d/%v, want 20", position, ok)
	}
	if got := index.Staged("route-a"); got != 0 {
		t.Fatalf("Staged() = %d, want 0 after three commits", got)
	}
	if got := index.Outstanding("route-a"); got != 3 {
		t.Fatalf("Outstanding() = %d, want 3", got)
	}
	if got := index.Generation("route-a"); got != 4 {
		t.Fatalf("Generation() = %d, want 4", got)
	}
	if stats := index.Stats(); stats.Waypoints != 3 || stats.Commits != 3 {
		t.Fatalf("stats = %+v, want three merged waypoints", stats)
	}
}

func TestRollbackDiscardsStagedWaypoint(t *testing.T) {
	index := newTestIndex()
	openRoute(t, index, "route-a", "north-gate")
	attachWaypoint(t, index, "route-a", "wp-a", 10)
	if err := index.Rollback("route-a", "wp-a"); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if _, ok := index.Waypoint("route-a", "wp-a"); ok {
		t.Fatalf("Waypoint() still reports the rolled back key")
	}
	if got := index.Staged("route-a"); got != 0 {
		t.Fatalf("Staged() = %d, want 0", got)
	}
	if got := index.Generation("route-a"); got != 1 {
		t.Fatalf("Generation() = %d, want the staging generation to survive a rollback", got)
	}
	if stats := index.Stats(); stats.Rollbacks != 1 || stats.Commits != 0 {
		t.Fatalf("stats = %+v, want one rollback without a commit", stats)
	}
}

func TestWaypointsReconcileWithRouteView(t *testing.T) {
	index := newTestIndex()
	openRoute(t, index, "route-a", "north-gate")
	attachWaypoint(t, index, "route-a", "wp-a", 10)
	attachWaypoint(t, index, "route-a", "wp-b", 20)
	attachWaypoint(t, index, "route-a", "wp-c", 30)
	commitWaypoint(t, index, "route-a", "wp-a")
	commitWaypoint(t, index, "route-a", "wp-c")
	if got := index.Outstanding("route-a"); got != 2 {
		t.Fatalf("Outstanding() = %d, want 2", got)
	}
	if got := index.Staged("route-a"); got != 1 {
		t.Fatalf("Staged() = %d, want 1", got)
	}
	if view, ok := index.Route("route-a"); !ok || view.Waypoints != 2 || view.Staged != 1 || view.Generation != 3 {
		t.Fatalf("Route() = %+v/%v, want two committed and one staged waypoint at generation 3", view, ok)
	}
	if waypoints := index.Waypoints("route-a"); len(waypoints) != 2 || waypoints[0].Key != "wp-a" || waypoints[1].Key != "wp-c" {
		t.Fatalf("Waypoints() = %+v, want wp-a and wp-c", waypoints)
	}
	if stats := index.Stats(); stats.Waypoints != 2 || stats.Staged != 1 || stats.Commits != 2 {
		t.Fatalf("stats = %+v, want two merges and one staged waypoint", stats)
	}
}

// Rejections.

func TestAttachRejectsDuplicateAndBadPosition(t *testing.T) {
	index := newTestIndex()
	openRoute(t, index, "route-a", "north-gate")
	attachWaypoint(t, index, "route-a", "wp-a", 10)
	if _, err := index.Attach("route-a", "wp-a", 20); !errors.Is(err, impl.ErrWaypointExists) {
		t.Fatalf("duplicate staged key error = %v, want ErrWaypointExists", err)
	}
	commitWaypoint(t, index, "route-a", "wp-a")
	if _, err := index.Attach("route-a", "wp-a", 20); !errors.Is(err, impl.ErrWaypointExists) {
		t.Fatalf("duplicate committed key error = %v, want ErrWaypointExists", err)
	}
	if _, err := index.Attach("route-a", "wp-b", -1); !errors.Is(err, impl.ErrPositionExhausted) {
		t.Fatalf("negative position error = %v, want ErrPositionExhausted", err)
	}
	if _, err := index.Attach("route-a", "wp-b", 64); !errors.Is(err, impl.ErrPositionExhausted) {
		t.Fatalf("position over bound error = %v, want ErrPositionExhausted", err)
	}
	if _, err := index.Attach("route-missing", "wp-b", 10); !errors.Is(err, impl.ErrRouteNotFound) {
		t.Fatalf("unknown route error = %v, want ErrRouteNotFound", err)
	}
	if got := index.Staged("route-a"); got != 0 {
		t.Fatalf("Staged() after rejections = %d, want 0", got)
	}
}

func TestCommitRejectsUnstagedWaypoint(t *testing.T) {
	index := newTestIndex()
	openRoute(t, index, "route-a", "north-gate")
	if _, err := index.Commit("route-a", "wp-a"); !errors.Is(err, impl.ErrWaypointNotFound) {
		t.Fatalf("unstaged key error = %v, want ErrWaypointNotFound", err)
	}
	attachWaypoint(t, index, "route-a", "wp-a", 10)
	commitWaypoint(t, index, "route-a", "wp-a")
	if _, err := index.Commit("route-a", "wp-a"); !errors.Is(err, impl.ErrWaypointNotFound) {
		t.Fatalf("already committed key error = %v, want ErrWaypointNotFound", err)
	}
	if _, err := index.Commit("route-missing", "wp-a"); !errors.Is(err, impl.ErrRouteNotFound) {
		t.Fatalf("unknown route error = %v, want ErrRouteNotFound", err)
	}
	if got := index.Generation("route-a"); got != 2 {
		t.Fatalf("Generation() = %d, want 2 after one merge", got)
	}
}

// Quotas.

func TestQuotasRejectExtraRoutesStagedAndWaypoints(t *testing.T) {
	routeLimits := testRouteLimits()
	routeLimits.MaxRoutes = 2
	routeIndex := impl.NewPatrolRouteIndex(routeLimits)
	openRoute(t, routeIndex, "route-a", "north-gate")
	openRoute(t, routeIndex, "route-b", "south-gate")
	if _, err := routeIndex.Open("route-c", "east-gate"); !errors.Is(err, impl.ErrRouteCap) {
		t.Fatalf("route over capacity error = %v, want ErrRouteCap", err)
	}
	if got := len(routeIndex.Routes()); got != 2 {
		t.Fatalf("len(Routes()) = %d, want 2", got)
	}
	stagedLimits := testRouteLimits()
	stagedLimits.MaxStagedPerRoute = 2
	stagedIndex := impl.NewPatrolRouteIndex(stagedLimits)
	openRoute(t, stagedIndex, "route-a", "north-gate")
	attachWaypoint(t, stagedIndex, "route-a", "wp-a", 10)
	attachWaypoint(t, stagedIndex, "route-a", "wp-b", 20)
	if _, err := stagedIndex.Attach("route-a", "wp-c", 30); !errors.Is(err, impl.ErrStagedCap) {
		t.Fatalf("staged over capacity error = %v, want ErrStagedCap", err)
	}
	committedLimits := testRouteLimits()
	committedLimits.MaxWaypointsPerRoute = 2
	committedIndex := impl.NewPatrolRouteIndex(committedLimits)
	openRoute(t, committedIndex, "route-a", "north-gate")
	attachWaypoint(t, committedIndex, "route-a", "wp-a", 10)
	attachWaypoint(t, committedIndex, "route-a", "wp-b", 20)
	attachWaypoint(t, committedIndex, "route-a", "wp-c", 30)
	commitWaypoint(t, committedIndex, "route-a", "wp-a")
	commitWaypoint(t, committedIndex, "route-a", "wp-b")
	if _, err := committedIndex.Commit("route-a", "wp-c"); !errors.Is(err, impl.ErrWaypointCap) {
		t.Fatalf("waypoint over capacity error = %v, want ErrWaypointCap", err)
	}
	if got := committedIndex.Outstanding("route-a"); got != 2 {
		t.Fatalf("Outstanding() = %d, want 2", got)
	}
}

// Retirement.

func TestRetireRequiresNoStagedWaypoints(t *testing.T) {
	index := newTestIndex()
	openRoute(t, index, "route-a", "north-gate")
	attachWaypoint(t, index, "route-a", "wp-a", 10)
	if err := index.Retire("route-a"); !errors.Is(err, impl.ErrStagedBusy) {
		t.Fatalf("retire with staged waypoints error = %v, want ErrStagedBusy", err)
	}
	if err := index.Rollback("route-a", "wp-a"); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if err := index.Retire("route-a"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if !index.Retired("route-a") {
		t.Fatalf("Retired() = false, want true")
	}
	if view, ok := index.Route("route-a"); !ok || !view.Retired || view.Waypoints != 0 || view.Staged != 0 {
		t.Fatalf("Route() = %+v/%v, want a retired route without waypoints", view, ok)
	}
	if _, err := index.Attach("route-a", "wp-b", 20); !errors.Is(err, impl.ErrRouteRetired) {
		t.Fatalf("attach after retire error = %v, want ErrRouteRetired", err)
	}
	if _, err := index.Commit("route-a", "wp-b"); !errors.Is(err, impl.ErrRouteRetired) {
		t.Fatalf("commit after retire error = %v, want ErrRouteRetired", err)
	}
}

func TestRetireWritesTombstonesAndCompacts(t *testing.T) {
	limits := testRouteLimits()
	limits.MaxTombstones = 4
	index := impl.NewPatrolRouteIndex(limits)
	openRoute(t, index, "route-a", "north-gate")
	attachWaypoint(t, index, "route-a", "wp-a", 10)
	attachWaypoint(t, index, "route-a", "wp-b", 20)
	commitWaypoint(t, index, "route-a", "wp-a")
	commitWaypoint(t, index, "route-a", "wp-b")
	if err := index.Retire("route-a"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if got := index.Tombstones(); len(got) != 2 || got[0] != "wp-a" || got[1] != "wp-b" {
		t.Fatalf("Tombstones() = %+v, want [wp-a wp-b]", got)
	}
	tombstone, ok := index.Tombstone("wp-b")
	if !ok || tombstone.Route != "route-a" || tombstone.Generation != 3 || tombstone.Position != 20 {
		t.Fatalf("Tombstone(wp-b) = %+v/%v, want generation 3 at position 20", tombstone, ok)
	}
	if got := index.CompactTombstones(1); got != 1 {
		t.Fatalf("CompactTombstones(1) = %d, want 1", got)
	}
	if _, ok := index.Tombstone("wp-a"); ok {
		t.Fatalf("Tombstone() still reports the compacted key")
	}
	if got := index.CompactTombstones(0); got != 1 {
		t.Fatalf("CompactTombstones(0) = %d, want 1", got)
	}
	if got := index.TombstoneBytes(); got != 0 {
		t.Fatalf("TombstoneBytes() = %d, want 0 after compaction", got)
	}
	if stats := index.Stats(); stats.Retired != 1 || stats.Tombstones != 0 {
		t.Fatalf("stats = %+v, want one retired route and no tombstone", stats)
	}
}

// Export and load.

func TestExportLoadRoundTripRestoresIndex(t *testing.T) {
	index := newTestIndex()
	openRoute(t, index, "route-a", "north-gate")
	attachWaypoint(t, index, "route-a", "wp-a", 10)
	attachWaypoint(t, index, "route-a", "wp-b", 20)
	commitWaypoint(t, index, "route-a", "wp-a")
	commitWaypoint(t, index, "route-a", "wp-b")
	openRoute(t, index, "route-b", "south-gate")
	attachWaypoint(t, index, "route-b", "wp-c", 30)
	commitWaypoint(t, index, "route-b", "wp-c")
	attachWaypoint(t, index, "route-b", "wp-d", 40)
	if err := index.Rollback("route-b", "wp-d"); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if err := index.Retire("route-b"); err != nil {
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
	restored := impl.NewPatrolRouteIndex(testRouteLimits())
	if err := restored.LoadLedger(snapshot); err != nil {
		t.Fatalf("LoadLedger failed: %v", err)
	}
	if got := restored.Limits(); got != testRouteLimits() {
		t.Fatalf("restored Limits() = %+v, want %+v", got, testRouteLimits())
	}
	if got := restored.Generation("route-a"); got != 3 {
		t.Fatalf("restored Generation() = %d, want 3", got)
	}
	if waypoints := restored.Waypoints("route-a"); len(waypoints) != 2 || waypoints[0].Key != "wp-a" || waypoints[1].Key != "wp-b" {
		t.Fatalf("restored Waypoints() = %+v, want wp-a and wp-b", waypoints)
	}
	if position, ok := restored.Position("route-a", "wp-b"); !ok || position != 20 {
		t.Fatalf("restored Position() = %d/%v, want 20", position, ok)
	}
	if tombstones := restored.Tombstones(); len(tombstones) != 1 || tombstones[0] != "wp-c" {
		t.Fatalf("restored Tombstones() = %+v, want [wp-c]", tombstones)
	}
	if tombstone, ok := restored.Tombstone("wp-c"); !ok || tombstone.Route != "route-b" || tombstone.Generation != 2 {
		t.Fatalf("restored Tombstone() = %+v/%v, want the south gate tombstone of generation 2", tombstone, ok)
	}
	if stats := restored.Stats(); stats.Waypoints != 2 || stats.Tombstones != 1 {
		t.Fatalf("restored stats = %+v, want two waypoints and one tombstone", stats)
	}
	attachWaypoint(t, restored, "route-a", "wp-d", 40)
	commitWaypoint(t, restored, "route-a", "wp-d")
	if got := restored.Generation("route-a"); got != 4 {
		t.Fatalf("Generation() after restore and commit = %d, want 4", got)
	}
	if got := len(restored.Waypoints("route-a")); got != 3 {
		t.Fatalf("len(Waypoints()) after restore and commit = %d, want 3", got)
	}
}

func TestLoadLedgerRejectsMalformedAndKeepsState(t *testing.T) {
	index := newTestIndex()
	openRoute(t, index, "route-a", "north-gate")
	attachWaypoint(t, index, "route-a", "wp-a", 10)
	commitWaypoint(t, index, "route-a", "wp-a")
	if err := index.LoadLedger(impl.RouteSnapshot{}); !errors.Is(err, impl.ErrBadSnapshot) {
		t.Fatalf("empty snapshot error = %v, want ErrBadSnapshot", err)
	}
	if got := index.Generation("route-a"); got != 2 {
		t.Fatalf("Generation() after rejected load = %d, want 2", got)
	}
	if _, ok := index.Waypoint("route-a", "wp-a"); !ok {
		t.Fatalf("Waypoint() missing after rejected load")
	}
	if got := len(index.Routes()); got != 1 {
		t.Fatalf("len(Routes()) after rejected load = %d, want 1", got)
	}
	if stats := index.Stats(); stats.Commits != 1 || stats.Waypoints != 1 {
		t.Fatalf("stats = %+v, want the original commit to survive", stats)
	}
}

// Concurrency.

func TestConcurrentCommitDifferentWaypoints(t *testing.T) {
	index := newTestIndex()
	openRoute(t, index, "route-a", "north-gate")
	const workers = 8
	var wg sync.WaitGroup
	errs := make([]error, workers)
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func(i int) {
			defer wg.Done()
			key := "wp-" + string(rune('a'+i))
			if _, err := index.Attach("route-a", key, i*10); err != nil {
				errs[i] = err
				return
			}
			_, errs[i] = index.Commit("route-a", key)
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("waypoint %d failed: %v", i, err)
		}
	}
	if got := index.Outstanding("route-a"); got != workers {
		t.Fatalf("Outstanding() = %d, want %d", got, workers)
	}
	if got := index.Generation("route-a"); got != workers+1 {
		t.Fatalf("Generation() = %d, want %d", got, workers+1)
	}
	if stats := index.Stats(); stats.Commits != workers || stats.Waypoints != workers {
		t.Fatalf("stats = %+v, want %d commits and waypoints", stats, workers)
	}
	for i := 0; i < workers; i++ {
		key := "wp-" + string(rune('a'+i))
		if _, ok := index.Waypoint("route-a", key); !ok {
			t.Fatalf("waypoint %q missing from the index", key)
		}
	}
}
