package task

import (
	"errors"
	"fmt"
	"sync"
	"testing"

	impl "gsb/batch70-go-infra-orphan-sweep-ledger"
)

func testSweepLimits() impl.OrphanSweepLimits {
	return impl.OrphanSweepLimits{
		MaxObjects:      16,
		MaxBytes:        1 << 20,
		MaxTombstones:   8,
		QuarantineBytes: 4096,
	}
}

func newTestSweepLedger(t *testing.T) *impl.OrphanSweepLedger {
	t.Helper()
	return impl.NewOrphanSweepLedger(testSweepLimits())
}

func openTestObject(t *testing.T, l *impl.OrphanSweepLedger, objectID, owner string, bytes int64) impl.Object {
	t.Helper()
	obj, err := l.Open(objectID, owner, bytes)
	if err != nil {
		t.Fatalf("Open(%q) failed: %v", objectID, err)
	}
	return obj
}

func commitTestRelease(t *testing.T, l *impl.OrphanSweepLedger, objectID, releaseID string) impl.Object {
	t.Helper()
	obj, err := l.Commit(objectID, releaseID)
	if err != nil {
		t.Fatalf("Commit(%q, %q) failed: %v", objectID, releaseID, err)
	}
	return obj
}

// 构造：配置、登记与引用建立。

func TestApplyLimitsReplacesQuotas(t *testing.T) {
	l := newTestSweepLedger(t)
	next := impl.OrphanSweepLimits{
		MaxObjects:      2,
		MaxBytes:        2048,
		MaxTombstones:   2,
		QuarantineBytes: 1024,
	}
	if err := l.ApplyLimits(next); err != nil {
		t.Fatalf("ApplyLimits failed: %v", err)
	}
	if got := l.Limits(); got != next {
		t.Fatalf("Limits() = %+v, want %+v", got, next)
	}
	openTestObject(t, l, "obj-1", "alice", 128)
	openTestObject(t, l, "obj-2", "alice", 128)
	if _, err := l.Open("obj-3", "alice", 128); !errors.Is(err, impl.ErrObjectQuota) {
		t.Fatalf("object quota error = %v, want ErrObjectQuota", err)
	}
}

func TestOpenRegistersObject(t *testing.T) {
	l := newTestSweepLedger(t)
	obj, err := l.Open("obj-1", "alice", 128)
	if err != nil {
		t.Fatalf("Open failed: %v", err)
	}
	if obj.ID != "obj-1" || obj.Owner != "alice" || obj.Bytes != 128 || obj.Refs != 1 ||
		obj.State != impl.ObjectLive || obj.Generation == 0 {
		t.Fatalf("object = %+v, want one live object with one reference", obj)
	}
	got, ok := l.Object("obj-1")
	if !ok || got.ID != "obj-1" || got.Refs != 1 {
		t.Fatalf("Object(obj-1) = %+v/%v, want the registered object", got, ok)
	}
	if objects := l.Objects(); len(objects) != 1 || objects[0].ID != "obj-1" {
		t.Fatalf("objects = %+v, want obj-1", objects)
	}
	if owned := l.OwnerObjects("alice"); len(owned) != 1 || owned[0].ID != "obj-1" {
		t.Fatalf("owner objects = %+v, want obj-1", owned)
	}
	if stats := l.Stats(); stats.Objects != 1 || stats.LiveObjects != 1 || stats.Bytes != 128 || stats.Generation == 0 {
		t.Fatalf("stats = %+v, want one live object of 128 bytes", stats)
	}
}

func TestAttachIncrementsReferences(t *testing.T) {
	l := newTestSweepLedger(t)
	openTestObject(t, l, "obj-1", "alice", 128)
	attached, err := l.Attach("obj-1", "alice", 2)
	if err != nil {
		t.Fatalf("Attach failed: %v", err)
	}
	if attached.Refs != 3 || attached.State != impl.ObjectLive {
		t.Fatalf("attached = %+v, want three live references", attached)
	}
	if got := l.RefCount("obj-1"); got != 3 {
		t.Fatalf("RefCount = %d, want 3", got)
	}
	if got, ok := l.Object("obj-1"); !ok || got.Refs != 3 {
		t.Fatalf("Object = %+v/%v, want three references", got, ok)
	}
}

