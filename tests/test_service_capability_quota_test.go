package task

import (
	"errors"
	"sync"
	"testing"

	impl "gsb/batch70-go-security-service-capability-quota"
)

func testLimits() impl.CapabilityLimits {
	return impl.CapabilityLimits{
		MaxServices:               8,
		MaxCapabilitiesPerService: 4,
		MaxBudgetPerService:       1000,
		MaxOutstandingGrant:       16,
		MaxTombstones:             8,
	}
}

func newTestLedger() *impl.ServiceCapabilityLedger {
	return impl.NewServiceCapabilityLedger(testLimits())
}

func openService(t *testing.T, ledger *impl.ServiceCapabilityLedger, service string, generation uint64, budget int) impl.ServiceView {
	t.Helper()
	view, err := ledger.Open(service, generation, budget)
	if err != nil {
		t.Fatalf("Open(%q, %d, %d) failed: %v", service, generation, budget, err)
	}
	return view
}

func attachCapability(t *testing.T, ledger *impl.ServiceCapabilityLedger, service, capability string, weight int) impl.CapabilityView {
	t.Helper()
	view, err := ledger.Attach(service, capability, weight)
	if err != nil {
		t.Fatalf("Attach(%q, %q, %d) failed: %v", service, capability, weight, err)
	}
	return view
}

func commitGrant(t *testing.T, ledger *impl.ServiceCapabilityLedger, service, capability string, grant uint64, count int) impl.GrantView {
	t.Helper()
	view, err := ledger.Commit(service, capability, grant, count)
	if err != nil {
		t.Fatalf("Commit(%q, %q, %d, %d) failed: %v", service, capability, grant, count, err)
	}
	return view
}

// Construction and limits.

func TestNewLedgerStartsEmptyAndOpensService(t *testing.T) {
	ledger := newTestLedger()
	if got := len(ledger.ServiceIDs()); got != 0 {
		t.Fatalf("len(ServiceIDs()) = %d, want 0", got)
	}
	if got := ledger.Limits(); got != testLimits() {
		t.Fatalf("Limits() = %+v, want %+v", got, testLimits())
	}
	view := openService(t, ledger, "svc-firewall", 1, 300)
	if view.ID != "svc-firewall" || view.Generation != 1 || view.Budget != 300 || view.Granted != 0 || view.Capabilities != 0 || view.Outstanding != 0 || view.Retired {
		t.Fatalf("service view = %+v, want generation 1 with a budget of 300", view)
	}
	if got := ledger.Remaining("svc-firewall"); got != 300 {
		t.Fatalf("Remaining() = %d, want 300", got)
	}
	if stats := ledger.Stats(); stats.Services != 1 || stats.Capabilities != 0 || stats.Granted != 0 {
		t.Fatalf("stats = %+v, want one service without capabilities", stats)
	}
}

