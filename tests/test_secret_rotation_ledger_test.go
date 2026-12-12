package task

import (
	"errors"
	"fmt"
	"sync"
	"testing"

	impl "gsb/batch70-go-security-secret-rotation-ledger"
)

func testRotationLimits() impl.RotationLimits {
	return impl.RotationLimits{
		MaxSecrets:              8,
		MaxVersionsPerSecret:    8,
		MaxGenerationsPerSecret: 6,
		MaxRewrapQueue:          4,
		MaxComparisons:          8,
		MaxBytesPerSecret:       4096,
	}
}

func openTestSecret(t *testing.T, l *impl.SecretRotationLedger, id string) impl.Secret {
	t.Helper()
	secret, err := l.OpenSecret(id)
	if err != nil {
		t.Fatalf("OpenSecret(%q) failed: %v", id, err)
	}
	return secret
}

func attachTestVersion(t *testing.T, l *impl.SecretRotationLedger, secretID, versionID string, wrappedBytes int64) impl.VersionRef {
	t.Helper()
	ref, err := l.AttachVersion(secretID, versionID, wrappedBytes)
	if err != nil {
		t.Fatalf("AttachVersion(%q) failed: %v", versionID, err)
	}
	return ref
}

func commitTestVersion(t *testing.T, l *impl.SecretRotationLedger, versionID string) impl.VersionRef {
	t.Helper()
	ref, err := l.CommitVersion(versionID)
	if err != nil {
		t.Fatalf("CommitVersion(%q) failed: %v", versionID, err)
	}
	return ref
}

func TestNewLedgerStartsEmpty(t *testing.T) {
	l := impl.NewSecretRotationLedger(testRotationLimits())
	if got := l.Limits(); got != testRotationLimits() {
		t.Fatalf("Limits() = %+v, want the construction bounds", got)
	}
	if count := l.VersionCount(); count != 0 {
		t.Fatalf("VersionCount = %d, want 0", count)
	}
	secret := openTestSecret(t, l, "secret-1")
	if secret.ID != "secret-1" || secret.State != impl.SecretActive ||
		secret.Generation != 1 || secret.Versions != 0 || secret.Pending != 0 ||
		secret.PendingRewraps != 0 || secret.Bytes != 0 {
		t.Fatalf("secret = %+v, want an empty active secret at generation 1", secret)
	}
	if view, ok := l.SecretView("secret-1"); !ok || view.Generation != 1 {
		t.Fatalf("SecretView = %+v/%v, want the registered secret", view, ok)
	}
	if stats := l.Stats(); stats.Secrets != 1 || stats.Generations != 1 || stats.Versions != 0 {
		t.Fatalf("stats = %+v, want one secret and one generation", stats)
	}
}

func TestApplyLimitsReplacesBounds(t *testing.T) {
	l := impl.NewSecretRotationLedger(testRotationLimits())
	cfg := testRotationLimits()
	cfg.MaxSecrets = 5
	cfg.MaxBytesPerSecret = 8192
	if err := l.ApplyLimits(cfg); err != nil {
		t.Fatalf("ApplyLimits failed: %v", err)
	}
	if got := l.Limits(); got != cfg {
		t.Fatalf("Limits() = %+v, want %+v", got, cfg)
	}
	for i := 0; i < 3; i++ {
		openTestSecret(t, l, fmt.Sprintf("secret-%d", i))
	}
	if stats := l.Stats(); stats.Secrets != 3 {
		t.Fatalf("stats = %+v, want three secrets", stats)
	}
}

func TestRejectInvalidLimitsAndInput(t *testing.T) {
	l := impl.NewSecretRotationLedger(testRotationLimits())
	bad := testRotationLimits()
	bad.MaxSecrets = 0
	if err := l.ApplyLimits(bad); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero secret limit error = %v, want ErrInvalidArgument", err)
	}
	bad = testRotationLimits()
	bad.MaxComparisons = 0
	if err := l.ApplyLimits(bad); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero comparison budget error = %v, want ErrInvalidArgument", err)
	}
	if _, err := l.OpenSecret(""); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("empty secret id error = %v, want ErrInvalidArgument", err)
	}
	openTestSecret(t, l, "secret-1")
	if _, err := l.AttachVersion("secret-1", "", 10); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("empty version id error = %v, want ErrInvalidArgument", err)
	}
	if _, err := l.AttachVersion("secret-1", "version-1", 0); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero wrapped bytes error = %v, want ErrInvalidArgument", err)
	}
	if _, err := l.AttachVersion("ghost", "version-1", 10); !errors.Is(err, impl.ErrSecretNotFound) {
		t.Fatalf("unknown secret error = %v, want ErrSecretNotFound", err)
	}
	if got := l.Limits(); got != testRotationLimits() {
		t.Fatalf("Limits() = %+v, want the original bounds", got)
	}
}

