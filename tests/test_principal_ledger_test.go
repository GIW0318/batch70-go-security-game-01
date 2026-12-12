package task

import (
	"errors"
	"sync"
	"testing"

	impl "gsb/batch70-go-security-principal-ledger"
)

func testPrincipalLimits() impl.PrincipalLimits {
	return impl.PrincipalLimits{
		MaxPrincipals:             6,
		MaxAttributesPerPrincipal: 5,
		MaxCapacityPerPrincipal:   1000,
		MaxBatchSize:              16,
		MaxOutstandingBatch:       4,
		MaxTombstones:             6,
	}
}

func newTestLedger() *impl.PrincipalLedger {
	return impl.NewPrincipalLedger(testPrincipalLimits())
}

func openPrincipal(t *testing.T, ledger *impl.PrincipalLedger, principal string, generation uint64, capacity int) impl.PrincipalView {
	t.Helper()
	view, err := ledger.Open(principal, generation, capacity)
	if err != nil {
		t.Fatalf("Open(%q, %d, %d) failed: %v", principal, generation, capacity, err)
	}
	return view
}

func attachAttribute(t *testing.T, ledger *impl.PrincipalLedger, principal, attribute string, weight int) impl.AttributeView {
	t.Helper()
	view, err := ledger.Attach(principal, attribute, weight)
	if err != nil {
		t.Fatalf("Attach(%q, %q, %d) failed: %v", principal, attribute, weight, err)
	}
	return view
}

func commitGrant(t *testing.T, ledger *impl.PrincipalLedger, principal, attribute string, batch uint64, count int) impl.GrantView {
	t.Helper()
	grant, err := ledger.Commit(principal, attribute, batch, count)
	if err != nil {
		t.Fatalf("Commit(%q, %q, %d, %d) failed: %v", principal, attribute, batch, count, err)
	}
	return grant
}

// Construction and limits.

func TestNewLedgerStartsEmptyAndOpensPrincipal(t *testing.T) {
	ledger := newTestLedger()
	if got := ledger.Limits(); got != testPrincipalLimits() {
		t.Fatalf("Limits() = %+v, want %+v", got, testPrincipalLimits())
	}
	if got := len(ledger.PrincipalIDs()); got != 0 {
		t.Fatalf("len(PrincipalIDs()) = %d, want 0", got)
	}
	view := openPrincipal(t, ledger, "principal-1001", 1, 400)
	if view.ID != "principal-1001" || view.Generation != 1 || view.Capacity != 400 || view.Used != 0 || view.Attributes != 0 || view.Retired {
		t.Fatalf("principal view = %+v, want generation 1 with a capacity of 400", view)
	}
	if stored, ok := ledger.Principal("principal-1001"); !ok || stored.Capacity != 400 || stored.Generation != 1 {
		t.Fatalf("Principal() = %+v/%v, want the registered principal", stored, ok)
	}
	if got := ledger.Generation("principal-1001"); got != 1 {
		t.Fatalf("Generation() = %d, want 1", got)
	}
	if got := ledger.Outstanding("principal-1001"); got != 0 {
		t.Fatalf("Outstanding() = %d, want 0", got)
	}
	if stats := ledger.Stats(); stats.Principals != 1 || stats.Attributes != 0 || stats.Used != 0 {
		t.Fatalf("stats = %+v, want one principal without attributes", stats)
	}
}

