package task

import (
	"errors"
	"strconv"
	"sync"
	"testing"

	impl "gsb/batch70-go-infra-volume-ledger"
)

func testVolumeLimits() impl.VolumeLimits {
	return impl.VolumeLimits{
		MaxVolumes:              8,
		MaxMountsPerVolume:      4,
		MaxAllocationsPerVolume: 8,
		MaxAllocationBytes:      1 << 20,
		MaxCapacityPerVolume:    1 << 30,
		MaxTombstones:           8,
	}
}

func newTestVolumeLedger() *impl.VolumeLedger {
	return impl.NewVolumeLedger(testVolumeLimits())
}

func openVolume(t *testing.T, ledger *impl.VolumeLedger, id string, generation uint64, capacity int64) impl.VolumeView {
	t.Helper()
	view, err := ledger.Open(id, generation, capacity)
	if err != nil {
		t.Fatalf("Open(%q, %d, %d) failed: %v", id, generation, capacity, err)
	}
	return view
}

func attachMount(t *testing.T, ledger *impl.VolumeLedger, id, mount, kind string, priority int) impl.MountView {
	t.Helper()
	view, err := ledger.Attach(id, mount, kind, priority)
	if err != nil {
		t.Fatalf("Attach(%q, %q, %q, %d) failed: %v", id, mount, kind, priority, err)
	}
	return view
}

func commitAllocation(t *testing.T, ledger *impl.VolumeLedger, id, key string, bytes int64) impl.AllocationView {
	t.Helper()
	view, err := ledger.Commit(id, key, bytes)
	if err != nil {
		t.Fatalf("Commit(%q, %q, %d) failed: %v", id, key, bytes, err)
	}
	return view
}

// Construction and configuration.

func TestNewLedgerStartsEmptyAndOpensVolume(t *testing.T) {
	ledger := newTestVolumeLedger()
	if got := len(ledger.VolumeIDs()); got != 0 {
		t.Fatalf("len(VolumeIDs()) = %d, want 0", got)
	}
	if got := ledger.Used("volume-a"); got != 0 {
		t.Fatalf("Used() = %d, want 0", got)
	}
	view := openVolume(t, ledger, "volume-a", 1, 1<<30)
	if view.ID != "volume-a" || view.Generation != 1 || view.Capacity != 1<<30 || view.Used != 0 || view.Mounts != 0 || view.Allocations != 0 || view.ReadOnly {
		t.Fatalf("volume view = %+v, want generation 1 with a one-gibibyte capacity", view)
	}
	if got := ledger.Generation("volume-a"); got != 1 {
		t.Fatalf("Generation() = %d, want 1", got)
	}
	if got := ledger.Remaining("volume-a"); got != 1<<30 {
		t.Fatalf("Remaining() = %d, want %d", got, int64(1<<30))
	}
	if stats := ledger.Stats(); stats.Volumes != 1 || stats.Used != 0 || stats.Allocations != 0 {
		t.Fatalf("stats = %+v, want one volume without allocations", stats)
	}
}

