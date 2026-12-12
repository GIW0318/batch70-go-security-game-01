package task

import (
	"errors"
	"fmt"
	"sync"
	"testing"

	impl "gsb/batch70-go-infra-lease-index-merge"
)

func testLeaseLimits() impl.LeaseLimits {
	return impl.LeaseLimits{
		MaxLeases:   8,
		MaxSegments: 16,
		MaxPending:  3,
		MaxFanIn:    4,
	}
}

func mustOpenLease(t *testing.T, x *impl.LeaseIndex, id, tenant string, ttlSeconds int64) impl.Lease {
	t.Helper()
	lease, err := x.Open(id, tenant, ttlSeconds)
	if err != nil {
		t.Fatalf("Open(%q) failed: %v", id, err)
	}
	return lease
}

func mustAttachSegment(t *testing.T, x *impl.LeaseIndex, leaseID, segmentID string, start, end int64) impl.Segment {
	t.Helper()
	segment, err := x.Attach(leaseID, segmentID, start, end)
	if err != nil {
		t.Fatalf("Attach(%q, %q) failed: %v", leaseID, segmentID, err)
	}
	return segment
}

func mustCommitLease(t *testing.T, x *impl.LeaseIndex, leaseID string) impl.Lease {
	t.Helper()
	lease, err := x.Commit(leaseID)
	if err != nil {
		t.Fatalf("Commit(%q) failed: %v", leaseID, err)
	}
	return lease
}

// ---- 构造与配置 ----

func TestOpenRegistersLeaseWithoutGeneration(t *testing.T) {
	x := impl.NewLeaseIndex(testLeaseLimits())
	lease := mustOpenLease(t, x, "lease-a", "tenant-a", 60)
	if lease.ID != "lease-a" || lease.Tenant != "tenant-a" || lease.State != impl.LeaseOpen {
		t.Fatalf("lease = %+v, want an open lease for tenant-a", lease)
	}
	if lease.Generation != 0 || lease.Pending != 0 || lease.Segments != 0 {
		t.Fatalf("lease = %+v, want a fresh lease without generation or segments", lease)
	}
	stored, err := x.Lease("lease-a")
	if err != nil || stored.Tenant != "tenant-a" {
		t.Fatalf("Lease = %+v/%v, want the registered lease", stored, err)
	}
	count, err := x.LeaseCount()
	if err != nil || count != 1 {
		t.Fatalf("LeaseCount = %d/%v, want 1", count, err)
	}
	generation, err := x.Generation()
	if err != nil || generation != 0 {
		t.Fatalf("Generation = %d/%v, want 0", generation, err)
	}
	stats, err := x.Stats()
	if err != nil || stats.Leases != 1 || stats.Opened != 1 {
		t.Fatalf("Stats = %+v/%v, want one opened lease", stats, err)
	}
}

func TestApplyLimitsReplacesBounds(t *testing.T) {
	x := impl.NewLeaseIndex(testLeaseLimits())
	limits := impl.LeaseLimits{
		MaxLeases:   4,
		MaxSegments: 8,
		MaxPending:  2,
		MaxFanIn:    4,
	}
	if err := x.ApplyLimits(limits); err != nil {
		t.Fatalf("ApplyLimits failed: %v", err)
	}
	got, err := x.Limits()
	if err != nil || got != limits {
		t.Fatalf("Limits = %+v/%v, want %+v", got, err, limits)
	}
	mustOpenLease(t, x, "lease-a", "tenant-a", 60)
	mustAttachSegment(t, x, "lease-a", "seg-1", 10, 20)
	mustAttachSegment(t, x, "lease-a", "seg-2", 30, 40)
	mustCommitLease(t, x, "lease-a")
	tooSmall := limits
	tooSmall.MaxSegments = 1
	if err := x.ApplyLimits(tooSmall); !errors.Is(err, impl.ErrLimitTooSmall) {
		t.Fatalf("shrunken limits error = %v, want ErrLimitTooSmall", err)
	}
	invalid := limits
	invalid.MaxLeases = 0
	if err := x.ApplyLimits(invalid); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("invalid limits error = %v, want ErrInvalidArgument", err)
	}
	kept, err := x.Limits()
	if err != nil || kept != limits {
		t.Fatalf("Limits after rejected changes = %+v/%v, want %+v", kept, err, limits)
	}
}

