package task

import (
	"errors"
	"sync"
	"testing"

	impl "gsb/batch70-go-security-role-binding-index"
)

func testBindingLimits() impl.BindingLimits {
	return impl.BindingLimits{
		MaxRoles:             8,
		MaxPrincipalsPerRole: 4,
		MaxBindingWeight:     1000,
		MaxBatchSize:         64,
		MaxOutstandingBatch:  16,
		MaxTombstones:        8,
	}
}

func newTestIndex() *impl.RoleBindingIndex {
	return impl.NewRoleBindingIndex(testBindingLimits())
}

func openRole(t *testing.T, index *impl.RoleBindingIndex, id string, generation uint64, capacity int) impl.RoleView {
	t.Helper()
	view, err := index.Open(id, generation, capacity)
	if err != nil {
		t.Fatalf("Open(%q, %d, %d) failed: %v", id, generation, capacity, err)
	}
	return view
}

func attachPrincipal(t *testing.T, index *impl.RoleBindingIndex, id, principal string, weight int) impl.BindingView {
	t.Helper()
	view, err := index.Attach(id, principal, weight)
	if err != nil {
		t.Fatalf("Attach(%q, %q, %d) failed: %v", id, principal, weight, err)
	}
	return view
}

func commitBinding(t *testing.T, index *impl.RoleBindingIndex, id, principal string, batch uint64, count int) impl.BindingBatchView {
	t.Helper()
	sealed, err := index.Commit(id, principal, batch, count)
	if err != nil {
		t.Fatalf("Commit(%q, %q, %d, %d) failed: %v", id, principal, batch, count, err)
	}
	return sealed
}

// Construction and limits.

func TestNewIndexStartsEmptyAndOpensRole(t *testing.T) {
	index := newTestIndex()
	if got := len(index.RoleIDs()); got != 0 {
		t.Fatalf("len(RoleIDs()) = %d, want 0", got)
	}
	if got := index.Spent("role-a"); got != 0 {
		t.Fatalf("Spent() = %d, want 0", got)
	}
	view := openRole(t, index, "role-a", 1, 30)
	if view.ID != "role-a" || view.Generation != 1 || view.Capacity != 30 || view.Used != 0 || view.Principals != 0 || view.Retired {
		t.Fatalf("role view = %+v, want generation 1 with a capacity of 30", view)
	}
	if got := index.Generation("role-a"); got != 1 {
		t.Fatalf("Generation() = %d, want 1", got)
	}
	if stats := index.Stats(); stats.Roles != 1 || stats.Used != 0 || stats.Sealed != 0 {
		t.Fatalf("stats = %+v, want one role with no binding batches", stats)
	}
}