func TestApplyLimitsReplacesAndRejectsInvalid(t *testing.T) {
	ledger := newTestVolumeLedger()
	limits := impl.VolumeLimits{
		MaxVolumes:              3,
		MaxMountsPerVolume:      2,
		MaxAllocationsPerVolume: 4,
		MaxAllocationBytes:      4096,
		MaxCapacityPerVolume:    65536,
		MaxTombstones:           2,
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
	cases := []impl.VolumeLimits{
		{MaxVolumes: 0, MaxMountsPerVolume: 2, MaxAllocationsPerVolume: 4, MaxAllocationBytes: 4096, MaxCapacityPerVolume: 65536, MaxTombstones: 2},
		{MaxVolumes: 3, MaxMountsPerVolume: 0, MaxAllocationsPerVolume: 4, MaxAllocationBytes: 4096, MaxCapacityPerVolume: 65536, MaxTombstones: 2},
		{MaxVolumes: 3, MaxMountsPerVolume: 2, MaxAllocationsPerVolume: 0, MaxAllocationBytes: 4096, MaxCapacityPerVolume: 65536, MaxTombstones: 2},
		{MaxVolumes: 3, MaxMountsPerVolume: 2, MaxAllocationsPerVolume: 4, MaxAllocationBytes: 0, MaxCapacityPerVolume: 65536, MaxTombstones: 2},
		{MaxVolumes: 3, MaxMountsPerVolume: 2, MaxAllocationsPerVolume: 4, MaxAllocationBytes: 4096, MaxCapacityPerVolume: 0, MaxTombstones: 2},
		{MaxVolumes: 3, MaxMountsPerVolume: 2, MaxAllocationsPerVolume: 4, MaxAllocationBytes: 4096, MaxCapacityPerVolume: 65536, MaxTombstones: 0},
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

func TestOpenRegistersVolumeCapacity(t *testing.T) {
	ledger := newTestVolumeLedger()
	view := openVolume(t, ledger, "volume-a", 1, 4096)
	if view.Capacity != 4096 || view.Generation != 1 || view.ReadOnly {
		t.Fatalf("volume view = %+v, want a writable 4096-byte volume", view)
	}
	if stored, ok := ledger.Volume("volume-a"); !ok || stored.Capacity != 4096 {
		t.Fatalf("Volume() = %+v/%v, want the registered volume", stored, ok)
	}
	if got := ledger.Used("volume-a"); got != 0 {
		t.Fatalf("Used() = %d, want 0", got)
	}
	if got := ledger.Remaining("volume-a"); got != 4096 {
		t.Fatalf("Remaining() = %d, want 4096", got)
	}
	if stats := ledger.Stats(); stats.Volumes != 1 || stats.ReadOnly != 0 {
		t.Fatalf("stats = %+v, want one writable volume", stats)
	}
}

func TestOpenAdvancesGenerationWhenEmpty(t *testing.T) {
	ledger := newTestVolumeLedger()
	openVolume(t, ledger, "volume-a", 1, 4096)
	attachMount(t, ledger, "volume-a", "/mnt/data", "primary", 2)
	view := openVolume(t, ledger, "volume-a", 2, 8192)
	if view.Generation != 2 || view.Capacity != 8192 || view.Used != 0 || view.Mounts != 1 || view.Allocations != 0 {
		t.Fatalf("volume view = %+v, want generation 2 with an 8192-byte capacity and one mount", view)
	}
	if got := ledger.Generation("volume-a"); got != 2 {
		t.Fatalf("Generation() = %d, want 2", got)
	}
	if got := ledger.Remaining("volume-a"); got != 8192 {
		t.Fatalf("Remaining() = %d, want 8192", got)
	}
	if mounts := ledger.Mounts("volume-a"); len(mounts) != 1 {
		t.Fatalf("Mounts() = %+v, want the mount to survive the switch", mounts)
	}
}

// Rejections.

func TestOpenRejectsDuplicateStaleAndBusy(t *testing.T) {
	ledger := newTestVolumeLedger()
	openVolume(t, ledger, "volume-a", 1, 4096)
	if _, err := ledger.Open("volume-a", 1, 4096); !errors.Is(err, impl.ErrVolumeExists) {
		t.Fatalf("duplicate generation error = %v, want ErrVolumeExists", err)
	}
	if _, err := ledger.Open("volume-a", 0, 4096); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero generation error = %v, want ErrInvalidArgument", err)
	}
	if _, err := ledger.Open("volume-a", 2, 0); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero capacity error = %v, want ErrInvalidArgument", err)
	}
	commitAllocation(t, ledger, "volume-a", "extent-1", 1024)
	if _, err := ledger.Open("volume-a", 2, 8192); !errors.Is(err, impl.ErrVolumeBusy) {
		t.Fatalf("busy generation switch error = %v, want ErrVolumeBusy", err)
	}
	if err := ledger.Rollback("volume-a", "extent-1"); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	openVolume(t, ledger, "volume-a", 2, 8192)
	if _, err := ledger.Open("volume-a", 1, 4096); !errors.Is(err, impl.ErrStaleGeneration) {
		t.Fatalf("stale generation error = %v, want ErrStaleGeneration", err)
	}
}

func TestAttachRegistersMount(t *testing.T) {
	ledger := newTestVolumeLedger()
	openVolume(t, ledger, "volume-a", 1, 4096)
	view := attachMount(t, ledger, "volume-a", "/mnt/data", "primary", 3)
	if view.Volume != "volume-a" || view.Mount != "/mnt/data" || view.Kind != "primary" || view.Priority != 3 || view.Generation != 1 {
		t.Fatalf("mount = %+v, want a primary mount of priority 3", view)
	}
	if stored, ok := ledger.Mount("volume-a", "/mnt/data"); !ok || stored.Priority != 3 {
		t.Fatalf("Mount() = %+v/%v, want the attached mount", stored, ok)
	}
	if mounts := ledger.Mounts("volume-a"); len(mounts) != 1 || mounts[0].Mount != "/mnt/data" {
		t.Fatalf("Mounts() = %+v, want one data mount", mounts)
	}
	if stats := ledger.Stats(); stats.Mounts != 1 {
		t.Fatalf("stats = %+v, want one mount", stats)
	}
}

func TestAttachRejectsDuplicateAndUnknownVolume(t *testing.T) {
	ledger := newTestVolumeLedger()
	openVolume(t, ledger, "volume-a", 1, 4096)
	attachMount(t, ledger, "volume-a", "/mnt/data", "primary", 2)
	if _, err := ledger.Attach("volume-a", "/mnt/data", "primary", 2); !errors.Is(err, impl.ErrMountExists) {
		t.Fatalf("duplicate mount error = %v, want ErrMountExists", err)
	}
	if _, err := ledger.Attach("volume-a", "/mnt/spill", "spill", 0); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero priority error = %v, want ErrInvalidArgument", err)
	}
	if _, err := ledger.Attach("volume-missing", "/mnt/data", "primary", 1); !errors.Is(err, impl.ErrVolumeNotFound) {
		t.Fatalf("unknown volume error = %v, want ErrVolumeNotFound", err)
	}
	if mounts := ledger.Mounts("volume-a"); len(mounts) != 1 {
		t.Fatalf("Mounts() = %+v, want one mount", mounts)
	}
}