func TestEmptyIndexReportsZeroState(t *testing.T) {
	x := impl.NewLeaseIndex(testLeaseLimits())
	limits, err := x.Limits()
	if err != nil || limits != testLeaseLimits() {
		t.Fatalf("Limits = %+v/%v, want the configured bounds", limits, err)
	}
	stats, err := x.Stats()
	if err != nil || stats != (impl.MergeStats{}) {
		t.Fatalf("Stats = %+v/%v, want zero counters", stats, err)
	}
	generation, err := x.Generation()
	if err != nil || generation != 0 {
		t.Fatalf("Generation = %d/%v, want 0", generation, err)
	}
	leases, err := x.Leases()
	if err != nil || len(leases) != 0 {
		t.Fatalf("Leases = %v/%v, want none", leases, err)
	}
	leaseCount, err := x.LeaseCount()
	if err != nil || leaseCount != 0 {
		t.Fatalf("LeaseCount = %d/%v, want 0", leaseCount, err)
	}
	segmentCount, err := x.SegmentCount()
	if err != nil || segmentCount != 0 {
		t.Fatalf("SegmentCount = %d/%v, want 0", segmentCount, err)
	}
	merged, err := x.MergedSegments()
	if err != nil || merged != 0 {
		t.Fatalf("MergedSegments = %d/%v, want 0", merged, err)
	}
	pending, err := x.PendingSegments()
	if err != nil || pending != 0 {
		t.Fatalf("PendingSegments = %d/%v, want 0", pending, err)
	}
	coverage, err := x.Coverage()
	if err != nil || coverage != 0 {
		t.Fatalf("Coverage = %d/%v, want 0", coverage, err)
	}
	tombs, err := x.Tombstones()
	if err != nil || len(tombs) != 0 {
		t.Fatalf("Tombstones = %v/%v, want none", tombs, err)
	}
}

// ---- 主路径 ----

func TestAttachKeepsSegmentsInOrder(t *testing.T) {
	x := impl.NewLeaseIndex(testLeaseLimits())
	mustOpenLease(t, x, "lease-a", "tenant-a", 60)
	first := mustAttachSegment(t, x, "lease-a", "seg-1", 10, 20)
	if first.ID != "seg-1" || first.LeaseID != "lease-a" || first.Start != 10 || first.End != 20 {
		t.Fatalf("segment = %+v, want seg-1 on lease-a covering ten to twenty", first)
	}
	if first.Merged {
		t.Fatalf("segment = %+v, want an unmerged segment before a commit", first)
	}
	mustAttachSegment(t, x, "lease-a", "seg-2", 20, 30)
	lease, err := x.Lease("lease-a")
	if err != nil || lease.Pending != 2 || lease.Segments != 2 || lease.State != impl.LeaseOpen {
		t.Fatalf("lease = %+v/%v, want two pending segments on an open lease", lease, err)
	}
	segments, err := x.Segments("lease-a")
	if err != nil || len(segments) != 2 || segments[0].ID != "seg-1" || segments[1].ID != "seg-2" {
		t.Fatalf("Segments = %v/%v, want the two segments in start order", segments, err)
	}
	segmentCount, err := x.SegmentCount()
	if err != nil || segmentCount != 2 {
		t.Fatalf("SegmentCount = %d/%v, want 2", segmentCount, err)
	}
	pending, err := x.PendingSegments()
	if err != nil || pending != 2 {
		t.Fatalf("PendingSegments = %d/%v, want 2", pending, err)
	}
	merged, err := x.MergedSegments()
	if err != nil || merged != 0 {
		t.Fatalf("MergedSegments = %d/%v, want 0 before the commit", merged, err)
	}
}

