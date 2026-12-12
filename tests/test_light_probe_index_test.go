package task

import (
	"errors"
	"sync"
	"testing"

	impl "gsb/batch70-go-game-light-probe-index"
)

func testProbeLimits() impl.ProbeLimits {
	return impl.ProbeLimits{
		MaxProbes:        16,
		MaxLinksPerProbe: 4,
		MaxLinksTotal:    32,
		MaxStrength:      8,
		MaxTombstones:    8,
	}
}

func newTestIndex() *impl.LightProbeIndex {
	return impl.NewLightProbeIndex(testProbeLimits())
}

func openProbe(t *testing.T, x *impl.LightProbeIndex, id string, generation uint64) impl.ProbeView {
	t.Helper()
	view, err := x.Open(id, generation)
	if err != nil {
		t.Fatalf("Open(%q, %d) failed: %v", id, generation, err)
	}
	return view
}

func attachLink(t *testing.T, x *impl.LightProbeIndex, probeID, neighbour string, strength int) impl.LinkView {
	t.Helper()
	link, err := x.Attach(probeID, neighbour, strength)
	if err != nil {
		t.Fatalf("Attach(%q, %q, %d) failed: %v", probeID, neighbour, strength, err)
	}
	return link
}

func commitProbe(t *testing.T, x *impl.LightProbeIndex, probeID string) impl.ProbeView {
	t.Helper()
	view, err := x.Commit(probeID)
	if err != nil {
		t.Fatalf("Commit(%q) failed: %v", probeID, err)
	}
	return view
}

// Construction and limits.

func TestNewIndexStartsEmptyAndOpensProbe(t *testing.T) {
	x := newTestIndex()
	if got := len(x.ProbeIDs()); got != 0 {
		t.Fatalf("len(ProbeIDs()) = %d, want 0", got)
	}
	if got := x.LinkTotal(); got != 0 {
		t.Fatalf("LinkTotal() = %d, want 0", got)
	}
	if got := x.CachedBytes(); got != 0 {
		t.Fatalf("CachedBytes() = %d, want 0", got)
	}
	view := openProbe(t, x, "probe-a", 1)
	if view.ID != "probe-a" || view.Generation != 1 || view.Links != 0 || view.Strength != 0 || view.Retired {
		t.Fatalf("probe view = %+v, want generation 1 without links", view)
	}
	if stored, ok := x.Probe("probe-a"); !ok || stored.Generation != 1 || stored.Links != 0 {
		t.Fatalf("Probe() = %+v/%v, want the registered probe", stored, ok)
	}
	if got := x.Generation("probe-a"); got != 1 {
		t.Fatalf("Generation() = %d, want 1", got)
	}
	if stats := x.Stats(); stats.Probes != 1 || stats.Links != 0 || stats.Committed != 0 {
		t.Fatalf("stats = %+v, want one probe without links", stats)
	}
}

func TestApplyLimitsReplacesAndRejectsInvalid(t *testing.T) {
	x := newTestIndex()
	limits := impl.ProbeLimits{MaxProbes: 20, MaxLinksPerProbe: 6, MaxLinksTotal: 40, MaxStrength: 12, MaxTombstones: 10}
	if err := x.ApplyLimits(limits); err != nil {
		t.Fatalf("ApplyLimits failed: %v", err)
	}
	if got := x.Limits(); got != limits {
		t.Fatalf("Limits() = %+v, want %+v", got, limits)
	}
	base := limits
	cases := []impl.ProbeLimits{
		{MaxProbes: 0, MaxLinksPerProbe: base.MaxLinksPerProbe, MaxLinksTotal: base.MaxLinksTotal, MaxStrength: base.MaxStrength, MaxTombstones: base.MaxTombstones},
		{MaxProbes: 2, MaxLinksPerProbe: 0, MaxLinksTotal: base.MaxLinksTotal, MaxStrength: base.MaxStrength, MaxTombstones: base.MaxTombstones},
		{MaxProbes: 2, MaxLinksPerProbe: 2, MaxLinksTotal: 0, MaxStrength: base.MaxStrength, MaxTombstones: base.MaxTombstones},
		{MaxProbes: 2, MaxLinksPerProbe: 2, MaxLinksTotal: 4, MaxStrength: 0, MaxTombstones: base.MaxTombstones},
		{MaxProbes: 2, MaxLinksPerProbe: 2, MaxLinksTotal: 4, MaxStrength: 4, MaxTombstones: 0},
	}
	for i, invalid := range cases {
		if err := x.ApplyLimits(invalid); !errors.Is(err, impl.ErrInvalidArgument) {
			t.Fatalf("case %d: ApplyLimits error = %v, want ErrInvalidArgument", i, err)
		}
	}
	if got := x.Limits(); got != base {
		t.Fatalf("Limits() = %+v, want the applied bounds to survive rejected replacements", got)
	}
}

