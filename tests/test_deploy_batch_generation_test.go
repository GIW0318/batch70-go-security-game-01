package task

import (
	"errors"
	"sync"
	"testing"

	impl "gsb/batch70-go-infra-deploy-batch-generation"
)

// Generation, retirement and export.

func TestOpenNextGenerationClearsVersionsAndPushes(t *testing.T) {
	ledger := newTestLedger()
	openBatch(t, ledger, "web-canary", 1, 400)
	attachVersion(t, ledger, "web-canary", "v2.3.1", "canary", 90)
	commitPush(t, ledger, "web-canary", 1, 1, "v2.3.1")
	next := openBatch(t, ledger, "web-canary", 2, 150)
	if next.Generation != 2 || next.Capacity != 150 || next.Used != 0 || next.Versions != 0 || next.Pushes != 0 {
		t.Fatalf("batch view = %+v, want a clean generation 2 with a host budget of 150", next)
	}
	if _, ok := ledger.Version("web-canary", "v2.3.1"); ok {
		t.Fatalf("Version() still reports a version of the old generation")
	}
	if got := ledger.Outstanding("web-canary"); got != 0 {
		t.Fatalf("Outstanding() after the switch = %d, want 0", got)
	}
	if _, err := ledger.Commit("web-canary", 1, 2, "v2.3.2"); !errors.Is(err, impl.ErrStaleGeneration) {
		t.Fatalf("commit on the old generation error = %v, want ErrStaleGeneration", err)
	}
	attachVersion(t, ledger, "web-canary", "v2.3.2", "canary", 30)
	commitPush(t, ledger, "web-canary", 2, 2, "v2.3.2")
	if got := ledger.Remaining("web-canary"); got != 120 {
		t.Fatalf("Remaining() = %d, want 120", got)
	}
	if stats := ledger.Stats(); stats.Versions != 1 || stats.Hosts != 30 || stats.Pushes != 1 {
		t.Fatalf("stats = %+v, want one version and one push", stats)
	}
}