// 主路径：释放、隔离、回滚与清偿。

func TestCommitDropsReference(t *testing.T) {
	l := newTestSweepLedger(t)
	openTestObject(t, l, "obj-1", "alice", 128)
	if _, err := l.Attach("obj-1", "alice", 1); err != nil {
		t.Fatalf("Attach failed: %v", err)
	}
	committed, err := l.Commit("obj-1", "rel-1")
	if err != nil {
		t.Fatalf("Commit failed: %v", err)
	}
	if committed.Refs != 1 || committed.State != impl.ObjectLive {
		t.Fatalf("committed = %+v, want one live reference left", committed)
	}
	if got := l.RefCount("obj-1"); got != 1 {
		t.Fatalf("RefCount = %d, want 1", got)
	}
	if queued := l.Quarantined(); len(queued) != 0 {
		t.Fatalf("quarantined = %+v, want none", queued)
	}
}

func TestCommitQuarantinesAtZero(t *testing.T) {
	l := newTestSweepLedger(t)
	openTestObject(t, l, "obj-1", "alice", 128)
	committed, err := l.Commit("obj-1", "rel-1")
	if err != nil {
		t.Fatalf("Commit failed: %v", err)
	}
	if committed.Refs != 0 || committed.State != impl.ObjectQuarantined {
		t.Fatalf("committed = %+v, want a quarantined object", committed)
	}
	if queued := l.Quarantined(); len(queued) != 1 || queued[0].ID != "obj-1" {
		t.Fatalf("quarantined = %+v, want obj-1", queued)
	}
	if got := l.QuarantineBytes(); got != 128 {
		t.Fatalf("quarantine bytes = %d, want 128", got)
	}
	if got := l.State("obj-1"); got != impl.ObjectQuarantined {
		t.Fatalf("state = %q, want quarantined", got)
	}
	if stats := l.Stats(); stats.Quarantined != 1 || stats.QuarantineBytes != 128 {
		t.Fatalf("stats = %+v, want one quarantined object", stats)
	}
}

func TestRollbackRestoresQuarantined(t *testing.T) {
	l := newTestSweepLedger(t)
	openTestObject(t, l, "obj-1", "alice", 128)
	commitTestRelease(t, l, "obj-1", "rel-1")
	rolled, err := l.Rollback("obj-1")
	if err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if rolled.Refs != 1 || rolled.State != impl.ObjectLive {
		t.Fatalf("rolled = %+v, want a live object with one reference", rolled)
	}
	if queued := l.Quarantined(); len(queued) != 0 {
		t.Fatalf("quarantined = %+v, want none", queued)
	}
	if got := l.QuarantineBytes(); got != 0 {
		t.Fatalf("quarantine bytes = %d, want 0", got)
	}
}

func TestAttachRejectsRetiredObject(t *testing.T) {
	l := newTestSweepLedger(t)
	openTestObject(t, l, "obj-1", "alice", 128)
	tomb, err := l.Retire("obj-1", "leaked reference")
	if err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if tomb.ObjectID != "obj-1" || tomb.Owner != "alice" || tomb.Bytes != 128 ||
		tomb.Generation == 0 || tomb.Reason != "leaked reference" {
		t.Fatalf("tombstone = %+v, want the retired obj-1", tomb)
	}
	if _, err := l.Attach("obj-1", "alice", 1); !errors.Is(err, impl.ErrObjectRetired) {
		t.Fatalf("attach retired error = %v, want ErrObjectRetired", err)
	}
	if _, ok := l.Object("obj-1"); ok {
		t.Fatal("retired object is still visible")
	}
	if got := l.State("obj-1"); got != impl.ObjectRetired {
		t.Fatalf("state = %q, want retired", got)
	}
	if tombstones := l.Tombstones(); len(tombstones) != 1 || tombstones[0].ObjectID != "obj-1" {
		t.Fatalf("tombstones = %+v, want obj-1", tombstones)
	}
	if stats := l.Stats(); stats.Retired != 1 || stats.Tombstones != 1 {
		t.Fatalf("stats = %+v, want one retired object", stats)
	}
}