func TestApplyLimitsReplacesAndRejectsInvalid(t *testing.T) {
	index := newTestIndex()
	limits := impl.BindingLimits{
		MaxRoles:             3,
		MaxPrincipalsPerRole: 2,
		MaxBindingWeight:     50,
		MaxBatchSize:         8,
		MaxOutstandingBatch:  4,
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
	cases := []impl.BindingLimits{
		{MaxRoles: 0, MaxPrincipalsPerRole: 2, MaxBindingWeight: 50, MaxBatchSize: 8, MaxOutstandingBatch: 4, MaxTombstones: 2},
		{MaxRoles: 3, MaxPrincipalsPerRole: 0, MaxBindingWeight: 50, MaxBatchSize: 8, MaxOutstandingBatch: 4, MaxTombstones: 2},
		{MaxRoles: 3, MaxPrincipalsPerRole: 2, MaxBindingWeight: 0, MaxBatchSize: 8, MaxOutstandingBatch: 4, MaxTombstones: 2},
		{MaxRoles: 3, MaxPrincipalsPerRole: 2, MaxBindingWeight: 50, MaxBatchSize: 0, MaxOutstandingBatch: 4, MaxTombstones: 2},
		{MaxRoles: 3, MaxPrincipalsPerRole: 2, MaxBindingWeight: 50, MaxBatchSize: 8, MaxOutstandingBatch: 0, MaxTombstones: 2},
		{MaxRoles: 3, MaxPrincipalsPerRole: 2, MaxBindingWeight: 50, MaxBatchSize: 8, MaxOutstandingBatch: 4, MaxTombstones: 0},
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

func TestAttachRegistersPrincipalWeight(t *testing.T) {
	index := newTestIndex()
	openRole(t, index, "role-a", 1, 60)
	view := attachPrincipal(t, index, "role-a", "alice", 3)
	if view.Role != "role-a" || view.Principal != "alice" || view.Weight != 3 || view.Count != 0 || view.Generation != 1 {
		t.Fatalf("binding = %+v, want alice with weight 3 and no merged count", view)
	}
	if stored, ok := index.Principal("role-a", "alice"); !ok || stored.Weight != 3 {
		t.Fatalf("Principal() = %+v/%v, want the attached principal", stored, ok)
	}
	if got := index.PrincipalWeight("role-a", "alice"); got != 3 {
		t.Fatalf("PrincipalWeight() = %d, want 3", got)
	}
	if principals := index.Principals("role-a"); len(principals) != 1 || principals[0] != "alice" {
		t.Fatalf("Principals() = %+v, want [alice]", principals)
	}
	if stats := index.Stats(); stats.Principals != 1 {
		t.Fatalf("stats = %+v, want one principal", stats)
	}
}

func TestCommitMergesPrincipalBinding(t *testing.T) {
	index := newTestIndex()
	openRole(t, index, "role-a", 1, 100)
	attachPrincipal(t, index, "role-a", "alice", 3)
	sealed := commitBinding(t, index, "role-a", "alice", 7, 5)
	if sealed.Role != "role-a" || sealed.Principal != "alice" || sealed.Batch != 7 || sealed.Count != 5 || sealed.Cost != 15 || sealed.Generation != 1 {
		t.Fatalf("binding batch = %+v, want five alice bindings costing 15", sealed)
	}
	if got := index.Spent("role-a"); got != 15 {
		t.Fatalf("Spent() = %d, want 15", got)
	}
	if merged, ok := index.Principal("role-a", "alice"); !ok || merged.Count != 5 || merged.Weight != 3 {
		t.Fatalf("Principal() = %+v/%v, want five merged alice bindings", merged, ok)
	}
	if got := index.Outstanding("role-a"); got != 1 {
		t.Fatalf("Outstanding() = %d, want 1", got)
	}
	if stored, ok := index.Binding("role-a", 7); !ok || stored.Cost != 15 {
		t.Fatalf("Binding() = %+v/%v, want the sealed binding batch", stored, ok)
	}
	if bindings := index.Bindings("role-a"); len(bindings) != 1 || bindings[0].Batch != 7 {
		t.Fatalf("Bindings() = %+v, want batch 7", bindings)
	}
	if stats := index.Stats(); stats.Sealed != 1 || stats.Used != 15 {
		t.Fatalf("stats = %+v, want one sealed batch holding 15", stats)
	}
}

func TestCommitSecondBatchAccumulatesPrincipal(t *testing.T) {
	index := newTestIndex()
	openRole(t, index, "role-a", 1, 100)
	attachPrincipal(t, index, "role-a", "alice", 2)
	commitBinding(t, index, "role-a", "alice", 1, 3)
	second := commitBinding(t, index, "role-a", "alice", 2, 4)
	if second.Cost != 8 {
		t.Fatalf("second batch cost = %d, want 8", second.Cost)
	}
	if got := index.Spent("role-a"); got != 14 {
		t.Fatalf("Spent() = %d, want 14", got)
	}
	if merged, ok := index.Principal("role-a", "alice"); !ok || merged.Count != 7 {
		t.Fatalf("Principal() = %+v/%v, want seven merged bindings", merged, ok)
	}
	if bindings := index.Bindings("role-a"); len(bindings) != 2 {
		t.Fatalf("Bindings() = %+v, want two sealed batches", bindings)
	}
	if got := index.Remaining("role-a"); got != 86 {
		t.Fatalf("Remaining() = %d, want 86", got)
	}
}

func TestRollbackRestoresBindingWeight(t *testing.T) {
	index := newTestIndex()
	openRole(t, index, "role-a", 1, 100)
	attachPrincipal(t, index, "role-a", "alice", 2)
	commitBinding(t, index, "role-a", "alice", 4, 6)
	if err := index.Rollback("role-a", 4); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if _, ok := index.Binding("role-a", 4); ok {
		t.Fatalf("Binding() still reports the rolled back batch")
	}
	if got := index.Spent("role-a"); got != 0 {
		t.Fatalf("Spent() = %d, want 0", got)
	}
	if merged, ok := index.Principal("role-a", "alice"); !ok || merged.Count != 0 {
		t.Fatalf("Principal() = %+v/%v, want alice with an empty merged count", merged, ok)
	}
	if got := index.Outstanding("role-a"); got != 0 {
		t.Fatalf("Outstanding() = %d, want 0", got)
	}
	if stats := index.Stats(); stats.RolledBack != 1 || stats.Sealed != 1 {
		t.Fatalf("stats = %+v, want one rollback after one seal", stats)
	}
}

func TestOpenNextGenerationRebuildsIndex(t *testing.T) {
	index := newTestIndex()
	openRole(t, index, "role-a", 1, 50)
	attachPrincipal(t, index, "role-a", "alice", 1)
	commitBinding(t, index, "role-a", "alice", 1, 5)
	commitBinding(t, index, "role-a", "alice", 2, 5)
	if got := index.Spent("role-a"); got != 10 {
		t.Fatalf("Spent() = %d, want 10", got)
	}
	next := openRole(t, index, "role-a", 2, 80)
	if next.Generation != 2 || next.Capacity != 80 || next.Used != 0 || next.Principals != 1 {
		t.Fatalf("role view = %+v, want generation 2 with a capacity of 80 and one principal", next)
	}
	if got := index.Spent("role-a"); got != 0 {
		t.Fatalf("Spent() after the rebuild = %d, want 0", got)
	}
	if got := index.Outstanding("role-a"); got != 0 {
		t.Fatalf("Outstanding() after the rebuild = %d, want 0", got)
	}
	if _, ok := index.Binding("role-a", 1); ok {
		t.Fatalf("Binding() still reports a batch of the old generation")
	}
	if merged, ok := index.Principal("role-a", "alice"); !ok || merged.Count != 0 || merged.Generation != 2 {
		t.Fatalf("Principal() = %+v/%v, want alice carried into generation 2 with an empty count", merged, ok)
	}
	commitBinding(t, index, "role-a", "alice", 3, 4)
	if got := index.Spent("role-a"); got != 4 {
		t.Fatalf("Spent() after the new batch = %d, want 4", got)
	}
}

func TestRetireWritesTombstoneAndPrune(t *testing.T) {
	index := newTestIndex()
	openRole(t, index, "role-a", 1, 20)
	attachPrincipal(t, index, "role-a", "alice", 1)
	commitBinding(t, index, "role-a", "alice", 1, 2)
	if err := index.Retire("role-a"); !errors.Is(err, impl.ErrRoleBusy) {
		t.Fatalf("retire with sealed batches error = %v, want ErrRoleBusy", err)
	}
	if err := index.Rollback("role-a", 1); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if err := index.Retire("role-a"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if !index.Retired("role-a") {
		t.Fatalf("Retired() = false, want true")
	}
	if view, ok := index.Role("role-a"); !ok || !view.Retired {
		t.Fatalf("Role() = %+v/%v, want a retired role", view, ok)
	}
	tombstone, ok := index.Tombstone("role-a")
	if !ok || tombstone.ID != "role-a" || tombstone.Generation != 1 || tombstone.Principals != 1 || tombstone.Used != 0 || tombstone.Batches != 1 {
		t.Fatalf("Tombstone() = %+v/%v, want a clean tombstone of generation 1 with one sealed batch", tombstone, ok)
	}
	if got := len(index.Tombstones()); got != 1 {
		t.Fatalf("len(Tombstones()) = %d, want 1", got)
	}
	if _, err := index.Commit("role-a", "alice", 2, 1); !errors.Is(err, impl.ErrRoleRetired) {
		t.Fatalf("commit after retire error = %v, want ErrRoleRetired", err)
	}
	for _, id := range []string{"role-b", "role-c"} {
		openRole(t, index, id, 1, 20)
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
	if _, ok := index.Tombstone("role-a"); ok {
		t.Fatalf("Tombstone() still reports the pruned role")
	}
	if got := index.PruneTombstones(0); got != 2 {
		t.Fatalf("PruneTombstones(0) = %d, want 2", got)
	}
	if got := len(index.Tombstones()); got != 0 {
		t.Fatalf("len(Tombstones()) = %d, want 0", got)
	}
}

// Rejections.

func TestOpenRejectsDuplicateAndStaleGeneration(t *testing.T) {
	index := newTestIndex()
	openRole(t, index, "role-a", 1, 50)
	if _, err := index.Open("role-a", 1, 50); !errors.Is(err, impl.ErrRoleExists) {
		t.Fatalf("duplicate generation error = %v, want ErrRoleExists", err)
	}
	if _, err := index.Open("role-a", 0, 50); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero generation error = %v, want ErrInvalidArgument", err)
	}
	next := openRole(t, index, "role-a", 2, 60)
	if next.Generation != 2 {
		t.Fatalf("next generation = %d, want 2", next.Generation)
	}
	if _, err := index.Open("role-a", 1, 50); !errors.Is(err, impl.ErrStaleGeneration) {
		t.Fatalf("stale generation error = %v, want ErrStaleGeneration", err)
	}
}

func TestAttachRejectsDuplicateAndZeroWeight(t *testing.T) {
	index := newTestIndex()
	openRole(t, index, "role-a", 1, 60)
	attachPrincipal(t, index, "role-a", "alice", 2)
	if _, err := index.Attach("role-a", "alice", 2); !errors.Is(err, impl.ErrPrincipalExists) {
		t.Fatalf("duplicate principal error = %v, want ErrPrincipalExists", err)
	}
	if _, err := index.Attach("role-a", "bob", 0); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero weight error = %v, want ErrInvalidArgument", err)
	}
	if _, err := index.Attach("role-missing", "alice", 1); !errors.Is(err, impl.ErrRoleNotFound) {
		t.Fatalf("unknown role error = %v, want ErrRoleNotFound", err)
	}
	if principals := index.Principals("role-a"); len(principals) != 1 {
		t.Fatalf("Principals() = %+v, want one principal", principals)
	}
}

func TestCommitRejectsDuplicateAndExhausted(t *testing.T) {
	index := newTestIndex()
	openRole(t, index, "role-a", 1, 10)
	attachPrincipal(t, index, "role-a", "alice", 2)
	commitBinding(t, index, "role-a", "alice", 1, 5)
	if _, err := index.Commit("role-a", "alice", 1, 5); !errors.Is(err, impl.ErrBatchExists) {
		t.Fatalf("duplicate batch error = %v, want ErrBatchExists", err)
	}
	if _, err := index.Commit("role-a", "alice", 2, 1); !errors.Is(err, impl.ErrWeightExhausted) {
		t.Fatalf("exhausted weight error = %v, want ErrWeightExhausted", err)
	}
	if got := index.Spent("role-a"); got != 10 {
		t.Fatalf("Spent() after rejections = %d, want 10", got)
	}
	if got := index.Outstanding("role-a"); got != 1 {
		t.Fatalf("Outstanding() after rejections = %d, want 1", got)
	}
	if stats := index.Stats(); stats.Sealed != 1 || stats.Rejected == 0 {
		t.Fatalf("stats = %+v, want one seal and recorded rejections", stats)
	}
}

// Quotas.

func TestRoleQuotaRejectsExtraRole(t *testing.T) {
	limits := testBindingLimits()
	limits.MaxRoles = 2
	index := impl.NewRoleBindingIndex(limits)
	openRole(t, index, "role-a", 1, 20)
	openRole(t, index, "role-b", 1, 20)
	if _, err := index.Open("role-c", 1, 20); !errors.Is(err, impl.ErrRoleCap) {
		t.Fatalf("role over capacity error = %v, want ErrRoleCap", err)
	}
	if got := len(index.RoleIDs()); got != 2 {
		t.Fatalf("len(RoleIDs()) = %d, want 2", got)
	}
}

func TestPrincipalAndBatchQuotaRejectsExtra(t *testing.T) {
	limits := testBindingLimits()
	limits.MaxPrincipalsPerRole = 2
	limits.MaxOutstandingBatch = 2
	index := impl.NewRoleBindingIndex(limits)
	openRole(t, index, "role-a", 1, 100)
	attachPrincipal(t, index, "role-a", "alice", 1)
	attachPrincipal(t, index, "role-a", "bob", 1)
	if _, err := index.Attach("role-a", "carol", 1); !errors.Is(err, impl.ErrPrincipalCap) {
		t.Fatalf("principal over capacity error = %v, want ErrPrincipalCap", err)
	}
	commitBinding(t, index, "role-a", "alice", 1, 1)
	commitBinding(t, index, "role-a", "bob", 2, 1)
	if _, err := index.Commit("role-a", "alice", 3, 1); !errors.Is(err, impl.ErrBatchCap) {
		t.Fatalf("batch over capacity error = %v, want ErrBatchCap", err)
	}
	if got := index.Outstanding("role-a"); got != 2 {
		t.Fatalf("Outstanding() = %d, want 2", got)
	}
}

// Export and load.

func TestExportLoadRoundTripRestoresIndex(t *testing.T) {
	index := newTestIndex()
	openRole(t, index, "role-a", 1, 60)
	attachPrincipal(t, index, "role-a", "alice", 2)
	commitBinding(t, index, "role-a", "alice", 5, 4)
	openRole(t, index, "role-b", 1, 30)
	attachPrincipal(t, index, "role-b", "bob", 1)
	commitBinding(t, index, "role-b", "bob", 6, 3)
	if err := index.Rollback("role-b", 6); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if err := index.Retire("role-b"); err != nil {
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
	restored := impl.NewRoleBindingIndex(testBindingLimits())
	if err := restored.LoadLedger(snapshot); err != nil {
		t.Fatalf("LoadLedger failed: %v", err)
	}
	if got := restored.Limits(); got != testBindingLimits() {
		t.Fatalf("restored Limits() = %+v, want %+v", got, testBindingLimits())
	}
	if got := restored.Generation("role-a"); got != 1 {
		t.Fatalf("restored Generation() = %d, want 1", got)
	}
	if got := restored.Spent("role-a"); got != 8 {
		t.Fatalf("restored Spent() = %d, want 8", got)
	}
	if merged, ok := restored.Principal("role-a", "alice"); !ok || merged.Count != 4 || merged.Weight != 2 {
		t.Fatalf("restored Principal() = %+v/%v, want four alice bindings at weight 2", merged, ok)
	}
	if batch, ok := restored.Binding("role-a", 5); !ok || batch.Cost != 8 {
		t.Fatalf("restored Binding() = %+v/%v, want the eight-point binding batch", batch, ok)
	}
	if tombstones := restored.Tombstones(); len(tombstones) != 1 || tombstones[0] != "role-b" {
		t.Fatalf("restored Tombstones() = %+v, want [role-b]", tombstones)
	}
	if stats := restored.Stats(); stats.Used != 8 || stats.Tombstones != 1 {
		t.Fatalf("restored stats = %+v, want eight used and one tombstone", stats)
	}
	commitBinding(t, restored, "role-a", "alice", 7, 2)
	if got := restored.Spent("role-a"); got != 12 {
		t.Fatalf("Spent() after restore and commit = %d, want 12", got)
	}
	if merged, _ := restored.Principal("role-a", "alice"); merged.Count != 6 {
		t.Fatalf("merged count after restore and commit = %d, want 6", merged.Count)
	}
}

func TestLoadLedgerRejectsMalformedAndKeepsState(t *testing.T) {
	index := newTestIndex()
	openRole(t, index, "role-a", 1, 40)
	attachPrincipal(t, index, "role-a", "alice", 1)
	commitBinding(t, index, "role-a", "alice", 1, 2)
	if err := index.LoadLedger(impl.RoleSnapshot{}); !errors.Is(err, impl.ErrBadSnapshot) {
		t.Fatalf("empty snapshot error = %v, want ErrBadSnapshot", err)
	}
	if got := index.Spent("role-a"); got != 2 {
		t.Fatalf("Spent() after rejected load = %d, want 2", got)
	}
	if _, ok := index.Binding("role-a", 1); !ok {
		t.Fatalf("Binding() missing after rejected load")
	}
	if got := len(index.RoleIDs()); got != 1 {
		t.Fatalf("len(RoleIDs()) after rejected load = %d, want 1", got)
	}
}

// Concurrency.

func TestConcurrentCommitDifferentBatches(t *testing.T) {
	index := newTestIndex()
	openRole(t, index, "role-a", 1, 1000)
	attachPrincipal(t, index, "role-a", "alice", 1)
	const workers = 8
	var wg sync.WaitGroup
	errs := make([]error, workers)
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func(i int) {
			defer wg.Done()
			_, errs[i] = index.Commit("role-a", "alice", uint64(i+1), 1)
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("binding batch %d failed: %v", i, err)
		}
	}
	if got := index.Spent("role-a"); got != workers {
		t.Fatalf("Spent() = %d, want %d", got, workers)
	}
	if merged, ok := index.Principal("role-a", "alice"); !ok || merged.Count != workers {
		t.Fatalf("Principal() = %+v/%v, want %d merged bindings", merged, ok, workers)
	}
	if got := index.Outstanding("role-a"); got != workers {
		t.Fatalf("Outstanding() = %d, want %d", got, workers)
	}
	if stats := index.Stats(); stats.Sealed != workers {
		t.Fatalf("stats = %+v, want %d seals", stats, workers)
	}
	for i := 0; i < workers; i++ {
		if _, ok := index.Binding("role-a", uint64(i+1)); !ok {
			t.Fatalf("binding batch %d missing from the index", i+1)
		}
	}
}

func TestConcurrentAttachDifferentPrincipals(t *testing.T) {
	index := newTestIndex()
	openRole(t, index, "role-a", 1, 1000)
	const workers = 8
	var wg sync.WaitGroup
	errs := make([]error, workers)
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func(i int) {
			defer wg.Done()
			principal := string(rune('a' + i))
			_, errs[i] = index.Attach("role-a", principal, 1)
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("principal %d failed: %v", i, err)
		}
	}
	if got := len(index.Principals("role-a")); got != workers {
		t.Fatalf("len(Principals()) = %d, want %d", got, workers)
	}
	if stats := index.Stats(); stats.Principals != workers {
		t.Fatalf("stats = %+v, want %d principals", stats, workers)
	}
}
