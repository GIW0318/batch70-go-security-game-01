package task

import (
	"errors"
	"sync"
	"testing"

	impl "gsb/batch70-go-security-permission-scope-quota"
)

// Quota lifecycle, rejections, export and concurrency.

func TestRollbackReturnsQuota(t *testing.T) {
	ledger := newTestLedger()
	openScope(t, ledger, "scope-a", 1, 100)
	attachPermission(t, ledger, "scope-a", "read", 2)
	commitGrant(t, ledger, "scope-a", "read", 4, 6)
	if err := ledger.Rollback("scope-a", 4); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if _, ok := ledger.Grant("scope-a", 4); ok {
		t.Fatalf("Grant() still reports the rolled back batch")
	}
	if got := ledger.Spent("scope-a"); got != 0 {
		t.Fatalf("Spent() = %d, want 0", got)
	}
	if got := ledger.Outstanding("scope-a"); got != 0 {
		t.Fatalf("Outstanding() = %d, want 0", got)
	}
	if view, ok := ledger.Scope("scope-a"); !ok || view.Used != 0 {
		t.Fatalf("Scope() = %+v/%v, want an unused scope", view, ok)
	}
	if stats := ledger.Stats(); stats.RolledBack != 1 || stats.Sealed != 1 {
		t.Fatalf("stats = %+v, want one rollback after one seal", stats)
	}
}

func TestOpenNextGenerationClearsOutstanding(t *testing.T) {
	ledger := newTestLedger()
	openScope(t, ledger, "scope-a", 1, 50)
	attachPermission(t, ledger, "scope-a", "read", 1)
	commitGrant(t, ledger, "scope-a", "read", 1, 5)
	commitGrant(t, ledger, "scope-a", "read", 2, 5)
	if got := ledger.Spent("scope-a"); got != 10 {
		t.Fatalf("Spent() = %d, want 10", got)
	}
	next := openScope(t, ledger, "scope-a", 2, 80)
	if next.Generation != 2 || next.Capacity != 80 || next.Used != 0 || next.Permissions != 1 {
		t.Fatalf("scope view = %+v, want generation 2 with a quota of 80 and one permission", next)
	}
	if got := ledger.Spent("scope-a"); got != 0 {
		t.Fatalf("Spent() after the switch = %d, want 0", got)
	}
	if got := ledger.Outstanding("scope-a"); got != 0 {
		t.Fatalf("Outstanding() after the switch = %d, want 0", got)
	}
	if _, ok := ledger.Grant("scope-a", 1); ok {
		t.Fatalf("Grant() still reports a batch of the old generation")
	}
	if permissions := ledger.Permissions("scope-a"); len(permissions) != 1 {
		t.Fatalf("Permissions() = %+v, want the permission to survive the switch", permissions)
	}
	commitGrant(t, ledger, "scope-a", "read", 3, 4)
	if view, _ := ledger.Scope("scope-a"); view.Used != 4 {
		t.Fatalf("Used() after the new batch = %d, want 4", view.Used)
	}
}

