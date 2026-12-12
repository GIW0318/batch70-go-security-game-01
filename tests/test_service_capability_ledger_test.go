package task

import (
	"errors"
	"testing"

	impl "gsb/batch70-go-security-service-capability-quota"
)

// Generation, retirement and export.

func TestOpenNextGenerationClearsGrants(t *testing.T) {
	ledger := newTestLedger()
	openService(t, ledger, "svc-a", 1, 300)
	attachCapability(t, ledger, "svc-a", "net:raw", 10)
	commitGrant(t, ledger, "svc-a", "net:raw", 1, 5)
	next := openService(t, ledger, "svc-a", 2, 220)
	if next.Generation != 2 || next.Budget != 220 || next.Granted != 0 || next.Capabilities != 0 || next.Outstanding != 0 {
		t.Fatalf("service view = %+v, want a clean generation 2 with a budget of 220", next)
	}
	if _, ok := ledger.Capability("svc-a", "net:raw"); ok {
		t.Fatalf("Capability() still reports a capability of the old generation")
	}
	if _, ok := ledger.Grant("svc-a", 1); ok {
		t.Fatalf("Grant() still reports a grant of the old generation")
	}
	if got := ledger.Generation("svc-a"); got != 2 {
		t.Fatalf("Generation() after the switch = %d, want 2", got)
	}
	attachCapability(t, ledger, "svc-a", "net:admin", 20)
	commitGrant(t, ledger, "svc-a", "net:admin", 2, 4)
	if got := ledger.Remaining("svc-a"); got != 140 {
		t.Fatalf("Remaining() = %d, want 140", got)
	}
}

