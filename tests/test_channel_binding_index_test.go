package task

import (
	"errors"
	"sync"
	"testing"

	impl "gsb/batch70-go-security-channel-binding-index"
)

func testLimits() impl.BindingLimits {
	return impl.BindingLimits{
		MaxChannels:           5,
		MaxBindingsPerChannel: 4,
		MaxWeightPerChannel:   1000,
		MaxOutstandingGroups:  4,
		MaxTombstones:         6,
	}
}

func newTestIndex() *impl.ChannelBindingIndex {
	return impl.NewChannelBindingIndex(testLimits())
}

func openChannel(t *testing.T, index *impl.ChannelBindingIndex, channel string, generation uint64, capacity int) impl.ChannelView {
	t.Helper()
	view, err := index.Open(channel, generation, capacity)
	if err != nil {
		t.Fatalf("Open(%q, %d, %d) failed: %v", channel, generation, capacity, err)
	}
	return view
}

func attachBinding(t *testing.T, index *impl.ChannelBindingIndex, channel, binding, peer string, weight int) impl.BindingView {
	t.Helper()
	view, err := index.Attach(channel, binding, peer, weight)
	if err != nil {
		t.Fatalf("Attach(%q, %q, %q, %d) failed: %v", channel, binding, peer, weight, err)
	}
	return view
}

func commitGroup(t *testing.T, index *impl.ChannelBindingIndex, channel string, generation, group uint64, binding string) impl.GroupView {
	t.Helper()
	view, err := index.Commit(channel, generation, group, binding)
	if err != nil {
		t.Fatalf("Commit(%q, %d, %d, %q) failed: %v", channel, generation, group, binding, err)
	}
	return view
}

// Construction and limits.

func TestNewIndexStartsEmptyAndOpensChannel(t *testing.T) {
	index := newTestIndex()
	if got := len(index.Channels()); got != 0 {
		t.Fatalf("len(Channels()) = %d, want 0", got)
	}
	if got := index.Limits(); got != testLimits() {
		t.Fatalf("Limits() = %+v, want %+v", got, testLimits())
	}
	view := openChannel(t, index, "tls-edge-1", 1, 200)
	if view.ID != "tls-edge-1" || view.Generation != 1 || view.Capacity != 200 || view.Used != 0 || view.Bindings != 0 || view.Groups != 0 || view.Retired {
		t.Fatalf("channel view = %+v, want generation 1 with a capacity of 200", view)
	}
	if got := index.Generation("tls-edge-1"); got != 1 {
		t.Fatalf("Generation() = %d, want 1", got)
	}
	if stats := index.Stats(); stats.Channels != 1 || stats.Bindings != 0 || stats.Weight != 0 || stats.Groups != 0 {
		t.Fatalf("stats = %+v, want one channel without bindings", stats)
	}
}

