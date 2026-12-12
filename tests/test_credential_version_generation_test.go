package task

import (
	"errors"
	"sync"
	"testing"

	impl "gsb/batch70-go-security-credential-version-generation"
)

func testCredentialLimits() impl.CredentialLimits {
	return impl.CredentialLimits{
		MaxCredentials:        8,
		MaxKindsPerCredential: 4,
		MaxVersionBudget:      1000,
		MaxBatchSize:          64,
		MaxOutstandingBatch:   16,
		MaxTombstones:         8,
	}
}

func newTestLedger() *impl.CredentialVersionLedger {
	return impl.NewCredentialVersionLedger(testCredentialLimits())
}

func openCredential(t *testing.T, ledger *impl.CredentialVersionLedger, id string, generation uint64, capacity int) impl.CredentialView {
	t.Helper()
	view, err := ledger.Open(id, generation, capacity)
	if err != nil {
		t.Fatalf("Open(%q, %d, %d) failed: %v", id, generation, capacity, err)
	}
	return view
}

func attachKind(t *testing.T, ledger *impl.CredentialVersionLedger, id, kind string, weight int) impl.VersionKindView {
	t.Helper()
	view, err := ledger.Attach(id, kind, weight)
	if err != nil {
		t.Fatalf("Attach(%q, %q, %d) failed: %v", id, kind, weight, err)
	}
	return view
}

func commitVersion(t *testing.T, ledger *impl.CredentialVersionLedger, id, kind string, batch uint64, count int) impl.VersionBatchView {
	t.Helper()
	sealed, err := ledger.Commit(id, kind, batch, count)
	if err != nil {
		t.Fatalf("Commit(%q, %q, %d, %d) failed: %v", id, kind, batch, count, err)
	}
	return sealed
}

// Construction and limits.

func TestNewLedgerStartsEmptyAndOpensCredential(t *testing.T) {
	ledger := newTestLedger()
	if got := len(ledger.CredentialIDs()); got != 0 {
		t.Fatalf("len(CredentialIDs()) = %d, want 0", got)
	}
	if got := ledger.Spent("credential-a"); got != 0 {
		t.Fatalf("Spent() = %d, want 0", got)
	}
	view := openCredential(t, ledger, "credential-a", 1, 40)
	if view.ID != "credential-a" || view.Generation != 1 || view.Version != 1 || view.Capacity != 40 || view.Used != 0 || view.Kinds != 0 || view.Retired {
		t.Fatalf("credential view = %+v, want generation 1 at version 1 with a capacity of 40", view)
	}
	if got := ledger.Generation("credential-a"); got != 1 {
		t.Fatalf("Generation() = %d, want 1", got)
	}
	if got := ledger.Version("credential-a"); got != 1 {
		t.Fatalf("Version() = %d, want 1", got)
	}
	if stats := ledger.Stats(); stats.Credentials != 1 || stats.Used != 0 || stats.Sealed != 0 {
		t.Fatalf("stats = %+v, want one credential with no version batches", stats)
	}
}

