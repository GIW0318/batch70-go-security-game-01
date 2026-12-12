package task

import (
	"errors"
	"sync"
	"testing"

	impl "gsb/batch70-go-infra-deploy-batch-generation"
)

func testLimits() impl.DeployLimits {
	return impl.DeployLimits{
		MaxBatches:          5,
		MaxVersionsPerBatch: 4,
		MaxHostsPerBatch:    1000,
		MaxOutstandingPush:  4,
		MaxTombstones:       6,
	}
}

func newTestLedger() *impl.DeployBatchLedger {
	return impl.NewDeployBatchLedger(testLimits())
}

func openBatch(t *testing.T, ledger *impl.DeployBatchLedger, batch string, generation uint64, capacity int) impl.BatchView {
	t.Helper()
	view, err := ledger.Open(batch, generation, capacity)
	if err != nil {
		t.Fatalf("Open(%q, %d, %d) failed: %v", batch, generation, capacity, err)
	}
	return view
}

func attachVersion(t *testing.T, ledger *impl.DeployBatchLedger, batch, version, channel string, hosts int) impl.VersionView {
	t.Helper()
	view, err := ledger.Attach(batch, version, channel, hosts)
	if err != nil {
		t.Fatalf("Attach(%q, %q, %q, %d) failed: %v", batch, version, channel, hosts, err)
	}
	return view
}

func commitPush(t *testing.T, ledger *impl.DeployBatchLedger, batch string, generation uint64, push uint64, version string) impl.PushView {
	t.Helper()
	sealed, err := ledger.Commit(batch, generation, push, version)
	if err != nil {
		t.Fatalf("Commit(%q, %d, %d, %q) failed: %v", batch, generation, push, version, err)
	}
	return sealed
}

// Construction and limits.

func TestNewLedgerStartsEmptyAndOpensBatch(t *testing.T) {
	ledger := newTestLedger()
	if got := len(ledger.BatchIDs()); got != 0 {
		t.Fatalf("len(BatchIDs()) = %d, want 0", got)
	}
	if got := ledger.Limits(); got != testLimits() {
		t.Fatalf("Limits() = %+v, want %+v", got, testLimits())
	}
	view := openBatch(t, ledger, "web-canary", 1, 600)
	if view.ID != "web-canary" || view.Generation != 1 || view.Capacity != 600 || view.Used != 0 || view.Versions != 0 || view.Pushes != 0 || view.Retired {
		t.Fatalf("batch view = %+v, want generation 1 with a host budget of 600", view)
	}
	if got := ledger.Remaining("web-canary"); got != 600 {
		t.Fatalf("Remaining() = %d, want 600", got)
	}
	if stats := ledger.Stats(); stats.Batches != 1 || stats.Versions != 0 || stats.Hosts != 0 || stats.Pushes != 0 {
		t.Fatalf("stats = %+v, want one batch without versions", stats)
	}
}

