package task

import (
	"errors"
	"testing"

	impl "gsb/batch70-go-security-group-membership-index"
)

func testMembershipLimits() impl.MembershipLimits {
	return impl.MembershipLimits{
		MaxGroups:           5,
		MaxMembersPerGroup:  6,
		MaxWeightPerGroup:   1000,
		MaxOutstandingBatch: 4,
		MaxTombstones:       6,
	}
}

func newTestIndex() *impl.GroupMembershipIndex {
	return impl.NewGroupMembershipIndex(testMembershipLimits())
}

func openGroup(t *testing.T, index *impl.GroupMembershipIndex, group string, generation uint64, capacity int) impl.GroupView {
	t.Helper()
	view, err := index.Open(group, generation, capacity)
	if err != nil {
		t.Fatalf("Open(%q, %d, %d) failed: %v", group, generation, capacity, err)
	}
	return view
}

func attachMember(t *testing.T, index *impl.GroupMembershipIndex, group, principal, source string, weight int) impl.MemberView {
	t.Helper()
	member, err := index.Attach(group, principal, source, weight)
	if err != nil {
		t.Fatalf("Attach(%q, %q, %q, %d) failed: %v", group, principal, source, weight, err)
	}
	return member
}

func commitMember(t *testing.T, index *impl.GroupMembershipIndex, group string, generation uint64, batch uint64, principal string) impl.MergeBatchView {
	t.Helper()
	merged, err := index.Commit(group, generation, batch, principal)
	if err != nil {
		t.Fatalf("Commit(%q, %d, %d, %q) failed: %v", group, generation, batch, principal, err)
	}
	return merged
}

// Construction and limits.

func TestNewIndexStartsEmptyAndOpensGroup(t *testing.T) {
	index := newTestIndex()
	if got := len(index.GroupIDs()); got != 0 {
		t.Fatalf("len(GroupIDs()) = %d, want 0", got)
	}
	if got := index.Limits(); got != testMembershipLimits() {
		t.Fatalf("Limits() = %+v, want %+v", got, testMembershipLimits())
	}
	view := openGroup(t, index, "grp-eng", 1, 200)
	if view.ID != "grp-eng" || view.Generation != 1 || view.Capacity != 200 || view.Used != 0 || view.Members != 0 || view.Batches != 0 || view.Retired {
		t.Fatalf("group view = %+v, want generation 1 with a capacity of 200", view)
	}
	if got := index.Generation("grp-eng"); got != 1 {
		t.Fatalf("Generation() = %d, want 1", got)
	}
	if got := index.MergedCount("grp-eng"); got != 0 {
		t.Fatalf("MergedCount() = %d, want 0", got)
	}
	if stats := index.Stats(); stats.Groups != 1 || stats.Members != 0 || stats.Weight != 0 {
		t.Fatalf("stats = %+v, want one group without members", stats)
	}
}