func TestOpenSecretStartsFirstGeneration(t *testing.T) {
	l := impl.NewSecretRotationLedger(testRotationLimits())
	secret := openTestSecret(t, l, "secret-1")
	if secret.ID != "secret-1" || secret.State != impl.SecretActive || secret.Generation != 1 {
		t.Fatalf("secret = %+v, want an active secret at generation 1", secret)
	}
	gen, ok := l.GenerationView("secret-1", 1)
	if !ok || gen.SecretID != "secret-1" || gen.Number != 1 || gen.State != impl.GenerationOpen {
		t.Fatalf("GenerationView = %+v/%v, want the open first generation", gen, ok)
	}
	if _, ok := l.GenerationView("secret-1", 2); ok {
		t.Fatalf("GenerationView reported an unopened generation")
	}
	if stats := l.Stats(); stats.Secrets != 1 || stats.Generations != 1 || stats.Tombstones != 0 {
		t.Fatalf("stats = %+v, want one secret and no tombstones", stats)
	}
}

func TestOpenGenerationQueuesRewrap(t *testing.T) {
	l := impl.NewSecretRotationLedger(testRotationLimits())
	openTestSecret(t, l, "secret-1")
	attachTestVersion(t, l, "secret-1", "version-1", 100)
	commitTestVersion(t, l, "version-1")
	gen, err := l.OpenGeneration("secret-1")
	if err != nil {
		t.Fatalf("OpenGeneration failed: %v", err)
	}
	if gen.Number != 2 || gen.State != impl.GenerationOpen {
		t.Fatalf("generation = %+v, want open generation 2", gen)
	}
	secret, ok := l.SecretView("secret-1")
	if !ok || secret.Generation != 2 || secret.PendingRewraps != 1 {
		t.Fatalf("secret = %+v/%v, want generation 2 with one queued rewrap", secret, ok)
	}
	old, ok := l.GenerationView("secret-1", 1)
	if !ok || old.PendingRewraps != 1 {
		t.Fatalf("old generation = %+v/%v, want one pending rewrap", old, ok)
	}
	jobs, err := l.PendingRewraps("secret-1")
	if err != nil || len(jobs) != 1 {
		t.Fatalf("PendingRewraps = %+v/%v, want one job", jobs, err)
	}
	if jobs[0].FromGeneration != 1 || jobs[0].ToGeneration != 2 || jobs[0].Versions != 1 || jobs[0].State != impl.RewrapOpen {
		t.Fatalf("job = %+v, want generation 1 to 2 with one version", jobs[0])
	}
	if stats := l.Stats(); stats.RewrapsPending != 1 {
		t.Fatalf("stats = %+v, want one pending rewrap", stats)
	}
}

func TestCommitGenerationMigratesVersions(t *testing.T) {
	l := impl.NewSecretRotationLedger(testRotationLimits())
	openTestSecret(t, l, "secret-1")
	attachTestVersion(t, l, "secret-1", "version-1", 100)
	commitTestVersion(t, l, "version-1")
	if _, err := l.OpenGeneration("secret-1"); err != nil {
		t.Fatalf("OpenGeneration failed: %v", err)
	}
	gen, err := l.CommitGeneration("secret-1", 1)
	if err != nil {
		t.Fatalf("CommitGeneration failed: %v", err)
	}
	if gen.State != impl.GenerationDone || gen.PendingRewraps != 0 {
		t.Fatalf("generation = %+v, want the rewrapped state without pending jobs", gen)
	}
	version, ok := l.VersionView("version-1")
	if !ok || version.Generation != 2 {
		t.Fatalf("version = %+v/%v, want the migrated generation 2", version, ok)
	}
	jobs, err := l.PendingRewraps("secret-1")
	if err != nil || len(jobs) != 0 {
		t.Fatalf("PendingRewraps = %+v/%v, want no queued job", jobs, err)
	}
	secret, _ := l.SecretView("secret-1")
	if secret.PendingRewraps != 0 {
		t.Fatalf("secret = %+v, want no pending rewrap", secret)
	}
	retired, err := l.RetireGeneration("secret-1", 1)
	if err != nil {
		t.Fatalf("RetireGeneration failed: %v", err)
	}
	if retired.State != impl.GenerationGone {
		t.Fatalf("generation = %+v, want the retired tombstone", retired)
	}
	if stats := l.Stats(); stats.Tombstones != 1 {
		t.Fatalf("stats = %+v, want one tombstone", stats)
	}
}