func TestApplyLimitsReplacesAndRejectsInvalid(t *testing.T) {
	ledger := newTestLedger()
	limits := impl.PrincipalLimits{
		MaxPrincipals:             2,
		MaxAttributesPerPrincipal: 2,
		MaxCapacityPerPrincipal:   60,
		MaxBatchSize:              4,
		MaxOutstandingBatch:       2,
		MaxTombstones:             2,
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
	cases := []impl.PrincipalLimits{
		{MaxPrincipals: 0, MaxAttributesPerPrincipal: 2, MaxCapacityPerPrincipal: 60, MaxBatchSize: 4, MaxOutstandingBatch: 2, MaxTombstones: 2},
		{MaxPrincipals: 2, MaxAttributesPerPrincipal: 0, MaxCapacityPerPrincipal: 60, MaxBatchSize: 4, MaxOutstandingBatch: 2, MaxTombstones: 2},
		{MaxPrincipals: 2, MaxAttributesPerPrincipal: 2, MaxCapacityPerPrincipal: 0, MaxBatchSize: 4, MaxOutstandingBatch: 2, MaxTombstones: 2},
		{MaxPrincipals: 2, MaxAttributesPerPrincipal: 2, MaxCapacityPerPrincipal: 60, MaxBatchSize: 0, MaxOutstandingBatch: 2, MaxTombstones: 2},
		{MaxPrincipals: 2, MaxAttributesPerPrincipal: 2, MaxCapacityPerPrincipal: 60, MaxBatchSize: 4, MaxOutstandingBatch: 0, MaxTombstones: 2},
		{MaxPrincipals: 2, MaxAttributesPerPrincipal: 2, MaxCapacityPerPrincipal: 60, MaxBatchSize: 4, MaxOutstandingBatch: 2, MaxTombstones: 0},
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

func TestOpenRegistersPrincipalCapacity(t *testing.T) {
	ledger := newTestLedger()
	view := openPrincipal(t, ledger, "principal-2001", 2, 520)
	if view.ID != "principal-2001" || view.Generation != 2 || view.Capacity != 520 || view.Used != 0 || view.Attributes != 0 || view.Retired {
		t.Fatalf("principal view = %+v, want generation 2 with a capacity of 520", view)
	}
	if ids := ledger.PrincipalIDs(); len(ids) != 1 || ids[0] != "principal-2001" {
		t.Fatalf("PrincipalIDs() = %+v, want [principal-2001]", ids)
	}
	if stats := ledger.Stats(); stats.Principals != 1 || stats.Attributes != 0 {
		t.Fatalf("stats = %+v, want one principal without attributes", stats)
	}
}

func TestAttachRegistersAttributeWeight(t *testing.T) {
	ledger := newTestLedger()
	openPrincipal(t, ledger, "principal-1001", 1, 400)
	view := attachAttribute(t, ledger, "principal-1001", "role:reader", 3)
	if view.Principal != "principal-1001" || view.Attribute != "role:reader" || view.Weight != 3 || view.Generation != 1 {
		t.Fatalf("attribute = %+v, want role:reader with weight 3", view)
	}
	if stored, ok := ledger.Attribute("principal-1001", "role:reader"); !ok || stored.Weight != 3 {
		t.Fatalf("Attribute() = %+v/%v, want the attached attribute", stored, ok)
	}
	if attributes := ledger.Attributes("principal-1001"); len(attributes) != 1 || attributes[0].Attribute != "role:reader" {
		t.Fatalf("Attributes() = %+v, want one role:reader attribute", attributes)
	}
	if view, ok := ledger.Principal("principal-1001"); !ok || view.Attributes != 1 || view.Used != 0 {
		t.Fatalf("Principal() = %+v/%v, want one attribute and no quota used", view, ok)
	}
	if stats := ledger.Stats(); stats.Attributes != 1 || stats.Used != 0 {
		t.Fatalf("stats = %+v, want one attribute and no quota used", stats)
	}
}

func TestCommitSealsGrantAndConsumesQuota(t *testing.T) {
	ledger := newTestLedger()
	openPrincipal(t, ledger, "principal-1001", 1, 400)
	attachAttribute(t, ledger, "principal-1001", "role:reader", 3)
	grant := commitGrant(t, ledger, "principal-1001", "role:reader", 7, 5)
	if grant.Principal != "principal-1001" || grant.Attribute != "role:reader" || grant.Batch != 7 || grant.Count != 5 || grant.Cost != 15 || grant.Generation != 1 {
		t.Fatalf("grant = %+v, want five role:reader grants costing 15", grant)
	}
	if view, ok := ledger.Principal("principal-1001"); !ok || view.Used != 15 || view.Attributes != 1 {
		t.Fatalf("Principal() = %+v/%v, want fifteen points used", view, ok)
	}
	if got := ledger.Outstanding("principal-1001"); got != 1 {
		t.Fatalf("Outstanding() = %d, want 1", got)
	}
	commitGrant(t, ledger, "principal-1001", "role:reader", 8, 2)
	if view, ok := ledger.Principal("principal-1001"); !ok || view.Used != 21 {
		t.Fatalf("Principal() after the second grant = %+v/%v, want twenty-one points used", view, ok)
	}
	if stats := ledger.Stats(); stats.Sealed != 2 || stats.Used != 21 {
		t.Fatalf("stats = %+v, want two seals holding twenty-one points", stats)
	}
}

func TestRollbackReturnsQuota(t *testing.T) {
	ledger := newTestLedger()
	openPrincipal(t, ledger, "principal-1001", 1, 400)
	attachAttribute(t, ledger, "principal-1001", "role:reader", 2)
	commitGrant(t, ledger, "principal-1001", "role:reader", 5, 6)
	if view, ok := ledger.Principal("principal-1001"); !ok || view.Used != 12 {
		t.Fatalf("Principal() = %+v/%v, want twelve points used", view, ok)
	}
	if err := ledger.Rollback("principal-1001", 5); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if view, ok := ledger.Principal("principal-1001"); !ok || view.Used != 0 {
		t.Fatalf("Principal() after rollback = %+v/%v, want no quota used", view, ok)
	}
	if got := ledger.Outstanding("principal-1001"); got != 0 {
		t.Fatalf("Outstanding() after rollback = %d, want 0", got)
	}
	if err := ledger.Rollback("principal-1001", 5); !errors.Is(err, impl.ErrBatchNotFound) {
		t.Fatalf("second rollback error = %v, want ErrBatchNotFound", err)
	}
	if stats := ledger.Stats(); stats.RolledBack != 1 || stats.Sealed != 1 {
		t.Fatalf("stats = %+v, want one rollback after one seal", stats)
	}
}

// Rejections.

func TestOpenRejectsDuplicateAndStaleGeneration(t *testing.T) {
	ledger := newTestLedger()
	openPrincipal(t, ledger, "principal-1001", 1, 100)
	if _, err := ledger.Open("principal-1001", 1, 100); !errors.Is(err, impl.ErrPrincipalExists) {
		t.Fatalf("duplicate generation error = %v, want ErrPrincipalExists", err)
	}
	if _, err := ledger.Open("principal-1001", 0, 100); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero generation error = %v, want ErrInvalidArgument", err)
	}
	next := openPrincipal(t, ledger, "principal-1001", 2, 120)
	if next.Generation != 2 || next.Capacity != 120 {
		t.Fatalf("next generation = %+v, want generation 2 with a capacity of 120", next)
	}
	if _, err := ledger.Open("principal-1001", 1, 100); !errors.Is(err, impl.ErrStaleGeneration) {
		t.Fatalf("stale generation error = %v, want ErrStaleGeneration", err)
	}
}

func TestAttachRejectsDuplicateAndInvalidAttribute(t *testing.T) {
	ledger := newTestLedger()
	openPrincipal(t, ledger, "principal-1001", 1, 400)
	attachAttribute(t, ledger, "principal-1001", "role:reader", 2)
	if _, err := ledger.Attach("principal-1001", "role:reader", 3); !errors.Is(err, impl.ErrAttributeExists) {
		t.Fatalf("duplicate attribute error = %v, want ErrAttributeExists", err)
	}
	if _, err := ledger.Attach("principal-1001", "role:writer", 0); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero weight error = %v, want ErrInvalidArgument", err)
	}
	if _, err := ledger.Attach("principal-1001", "", 1); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("empty attribute error = %v, want ErrInvalidArgument", err)
	}
	if _, err := ledger.Attach("principal-missing", "role:writer", 1); !errors.Is(err, impl.ErrPrincipalNotFound) {
		t.Fatalf("unknown principal error = %v, want ErrPrincipalNotFound", err)
	}
	if got := len(ledger.Attributes("principal-1001")); got != 1 {
		t.Fatalf("len(Attributes()) after rejections = %d, want 1", got)
	}
}