func TestApplyLimitsReplacesAndRejectsInvalid(t *testing.T) {
	index := newTestIndex()
	limits := impl.MembershipLimits{
		MaxGroups:           2,
		MaxMembersPerGroup:  3,
		MaxWeightPerGroup:   90,
		MaxOutstandingBatch: 2,
		MaxTombstones:       1,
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
	cases := []impl.MembershipLimits{
		{MaxGroups: 0, MaxMembersPerGroup: 3, MaxWeightPerGroup: 90, MaxOutstandingBatch: 2, MaxTombstones: 1},
		{MaxGroups: 2, MaxMembersPerGroup: 0, MaxWeightPerGroup: 90, MaxOutstandingBatch: 2, MaxTombstones: 1},
		{MaxGroups: 2, MaxMembersPerGroup: 3, MaxWeightPerGroup: 0, MaxOutstandingBatch: 2, MaxTombstones: 1},
		{MaxGroups: 2, MaxMembersPerGroup: 3, MaxWeightPerGroup: 90, MaxOutstandingBatch: 0, MaxTombstones: 1},
		{MaxGroups: 2, MaxMembersPerGroup: 3, MaxWeightPerGroup: 90, MaxOutstandingBatch: 2, MaxTombstones: 0},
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

func TestAttachRegistersMember(t *testing.T) {
	index := newTestIndex()
	openGroup(t, index, "grp-eng", 1, 300)
	member := attachMember(t, index, "grp-eng", "alice", "hr-directory", 40)
	if member.Group != "grp-eng" || member.Principal != "alice" || member.Source != "hr-directory" || member.Weight != 40 || member.Generation != 1 || member.Merged {
		t.Fatalf("member = %+v, want a pending forty point member", member)
	}
	if stored, ok := index.Member("grp-eng", "alice"); !ok || stored.Weight != 40 || stored.Merged {
		t.Fatalf("Member() = %+v/%v, want the registered member", stored, ok)
	}
	if members := index.Members("grp-eng"); len(members) != 1 || members[0].Principal != "alice" {
		t.Fatalf("Members() = %+v, want one member", members)
	}
	if groups := index.LookupSource("hr-directory"); len(groups) != 1 || groups[0] != "grp-eng" {
		t.Fatalf("LookupSource() = %+v, want [grp-eng]", groups)
	}
	if stats := index.Stats(); stats.Members != 1 || stats.Weight != 40 {
		t.Fatalf("stats = %+v, want one member holding forty weight", stats)
	}
}

func TestCommitMergesMemberAndRollback(t *testing.T) {
	index := newTestIndex()
	openGroup(t, index, "grp-eng", 1, 300)
	attachMember(t, index, "grp-eng", "alice", "hr-directory", 40)
	merged := commitMember(t, index, "grp-eng", 1, 9, "alice")
	if merged.Group != "grp-eng" || merged.Batch != 9 || merged.Principal != "alice" || merged.Weight != 40 || merged.Generation != 1 {
		t.Fatalf("merge batch = %+v, want batch 9 merging alice", merged)
	}
	if got := index.MergedCount("grp-eng"); got != 1 {
		t.Fatalf("MergedCount() = %d, want 1", got)
	}
	if member, ok := index.Member("grp-eng", "alice"); !ok || !member.Merged {
		t.Fatalf("Member() = %+v/%v, want a merged member", member, ok)
	}
	if err := index.Rollback("grp-eng", 9); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if member, ok := index.Member("grp-eng", "alice"); !ok || member.Merged {
		t.Fatalf("Member() after rollback = %+v/%v, want a pending member", member, ok)
	}
	if got := index.MergedCount("grp-eng"); got != 0 {
		t.Fatalf("MergedCount() after rollback = %d, want 0", got)
	}
	if err := index.Rollback("grp-eng", 10); !errors.Is(err, impl.ErrBatchNotFound) {
		t.Fatalf("unknown batch rollback error = %v, want ErrBatchNotFound", err)
	}
	if stats := index.Stats(); stats.RolledBack != 1 || stats.Merged != 0 || stats.Weight != 40 {
		t.Fatalf("stats = %+v, want one rollback with the member still holding forty", stats)
	}
}

// Rejections.

func TestOpenRejectsDuplicateAndStaleGeneration(t *testing.T) {
	index := newTestIndex()
	openGroup(t, index, "grp-eng", 1, 100)
	if _, err := index.Open("grp-eng", 1, 100); !errors.Is(err, impl.ErrGroupExists) {
		t.Fatalf("duplicate generation error = %v, want ErrGroupExists", err)
	}
	if _, err := index.Open("grp-eng", 0, 100); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero generation error = %v, want ErrInvalidArgument", err)
	}
	next := openGroup(t, index, "grp-eng", 2, 120)
	if next.Generation != 2 || next.Capacity != 120 {
		t.Fatalf("next generation = %+v, want generation 2 with a capacity of 120", next)
	}
	if _, err := index.Open("grp-eng", 1, 100); !errors.Is(err, impl.ErrStaleGeneration) {
		t.Fatalf("stale generation error = %v, want ErrStaleGeneration", err)
	}
}

func TestAttachRejectsDuplicateAndInvalid(t *testing.T) {
	index := newTestIndex()
	openGroup(t, index, "grp-eng", 1, 200)
	attachMember(t, index, "grp-eng", "alice", "hr-directory", 40)
	if _, err := index.Attach("grp-eng", "alice", "vpn-directory", 10); !errors.Is(err, impl.ErrMemberExists) {
		t.Fatalf("duplicate member error = %v, want ErrMemberExists", err)
	}
	if _, err := index.Attach("grp-eng", "bob", "hr-directory", 0); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero weight error = %v, want ErrInvalidArgument", err)
	}
	if _, err := index.Attach("grp-eng", "", "hr-directory", 10); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("empty principal error = %v, want ErrInvalidArgument", err)
	}
	if _, err := index.Attach("grp-eng", "bob", "", 10); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("empty source error = %v, want ErrInvalidArgument", err)
	}
	if _, err := index.Attach("grp-missing", "bob", "hr-directory", 10); !errors.Is(err, impl.ErrGroupNotFound) {
		t.Fatalf("unknown group error = %v, want ErrGroupNotFound", err)
	}
	if got := len(index.Members("grp-eng")); got != 1 {
		t.Fatalf("len(Members()) after rejections = %d, want 1", got)
	}
}