func TestApplyLimitsReplacesAndRejectsInvalid(t *testing.T) {
	ledger := newTestLedger()
	limits := impl.CapabilityLimits{
		MaxServices:               3,
		MaxCapabilitiesPerService: 2,
		MaxBudgetPerService:       500,
		MaxOutstandingGrant:       4,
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
	cases := []impl.CapabilityLimits{
		{MaxServices: 0, MaxCapabilitiesPerService: 2, MaxBudgetPerService: 500, MaxOutstandingGrant: 4, MaxTombstones: 2},
		{MaxServices: 3, MaxCapabilitiesPerService: 0, MaxBudgetPerService: 500, MaxOutstandingGrant: 4, MaxTombstones: 2},
		{MaxServices: 3, MaxCapabilitiesPerService: 2, MaxBudgetPerService: 0, MaxOutstandingGrant: 4, MaxTombstones: 2},
		{MaxServices: 3, MaxCapabilitiesPerService: 2, MaxBudgetPerService: 500, MaxOutstandingGrant: 0, MaxTombstones: 2},
		{MaxServices: 3, MaxCapabilitiesPerService: 2, MaxBudgetPerService: 500, MaxOutstandingGrant: 4, MaxTombstones: 0},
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

func TestOpenRegistersServiceBudget(t *testing.T) {
	ledger := newTestLedger()
	view := openService(t, ledger, "svc-firewall", 2, 240)
	if view.ID != "svc-firewall" || view.Generation != 2 || view.Budget != 240 || view.Granted != 0 || view.Capabilities != 0 || view.Outstanding != 0 || view.Retired {
		t.Fatalf("service view = %+v, want generation 2 with a budget of 240", view)
	}
	if stored, ok := ledger.Service("svc-firewall"); !ok || stored.Budget != 240 || stored.Generation != 2 {
		t.Fatalf("Service() = %+v/%v, want the registered service", stored, ok)
	}
	if got := ledger.Generation("svc-firewall"); got != 2 {
		t.Fatalf("Generation() = %d, want 2", got)
	}
	if ids := ledger.ServiceIDs(); len(ids) != 1 || ids[0] != "svc-firewall" {
		t.Fatalf("ServiceIDs() = %+v, want [svc-firewall]", ids)
	}
	if stats := ledger.Stats(); stats.Services != 1 || stats.Capabilities != 0 {
		t.Fatalf("stats = %+v, want one service without capabilities", stats)
	}
}

func TestAttachRegistersCapabilityWeight(t *testing.T) {
	ledger := newTestLedger()
	openService(t, ledger, "svc-firewall", 1, 300)
	capability := attachCapability(t, ledger, "svc-firewall", "net:raw", 40)
	if capability.Service != "svc-firewall" || capability.Capability != "net:raw" || capability.Weight != 40 || capability.Generation != 1 {
		t.Fatalf("capability = %+v, want net:raw with weight 40", capability)
	}
	if stored, ok := ledger.Capability("svc-firewall", "net:raw"); !ok || stored.Weight != 40 {
		t.Fatalf("Capability() = %+v/%v, want the attached capability", stored, ok)
	}
	if capabilities := ledger.Capabilities("svc-firewall"); len(capabilities) != 1 || capabilities[0].Capability != "net:raw" {
		t.Fatalf("Capabilities() = %+v, want one capability", capabilities)
	}
	if got := ledger.Remaining("svc-firewall"); got != 300 {
		t.Fatalf("Remaining() = %d, want 300 before any grant", got)
	}
	if stats := ledger.Stats(); stats.Capabilities != 1 || stats.Granted != 0 {
		t.Fatalf("stats = %+v, want one capability without grants", stats)
	}
}

func TestCommitGrantsAndConsumesBudget(t *testing.T) {
	ledger := newTestLedger()
	openService(t, ledger, "svc-firewall", 1, 300)
	attachCapability(t, ledger, "svc-firewall", "net:raw", 20)
	grant := commitGrant(t, ledger, "svc-firewall", "net:raw", 7, 5)
	if grant.Service != "svc-firewall" || grant.Grant != 7 || grant.Capability != "net:raw" || grant.Count != 5 || grant.Cost != 100 || grant.Generation != 1 {
		t.Fatalf("grant = %+v, want five raw grants costing 100", grant)
	}
	if got := ledger.Granted("svc-firewall"); got != 100 {
		t.Fatalf("Granted() = %d, want 100", got)
	}
	if got := ledger.Remaining("svc-firewall"); got != 200 {
		t.Fatalf("Remaining() = %d, want 200", got)
	}
	if got := ledger.Outstanding("svc-firewall"); got != 1 {
		t.Fatalf("Outstanding() = %d, want 1", got)
	}
	if stored, ok := ledger.Grant("svc-firewall", 7); !ok || stored.Cost != 100 {
		t.Fatalf("Grant() = %+v/%v, want the committed grant", stored, ok)
	}
	if grants := ledger.Grants("svc-firewall"); len(grants) != 1 || grants[0].Grant != 7 {
		t.Fatalf("Grants() = %+v, want grant 7", grants)
	}
	if stats := ledger.Stats(); stats.Committed != 1 || stats.Granted != 100 {
		t.Fatalf("stats = %+v, want one grant holding 100", stats)
	}
}

func TestRollbackRevokesGrantAndReturnsBudget(t *testing.T) {
	ledger := newTestLedger()
	openService(t, ledger, "svc-firewall", 1, 300)
	attachCapability(t, ledger, "svc-firewall", "net:raw", 30)
	commitGrant(t, ledger, "svc-firewall", "net:raw", 4, 3)
	if err := ledger.Rollback("svc-firewall", 4); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if _, ok := ledger.Grant("svc-firewall", 4); ok {
		t.Fatalf("Grant() still reports the revoked grant")
	}
	if got := ledger.Granted("svc-firewall"); got != 0 {
		t.Fatalf("Granted() = %d, want 0", got)
	}
	if got := ledger.Remaining("svc-firewall"); got != 300 {
		t.Fatalf("Remaining() = %d, want 300", got)
	}
	if got := ledger.Outstanding("svc-firewall"); got != 0 {
		t.Fatalf("Outstanding() = %d, want 0", got)
	}
	if stats := ledger.Stats(); stats.RolledBack != 1 || stats.Committed != 1 || stats.Granted != 0 {
		t.Fatalf("stats = %+v, want one rollback after one commit", stats)
	}
}

// Rejections.

func TestOpenRejectsStaleAndDuplicateGeneration(t *testing.T) {
	ledger := newTestLedger()
	openService(t, ledger, "svc-firewall", 1, 100)
	if _, err := ledger.Open("svc-firewall", 1, 100); !errors.Is(err, impl.ErrServiceExists) {
		t.Fatalf("duplicate generation error = %v, want ErrServiceExists", err)
	}
	if _, err := ledger.Open("svc-firewall", 0, 100); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero generation error = %v, want ErrInvalidArgument", err)
	}
	next := openService(t, ledger, "svc-firewall", 2, 120)
	if next.Generation != 2 || next.Budget != 120 {
		t.Fatalf("next generation = %+v, want generation 2 with a budget of 120", next)
	}
	if _, err := ledger.Open("svc-firewall", 1, 100); !errors.Is(err, impl.ErrStaleGeneration) {
		t.Fatalf("stale generation error = %v, want ErrStaleGeneration", err)
	}
}

func TestAttachRejectsDuplicateAndZeroWeight(t *testing.T) {
	ledger := newTestLedger()
	openService(t, ledger, "svc-firewall", 1, 300)
	attachCapability(t, ledger, "svc-firewall", "net:raw", 40)
	if _, err := ledger.Attach("svc-firewall", "net:raw", 10); !errors.Is(err, impl.ErrCapabilityExists) {
		t.Fatalf("duplicate capability error = %v, want ErrCapabilityExists", err)
	}
	if _, err := ledger.Attach("svc-firewall", "net:admin", 0); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero weight error = %v, want ErrInvalidArgument", err)
	}
	if _, err := ledger.Attach("svc-firewall", "", 10); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("empty capability error = %v, want ErrInvalidArgument", err)
	}
	if _, err := ledger.Attach("svc-missing", "net:admin", 10); !errors.Is(err, impl.ErrServiceNotFound) {
		t.Fatalf("unknown service error = %v, want ErrServiceNotFound", err)
	}
	if got := len(ledger.Capabilities("svc-firewall")); got != 1 {
		t.Fatalf("len(Capabilities()) after rejections = %d, want 1", got)
	}
}