func TestCommitRejectsDuplicateBatchAndOverQuota(t *testing.T) {
	ledger := newTestLedger()
	openPrincipal(t, ledger, "principal-1001", 1, 100)
	attachAttribute(t, ledger, "principal-1001", "role:reader", 3)
	if _, err := ledger.Commit("principal-1001", "role:reader", 1, 40); !errors.Is(err, impl.ErrQuotaExhausted) {
		t.Fatalf("over quota error = %v, want ErrQuotaExhausted", err)
	}
	if _, err := ledger.Commit("principal-1001", "role:writer", 1, 1); !errors.Is(err, impl.ErrAttributeNotFound) {
		t.Fatalf("unknown attribute error = %v, want ErrAttributeNotFound", err)
	}
	commitGrant(t, ledger, "principal-1001", "role:reader", 1, 10)
	if _, err := ledger.Commit("principal-1001", "role:reader", 1, 2); !errors.Is(err, impl.ErrBatchExists) {
		t.Fatalf("duplicate batch error = %v, want ErrBatchExists", err)
	}
	if _, err := ledger.Commit("principal-1001", "role:reader", 2, 2); !errors.Is(err, impl.ErrAttributeCommitted) {
		t.Fatalf("sealed attribute error = %v, want ErrAttributeCommitted", err)
	}
	if _, err := ledger.Commit("principal-1001", "role:reader", 3, 20); !errors.Is(err, impl.ErrBatchTooLarge) {
		t.Fatalf("oversized batch error = %v, want ErrBatchTooLarge", err)
	}
	if view, ok := ledger.Principal("principal-1001"); !ok || view.Used != 30 {
		t.Fatalf("Principal() after rejections = %+v/%v, want thirty points used", view, ok)
	}
	if stats := ledger.Stats(); stats.Sealed != 1 || stats.Rejected == 0 {
		t.Fatalf("stats = %+v, want one seal and recorded rejections", stats)
	}
}