func TestApplyLimitsReplacesAndRejectsInvalid(t *testing.T) {
	index := newTestIndex()
	limits := impl.BindingLimits{
		MaxChannels:           2,
		MaxBindingsPerChannel: 2,
		MaxWeightPerChannel:   60,
		MaxOutstandingGroups:  2,
		MaxTombstones:         2,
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
	cases := []impl.BindingLimits{
		{MaxChannels: 0, MaxBindingsPerChannel: 2, MaxWeightPerChannel: 60, MaxOutstandingGroups: 2, MaxTombstones: 2},
		{MaxChannels: 2, MaxBindingsPerChannel: 0, MaxWeightPerChannel: 60, MaxOutstandingGroups: 2, MaxTombstones: 2},
		{MaxChannels: 2, MaxBindingsPerChannel: 2, MaxWeightPerChannel: 0, MaxOutstandingGroups: 2, MaxTombstones: 2},
		{MaxChannels: 2, MaxBindingsPerChannel: 2, MaxWeightPerChannel: 60, MaxOutstandingGroups: 0, MaxTombstones: 2},
		{MaxChannels: 2, MaxBindingsPerChannel: 2, MaxWeightPerChannel: 60, MaxOutstandingGroups: 2, MaxTombstones: 0},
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

func TestOpenRegistersChannelGeneration(t *testing.T) {
	index := newTestIndex()
	view := openChannel(t, index, "tls-edge-1", 2, 300)
	if view.ID != "tls-edge-1" || view.Generation != 2 || view.Capacity != 300 || view.Used != 0 || view.Bindings != 0 || view.Groups != 0 || view.Retired {
		t.Fatalf("channel view = %+v, want generation 2 with a capacity of 300", view)
	}
	if stored, ok := index.Channel("tls-edge-1"); !ok || stored.Capacity != 300 || stored.Generation != 2 {
		t.Fatalf("Channel() = %+v/%v, want the registered channel", stored, ok)
	}
	if ids := index.Channels(); len(ids) != 1 || ids[0] != "tls-edge-1" {
		t.Fatalf("Channels() = %+v, want [tls-edge-1]", ids)
	}
	if got := index.Remaining("tls-edge-1"); got != 300 {
		t.Fatalf("Remaining() = %d, want 300", got)
	}
}

func TestAttachRegistersBinding(t *testing.T) {
	index := newTestIndex()
	openChannel(t, index, "tls-edge-1", 1, 200)
	view := attachBinding(t, index, "tls-edge-1", "cert-sha256:aa11", "peer-7", 40)
	if view.Channel != "tls-edge-1" || view.Binding != "cert-sha256:aa11" || view.Peer != "peer-7" || view.Weight != 40 || view.Generation != 1 || view.Grouped {
		t.Fatalf("binding = %+v, want a pending forty weight binding", view)
	}
	if stored, ok := index.Binding("tls-edge-1", "cert-sha256:aa11"); !ok || stored.Weight != 40 || stored.Grouped {
		t.Fatalf("Binding() = %+v/%v, want the registered binding", stored, ok)
	}
	if bindings := index.Bindings("tls-edge-1"); len(bindings) != 1 || bindings[0].Binding != "cert-sha256:aa11" {
		t.Fatalf("Bindings() = %+v, want one binding", bindings)
	}
	if got := index.Remaining("tls-edge-1"); got != 160 {
		t.Fatalf("Remaining() = %d, want 160", got)
	}
	if stats := index.Stats(); stats.Bindings != 1 || stats.Weight != 40 {
		t.Fatalf("stats = %+v, want one binding holding forty weight", stats)
	}
}

func TestCommitGroupsAndRollbackUngroups(t *testing.T) {
	index := newTestIndex()
	openChannel(t, index, "tls-edge-1", 1, 300)
	attachBinding(t, index, "tls-edge-1", "cert-sha256:aa11", "peer-7", 40)
	group := commitGroup(t, index, "tls-edge-1", 1, 9, "cert-sha256:aa11")
	if group.Channel != "tls-edge-1" || group.Group != 9 || group.Binding != "cert-sha256:aa11" || group.Weight != 40 || group.Generation != 1 {
		t.Fatalf("group = %+v, want group 9 folding the binding", group)
	}
	if got := index.Outstanding("tls-edge-1"); got != 1 {
		t.Fatalf("Outstanding() = %d, want 1", got)
	}
	if stored, ok := index.Group("tls-edge-1", 9); !ok || stored.Weight != 40 {
		t.Fatalf("Group() = %+v/%v, want the committed group", stored, ok)
	}
	if binding, ok := index.Binding("tls-edge-1", "cert-sha256:aa11"); !ok || !binding.Grouped {
		t.Fatalf("Binding() = %+v/%v, want a grouped binding", binding, ok)
	}
	if err := index.Rollback("tls-edge-1", 9); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if binding, ok := index.Binding("tls-edge-1", "cert-sha256:aa11"); !ok || binding.Grouped {
		t.Fatalf("Binding() after rollback = %+v/%v, want a pending binding", binding, ok)
	}
	if got := index.Outstanding("tls-edge-1"); got != 0 {
		t.Fatalf("Outstanding() after rollback = %d, want 0", got)
	}
	if groups := index.Groups("tls-edge-1"); len(groups) != 0 {
		t.Fatalf("Groups() after rollback = %+v, want none", groups)
	}
	if err := index.Rollback("tls-edge-1", 10); !errors.Is(err, impl.ErrGroupNotFound) {
		t.Fatalf("unknown group rollback error = %v, want ErrGroupNotFound", err)
	}
	if stats := index.Stats(); stats.RolledBack != 1 || stats.Groups != 0 || stats.Weight != 40 {
		t.Fatalf("stats = %+v, want one rollback with the binding still holding forty weight", stats)
	}
}

// Rejections.

func TestOpenRejectsStaleAndDuplicateGeneration(t *testing.T) {
	index := newTestIndex()
	openChannel(t, index, "tls-edge-1", 1, 100)
	if _, err := index.Open("tls-edge-1", 1, 100); !errors.Is(err, impl.ErrChannelExists) {
		t.Fatalf("duplicate generation error = %v, want ErrChannelExists", err)
	}
	if _, err := index.Open("tls-edge-1", 0, 100); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero generation error = %v, want ErrInvalidArgument", err)
	}
	next := openChannel(t, index, "tls-edge-1", 2, 120)
	if next.Generation != 2 || next.Capacity != 120 {
		t.Fatalf("next generation = %+v, want generation 2 with a capacity of 120", next)
	}
	if _, err := index.Open("tls-edge-1", 1, 100); !errors.Is(err, impl.ErrStaleGeneration) {
		t.Fatalf("stale generation error = %v, want ErrStaleGeneration", err)
	}
}

func TestAttachRejectsDuplicateAndZeroWeight(t *testing.T) {
	index := newTestIndex()
	openChannel(t, index, "tls-edge-1", 1, 200)
	attachBinding(t, index, "tls-edge-1", "cert-sha256:aa11", "peer-7", 40)
	if _, err := index.Attach("tls-edge-1", "cert-sha256:aa11", "peer-8", 10); !errors.Is(err, impl.ErrBindingExists) {
		t.Fatalf("duplicate binding error = %v, want ErrBindingExists", err)
	}
	if _, err := index.Attach("tls-edge-1", "cert-sha256:bb22", "peer-7", 0); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero weight error = %v, want ErrInvalidArgument", err)
	}
	if _, err := index.Attach("tls-edge-1", "cert-sha256:bb22", "", 10); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("empty peer error = %v, want ErrInvalidArgument", err)
	}
	if _, err := index.Attach("tls-edge-1", "", "peer-7", 10); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("empty binding error = %v, want ErrInvalidArgument", err)
	}
	if _, err := index.Attach("tls-missing", "cert-sha256:bb22", "peer-7", 10); !errors.Is(err, impl.ErrChannelNotFound) {
		t.Fatalf("unknown channel error = %v, want ErrChannelNotFound", err)
	}
	if got := len(index.Bindings("tls-edge-1")); got != 1 {
		t.Fatalf("len(Bindings()) after rejections = %d, want 1", got)
	}
}

