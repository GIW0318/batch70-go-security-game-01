package task

import (
	"errors"
	"sync"
	"testing"

	impl "gsb/batch70-go-infra-route-prefix-index"
)

func testRouteLimits() impl.RouteLimits {
	return impl.RouteLimits{
		MaxTables:           8,
		MaxPrefixesPerTable: 16,
		MaxCost:             100,
		MaxPrefixBytes:      32,
		MaxTombstones:       8,
	}
}

func newTestIndex() *impl.RoutePrefixIndex {
	return impl.NewRoutePrefixIndex(testRouteLimits())
}

func openTable(t *testing.T, index *impl.RoutePrefixIndex, id string, generation uint64, capacity int) impl.TableView {
	t.Helper()
	view, err := index.Open(id, generation, capacity)
	if err != nil {
		t.Fatalf("Open(%q, %d, %d) failed: %v", id, generation, capacity, err)
	}
	return view
}

func attachPrefix(t *testing.T, index *impl.RoutePrefixIndex, id, prefix, nextHop string) impl.PrefixView {
	t.Helper()
	view, err := index.Attach(id, prefix, nextHop)
	if err != nil {
		t.Fatalf("Attach(%q, %q, %q) failed: %v", id, prefix, nextHop, err)
	}
	return view
}

func commitRoute(t *testing.T, index *impl.RoutePrefixIndex, id, prefix string, cost int) impl.PrefixView {
	t.Helper()
	view, err := index.Commit(id, prefix, cost)
	if err != nil {
		t.Fatalf("Commit(%q, %q, %d) failed: %v", id, prefix, cost, err)
	}
	return view
}

// Construction and limits.

func TestNewIndexStartsEmptyAndOpensTable(t *testing.T) {
	index := newTestIndex()
	if got := len(index.TableIDs()); got != 0 {
		t.Fatalf("len(TableIDs()) = %d, want 0", got)
	}
	if got := index.Remaining("table-a"); got != 0 {
		t.Fatalf("Remaining() = %d, want 0", got)
	}
	if _, ok := index.Lookup("table-a", "10.0.0.1"); ok {
		t.Fatalf("Lookup() on an empty index reported a route")
	}
	view := openTable(t, index, "table-a", 1, 8)
	if view.ID != "table-a" || view.Generation != 1 || view.Capacity != 8 || view.Prefixes != 0 || view.Active != 0 || view.Retired {
		t.Fatalf("table view = %+v, want generation 1 with eight prefix slots", view)
	}
	if got := index.Generation("table-a"); got != 1 {
		t.Fatalf("Generation() = %d, want 1", got)
	}
	if got := index.Remaining("table-a"); got != 8 {
		t.Fatalf("Remaining() = %d, want 8", got)
	}
	if got := len(index.Prefixes("table-a")); got != 0 {
		t.Fatalf("len(Prefixes()) = %d, want 0", got)
	}
	if stats := index.Stats(); stats.Tables != 1 || stats.Prefixes != 0 || stats.Active != 0 {
		t.Fatalf("stats = %+v, want one empty table", stats)
	}
}