func TestRollbackRejectsUnknownPrincipalAndBatch(t *testing.T) {
	ledger := newTestLedger()
	openPrincipal(t, ledger, "principal-1001", 1, 100)
	attachAttribute(t, ledger, "principal-1001", "role:reader", 1)
	if err := ledger.Rollback("principal-missing", 1); !errors.Is(err, impl.ErrPrincipalNotFound) {
		t.Fatalf("unknown principal rollback error = %v, want ErrPrincipalNotFound", err)
	}
	if err := ledger.Rollback("principal-1001", 1); !errors.Is(err, impl.ErrBatchNotFound) {
		t.Fatalf("unknown batch rollback error = %v, want ErrBatchNotFound", err)
	}
	if view, ok := ledger.Principal("principal-1001"); !ok || view.Used != 0 {
		t.Fatalf("Principal() after rejected rollbacks = %+v/%v, want no quota used", view, ok)
	}
}

// Quotas.

func TestPrincipalQuotaRejectsExtraPrincipal(t *testing.T) {
	limits := testPrincipalLimits()
	limits.MaxPrincipals = 2
	ledger := impl.NewPrincipalLedger(limits)
	openPrincipal(t, ledger, "principal-a", 1, 50)
	openPrincipal(t, ledger, "principal-b", 1, 50)
	if _, err := ledger.Open("principal-c", 1, 50); !errors.Is(err, impl.ErrPrincipalCap) {
		t.Fatalf("principal over capacity error = %v, want ErrPrincipalCap", err)
	}
	if err := ledger.Retire("principal-a"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	openPrincipal(t, ledger, "principal-c", 1, 50)
	if got := len(ledger.PrincipalIDs()); got != 2 {
		t.Fatalf("len(PrincipalIDs()) = %d, want 2 active principals", got)
	}
}

func TestAttributeAndBatchQuotaRejectsExtra(t *testing.T) {
	limits := testPrincipalLimits()
	limits.MaxAttributesPerPrincipal = 2
	limits.MaxOutstandingBatch = 1
	limits.MaxCapacityPerPrincipal = 1000
	ledger := impl.NewPrincipalLedger(limits)
	openPrincipal(t, ledger, "principal-1001", 1, 400)
	attachAttribute(t, ledger, "principal-1001", "role:reader", 1)
	attachAttribute(t, ledger, "principal-1001", "role:writer", 1)
	if _, err := ledger.Attach("principal-1001", "role:admin", 1); !errors.Is(err, impl.ErrAttributeCap) {
		t.Fatalf("attribute over capacity error = %v, want ErrAttributeCap", err)
	}
	commitGrant(t, ledger, "principal-1001", "role:reader", 1, 5)
	if _, err := ledger.Commit("principal-1001", "role:writer", 2, 1); !errors.Is(err, impl.ErrBatchCap) {
		t.Fatalf("batch over capacity error = %v, want ErrBatchCap", err)
	}
	if got := ledger.Outstanding("principal-1001"); got != 1 {
		t.Fatalf("Outstanding() = %d, want 1", got)
	}
}

// Generation, tombstone and concurrency.

func TestOpenNextGenerationClearsGrants(t *testing.T) {
	ledger := newTestLedger()
	openPrincipal(t, ledger, "principal-1001", 1, 200)
	attachAttribute(t, ledger, "principal-1001", "role:reader", 4)
	commitGrant(t, ledger, "principal-1001", "role:reader", 1, 5)
	next := openPrincipal(t, ledger, "principal-1001", 2, 120)
	if next.Generation != 2 || next.Capacity != 120 || next.Used != 0 || next.Attributes != 1 {
		t.Fatalf("principal view = %+v, want a clean generation 2 keeping one attribute", next)
	}
	if got := ledger.Outstanding("principal-1001"); got != 0 {
		t.Fatalf("Outstanding() after the switch = %d, want 0", got)
	}
	commitGrant(t, ledger, "principal-1001", "role:reader", 2, 3)
	if view, ok := ledger.Principal("principal-1001"); !ok || view.Used != 12 {
		t.Fatalf("Principal() = %+v/%v, want twelve points used", view, ok)
	}
	if stats := ledger.Stats(); stats.Attributes != 1 || stats.Used != 12 || stats.Sealed != 1 {
		t.Fatalf("stats = %+v, want one attribute and one seal", stats)
	}
}

func TestRetireWritesTombstoneAndRejectsBusy(t *testing.T) {
	ledger := newTestLedger()
	if err := ledger.Retire("principal-missing"); !errors.Is(err, impl.ErrPrincipalNotFound) {
		t.Fatalf("unknown retire error = %v, want ErrPrincipalNotFound", err)
	}
	openPrincipal(t, ledger, "principal-1001", 1, 200)
	attachAttribute(t, ledger, "principal-1001", "role:reader", 2)
	commitGrant(t, ledger, "principal-1001", "role:reader", 1, 5)
	if err := ledger.Retire("principal-1001"); !errors.Is(err, impl.ErrPrincipalBusy) {
		t.Fatalf("retire with a sealed grant error = %v, want ErrPrincipalBusy", err)
	}
	if err := ledger.Rollback("principal-1001", 1); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if err := ledger.Retire("principal-1001"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if !ledger.Retired("principal-1001") {
		t.Fatalf("Retired() = false, want true")
	}
	if view, ok := ledger.Principal("principal-1001"); !ok || !view.Retired || view.Used != 0 || view.Attributes != 0 {
		t.Fatalf("Principal() = %+v/%v, want a clean retired principal", view, ok)
	}
	tombstone, ok := ledger.Tombstone("principal-1001")
	if !ok || tombstone.ID != "principal-1001" || tombstone.Generation != 1 || tombstone.Attributes != 1 || tombstone.Used != 0 || tombstone.Batches != 1 {
		t.Fatalf("Tombstone() = %+v/%v, want one tombstone holding the purged attribute", tombstone, ok)
	}
	if _, err := ledger.Commit("principal-1001", "role:reader", 2, 1); !errors.Is(err, impl.ErrPrincipalRetired) {
		t.Fatalf("commit after retire error = %v, want ErrPrincipalRetired", err)
	}
	if _, err := ledger.Attach("principal-1001", "role:writer", 1); !errors.Is(err, impl.ErrPrincipalRetired) {
		t.Fatalf("attach after retire error = %v, want ErrPrincipalRetired", err)
	}
	for _, principal := range []string{"principal-b", "principal-c"} {
		openPrincipal(t, ledger, principal, 1, 20)
		if err := ledger.Retire(principal); err != nil {
			t.Fatalf("Retire(%q) failed: %v", principal, err)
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
	if got := ledger.PruneTombstones(0); got != 2 {
		t.Fatalf("PruneTombstones(0) = %d, want 2", got)
	}
	if _, ok := ledger.Tombstone("principal-1001"); ok {
		t.Fatalf("Tombstone() still reports the pruned principal")
	}
}

func TestRetireRejectsUnknownAndRetired(t *testing.T) {
	ledger := newTestLedger()
	if err := ledger.Retire("principal-missing"); !errors.Is(err, impl.ErrPrincipalNotFound) {
		t.Fatalf("unknown retire error = %v, want ErrPrincipalNotFound", err)
	}
	openPrincipal(t, ledger, "principal-1001", 1, 20)
	if err := ledger.Retire("principal-1001"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if err := ledger.Retire("principal-1001"); !errors.Is(err, impl.ErrPrincipalRetired) {
		t.Fatalf("repeated retire error = %v, want ErrPrincipalRetired", err)
	}
	if got := len(ledger.Tombstones()); got != 1 {
		t.Fatalf("len(Tombstones()) = %d, want 1", got)
	}
}

// Concurrency.

func TestConcurrentCommitDifferentBatches(t *testing.T) {
	limits := testPrincipalLimits()
	limits.MaxAttributesPerPrincipal = 8
	limits.MaxBatchSize = 16
	limits.MaxOutstandingBatch = 8
	limits.MaxCapacityPerPrincipal = 1000
	ledger := impl.NewPrincipalLedger(limits)
	openPrincipal(t, ledger, "principal-1001", 1, 1000)
	const workers = 8
	for i := 0; i < workers; i++ {
		attachAttribute(t, ledger, "principal-1001", attributeID(i), 1)
	}
	var wg sync.WaitGroup
	errs := make([]error, workers)
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func(i int) {
			defer wg.Done()
			_, errs[i] = ledger.Commit("principal-1001", attributeID(i), uint64(i+1), 1)
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("batch %d commit failed: %v", i+1, err)
		}
	}
	if view, ok := ledger.Principal("principal-1001"); !ok || view.Used != workers {
		t.Fatalf("Principal() = %+v/%v, want %d points used", view, ok, workers)
	}
	if got := ledger.Outstanding("principal-1001"); got != workers {
		t.Fatalf("Outstanding() = %d, want %d", got, workers)
	}
	if stats := ledger.Stats(); stats.Sealed != workers || stats.Rejected != 0 {
		t.Fatalf("stats = %+v, want %d seals", stats, workers)
	}
}

func attributeID(i int) string {
	return "scope:" + string(rune('a'+i))
}

// Export and load.

func TestExportLoadRoundTripRestoresLedger(t *testing.T) {
	ledger := newTestLedger()
	openPrincipal(t, ledger, "principal-1001", 1, 300)
	attachAttribute(t, ledger, "principal-1001", "role:reader", 2)
	commitGrant(t, ledger, "principal-1001", "role:reader", 5, 4)
	openPrincipal(t, ledger, "principal-1002", 1, 100)
	attachAttribute(t, ledger, "principal-1002", "role:auditor", 1)
	if err := ledger.Retire("principal-1002"); err != nil {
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
	restored := impl.NewPrincipalLedger(testPrincipalLimits())
	if err := restored.LoadLedger(snapshot); err != nil {
		t.Fatalf("LoadLedger failed: %v", err)
	}
	if got := restored.Limits(); got != testPrincipalLimits() {
		t.Fatalf("restored Limits() = %+v, want %+v", got, testPrincipalLimits())
	}
	if got := restored.Generation("principal-1001"); got != 1 {
		t.Fatalf("restored Generation() = %d, want 1", got)
	}
	view, ok := restored.Principal("principal-1001")
	if !ok || view.Generation != 1 || view.Capacity != 300 || view.Used != 8 || view.Attributes != 1 {
		t.Fatalf("restored Principal() = %+v/%v, want one sealed grant holding eight points", view, ok)
	}
	if attribute, ok := restored.Attribute("principal-1001", "role:reader"); !ok || attribute.Weight != 2 {
		t.Fatalf("restored Attribute() = %+v/%v, want role:reader with weight 2", attribute, ok)
	}
	if got := restored.Outstanding("principal-1001"); got != 1 {
		t.Fatalf("restored Outstanding() = %d, want 1", got)
	}
	if tombstones := restored.Tombstones(); len(tombstones) != 1 || tombstones[0] != "principal-1002" {
		t.Fatalf("restored Tombstones() = %+v, want [principal-1002]", tombstones)
	}
	if stats := restored.Stats(); stats.Principals != 1 || stats.Retired != 1 || stats.Attributes != 1 || stats.Used != 8 || stats.Sealed != 1 {
		t.Fatalf("restored stats = %+v, want one active principal and one tombstone", stats)
	}
	commitGrant(t, restored, "principal-1001", "role:reader", 7, 2)
	if view, ok := restored.Principal("principal-1001"); !ok || view.Used != 12 {
		t.Fatalf("Principal() after restore and commit = %+v/%v, want twelve points used", view, ok)
	}
}

func TestLoadLedgerRejectsMalformedAndKeepsState(t *testing.T) {
	ledger := newTestLedger()
	openPrincipal(t, ledger, "principal-1001", 1, 100)
	attachAttribute(t, ledger, "principal-1001", "role:reader", 3)
	commitGrant(t, ledger, "principal-1001", "role:reader", 1, 2)
	if err := ledger.LoadLedger(impl.PrincipalSnapshot{}); !errors.Is(err, impl.ErrBadSnapshot) {
		t.Fatalf("empty snapshot error = %v, want ErrBadSnapshot", err)
	}
	if view, ok := ledger.Principal("principal-1001"); !ok || view.Used != 6 {
		t.Fatalf("Principal() after rejected load = %+v/%v, want six points used", view, ok)
	}
	if attribute, ok := ledger.Attribute("principal-1001", "role:reader"); !ok || attribute.Weight != 3 {
		t.Fatalf("Attribute() after rejected load = %+v/%v, want role:reader with weight 3", attribute, ok)
	}
	if got := ledger.Outstanding("principal-1001"); got != 1 {
		t.Fatalf("Outstanding() after rejected load = %d, want 1", got)
	}
	if got := len(ledger.PrincipalIDs()); got != 1 {
		t.Fatalf("len(PrincipalIDs()) after rejected load = %d, want 1", got)
	}
}