func TestCommitRejectsDuplicateGroupAndGroupedBinding(t *testing.T) {
	index := newTestIndex()
	openChannel(t, index, "tls-edge-1", 1, 200)
	attachBinding(t, index, "tls-edge-1", "cert-sha256:aa11", "peer-7", 20)
	attachBinding(t, index, "tls-edge-1", "cert-sha256:bb22", "peer-8", 20)
	if _, err := index.Commit("tls-edge-1", 2, 1, "cert-sha256:aa11"); !errors.Is(err, impl.ErrStaleGeneration) {
		t.Fatalf("stale generation error = %v, want ErrStaleGeneration", err)
	}
	if _, err := index.Commit("tls-edge-1", 1, 1, "cert-sha256:cc33"); !errors.Is(err, impl.ErrBindingNotFound) {
		t.Fatalf("unknown binding error = %v, want ErrBindingNotFound", err)
	}
	commitGroup(t, index, "tls-edge-1", 1, 1, "cert-sha256:aa11")
	if _, err := index.Commit("tls-edge-1", 1, 1, "cert-sha256:bb22"); !errors.Is(err, impl.ErrGroupExists) {
		t.Fatalf("duplicate group error = %v, want ErrGroupExists", err)
	}
	if _, err := index.Commit("tls-edge-1", 1, 2, "cert-sha256:aa11"); !errors.Is(err, impl.ErrBindingGrouped) {
		t.Fatalf("repeated binding error = %v, want ErrBindingGrouped", err)
	}
	if got := index.Outstanding("tls-edge-1"); got != 1 {
		t.Fatalf("Outstanding() after rejections = %d, want 1", got)
	}
	if stats := index.Stats(); stats.Rejected == 0 || stats.Groups != 1 {
		t.Fatalf("stats = %+v, want one group and recorded rejections", stats)
	}
}

