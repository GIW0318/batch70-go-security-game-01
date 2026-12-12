package task

import (
	"errors"
	"sync"
	"testing"

	impl "gsb/batch70-go-game-collision-layer-ledger"
)

func testLayerLimits() impl.LayerLimits {
	return impl.LayerLimits{
		MaxLayers:          8,
		MaxMembersPerLayer: 4,
		MaxMaskBits:        8,
		MaxCommittedMasks:  16,
		MaxTombstones:      4,
	}
}

func newTestLedger() *impl.CollisionLayerLedger {
	return impl.NewCollisionLayerLedger(testLayerLimits())
}

func openLayer(t *testing.T, ledger *impl.CollisionLayerLedger, id string, generation uint64, mask uint64) impl.LayerView {
	t.Helper()
	view, err := ledger.Open(id, generation, mask)
	if err != nil {
		t.Fatalf("Open(%q, %d, %#x) failed: %v", id, generation, mask, err)
	}
	return view
}

func attachMember(t *testing.T, ledger *impl.CollisionLayerLedger, id, entity string) impl.MemberView {
	t.Helper()
	member, err := ledger.Attach(id, entity)
	if err != nil {
		t.Fatalf("Attach(%q, %q) failed: %v", id, entity, err)
	}
	return member
}

func commitMask(t *testing.T, ledger *impl.CollisionLayerLedger, id, entity string, mask uint64) impl.MaskView {
	t.Helper()
	committed, err := ledger.Commit(id, entity, mask)
	if err != nil {
		t.Fatalf("Commit(%q, %q, %#x) failed: %v", id, entity, mask, err)
	}
	return committed
}

// Construction and limits.

func TestNewLedgerStartsEmpty(t *testing.T) {
	ledger := newTestLedger()
	if got := len(ledger.LayerIDs()); got != 0 {
		t.Fatalf("len(LayerIDs()) = %d, want 0", got)
	}
	if view, ok := ledger.Layer("layer-a"); ok {
		t.Fatalf("Layer() = %+v, want no layer", view)
	}
	if got := ledger.Generation("layer-a"); got != 0 {
		t.Fatalf("Generation() = %d, want 0", got)
	}
	if got := ledger.CachedBytes(); got != 0 {
		t.Fatalf("CachedBytes() = %d, want 0", got)
	}
	view := openLayer(t, ledger, "layer-a", 1, 0x0f)
	if view.Members != 0 || view.Committed != 0 || view.Retired {
		t.Fatalf("layer view = %+v, want an empty fresh layer", view)
	}
}

