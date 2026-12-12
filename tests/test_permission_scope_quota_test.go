package task

import (
	"errors"
	"testing"

	impl "gsb/batch70-go-security-permission-scope-quota"
)

func testScopeLimits() impl.ScopeLimits {
	return impl.ScopeLimits{
		MaxScopes:              8,
		MaxPermissionsPerScope: 4,
		MaxQuotaPerScope:       1000,
		MaxBatchSize:           64,
		MaxOutstandingBatch:    16,
		MaxTombstones:          8,
	}
}

func newTestLedger() *impl.PermissionScopeLedger {
	return impl.NewPermissionScopeLedger(testScopeLimits())
}

func openScope(t *testing.T, ledger *impl.PermissionScopeLedger, id string, generation uint64, quota int) impl.ScopeView {
	t.Helper()
	view, err := ledger.Open(id, generation, quota)
	if err != nil {
		t.Fatalf("Open(%q, %d, %d) failed: %v", id, generation, quota, err)
	}
	return view
}

func attachPermission(t *testing.T, ledger *impl.PermissionScopeLedger, id, permission string, weight int) impl.PermissionView {
	t.Helper()
	view, err := ledger.Attach(id, permission, weight)
	if err != nil {
		t.Fatalf("Attach(%q, %q, %d) failed: %v", id, permission, weight, err)
	}
	return view
}

func commitGrant(t *testing.T, ledger *impl.PermissionScopeLedger, id, permission string, batch uint64, count int) impl.GrantView {
	t.Helper()
	sealed, err := ledger.Commit(id, permission, batch, count)
	if err != nil {
		t.Fatalf("Commit(%q, %q, %d, %d) failed: %v", id, permission, batch, count, err)
	}
	return sealed
}

// Construction and limits.

func TestNewLedgerStartsEmptyAndOpensScope(t *testing.T) {
	ledger := newTestLedger()
	if got := len(ledger.ScopeIDs()); got != 0 {
		t.Fatalf("len(ScopeIDs()) = %d, want 0", got)
	}
	if got := ledger.Spent("scope-a"); got != 0 {
		t.Fatalf("Spent() = %d, want 0", got)
	}
	view := openScope(t, ledger, "scope-a", 1, 40)
	if view.ID != "scope-a" || view.Generation != 1 || view.Capacity != 40 || view.Used != 0 || view.Permissions != 0 || view.Retired {
		t.Fatalf("scope view = %+v, want generation 1 with a quota of 40", view)
	}
	if stats := ledger.Stats(); stats.Scopes != 1 || stats.Used != 0 || stats.Sealed != 0 {
		t.Fatalf("stats = %+v, want one scope with no grant batches", stats)
	}
}

func TestApplyLimitsReplacesAndRejectsInvalid(t *testing.T) {
	ledger := newTestLedger()
	limits := impl.ScopeLimits{
		MaxScopes:              3,
		MaxPermissionsPerScope: 2,
		MaxQuotaPerScope:       50,
		MaxBatchSize:           8,
		MaxOutstandingBatch:    4,
		MaxTombstones:          2,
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
	cases := []impl.ScopeLimits{
		{MaxScopes: 0, MaxPermissionsPerScope: 2, MaxQuotaPerScope: 50, MaxBatchSize: 8, MaxOutstandingBatch: 4, MaxTombstones: 2},
		{MaxScopes: 3, MaxPermissionsPerScope: 0, MaxQuotaPerScope: 50, MaxBatchSize: 8, MaxOutstandingBatch: 4, MaxTombstones: 2},
		{MaxScopes: 3, MaxPermissionsPerScope: 2, MaxQuotaPerScope: 0, MaxBatchSize: 8, MaxOutstandingBatch: 4, MaxTombstones: 2},
		{MaxScopes: 3, MaxPermissionsPerScope: 2, MaxQuotaPerScope: 50, MaxBatchSize: 0, MaxOutstandingBatch: 4, MaxTombstones: 2},
		{MaxScopes: 3, MaxPermissionsPerScope: 2, MaxQuotaPerScope: 50, MaxBatchSize: 8, MaxOutstandingBatch: 0, MaxTombstones: 2},
		{MaxScopes: 3, MaxPermissionsPerScope: 2, MaxQuotaPerScope: 50, MaxBatchSize: 8, MaxOutstandingBatch: 4, MaxTombstones: 0},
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

// Main lifecycle.

func TestAttachRegistersPermissionWeight(t *testing.T) {
	ledger := newTestLedger()
	openScope(t, ledger, "scope-a", 1, 60)
	view := attachPermission(t, ledger, "scope-a", "read", 3)
	if view.Scope != "scope-a" || view.Permission != "read" || view.Weight != 3 || view.Generation != 1 {
		t.Fatalf("permission = %+v, want read with weight 3", view)
	}
	if stored, ok := ledger.Permission("scope-a", "read"); !ok || stored.Weight != 3 {
		t.Fatalf("Permission() = %+v/%v, want the attached permission", stored, ok)
	}
	if permissions := ledger.Permissions("scope-a"); len(permissions) != 1 || permissions[0].Permission != "read" {
		t.Fatalf("Permissions() = %+v, want one read permission", permissions)
	}
	if stats := ledger.Stats(); stats.Permissions != 1 {
		t.Fatalf("stats = %+v, want one permission", stats)
	}
}

func TestCommitGrantsAndConsumesQuota(t *testing.T) {
	ledger := newTestLedger()
	openScope(t, ledger, "scope-a", 1, 100)
	attachPermission(t, ledger, "scope-a", "read", 3)
	sealed := commitGrant(t, ledger, "scope-a", "read", 7, 5)
	if sealed.Scope != "scope-a" || sealed.Permission != "read" || sealed.Batch != 7 || sealed.Count != 5 || sealed.Cost != 15 || sealed.Generation != 1 {
		t.Fatalf("grant batch = %+v, want five read grants costing 15", sealed)
	}
	if got := ledger.Spent("scope-a"); got != 15 {
		t.Fatalf("Spent() = %d, want 15", got)
	}
	if got := ledger.Outstanding("scope-a"); got != 1 {
		t.Fatalf("Outstanding() = %d, want 1", got)
	}
	if stored, ok := ledger.Grant("scope-a", 7); !ok || stored.Cost != 15 {
		t.Fatalf("Grant() = %+v/%v, want the sealed grant batch", stored, ok)
	}
	if grants := ledger.Grants("scope-a"); len(grants) != 1 || grants[0].Batch != 7 {
		t.Fatalf("Grants() = %+v, want batch 7", grants)
	}
	if stats := ledger.Stats(); stats.Sealed != 1 || stats.Used != 15 {
		t.Fatalf("stats = %+v, want one sealed batch holding 15", stats)
	}
}