// 拒绝：重复释放、非法入参与已退役对象。

func TestCommitRejectsDuplicateRelease(t *testing.T) {
	l := newTestSweepLedger(t)
	openTestObject(t, l, "obj-1", "alice", 128)
	if _, err := l.Attach("obj-1", "alice", 1); err != nil {
		t.Fatalf("Attach failed: %v", err)
	}
	commitTestRelease(t, l, "obj-1", "rel-1")
	if _, err := l.Commit("obj-1", "rel-1"); !errors.Is(err, impl.ErrReleaseConflict) {
		t.Fatalf("duplicate release error = %v, want ErrReleaseConflict", err)
	}
	if got := l.RefCount("obj-1"); got != 1 {
		t.Fatalf("RefCount = %d, want 1 after the rejected duplicate", got)
	}
}

func TestOpenRejectsInvalidInput(t *testing.T) {
	l := newTestSweepLedger(t)
	if _, err := l.Open("", "alice", 128); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("empty id error = %v, want ErrInvalidArgument", err)
	}
	if _, err := l.Open("obj-x", "alice", 0); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero size error = %v, want ErrInvalidArgument", err)
	}
	openTestObject(t, l, "obj-1", "alice", 128)
	if _, err := l.Open("obj-1", "bob", 64); !errors.Is(err, impl.ErrObjectExists) {
		t.Fatalf("duplicate object error = %v, want ErrObjectExists", err)
	}
	if _, err := l.Attach("missing", "alice", 1); !errors.Is(err, impl.ErrObjectNotFound) {
		t.Fatalf("missing attach error = %v, want ErrObjectNotFound", err)
	}
	if _, err := l.Commit("missing", "rel-1"); !errors.Is(err, impl.ErrObjectNotFound) {
		t.Fatalf("missing commit error = %v, want ErrObjectNotFound", err)
	}
	if _, err := l.Rollback("obj-1"); !errors.Is(err, impl.ErrNotQuarantined) {
		t.Fatalf("live rollback error = %v, want ErrNotQuarantined", err)
	}
}

// 配额：对象、字节、墓碑与隔离水位。

func TestOpenEnforcesObjectQuota(t *testing.T) {
	limits := testSweepLimits()
	limits.MaxObjects = 2
	l := impl.NewOrphanSweepLedger(limits)
	openTestObject(t, l, "obj-1", "alice", 128)
	openTestObject(t, l, "obj-2", "alice", 128)
	if _, err := l.Open("obj-3", "alice", 128); !errors.Is(err, impl.ErrObjectQuota) {
		t.Fatalf("object quota error = %v, want ErrObjectQuota", err)
	}
	if stats := l.Stats(); stats.Objects != 2 {
		t.Fatalf("stats = %+v, want two objects", stats)
	}
}

func TestOpenEnforcesByteQuota(t *testing.T) {
	limits := testSweepLimits()
	limits.MaxBytes = 256
	l := impl.NewOrphanSweepLedger(limits)
	openTestObject(t, l, "obj-1", "alice", 200)
	if _, err := l.Open("obj-2", "alice", 100); !errors.Is(err, impl.ErrByteQuota) {
		t.Fatalf("byte quota error = %v, want ErrByteQuota", err)
	}
	if stats := l.Stats(); stats.Bytes != 200 {
		t.Fatalf("stats = %+v, want 200 bytes", stats)
	}
}