func TestApplyLimitsReplacesBounds(t *testing.T) {
	ledger := newTestLedger()
	limits := impl.LayerLimits{
		MaxLayers:          3,
		MaxMembersPerLayer: 2,
		MaxMaskBits:        4,
		MaxCommittedMasks:  2,
		MaxTombstones:      2,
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
	openLayer(t, ledger, "layer-a", 1, 0x0f)
}

func TestApplyLimitsRejectsInvalidAndKeepsOld(t *testing.T) {
	ledger := newTestLedger()
	cases := []impl.LayerLimits{
		{MaxLayers: 0, MaxMembersPerLayer: 2, MaxMaskBits: 4, MaxCommittedMasks: 2, MaxTombstones: 2},
		{MaxLayers: 3, MaxMembersPerLayer: 0, MaxMaskBits: 4, MaxCommittedMasks: 2, MaxTombstones: 2},
		{MaxLayers: 3, MaxMembersPerLayer: 2, MaxMaskBits: 0, MaxCommittedMasks: 2, MaxTombstones: 2},
		{MaxLayers: 3, MaxMembersPerLayer: 2, MaxMaskBits: 4, MaxCommittedMasks: 0, MaxTombstones: 2},
		{MaxLayers: 3, MaxMembersPerLayer: 2, MaxMaskBits: 4, MaxCommittedMasks: 2, MaxTombstones: 0},
	}
	for i, limits := range cases {
		if _, err := ledger.ApplyLimits(limits); !errors.Is(err, impl.ErrInvalidArgument) {
			t.Fatalf("case %d: ApplyLimits error = %v, want ErrInvalidArgument", i, err)
		}
	}
	if got := ledger.Limits(); got != testLayerLimits() {
		t.Fatalf("Limits() = %+v, want the original bounds", got)
	}
}

// Main lifecycle.

func TestOpenRegistersLayerGeneration(t *testing.T) {
	ledger := newTestLedger()
	view := openLayer(t, ledger, "layer-a", 1, 0x0f)
	if view.ID != "layer-a" || view.Generation != 1 || view.Mask != 0x0f || view.Members != 0 || view.Committed != 0 || view.Retired {
		t.Fatalf("layer view = %+v, want generation 1 with mask 0x0f", view)
	}
	stored, ok := ledger.Layer("layer-a")
	if !ok || stored.Mask != 0x0f || stored.Generation != 1 {
		t.Fatalf("Layer() = %+v/%v, want the registered layer", stored, ok)
	}
	if got := ledger.Generation("layer-a"); got != 1 {
		t.Fatalf("Generation() = %d, want 1", got)
	}
	if got := ledger.LayerIDs(); len(got) != 1 || got[0] != "layer-a" {
		t.Fatalf("LayerIDs() = %v, want [layer-a]", got)
	}
	if stats := ledger.Stats(); stats.Layers != 1 || stats.Members != 0 || stats.Committed != 0 {
		t.Fatalf("stats = %+v, want one layer without members", stats)
	}
}

func TestAttachAddsMemberToLayer(t *testing.T) {
	ledger := newTestLedger()
	openLayer(t, ledger, "layer-a", 1, 0x0f)
	member := attachMember(t, ledger, "layer-a", "entity-a")
	if member.Layer != "layer-a" || member.Entity != "entity-a" || member.Generation != 1 {
		t.Fatalf("member = %+v, want entity-a on generation 1", member)
	}
	stored, ok := ledger.Member("layer-a", "entity-a")
	if !ok || stored.Entity != "entity-a" {
		t.Fatalf("Member() = %+v/%v, want the attached entity", stored, ok)
	}
	if members := ledger.Members("layer-a"); len(members) != 1 || members[0].Entity != "entity-a" {
		t.Fatalf("Members() = %+v, want one entity", members)
	}
	if view, ok := ledger.Layer("layer-a"); !ok || view.Members != 1 {
		t.Fatalf("Layer() = %+v/%v, want one member on the layer", view, ok)
	}
	if stats := ledger.Stats(); stats.Members != 1 {
		t.Fatalf("stats = %+v, want one member", stats)
	}
}

func TestCommitRecordsMaskAndConflict(t *testing.T) {
	ledger := newTestLedger()
	openLayer(t, ledger, "layer-a", 1, 0xff)
	attachMember(t, ledger, "layer-a", "entity-a")
	attachMember(t, ledger, "layer-a", "entity-b")
	first := commitMask(t, ledger, "layer-a", "entity-a", 0x0f)
	if first.Mask != 0x0f || first.Conflicts != 0 || first.Generation != 1 {
		t.Fatalf("first mask = %+v, want 0x0f without conflicts", first)
	}
	second := commitMask(t, ledger, "layer-a", "entity-b", 0x03)
	if second.Mask != 0x03 || second.Conflicts != 1 {
		t.Fatalf("second mask = %+v, want 0x03 with one conflict", second)
	}
	if stored, ok := ledger.Mask("layer-a", "entity-b"); !ok || stored.Conflicts != 1 {
		t.Fatalf("Mask() = %+v/%v, want the conflicting mask", stored, ok)
	}
	conflicts := ledger.Conflicts("layer-a")
	if len(conflicts) != 1 || conflicts[0].Entity != "entity-a" || conflicts[0].Other != "entity-b" || conflicts[0].Mask != 0x0f || conflicts[0].OtherMask != 0x03 {
		t.Fatalf("Conflicts() = %+v, want one overlapping pair", conflicts)
	}
	if view, ok := ledger.Layer("layer-a"); !ok || view.Committed != 2 {
		t.Fatalf("Layer() = %+v/%v, want two committed masks", view, ok)
	}
	if stats := ledger.Stats(); stats.Committed != 2 || stats.Conflicts != 1 || stats.Compares == 0 {
		t.Fatalf("stats = %+v, want two commits and one conflict", stats)
	}
}

func TestRollbackClearsMaskAndConflicts(t *testing.T) {
	ledger := newTestLedger()
	openLayer(t, ledger, "layer-a", 1, 0xff)
	attachMember(t, ledger, "layer-a", "entity-a")
	attachMember(t, ledger, "layer-a", "entity-b")
	commitMask(t, ledger, "layer-a", "entity-a", 0x0f)
	commitMask(t, ledger, "layer-a", "entity-b", 0x01)
	if err := ledger.Rollback("layer-a", "entity-a"); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if _, ok := ledger.Mask("layer-a", "entity-a"); ok {
		t.Fatalf("Mask() still reports the rolled back entity")
	}
	if got := len(ledger.Conflicts("layer-a")); got != 0 {
		t.Fatalf("len(Conflicts()) = %d, want 0", got)
	}
	if view, ok := ledger.Layer("layer-a"); !ok || view.Committed != 1 {
		t.Fatalf("Layer() = %+v/%v, want one committed mask left", view, ok)
	}
	if remaining, ok := ledger.Mask("layer-a", "entity-b"); !ok || remaining.Conflicts != 0 {
		t.Fatalf("Mask() = %+v/%v, want the surviving mask without conflicts", remaining, ok)
	}
	if stats := ledger.Stats(); stats.RolledBack != 1 || stats.Committed != 2 {
		t.Fatalf("stats = %+v, want one rollback after two commits", stats)
	}
	if err := ledger.Rollback("layer-a", "entity-a"); !errors.Is(err, impl.ErrMaskNotFound) {
		t.Fatalf("second rollback error = %v, want ErrMaskNotFound", err)
	}
}

func TestOpenNextGenerationClearsMasksAndKeepsMembers(t *testing.T) {
	ledger := newTestLedger()
	openLayer(t, ledger, "layer-a", 1, 0xff)
	attachMember(t, ledger, "layer-a", "entity-a")
	attachMember(t, ledger, "layer-a", "entity-b")
	commitMask(t, ledger, "layer-a", "entity-a", 0x0f)
	commitMask(t, ledger, "layer-a", "entity-b", 0x01)
	next := openLayer(t, ledger, "layer-a", 2, 0x1f)
	if next.Generation != 2 || next.Mask != 0x1f || next.Members != 2 || next.Committed != 0 {
		t.Fatalf("layer view = %+v, want generation 2 with two members and no masks", next)
	}
	if _, ok := ledger.Mask("layer-a", "entity-a"); ok {
		t.Fatalf("Mask() still reports a mask of the old generation")
	}
	if got := len(ledger.Conflicts("layer-a")); got != 0 {
		t.Fatalf("len(Conflicts()) = %d, want 0 after the switch", got)
	}
	if got := ledger.Generation("layer-a"); got != 2 {
		t.Fatalf("Generation() = %d, want 2", got)
	}
	tombstone, ok := ledger.Tombstone("layer-a")
	if !ok || tombstone.Generation != 1 || tombstone.Members != 2 || tombstone.Committed != 2 {
		t.Fatalf("Tombstone() = %+v/%v, want the retired first generation", tombstone, ok)
	}
	commitMask(t, ledger, "layer-a", "entity-a", 0x01)
	if view, ok := ledger.Layer("layer-a"); !ok || view.Committed != 1 {
		t.Fatalf("Layer() = %+v/%v, want one commit on generation 2", view, ok)
	}
}

// Rejections.

func TestOpenRejectsDuplicateAndStaleGeneration(t *testing.T) {
	ledger := newTestLedger()
	openLayer(t, ledger, "layer-a", 1, 0x0f)
	if _, err := ledger.Open("layer-a", 1, 0x0f); !errors.Is(err, impl.ErrLayerExists) {
		t.Fatalf("duplicate generation error = %v, want ErrLayerExists", err)
	}
	if _, err := ledger.Open("layer-a", 0, 0x0f); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero generation error = %v, want ErrInvalidArgument", err)
	}
	openLayer(t, ledger, "layer-a", 2, 0x1f)
	if _, err := ledger.Open("layer-a", 1, 0x0f); !errors.Is(err, impl.ErrStaleGeneration) {
		t.Fatalf("stale generation error = %v, want ErrStaleGeneration", err)
	}
}