func TestApplyLimitsReplacesAndRejectsInvalid(t *testing.T) {
	ledger := newTestLedger()
	limits := impl.DeployLimits{
		MaxBatches:          2,
		MaxVersionsPerBatch: 2,
		MaxHostsPerBatch:    80,
		MaxOutstandingPush:  2,
		MaxTombstones:       2,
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
	cases := []impl.DeployLimits{
		{MaxBatches: 0, MaxVersionsPerBatch: 2, MaxHostsPerBatch: 80, MaxOutstandingPush: 2, MaxTombstones: 2},
		{MaxBatches: 2, MaxVersionsPerBatch: 0, MaxHostsPerBatch: 80, MaxOutstandingPush: 2, MaxTombstones: 2},
		{MaxBatches: 2, MaxVersionsPerBatch: 2, MaxHostsPerBatch: 0, MaxOutstandingPush: 2, MaxTombstones: 2},
		{MaxBatches: 2, MaxVersionsPerBatch: 2, MaxHostsPerBatch: 80, MaxOutstandingPush: 0, MaxTombstones: 2},
		{MaxBatches: 2, MaxVersionsPerBatch: 2, MaxHostsPerBatch: 80, MaxOutstandingPush: 2, MaxTombstones: 0},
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

func TestOpenRegistersBatchGeneration(t *testing.T) {
	ledger := newTestLedger()
	view := openBatch(t, ledger, "web-canary", 4, 550)
	if view.ID != "web-canary" || view.Generation != 4 || view.Capacity != 550 || view.Used != 0 || view.Versions != 0 || view.Pushes != 0 || view.Retired {
		t.Fatalf("batch view = %+v, want generation 4 with a host budget of 550", view)
	}
	if stored, ok := ledger.Batch("web-canary"); !ok || stored.Capacity != 550 || stored.Generation != 4 {
		t.Fatalf("Batch() = %+v/%v, want the registered batch", stored, ok)
	}
	if got := ledger.Generation("web-canary"); got != 4 {
		t.Fatalf("Generation() = %d, want 4", got)
	}
	if ids := ledger.BatchIDs(); len(ids) != 1 || ids[0] != "web-canary" {
		t.Fatalf("BatchIDs() = %+v, want [web-canary]", ids)
	}
	if stats := ledger.Stats(); stats.Batches != 1 || stats.Versions != 0 {
		t.Fatalf("stats = %+v, want one batch without versions", stats)
	}
}

func TestAttachRecordsVersion(t *testing.T) {
	ledger := newTestLedger()
	openBatch(t, ledger, "web-canary", 1, 600)
	view := attachVersion(t, ledger, "web-canary", "v2.3.1", "canary", 120)
	if view.Batch != "web-canary" || view.Version != "v2.3.1" || view.Channel != "canary" || view.Hosts != 120 || view.Generation != 1 || view.Pushed {
		t.Fatalf("version = %+v, want a pending version on 120 hosts", view)
	}
	if stored, ok := ledger.Version("web-canary", "v2.3.1"); !ok || stored.Hosts != 120 || stored.Pushed {
		t.Fatalf("Version() = %+v/%v, want the recorded version", stored, ok)
	}
	if versions := ledger.Versions("web-canary"); len(versions) != 1 || versions[0].Channel != "canary" {
		t.Fatalf("Versions() = %+v, want one recorded version", versions)
	}
	if got := ledger.Remaining("web-canary"); got != 480 {
		t.Fatalf("Remaining() = %d, want 480", got)
	}
	if stats := ledger.Stats(); stats.Versions != 1 || stats.Hosts != 120 {
		t.Fatalf("stats = %+v, want one version on 120 hosts", stats)
	}
}

func TestCommitAdvancesPushAndRollback(t *testing.T) {
	ledger := newTestLedger()
	openBatch(t, ledger, "web-canary", 1, 600)
	attachVersion(t, ledger, "web-canary", "v2.3.1", "canary", 120)
	sealed := commitPush(t, ledger, "web-canary", 1, 21, "v2.3.1")
	if sealed.Batch != "web-canary" || sealed.Push != 21 || sealed.Version != "v2.3.1" || sealed.Hosts != 120 || sealed.Generation != 1 {
		t.Fatalf("push = %+v, want push 21 advancing v2.3.1", sealed)
	}
	if got := ledger.Outstanding("web-canary"); got != 1 {
		t.Fatalf("Outstanding() = %d, want 1", got)
	}
	if view, ok := ledger.Version("web-canary", "v2.3.1"); !ok || !view.Pushed {
		t.Fatalf("Version() = %+v/%v, want a pushed version", view, ok)
	}
	if err := ledger.Rollback("web-canary", 21); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if view, ok := ledger.Version("web-canary", "v2.3.1"); !ok || view.Pushed {
		t.Fatalf("Version() after rollback = %+v/%v, want a pending version", view, ok)
	}
	if got := ledger.Outstanding("web-canary"); got != 0 {
		t.Fatalf("Outstanding() after rollback = %d, want 0", got)
	}
	if err := ledger.Rollback("web-canary", 22); !errors.Is(err, impl.ErrPushMissing) {
		t.Fatalf("unknown push rollback error = %v, want ErrPushMissing", err)
	}
	if stats := ledger.Stats(); stats.RolledBack != 1 || stats.Pushes != 0 || stats.Hosts != 120 {
		t.Fatalf("stats = %+v, want one rollback with the version still on 120 hosts", stats)
	}
}

// Rejections.

func TestOpenRejectsStaleAndDuplicateGeneration(t *testing.T) {
	ledger := newTestLedger()
	openBatch(t, ledger, "web-canary", 1, 300)
	if _, err := ledger.Open("web-canary", 1, 300); !errors.Is(err, impl.ErrBatchExists) {
		t.Fatalf("duplicate generation error = %v, want ErrBatchExists", err)
	}
	if _, err := ledger.Open("web-canary", 0, 300); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero generation error = %v, want ErrInvalidArgument", err)
	}
	next := openBatch(t, ledger, "web-canary", 2, 320)
	if next.Generation != 2 || next.Capacity != 320 {
		t.Fatalf("next generation = %+v, want generation 2 with a host budget of 320", next)
	}
	if _, err := ledger.Open("web-canary", 1, 300); !errors.Is(err, impl.ErrStaleGeneration) {
		t.Fatalf("stale generation error = %v, want ErrStaleGeneration", err)
	}
}

func TestAttachRejectsDuplicateAndZeroHosts(t *testing.T) {
	ledger := newTestLedger()
	openBatch(t, ledger, "web-canary", 1, 600)
	attachVersion(t, ledger, "web-canary", "v2.3.1", "canary", 120)
	if _, err := ledger.Attach("web-canary", "v2.3.1", "stable", 40); !errors.Is(err, impl.ErrVersionExists) {
		t.Fatalf("duplicate version error = %v, want ErrVersionExists", err)
	}
	if _, err := ledger.Attach("web-canary", "v2.3.2", "canary", 0); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero hosts error = %v, want ErrInvalidArgument", err)
	}
	if _, err := ledger.Attach("web-canary", "v2.3.2", "", 10); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("empty channel error = %v, want ErrInvalidArgument", err)
	}
	if _, err := ledger.Attach("web-canary", "", "canary", 10); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("empty version error = %v, want ErrInvalidArgument", err)
	}
	if _, err := ledger.Attach("web-missing", "v2.3.2", "canary", 10); !errors.Is(err, impl.ErrBatchNotFound) {
		t.Fatalf("unknown batch error = %v, want ErrBatchNotFound", err)
	}
	if view, ok := ledger.Version("web-canary", "v2.3.1"); !ok || view.Pushed {
		t.Fatalf("Version() after rejections = %+v/%v, want the pending version", view, ok)
	}
}