func TestApplyLimitsReplacesAndRejectsInvalid(t *testing.T) {
	index := newTestIndex()
	limits := impl.RouteLimits{
		MaxTables:           3,
		MaxPrefixesPerTable: 4,
		MaxCost:             50,
		MaxPrefixBytes:      20,
		MaxTombstones:       2,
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
		{MaxTables: 0, MaxPrefixesPerTable: 4, MaxCost: 50, MaxPrefixBytes: 20, MaxTombstones: 2},
		{MaxTables: 3, MaxPrefixesPerTable: 0, MaxCost: 50, MaxPrefixBytes: 20, MaxTombstones: 2},
		{MaxTables: 3, MaxPrefixesPerTable: 4, MaxCost: 0, MaxPrefixBytes: 20, MaxTombstones: 2},
		{MaxTables: 3, MaxPrefixesPerTable: 4, MaxCost: 50, MaxPrefixBytes: 0, MaxTombstones: 2},
		{MaxTables: 3, MaxPrefixesPerTable: 4, MaxCost: 50, MaxPrefixBytes: 20, MaxTombstones: 0},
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

// Main lifecycle.

func TestAttachRegistersAndReplacesPrefix(t *testing.T) {
	index := newTestIndex()
	openTable(t, index, "table-a", 1, 8)
	view := attachPrefix(t, index, "table-a", "10.0.0.0/8", "edge-a")
	if view.Table != "table-a" || view.Prefix != "10.0.0.0/8" || view.NextHop != "edge-a" || view.Depth != 8 || view.Cost != 0 || view.Generation != 1 || view.Active {
		t.Fatalf("prefix view = %+v, want an inactive 10.0.0.0/8 from edge-a", view)
	}
	if stored, ok := index.Prefix("table-a", "10.0.0.0/8"); !ok || stored.NextHop != "edge-a" {
		t.Fatalf("Prefix() = %+v/%v, want the attached prefix", stored, ok)
	}
	merged := attachPrefix(t, index, "table-a", "10.0.0.0/8", "edge-b")
	if merged.NextHop != "edge-b" || merged.Depth != 8 || merged.Cost != 0 || merged.Active {
		t.Fatalf("merged prefix = %+v, want the next hop replaced in place", merged)
	}
	if got := len(index.Prefixes("table-a")); got != 1 {
		t.Fatalf("len(Prefixes()) = %d, want 1", got)
	}
	attachPrefix(t, index, "table-a", "10.1.0.0/16", "edge-c")
	if got := len(index.Prefixes("table-a")); got != 2 {
		t.Fatalf("len(Prefixes()) = %d, want 2", got)
	}
	if got := index.Remaining("table-a"); got != 6 {
		t.Fatalf("Remaining() = %d, want 6", got)
	}
	if stats := index.Stats(); stats.Prefixes != 2 || stats.Active != 0 || stats.Tables != 1 {
		t.Fatalf("stats = %+v, want two inactive prefixes", stats)
	}
}

func TestCommitActivatesRouteAndConsumesCapacity(t *testing.T) {
	index := newTestIndex()
	openTable(t, index, "table-a", 1, 8)
	attachPrefix(t, index, "table-a", "10.0.0.0/8", "edge-a")
	attachPrefix(t, index, "table-a", "10.1.0.0/16", "edge-b")
	active := commitRoute(t, index, "table-a", "10.0.0.0/8", 10)
	if active.Prefix != "10.0.0.0/8" || active.NextHop != "edge-a" || active.Cost != 10 || active.Depth != 8 || !active.Active {
		t.Fatalf("route = %+v, want an active /8 with cost 10", active)
	}
	table, ok := index.Table("table-a")
	if !ok || table.Prefixes != 2 || table.Active != 1 || table.Capacity != 8 {
		t.Fatalf("Table() = %+v/%v, want two prefixes with one active route", table, ok)
	}
	if got := index.Remaining("table-a"); got != 6 {
		t.Fatalf("Remaining() = %d, want 6", got)
	}
	if stored, ok := index.Prefix("table-a", "10.0.0.0/8"); !ok || !stored.Active || stored.Cost != 10 {
		t.Fatalf("Prefix() = %+v/%v, want the active route", stored, ok)
	}
	commitRoute(t, index, "table-a", "10.1.0.0/16", 20)
	table, ok = index.Table("table-a")
	if !ok || table.Active != 2 {
		t.Fatalf("Table() = %+v/%v, want two active routes", table, ok)
	}
	if stats := index.Stats(); stats.Active != 2 || stats.Prefixes != 2 {
		t.Fatalf("stats = %+v, want two active routes over two prefixes", stats)
	}
}

func TestRollbackDeactivatesRoute(t *testing.T) {
	index := newTestIndex()
	openTable(t, index, "table-a", 1, 6)
	attachPrefix(t, index, "table-a", "10.0.0.0/8", "edge-a")
	attachPrefix(t, index, "table-a", "10.1.0.0/16", "edge-b")
	commitRoute(t, index, "table-a", "10.0.0.0/8", 10)
	commitRoute(t, index, "table-a", "10.1.0.0/16", 20)
	if err := index.Rollback("table-a", "10.0.0.0/8"); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if stored, ok := index.Prefix("table-a", "10.0.0.0/8"); !ok || stored.Active {
		t.Fatalf("Prefix() = %+v/%v, want the prefix to stay attached and inactive", stored, ok)
	}
	table, ok := index.Table("table-a")
	if !ok || table.Prefixes != 2 || table.Active != 1 || table.Capacity != 6 {
		t.Fatalf("Table() = %+v/%v, want both prefixes with one active route", table, ok)
	}
	if err := index.Rollback("table-a", "10.0.0.0/8"); !errors.Is(err, impl.ErrRouteNotFound) {
		t.Fatalf("repeated rollback error = %v, want ErrRouteNotFound", err)
	}
	if err := index.Rollback("table-a", "10.1.0.0/16"); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if _, ok := index.Lookup("table-a", "10.1.2.9"); ok {
		t.Fatalf("Lookup() matched a route after both rollbacks")
	}
	if got := index.Remaining("table-a"); got != 4 {
		t.Fatalf("Remaining() = %d, want 4 since prefixes stay attached", got)
	}
	if stats := index.Stats(); stats.RolledBack != 2 || stats.Active != 0 || stats.Prefixes != 2 {
		t.Fatalf("stats = %+v, want two rollbacks over two attached prefixes", stats)
	}
}

func TestLookupReturnsLongestMatch(t *testing.T) {
	index := newTestIndex()
	openTable(t, index, "table-a", 1, 8)
	attachPrefix(t, index, "table-a", "10.0.0.0/8", "edge-a")
	attachPrefix(t, index, "table-a", "10.1.0.0/16", "edge-b")
	attachPrefix(t, index, "table-a", "10.1.2.0/24", "edge-c")
	attachPrefix(t, index, "table-a", "192.168.0.0/16", "edge-d")
	commitRoute(t, index, "table-a", "10.0.0.0/8", 1)
	commitRoute(t, index, "table-a", "10.1.0.0/16", 2)
	commitRoute(t, index, "table-a", "10.1.2.0/24", 3)
	commitRoute(t, index, "table-a", "192.168.0.0/16", 4)
	match, ok := index.Lookup("table-a", "10.1.2.9")
	if !ok || match.Prefix != "10.1.2.0/24" || match.NextHop != "edge-c" || match.Cost != 3 || match.Depth != 24 || !match.Active {
		t.Fatalf("Lookup(10.1.2.9) = %+v/%v, want the /24 route", match, ok)
	}
	match, ok = index.Lookup("table-a", "10.1.9.9")
	if !ok || match.Prefix != "10.1.0.0/16" {
		t.Fatalf("Lookup(10.1.9.9) = %+v/%v, want the /16 route", match, ok)
	}
	match, ok = index.Lookup("table-a", "10.9.9.9")
	if !ok || match.Prefix != "10.0.0.0/8" {
		t.Fatalf("Lookup(10.9.9.9) = %+v/%v, want the /8 route", match, ok)
	}
	match, ok = index.Lookup("table-a", "192.168.7.1")
	if !ok || match.Prefix != "192.168.0.0/16" {
		t.Fatalf("Lookup(192.168.7.1) = %+v/%v, want the /16 route", match, ok)
	}
	if match, ok := index.Lookup("table-a", "11.0.0.1"); ok {
		t.Fatalf("Lookup(11.0.0.1) = %+v/%v, want no route", match, ok)
	}
	if err := index.Rollback("table-a", "10.1.2.0/24"); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	match, ok = index.Lookup("table-a", "10.1.2.9")
	if !ok || match.Prefix != "10.1.0.0/16" {
		t.Fatalf("Lookup(10.1.2.9) after rollback = %+v/%v, want the /16 route", match, ok)
	}
	if match, ok := index.Lookup("table-missing", "10.1.2.9"); ok {
		t.Fatalf("Lookup() on an unknown table = %+v/%v, want no route", match, ok)
	}
}

// Rejections.

func TestOpenRejectsDuplicateStaleAndZeroGeneration(t *testing.T) {
	index := newTestIndex()
	openTable(t, index, "table-a", 1, 4)
	if _, err := index.Open("table-a", 1, 4); !errors.Is(err, impl.ErrTableExists) {
		t.Fatalf("duplicate generation error = %v, want ErrTableExists", err)
	}
	if _, err := index.Open("table-a", 0, 4); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero generation error = %v, want ErrInvalidArgument", err)
	}
	if _, err := index.Open("table-a", 2, 0); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero capacity error = %v, want ErrInvalidArgument", err)
	}
	if _, err := index.Open("table-a", 2, 17); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("capacity over the limit error = %v, want ErrInvalidArgument", err)
	}
	attachPrefix(t, index, "table-a", "10.0.0.0/8", "edge-a")
	commitRoute(t, index, "table-a", "10.0.0.0/8", 5)
	next := openTable(t, index, "table-a", 2, 6)
	if next.Generation != 2 || next.Capacity != 6 || next.Prefixes != 0 || next.Active != 0 {
		t.Fatalf("next generation = %+v, want an empty generation 2 with six slots", next)
	}
	if _, ok := index.Prefix("table-a", "10.0.0.0/8"); ok {
		t.Fatalf("Prefix() still reports a prefix of the old generation")
	}
	if _, err := index.Open("table-a", 1, 4); !errors.Is(err, impl.ErrStaleGeneration) {
		t.Fatalf("stale generation error = %v, want ErrStaleGeneration", err)
	}
	if got := len(index.Tombstones()); got != 0 {
		t.Fatalf("len(Tombstones()) = %d, want 0 after a generation rebuild", got)
	}
}