func TestApplyLimitsReplacesAndRejectsInvalid(t *testing.T) {
	ledger := newTestLedger()
	limits := impl.CredentialLimits{
		MaxCredentials:        3,
		MaxKindsPerCredential: 2,
		MaxVersionBudget:      50,
		MaxBatchSize:          8,
		MaxOutstandingBatch:   4,
		MaxTombstones:         2,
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
	cases := []impl.CredentialLimits{
		{MaxCredentials: 0, MaxKindsPerCredential: 2, MaxVersionBudget: 50, MaxBatchSize: 8, MaxOutstandingBatch: 4, MaxTombstones: 2},
		{MaxCredentials: 3, MaxKindsPerCredential: 0, MaxVersionBudget: 50, MaxBatchSize: 8, MaxOutstandingBatch: 4, MaxTombstones: 2},
		{MaxCredentials: 3, MaxKindsPerCredential: 2, MaxVersionBudget: 0, MaxBatchSize: 8, MaxOutstandingBatch: 4, MaxTombstones: 2},
		{MaxCredentials: 3, MaxKindsPerCredential: 2, MaxVersionBudget: 50, MaxBatchSize: 0, MaxOutstandingBatch: 4, MaxTombstones: 2},
		{MaxCredentials: 3, MaxKindsPerCredential: 2, MaxVersionBudget: 50, MaxBatchSize: 8, MaxOutstandingBatch: 0, MaxTombstones: 2},
		{MaxCredentials: 3, MaxKindsPerCredential: 2, MaxVersionBudget: 50, MaxBatchSize: 8, MaxOutstandingBatch: 4, MaxTombstones: 0},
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

func TestAttachRegistersVersionKind(t *testing.T) {
	ledger := newTestLedger()
	openCredential(t, ledger, "credential-a", 1, 60)
	view := attachKind(t, ledger, "credential-a", "hmac", 3)
	if view.Credential != "credential-a" || view.Kind != "hmac" || view.Weight != 3 || view.Generation != 1 {
		t.Fatalf("version kind = %+v, want hmac with weight 3", view)
	}
	if stored, ok := ledger.Kind("credential-a", "hmac"); !ok || stored.Weight != 3 {
		t.Fatalf("Kind() = %+v/%v, want the attached version kind", stored, ok)
	}
	if kinds := ledger.Kinds("credential-a"); len(kinds) != 1 || kinds[0].Kind != "hmac" {
		t.Fatalf("Kinds() = %+v, want one hmac version kind", kinds)
	}
	if stats := ledger.Stats(); stats.Kinds != 1 {
		t.Fatalf("stats = %+v, want one version kind", stats)
	}
}

func TestCommitAdvancesVersionAndConsumesBudget(t *testing.T) {
	ledger := newTestLedger()
	openCredential(t, ledger, "credential-a", 1, 100)
	attachKind(t, ledger, "credential-a", "hmac", 3)
	sealed := commitVersion(t, ledger, "credential-a", "hmac", 7, 5)
	if sealed.Credential != "credential-a" || sealed.Kind != "hmac" || sealed.Batch != 7 || sealed.Count != 5 || sealed.Cost != 15 || sealed.Version != 6 || sealed.Generation != 1 {
		t.Fatalf("version batch = %+v, want five hmac steps costing 15 and landing on version 6", sealed)
	}
	if got := ledger.Spent("credential-a"); got != 15 {
		t.Fatalf("Spent() = %d, want 15", got)
	}
	if got := ledger.Version("credential-a"); got != 6 {
		t.Fatalf("Version() = %d, want 6", got)
	}
	if got := ledger.Outstanding("credential-a"); got != 1 {
		t.Fatalf("Outstanding() = %d, want 1", got)
	}
	if stored, ok := ledger.Batch("credential-a", 7); !ok || stored.Cost != 15 {
		t.Fatalf("Batch() = %+v/%v, want the sealed version batch", stored, ok)
	}
	if batches := ledger.Batches("credential-a"); len(batches) != 1 || batches[0].Batch != 7 {
		t.Fatalf("Batches() = %+v, want batch 7", batches)
	}
	if stats := ledger.Stats(); stats.Sealed != 1 || stats.Used != 15 {
		t.Fatalf("stats = %+v, want one sealed batch holding 15", stats)
	}
}

func TestRollbackRestoresVersionAndBudget(t *testing.T) {
	ledger := newTestLedger()
	openCredential(t, ledger, "credential-a", 1, 100)
	attachKind(t, ledger, "credential-a", "hmac", 2)
	commitVersion(t, ledger, "credential-a", "hmac", 4, 6)
	if err := ledger.Rollback("credential-a", 4); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if _, ok := ledger.Batch("credential-a", 4); ok {
		t.Fatalf("Batch() still reports the rolled back version batch")
	}
	if got := ledger.Spent("credential-a"); got != 0 {
		t.Fatalf("Spent() = %d, want 0", got)
	}
	if got := ledger.Version("credential-a"); got != 1 {
		t.Fatalf("Version() = %d, want 1", got)
	}
	if got := ledger.Outstanding("credential-a"); got != 0 {
		t.Fatalf("Outstanding() = %d, want 0", got)
	}
	if stats := ledger.Stats(); stats.RolledBack != 1 || stats.Sealed != 1 {
		t.Fatalf("stats = %+v, want one rollback after one seal", stats)
	}
}

func TestOpenNextGenerationClearsOutstandingBatches(t *testing.T) {
	ledger := newTestLedger()
	openCredential(t, ledger, "credential-a", 1, 50)
	attachKind(t, ledger, "credential-a", "hmac", 1)
	commitVersion(t, ledger, "credential-a", "hmac", 1, 5)
	commitVersion(t, ledger, "credential-a", "hmac", 2, 5)
	if got := ledger.Spent("credential-a"); got != 10 {
		t.Fatalf("Spent() = %d, want 10", got)
	}
	next := openCredential(t, ledger, "credential-a", 2, 80)
	if next.Generation != 2 || next.Version != 1 || next.Capacity != 80 || next.Used != 0 || next.Kinds != 1 {
		t.Fatalf("credential view = %+v, want generation 2 at version 1 with a capacity of 80 and one kind", next)
	}
	if got := ledger.Spent("credential-a"); got != 0 {
		t.Fatalf("Spent() after the switch = %d, want 0", got)
	}
	if got := ledger.Version("credential-a"); got != 1 {
		t.Fatalf("Version() after the switch = %d, want 1", got)
	}
	if got := ledger.Outstanding("credential-a"); got != 0 {
		t.Fatalf("Outstanding() after the switch = %d, want 0", got)
	}
	if _, ok := ledger.Batch("credential-a", 1); ok {
		t.Fatalf("Batch() still reports a version batch of the old generation")
	}
	if kinds := ledger.Kinds("credential-a"); len(kinds) != 1 {
		t.Fatalf("Kinds() = %+v, want the version kind to survive the switch", kinds)
	}
	commitVersion(t, ledger, "credential-a", "hmac", 3, 4)
	if got := ledger.Version("credential-a"); got != 5 {
		t.Fatalf("Version() = %d, want 5", got)
	}
}

func TestRetireWritesTombstoneAndPrune(t *testing.T) {
	ledger := newTestLedger()
	openCredential(t, ledger, "credential-a", 1, 20)
	attachKind(t, ledger, "credential-a", "hmac", 1)
	commitVersion(t, ledger, "credential-a", "hmac", 1, 2)
	if err := ledger.Retire("credential-a"); !errors.Is(err, impl.ErrVersionBusy) {
		t.Fatalf("retire with sealed batches error = %v, want ErrVersionBusy", err)
	}
	if err := ledger.Rollback("credential-a", 1); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if err := ledger.Retire("credential-a"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if !ledger.Retired("credential-a") {
		t.Fatalf("Retired() = false, want true")
	}
	if view, ok := ledger.Credential("credential-a"); !ok || !view.Retired {
		t.Fatalf("Credential() = %+v/%v, want a retired credential", view, ok)
	}
	tombstone, ok := ledger.Tombstone("credential-a")
	if !ok || tombstone.ID != "credential-a" || tombstone.Generation != 1 || tombstone.Version != 1 || tombstone.Used != 0 {
		t.Fatalf("Tombstone() = %+v/%v, want a clean tombstone of generation 1 at version 1", tombstone, ok)
	}
	if got := len(ledger.Tombstones()); got != 1 {
		t.Fatalf("len(Tombstones()) = %d, want 1", got)
	}
	if _, err := ledger.Commit("credential-a", "hmac", 2, 1); !errors.Is(err, impl.ErrCredentialRetired) {
		t.Fatalf("commit after retire error = %v, want ErrCredentialRetired", err)
	}
	for _, id := range []string{"credential-b", "credential-c"} {
		openCredential(t, ledger, id, 1, 20)
		if err := ledger.Retire(id); err != nil {
			t.Fatalf("Retire(%q) failed: %v", id, err)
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
	if _, ok := ledger.Tombstone("credential-a"); ok {
		t.Fatalf("Tombstone() still reports the pruned credential")
	}
	if got := ledger.PruneTombstones(0); got != 2 {
		t.Fatalf("PruneTombstones(0) = %d, want 2", got)
	}
	if got := len(ledger.Tombstones()); got != 0 {
		t.Fatalf("len(Tombstones()) = %d, want 0", got)
	}
}

// Rejections.

func TestOpenRejectsDuplicateAndStaleGeneration(t *testing.T) {
	ledger := newTestLedger()
	openCredential(t, ledger, "credential-a", 1, 50)
	if _, err := ledger.Open("credential-a", 1, 50); !errors.Is(err, impl.ErrCredentialExists) {
		t.Fatalf("duplicate generation error = %v, want ErrCredentialExists", err)
	}
	if _, err := ledger.Open("credential-a", 0, 50); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero generation error = %v, want ErrInvalidArgument", err)
	}
	next := openCredential(t, ledger, "credential-a", 2, 60)
	if next.Generation != 2 {
		t.Fatalf("next generation = %d, want 2", next.Generation)
	}
	if _, err := ledger.Open("credential-a", 1, 50); !errors.Is(err, impl.ErrStaleGeneration) {
		t.Fatalf("stale generation error = %v, want ErrStaleGeneration", err)
	}
}

func TestAttachRejectsDuplicateAndZeroWeight(t *testing.T) {
	ledger := newTestLedger()
	openCredential(t, ledger, "credential-a", 1, 60)
	attachKind(t, ledger, "credential-a", "hmac", 2)
	if _, err := ledger.Attach("credential-a", "hmac", 2); !errors.Is(err, impl.ErrKindExists) {
		t.Fatalf("duplicate kind error = %v, want ErrKindExists", err)
	}
	if _, err := ledger.Attach("credential-a", "rsa", 0); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero weight error = %v, want ErrInvalidArgument", err)
	}
	if _, err := ledger.Attach("credential-missing", "hmac", 1); !errors.Is(err, impl.ErrCredentialNotFound) {
		t.Fatalf("unknown credential error = %v, want ErrCredentialNotFound", err)
	}
	if kinds := ledger.Kinds("credential-a"); len(kinds) != 1 {
		t.Fatalf("Kinds() = %+v, want one version kind", kinds)
	}
}

func TestCommitRejectsDuplicateAndExhausted(t *testing.T) {
	ledger := newTestLedger()
	openCredential(t, ledger, "credential-a", 1, 10)
	attachKind(t, ledger, "credential-a", "hmac", 2)
	commitVersion(t, ledger, "credential-a", "hmac", 1, 5)
	if _, err := ledger.Commit("credential-a", "hmac", 1, 5); !errors.Is(err, impl.ErrBatchExists) {
		t.Fatalf("duplicate batch error = %v, want ErrBatchExists", err)
	}
	if _, err := ledger.Commit("credential-a", "hmac", 2, 1); !errors.Is(err, impl.ErrVersionExhausted) {
		t.Fatalf("exhausted budget error = %v, want ErrVersionExhausted", err)
	}
	if got := ledger.Spent("credential-a"); got != 10 {
		t.Fatalf("Spent() after rejections = %d, want 10", got)
	}
	if got := ledger.Outstanding("credential-a"); got != 1 {
		t.Fatalf("Outstanding() after rejections = %d, want 1", got)
	}
	if stats := ledger.Stats(); stats.Sealed != 1 || stats.Rejected == 0 {
		t.Fatalf("stats = %+v, want one seal and recorded rejections", stats)
	}
}

// Quotas.

func TestCredentialQuotaRejectsExtraCredential(t *testing.T) {
	limits := testCredentialLimits()
	limits.MaxCredentials = 2
	ledger := impl.NewCredentialVersionLedger(limits)
	openCredential(t, ledger, "credential-a", 1, 20)
	openCredential(t, ledger, "credential-b", 1, 20)
	if _, err := ledger.Open("credential-c", 1, 20); !errors.Is(err, impl.ErrCredentialCap) {
		t.Fatalf("credential over capacity error = %v, want ErrCredentialCap", err)
	}
	if got := len(ledger.CredentialIDs()); got != 2 {
		t.Fatalf("len(CredentialIDs()) = %d, want 2", got)
	}
}

func TestKindAndBatchQuotaRejectsExtra(t *testing.T) {
	limits := testCredentialLimits()
	limits.MaxKindsPerCredential = 2
	limits.MaxOutstandingBatch = 2
	ledger := impl.NewCredentialVersionLedger(limits)
	openCredential(t, ledger, "credential-a", 1, 100)
	attachKind(t, ledger, "credential-a", "hmac", 1)
	attachKind(t, ledger, "credential-a", "rsa", 1)
	if _, err := ledger.Attach("credential-a", "ed25519", 1); !errors.Is(err, impl.ErrKindCap) {
		t.Fatalf("kind over capacity error = %v, want ErrKindCap", err)
	}
	commitVersion(t, ledger, "credential-a", "hmac", 1, 1)
	commitVersion(t, ledger, "credential-a", "rsa", 2, 1)
	if _, err := ledger.Commit("credential-a", "hmac", 3, 1); !errors.Is(err, impl.ErrBatchCap) {
		t.Fatalf("batch over capacity error = %v, want ErrBatchCap", err)
	}
	if got := ledger.Outstanding("credential-a"); got != 2 {
		t.Fatalf("Outstanding() = %d, want 2", got)
	}
}

// Export and load.

func TestExportLoadRoundTripRestoresLedger(t *testing.T) {
	ledger := newTestLedger()
	openCredential(t, ledger, "credential-a", 1, 60)
	attachKind(t, ledger, "credential-a", "hmac", 2)
	commitVersion(t, ledger, "credential-a", "hmac", 5, 4)
	openCredential(t, ledger, "credential-b", 1, 30)
	attachKind(t, ledger, "credential-b", "rsa", 1)
	commitVersion(t, ledger, "credential-b", "rsa", 6, 3)
	if err := ledger.Rollback("credential-b", 6); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if err := ledger.Retire("credential-b"); err != nil {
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
	restored := impl.NewCredentialVersionLedger(testCredentialLimits())
	if err := restored.LoadLedger(snapshot); err != nil {
		t.Fatalf("LoadLedger failed: %v", err)
	}
	if got := restored.Limits(); got != testCredentialLimits() {
		t.Fatalf("restored Limits() = %+v, want %+v", got, testCredentialLimits())
	}
	if got := restored.Generation("credential-a"); got != 1 {
		t.Fatalf("restored Generation() = %d, want 1", got)
	}
	if got := restored.Version("credential-a"); got != 5 {
		t.Fatalf("restored Version() = %d, want 5", got)
	}
	if got := restored.Spent("credential-a"); got != 8 {
		t.Fatalf("restored Spent() = %d, want 8", got)
	}
	if batch, ok := restored.Batch("credential-a", 5); !ok || batch.Cost != 8 {
		t.Fatalf("restored Batch() = %+v/%v, want the eight-step version batch", batch, ok)
	}
	if tombstones := restored.Tombstones(); len(tombstones) != 1 || tombstones[0] != "credential-b" {
		t.Fatalf("restored Tombstones() = %+v, want [credential-b]", tombstones)
	}
	if stats := restored.Stats(); stats.Used != 8 || stats.Tombstones != 1 {
		t.Fatalf("restored stats = %+v, want eight used and one tombstone", stats)
	}
	commitVersion(t, restored, "credential-a", "hmac", 7, 2)
	if got := restored.Spent("credential-a"); got != 12 {
		t.Fatalf("Spent() after restore and commit = %d, want 12", got)
	}
}

func TestLoadLedgerRejectsMalformedAndKeepsState(t *testing.T) {
	ledger := newTestLedger()
	openCredential(t, ledger, "credential-a", 1, 40)
	attachKind(t, ledger, "credential-a", "hmac", 1)
	commitVersion(t, ledger, "credential-a", "hmac", 1, 2)
	if err := ledger.LoadLedger(impl.CredentialSnapshot{}); !errors.Is(err, impl.ErrBadSnapshot) {
		t.Fatalf("empty snapshot error = %v, want ErrBadSnapshot", err)
	}
	if got := ledger.Spent("credential-a"); got != 2 {
		t.Fatalf("Spent() after rejected load = %d, want 2", got)
	}
	if _, ok := ledger.Batch("credential-a", 1); !ok {
		t.Fatalf("Batch() missing after rejected load")
	}
	if got := len(ledger.CredentialIDs()); got != 1 {
		t.Fatalf("len(CredentialIDs()) after rejected load = %d, want 1", got)
	}
}

// Concurrency.

func TestConcurrentCommitDifferentBatches(t *testing.T) {
	ledger := newTestLedger()
	openCredential(t, ledger, "credential-a", 1, 1000)
	attachKind(t, ledger, "credential-a", "hmac", 1)
	const workers = 8
	var wg sync.WaitGroup
	errs := make([]error, workers)
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func(i int) {
			defer wg.Done()
			_, errs[i] = ledger.Commit("credential-a", "hmac", uint64(i+1), 1)
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("version batch %d failed: %v", i, err)
		}
	}
	if got := ledger.Spent("credential-a"); got != workers {
		t.Fatalf("Spent() = %d, want %d", got, workers)
	}
	if got := ledger.Version("credential-a"); got != workers+1 {
		t.Fatalf("Version() = %d, want %d", got, workers+1)
	}
	if got := ledger.Outstanding("credential-a"); got != workers {
		t.Fatalf("Outstanding() = %d, want %d", got, workers)
	}
	if stats := ledger.Stats(); stats.Sealed != workers {
		t.Fatalf("stats = %+v, want %d seals", stats, workers)
	}
	for i := 0; i < workers; i++ {
		if _, ok := ledger.Batch("credential-a", uint64(i+1)); !ok {
			t.Fatalf("version batch %d missing from the ledger", i+1)
		}
	}
}