func TestCommitRejectsDuplicateBatchAndMergedMember(t *testing.T) {
	index := newTestIndex()
	openGroup(t, index, "grp-eng", 1, 200)
	attachMember(t, index, "grp-eng", "alice", "hr-directory", 20)
	attachMember(t, index, "grp-eng", "bob", "hr-directory", 20)
	if _, err := index.Commit("grp-eng", 2, 1, "alice"); !errors.Is(err, impl.ErrStaleGeneration) {
		t.Fatalf("stale generation error = %v, want ErrStaleGeneration", err)
	}
	if _, err := index.Commit("grp-eng", 1, 1, "carol"); !errors.Is(err, impl.ErrMemberNotFound) {
		t.Fatalf("unknown member error = %v, want ErrMemberNotFound", err)
	}
	commitMember(t, index, "grp-eng", 1, 1, "alice")
	if _, err := index.Commit("grp-eng", 1, 1, "bob"); !errors.Is(err, impl.ErrBatchExists) {
		t.Fatalf("duplicate batch error = %v, want ErrBatchExists", err)
	}
	if _, err := index.Commit("grp-eng", 1, 2, "alice"); !errors.Is(err, impl.ErrMemberMerged) {
		t.Fatalf("repeated member error = %v, want ErrMemberMerged", err)
	}
	if got := index.MergedCount("grp-eng"); got != 1 {
		t.Fatalf("MergedCount() after rejections = %d, want 1", got)
	}
	if stats := index.Stats(); stats.Rejected == 0 || stats.Merged != 1 {
		t.Fatalf("stats = %+v, want one merge and recorded rejections", stats)
	}
}

// Quotas.

func TestGroupAndMemberQuotaRejectsExtra(t *testing.T) {
	limits := testMembershipLimits()
	limits.MaxGroups = 2
	limits.MaxMembersPerGroup = 2
	index := impl.NewGroupMembershipIndex(limits)
	openGroup(t, index, "grp-a", 1, 50)
	openGroup(t, index, "grp-b", 1, 50)
	if _, err := index.Open("grp-c", 1, 50); !errors.Is(err, impl.ErrGroupCap) {
		t.Fatalf("group over capacity error = %v, want ErrGroupCap", err)
	}
	attachMember(t, index, "grp-a", "alice", "hr-directory", 10)
	attachMember(t, index, "grp-a", "bob", "hr-directory", 10)
	if _, err := index.Attach("grp-a", "carol", "hr-directory", 10); !errors.Is(err, impl.ErrMemberCap) {
		t.Fatalf("member over capacity error = %v, want ErrMemberCap", err)
	}
}