func TestCommitEnforcesWatermark(t *testing.T) {
	limits := testSweepLimits()
	limits.QuarantineBytes = 100
	l := impl.NewOrphanSweepLedger(limits)
	openTestObject(t, l, "obj-1", "alice", 200)
	if _, err := l.Commit("obj-1", "rel-1"); !errors.Is(err, impl.ErrQuarantineWatermark) {
		t.Fatalf("watermark error = %v, want ErrQuarantineWatermark", err)
	}
	if got := l.RefCount("obj-1"); got != 1 {
		t.Fatalf("RefCount = %d, want 1 after the rejected release", got)
	}
	if got := l.State("obj-1"); got != impl.ObjectLive {
		t.Fatalf("state = %q, want live", got)
	}
	if err := l.SetWatermark(4096); err != nil {
		t.Fatalf("SetWatermark failed: %v", err)
	}
	commitTestRelease(t, l, "obj-1", "rel-1")
	if got := l.QuarantineBytes(); got != 200 {
		t.Fatalf("quarantine bytes = %d, want 200", got)
	}
	result, err := l.Sweep(1)
	if err != nil {
		t.Fatalf("Sweep failed: %v", err)
	}
	if result.Reclaimed != 1 || result.Bytes != 200 || result.Generation == 0 {
		t.Fatalf("sweep result = %+v, want one reclaimed object", result)
	}
	if queued := l.Quarantined(); len(queued) != 0 {
		t.Fatalf("quarantined = %+v, want none", queued)
	}
	if tombstones := l.Tombstones(); len(tombstones) != 1 || tombstones[0].ObjectID != "obj-1" {
		t.Fatalf("tombstones = %+v, want obj-1", tombstones)
	}
	if stats := l.Stats(); stats.Sweeps != 1 {
		t.Fatalf("stats = %+v, want one sweep", stats)
	}
}