func TestAttachAndCommitVersionChargesBytes(t *testing.T) {
	l := impl.NewSecretRotationLedger(testRotationLimits())
	openTestSecret(t, l, "secret-1")
	ref := attachTestVersion(t, l, "secret-1", "version-1", 100)
	if ref.ID != "version-1" || ref.SecretID != "secret-1" || ref.Generation != 1 ||
		ref.Bytes != 100 || ref.State != impl.VersionPending {
		t.Fatalf("version = %+v, want a pending generation 1 reference", ref)
	}
	secret, _ := l.SecretView("secret-1")
	if secret.Pending != 1 || secret.Versions != 0 || secret.Bytes != 100 {
		t.Fatalf("secret = %+v, want one pending version with 100 bytes", secret)
	}
	committed := commitTestVersion(t, l, "version-1")
	if committed.State != impl.VersionLive {
		t.Fatalf("version = %+v, want the committed state", committed)
	}
	secret, _ = l.SecretView("secret-1")
	if secret.Pending != 0 || secret.Versions != 1 || secret.Bytes != 100 {
		t.Fatalf("secret = %+v, want one committed version with 100 bytes", secret)
	}
	if count := l.VersionCount(); count != 1 {
		t.Fatalf("VersionCount = %d, want 1", count)
	}
	if stats := l.Stats(); stats.Versions != 1 || stats.Bytes != 100 || stats.PendingVersions != 0 {
		t.Fatalf("stats = %+v, want one version and 100 bytes", stats)
	}
}

func TestRollbackVersionReleasesPending(t *testing.T) {
	l := impl.NewSecretRotationLedger(testRotationLimits())
	openTestSecret(t, l, "secret-1")
	attachTestVersion(t, l, "secret-1", "version-1", 100)
	rolled, err := l.RollbackVersion("version-1")
	if err != nil {
		t.Fatalf("RollbackVersion failed: %v", err)
	}
	if rolled.State != impl.VersionUndone || rolled.Bytes != 100 {
		t.Fatalf("version = %+v, want the rolled-back reference", rolled)
	}
	secret, _ := l.SecretView("secret-1")
	if secret.Pending != 0 || secret.Versions != 0 || secret.Bytes != 0 {
		t.Fatalf("secret = %+v, want no pending version and no bytes", secret)
	}
	if _, ok := l.VersionView("version-1"); ok {
		t.Fatalf("VersionView reported a rolled-back version")
	}
	if count := l.VersionCount(); count != 0 {
		t.Fatalf("VersionCount = %d, want 0", count)
	}
	if stats := l.Stats(); stats.PendingVersions != 0 || stats.Versions != 0 || stats.Bytes != 0 {
		t.Fatalf("stats = %+v, want no retained version", stats)
	}
}

func TestRejectDuplicateSecretAndVersion(t *testing.T) {
	l := impl.NewSecretRotationLedger(testRotationLimits())
	openTestSecret(t, l, "secret-1")
	if _, err := l.OpenSecret("secret-1"); !errors.Is(err, impl.ErrSecretExists) {
		t.Fatalf("duplicate secret error = %v, want ErrSecretExists", err)
	}
	attachTestVersion(t, l, "secret-1", "version-1", 10)
	if _, err := l.AttachVersion("secret-1", "version-1", 20); !errors.Is(err, impl.ErrVersionExists) {
		t.Fatalf("duplicate version error = %v, want ErrVersionExists", err)
	}
	secret, _ := l.SecretView("secret-1")
	if secret.Pending != 1 || secret.Bytes != 10 {
		t.Fatalf("secret = %+v, want one pending version with 10 bytes", secret)
	}
	if stats := l.Stats(); stats.Rejected != 2 {
		t.Fatalf("stats = %+v, want two rejected operations", stats)
	}
}

