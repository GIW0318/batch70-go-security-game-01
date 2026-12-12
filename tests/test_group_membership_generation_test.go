package task

import (
	"errors"
	"sync"
	"testing"

	impl "gsb/batch70-go-security-group-membership-index"
)

// Generation, tombstone, export, load and concurrency.

func TestOpenNextGenerationClearsMembersAndBatches(t *testing.T) {
	index := newTestIndex()
	openGroup(t, index, "grp-eng", 1, 50)
	attachMember(t, index, "grp-eng", "alice", "hr-directory", 10)
	attachMember(t, index, "grp-eng", "bob", "hr-directory", 10)
	commitMember(t, index, "grp-eng", 1, 1, "alice")
	if got := index.MergedCount("grp-eng"); got != 1 {
		t.Fatalf("MergedCount() = %d, want 1", got)
	}
	next := openGroup(t, index, "grp-eng", 2, 80)
	if next.Generation != 2 || next.Capacity != 80 || next.Used != 0 || next.Members != 0 || next.Batches != 0 {
		t.Fatalf("group view = %+v, want a clean generation 2 with a capacity of 80", next)
	}
	if got := index.MergedCount("grp-eng"); got != 0 {
		t.Fatalf("MergedCount() after the switch = %d, want 0", got)
	}
	if _, ok := index.Member("grp-eng", "alice"); ok {
		t.Fatalf("Member() still reports a member of the old generation")
	}
	if members := index.Members("grp-eng"); len(members) != 0 {
		t.Fatalf("Members() = %+v, want none after the switch", members)
	}
	attachMember(t, index, "grp-eng", "alice", "vpn-directory", 4)
	commitMember(t, index, "grp-eng", 2, 3, "alice")
	if got := index.MergedCount("grp-eng"); got != 1 {
		t.Fatalf("MergedCount() after reattaching = %d, want 1", got)
	}
}