// Main lifecycle.

func TestOpenRegistersProbeGeneration(t *testing.T) {
	x := newTestIndex()
	first := openProbe(t, x, "probe-a", 3)
	if first.ID != "probe-a" || first.Generation != 3 || first.Links != 0 || first.Retired {
		t.Fatalf("probe view = %+v, want generation 3 without links", first)
	}
	openProbe(t, x, "probe-b", 1)
	ids := x.ProbeIDs()
	if len(ids) != 2 || ids[0] != "probe-a" || ids[1] != "probe-b" {
		t.Fatalf("ProbeIDs() = %v, want probe-a then probe-b", ids)
	}
	if stats := x.Stats(); stats.Probes != 2 || stats.Retired != 0 {
		t.Fatalf("stats = %+v, want two active probes", stats)
	}
}

func TestAttachStagesNeighbourLink(t *testing.T) {
	x := newTestIndex()
	openProbe(t, x, "probe-a", 1)
	openProbe(t, x, "probe-b", 1)
	link := attachLink(t, x, "probe-a", "probe-b", 4)
	if link.Probe != "probe-a" || link.Neighbour != "probe-b" || link.Strength != 4 || link.Generation != 1 {
		t.Fatalf("link = %+v, want probe-a to probe-b with strength 4", link)
	}
	staged := x.StagedLinks("probe-a")
	if len(staged) != 1 || staged[0].Neighbour != "probe-b" || staged[0].Strength != 4 {
		t.Fatalf("StagedLinks() = %+v, want one staged link", staged)
	}
	if got := x.LinkCount("probe-a"); got != 0 {
		t.Fatalf("LinkCount() = %d, want 0 before the commit", got)
	}
	if got := x.StrengthTotal("probe-a"); got != 0 {
		t.Fatalf("StrengthTotal() = %d, want 0 before the commit", got)
	}
	if got := x.CachedBytes(); got <= 0 {
		t.Fatalf("CachedBytes() = %d, want a positive byte count", got)
	}
}

func TestCommitMergesNeighbourhood(t *testing.T) {
	x := newTestIndex()
	openProbe(t, x, "probe-a", 1)
	openProbe(t, x, "probe-b", 1)
	openProbe(t, x, "probe-c", 1)
	attachLink(t, x, "probe-a", "probe-c", 2)
	attachLink(t, x, "probe-a", "probe-b", 5)
	view := commitProbe(t, x, "probe-a")
	if view.Generation != 2 || view.Links != 2 || view.Strength != 7 {
		t.Fatalf("probe after commit = %+v, want two links of strength 7 in generation 2", view)
	}
	neighbours := x.Neighbours("probe-a")
	if len(neighbours) != 2 || neighbours[0] != "probe-b" || neighbours[1] != "probe-c" {
		t.Fatalf("Neighbours() = %v, want probe-b then probe-c", neighbours)
	}
	if link, ok := x.Neighbour("probe-a", "probe-b"); !ok || link.Strength != 5 || link.Generation != 2 {
		t.Fatalf("Neighbour() = %+v/%v, want the committed probe-b link in generation 2", link, ok)
	}
	if got := x.LinkCount("probe-a"); got != 2 {
		t.Fatalf("LinkCount() = %d, want 2", got)
	}
	if got := x.LinkTotal(); got != 2 {
		t.Fatalf("LinkTotal() = %d, want 2", got)
	}
	if got := x.StrengthTotal("probe-a"); got != 7 {
		t.Fatalf("StrengthTotal() = %d, want 7", got)
	}
	if staged := x.StagedLinks("probe-a"); len(staged) != 0 {
		t.Fatalf("StagedLinks() = %+v, want none after the commit", staged)
	}
	if stats := x.Stats(); stats.Committed != 1 || stats.Links != 2 {
		t.Fatalf("stats = %+v, want one commit with two links", stats)
	}
}