func TestCommitRejectsDuplicatePushAndVersion(t *testing.T) {
	ledger := newTestLedger()
	openBatch(t, ledger, "web-canary", 1, 600)
	attachVersion(t, ledger, "web-canary", "v2.3.1", "canary", 100)
	attachVersion(t, ledger, "web-canary", "v2.3.2", "canary", 100)
	if _, err := ledger.Commit("web-canary", 2, 1, "v2.3.1"); !errors.Is(err, impl.ErrStaleGeneration) {
		t.Fatalf("stale generation error = %v, want ErrStaleGeneration", err)
	}
	if _, err := ledger.Commit("web-canary", 1, 1, "v2.2.9"); !errors.Is(err, impl.ErrVersionMissing) {
		t.Fatalf("unknown version error = %v, want ErrVersionMissing", err)
	}
	commitPush(t, ledger, "web-canary", 1, 1, "v2.3.1")
	if _, err := ledger.Commit("web-canary", 1, 1, "v2.3.2"); !errors.Is(err, impl.ErrPushExists) {
		t.Fatalf("duplicate push error = %v, want ErrPushExists", err)
	}
	if _, err := ledger.Commit("web-canary", 1, 2, "v2.3.1"); !errors.Is(err, impl.ErrVersionPushed) {
		t.Fatalf("repeated version error = %v, want ErrVersionPushed", err)
	}
	if got := ledger.Remaining("web-canary"); got != 400 {
		t.Fatalf("Remaining() after rejections = %d, want 400", got)
	}
	if stats := ledger.Stats(); stats.Rejected == 0 || stats.Pushes != 1 {
		t.Fatalf("stats = %+v, want one push and recorded rejections", stats)
	}
}