// Quotas.

func TestChannelQuotaRejectsExtraChannel(t *testing.T) {
	limits := testLimits()
	limits.MaxChannels = 2
	index := impl.NewChannelBindingIndex(limits)
	openChannel(t, index, "tls-a", 1, 50)
	openChannel(t, index, "tls-b", 1, 50)
	if _, err := index.Open("tls-c", 1, 50); !errors.Is(err, impl.ErrChannelCap) {
		t.Fatalf("channel over capacity error = %v, want ErrChannelCap", err)
	}
	if err := index.Retire("tls-a"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	openChannel(t, index, "tls-c", 1, 50)
	if got := len(index.Channels()); got != 2 {
		t.Fatalf("len(Channels()) = %d, want 2 active channels", got)
	}
}

func TestBindingAndWeightQuotaRejectsExtra(t *testing.T) {
	limits := testLimits()
	limits.MaxBindingsPerChannel = 2
	limits.MaxWeightPerChannel = 25
	index := impl.NewChannelBindingIndex(limits)
	openChannel(t, index, "tls-edge-1", 1, 100)
	attachBinding(t, index, "tls-edge-1", "cert-sha256:aa11", "peer-7", 10)
	attachBinding(t, index, "tls-edge-1", "cert-sha256:bb22", "peer-8", 10)
	if _, err := index.Attach("tls-edge-1", "cert-sha256:cc33", "peer-9", 5); !errors.Is(err, impl.ErrBindingCap) {
		t.Fatalf("binding over capacity error = %v, want ErrBindingCap", err)
	}
	openChannel(t, index, "tls-audit", 1, 100)
	attachBinding(t, index, "tls-audit", "cert-sha256:dd44", "peer-1", 15)
	if _, err := index.Attach("tls-audit", "cert-sha256:ee55", "peer-2", 11); !errors.Is(err, impl.ErrWeightExhausted) {
		t.Fatalf("weight quota error = %v, want ErrWeightExhausted", err)
	}
	if got := len(index.Bindings("tls-edge-1")); got != 2 {
		t.Fatalf("len(Bindings()) = %d, want 2", got)
	}
}

// Generations and tombstones.

func TestOpenNextGenerationClearsBindingsAndGroups(t *testing.T) {
	index := newTestIndex()
	openChannel(t, index, "tls-edge-1", 1, 200)
	attachBinding(t, index, "tls-edge-1", "cert-sha256:aa11", "peer-7", 30)
	commitGroup(t, index, "tls-edge-1", 1, 1, "cert-sha256:aa11")
	next := openChannel(t, index, "tls-edge-1", 2, 120)
	if next.Generation != 2 || next.Capacity != 120 || next.Used != 0 || next.Bindings != 0 || next.Groups != 0 {
		t.Fatalf("channel view = %+v, want a clean generation 2 with a capacity of 120", next)
	}
	if _, ok := index.Binding("tls-edge-1", "cert-sha256:aa11"); ok {
		t.Fatalf("Binding() still reports a binding of the old generation")
	}
	if got := index.Outstanding("tls-edge-1"); got != 0 {
		t.Fatalf("Outstanding() after the switch = %d, want 0", got)
	}
	if _, err := index.Commit("tls-edge-1", 1, 2, "cert-sha256:bb22"); !errors.Is(err, impl.ErrStaleGeneration) {
		t.Fatalf("commit on the old generation error = %v, want ErrStaleGeneration", err)
	}
	attachBinding(t, index, "tls-edge-1", "cert-sha256:bb22", "peer-8", 20)
	if got := index.Remaining("tls-edge-1"); got != 100 {
		t.Fatalf("Remaining() = %d, want 100", got)
	}
}

func TestRetireWritesTombstoneAndPrunes(t *testing.T) {
	index := newTestIndex()
	if err := index.Retire("tls-missing"); !errors.Is(err, impl.ErrChannelNotFound) {
		t.Fatalf("unknown retire error = %v, want ErrChannelNotFound", err)
	}
	openChannel(t, index, "tls-edge-1", 1, 200)
	attachBinding(t, index, "tls-edge-1", "cert-sha256:aa11", "peer-7", 30)
	commitGroup(t, index, "tls-edge-1", 1, 1, "cert-sha256:aa11")
	if err := index.Retire("tls-edge-1"); !errors.Is(err, impl.ErrChannelBusy) {
		t.Fatalf("retire with a grouped binding error = %v, want ErrChannelBusy", err)
	}
	if err := index.Rollback("tls-edge-1", 1); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if err := index.Retire("tls-edge-1"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if !index.Retired("tls-edge-1") {
		t.Fatalf("Retired() = false, want true")
	}
	if view, ok := index.Channel("tls-edge-1"); !ok || !view.Retired || view.Used != 0 || view.Bindings != 0 || view.Groups != 0 {
		t.Fatalf("Channel() = %+v/%v, want a clean retired channel", view, ok)
	}
	tombstone, ok := index.Tombstone("tls-edge-1")
	if !ok || tombstone.Channel != "tls-edge-1" || tombstone.Generation != 1 || tombstone.Bindings != 1 || tombstone.Weight != 30 || tombstone.Groups != 1 {
		t.Fatalf("Tombstone() = %+v/%v, want one tombstone holding the purged binding", tombstone, ok)
	}
	if _, err := index.Attach("tls-edge-1", "cert-sha256:bb22", "peer-8", 10); !errors.Is(err, impl.ErrChannelRetired) {
		t.Fatalf("attach after retire error = %v, want ErrChannelRetired", err)
	}
	if err := index.Retire("tls-edge-1"); !errors.Is(err, impl.ErrChannelRetired) {
		t.Fatalf("repeated retire error = %v, want ErrChannelRetired", err)
	}
	for _, channel := range []string{"tls-b", "tls-c"} {
		openChannel(t, index, channel, 1, 20)
		if err := index.Retire(channel); err != nil {
			t.Fatalf("Retire(%q) failed: %v", channel, err)
		}
	}
	if got := len(index.Tombstones()); got != 3 {
		t.Fatalf("len(Tombstones()) = %d, want 3", got)
	}
	if got := index.PruneTombstones(2); got != 1 {
		t.Fatalf("PruneTombstones(2) = %d, want 1", got)
	}
	if got := len(index.Tombstones()); got != 2 {
		t.Fatalf("len(Tombstones()) = %d, want 2", got)
	}
	if _, ok := index.Tombstone("tls-edge-1"); ok {
		t.Fatalf("Tombstone() still reports the pruned channel")
	}
}

// Export and load.

func TestExportLoadRoundTripRestoresIndex(t *testing.T) {
	index := newTestIndex()
	openChannel(t, index, "tls-edge-1", 1, 300)
	attachBinding(t, index, "tls-edge-1", "cert-sha256:aa11", "peer-7", 40)
	commitGroup(t, index, "tls-edge-1", 1, 1, "cert-sha256:aa11")
	openChannel(t, index, "tls-edge-2", 1, 100)
	attachBinding(t, index, "tls-edge-2", "cert-sha256:bb22", "peer-8", 10)
	if err := index.Retire("tls-edge-2"); err != nil {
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
	restored := impl.NewChannelBindingIndex(testLimits())
	if err := restored.LoadLedger(snapshot); err != nil {
		t.Fatalf("LoadLedger failed: %v", err)
	}
	if got := restored.Limits(); got != testLimits() {
		t.Fatalf("restored Limits() = %+v, want %+v", got, testLimits())
	}
	view, ok := restored.Channel("tls-edge-1")
	if !ok || view.Generation != 1 || view.Capacity != 300 || view.Used != 40 || view.Bindings != 1 || view.Groups != 1 {
		t.Fatalf("restored Channel() = %+v/%v, want one grouped binding holding forty weight", view, ok)
	}
	if binding, ok := restored.Binding("tls-edge-1", "cert-sha256:aa11"); !ok || !binding.Grouped || binding.Weight != 40 {
		t.Fatalf("restored Binding() = %+v/%v, want the grouped binding", binding, ok)
	}
	if group, ok := restored.Group("tls-edge-1", 1); !ok || group.Binding != "cert-sha256:aa11" || group.Weight != 40 {
		t.Fatalf("restored Group() = %+v/%v, want the committed group", group, ok)
	}
	if got := restored.Outstanding("tls-edge-1"); got != 1 {
		t.Fatalf("restored Outstanding() = %d, want 1", got)
	}
	if got := restored.Remaining("tls-edge-1"); got != 260 {
		t.Fatalf("restored Remaining() = %d, want 260", got)
	}
	if tombstones := restored.Tombstones(); len(tombstones) != 1 || tombstones[0].Channel != "tls-edge-2" || tombstones[0].Bindings != 1 || tombstones[0].Weight != 10 {
		t.Fatalf("restored Tombstones() = %+v, want the retired channel tombstone", tombstones)
	}
	if stats := restored.Stats(); stats.Channels != 1 || stats.Retired != 1 || stats.Bindings != 1 || stats.Weight != 40 || stats.Groups != 1 || stats.Tombstones != 1 {
		t.Fatalf("restored stats = %+v, want one active channel and one tombstone", stats)
	}
}

func TestLoadLedgerRejectsMalformedAndKeepsState(t *testing.T) {
	index := newTestIndex()
	openChannel(t, index, "tls-edge-1", 1, 100)
	attachBinding(t, index, "tls-edge-1", "cert-sha256:aa11", "peer-7", 25)
	commitGroup(t, index, "tls-edge-1", 1, 1, "cert-sha256:aa11")
	if err := index.LoadLedger(impl.BindingSnapshot{}); !errors.Is(err, impl.ErrBadSnapshot) {
		t.Fatalf("empty snapshot error = %v, want ErrBadSnapshot", err)
	}
	if got := index.Remaining("tls-edge-1"); got != 75 {
		t.Fatalf("Remaining() after rejected load = %d, want 75", got)
	}
	if binding, ok := index.Binding("tls-edge-1", "cert-sha256:aa11"); !ok || !binding.Grouped {
		t.Fatalf("Binding() after rejected load = %+v/%v, want the grouped binding", binding, ok)
	}
	if got := index.Outstanding("tls-edge-1"); got != 1 {
		t.Fatalf("Outstanding() after rejected load = %d, want 1", got)
	}
	if got := len(index.Channels()); got != 1 {
		t.Fatalf("len(Channels()) after rejected load = %d, want 1", got)
	}
}

// Concurrency.

func TestConcurrentAttachDifferentBindings(t *testing.T) {
	limits := testLimits()
	limits.MaxBindingsPerChannel = 8
	limits.MaxWeightPerChannel = 1000
	index := impl.NewChannelBindingIndex(limits)
	openChannel(t, index, "tls-edge-1", 1, 800)
	const workers = 8
	var wg sync.WaitGroup
	errs := make([]error, workers)
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func(i int) {
			defer wg.Done()
			_, errs[i] = index.Attach("tls-edge-1", bindingID(i), "peer-1", 10)
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("binding %d attach failed: %v", i, err)
		}
	}
	if got := len(index.Bindings("tls-edge-1")); got != workers {
		t.Fatalf("len(Bindings()) = %d, want %d", got, workers)
	}
	if got := index.Remaining("tls-edge-1"); got != 800-workers*10 {
		t.Fatalf("Remaining() = %d, want %d", got, 800-workers*10)
	}
	if stats := index.Stats(); stats.Bindings != workers || stats.Rejected != 0 {
		t.Fatalf("stats = %+v, want %d registered bindings", stats, workers)
	}
}

func bindingID(i int) string {
	return "cert-sha256:" + string(rune('a'+i))
}