func TestRollbackDropsStagedLinks(t *testing.T) {
	x := newTestIndex()
	openProbe(t, x, "probe-a", 1)
	openProbe(t, x, "probe-b", 1)
	openProbe(t, x, "probe-c", 1)
	attachLink(t, x, "probe-a", "probe-b", 1)
	commitProbe(t, x, "probe-a")
	attachLink(t, x, "probe-a", "probe-c", 2)
	view, err := x.Rollback("probe-a")
	if err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if view.Links != 1 || view.Strength != 1 || view.Generation != 2 {
		t.Fatalf("probe after rollback = %+v, want one committed link of strength 1 in generation 2", view)
	}
	if staged := x.StagedLinks("probe-a"); len(staged) != 0 {
		t.Fatalf("StagedLinks() = %+v, want none after the rollback", staged)
	}
	again := commitProbe(t, x, "probe-a")
	if again.Generation != 2 {
		t.Fatalf("generation after an empty commit = %d, want 2", again.Generation)
	}
	if stats := x.Stats(); stats.RolledBack != 1 || stats.Committed != 1 {
		t.Fatalf("stats = %+v, want one commit and one rollback", stats)
	}
}

// Rejections.

func TestOpenRejectsDuplicateUnknownAndStale(t *testing.T) {
	x := newTestIndex()
	if _, err := x.Open("", 1); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("empty identifier error = %v, want ErrInvalidArgument", err)
	}
	if _, err := x.Open("probe-a", 0); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero generation error = %v, want ErrInvalidArgument", err)
	}
	openProbe(t, x, "probe-a", 1)
	if _, err := x.Open("probe-a", 1); !errors.Is(err, impl.ErrProbeExists) {
		t.Fatalf("duplicate generation error = %v, want ErrProbeExists", err)
	}
	next := openProbe(t, x, "probe-a", 2)
	if next.Generation != 2 {
		t.Fatalf("next generation = %d, want 2", next.Generation)
	}
	if _, err := x.Open("probe-a", 1); !errors.Is(err, impl.ErrStaleGeneration) {
		t.Fatalf("stale generation error = %v, want ErrStaleGeneration", err)
	}
	if _, err := x.Retire("probe-a"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if _, err := x.Open("probe-a", 3); !errors.Is(err, impl.ErrProbeExists) {
		t.Fatalf("reopen tombstoned identifier error = %v, want ErrProbeExists", err)
	}
	if stats := x.Stats(); stats.Rejected < 4 {
		t.Fatalf("stats = %+v, want at least four rejections", stats)
	}
}

func TestAttachRejectsDuplicateLinkAndBadStrength(t *testing.T) {
	x := newTestIndex()
	openProbe(t, x, "probe-a", 1)
	openProbe(t, x, "probe-b", 1)
	openProbe(t, x, "probe-c", 1)
	attachLink(t, x, "probe-a", "probe-b", 2)
	if _, err := x.Attach("probe-a", "probe-b", 3); !errors.Is(err, impl.ErrLinkExists) {
		t.Fatalf("duplicate staged link error = %v, want ErrLinkExists", err)
	}
	commitProbe(t, x, "probe-a")
	if _, err := x.Attach("probe-a", "probe-b", 3); !errors.Is(err, impl.ErrLinkExists) {
		t.Fatalf("duplicate committed link error = %v, want ErrLinkExists", err)
	}
	for _, strength := range []int{0, -1, 9} {
		if _, err := x.Attach("probe-a", "probe-c", strength); !errors.Is(err, impl.ErrInvalidArgument) {
			t.Fatalf("strength %d error = %v, want ErrInvalidArgument", strength, err)
		}
	}
	if _, err := x.Attach("probe-a", "probe-missing", 1); !errors.Is(err, impl.ErrProbeNotFound) {
		t.Fatalf("unknown neighbour error = %v, want ErrProbeNotFound", err)
	}
	if _, err := x.Attach("probe-missing", "probe-a", 1); !errors.Is(err, impl.ErrProbeNotFound) {
		t.Fatalf("unknown probe error = %v, want ErrProbeNotFound", err)
	}
	if _, err := x.Attach("probe-a", "probe-a", 1); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("self link error = %v, want ErrInvalidArgument", err)
	}
	openProbe(t, x, "probe-d", 1)
	if _, err := x.Retire("probe-d"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if _, err := x.Attach("probe-a", "probe-d", 1); !errors.Is(err, impl.ErrProbeRetired) {
		t.Fatalf("retired neighbour error = %v, want ErrProbeRetired", err)
	}
	if got := x.LinkCount("probe-a"); got != 1 {
		t.Fatalf("LinkCount() = %d, want 1", got)
	}
	if staged := x.StagedLinks("probe-a"); len(staged) != 0 {
		t.Fatalf("StagedLinks() = %+v, want none", staged)
	}
}