func TestCommitAssignsLeaseGeneration(t *testing.T) {
	x := impl.NewLeaseIndex(testLeaseLimits())
	mustOpenLease(t, x, "lease-a", "tenant-a", 60)
	mustAttachSegment(t, x, "lease-a", "seg-1", 10, 20)
	mustAttachSegment(t, x, "lease-a", "seg-2", 30, 40)
	lease := mustCommitLease(t, x, "lease-a")
	if lease.Generation != 1 || lease.State != impl.LeaseMerged || lease.Pending != 0 || lease.Segments != 2 {
		t.Fatalf("lease = %+v, want a merged lease on generation one", lease)
	}
	generation, err := x.Generation()
	if err != nil || generation != 1 {
		t.Fatalf("Generation = %d/%v, want 1", generation, err)
	}
	leaseGeneration, err := x.GenerationOf("lease-a")
	if err != nil || leaseGeneration != 1 {
		t.Fatalf("GenerationOf = %d/%v, want 1", leaseGeneration, err)
	}
	merged, err := x.MergedSegments()
	if err != nil || merged != 2 {
		t.Fatalf("MergedSegments = %d/%v, want the two separated intervals", merged, err)
	}
	coverage, err := x.Coverage()
	if err != nil || coverage != 20 {
		t.Fatalf("Coverage = %d/%v, want 20", coverage, err)
	}
	segment, err := x.Segment("seg-1")
	if err != nil || !segment.Merged {
		t.Fatalf("Segment = %+v/%v, want a merged segment", segment, err)
	}
	stats, err := x.Stats()
	if err != nil || stats.Merges != 1 {
		t.Fatalf("Stats = %+v/%v, want one merge", stats, err)
	}
}

func TestCommitCoalescesAdjacentSegments(t *testing.T) {
	x := impl.NewLeaseIndex(testLeaseLimits())
	mustOpenLease(t, x, "lease-a", "tenant-a", 60)
	mustAttachSegment(t, x, "lease-a", "seg-1", 10, 20)
	mustAttachSegment(t, x, "lease-a", "seg-2", 20, 30)
	mustAttachSegment(t, x, "lease-a", "seg-3", 40, 50)
	mustCommitLease(t, x, "lease-a")
	merged, err := x.MergedSegments()
	if err != nil || merged != 2 {
		t.Fatalf("MergedSegments = %d/%v, want the adjacent pair coalesced into one interval", merged, err)
	}
	coverage, err := x.Coverage()
	if err != nil || coverage != 30 {
		t.Fatalf("Coverage = %d/%v, want 30 covered units", coverage, err)
	}
	segmentCount, err := x.SegmentCount()
	if err != nil || segmentCount != 3 {
		t.Fatalf("SegmentCount = %d/%v, want the three attached segments kept", segmentCount, err)
	}
	stats, err := x.Stats()
	if err != nil || stats.Merged != 2 {
		t.Fatalf("Stats = %+v/%v, want two merged intervals", stats, err)
	}
}

func TestRollbackDiscardsPendingSegments(t *testing.T) {
	x := impl.NewLeaseIndex(testLeaseLimits())
	mustOpenLease(t, x, "lease-a", "tenant-a", 60)
	mustAttachSegment(t, x, "lease-a", "seg-1", 10, 20)
	mustAttachSegment(t, x, "lease-a", "seg-2", 20, 30)
	lease, err := x.Rollback("lease-a")
	if err != nil || lease.Pending != 0 || lease.Segments != 0 || lease.Generation != 0 || lease.State != impl.LeaseOpen {
		t.Fatalf("lease = %+v/%v, want an open lease without segments", lease, err)
	}
	segmentCount, err := x.SegmentCount()
	if err != nil || segmentCount != 0 {
		t.Fatalf("SegmentCount = %d/%v, want 0", segmentCount, err)
	}
	pending, err := x.PendingSegments()
	if err != nil || pending != 0 {
		t.Fatalf("PendingSegments = %d/%v, want 0", pending, err)
	}
	if _, err := x.Segment("seg-1"); !errors.Is(err, impl.ErrSegmentNotFound) {
		t.Fatalf("rolled back segment error = %v, want ErrSegmentNotFound", err)
	}
	mustAttachSegment(t, x, "lease-a", "seg-3", 10, 20)
	stats, err := x.Stats()
	if err != nil || stats.RolledBack != 1 {
		t.Fatalf("Stats = %+v/%v, want one rollback", stats, err)
	}
}