func TestRetireWritesTombstoneAndRejects(t *testing.T) {
	ledger := newTestLedger()
	if err := ledger.Retire("scope-missing"); !errors.Is(err, impl.ErrScopeNotFound) {
		t.Fatalf("unknown retire error = %v, want ErrScopeNotFound", err)
	}
	openScope(t, ledger, "scope-a", 1, 20)
	attachPermission(t, ledger, "scope-a", "read", 1)
	commitGrant(t, ledger, "scope-a", "read", 1, 2)
	if err := ledger.Retire("scope-a"); !errors.Is(err, impl.ErrScopeBusy) {
		t.Fatalf("retire with sealed batches error = %v, want ErrScopeBusy", err)
	}
	if err := ledger.Rollback("scope-a", 1); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if err := ledger.Retire("scope-a"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if view, ok := ledger.Scope("scope-a"); !ok || !view.Retired {
		t.Fatalf("Scope() = %+v/%v, want a retired scope", view, ok)
	}
	tombstone, ok := ledger.Tombstone("scope-a")
	if !ok || tombstone.ID != "scope-a" || tombstone.Generation != 1 || tombstone.Grants != 1 || tombstone.Used != 0 {
		t.Fatalf("Tombstone() = %+v/%v, want a clean tombstone of generation 1 with one sealed grant", tombstone, ok)
	}
	if _, err := ledger.Commit("scope-a", "read", 2, 1); !errors.Is(err, impl.ErrScopeRetired) {
		t.Fatalf("commit after retire error = %v, want ErrScopeRetired", err)
	}
	if err := ledger.Retire("scope-a"); !errors.Is(err, impl.ErrScopeRetired) {
		t.Fatalf("repeated retire error = %v, want ErrScopeRetired", err)
	}
}

func TestExportLoadRoundTripRestoresLedger(t *testing.T) {
	ledger := newTestLedger()
	openScope(t, ledger, "scope-a", 1, 60)
	attachPermission(t, ledger, "scope-a", "read", 2)
	commitGrant(t, ledger, "scope-a", "read", 5, 4)
	openScope(t, ledger, "scope-b", 1, 30)
	attachPermission(t, ledger, "scope-b", "write", 1)
	commitGrant(t, ledger, "scope-b", "write", 6, 3)
	if err := ledger.Rollback("scope-b", 6); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if err := ledger.Retire("scope-b"); err != nil {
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
	restored := impl.NewPermissionScopeLedger(testScopeLimits())
	if err := restored.LoadLedger(snapshot); err != nil {
		t.Fatalf("LoadLedger failed: %v", err)
	}
	if got := restored.Limits(); got != testScopeLimits() {
		t.Fatalf("restored Limits() = %+v, want %+v", got, testScopeLimits())
	}
	if view, ok := restored.Scope("scope-a"); !ok || view.Generation != 1 || view.Used != 8 {
		t.Fatalf("restored Scope() = %+v/%v, want generation 1 with eight used", view, ok)
	}
	if grant, ok := restored.Grant("scope-a", 5); !ok || grant.Cost != 8 {
		t.Fatalf("restored Grant() = %+v/%v, want the eight-point grant batch", grant, ok)
	}
	if tombstone, ok := restored.Tombstone("scope-b"); !ok || tombstone.Used != 0 || tombstone.Grants != 1 {
		t.Fatalf("restored Tombstone() = %+v/%v, want the scope-b tombstone", tombstone, ok)
	}
	if stats := restored.Stats(); stats.Used != 8 || stats.Tombstones != 1 {
		t.Fatalf("restored stats = %+v, want eight used and one tombstone", stats)
	}
	commitGrant(t, restored, "scope-a", "read", 7, 2)
	if got := restored.Spent("scope-a"); got != 12 {
		t.Fatalf("Spent() after restore and commit = %d, want 12", got)
	}
}

func TestLoadLedgerRejectsMalformedAndKeepsState(t *testing.T) {
	ledger := newTestLedger()
	openScope(t, ledger, "scope-a", 1, 40)
	attachPermission(t, ledger, "scope-a", "read", 1)
	commitGrant(t, ledger, "scope-a", "read", 1, 2)
	if err := ledger.LoadLedger(impl.ScopeSnapshot{}); !errors.Is(err, impl.ErrBadSnapshot) {
		t.Fatalf("empty snapshot error = %v, want ErrBadSnapshot", err)
	}
	if got := ledger.Spent("scope-a"); got != 2 {
		t.Fatalf("Spent() after rejected load = %d, want 2", got)
	}
	if _, ok := ledger.Grant("scope-a", 1); !ok {
		t.Fatalf("Grant() missing after rejected load")
	}
	if got := len(ledger.ScopeIDs()); got != 1 {
		t.Fatalf("len(ScopeIDs()) after rejected load = %d, want 1", got)
	}
}

func TestOpenRejectsDuplicateAndStaleGeneration(t *testing.T) {
	ledger := newTestLedger()
	openScope(t, ledger, "scope-a", 1, 50)
	if _, err := ledger.Open("scope-a", 1, 50); !errors.Is(err, impl.ErrScopeExists) {
		t.Fatalf("duplicate generation error = %v, want ErrScopeExists", err)
	}
	if _, err := ledger.Open("scope-a", 0, 50); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero generation error = %v, want ErrInvalidArgument", err)
	}
	next := openScope(t, ledger, "scope-a", 2, 60)
	if next.Generation != 2 {
		t.Fatalf("next generation = %d, want 2", next.Generation)
	}
	if _, err := ledger.Open("scope-a", 1, 50); !errors.Is(err, impl.ErrStaleGeneration) {
		t.Fatalf("stale generation error = %v, want ErrStaleGeneration", err)
	}
}

func TestAttachRejectsDuplicateAndZeroWeight(t *testing.T) {
	ledger := newTestLedger()
	openScope(t, ledger, "scope-a", 1, 60)
	attachPermission(t, ledger, "scope-a", "read", 2)
	if _, err := ledger.Attach("scope-a", "read", 2); !errors.Is(err, impl.ErrPermissionExists) {
		t.Fatalf("duplicate permission error = %v, want ErrPermissionExists", err)
	}
	if _, err := ledger.Attach("scope-a", "write", 0); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero weight error = %v, want ErrInvalidArgument", err)
	}
	if _, err := ledger.Attach("scope-missing", "read", 1); !errors.Is(err, impl.ErrScopeNotFound) {
		t.Fatalf("unknown scope error = %v, want ErrScopeNotFound", err)
	}
	if permissions := ledger.Permissions("scope-a"); len(permissions) != 1 {
		t.Fatalf("Permissions() = %+v, want one permission", permissions)
	}
}