func TestCommitRejectsRetiredProbe(t *testing.T) {
	x := newTestIndex()
	openProbe(t, x, "probe-a", 1)
	openProbe(t, x, "probe-b", 1)
	if _, err := x.Retire("probe-a"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if _, err := x.Commit("probe-a"); !errors.Is(err, impl.ErrProbeRetired) {
		t.Fatalf("commit after retire error = %v, want ErrProbeRetired", err)
	}
	if _, err := x.Attach("probe-a", "probe-b", 1); !errors.Is(err, impl.ErrProbeRetired) {
		t.Fatalf("attach after retire error = %v, want ErrProbeRetired", err)
	}
	if _, err := x.Rollback("probe-a"); !errors.Is(err, impl.ErrProbeRetired) {
		t.Fatalf("rollback after retire error = %v, want ErrProbeRetired", err)
	}
	if _, err := x.Rebuild("probe-a"); !errors.Is(err, impl.ErrProbeRetired) {
		t.Fatalf("rebuild after retire error = %v, want ErrProbeRetired", err)
	}
	if view, ok := x.Probe("probe-a"); !ok || !view.Retired {
		t.Fatalf("Probe() = %+v/%v, want a retired probe", view, ok)
	}
	if tombstones := x.Tombstones(); len(tombstones) != 1 || tombstones[0] != "probe-a" {
		t.Fatalf("Tombstones() = %v, want [probe-a]", tombstones)
	}
}

// Quotas.

func TestProbeQuotaRejectsExtraProbe(t *testing.T) {
	limits := testProbeLimits()
	limits.MaxProbes = 2
	x := impl.NewLightProbeIndex(limits)
	openProbe(t, x, "probe-a", 1)
	openProbe(t, x, "probe-b", 1)
	if _, err := x.Open("probe-c", 1); !errors.Is(err, impl.ErrProbeCap) {
		t.Fatalf("probe over capacity error = %v, want ErrProbeCap", err)
	}
	if _, err := x.Retire("probe-a"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	openProbe(t, x, "probe-c", 1)
	if ids := x.ProbeIDs(); len(ids) != 2 || ids[0] != "probe-b" || ids[1] != "probe-c" {
		t.Fatalf("ProbeIDs() = %v, want probe-b then probe-c", ids)
	}
	if stats := x.Stats(); stats.Probes != 3 || stats.Retired != 1 {
		t.Fatalf("stats = %+v, want three probes with one retired", stats)
	}
}

func TestLinkQuotaRejectsExtraLink(t *testing.T) {
	limits := testProbeLimits()
	limits.MaxProbes = 4
	limits.MaxLinksPerProbe = 2
	limits.MaxLinksTotal = 3
	x := impl.NewLightProbeIndex(limits)
	openProbe(t, x, "probe-a", 1)
	openProbe(t, x, "probe-b", 1)
	openProbe(t, x, "probe-c", 1)
	openProbe(t, x, "probe-d", 1)
	attachLink(t, x, "probe-a", "probe-b", 1)
	attachLink(t, x, "probe-a", "probe-c", 1)
	if _, err := x.Attach("probe-a", "probe-d", 1); !errors.Is(err, impl.ErrLinkCap) {
		t.Fatalf("probe over capacity error = %v, want ErrLinkCap", err)
	}
	attachLink(t, x, "probe-b", "probe-a", 1)
	if _, err := x.Attach("probe-c", "probe-a", 1); !errors.Is(err, impl.ErrLinkTotalCap) {
		t.Fatalf("index over capacity error = %v, want ErrLinkTotalCap", err)
	}
	if staged := x.StagedLinks("probe-a"); len(staged) != 2 {
		t.Fatalf("StagedLinks() = %+v, want two staged links", staged)
	}
	if got := x.LinkTotal(); got != 0 {
		t.Fatalf("LinkTotal() = %d, want 0 before any commit", got)
	}
}

// Generation and tombstones.

func TestRebuildKeepsGenerationAndOrder(t *testing.T) {
	x := newTestIndex()
	openProbe(t, x, "probe-a", 1)
	openProbe(t, x, "probe-b", 1)
	openProbe(t, x, "probe-c", 1)
	attachLink(t, x, "probe-a", "probe-c", 2)
	attachLink(t, x, "probe-a", "probe-b", 3)
	commitProbe(t, x, "probe-a")
	view, err := x.Rebuild("probe-a")
	if err != nil {
		t.Fatalf("Rebuild failed: %v", err)
	}
	if view.Generation != 2 || view.Links != 2 || view.Strength != 5 {
		t.Fatalf("probe after rebuild = %+v, want two links of strength 5 in generation 2", view)
	}
	neighbours := x.Neighbours("probe-a")
	if len(neighbours) != 2 || neighbours[0] != "probe-b" || neighbours[1] != "probe-c" {
		t.Fatalf("Neighbours() = %v, want probe-b then probe-c", neighbours)
	}
	if _, err := x.Rebuild("probe-missing"); !errors.Is(err, impl.ErrProbeNotFound) {
		t.Fatalf("unknown probe rebuild error = %v, want ErrProbeNotFound", err)
	}
}

func TestRetireWritesTombstoneAndPrunes(t *testing.T) {
	x := newTestIndex()
	openProbe(t, x, "probe-a", 1)
	openProbe(t, x, "probe-b", 1)
	attachLink(t, x, "probe-a", "probe-b", 1)
	if _, err := x.Retire("probe-a"); !errors.Is(err, impl.ErrLinksBusy) {
		t.Fatalf("retire with a staged link error = %v, want ErrLinksBusy", err)
	}
	if _, err := x.Rollback("probe-a"); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if _, err := x.Retire("probe-a"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if !x.Retired("probe-a") {
		t.Fatalf("Retired() = false, want true")
	}
	tombstone, ok := x.Tombstone("probe-a")
	if !ok || tombstone.ID != "probe-a" || tombstone.Generation != 1 || tombstone.Links != 0 || tombstone.Strength != 0 {
		t.Fatalf("Tombstone() = %+v/%v, want a clean tombstone of generation 1", tombstone, ok)
	}
	if _, err := x.Attach("probe-a", "probe-b", 1); !errors.Is(err, impl.ErrProbeRetired) {
		t.Fatalf("attach after retire error = %v, want ErrProbeRetired", err)
	}
	if _, err := x.Retire("probe-b"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	openProbe(t, x, "probe-c", 1)
	if _, err := x.Retire("probe-c"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if got := len(x.Tombstones()); got != 3 {
		t.Fatalf("len(Tombstones()) = %d, want 3", got)
	}
	if got := x.PruneTombstones(2); got != 1 {
		t.Fatalf("PruneTombstones(2) = %d, want 1", got)
	}
	if got := len(x.Tombstones()); got != 2 {
		t.Fatalf("len(Tombstones()) = %d, want 2", got)
	}
	if _, ok := x.Tombstone("probe-a"); ok {
		t.Fatalf("Tombstone() still reports the pruned probe")
	}
	if got := x.PruneTombstones(0); got != 2 {
		t.Fatalf("PruneTombstones(0) = %d, want 2", got)
	}
	if got := len(x.Tombstones()); got != 0 {
		t.Fatalf("len(Tombstones()) = %d, want 0", got)
	}
}

// Export and load.

func TestExportLoadRestoresNeighbourhoodsAndTombstones(t *testing.T) {
	x := newTestIndex()
	openProbe(t, x, "probe-a", 1)
	openProbe(t, x, "probe-b", 1)
	openProbe(t, x, "probe-c", 1)
	attachLink(t, x, "probe-a", "probe-b", 2)
	attachLink(t, x, "probe-a", "probe-c", 3)
	commitProbe(t, x, "probe-a")
	openProbe(t, x, "probe-d", 1)
	attachLink(t, x, "probe-d", "probe-b", 1)
	commitProbe(t, x, "probe-d")
	if _, err := x.Retire("probe-c"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	snapshot, err := x.ExportLedger()
	if err != nil {
		t.Fatalf("ExportLedger failed: %v", err)
	}
	if got := x.EncodedSize(); got <= 0 {
		t.Fatalf("EncodedSize() = %d, want a positive byte count", got)
	}
	restored := impl.NewLightProbeIndex(testProbeLimits())
	if err := restored.LoadLedger(snapshot); err != nil {
		t.Fatalf("LoadLedger failed: %v", err)
	}
	if got := restored.Limits(); got != testProbeLimits() {
		t.Fatalf("restored Limits() = %+v, want %+v", got, testProbeLimits())
	}
	if got := restored.Generation("probe-a"); got != 2 {
		t.Fatalf("restored Generation() = %d, want 2", got)
	}
	neighbours := restored.Neighbours("probe-a")
	if len(neighbours) != 2 || neighbours[0] != "probe-b" || neighbours[1] != "probe-c" {
		t.Fatalf("restored Neighbours() = %v, want probe-b then probe-c", neighbours)
	}
	if got := restored.LinkTotal(); got != 3 {
		t.Fatalf("restored LinkTotal() = %d, want 3", got)
	}
	if tombstones := restored.Tombstones(); len(tombstones) != 1 || tombstones[0] != "probe-c" {
		t.Fatalf("restored Tombstones() = %v, want [probe-c]", tombstones)
	}
	if restored.Stats() != x.Stats() {
		t.Fatalf("restored stats = %+v, want %+v", restored.Stats(), x.Stats())
	}
	if got := restored.CachedBytes(); got <= 0 {
		t.Fatalf("restored CachedBytes() = %d, want a positive byte count", got)
	}
	attachLink(t, restored, "probe-a", "probe-d", 4)
	view := commitProbe(t, restored, "probe-a")
	if view.Generation != 3 || view.Links != 3 {
		t.Fatalf("probe after restore commit = %+v, want three links in generation 3", view)
	}
	if err := x.LoadLedger(impl.ProbeSnapshot{}); !errors.Is(err, impl.ErrBadSnapshot) {
		t.Fatalf("empty snapshot error = %v, want ErrBadSnapshot", err)
	}
	if got := x.Generation("probe-a"); got != 2 {
		t.Fatalf("Generation() after rejected load = %d, want 2", got)
	}
}

// Concurrency.

func TestConcurrentDistinctLinksAllMerged(t *testing.T) {
	limits := testProbeLimits()
	limits.MaxProbes = 32
	limits.MaxLinksPerProbe = 2
	limits.MaxLinksTotal = 32
	x := impl.NewLightProbeIndex(limits)
	openProbe(t, x, "hub", 1)
	const workers = 8
	for i := 0; i < workers; i++ {
		openProbe(t, x, "leaf-"+string(rune('a'+i)), 1)
	}
	var wg sync.WaitGroup
	errs := make([]error, workers)
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func(i int) {
			defer wg.Done()
			leaf := "leaf-" + string(rune('a'+i))
			if _, err := x.Attach(leaf, "hub", 1); err != nil {
				errs[i] = err
				return
			}
			_, errs[i] = x.Commit(leaf)
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("leaf %d failed: %v", i, err)
		}
	}
	if got := x.LinkTotal(); got != workers {
		t.Fatalf("LinkTotal() = %d, want %d", got, workers)
	}
	if stats := x.Stats(); stats.Committed != workers || stats.Links != workers {
		t.Fatalf("stats = %+v, want %d commits with %d links", stats, workers, workers)
	}
	for i := 0; i < workers; i++ {
		leaf := "leaf-" + string(rune('a'+i))
		view, ok := x.Probe(leaf)
		if !ok || view.Generation != 2 || view.Links != 1 {
			t.Fatalf("probe %s = %+v/%v, want one link in generation 2", leaf, view, ok)
		}
	}
}