func TestRejectRetiredSecretOperations(t *testing.T) {
	l := impl.NewSecretRotationLedger(testRotationLimits())
	openTestSecret(t, l, "secret-1")
	attachTestVersion(t, l, "secret-1", "version-1", 10)
	commitTestVersion(t, l, "version-1")
	retired, err := l.RetireSecret("secret-1")
	if err != nil {
		t.Fatalf("RetireSecret failed: %v", err)
	}
	if retired.State != impl.SecretRetired {
		t.Fatalf("secret = %+v, want the retired state", retired)
	}
	if _, err := l.RetireSecret("secret-1"); !errors.Is(err, impl.ErrSecretRetired) {
		t.Fatalf("second retire error = %v, want ErrSecretRetired", err)
	}
	if _, err := l.OpenGeneration("secret-1"); !errors.Is(err, impl.ErrSecretRetired) {
		t.Fatalf("advance of retired secret error = %v, want ErrSecretRetired", err)
	}
	if _, err := l.AttachVersion("secret-1", "version-2", 10); !errors.Is(err, impl.ErrSecretRetired) {
		t.Fatalf("attach to retired secret error = %v, want ErrSecretRetired", err)
	}
	if view, ok := l.VersionView("version-1"); !ok || view.State != impl.VersionLive {
		t.Fatalf("version = %+v/%v, want the committed reference intact", view, ok)
	}
}

func TestRejectUncommittedAdvanceAndDoubleCommit(t *testing.T) {
	l := impl.NewSecretRotationLedger(testRotationLimits())
	openTestSecret(t, l, "secret-1")
	attachTestVersion(t, l, "secret-1", "version-1", 10)
	if _, err := l.OpenGeneration("secret-1"); !errors.Is(err, impl.ErrPendingVersion) {
		t.Fatalf("advance with pending version error = %v, want ErrPendingVersion", err)
	}
	commitTestVersion(t, l, "version-1")
	if _, err := l.CommitVersion("version-1"); !errors.Is(err, impl.ErrVersionCommitted) {
		t.Fatalf("double commit error = %v, want ErrVersionCommitted", err)
	}
	if _, err := l.RollbackVersion("version-1"); !errors.Is(err, impl.ErrVersionCommitted) {
		t.Fatalf("rollback of committed version error = %v, want ErrVersionCommitted", err)
	}
	secret, _ := l.SecretView("secret-1")
	if secret.Generation != 1 || secret.Versions != 1 {
		t.Fatalf("secret = %+v, want the original generation with one version", secret)
	}
}

func TestRejectRetireGenerationBeforeRewrap(t *testing.T) {
	l := impl.NewSecretRotationLedger(testRotationLimits())
	openTestSecret(t, l, "secret-1")
	attachTestVersion(t, l, "secret-1", "version-1", 10)
	commitTestVersion(t, l, "version-1")
	if _, err := l.OpenGeneration("secret-1"); err != nil {
		t.Fatalf("OpenGeneration failed: %v", err)
	}
	if _, err := l.RetireGeneration("secret-1", 1); !errors.Is(err, impl.ErrPendingRewraps) {
		t.Fatalf("retire before rewrap error = %v, want ErrPendingRewraps", err)
	}
	if _, err := l.RetireGeneration("secret-1", 2); !errors.Is(err, impl.ErrGenerationCurrent) {
		t.Fatalf("retire current generation error = %v, want ErrGenerationCurrent", err)
	}
	if _, err := l.RetireGeneration("secret-1", 9); !errors.Is(err, impl.ErrGenerationNotFound) {
		t.Fatalf("retire unknown generation error = %v, want ErrGenerationNotFound", err)
	}
	if stats := l.Stats(); stats.Tombstones != 0 {
		t.Fatalf("stats = %+v, want no tombstone", stats)
	}
}