func TestCommitRejectsDuplicateAndOverQuota(t *testing.T) {
	ledger := newTestLedger()
	openScope(t, ledger, "scope-a", 1, 10)
	attachPermission(t, ledger, "scope-a", "read", 2)
	commitGrant(t, ledger, "scope-a", "read", 1, 5)
	if _, err := ledger.Commit("scope-a", "read", 1, 5); !errors.Is(err, impl.ErrGrantExists) {
		t.Fatalf("duplicate grant error = %v, want ErrGrantExists", err)
	}
	if _, err := ledger.Commit("scope-a", "read", 2, 1); !errors.Is(err, impl.ErrQuotaExhausted) {
		t.Fatalf("over quota error = %v, want ErrQuotaExhausted", err)
	}
	if _, err := ledger.Commit("scope-a", "write", 3, 1); !errors.Is(err, impl.ErrPermissionNotFound) {
		t.Fatalf("unknown permission error = %v, want ErrPermissionNotFound", err)
	}
	if got := ledger.Spent("scope-a"); got != 10 {
		t.Fatalf("Spent() after rejections = %d, want 10", got)
	}
	if got := ledger.Outstanding("scope-a"); got != 1 {
		t.Fatalf("Outstanding() after rejections = %d, want 1", got)
	}
	if stats := ledger.Stats(); stats.Sealed != 1 || stats.Rejected == 0 {
		t.Fatalf("stats = %+v, want one seal and recorded rejections", stats)
	}
}

func TestScopeQuotaRejectsExtraScope(t *testing.T) {
	limits := testScopeLimits()
	limits.MaxScopes = 2
	ledger := impl.NewPermissionScopeLedger(limits)
	openScope(t, ledger, "scope-a", 1, 20)
	openScope(t, ledger, "scope-b", 1, 20)
	if _, err := ledger.Open("scope-c", 1, 20); !errors.Is(err, impl.ErrScopeCap) {
		t.Fatalf("scope over capacity error = %v, want ErrScopeCap", err)
	}
	if got := len(ledger.ScopeIDs()); got != 2 {
		t.Fatalf("len(ScopeIDs()) = %d, want 2", got)
	}
}