func TestRetireEnforcesTombstoneQuota(t *testing.T) {
	limits := testSweepLimits()
	limits.MaxTombstones = 1
	l := impl.NewOrphanSweepLedger(limits)
	openTestObject(t, l, "obj-1", "alice", 128)
	openTestObject(t, l, "obj-2", "alice", 128)
	if _, err := l.Retire("obj-1", "leak"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if _, err := l.Retire("obj-2", "leak"); !errors.Is(err, impl.ErrTombstoneQuota) {
		t.Fatalf("tombstone quota error = %v, want ErrTombstoneQuota", err)
	}
	if got := l.State("obj-2"); got != impl.ObjectLive {
		t.Fatalf("state = %q, want live after the rejected retire", got)
	}
	if tombstones := l.Tombstones(); len(tombstones) != 1 {
		t.Fatalf("tombstones = %+v, want one", tombstones)
	}
	if stats := l.Stats(); stats.LiveObjects != 1 || stats.Tombstones != 1 {
		t.Fatalf("stats = %+v, want one live object and one tombstone", stats)
	}
}

// 导出：整账导出与装回、坏账拒绝。

func TestExportLedgerRoundTrips(t *testing.T) {
	l := newTestSweepLedger(t)
	openTestObject(t, l, "obj-1", "alice", 128)
	openTestObject(t, l, "obj-2", "bob", 64)
	openTestObject(t, l, "obj-3", "alice", 96)
	if _, err := l.Attach("obj-2", "bob", 1); err != nil {
		t.Fatalf("Attach failed: %v", err)
	}
	commitTestRelease(t, l, "obj-2", "rel-1")
	commitTestRelease(t, l, "obj-3", "rel-1")
	if _, err := l.Retire("obj-1", "leak"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	generation := l.Generation()
	data, err := l.ExportLedger()
	if err != nil {
		t.Fatalf("ExportLedger failed: %v", err)
	}
	restored := impl.NewOrphanSweepLedger(testSweepLimits())
	if err := restored.LoadLedger(data); err != nil {
		t.Fatalf("LoadLedger failed: %v", err)
	}
	if objects := restored.Objects(); len(objects) != 2 {
		t.Fatalf("objects = %+v, want obj-2 and obj-3", objects)
	}
	if queued := restored.Quarantined(); len(queued) != 1 || queued[0].ID != "obj-3" {
		t.Fatalf("quarantined = %+v, want obj-3", queued)
	}
	if tombstones := restored.Tombstones(); len(tombstones) != 1 || tombstones[0].ObjectID != "obj-1" {
		t.Fatalf("tombstones = %+v, want obj-1", tombstones)
	}
	if got := restored.Generation(); got != generation {
		t.Fatalf("generation = %d, want %d", got, generation)
	}
	if got := restored.RefCount("obj-2"); got != 1 {
		t.Fatalf("obj-2 refs = %d, want 1", got)
	}
	if got := restored.State("obj-3"); got != impl.ObjectQuarantined {
		t.Fatalf("obj-3 state = %q, want quarantined", got)
	}
	if _, ok := restored.Tombstone("obj-1"); !ok {
		t.Fatal("obj-1 tombstone is missing after load")
	}
	rolled, err := restored.Rollback("obj-3")
	if err != nil || rolled.State != impl.ObjectLive {
		t.Fatalf("Rollback after load = %+v/%v, want a live object", rolled, err)
	}
}

func TestLoadLedgerRejectsMalformed(t *testing.T) {
	l := newTestSweepLedger(t)
	openTestObject(t, l, "obj-1", "alice", 128)
	openTestObject(t, l, "obj-2", "bob", 64)
	if _, err := l.Retire("obj-1", "leak"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	generation := l.Generation()
	data, err := l.ExportLedger()
	if err != nil {
		t.Fatalf("ExportLedger failed: %v", err)
	}
	if err := l.LoadLedger(nil); !errors.Is(err, impl.ErrBadLedger) {
		t.Fatalf("nil ledger error = %v, want ErrBadLedger", err)
	}
	if err := l.LoadLedger([]byte("{broken")); !errors.Is(err, impl.ErrBadLedger) {
		t.Fatalf("broken ledger error = %v, want ErrBadLedger", err)
	}
	if err := l.LoadLedger(data[:len(data)/2]); !errors.Is(err, impl.ErrBadLedger) {
		t.Fatalf("truncated ledger error = %v, want ErrBadLedger", err)
	}
	if got := l.Generation(); got != generation {
		t.Fatalf("generation = %d, want %d after rejected loads", got, generation)
	}
	if objects := l.Objects(); len(objects) != 1 || objects[0].ID != "obj-2" {
		t.Fatalf("objects = %+v, want obj-2 only", objects)
	}
	if _, ok := l.Tombstone("obj-1"); !ok {
		t.Fatal("obj-1 tombstone was lost by rejected loads")
	}
}

// 并发：不同键并行释放。

func TestConcurrentDistinctObjectsAreIsolated(t *testing.T) {
	limits := testSweepLimits()
	limits.MaxObjects = 16
	l := impl.NewOrphanSweepLedger(limits)
	const workers = 8
	ids := make([]string, workers)
	for i := 0; i < workers; i++ {
		ids[i] = fmt.Sprintf("obj-%02d", i)
		openTestObject(t, l, ids[i], "alice", 64)
	}
	var wg sync.WaitGroup
	errs := make([]error, workers)
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func(i int) {
			defer wg.Done()
			_, errs[i] = l.Commit(ids[i], "rel-1")
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("%s commit failed: %v", ids[i], err)
		}
	}
	for _, id := range ids {
		if got := l.State(id); got != impl.ObjectQuarantined {
			t.Fatalf("%s state = %q, want quarantined", id, got)
		}
		if got := l.RefCount(id); got != 0 {
			t.Fatalf("%s refs = %d, want 0", id, got)
		}
	}
	if queued := l.Quarantined(); len(queued) != workers {
		t.Fatalf("quarantined = %d, want %d", len(queued), workers)
	}
	if stats := l.Stats(); stats.Commits != workers {
		t.Fatalf("stats = %+v, want %d commits", stats, workers)
	}
}