func TestLookupFindsMergedLease(t *testing.T) {
	x := impl.NewLeaseIndex(testLeaseLimits())
	mustOpenLease(t, x, "lease-a", "tenant-a", 60)
	mustAttachSegment(t, x, "lease-a", "seg-a1", 10, 20)
	mustAttachSegment(t, x, "lease-a", "seg-a2", 20, 30)
	mustCommitLease(t, x, "lease-a")
	mustOpenLease(t, x, "lease-b", "tenant-b", 60)
	mustAttachSegment(t, x, "lease-b", "seg-b1", 40, 50)
	mustCommitLease(t, x, "lease-b")
	owner, err := x.Lookup(15)
	if err != nil || owner != "lease-a" {
		t.Fatalf("Lookup(15) = %q/%v, want lease-a", owner, err)
	}
	owner, err = x.Lookup(45)
	if err != nil || owner != "lease-b" {
		t.Fatalf("Lookup(45) = %q/%v, want lease-b", owner, err)
	}
	if _, err := x.Lookup(35); !errors.Is(err, impl.ErrKeyNotFound) {
		t.Fatalf("uncovered key error = %v, want ErrKeyNotFound", err)
	}
	covered, err := x.Covers("lease-a", 25)
	if err != nil || !covered {
		t.Fatalf("Covers(lease-a, 25) = %v/%v, want true", covered, err)
	}
	covered, err = x.Covers("lease-b", 25)
	if err != nil || covered {
		t.Fatalf("Covers(lease-b, 25) = %v/%v, want false", covered, err)
	}
	stats, err := x.Stats()
	if err != nil || stats.Queries != 5 {
		t.Fatalf("Stats = %+v/%v, want five queries counted", stats, err)
	}
}

func TestRetireTombstonesLeaseAndDropsSegments(t *testing.T) {
	x := impl.NewLeaseIndex(testLeaseLimits())
	mustOpenLease(t, x, "lease-a", "tenant-a", 60)
	mustAttachSegment(t, x, "lease-a", "seg-a1", 10, 20)
	mustAttachSegment(t, x, "lease-a", "seg-a2", 20, 30)
	mustCommitLease(t, x, "lease-a")
	mustOpenLease(t, x, "lease-b", "tenant-b", 60)
	mustAttachSegment(t, x, "lease-b", "seg-b1", 40, 50)
	mustCommitLease(t, x, "lease-b")
	retired, err := x.Retire("lease-a")
	if err != nil || retired.State != impl.LeaseRetired {
		t.Fatalf("Retire = %+v/%v, want a retired lease", retired, err)
	}
	leaseCount, err := x.LeaseCount()
	if err != nil || leaseCount != 1 {
		t.Fatalf("LeaseCount = %d/%v, want the single live lease", leaseCount, err)
	}
	tombs, err := x.Tombstones()
	if err != nil || len(tombs) != 1 || tombs[0] != "lease-a" {
		t.Fatalf("Tombstones = %v/%v, want lease-a", tombs, err)
	}
	merged, err := x.MergedSegments()
	if err != nil || merged != 1 {
		t.Fatalf("MergedSegments = %d/%v, want only the live lease coverage", merged, err)
	}
	if _, err := x.Lookup(15); !errors.Is(err, impl.ErrKeyNotFound) {
		t.Fatalf("retired key error = %v, want ErrKeyNotFound", err)
	}
	if _, err := x.Covers("lease-a", 15); !errors.Is(err, impl.ErrLeaseRetired) {
		t.Fatalf("retired covers error = %v, want ErrLeaseRetired", err)
	}
	if _, err := x.Open("lease-a", "tenant-a", 60); !errors.Is(err, impl.ErrLeaseExists) {
		t.Fatalf("reopened tombstone error = %v, want ErrLeaseExists", err)
	}
	stats, err := x.Stats()
	if err != nil || stats.Retired != 1 || stats.Tombstones != 1 {
		t.Fatalf("Stats = %+v/%v, want one retired lease and one tombstone", stats, err)
	}
}