func TestAttachRejectsUnknownTableAndInvalidPrefix(t *testing.T) {
	index := newTestIndex()
	if _, err := index.Attach("table-missing", "10.0.0.0/8", "edge-a"); !errors.Is(err, impl.ErrTableNotFound) {
		t.Fatalf("unknown table error = %v, want ErrTableNotFound", err)
	}
	openTable(t, index, "table-a", 1, 4)
	invalid := []struct {
		prefix  string
		nextHop string
	}{
		{"", "edge-a"},
		{"10.0.0.0", "edge-a"},
		{"10.0.0.0/33", "edge-a"},
		{"not-a-prefix/8", "edge-a"},
		{"10.0.0.0/8", ""},
	}
	for i, entry := range invalid {
		if _, err := index.Attach("table-a", entry.prefix, entry.nextHop); !errors.Is(err, impl.ErrInvalidArgument) {
			t.Fatalf("case %d: Attach(%q, %q) error = %v, want ErrInvalidArgument", i, entry.prefix, entry.nextHop, err)
		}
	}
	narrow := testRouteLimits()
	narrow.MaxPrefixBytes = 12
	longIndex := impl.NewRoutePrefixIndex(narrow)
	openTable(t, longIndex, "table-a", 1, 4)
	if _, err := longIndex.Attach("table-a", "192.168.0.0/16", "edge-a"); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("over long prefix error = %v, want ErrInvalidArgument", err)
	}
	if err := index.Retire("table-a"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if _, err := index.Attach("table-a", "10.0.0.0/8", "edge-a"); !errors.Is(err, impl.ErrTableRetired) {
		t.Fatalf("attach after retire error = %v, want ErrTableRetired", err)
	}
	if got := len(index.Prefixes("table-a")); got != 0 {
		t.Fatalf("len(Prefixes()) = %d, want 0", got)
	}
}