func TestCommitRejectsDuplicateGrantAndExhausted(t *testing.T) {
	ledger := newTestLedger()
	openService(t, ledger, "svc-firewall", 1, 300)
	attachCapability(t, ledger, "svc-firewall", "net:raw", 50)
	commitGrant(t, ledger, "svc-firewall", "net:raw", 1, 5)
	if _, err := ledger.Commit("svc-firewall", "net:raw", 1, 1); !errors.Is(err, impl.ErrGrantExists) {
		t.Fatalf("duplicate grant error = %v, want ErrGrantExists", err)
	}
	if _, err := ledger.Commit("svc-firewall", "net:admin", 3, 1); !errors.Is(err, impl.ErrCapabilityNotFound) {
		t.Fatalf("unknown capability error = %v, want ErrCapabilityNotFound", err)
	}
	if _, err := ledger.Commit("svc-firewall", "net:raw", 2, 2); !errors.Is(err, impl.ErrBudgetExhausted) {
		t.Fatalf("exhausted budget error = %v, want ErrBudgetExhausted", err)
	}
	if _, err := ledger.Commit("svc-missing", "net:raw", 3, 1); !errors.Is(err, impl.ErrServiceNotFound) {
		t.Fatalf("unknown service error = %v, want ErrServiceNotFound", err)
	}
	if err := ledger.Rollback("svc-firewall", 9); !errors.Is(err, impl.ErrGrantNotFound) {
		t.Fatalf("unknown grant rollback error = %v, want ErrGrantNotFound", err)
	}
	if got := ledger.Granted("svc-firewall"); got != 250 {
		t.Fatalf("Granted() after rejections = %d, want 250", got)
	}
	if got := ledger.Outstanding("svc-firewall"); got != 1 {
		t.Fatalf("Outstanding() after rejections = %d, want 1", got)
	}
	if stats := ledger.Stats(); stats.Committed != 1 || stats.Rejected == 0 {
		t.Fatalf("stats = %+v, want one grant and recorded rejections", stats)
	}
}