func TestSecondCommitAdvancesGeneration(t *testing.T) {
	x := impl.NewLeaseIndex(testLeaseLimits())
	mustOpenLease(t, x, "lease-a", "tenant-a", 60)
	mustAttachSegment(t, x, "lease-a", "seg-1", 10, 20)
	mustAttachSegment(t, x, "lease-a", "seg-2", 30, 40)
	first := mustCommitLease(t, x, "lease-a")
	if first.Generation != 1 {
		t.Fatalf("first generation = %d, want 1", first.Generation)
	}
	mustAttachSegment(t, x, "lease-a", "seg-3", 40, 50)
	second := mustCommitLease(t, x, "lease-a")
	if second.Generation != 2 || second.State != impl.LeaseMerged || second.Pending != 0 {
		t.Fatalf("lease = %+v, want the second commit on generation two", second)
	}
	generation, err := x.Generation()
	if err != nil || generation != 2 {
		t.Fatalf("Generation = %d/%v, want 2", generation, err)
	}
	merged, err := x.MergedSegments()
	if err != nil || merged != 2 {
		t.Fatalf("MergedSegments = %d/%v, want the two separated intervals", merged, err)
	}
	coverage, err := x.Coverage()
	if err != nil || coverage != 30 {
		t.Fatalf("Coverage = %d/%v, want 30", coverage, err)
	}
	segmentCount, err := x.SegmentCount()
	if err != nil || segmentCount != 3 {
		t.Fatalf("SegmentCount = %d/%v, want the three segments", segmentCount, err)
	}
	stats, err := x.Stats()
	if err != nil || stats.Merges != 2 {
		t.Fatalf("Stats = %+v/%v, want two merges", stats, err)
	}
}

func TestLookupComparesStayWithinFanIn(t *testing.T) {
	limits := testLeaseLimits()
	limits.MaxFanIn = 4
	x := impl.NewLeaseIndex(limits)
	for i := 0; i < 4; i++ {
		leaseID := fmt.Sprintf("lease-%d", i)
		mustOpenLease(t, x, leaseID, "tenant-a", 60)
		base := int64(i * 100)
		mustAttachSegment(t, x, leaseID, fmt.Sprintf("seg-%d-a", i), base, base+10)
		mustAttachSegment(t, x, leaseID, fmt.Sprintf("seg-%d-b", i), base+10, base+20)
		mustCommitLease(t, x, leaseID)
	}
	merged, err := x.MergedSegments()
	if err != nil || merged != 4 {
		t.Fatalf("MergedSegments = %d/%v, want four coalesced intervals", merged, err)
	}
	coverage, err := x.Coverage()
	if err != nil || coverage != 40 {
		t.Fatalf("Coverage = %d/%v, want 40", coverage, err)
	}
	const rounds = 4
	for round := 0; round < rounds; round++ {
		for i := 0; i < 4; i++ {
			owner, err := x.Lookup(int64(i*100 + 5))
			if err != nil || owner != fmt.Sprintf("lease-%d", i) {
				t.Fatalf("Lookup(%d) = %q/%v, want lease-%d", i*100+5, owner, err, i)
			}
		}
	}
	compares, err := x.Compares()
	if err != nil || compares <= 0 || compares > rounds*4*limits.MaxFanIn {
		t.Fatalf("Compares = %d/%v, want a positive count within the fan-in budget", compares, err)
	}
	stats, err := x.Stats()
	if err != nil || stats.Queries != rounds*4 || stats.Compares != compares {
		t.Fatalf("Stats = %+v/%v, want the query counters to match", stats, err)
	}
}

// ---- 拒绝 ----

func TestOpenRejectsDuplicateAndInvalidLease(t *testing.T) {
	x := impl.NewLeaseIndex(testLeaseLimits())
	mustOpenLease(t, x, "lease-a", "tenant-a", 60)
	if _, err := x.Open("lease-a", "tenant-b", 60); !errors.Is(err, impl.ErrLeaseExists) {
		t.Fatalf("duplicate lease error = %v, want ErrLeaseExists", err)
	}
	if _, err := x.Open("", "tenant-a", 60); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("empty id error = %v, want ErrInvalidArgument", err)
	}
	if _, err := x.Open("lease-x", "", 60); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("empty tenant error = %v, want ErrInvalidArgument", err)
	}
	if _, err := x.Open("lease-y", "tenant-a", 0); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero ttl error = %v, want ErrInvalidArgument", err)
	}
	count, err := x.LeaseCount()
	if err != nil || count != 1 {
		t.Fatalf("LeaseCount = %d/%v, want the original lease only", count, err)
	}
	stats, err := x.Stats()
	if err != nil || stats.Rejections != 4 {
		t.Fatalf("Stats = %+v/%v, want four rejections", stats, err)
	}
}