func TestCommitRejectsUnattachedDuplicateAndInvalidCost(t *testing.T) {
	index := newTestIndex()
	if _, err := index.Commit("table-missing", "10.0.0.0/8", 1); !errors.Is(err, impl.ErrTableNotFound) {
		t.Fatalf("unknown table error = %v, want ErrTableNotFound", err)
	}
	openTable(t, index, "table-a", 1, 3)
	if _, err := index.Commit("table-a", "10.0.0.0/8", 1); !errors.Is(err, impl.ErrPrefixNotFound) {
		t.Fatalf("unattached prefix error = %v, want ErrPrefixNotFound", err)
	}
	attachPrefix(t, index, "table-a", "10.0.0.0/8", "edge-a")
	attachPrefix(t, index, "table-a", "10.1.0.0/16", "edge-b")
	if _, err := index.Commit("table-a", "10.0.0.0/8", 0); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero cost error = %v, want ErrInvalidArgument", err)
	}
	if _, err := index.Commit("table-a", "10.0.0.0/8", 101); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("cost over the limit error = %v, want ErrInvalidArgument", err)
	}
	commitRoute(t, index, "table-a", "10.0.0.0/8", 5)
	if _, err := index.Commit("table-a", "10.0.0.0/8", 5); !errors.Is(err, impl.ErrRouteExists) {
		t.Fatalf("duplicate route error = %v, want ErrRouteExists", err)
	}
	table, ok := index.Table("table-a")
	if !ok || table.Active != 1 || table.Prefixes != 2 {
		t.Fatalf("Table() = %+v/%v, want one active route over two prefixes", table, ok)
	}
	if stored, ok := index.Prefix("table-a", "10.0.0.0/8"); !ok || !stored.Active || stored.Cost != 5 {
		t.Fatalf("Prefix() = %+v/%v, want the activated route", stored, ok)
	}
	if stats := index.Stats(); stats.Rejected == 0 || stats.Active != 1 {
		t.Fatalf("stats = %+v, want recorded rejections and one active route", stats)
	}
}