func TestRetireWritesTombstoneAndPrune(t *testing.T) {
	ledger := newTestLedger()
	if err := ledger.Retire("svc-missing"); !errors.Is(err, impl.ErrServiceNotFound) {
		t.Fatalf("unknown retire error = %v, want ErrServiceNotFound", err)
	}
	openService(t, ledger, "svc-a", 1, 200)
	attachCapability(t, ledger, "svc-a", "net:raw", 20)
	commitGrant(t, ledger, "svc-a", "net:raw", 1, 2)
	if err := ledger.Retire("svc-a"); !errors.Is(err, impl.ErrServiceBusy) {
		t.Fatalf("retire with an outstanding grant error = %v, want ErrServiceBusy", err)
	}
	if err := ledger.Rollback("svc-a", 1); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if err := ledger.Retire("svc-a"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if !ledger.Retired("svc-a") {
		t.Fatalf("Retired() = false, want true")
	}
	if view, ok := ledger.Service("svc-a"); !ok || !view.Retired || view.Granted != 0 || view.Capabilities != 0 || view.Outstanding != 0 {
		t.Fatalf("Service() = %+v/%v, want a clean retired service", view, ok)
	}
	tombstone, ok := ledger.Tombstone("svc-a")
	if !ok || tombstone.Service != "svc-a" || tombstone.Generation != 1 || tombstone.Capabilities != 1 || tombstone.Committed != 40 || tombstone.Grants != 1 {
		t.Fatalf("Tombstone() = %+v/%v, want one tombstone holding the revoked grant", tombstone, ok)
	}
	if _, err := ledger.Commit("svc-a", "net:raw", 2, 1); !errors.Is(err, impl.ErrServiceRetired) {
		t.Fatalf("commit after retire error = %v, want ErrServiceRetired", err)
	}
	if _, err := ledger.Attach("svc-a", "net:admin", 10); !errors.Is(err, impl.ErrServiceRetired) {
		t.Fatalf("attach after retire error = %v, want ErrServiceRetired", err)
	}
	if err := ledger.Retire("svc-a"); !errors.Is(err, impl.ErrServiceRetired) {
		t.Fatalf("repeated retire error = %v, want ErrServiceRetired", err)
	}
	for _, service := range []string{"svc-b", "svc-c"} {
		openService(t, ledger, service, 1, 20)
		if err := ledger.Retire(service); err != nil {
			t.Fatalf("Retire(%q) failed: %v", service, err)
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
	if _, ok := ledger.Tombstone("svc-a"); ok {
		t.Fatalf("Tombstone() still reports the pruned service")
	}
	if got := ledger.PruneTombstones(0); got != 2 {
		t.Fatalf("PruneTombstones(0) = %d, want 2", got)
	}
	if got := ledger.Stats().Tombstones; got != 0 {
		t.Fatalf("Stats().Tombstones = %d, want 0", got)
	}
}

func TestRetireReleasesServiceQuotaAndTombstoneQuota(t *testing.T) {
	limits := testLimits()
	limits.MaxServices = 2
	limits.MaxTombstones = 1
	ledger := impl.NewServiceCapabilityLedger(limits)
	openService(t, ledger, "svc-a", 1, 50)
	openService(t, ledger, "svc-b", 1, 50)
	if err := ledger.Retire("svc-a"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	openService(t, ledger, "svc-c", 1, 50)
	if got := len(ledger.ServiceIDs()); got != 2 {
		t.Fatalf("len(ServiceIDs()) = %d, want 2 active services", got)
	}
	if err := ledger.Retire("svc-b"); !errors.Is(err, impl.ErrTombstoneCap) {
		t.Fatalf("tombstone over capacity error = %v, want ErrTombstoneCap", err)
	}
	if ledger.Retired("svc-b") {
		t.Fatalf("Retired() = true after a rejected retire")
	}
	if got := ledger.PruneTombstones(0); got != 1 {
		t.Fatalf("PruneTombstones(0) = %d, want 1", got)
	}
	if err := ledger.Retire("svc-b"); err != nil {
		t.Fatalf("Retire after pruning failed: %v", err)
	}
}

func TestRetireRejectsUnknownAndRepeated(t *testing.T) {
	ledger := newTestLedger()
	if err := ledger.Retire("svc-missing"); !errors.Is(err, impl.ErrServiceNotFound) {
		t.Fatalf("unknown retire error = %v, want ErrServiceNotFound", err)
	}
	openService(t, ledger, "svc-a", 1, 50)
	if err := ledger.Retire("svc-a"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if err := ledger.Retire("svc-a"); !errors.Is(err, impl.ErrServiceRetired) {
		t.Fatalf("repeated retire error = %v, want ErrServiceRetired", err)
	}
	if got := ledger.Stats().Tombstones; got != 1 {
		t.Fatalf("Stats().Tombstones = %d, want 1", got)
	}
}

// Export and load.

func TestExportLoadRoundTripRestoresLedger(t *testing.T) {
	ledger := newTestLedger()
	openService(t, ledger, "svc-a", 1, 400)
	attachCapability(t, ledger, "svc-a", "net:raw", 30)
	commitGrant(t, ledger, "svc-a", "net:raw", 5, 4)
	openService(t, ledger, "svc-b", 1, 120)
	attachCapability(t, ledger, "svc-b", "sys:module", 20)
	if err := ledger.Retire("svc-b"); err != nil {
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
	restored := impl.NewServiceCapabilityLedger(testLimits())
	if err := restored.LoadLedger(snapshot); err != nil {
		t.Fatalf("LoadLedger failed: %v", err)
	}
	if got := restored.Limits(); got != testLimits() {
		t.Fatalf("restored Limits() = %+v, want %+v", got, testLimits())
	}
	view, ok := restored.Service("svc-a")
	if !ok || view.Generation != 1 || view.Budget != 400 || view.Granted != 120 || view.Capabilities != 1 || view.Outstanding != 1 {
		t.Fatalf("restored Service() = %+v/%v, want one capability and one grant holding 120", view, ok)
	}
	if capability, ok := restored.Capability("svc-a", "net:raw"); !ok || capability.Weight != 30 {
		t.Fatalf("restored Capability() = %+v/%v, want the attached capability", capability, ok)
	}
	if grant, ok := restored.Grant("svc-a", 5); !ok || grant.Cost != 120 {
		t.Fatalf("restored Grant() = %+v/%v, want the committed grant", grant, ok)
	}
	if tombstones := restored.Tombstones(); len(tombstones) != 1 || tombstones[0] != "svc-b" {
		t.Fatalf("restored Tombstones() = %+v, want [svc-b]", tombstones)
	}
	if tombstone, ok := restored.Tombstone("svc-b"); !ok || tombstone.Capabilities != 1 || tombstone.Grants != 0 {
		t.Fatalf("restored Tombstone() = %+v/%v, want the retired service", tombstone, ok)
	}
	if stats := restored.Stats(); stats.Services != 1 || stats.Retired != 1 || stats.Granted != 120 || stats.Committed != 1 || stats.Tombstones != 1 {
		t.Fatalf("restored stats = %+v, want one active service and one tombstone", stats)
	}
	commitGrant(t, restored, "svc-a", "net:raw", 6, 2)
	if got := restored.Granted("svc-a"); got != 180 {
		t.Fatalf("Granted() after restore and commit = %d, want 180", got)
	}
}

func TestLoadLedgerRejectsMalformedAndKeepsState(t *testing.T) {
	ledger := newTestLedger()
	openService(t, ledger, "svc-a", 1, 200)
	attachCapability(t, ledger, "svc-a", "net:raw", 25)
	commitGrant(t, ledger, "svc-a", "net:raw", 1, 2)
	if err := ledger.LoadLedger(impl.ServiceSnapshot{}); !errors.Is(err, impl.ErrBadSnapshot) {
		t.Fatalf("empty snapshot error = %v, want ErrBadSnapshot", err)
	}
	if got := ledger.Remaining("svc-a"); got != 150 {
		t.Fatalf("Remaining() after rejected load = %d, want 150", got)
	}
	if grant, ok := ledger.Grant("svc-a", 1); !ok || grant.Cost != 50 {
		t.Fatalf("Grant() after rejected load = %+v/%v, want the committed grant", grant, ok)
	}
	if got := len(ledger.ServiceIDs()); got != 1 {
		t.Fatalf("len(ServiceIDs()) after rejected load = %d, want 1", got)
	}
}