func TestRetireWritesTombstoneAndPrune(t *testing.T) {
	ledger := newTestLedger()
	if err := ledger.Retire("web-missing"); !errors.Is(err, impl.ErrBatchNotFound) {
		t.Fatalf("unknown retire error = %v, want ErrBatchNotFound", err)
	}
	openBatch(t, ledger, "web-canary", 1, 400)
	attachVersion(t, ledger, "web-canary", "v2.3.1", "canary", 60)
	commitPush(t, ledger, "web-canary", 1, 1, "v2.3.1")
	if err := ledger.Retire("web-canary"); !errors.Is(err, impl.ErrBatchBusy) {
		t.Fatalf("retire with a sealed push error = %v, want ErrBatchBusy", err)
	}
	if err := ledger.Rollback("web-canary", 1); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if err := ledger.Retire("web-canary"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if !ledger.Retired("web-canary") {
		t.Fatalf("Retired() = false, want true")
	}
	if view, ok := ledger.Batch("web-canary"); !ok || !view.Retired || view.Used != 0 || view.Versions != 0 || view.Pushes != 0 {
		t.Fatalf("Batch() = %+v/%v, want a clean retired batch", view, ok)
	}
	tombstone, ok := ledger.Tombstone("web-canary")
	if !ok || tombstone.Batch != "web-canary" || tombstone.Generation != 1 || tombstone.Versions != 1 || tombstone.Hosts != 60 || tombstone.Pushes != 1 {
		t.Fatalf("Tombstone() = %+v/%v, want one tombstone holding the purged version", tombstone, ok)
	}
	if _, err := ledger.Commit("web-canary", 1, 2, "v2.3.2"); !errors.Is(err, impl.ErrBatchRetired) {
		t.Fatalf("commit after retire error = %v, want ErrBatchRetired", err)
	}
	if _, err := ledger.Attach("web-canary", "v2.3.2", "canary", 10); !errors.Is(err, impl.ErrBatchRetired) {
		t.Fatalf("attach after retire error = %v, want ErrBatchRetired", err)
	}
	if err := ledger.Retire("web-canary"); !errors.Is(err, impl.ErrBatchRetired) {
		t.Fatalf("repeated retire error = %v, want ErrBatchRetired", err)
	}
	for _, batch := range []string{"web-stable", "web-hotfix"} {
		openBatch(t, ledger, batch, 1, 20)
		if err := ledger.Retire(batch); err != nil {
			t.Fatalf("Retire(%q) failed: %v", batch, err)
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
	if _, ok := ledger.Tombstone("web-canary"); ok {
		t.Fatalf("Tombstone() still reports the pruned batch")
	}
}

func TestRetireRejectsOutstandingPush(t *testing.T) {
	ledger := newTestLedger()
	openBatch(t, ledger, "web-canary", 1, 300)
	attachVersion(t, ledger, "web-canary", "v2.3.1", "canary", 40)
	commitPush(t, ledger, "web-canary", 1, 5, "v2.3.1")
	if err := ledger.Retire("web-canary"); !errors.Is(err, impl.ErrBatchBusy) {
		t.Fatalf("retire with an outstanding push error = %v, want ErrBatchBusy", err)
	}
	if got := len(ledger.BatchIDs()); got != 1 {
		t.Fatalf("len(BatchIDs()) after rejected retire = %d, want 1", got)
	}
	if got := ledger.Outstanding("web-canary"); got != 1 {
		t.Fatalf("Outstanding() after rejected retire = %d, want 1", got)
	}
}

// Export and load.

func TestExportLoadRoundTripRestoresLedger(t *testing.T) {
	ledger := newTestLedger()
	openBatch(t, ledger, "web-canary", 1, 500)
	attachVersion(t, ledger, "web-canary", "v2.3.1", "canary", 90)
	commitPush(t, ledger, "web-canary", 1, 1, "v2.3.1")
	openBatch(t, ledger, "web-stable", 1, 100)
	attachVersion(t, ledger, "web-stable", "v2.2.0", "stable", 10)
	if err := ledger.Retire("web-stable"); err != nil {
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
	restored := impl.NewDeployBatchLedger(testLimits())
	if err := restored.LoadLedger(snapshot); err != nil {
		t.Fatalf("LoadLedger failed: %v", err)
	}
	if got := restored.Limits(); got != testLimits() {
		t.Fatalf("restored Limits() = %+v, want %+v", got, testLimits())
	}
	view, ok := restored.Batch("web-canary")
	if !ok || view.Generation != 1 || view.Capacity != 500 || view.Used != 90 || view.Versions != 1 || view.Pushes != 1 {
		t.Fatalf("restored Batch() = %+v/%v, want one pushed version on 90 hosts", view, ok)
	}
	if version, ok := restored.Version("web-canary", "v2.3.1"); !ok || !version.Pushed || version.Hosts != 90 {
		t.Fatalf("restored Version() = %+v/%v, want the pushed version", version, ok)
	}
	if got := restored.Outstanding("web-canary"); got != 1 {
		t.Fatalf("restored Outstanding() = %d, want 1", got)
	}
	if got := restored.Remaining("web-canary"); got != 410 {
		t.Fatalf("restored Remaining() = %d, want 410", got)
	}
	if tombstones := restored.Tombstones(); len(tombstones) != 1 || tombstones[0].Batch != "web-stable" || tombstones[0].Versions != 1 || tombstones[0].Hosts != 10 {
		t.Fatalf("restored Tombstones() = %+v, want the retired batch tombstone", tombstones)
	}
	if stats := restored.Stats(); stats.Batches != 1 || stats.Retired != 1 || stats.Versions != 1 || stats.Hosts != 90 || stats.Pushes != 1 || stats.Tombstones != 1 {
		t.Fatalf("restored stats = %+v, want one active batch and one tombstone", stats)
	}
	attachVersion(t, restored, "web-canary", "v2.3.2", "canary", 30)
	commitPush(t, restored, "web-canary", 1, 2, "v2.3.2")
	if got := restored.Outstanding("web-canary"); got != 2 {
		t.Fatalf("Outstanding() after restore and commit = %d, want 2", got)
	}
}

func TestLoadLedgerRejectsMalformedAndKeepsState(t *testing.T) {
	ledger := newTestLedger()
	openBatch(t, ledger, "web-canary", 1, 300)
	attachVersion(t, ledger, "web-canary", "v2.3.1", "canary", 35)
	commitPush(t, ledger, "web-canary", 1, 1, "v2.3.1")
	if err := ledger.LoadLedger(impl.DeploySnapshot{}); !errors.Is(err, impl.ErrBadSnapshot) {
		t.Fatalf("empty snapshot error = %v, want ErrBadSnapshot", err)
	}
	if got := ledger.Remaining("web-canary"); got != 265 {
		t.Fatalf("Remaining() after rejected load = %d, want 265", got)
	}
	if view, ok := ledger.Version("web-canary", "v2.3.1"); !ok || !view.Pushed {
		t.Fatalf("Version() after rejected load = %+v/%v, want the pushed version", view, ok)
	}
	if got := ledger.Outstanding("web-canary"); got != 1 {
		t.Fatalf("Outstanding() after rejected load = %d, want 1", got)
	}
	if got := len(ledger.BatchIDs()); got != 1 {
		t.Fatalf("len(BatchIDs()) after rejected load = %d, want 1", got)
	}
}

// Concurrency and rebuilds.

func TestConcurrentAttachDifferentVersions(t *testing.T) {
	limits := testLimits()
	limits.MaxVersionsPerBatch = 8
	limits.MaxHostsPerBatch = 1000
	ledger := impl.NewDeployBatchLedger(limits)
	openBatch(t, ledger, "web-canary", 1, 800)
	const workers = 8
	var wg sync.WaitGroup
	errs := make([]error, workers)
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func(i int) {
			defer wg.Done()
			_, errs[i] = ledger.Attach("web-canary", versionID(i), "canary", 10)
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("version %d attach failed: %v", i, err)
		}
	}
	if got := len(ledger.Versions("web-canary")); got != workers {
		t.Fatalf("len(Versions()) = %d, want %d", got, workers)
	}
	if got := ledger.Remaining("web-canary"); got != 800-workers*10 {
		t.Fatalf("Remaining() = %d, want %d", got, 800-workers*10)
	}
	if stats := ledger.Stats(); stats.Versions != workers || stats.Hosts != workers*10 {
		t.Fatalf("stats = %+v, want %d versions on %d hosts", stats, workers, workers*10)
	}
}

func TestGenerationSwitchReleasesHostQuota(t *testing.T) {
	ledger := newTestLedger()
	openBatch(t, ledger, "web-canary", 1, 120)
	attachVersion(t, ledger, "web-canary", "v2.3.1", "canary", 110)
	if _, err := ledger.Attach("web-canary", "v2.3.2", "canary", 20); !errors.Is(err, impl.ErrQuotaExhausted) {
		t.Fatalf("over capacity error = %v, want ErrQuotaExhausted", err)
	}
	switched := openBatch(t, ledger, "web-canary", 2, 120)
	if switched.Used != 0 || switched.Versions != 0 {
		t.Fatalf("switched batch = %+v, want the old hosts released", switched)
	}
	if got := ledger.Remaining("web-canary"); got != 120 {
		t.Fatalf("Remaining() after switch = %d, want 120", got)
	}
	reused := attachVersion(t, ledger, "web-canary", "v2.3.2", "canary", 20)
	if reused.Generation != 2 || reused.Hosts != 20 || reused.Pushed {
		t.Fatalf("version after switch = %+v, want a pending version of the new generation", reused)
	}
	if got := ledger.Remaining("web-canary"); got != 100 {
		t.Fatalf("Remaining() after switch and attach = %d, want 100", got)
	}
}