func TestAttachRejectsDuplicateUnknownAndRetired(t *testing.T) {
	ledger := newTestLedger()
	openLayer(t, ledger, "layer-a", 1, 0x0f)
	attachMember(t, ledger, "layer-a", "entity-a")
	if _, err := ledger.Attach("layer-a", "entity-a"); !errors.Is(err, impl.ErrMemberExists) {
		t.Fatalf("duplicate member error = %v, want ErrMemberExists", err)
	}
	if _, err := ledger.Attach("layer-missing", "entity-a"); !errors.Is(err, impl.ErrLayerNotFound) {
		t.Fatalf("unknown layer error = %v, want ErrLayerNotFound", err)
	}
	if err := ledger.Retire("layer-a"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if _, err := ledger.Attach("layer-a", "entity-b"); !errors.Is(err, impl.ErrLayerRetired) {
		t.Fatalf("retired layer error = %v, want ErrLayerRetired", err)
	}
	if members := ledger.Members("layer-a"); len(members) != 1 {
		t.Fatalf("Members() = %+v, want the one attached entity", members)
	}
}

func TestCommitRejectsDuplicateUnknownAndOverQuota(t *testing.T) {
	limits := testLayerLimits()
	limits.MaxCommittedMasks = 2
	ledger := impl.NewCollisionLayerLedger(limits)
	openLayer(t, ledger, "layer-a", 1, 0xff)
	attachMember(t, ledger, "layer-a", "entity-a")
	attachMember(t, ledger, "layer-a", "entity-b")
	attachMember(t, ledger, "layer-a", "entity-c")
	commitMask(t, ledger, "layer-a", "entity-a", 0x0f)
	if _, err := ledger.Commit("layer-a", "entity-a", 0x01); !errors.Is(err, impl.ErrMaskCommitted) {
		t.Fatalf("duplicate mask error = %v, want ErrMaskCommitted", err)
	}
	if _, err := ledger.Commit("layer-a", "entity-b", 0); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("empty mask error = %v, want ErrInvalidArgument", err)
	}
	if _, err := ledger.Commit("layer-a", "entity-missing", 0x01); !errors.Is(err, impl.ErrMemberNotFound) {
		t.Fatalf("unknown member error = %v, want ErrMemberNotFound", err)
	}
	if _, err := ledger.Commit("layer-a", "entity-b", 0x1ff); !errors.Is(err, impl.ErrMaskWidth) {
		t.Fatalf("wide mask error = %v, want ErrMaskWidth", err)
	}
	commitMask(t, ledger, "layer-a", "entity-b", 0x03)
	if _, err := ledger.Commit("layer-a", "entity-c", 0x01); !errors.Is(err, impl.ErrMaskCap) {
		t.Fatalf("mask over capacity error = %v, want ErrMaskCap", err)
	}
	if view, ok := ledger.Layer("layer-a"); !ok || view.Committed != 2 {
		t.Fatalf("Layer() = %+v/%v, want the two accepted masks", view, ok)
	}
	if stats := ledger.Stats(); stats.Committed != 2 || stats.Rejected == 0 {
		t.Fatalf("stats = %+v, want two commits and recorded rejections", stats)
	}
}