func TestPermissionAndBatchQuotaRejectsExtra(t *testing.T) {
	limits := testScopeLimits()
	limits.MaxPermissionsPerScope = 2
	limits.MaxOutstandingBatch = 2
	ledger := impl.NewPermissionScopeLedger(limits)
	openScope(t, ledger, "scope-a", 1, 100)
	attachPermission(t, ledger, "scope-a", "read", 1)
	attachPermission(t, ledger, "scope-a", "write", 1)
	if _, err := ledger.Attach("scope-a", "admin", 1); !errors.Is(err, impl.ErrPermissionCap) {
		t.Fatalf("permission over capacity error = %v, want ErrPermissionCap", err)
	}
	commitGrant(t, ledger, "scope-a", "read", 1, 1)
	commitGrant(t, ledger, "scope-a", "write", 2, 1)
	if _, err := ledger.Commit("scope-a", "read", 3, 1); !errors.Is(err, impl.ErrBatchCap) {
		t.Fatalf("batch over capacity error = %v, want ErrBatchCap", err)
	}
	if got := ledger.Outstanding("scope-a"); got != 2 {
		t.Fatalf("Outstanding() = %d, want 2", got)
	}
}

func TestRetireReleasesQuotaAndTombstoneCap(t *testing.T) {
	limits := testScopeLimits()
	limits.MaxScopes = 2
	limits.MaxTombstones = 1
	ledger := impl.NewPermissionScopeLedger(limits)
	openScope(t, ledger, "scope-a", 1, 20)
	openScope(t, ledger, "scope-b", 1, 20)
	if err := ledger.Retire("scope-a"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if got := len(ledger.ScopeIDs()); got != 1 {
		t.Fatalf("len(ScopeIDs()) after retire = %d, want 1", got)
	}
	openScope(t, ledger, "scope-c", 1, 20)
	if err := ledger.Retire("scope-b"); !errors.Is(err, impl.ErrTombstoneCap) {
		t.Fatalf("tombstone over capacity error = %v, want ErrTombstoneCap", err)
	}
	if view, _ := ledger.Scope("scope-b"); view.Retired {
		t.Fatalf("Scope() reports a retired scope after a rejected retire")
	}
	if _, ok := ledger.Tombstone("scope-b"); ok {
		t.Fatalf("Tombstone() reports the rejected retire")
	}
	if stats := ledger.Stats(); stats.Tombstones != 1 {
		t.Fatalf("stats = %+v, want one tombstone", stats)
	}
}

// Concurrency.

func TestConcurrentCommitDifferentBatches(t *testing.T) {
	ledger := newTestLedger()
	openScope(t, ledger, "scope-a", 1, 1000)
	attachPermission(t, ledger, "scope-a", "read", 1)
	const workers = 8
	var wg sync.WaitGroup
	errs := make([]error, workers)
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func(i int) {
			defer wg.Done()
			_, errs[i] = ledger.Commit("scope-a", "read", uint64(i+1), 1)
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("grant batch %d failed: %v", i, err)
		}
	}
	if got := ledger.Spent("scope-a"); got != workers {
		t.Fatalf("Spent() = %d, want %d", got, workers)
	}
	if got := ledger.Outstanding("scope-a"); got != workers {
		t.Fatalf("Outstanding() = %d, want %d", got, workers)
	}
	if stats := ledger.Stats(); stats.Sealed != workers {
		t.Fatalf("stats = %+v, want %d seals", stats, workers)
	}
	for i := 0; i < workers; i++ {
		if _, ok := ledger.Grant("scope-a", uint64(i+1)); !ok {
			t.Fatalf("grant batch %d missing from the ledger", i+1)
		}
	}
}