func TestSecretCapEnforced(t *testing.T) {
	cfg := testRotationLimits()
	cfg.MaxSecrets = 2
	l := impl.NewSecretRotationLedger(cfg)
	openTestSecret(t, l, "secret-0")
	openTestSecret(t, l, "secret-1")
	if _, err := l.OpenSecret("secret-2"); !errors.Is(err, impl.ErrSecretCap) {
		t.Fatalf("secret over capacity error = %v, want ErrSecretCap", err)
	}
	if stats := l.Stats(); stats.Secrets != 2 {
		t.Fatalf("stats = %+v, want two secrets", stats)
	}
}

func TestVersionCapAndGenerationCap(t *testing.T) {
	versionCfg := testRotationLimits()
	versionCfg.MaxVersionsPerSecret = 2
	versionLedger := impl.NewSecretRotationLedger(versionCfg)
	openTestSecret(t, versionLedger, "secret-1")
	for i := 0; i < 2; i++ {
		id := fmt.Sprintf("version-%d", i)
		attachTestVersion(t, versionLedger, "secret-1", id, 10)
		commitTestVersion(t, versionLedger, id)
	}
	if _, err := versionLedger.AttachVersion("secret-1", "version-2", 10); !errors.Is(err, impl.ErrVersionCap) {
		t.Fatalf("version over capacity error = %v, want ErrVersionCap", err)
	}

	generationCfg := testRotationLimits()
	generationCfg.MaxGenerationsPerSecret = 3
	generationLedger := impl.NewSecretRotationLedger(generationCfg)
	openTestSecret(t, generationLedger, "secret-1")
	if _, err := generationLedger.OpenGeneration("secret-1"); err != nil {
		t.Fatalf("first OpenGeneration failed: %v", err)
	}
	if _, err := generationLedger.OpenGeneration("secret-1"); err != nil {
		t.Fatalf("second OpenGeneration failed: %v", err)
	}
	if _, err := generationLedger.OpenGeneration("secret-1"); !errors.Is(err, impl.ErrGenerationCap) {
		t.Fatalf("generation over capacity error = %v, want ErrGenerationCap", err)
	}
}

func TestRewrapQueueCapAndByteQuota(t *testing.T) {
	queueCfg := testRotationLimits()
	queueCfg.MaxRewrapQueue = 1
	queueLedger := impl.NewSecretRotationLedger(queueCfg)
	openTestSecret(t, queueLedger, "secret-1")
	attachTestVersion(t, queueLedger, "secret-1", "version-1", 10)
	commitTestVersion(t, queueLedger, "version-1")
	if _, err := queueLedger.OpenGeneration("secret-1"); err != nil {
		t.Fatalf("first OpenGeneration failed: %v", err)
	}
	if _, err := queueLedger.OpenGeneration("secret-1"); !errors.Is(err, impl.ErrRewrapQueueCap) {
		t.Fatalf("rewrap queue over capacity error = %v, want ErrRewrapQueueCap", err)
	}

	byteCfg := testRotationLimits()
	byteCfg.MaxBytesPerSecret = 150
	byteLedger := impl.NewSecretRotationLedger(byteCfg)
	openTestSecret(t, byteLedger, "secret-1")
	attachTestVersion(t, byteLedger, "secret-1", "version-1", 100)
	commitTestVersion(t, byteLedger, "version-1")
	if _, err := byteLedger.AttachVersion("secret-1", "version-2", 60); !errors.Is(err, impl.ErrByteQuota) {
		t.Fatalf("byte over quota error = %v, want ErrByteQuota", err)
	}
	secret, _ := byteLedger.SecretView("secret-1")
	if secret.Bytes != 100 || secret.Versions != 1 {
		t.Fatalf("secret = %+v, want one version with 100 bytes", secret)
	}
}