func TestRetireRejectsBusyLayerAndWritesTombstone(t *testing.T) {
	ledger := newTestLedger()
	openLayer(t, ledger, "layer-a", 1, 0x0f)
	attachMember(t, ledger, "layer-a", "entity-a")
	commitMask(t, ledger, "layer-a", "entity-a", 0x01)
	if err := ledger.Retire("layer-a"); !errors.Is(err, impl.ErrLayerBusy) {
		t.Fatalf("retire with a committed mask error = %v, want ErrLayerBusy", err)
	}
	if err := ledger.Rollback("layer-a", "entity-a"); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if err := ledger.Retire("layer-a"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if !ledger.Retired("layer-a") {
		t.Fatalf("Retired() = false, want true")
	}
	if view, ok := ledger.Layer("layer-a"); !ok || !view.Retired {
		t.Fatalf("Layer() = %+v/%v, want a retired layer", view, ok)
	}
	tombstone, ok := ledger.Tombstone("layer-a")
	if !ok || tombstone.ID != "layer-a" || tombstone.Generation != 1 || tombstone.Members != 1 || tombstone.Committed != 0 {
		t.Fatalf("Tombstone() = %+v/%v, want a clean tombstone of generation 1", tombstone, ok)
	}
	if _, err := ledger.Commit("layer-a", "entity-a", 0x01); !errors.Is(err, impl.ErrLayerRetired) {
		t.Fatalf("commit after retire error = %v, want ErrLayerRetired", err)
	}
	for _, id := range []string{"layer-b", "layer-c"} {
		openLayer(t, ledger, id, 1, 0x03)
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
	if _, ok := ledger.Tombstone("layer-a"); ok {
		t.Fatalf("Tombstone() still reports the pruned layer")
	}
	if got := ledger.PruneTombstones(0); got != 2 {
		t.Fatalf("PruneTombstones(0) = %d, want 2", got)
	}
	if got := len(ledger.Tombstones()); got != 0 {
		t.Fatalf("len(Tombstones()) = %d, want 0", got)
	}
}

// Quotas.

func TestLayerQuotaRejectsExtraLayer(t *testing.T) {
	limits := testLayerLimits()
	limits.MaxLayers = 2
	ledger := impl.NewCollisionLayerLedger(limits)
	openLayer(t, ledger, "layer-a", 1, 0x01)
	openLayer(t, ledger, "layer-b", 1, 0x02)
	if _, err := ledger.Open("layer-c", 1, 0x03); !errors.Is(err, impl.ErrLayerCap) {
		t.Fatalf("layer over capacity error = %v, want ErrLayerCap", err)
	}
	if got := len(ledger.LayerIDs()); got != 2 {
		t.Fatalf("len(LayerIDs()) = %d, want 2", got)
	}
}

func TestMemberQuotaRejectsExtraMember(t *testing.T) {
	limits := testLayerLimits()
	limits.MaxMembersPerLayer = 2
	ledger := impl.NewCollisionLayerLedger(limits)
	openLayer(t, ledger, "layer-a", 1, 0x07)
	attachMember(t, ledger, "layer-a", "entity-a")
	attachMember(t, ledger, "layer-a", "entity-b")
	if _, err := ledger.Attach("layer-a", "entity-c"); !errors.Is(err, impl.ErrMemberCap) {
		t.Fatalf("member over capacity error = %v, want ErrMemberCap", err)
	}
	if members := ledger.Members("layer-a"); len(members) != 2 {
		t.Fatalf("Members() = %+v, want two entities", members)
	}
}

// Export and load.

func TestExportLoadRoundTripRestoresLedger(t *testing.T) {
	ledger := newTestLedger()
	openLayer(t, ledger, "layer-a", 1, 0x0f)
	attachMember(t, ledger, "layer-a", "entity-a")
	attachMember(t, ledger, "layer-a", "entity-b")
	commitMask(t, ledger, "layer-a", "entity-a", 0x0f)
	commitMask(t, ledger, "layer-a", "entity-b", 0x01)
	openLayer(t, ledger, "layer-c", 1, 0x03)
	attachMember(t, ledger, "layer-c", "entity-c")
	if err := ledger.Retire("layer-c"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	snapshot, err := ledger.ExportLedger()
	if err != nil {
		t.Fatalf("ExportLedger failed: %v", err)
	}
	if got := ledger.CachedBytes(); got <= 0 {
		t.Fatalf("CachedBytes() = %d, want a positive byte count", got)
	}
	restored := impl.NewCollisionLayerLedger(testLayerLimits())
	if err := restored.LoadLedger(snapshot); err != nil {
		t.Fatalf("LoadLedger failed: %v", err)
	}
	if got := restored.Limits(); got != testLayerLimits() {
		t.Fatalf("restored Limits() = %+v, want %+v", got, testLayerLimits())
	}
	if got := restored.Generation("layer-a"); got != 1 {
		t.Fatalf("restored Generation() = %d, want 1", got)
	}
	if view, ok := restored.Layer("layer-a"); !ok || view.Members != 2 || view.Committed != 2 {
		t.Fatalf("restored Layer() = %+v/%v, want two members and two masks", view, ok)
	}
	if mask, ok := restored.Mask("layer-a", "entity-a"); !ok || mask.Mask != 0x0f || mask.Conflicts != 1 {
		t.Fatalf("restored Mask() = %+v/%v, want the overlapping mask", mask, ok)
	}
	if conflicts := restored.Conflicts("layer-a"); len(conflicts) != 1 || conflicts[0].Other != "entity-b" {
		t.Fatalf("restored Conflicts() = %+v, want the exported pair", conflicts)
	}
	if tombstones := restored.Tombstones(); len(tombstones) != 1 || tombstones[0] != "layer-c" {
		t.Fatalf("restored Tombstones() = %+v, want [layer-c]", tombstones)
	}
	if stats := restored.Stats(); stats.Committed != 2 || stats.Tombstones != 1 {
		t.Fatalf("restored stats = %+v, want two commits and one tombstone", stats)
	}
	attachMember(t, restored, "layer-a", "entity-d")
	commitMask(t, restored, "layer-a", "entity-d", 0x02)
	if view, ok := restored.Layer("layer-a"); !ok || view.Committed != 3 {
		t.Fatalf("restored Layer() after commit = %+v/%v, want three masks", view, ok)
	}
}

func TestLoadLedgerRejectsMalformedAndKeepsState(t *testing.T) {
	ledger := newTestLedger()
	openLayer(t, ledger, "layer-a", 1, 0x0f)
	attachMember(t, ledger, "layer-a", "entity-a")
	commitMask(t, ledger, "layer-a", "entity-a", 0x01)
	if err := ledger.LoadLedger(impl.LedgerSnapshot{}); !errors.Is(err, impl.ErrBadSnapshot) {
		t.Fatalf("empty snapshot error = %v, want ErrBadSnapshot", err)
	}
	if got := ledger.Generation("layer-a"); got != 1 {
		t.Fatalf("Generation() after rejected load = %d, want 1", got)
	}
	if _, ok := ledger.Mask("layer-a", "entity-a"); !ok {
		t.Fatalf("Mask() missing after rejected load")
	}
	if members := ledger.Members("layer-a"); len(members) != 1 {
		t.Fatalf("Members() after rejected load = %+v, want one entity", members)
	}
}

// Concurrency.

func TestConcurrentCommitDifferentEntities(t *testing.T) {
	limits := testLayerLimits()
	limits.MaxLayers = 1
	limits.MaxMembersPerLayer = 16
	limits.MaxCommittedMasks = 32
	ledger := impl.NewCollisionLayerLedger(limits)
	openLayer(t, ledger, "layer-a", 1, 0xff)
	const workers = 8
	for i := 0; i < workers; i++ {
		attachMember(t, ledger, "layer-a", memberName(i))
	}
	var wg sync.WaitGroup
	errs := make([]error, workers)
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func(i int) {
			defer wg.Done()
			_, errs[i] = ledger.Commit("layer-a", memberName(i), uint64(1)<<uint(i))
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("mask %d failed: %v", i, err)
		}
	}
	if view, ok := ledger.Layer("layer-a"); !ok || view.Committed != workers {
		t.Fatalf("Layer() = %+v/%v, want %d committed masks", view, ok, workers)
	}
	if got := len(ledger.Conflicts("layer-a")); got != 0 {
		t.Fatalf("len(Conflicts()) = %d, want 0 for disjoint masks", got)
	}
	for i := 0; i < workers; i++ {
		if _, ok := ledger.Mask("layer-a", memberName(i)); !ok {
			t.Fatalf("mask %d missing from the ledger", i)
		}
	}
	if stats := ledger.Stats(); stats.Committed != workers {
		t.Fatalf("stats = %+v, want %d commits", stats, workers)
	}
}

func memberName(i int) string {
	return "entity-" + string(rune('a'+i))
}