func TestAttachRejectsOutOfOrderSegments(t *testing.T) {
	x := impl.NewLeaseIndex(testLeaseLimits())
	if _, err := x.Attach("lease-x", "seg-1", 10, 20); !errors.Is(err, impl.ErrLeaseNotFound) {
		t.Fatalf("unknown lease error = %v, want ErrLeaseNotFound", err)
	}
	mustOpenLease(t, x, "lease-a", "tenant-a", 60)
	if _, err := x.Attach("lease-a", "seg-0", 20, 10); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("inverted range error = %v, want ErrInvalidArgument", err)
	}
	mustAttachSegment(t, x, "lease-a", "seg-1", 10, 20)
	if _, err := x.Attach("lease-a", "seg-2", 15, 25); !errors.Is(err, impl.ErrSegmentOrder) {
		t.Fatalf("overlap error = %v, want ErrSegmentOrder", err)
	}
	if _, err := x.Attach("lease-a", "seg-1", 30, 40); !errors.Is(err, impl.ErrDuplicateSegment) {
		t.Fatalf("duplicate segment error = %v, want ErrDuplicateSegment", err)
	}
	lease, err := x.Lease("lease-a")
	if err != nil || lease.Pending != 1 || lease.Segments != 1 {
		t.Fatalf("lease = %+v/%v, want the single accepted segment", lease, err)
	}
	segmentCount, err := x.SegmentCount()
	if err != nil || segmentCount != 1 {
		t.Fatalf("SegmentCount = %d/%v, want 1", segmentCount, err)
	}
}