func TestExportLoadPreservesGenerationsAndVersions(t *testing.T) {
	l := impl.NewSecretRotationLedger(testRotationLimits())
	openTestSecret(t, l, "secret-1")
	attachTestVersion(t, l, "secret-1", "version-1", 100)
	commitTestVersion(t, l, "version-1")
	if _, err := l.OpenGeneration("secret-1"); err != nil {
		t.Fatalf("OpenGeneration failed: %v", err)
	}
	attachTestVersion(t, l, "secret-1", "version-2", 50)
	commitTestVersion(t, l, "version-2")
	openTestSecret(t, l, "secret-2")
	attachTestVersion(t, l, "secret-2", "version-3", 30)
	commitTestVersion(t, l, "version-3")
	data, err := l.ExportLedger()
	if err != nil {
		t.Fatalf("ExportLedger failed: %v", err)
	}
	restored := impl.NewSecretRotationLedger(testRotationLimits())
	if err := restored.LoadLedger(data); err != nil {
		t.Fatalf("LoadLedger failed: %v", err)
	}
	secret, ok := restored.SecretView("secret-1")
	if !ok || secret.Generation != 2 || secret.Versions != 2 || secret.Bytes != 150 || secret.PendingRewraps != 1 {
		t.Fatalf("secret = %+v/%v, want the exported generation and versions", secret, ok)
	}
	if view, ok := restored.VersionView("version-1"); !ok || view.Generation != 1 {
		t.Fatalf("version = %+v/%v, want the pre-migration generation 1", view, ok)
	}
	jobs, err := restored.PendingRewraps("secret-1")
	if err != nil || len(jobs) != 1 || jobs[0].Versions != 1 {
		t.Fatalf("PendingRewraps = %+v/%v, want the exported job", jobs, err)
	}
	if _, err := restored.CommitGeneration("secret-1", 1); err != nil {
		t.Fatalf("CommitGeneration after load failed: %v", err)
	}
	if view, ok := restored.VersionView("version-1"); !ok || view.Generation != 2 {
		t.Fatalf("version = %+v/%v, want the migrated generation 2", view, ok)
	}
	if _, err := restored.RetireGeneration("secret-1", 1); err != nil {
		t.Fatalf("RetireGeneration after load failed: %v", err)
	}
	if stats := restored.Stats(); stats.Tombstones != 1 || stats.Versions != 3 {
		t.Fatalf("stats = %+v, want one tombstone and three versions", stats)
	}
	if err := restored.LoadLedger([]byte("{bad")); !errors.Is(err, impl.ErrBadSnapshot) {
		t.Fatalf("bad export error = %v, want ErrBadSnapshot", err)
	}
	if secret, ok := restored.SecretView("secret-1"); !ok || secret.Versions != 2 {
		t.Fatalf("secret after rejected load = %+v/%v, want the loaded state", secret, ok)
	}
}

func TestLoadRejectsMalformedSnapshot(t *testing.T) {
	l := impl.NewSecretRotationLedger(testRotationLimits())
	openTestSecret(t, l, "secret-1")
	attachTestVersion(t, l, "secret-1", "version-1", 10)
	commitTestVersion(t, l, "version-1")
	if err := l.LoadLedger([]byte("not-json")); !errors.Is(err, impl.ErrBadSnapshot) {
		t.Fatalf("malformed snapshot error = %v, want ErrBadSnapshot", err)
	}
	if secret, ok := l.SecretView("secret-1"); !ok || secret.Versions != 1 {
		t.Fatalf("secret after rejected load = %+v/%v, want the original state", secret, ok)
	}
	if count := l.VersionCount(); count != 1 {
		t.Fatalf("VersionCount = %d, want 1", count)
	}
}

func TestConcurrentDistinctSecretsAdvance(t *testing.T) {
	l := impl.NewSecretRotationLedger(testRotationLimits())
	const workers = 8
	var wg sync.WaitGroup
	errs := make([]error, workers)
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func(i int) {
			defer wg.Done()
			secretID := fmt.Sprintf("secret-%02d", i)
			versionID := fmt.Sprintf("version-%02d", i)
			if _, err := l.OpenSecret(secretID); err != nil {
				errs[i] = err
				return
			}
			if _, err := l.AttachVersion(secretID, versionID, 10); err != nil {
				errs[i] = err
				return
			}
			_, errs[i] = l.CommitVersion(versionID)
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("worker %d failed: %v", i, err)
		}
	}
	if stats := l.Stats(); stats.Secrets != workers || stats.Versions != workers || stats.Bytes != workers*10 {
		t.Fatalf("stats = %+v, want %d secrets and versions", stats, workers)
	}
	if count := l.VersionCount(); count != workers {
		t.Fatalf("VersionCount = %d, want %d", count, workers)
	}
}