func TestCommitRejectsDuplicateAndOverCapacity(t *testing.T) {
	ledger := newTestVolumeLedger()
	openVolume(t, ledger, "volume-a", 1, 2048)
	commitAllocation(t, ledger, "volume-a", "extent-1", 1024)
	if _, err := ledger.Commit("volume-a", "extent-1", 512); !errors.Is(err, impl.ErrAllocationExists) {
		t.Fatalf("duplicate allocation error = %v, want ErrAllocationExists", err)
	}
	if _, err := ledger.Commit("volume-a", "extent-2", 2048); !errors.Is(err, impl.ErrCapacityExhausted) {
		t.Fatalf("over capacity error = %v, want ErrCapacityExhausted", err)
	}
	if _, err := ledger.Commit("volume-a", "extent-2", 0); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero byte error = %v, want ErrInvalidArgument", err)
	}
	if _, err := ledger.Commit("volume-a", "extent-2", -8); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("negative byte error = %v, want ErrInvalidArgument", err)
	}
	if _, err := ledger.Commit("volume-a", "extent-2", 2<<20); !errors.Is(err, impl.ErrAllocationTooLarge) {
		t.Fatalf("oversized allocation error = %v, want ErrAllocationTooLarge", err)
	}
	if got := ledger.Used("volume-a"); got != 1024 {
		t.Fatalf("Used() after rejections = %d, want 1024", got)
	}
	if stats := ledger.Stats(); stats.Rejected == 0 || stats.Committed != 1 {
		t.Fatalf("stats = %+v, want recorded rejections", stats)
	}
}

// Main lifecycle, quotas and read-only retirement.

func TestCommitReservesCapacity(t *testing.T) {
	ledger := newTestVolumeLedger()
	openVolume(t, ledger, "volume-a", 1, 4096)
	attachMount(t, ledger, "volume-a", "/mnt/data", "primary", 1)
	view := commitAllocation(t, ledger, "volume-a", "extent-1", 1024)
	if view.Volume != "volume-a" || view.Key != "extent-1" || view.Bytes != 1024 || view.Generation != 1 {
		t.Fatalf("allocation = %+v, want extent-1 holding 1024 bytes", view)
	}
	if got := ledger.Used("volume-a"); got != 1024 {
		t.Fatalf("Used() = %d, want 1024", got)
	}
	if got := ledger.Remaining("volume-a"); got != 3072 {
		t.Fatalf("Remaining() = %d, want 3072", got)
	}
	if stored, ok := ledger.Allocation("volume-a", "extent-1"); !ok || stored.Bytes != 1024 {
		t.Fatalf("Allocation() = %+v/%v, want the committed allocation", stored, ok)
	}
	if allocations := ledger.Allocations("volume-a"); len(allocations) != 1 || allocations[0].Key != "extent-1" {
		t.Fatalf("Allocations() = %+v, want one extent", allocations)
	}
	if stats := ledger.Stats(); stats.Committed != 1 || stats.Used != 1024 || stats.Allocations != 1 {
		t.Fatalf("stats = %+v, want one committed allocation holding 1024", stats)
	}
}