// Quotas.

func TestBatchQuotaRejectsExtraBatch(t *testing.T) {
	limits := testLimits()
	limits.MaxBatches = 2
	ledger := impl.NewDeployBatchLedger(limits)
	openBatch(t, ledger, "web-canary", 1, 100)
	openBatch(t, ledger, "web-stable", 1, 100)
	if _, err := ledger.Open("web-hotfix", 1, 100); !errors.Is(err, impl.ErrBatchCap) {
		t.Fatalf("batch over capacity error = %v, want ErrBatchCap", err)
	}
	if err := ledger.Retire("web-canary"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	openBatch(t, ledger, "web-hotfix", 1, 100)
	if got := len(ledger.BatchIDs()); got != 2 {
		t.Fatalf("len(BatchIDs()) = %d, want 2 active batches", got)
	}
}

func TestVersionAndPushQuotaRejectsExtra(t *testing.T) {
	limits := testLimits()
	limits.MaxVersionsPerBatch = 2
	limits.MaxHostsPerBatch = 50
	limits.MaxOutstandingPush = 1
	ledger := impl.NewDeployBatchLedger(limits)
	openBatch(t, ledger, "web-canary", 1, 100)
	attachVersion(t, ledger, "web-canary", "v2.3.1", "canary", 10)
	attachVersion(t, ledger, "web-canary", "v2.3.2", "canary", 10)
	if _, err := ledger.Attach("web-canary", "v2.3.3", "canary", 5); !errors.Is(err, impl.ErrVersionCap) {
		t.Fatalf("version over capacity error = %v, want ErrVersionCap", err)
	}
	commitPush(t, ledger, "web-canary", 1, 1, "v2.3.1")
	if _, err := ledger.Commit("web-canary", 1, 2, "v2.3.2"); !errors.Is(err, impl.ErrPushCap) {
		t.Fatalf("push over capacity error = %v, want ErrPushCap", err)
	}
	if err := ledger.Rollback("web-canary", 1); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	commitPush(t, ledger, "web-canary", 1, 2, "v2.3.2")
	openBatch(t, ledger, "web-stable", 1, 100)
	attachVersion(t, ledger, "web-stable", "v2.3.1", "stable", 10)
	if _, err := ledger.Attach("web-stable", "v2.3.2", "stable", 45); !errors.Is(err, impl.ErrQuotaExhausted) {
		t.Fatalf("host quota error = %v, want ErrQuotaExhausted", err)
	}
	if got := ledger.Outstanding("web-canary"); got != 1 {
		t.Fatalf("Outstanding() = %d, want 1", got)
	}
}

// Concurrency.

func TestConcurrentCommitDifferentPushes(t *testing.T) {
	limits := testLimits()
	limits.MaxVersionsPerBatch = 8
	limits.MaxHostsPerBatch = 1000
	limits.MaxOutstandingPush = 8
	ledger := impl.NewDeployBatchLedger(limits)
	openBatch(t, ledger, "web-canary", 1, 900)
	const workers = 8
	for i := 0; i < workers; i++ {
		attachVersion(t, ledger, "web-canary", versionID(i), "canary", 10)
	}
	var wg sync.WaitGroup
	errs := make([]error, workers)
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func(i int) {
			defer wg.Done()
			_, errs[i] = ledger.Commit("web-canary", 1, uint64(i+1), versionID(i))
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("push %d commit failed: %v", i+1, err)
		}
	}
	if got := ledger.Outstanding("web-canary"); got != workers {
		t.Fatalf("Outstanding() = %d, want %d", got, workers)
	}
	if got := ledger.Remaining("web-canary"); got != 900-workers*10 {
		t.Fatalf("Remaining() = %d, want %d", got, 900-workers*10)
	}
	if stats := ledger.Stats(); stats.Pushes != workers || stats.Rejected != 0 {
		t.Fatalf("stats = %+v, want %d sealed pushes", stats, workers)
	}
}

func versionID(i int) string {
	return "v3.0." + string(rune('a'+i))
}