// Quotas.

func TestServiceQuotaRejectsExtraService(t *testing.T) {
	limits := testLimits()
	limits.MaxServices = 2
	ledger := impl.NewServiceCapabilityLedger(limits)
	openService(t, ledger, "svc-a", 1, 50)
	openService(t, ledger, "svc-b", 1, 50)
	if _, err := ledger.Open("svc-c", 1, 50); !errors.Is(err, impl.ErrServiceCap) {
		t.Fatalf("service over capacity error = %v, want ErrServiceCap", err)
	}
	if err := ledger.Retire("svc-a"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	openService(t, ledger, "svc-c", 1, 50)
	if got := len(ledger.ServiceIDs()); got != 2 {
		t.Fatalf("len(ServiceIDs()) = %d, want 2 active services", got)
	}
}

func TestCapabilityAndGrantQuotaRejectExtra(t *testing.T) {
	capabilityLimits := testLimits()
	capabilityLimits.MaxCapabilitiesPerService = 2
	capabilityLedger := impl.NewServiceCapabilityLedger(capabilityLimits)
	openService(t, capabilityLedger, "svc-a", 1, 100)
	attachCapability(t, capabilityLedger, "svc-a", "net:raw", 1)
	attachCapability(t, capabilityLedger, "svc-a", "net:admin", 1)
	if _, err := capabilityLedger.Attach("svc-a", "sys:module", 1); !errors.Is(err, impl.ErrCapabilityCap) {
		t.Fatalf("capability over capacity error = %v, want ErrCapabilityCap", err)
	}

	grantLimits := testLimits()
	grantLimits.MaxOutstandingGrant = 1
	grantLedger := impl.NewServiceCapabilityLedger(grantLimits)
	openService(t, grantLedger, "svc-a", 1, 100)
	attachCapability(t, grantLedger, "svc-a", "net:raw", 1)
	commitGrant(t, grantLedger, "svc-a", "net:raw", 1, 1)
	if _, err := grantLedger.Commit("svc-a", "net:raw", 2, 1); !errors.Is(err, impl.ErrGrantCap) {
		t.Fatalf("grant over capacity error = %v, want ErrGrantCap", err)
	}
}

// Concurrency.

func TestConcurrentCommitDifferentGrants(t *testing.T) {
	limits := testLimits()
	limits.MaxOutstandingGrant = 8
	limits.MaxBudgetPerService = 2000
	ledger := impl.NewServiceCapabilityLedger(limits)
	openService(t, ledger, "svc-firewall", 1, 2000)
	attachCapability(t, ledger, "svc-firewall", "net:raw", 1)
	const workers = 8
	var wg sync.WaitGroup
	errs := make([]error, workers)
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func(i int) {
			defer wg.Done()
			_, errs[i] = ledger.Commit("svc-firewall", "net:raw", uint64(i+1), 1)
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("grant %d commit failed: %v", i+1, err)
		}
	}
	if got := ledger.Granted("svc-firewall"); got != workers {
		t.Fatalf("Granted() = %d, want %d", got, workers)
	}
	if got := ledger.Outstanding("svc-firewall"); got != workers {
		t.Fatalf("Outstanding() = %d, want %d", got, workers)
	}
	for i := 0; i < workers; i++ {
		if grant, ok := ledger.Grant("svc-firewall", uint64(i+1)); !ok || grant.Count != 1 {
			t.Fatalf("grant %d = %+v/%v, want the committed grant", i+1, grant, ok)
		}
	}
	if stats := ledger.Stats(); stats.Committed != workers || stats.Rejected != 0 {
		t.Fatalf("stats = %+v, want %d committed grants", stats, workers)
	}
}