// Quotas.

func TestTableAndPrefixQuotaRejectsExtra(t *testing.T) {
	limits := testRouteLimits()
	limits.MaxTables = 2
	limits.MaxPrefixesPerTable = 2
	index := impl.NewRoutePrefixIndex(limits)
	openTable(t, index, "table-a", 1, 2)
	openTable(t, index, "table-b", 1, 2)
	if _, err := index.Open("table-c", 1, 2); !errors.Is(err, impl.ErrTableCap) {
		t.Fatalf("table over capacity error = %v, want ErrTableCap", err)
	}
	attachPrefix(t, index, "table-a", "10.0.0.0/8", "edge-a")
	attachPrefix(t, index, "table-a", "10.1.0.0/16", "edge-b")
	if _, err := index.Attach("table-a", "10.2.0.0/16", "edge-c"); !errors.Is(err, impl.ErrPrefixCap) {
		t.Fatalf("prefix over capacity error = %v, want ErrPrefixCap", err)
	}
	merged := attachPrefix(t, index, "table-a", "10.0.0.0/8", "edge-z")
	if merged.NextHop != "edge-z" {
		t.Fatalf("merged next hop = %q, want edge-z", merged.NextHop)
	}
	if got := len(index.Prefixes("table-a")); got != 2 {
		t.Fatalf("len(Prefixes()) = %d, want 2", got)
	}
	if got := len(index.TableIDs()); got != 2 {
		t.Fatalf("len(TableIDs()) = %d, want 2", got)
	}
}

func TestOpenNextGenerationClearsPrefixesAndActiveRoutes(t *testing.T) {
	index := newTestIndex()
	openTable(t, index, "table-a", 1, 8)
	attachPrefix(t, index, "table-a", "10.0.0.0/8", "edge-a")
	attachPrefix(t, index, "table-a", "10.1.0.0/16", "edge-b")
	commitRoute(t, index, "table-a", "10.1.0.0/16", 7)
	next := openTable(t, index, "table-a", 2, 4)
	if next.Generation != 2 || next.Capacity != 4 || next.Prefixes != 0 || next.Active != 0 || next.Retired {
		t.Fatalf("next generation = %+v, want an empty generation 2 with four slots", next)
	}
	if got := index.Remaining("table-a"); got != 4 {
		t.Fatalf("Remaining() = %d, want 4", got)
	}
	if got := len(index.Prefixes("table-a")); got != 0 {
		t.Fatalf("len(Prefixes()) = %d, want 0", got)
	}
	if _, ok := index.Prefix("table-a", "10.1.0.0/16"); ok {
		t.Fatalf("Prefix() still reports a prefix of the old generation")
	}
	if _, ok := index.Lookup("table-a", "10.1.2.9"); ok {
		t.Fatalf("Lookup() matched a route of the old generation")
	}
	if stats := index.Stats(); stats.Prefixes != 0 || stats.Active != 0 || stats.Tombstones != 0 {
		t.Fatalf("stats = %+v, want a rebuilt table without tombstones", stats)
	}
	attachPrefix(t, index, "table-a", "10.0.0.0/8", "edge-a")
	commitRoute(t, index, "table-a", "10.0.0.0/8", 3)
	if match, ok := index.Lookup("table-a", "10.9.9.9"); !ok || match.Prefix != "10.0.0.0/8" {
		t.Fatalf("Lookup(10.9.9.9) = %+v/%v, want the rebuilt /8 route", match, ok)
	}
}