func TestRollbackReleasesCapacity(t *testing.T) {
	ledger := newTestVolumeLedger()
	openVolume(t, ledger, "volume-a", 1, 2048)
	commitAllocation(t, ledger, "volume-a", "extent-1", 1024)
	if err := ledger.Rollback("volume-a", "extent-1"); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if _, ok := ledger.Allocation("volume-a", "extent-1"); ok {
		t.Fatalf("Allocation() still reports the rolled back extent")
	}
	if got := ledger.Used("volume-a"); got != 0 {
		t.Fatalf("Used() = %d, want 0", got)
	}
	if got := ledger.Remaining("volume-a"); got != 2048 {
		t.Fatalf("Remaining() = %d, want 2048", got)
	}
	if stats := ledger.Stats(); stats.RolledBack != 1 || stats.Allocations != 0 || stats.Used != 0 {
		t.Fatalf("stats = %+v, want one rollback and no live allocation", stats)
	}
	if err := ledger.Rollback("volume-a", "extent-1"); !errors.Is(err, impl.ErrAllocationNotFound) {
		t.Fatalf("repeated rollback error = %v, want ErrAllocationNotFound", err)
	}
}

func TestVolumeAndMountQuotaRejectsExtra(t *testing.T) {
	limits := testVolumeLimits()
	limits.MaxVolumes = 2
	limits.MaxMountsPerVolume = 2
	ledger := impl.NewVolumeLedger(limits)
	openVolume(t, ledger, "volume-a", 1, 4096)
	openVolume(t, ledger, "volume-b", 1, 4096)
	if _, err := ledger.Open("volume-c", 1, 4096); !errors.Is(err, impl.ErrVolumeCap) {
		t.Fatalf("volume over capacity error = %v, want ErrVolumeCap", err)
	}
	attachMount(t, ledger, "volume-a", "/mnt/one", "primary", 1)
	attachMount(t, ledger, "volume-a", "/mnt/two", "mirror", 1)
	if _, err := ledger.Attach("volume-a", "/mnt/three", "spill", 1); !errors.Is(err, impl.ErrMountCap) {
		t.Fatalf("mount over capacity error = %v, want ErrMountCap", err)
	}
	if got := len(ledger.VolumeIDs()); got != 2 {
		t.Fatalf("len(VolumeIDs()) = %d, want 2", got)
	}
}

func TestAllocationQuotaRejectsExtra(t *testing.T) {
	limits := testVolumeLimits()
	limits.MaxAllocationsPerVolume = 2
	ledger := impl.NewVolumeLedger(limits)
	openVolume(t, ledger, "volume-a", 1, 4096)
	commitAllocation(t, ledger, "volume-a", "extent-1", 256)
	commitAllocation(t, ledger, "volume-a", "extent-2", 256)
	if _, err := ledger.Commit("volume-a", "extent-3", 256); !errors.Is(err, impl.ErrAllocationCap) {
		t.Fatalf("allocation over capacity error = %v, want ErrAllocationCap", err)
	}
	if got := len(ledger.Allocations("volume-a")); got != 2 {
		t.Fatalf("len(Allocations()) = %d, want 2", got)
	}
}