func TestRetireWritesTombstoneAndPrune(t *testing.T) {
	index := newTestIndex()
	openGroup(t, index, "grp-eng", 1, 20)
	attachMember(t, index, "grp-eng", "alice", "hr-directory", 5)
	commitMember(t, index, "grp-eng", 1, 1, "alice")
	if err := index.Retire("grp-eng"); !errors.Is(err, impl.ErrGroupBusy) {
		t.Fatalf("retire with merged batches error = %v, want ErrGroupBusy", err)
	}
	if err := index.Rollback("grp-eng", 1); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if err := index.Retire("grp-eng"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if !index.Retired("grp-eng") {
		t.Fatalf("Retired() = false, want true")
	}
	if view, ok := index.Group("grp-eng"); !ok || !view.Retired {
		t.Fatalf("Group() = %+v/%v, want a retired group", view, ok)
	}
	tombstone, ok := index.Tombstone("grp-eng")
	if !ok || tombstone.ID != "grp-eng" || tombstone.Generation != 1 || tombstone.Members != 1 || tombstone.Weight != 5 || tombstone.Batches != 0 {
		t.Fatalf("Tombstone() = %+v/%v, want a clean tombstone of generation 1", tombstone, ok)
	}
	if got := len(index.Tombstones()); got != 1 {
		t.Fatalf("len(Tombstones()) = %d, want 1", got)
	}
	if _, err := index.Attach("grp-eng", "bob", "hr-directory", 1); !errors.Is(err, impl.ErrGroupRetired) {
		t.Fatalf("attach after retire error = %v, want ErrGroupRetired", err)
	}
	for _, id := range []string{"grp-ops", "grp-fin"} {
		openGroup(t, index, id, 1, 20)
		if err := index.Retire(id); err != nil {
			t.Fatalf("Retire(%q) failed: %v", id, err)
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
	if _, ok := index.Tombstone("grp-eng"); ok {
		t.Fatalf("Tombstone() still reports the pruned group")
	}
	if got := index.PruneTombstones(0); got != 2 {
		t.Fatalf("PruneTombstones(0) = %d, want 2", got)
	}
	if got := len(index.Tombstones()); got != 0 {
		t.Fatalf("len(Tombstones()) = %d, want 0", got)
	}
}

func TestRetireRejectsUnknownAndRetired(t *testing.T) {
	index := newTestIndex()
	if err := index.Retire("grp-missing"); !errors.Is(err, impl.ErrGroupNotFound) {
		t.Fatalf("unknown retire error = %v, want ErrGroupNotFound", err)
	}
	openGroup(t, index, "grp-eng", 1, 20)
	if err := index.Retire("grp-eng"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if err := index.Retire("grp-eng"); !errors.Is(err, impl.ErrGroupRetired) {
		t.Fatalf("repeated retire error = %v, want ErrGroupRetired", err)
	}
	if got := len(index.Tombstones()); got != 1 {
		t.Fatalf("len(Tombstones()) = %d, want 1", got)
	}
}

func TestWeightAndBatchQuotaRejectsExtra(t *testing.T) {
	limits := testMembershipLimits()
	limits.MaxWeightPerGroup = 100
	limits.MaxMembersPerGroup = 8
	limits.MaxOutstandingBatch = 2
	index := impl.NewGroupMembershipIndex(limits)
	openGroup(t, index, "grp-eng", 1, 100)
	attachMember(t, index, "grp-eng", "alice", "hr-directory", 60)
	if _, err := index.Attach("grp-eng", "bob", "hr-directory", 50); !errors.Is(err, impl.ErrWeightExhausted) {
		t.Fatalf("weight over capacity error = %v, want ErrWeightExhausted", err)
	}
	attachMember(t, index, "grp-eng", "bob", "hr-directory", 30)
	commitMember(t, index, "grp-eng", 1, 1, "alice")
	commitMember(t, index, "grp-eng", 1, 2, "bob")
	attachMember(t, index, "grp-eng", "carol", "vpn-directory", 5)
	if _, err := index.Commit("grp-eng", 1, 3, "carol"); !errors.Is(err, impl.ErrBatchCap) {
		t.Fatalf("batch over capacity error = %v, want ErrBatchCap", err)
	}
	if got := index.MergedCount("grp-eng"); got != 2 {
		t.Fatalf("MergedCount() = %d, want 2", got)
	}
}

func TestExportLoadRoundTripRestoresIndex(t *testing.T) {
	index := newTestIndex()
	openGroup(t, index, "grp-eng", 1, 60)
	attachMember(t, index, "grp-eng", "alice", "hr-directory", 20)
	attachMember(t, index, "grp-eng", "bob", "hr-directory", 10)
	commitMember(t, index, "grp-eng", 1, 5, "alice")
	openGroup(t, index, "grp-ops", 1, 30)
	attachMember(t, index, "grp-ops", "carol", "vpn-directory", 15)
	commitMember(t, index, "grp-ops", 1, 6, "carol")
	if err := index.Rollback("grp-ops", 6); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if err := index.Retire("grp-ops"); err != nil {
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
	restored := impl.NewGroupMembershipIndex(testMembershipLimits())
	if err := restored.LoadLedger(snapshot); err != nil {
		t.Fatalf("LoadLedger failed: %v", err)
	}
	if got := restored.Limits(); got != testMembershipLimits() {
		t.Fatalf("restored Limits() = %+v, want %+v", got, testMembershipLimits())
	}
	if got := restored.Generation("grp-eng"); got != 1 {
		t.Fatalf("restored Generation() = %d, want 1", got)
	}
	if member, ok := restored.Member("grp-eng", "alice"); !ok || !member.Merged || member.Weight != 20 {
		t.Fatalf("restored Member() = %+v/%v, want the merged alice member", member, ok)
	}
	if members := restored.Members("grp-eng"); len(members) != 2 {
		t.Fatalf("restored Members() = %+v, want two members", members)
	}
	if got := restored.MergedCount("grp-eng"); got != 1 {
		t.Fatalf("restored MergedCount() = %d, want 1", got)
	}
	if groups := restored.LookupSource("hr-directory"); len(groups) != 1 || groups[0] != "grp-eng" {
		t.Fatalf("restored LookupSource() = %+v, want [grp-eng]", groups)
	}
	tombstones := restored.Tombstones()
	if len(tombstones) != 1 || tombstones[0].ID != "grp-ops" || tombstones[0].Members != 1 {
		t.Fatalf("restored Tombstones() = %+v, want the grp-ops tombstone", tombstones)
	}
	if stats := restored.Stats(); stats.Members != 2 || stats.Merged != 1 || stats.Tombstones != 1 {
		t.Fatalf("restored stats = %+v, want two members with one merge and one tombstone", stats)
	}
	commitMember(t, restored, "grp-eng", 1, 7, "bob")
	if got := restored.MergedCount("grp-eng"); got != 2 {
		t.Fatalf("MergedCount() after restore and commit = %d, want 2", got)
	}
}

func TestLoadLedgerRejectsMalformedAndKeepsState(t *testing.T) {
	index := newTestIndex()
	openGroup(t, index, "grp-eng", 1, 40)
	attachMember(t, index, "grp-eng", "alice", "hr-directory", 15)
	commitMember(t, index, "grp-eng", 1, 1, "alice")
	if err := index.LoadLedger(impl.GroupSnapshot{}); !errors.Is(err, impl.ErrBadSnapshot) {
		t.Fatalf("empty snapshot error = %v, want ErrBadSnapshot", err)
	}
	if got := index.MergedCount("grp-eng"); got != 1 {
		t.Fatalf("MergedCount() after rejected load = %d, want 1", got)
	}
	if member, ok := index.Member("grp-eng", "alice"); !ok || !member.Merged {
		t.Fatalf("Member() missing after rejected load")
	}
	if got := len(index.GroupIDs()); got != 1 {
		t.Fatalf("len(GroupIDs()) after rejected load = %d, want 1", got)
	}
}

func TestConcurrentAttachDifferentMembers(t *testing.T) {
	limits := testMembershipLimits()
	limits.MaxMembersPerGroup = 8
	limits.MaxWeightPerGroup = 1000
	index := impl.NewGroupMembershipIndex(limits)
	openGroup(t, index, "grp-eng", 1, 800)
	const workers = 8
	var wg sync.WaitGroup
	errs := make([]error, workers)
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func(i int) {
			defer wg.Done()
			_, errs[i] = index.Attach("grp-eng", principalID(i), "hr-directory", 10)
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("member %d attach failed: %v", i, err)
		}
	}
	if got := len(index.Members("grp-eng")); got != workers {
		t.Fatalf("len(Members()) = %d, want %d", got, workers)
	}
	if stats := index.Stats(); stats.Members != workers || stats.Weight != workers*10 || stats.Rejected != 0 {
		t.Fatalf("stats = %+v, want %d members holding %d weight", stats, workers, workers*10)
	}
	for i := 0; i < workers; i++ {
		if member, ok := index.Member("grp-eng", principalID(i)); !ok || member.Weight != 10 {
			t.Fatalf("member %d = %+v/%v, want the registered member", i+1, member, ok)
		}
	}
}

func principalID(i int) string {
	return "principal-" + string(rune('a'+i))
}