// Generation and tombstones.

func TestRetireRejectsBusyUnknownAndRetired(t *testing.T) {
	index := newTestIndex()
	if err := index.Retire("table-missing"); !errors.Is(err, impl.ErrTableNotFound) {
		t.Fatalf("unknown retire error = %v, want ErrTableNotFound", err)
	}
	openTable(t, index, "table-a", 1, 4)
	attachPrefix(t, index, "table-a", "10.0.0.0/8", "edge-a")
	commitRoute(t, index, "table-a", "10.0.0.0/8", 5)
	if err := index.Retire("table-a"); !errors.Is(err, impl.ErrRouteBusy) {
		t.Fatalf("retire with an active route error = %v, want ErrRouteBusy", err)
	}
	if index.Retired("table-a") {
		t.Fatalf("Retired() = true after a rejected retire")
	}
	if err := index.Rollback("table-a", "10.0.0.0/8"); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if err := index.Retire("table-a"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if !index.Retired("table-a") {
		t.Fatalf("Retired() = false, want true")
	}
	if err := index.Retire("table-a"); !errors.Is(err, impl.ErrTableRetired) {
		t.Fatalf("repeated retire error = %v, want ErrTableRetired", err)
	}
	if _, err := index.Attach("table-a", "10.1.0.0/16", "edge-b"); !errors.Is(err, impl.ErrTableRetired) {
		t.Fatalf("attach after retire error = %v, want ErrTableRetired", err)
	}
	if _, err := index.Commit("table-a", "10.0.0.0/8", 5); !errors.Is(err, impl.ErrTableRetired) {
		t.Fatalf("commit after retire error = %v, want ErrTableRetired", err)
	}
	if stats := index.Stats(); stats.Retired != 1 || stats.Prefixes != 0 || stats.Active != 0 {
		t.Fatalf("stats = %+v, want one retired table with released prefixes", stats)
	}
}

func TestRetireWritesTombstoneAndPrune(t *testing.T) {
	limits := testRouteLimits()
	limits.MaxTombstones = 2
	index := impl.NewRoutePrefixIndex(limits)
	openTable(t, index, "table-a", 1, 4)
	attachPrefix(t, index, "table-a", "10.0.0.0/8", "edge-a")
	attachPrefix(t, index, "table-a", "10.1.0.0/16", "edge-b")
	commitRoute(t, index, "table-a", "10.0.0.0/8", 5)
	if err := index.Rollback("table-a", "10.0.0.0/8"); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if err := index.Retire("table-a"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	tombstone, ok := index.Tombstone("table-a")
	if !ok || tombstone.ID != "table-a" || tombstone.Generation != 1 || tombstone.Prefixes != 2 || tombstone.Active != 0 {
		t.Fatalf("Tombstone() = %+v/%v, want generation 1 with two prefixes", tombstone, ok)
	}
	if got := len(index.Tombstones()); got != 1 || index.Tombstones()[0] != "table-a" {
		t.Fatalf("Tombstones() = %+v, want [table-a]", index.Tombstones())
	}
	if table, ok := index.Table("table-a"); !ok || !table.Retired {
		t.Fatalf("Table() = %+v/%v, want a retired table", table, ok)
	}
	openTable(t, index, "table-b", 1, 2)
	if err := index.Retire("table-b"); err != nil {
		t.Fatalf("Retire(table-b) failed: %v", err)
	}
	openTable(t, index, "table-c", 1, 2)
	if err := index.Retire("table-c"); !errors.Is(err, impl.ErrTombstoneCap) {
		t.Fatalf("tombstone over capacity error = %v, want ErrTombstoneCap", err)
	}
	if index.Retired("table-c") {
		t.Fatalf("Retired() = true after a rejected retire")
	}
	if got := index.PruneTombstones(1); got != 1 {
		t.Fatalf("PruneTombstones(1) = %d, want 1", got)
	}
	if _, ok := index.Tombstone("table-a"); ok {
		t.Fatalf("Tombstone() still reports the pruned table")
	}
	if err := index.Retire("table-c"); err != nil {
		t.Fatalf("Retire after pruning failed: %v", err)
	}
	if got := index.PruneTombstones(0); got != 2 {
		t.Fatalf("PruneTombstones(0) = %d, want 2", got)
	}
	if got := len(index.Tombstones()); got != 0 {
		t.Fatalf("len(Tombstones()) = %d, want 0", got)
	}
}

// Export and load.

func TestExportLoadRoundTripRestoresIndex(t *testing.T) {
	index := newTestIndex()
	openTable(t, index, "table-a", 1, 8)
	attachPrefix(t, index, "table-a", "10.0.0.0/8", "edge-a")
	attachPrefix(t, index, "table-a", "10.1.0.0/16", "edge-b")
	attachPrefix(t, index, "table-a", "10.1.2.0/24", "edge-c")
	commitRoute(t, index, "table-a", "10.0.0.0/8", 10)
	commitRoute(t, index, "table-a", "10.1.0.0/16", 20)
	commitRoute(t, index, "table-a", "10.1.2.0/24", 30)
	if err := index.Rollback("table-a", "10.1.0.0/16"); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	openTable(t, index, "table-b", 1, 4)
	attachPrefix(t, index, "table-b", "192.168.0.0/16", "edge-d")
	commitRoute(t, index, "table-b", "192.168.0.0/16", 5)
	if err := index.Rollback("table-b", "192.168.0.0/16"); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if err := index.Retire("table-b"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	snapshot, err := index.ExportLedger()
	if err != nil {
		t.Fatalf("ExportLedger failed: %v", err)
	}
	if got := index.CachedBytes(); got <= 0 {
		t.Fatalf("CachedBytes() = %d, want a positive byte count", got)
	}
	restored := impl.NewRoutePrefixIndex(testRouteLimits())
	if err := restored.LoadLedger(snapshot); err != nil {
		t.Fatalf("LoadLedger failed: %v", err)
	}
	if got := restored.Limits(); got != testRouteLimits() {
		t.Fatalf("restored Limits() = %+v, want %+v", got, testRouteLimits())
	}
	if got := restored.Generation("table-a"); got != 1 {
		t.Fatalf("restored Generation() = %d, want 1", got)
	}
	table, ok := restored.Table("table-a")
	if !ok || table.Prefixes != 3 || table.Active != 2 || table.Capacity != 8 || table.Retired {
		t.Fatalf("restored Table() = %+v/%v, want three prefixes with two active routes", table, ok)
	}
	if got := restored.Remaining("table-a"); got != 5 {
		t.Fatalf("restored Remaining() = %d, want 5", got)
	}
	if prefix, ok := restored.Prefix("table-a", "10.1.0.0/16"); !ok || prefix.Active || prefix.NextHop != "edge-b" {
		t.Fatalf("restored Prefix() = %+v/%v, want the inactive /16", prefix, ok)
	}
	match, ok := restored.Lookup("table-a", "10.1.2.9")
	if !ok || match.Prefix != "10.1.2.0/24" || match.Cost != 30 || match.NextHop != "edge-c" {
		t.Fatalf("restored Lookup(10.1.2.9) = %+v/%v, want the /24 route", match, ok)
	}
	match, ok = restored.Lookup("table-a", "10.9.9.9")
	if !ok || match.Prefix != "10.0.0.0/8" {
		t.Fatalf("restored Lookup(10.9.9.9) = %+v/%v, want the /8 route", match, ok)
	}
	if tombstones := restored.Tombstones(); len(tombstones) != 1 || tombstones[0] != "table-b" {
		t.Fatalf("restored Tombstones() = %+v, want [table-b]", tombstones)
	}
	tombstone, ok := restored.Tombstone("table-b")
	if !ok || tombstone.Generation != 1 || tombstone.Prefixes != 1 || tombstone.Active != 0 {
		t.Fatalf("restored Tombstone() = %+v/%v, want the retired table record", tombstone, ok)
	}
	if stats := restored.Stats(); stats.Tables != 1 || stats.Retired != 1 || stats.Prefixes != 3 || stats.Active != 2 || stats.RolledBack != 2 || stats.Tombstones != 1 {
		t.Fatalf("restored stats = %+v, want the exported counters", stats)
	}
	attachPrefix(t, restored, "table-a", "172.16.0.0/12", "edge-e")
	commitRoute(t, restored, "table-a", "172.16.0.0/12", 7)
	if got := restored.Remaining("table-a"); got != 4 {
		t.Fatalf("Remaining() after restore and commit = %d, want 4", got)
	}
}

func TestLoadLedgerRejectsMalformedAndKeepsState(t *testing.T) {
	index := newTestIndex()
	openTable(t, index, "table-a", 1, 4)
	attachPrefix(t, index, "table-a", "10.0.0.0/8", "edge-a")
	commitRoute(t, index, "table-a", "10.0.0.0/8", 9)
	if err := index.LoadLedger(impl.RouteSnapshot{}); !errors.Is(err, impl.ErrBadSnapshot) {
		t.Fatalf("empty snapshot error = %v, want ErrBadSnapshot", err)
	}
	table, ok := index.Table("table-a")
	if !ok || table.Prefixes != 1 || table.Active != 1 {
		t.Fatalf("Table() after rejected load = %+v/%v, want the original route", table, ok)
	}
	if got := index.Remaining("table-a"); got != 3 {
		t.Fatalf("Remaining() after rejected load = %d, want 3", got)
	}
	if got := index.Generation("table-a"); got != 1 {
		t.Fatalf("Generation() after rejected load = %d, want 1", got)
	}
	if got := len(index.TableIDs()); got != 1 {
		t.Fatalf("len(TableIDs()) after rejected load = %d, want 1", got)
	}
	if stats := index.Stats(); stats.Active != 1 || stats.Prefixes != 1 {
		t.Fatalf("stats after rejected load = %+v, want the original counters", stats)
	}
}

// Concurrency.

func TestConcurrentCommitDifferentPrefixes(t *testing.T) {
	index := newTestIndex()
	openTable(t, index, "table-a", 1, 16)
	prefixes := []string{
		"10.1.0.0/16", "10.2.0.0/16", "10.3.0.0/16", "10.4.0.0/16",
		"10.5.0.0/16", "10.6.0.0/16", "10.7.0.0/16", "10.8.0.0/16",
	}
	for _, prefix := range prefixes {
		attachPrefix(t, index, "table-a", prefix, "edge-"+prefix[:4])
	}
	const workers = 8
	var wg sync.WaitGroup
	errs := make([]error, workers)
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func(i int) {
			defer wg.Done()
			_, errs[i] = index.Commit("table-a", prefixes[i], 1)
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("route %q failed: %v", prefixes[i], err)
		}
	}
	table, ok := index.Table("table-a")
	if !ok || table.Prefixes != workers || table.Active != workers || table.Capacity != 16 {
		t.Fatalf("Table() = %+v/%v, want %d active routes", table, ok, workers)
	}
	if got := index.Remaining("table-a"); got != 16-workers {
		t.Fatalf("Remaining() = %d, want %d", got, 16-workers)
	}
	if stats := index.Stats(); stats.Active != workers || stats.Rejected != 0 {
		t.Fatalf("stats = %+v, want %d active routes without rejections", stats, workers)
	}
	match, ok := index.Lookup("table-a", "10.3.0.9")
	if !ok || match.Prefix != "10.3.0.0/16" {
		t.Fatalf("Lookup(10.3.0.9) = %+v/%v, want the /16 route", match, ok)
	}
}