func TestRetireFreezesVolumeReadOnly(t *testing.T) {
	ledger := newTestVolumeLedger()
	openVolume(t, ledger, "volume-a", 1, 4096)
	attachMount(t, ledger, "volume-a", "/mnt/data", "primary", 1)
	commitAllocation(t, ledger, "volume-a", "extent-1", 1024)
	if err := ledger.Retire("volume-a"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if !ledger.ReadOnly("volume-a") {
		t.Fatalf("ReadOnly() = false, want true")
	}
	if view, ok := ledger.Volume("volume-a"); !ok || !view.ReadOnly || view.Used != 1024 || view.Allocations != 1 {
		t.Fatalf("Volume() = %+v/%v, want a frozen volume keeping its allocation", view, ok)
	}
	if _, err := ledger.Commit("volume-a", "extent-2", 512); !errors.Is(err, impl.ErrVolumeReadOnly) {
		t.Fatalf("commit on the frozen volume error = %v, want ErrVolumeReadOnly", err)
	}
	if err := ledger.Rollback("volume-a", "extent-1"); !errors.Is(err, impl.ErrVolumeReadOnly) {
		t.Fatalf("rollback on the frozen volume error = %v, want ErrVolumeReadOnly", err)
	}
	if _, err := ledger.Attach("volume-a", "/mnt/extra", "spill", 1); !errors.Is(err, impl.ErrVolumeReadOnly) {
		t.Fatalf("attach on the frozen volume error = %v, want ErrVolumeReadOnly", err)
	}
	tombstone, ok := ledger.Tombstone("volume-a")
	if !ok || tombstone.ID != "volume-a" || tombstone.Generation != 1 || tombstone.Capacity != 4096 || tombstone.Used != 1024 || tombstone.Mounts != 1 || tombstone.Allocations != 1 {
		t.Fatalf("Tombstone() = %+v/%v, want the frozen 1024-byte record", tombstone, ok)
	}
	if got := ledger.Stats().ReadOnly; got != 1 {
		t.Fatalf("stats.ReadOnly = %d, want 1", got)
	}
}

func TestRetireRejectsUnknownRepeatedAndOverQuota(t *testing.T) {
	limits := testVolumeLimits()
	limits.MaxTombstones = 1
	ledger := impl.NewVolumeLedger(limits)
	if err := ledger.Retire("volume-missing"); !errors.Is(err, impl.ErrVolumeNotFound) {
		t.Fatalf("unknown retire error = %v, want ErrVolumeNotFound", err)
	}
	openVolume(t, ledger, "volume-a", 1, 2048)
	openVolume(t, ledger, "volume-b", 1, 2048)
	if err := ledger.Retire("volume-a"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if err := ledger.Retire("volume-a"); !errors.Is(err, impl.ErrVolumeReadOnly) {
		t.Fatalf("repeated retire error = %v, want ErrVolumeReadOnly", err)
	}
	if err := ledger.Retire("volume-b"); !errors.Is(err, impl.ErrTombstoneCap) {
		t.Fatalf("tombstone over capacity error = %v, want ErrTombstoneCap", err)
	}
	if ledger.ReadOnly("volume-b") {
		t.Fatalf("ReadOnly(volume-b) = true after a rejected retire")
	}
	if got := ledger.PruneTombstones(0); got != 1 {
		t.Fatalf("PruneTombstones(0) = %d, want 1", got)
	}
	if err := ledger.Retire("volume-b"); err != nil {
		t.Fatalf("Retire after pruning failed: %v", err)
	}
}

// Export, load and concurrency.

func TestExportLoadRoundTripRestoresReadOnlyVolume(t *testing.T) {
	ledger := newTestVolumeLedger()
	openVolume(t, ledger, "volume-a", 1, 4096)
	attachMount(t, ledger, "volume-a", "/mnt/data", "primary", 2)
	commitAllocation(t, ledger, "volume-a", "extent-a", 1024)
	openVolume(t, ledger, "volume-b", 1, 2048)
	commitAllocation(t, ledger, "volume-b", "extent-b", 512)
	if err := ledger.Retire("volume-b"); err != nil {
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
	restored := impl.NewVolumeLedger(testVolumeLimits())
	if err := restored.LoadLedger(snapshot); err != nil {
		t.Fatalf("LoadLedger failed: %v", err)
	}
	if got := restored.Limits(); got != testVolumeLimits() {
		t.Fatalf("restored Limits() = %+v, want %+v", got, testVolumeLimits())
	}
	if got := restored.Generation("volume-a"); got != 1 {
		t.Fatalf("restored Generation() = %d, want 1", got)
	}
	if got := restored.Used("volume-a"); got != 1024 {
		t.Fatalf("restored Used(volume-a) = %d, want 1024", got)
	}
	if got := restored.Remaining("volume-a"); got != 3072 {
		t.Fatalf("restored Remaining() = %d, want 3072", got)
	}
	if allocation, ok := restored.Allocation("volume-a", "extent-a"); !ok || allocation.Bytes != 1024 {
		t.Fatalf("restored Allocation() = %+v/%v, want the 1024-byte extent", allocation, ok)
	}
	if !restored.ReadOnly("volume-b") {
		t.Fatalf("restored ReadOnly(volume-b) = false, want true")
	}
	if got := restored.Used("volume-b"); got != 512 {
		t.Fatalf("restored Used(volume-b) = %d, want the frozen 512 bytes", got)
	}
	if allocation, ok := restored.Allocation("volume-b", "extent-b"); !ok || allocation.Bytes != 512 {
		t.Fatalf("restored frozen Allocation() = %+v/%v, want 512 bytes", allocation, ok)
	}
	if tombstones := restored.Tombstones(); len(tombstones) != 1 || tombstones[0].ID != "volume-b" || tombstones[0].Used != 512 {
		t.Fatalf("restored Tombstones() = %+v, want the frozen volume-b record", tombstones)
	}
	if stats := restored.Stats(); stats.Used != 1536 || stats.Tombstones != 1 || stats.ReadOnly != 1 {
		t.Fatalf("restored stats = %+v, want 1536 used bytes and one frozen volume", stats)
	}
	commitAllocation(t, restored, "volume-a", "extent-a2", 512)
	if got := restored.Used("volume-a"); got != 1536 {
		t.Fatalf("Used() after restore and commit = %d, want 1536", got)
	}
	if _, err := restored.Commit("volume-b", "extent-b2", 256); !errors.Is(err, impl.ErrVolumeReadOnly) {
		t.Fatalf("commit on the restored frozen volume error = %v, want ErrVolumeReadOnly", err)
	}
}

func TestLoadLedgerRejectsMalformedAndKeepsState(t *testing.T) {
	ledger := newTestVolumeLedger()
	openVolume(t, ledger, "volume-a", 1, 4096)
	attachMount(t, ledger, "volume-a", "/mnt/data", "primary", 1)
	commitAllocation(t, ledger, "volume-a", "extent-1", 512)
	if err := ledger.LoadLedger(impl.VolumeSnapshot{}); !errors.Is(err, impl.ErrBadSnapshot) {
		t.Fatalf("empty snapshot error = %v, want ErrBadSnapshot", err)
	}
	if got := ledger.Used("volume-a"); got != 512 {
		t.Fatalf("Used() after rejected load = %d, want 512", got)
	}
	if _, ok := ledger.Allocation("volume-a", "extent-1"); !ok {
		t.Fatalf("Allocation() missing after rejected load")
	}
	if got := len(ledger.VolumeIDs()); got != 1 {
		t.Fatalf("len(VolumeIDs()) after rejected load = %d, want 1", got)
	}
}

func TestConcurrentCommitDifferentAllocations(t *testing.T) {
	ledger := newTestVolumeLedger()
	openVolume(t, ledger, "volume-a", 1, 4096)
	const workers = 8
	var wg sync.WaitGroup
	errs := make([]error, workers)
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func(i int) {
			defer wg.Done()
			_, errs[i] = ledger.Commit("volume-a", allocationKey(i), 256)
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("allocation %d failed: %v", i, err)
		}
	}
	if got := ledger.Used("volume-a"); got != workers*256 {
		t.Fatalf("Used() = %d, want %d", got, workers*256)
	}
	if got := len(ledger.Allocations("volume-a")); got != workers {
		t.Fatalf("len(Allocations()) = %d, want %d", got, workers)
	}
	if stats := ledger.Stats(); stats.Committed != workers {
		t.Fatalf("stats = %+v, want %d commits", stats, workers)
	}
	for i := 0; i < workers; i++ {
		if _, ok := ledger.Allocation("volume-a", allocationKey(i)); !ok {
			t.Fatalf("allocation %d missing from the ledger", i)
		}
	}
}

func allocationKey(i int) string {
	return "extent-" + strconv.Itoa(i)
}