func TestCommitRejectsUnknownEmptyAndRetired(t *testing.T) {
	x := impl.NewLeaseIndex(testLeaseLimits())
	if _, err := x.Commit("lease-x"); !errors.Is(err, impl.ErrLeaseNotFound) {
		t.Fatalf("unknown commit error = %v, want ErrLeaseNotFound", err)
	}
	mustOpenLease(t, x, "lease-a", "tenant-a", 60)
	if _, err := x.Commit("lease-a"); !errors.Is(err, impl.ErrNoPendingSegments) {
		t.Fatalf("empty commit error = %v, want ErrNoPendingSegments", err)
	}
	mustAttachSegment(t, x, "lease-a", "seg-1", 10, 20)
	mustCommitLease(t, x, "lease-a")
	if _, err := x.Commit("lease-a"); !errors.Is(err, impl.ErrNoPendingSegments) {
		t.Fatalf("repeat commit error = %v, want ErrNoPendingSegments", err)
	}
	if _, err := x.Retire("lease-a"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if _, err := x.Commit("lease-a"); !errors.Is(err, impl.ErrLeaseRetired) {
		t.Fatalf("retired commit error = %v, want ErrLeaseRetired", err)
	}
	if _, err := x.Rollback("lease-x"); !errors.Is(err, impl.ErrLeaseNotFound) {
		t.Fatalf("unknown rollback error = %v, want ErrLeaseNotFound", err)
	}
}

// ---- 配额 ----

func TestOpenEnforcesLeaseCapAndReusesSlot(t *testing.T) {
	limits := testLeaseLimits()
	limits.MaxLeases = 2
	x := impl.NewLeaseIndex(limits)
	mustOpenLease(t, x, "lease-a", "tenant-a", 60)
	mustOpenLease(t, x, "lease-b", "tenant-b", 60)
	if _, err := x.Open("lease-c", "tenant-c", 60); !errors.Is(err, impl.ErrLeaseCap) {
		t.Fatalf("lease cap error = %v, want ErrLeaseCap", err)
	}
	if _, err := x.Retire("lease-a"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	mustOpenLease(t, x, "lease-c", "tenant-c", 60)
	count, err := x.LeaseCount()
	if err != nil || count != 2 {
		t.Fatalf("LeaseCount = %d/%v, want two live leases", count, err)
	}
	tombs, err := x.Tombstones()
	if err != nil || len(tombs) != 1 || tombs[0] != "lease-a" {
		t.Fatalf("Tombstones = %v/%v, want lease-a", tombs, err)
	}
	stats, err := x.Stats()
	if err != nil || stats.Rejections != 1 {
		t.Fatalf("Stats = %+v/%v, want one rejection", stats, err)
	}
}

func TestAttachEnforcesSegmentAndPendingCaps(t *testing.T) {
	limits := testLeaseLimits()
	limits.MaxSegments = 3
	limits.MaxPending = 2
	x := impl.NewLeaseIndex(limits)
	mustOpenLease(t, x, "lease-a", "tenant-a", 60)
	mustOpenLease(t, x, "lease-b", "tenant-b", 60)
	mustAttachSegment(t, x, "lease-a", "seg-1", 10, 20)
	mustAttachSegment(t, x, "lease-a", "seg-2", 20, 30)
	if _, err := x.Attach("lease-a", "seg-3", 30, 40); !errors.Is(err, impl.ErrPendingCap) {
		t.Fatalf("pending cap error = %v, want ErrPendingCap", err)
	}
	mustAttachSegment(t, x, "lease-b", "seg-4", 10, 20)
	if _, err := x.Attach("lease-b", "seg-5", 20, 30); !errors.Is(err, impl.ErrSegmentCap) {
		t.Fatalf("segment cap error = %v, want ErrSegmentCap", err)
	}
	segmentCount, err := x.SegmentCount()
	if err != nil || segmentCount != 3 {
		t.Fatalf("SegmentCount = %d/%v, want 3", segmentCount, err)
	}
	pending, err := x.PendingSegments()
	if err != nil || pending != 3 {
		t.Fatalf("PendingSegments = %d/%v, want 3", pending, err)
	}
	mustCommitLease(t, x, "lease-a")
	if _, err := x.Attach("lease-b", "seg-6", 20, 30); !errors.Is(err, impl.ErrSegmentCap) {
		t.Fatalf("live segment cap error = %v, want ErrSegmentCap", err)
	}
	if _, err := x.Retire("lease-a"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	segmentCount, err = x.SegmentCount()
	if err != nil || segmentCount != 1 {
		t.Fatalf("SegmentCount after retire = %d/%v, want the single lease-b segment", segmentCount, err)
	}
	mustAttachSegment(t, x, "lease-b", "seg-6", 20, 30)
	segmentCount, err = x.SegmentCount()
	if err != nil || segmentCount != 2 {
		t.Fatalf("SegmentCount after reuse = %d/%v, want 2", segmentCount, err)
	}
}

// ---- 导出与载入 ----

func TestExportLedgerRoundTripsGenerations(t *testing.T) {
	x := impl.NewLeaseIndex(testLeaseLimits())
	mustOpenLease(t, x, "lease-a", "tenant-a", 60)
	mustAttachSegment(t, x, "lease-a", "seg-a1", 10, 20)
	mustAttachSegment(t, x, "lease-a", "seg-a2", 20, 30)
	mustCommitLease(t, x, "lease-a")
	mustOpenLease(t, x, "lease-b", "tenant-b", 60)
	mustAttachSegment(t, x, "lease-b", "seg-b1", 40, 50)
	mustCommitLease(t, x, "lease-b")
	if _, err := x.Retire("lease-b"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	data, err := x.ExportLedger()
	if err != nil || len(data) == 0 {
		t.Fatalf("ExportLedger = %d bytes/%v, want a ledger image", len(data), err)
	}
	restored := impl.NewLeaseIndex(testLeaseLimits())
	if err := restored.LoadLedger(data); err != nil {
		t.Fatalf("LoadLedger failed: %v", err)
	}
	generation, err := restored.Generation()
	if err != nil || generation != 2 {
		t.Fatalf("Generation = %d/%v, want the exported generation", generation, err)
	}
	leaseCount, err := restored.LeaseCount()
	if err != nil || leaseCount != 1 {
		t.Fatalf("LeaseCount = %d/%v, want the single live lease", leaseCount, err)
	}
	tombs, err := restored.Tombstones()
	if err != nil || len(tombs) != 1 || tombs[0] != "lease-b" {
		t.Fatalf("Tombstones = %v/%v, want lease-b", tombs, err)
	}
	merged, err := restored.MergedSegments()
	if err != nil || merged != 1 {
		t.Fatalf("MergedSegments = %d/%v, want the coalesced lease-a interval", merged, err)
	}
	owner, err := restored.Lookup(15)
	if err != nil || owner != "lease-a" {
		t.Fatalf("Lookup(15) = %q/%v, want lease-a", owner, err)
	}
	leaseGeneration, err := restored.GenerationOf("lease-a")
	if err != nil || leaseGeneration != 1 {
		t.Fatalf("GenerationOf = %d/%v, want 1", leaseGeneration, err)
	}
	if err := restored.LoadLedger(nil); !errors.Is(err, impl.ErrBadLedger) {
		t.Fatalf("nil ledger error = %v, want ErrBadLedger", err)
	}
	if err := restored.LoadLedger(data[:len(data)/2]); !errors.Is(err, impl.ErrBadLedger) {
		t.Fatalf("truncated ledger error = %v, want ErrBadLedger", err)
	}
	if err := restored.LoadLedger([]byte("{broken")); !errors.Is(err, impl.ErrBadLedger) {
		t.Fatalf("broken ledger error = %v, want ErrBadLedger", err)
	}
	leaseCount, err = restored.LeaseCount()
	if err != nil || leaseCount != 1 {
		t.Fatalf("LeaseCount after rejected loads = %d/%v, want the loaded state intact", leaseCount, err)
	}
	mustAttachSegment(t, restored, "lease-a", "seg-a3", 30, 40)
	mergedLease := mustCommitLease(t, restored, "lease-a")
	if mergedLease.Generation != 3 {
		t.Fatalf("generation after reload = %d, want 3", mergedLease.Generation)
	}
	merged, err = restored.MergedSegments()
	if err != nil || merged != 1 {
		t.Fatalf("MergedSegments after reload commit = %d/%v, want one coalesced interval", merged, err)
	}
	coverage, err := restored.Coverage()
	if err != nil || coverage != 30 {
		t.Fatalf("Coverage = %d/%v, want 30", coverage, err)
	}
}

// ---- 并发 ----

func TestConcurrentCommitOnDistinctLeases(t *testing.T) {
	limits := testLeaseLimits()
	limits.MaxLeases = 16
	limits.MaxSegments = 32
	limits.MaxPending = 2
	x := impl.NewLeaseIndex(limits)
	const workers = 6
	for i := 0; i < workers; i++ {
		mustOpenLease(t, x, fmt.Sprintf("lease-%02d", i), "tenant-a", 60)
	}
	var wg sync.WaitGroup
	errs := make([]error, workers)
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func(i int) {
			defer wg.Done()
			leaseID := fmt.Sprintf("lease-%02d", i)
			base := int64(i * 100)
			if _, err := x.Attach(leaseID, fmt.Sprintf("seg-%02d-a", i), base, base+10); err != nil {
				errs[i] = err
				return
			}
			if _, err := x.Attach(leaseID, fmt.Sprintf("seg-%02d-b", i), base+10, base+20); err != nil {
				errs[i] = err
				return
			}
			_, errs[i] = x.Commit(leaseID)
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("concurrent commit %d failed: %v", i, err)
		}
	}
	generation, err := x.Generation()
	if err != nil || generation != workers {
		t.Fatalf("Generation = %d/%v, want %d committed generations", generation, err, workers)
	}
	merged, err := x.MergedSegments()
	if err != nil || merged != workers {
		t.Fatalf("MergedSegments = %d/%v, want one interval per lease", merged, err)
	}
	seen := make(map[uint64]struct{}, workers)
	for i := 0; i < workers; i++ {
		leaseGeneration, err := x.GenerationOf(fmt.Sprintf("lease-%02d", i))
		if err != nil || leaseGeneration == 0 {
			t.Fatalf("GenerationOf(%d) = %d/%v, want a committed generation", i, leaseGeneration, err)
		}
		seen[leaseGeneration] = struct{}{}
	}
	if len(seen) != workers {
		t.Fatalf("lease generations = %v, want %d distinct values", seen, workers)
	}
	stats, err := x.Stats()
	if err != nil || stats.Merges != workers {
		t.Fatalf("Stats = %+v/%v, want %d merges", stats, err, workers)
	}
}
