package task

import (
	"errors"
	"sync"
	"testing"

	impl "gsb/batch70-go-infra-schema-registry-generation"
)

func testRegistryLimits() impl.RegistryLimits {
	return impl.RegistryLimits{
		MaxSubjects:          8,
		MaxSchemasPerSubject: 4,
		MaxBytesPerSubject:   1000,
		MaxBatchSize:         64,
		MaxOutstandingBatch:  16,
		MaxTombstones:        8,
	}
}

func newTestRegistry() *impl.SchemaRegistryIndex {
	return impl.NewSchemaRegistryIndex(testRegistryLimits())
}

func openRegistrySubject(t *testing.T, registry *impl.SchemaRegistryIndex, id string, generation uint64, budget int) impl.SubjectView {
	t.Helper()
	view, err := registry.Open(id, generation, budget)
	if err != nil {
		t.Fatalf("Open(%q, %d, %d) failed: %v", id, generation, budget, err)
	}
	return view
}

func attachSchema(t *testing.T, registry *impl.SchemaRegistryIndex, id, schema string, size int) impl.SchemaView {
	t.Helper()
	view, err := registry.Attach(id, schema, size)
	if err != nil {
		t.Fatalf("Attach(%q, %q, %d) failed: %v", id, schema, size, err)
	}
	return view
}

func commitRevisions(t *testing.T, registry *impl.SchemaRegistryIndex, id, schema string, batch uint64, revisions uint64) impl.RevisionView {
	t.Helper()
	sealed, err := registry.Commit(id, schema, batch, revisions)
	if err != nil {
		t.Fatalf("Commit(%q, %q, %d, %d) failed: %v", id, schema, batch, revisions, err)
	}
	return sealed
}

// Construction and limits.

func TestNewIndexStartsEmptyAndOpensSubject(t *testing.T) {
	registry := newTestRegistry()
	if got := len(registry.SubjectIDs()); got != 0 {
		t.Fatalf("len(SubjectIDs()) = %d, want 0", got)
	}
	if got := registry.Used("subject-a"); got != 0 {
		t.Fatalf("Used() = %d, want 0", got)
	}
	view := openRegistrySubject(t, registry, "subject-a", 1, 40)
	if view.ID != "subject-a" || view.Generation != 1 || view.Version != 0 || view.Budget != 40 || view.Used != 0 || view.Schemas != 0 || view.Retired {
		t.Fatalf("subject view = %+v, want generation 1 with a budget of 40", view)
	}
	if stored, ok := registry.Subject("subject-a"); !ok || stored.Budget != 40 || stored.Version != 0 {
		t.Fatalf("Subject() = %+v/%v, want the registered subject", stored, ok)
	}
	if got := registry.Generation("subject-a"); got != 1 {
		t.Fatalf("Generation() = %d, want 1", got)
	}
	if got := registry.Remaining("subject-a"); got != 40 {
		t.Fatalf("Remaining() = %d, want 40", got)
	}
	if stats := registry.Stats(); stats.Subjects != 1 || stats.Used != 0 || stats.Version != 0 {
		t.Fatalf("stats = %+v, want one subject with no revisions", stats)
	}
}

func TestApplyLimitsReplacesAndRejectsInvalid(t *testing.T) {
	registry := newTestRegistry()
	limits := impl.RegistryLimits{
		MaxSubjects:          3,
		MaxSchemasPerSubject: 2,
		MaxBytesPerSubject:   50,
		MaxBatchSize:         8,
		MaxOutstandingBatch:  4,
		MaxTombstones:        2,
	}
	applied, err := registry.ApplyLimits(limits)
	if err != nil {
		t.Fatalf("ApplyLimits failed: %v", err)
	}
	if applied != limits {
		t.Fatalf("applied limits = %+v, want %+v", applied, limits)
	}
	if got := registry.Limits(); got != limits {
		t.Fatalf("Limits() = %+v, want %+v", got, limits)
	}
	cases := []impl.RegistryLimits{
		{MaxSubjects: 0, MaxSchemasPerSubject: 2, MaxBytesPerSubject: 50, MaxBatchSize: 8, MaxOutstandingBatch: 4, MaxTombstones: 2},
		{MaxSubjects: 3, MaxSchemasPerSubject: 0, MaxBytesPerSubject: 50, MaxBatchSize: 8, MaxOutstandingBatch: 4, MaxTombstones: 2},
		{MaxSubjects: 3, MaxSchemasPerSubject: 2, MaxBytesPerSubject: 0, MaxBatchSize: 8, MaxOutstandingBatch: 4, MaxTombstones: 2},
		{MaxSubjects: 3, MaxSchemasPerSubject: 2, MaxBytesPerSubject: 50, MaxBatchSize: 0, MaxOutstandingBatch: 4, MaxTombstones: 2},
		{MaxSubjects: 3, MaxSchemasPerSubject: 2, MaxBytesPerSubject: 50, MaxBatchSize: 8, MaxOutstandingBatch: 0, MaxTombstones: 2},
		{MaxSubjects: 3, MaxSchemasPerSubject: 2, MaxBytesPerSubject: 50, MaxBatchSize: 8, MaxOutstandingBatch: 4, MaxTombstones: 0},
	}
	for i, invalid := range cases {
		if _, err := registry.ApplyLimits(invalid); !errors.Is(err, impl.ErrInvalidArgument) {
			t.Fatalf("case %d: ApplyLimits error = %v, want ErrInvalidArgument", i, err)
		}
	}
	if got := registry.Limits(); got != limits {
		t.Fatalf("Limits() = %+v, want the accepted bounds", got)
	}
}

// Main lifecycle.

func TestAttachRegistersSchemaSize(t *testing.T) {
	registry := newTestRegistry()
	openRegistrySubject(t, registry, "subject-a", 1, 60)
	view := attachSchema(t, registry, "subject-a", "order-created", 3)
	if view.Subject != "subject-a" || view.Schema != "order-created" || view.Size != 3 || view.Generation != 1 {
		t.Fatalf("schema = %+v, want order-created with three bytes", view)
	}
	if stored, ok := registry.Schema("subject-a", "order-created"); !ok || stored.Size != 3 {
		t.Fatalf("Schema() = %+v/%v, want the registered schema", stored, ok)
	}
	if schemas := registry.Schemas("subject-a"); len(schemas) != 1 || schemas[0].Schema != "order-created" {
		t.Fatalf("Schemas() = %+v, want one order-created schema", schemas)
	}
	if got := registry.Used("subject-a"); got != 3 {
		t.Fatalf("Used() = %d, want the three reserved bytes", got)
	}
	if got := registry.Remaining("subject-a"); got != 57 {
		t.Fatalf("Remaining() = %d, want 57", got)
	}
	if stats := registry.Stats(); stats.Schemas != 1 || stats.Used != 3 {
		t.Fatalf("stats = %+v, want one schema reserving three bytes", stats)
	}
}

func TestCommitAdvancesVersionAndConsumesBudget(t *testing.T) {
	registry := newTestRegistry()
	openRegistrySubject(t, registry, "subject-a", 1, 100)
	attachSchema(t, registry, "subject-a", "order-created", 3)
	sealed := commitRevisions(t, registry, "subject-a", "order-created", 7, 5)
	if sealed.Subject != "subject-a" || sealed.Schema != "order-created" || sealed.Batch != 7 || sealed.Revisions != 5 || sealed.Cost != 15 || sealed.Version != 5 || sealed.Generation != 1 {
		t.Fatalf("revision = %+v, want five revisions costing 15 at version 5", sealed)
	}
	if got := registry.Version("subject-a"); got != 5 {
		t.Fatalf("Version() = %d, want 5", got)
	}
	if got := registry.Used("subject-a"); got != 18 {
		t.Fatalf("Used() = %d, want 18", got)
	}
	if got := registry.Remaining("subject-a"); got != 82 {
		t.Fatalf("Remaining() = %d, want 82", got)
	}
	if stored, ok := registry.Revision("subject-a", 7); !ok || stored.Cost != 15 || stored.Version != 5 {
		t.Fatalf("Revision() = %+v/%v, want the committed batch", stored, ok)
	}
	if revisions := registry.Revisions("subject-a"); len(revisions) != 1 || revisions[0].Batch != 7 {
		t.Fatalf("Revisions() = %+v, want batch 7", revisions)
	}
	if stats := registry.Stats(); stats.Committed != 1 || stats.Used != 18 || stats.Version != 5 {
		t.Fatalf("stats = %+v, want one commit at version 5", stats)
	}
}

func TestRollbackRestoresVersionAndBudget(t *testing.T) {
	registry := newTestRegistry()
	openRegistrySubject(t, registry, "subject-a", 1, 100)
	attachSchema(t, registry, "subject-a", "order-created", 2)
	commitRevisions(t, registry, "subject-a", "order-created", 4, 6)
	if got := registry.Version("subject-a"); got != 6 {
		t.Fatalf("Version() = %d, want 6", got)
	}
	if err := registry.Rollback("subject-a", 4); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if got := registry.Version("subject-a"); got != 0 {
		t.Fatalf("Version() = %d, want 0 after the rollback", got)
	}
	if _, ok := registry.Revision("subject-a", 4); ok {
		t.Fatalf("Revision() still reports the rolled back batch")
	}
	if got := registry.Used("subject-a"); got != 2 {
		t.Fatalf("Used() = %d, want the two reserved bytes", got)
	}
	if got := registry.Remaining("subject-a"); got != 98 {
		t.Fatalf("Remaining() = %d, want 98", got)
	}
	if stats := registry.Stats(); stats.RolledBack != 1 || stats.Committed != 1 {
		t.Fatalf("stats = %+v, want one rollback after one commit", stats)
	}
}

// Rejections.

func TestOpenRejectsStaleAndDuplicateGeneration(t *testing.T) {
	registry := newTestRegistry()
	openRegistrySubject(t, registry, "subject-a", 1, 50)
	if _, err := registry.Open("subject-a", 1, 50); !errors.Is(err, impl.ErrSubjectExists) {
		t.Fatalf("duplicate generation error = %v, want ErrSubjectExists", err)
	}
	if _, err := registry.Open("subject-a", 0, 50); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero generation error = %v, want ErrInvalidArgument", err)
	}
	next := openRegistrySubject(t, registry, "subject-a", 2, 60)
	if next.Generation != 2 {
		t.Fatalf("next generation = %d, want 2", next.Generation)
	}
	if _, err := registry.Open("subject-a", 1, 50); !errors.Is(err, impl.ErrStaleGeneration) {
		t.Fatalf("stale generation error = %v, want ErrStaleGeneration", err)
	}
}

func TestAttachRejectsDuplicateAndZeroSize(t *testing.T) {
	registry := newTestRegistry()
	openRegistrySubject(t, registry, "subject-a", 1, 60)
	attachSchema(t, registry, "subject-a", "order-created", 2)
	if _, err := registry.Attach("subject-a", "order-created", 2); !errors.Is(err, impl.ErrSchemaExists) {
		t.Fatalf("duplicate schema error = %v, want ErrSchemaExists", err)
	}
	if _, err := registry.Attach("subject-a", "order-updated", 0); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero size error = %v, want ErrInvalidArgument", err)
	}
	if _, err := registry.Attach("subject-missing", "order-created", 1); !errors.Is(err, impl.ErrSubjectNotFound) {
		t.Fatalf("unknown subject error = %v, want ErrSubjectNotFound", err)
	}
	if schemas := registry.Schemas("subject-a"); len(schemas) != 1 {
		t.Fatalf("Schemas() = %+v, want one schema", schemas)
	}
}

func TestCommitRejectsDuplicateAndExhausted(t *testing.T) {
	limits := testRegistryLimits()
	limits.MaxBatchSize = 4
	registry := impl.NewSchemaRegistryIndex(limits)
	openRegistrySubject(t, registry, "subject-a", 1, 10)
	attachSchema(t, registry, "subject-a", "order-created", 2)
	if _, err := registry.Commit("subject-a", "order-created", 1, 5); !errors.Is(err, impl.ErrBatchTooLarge) {
		t.Fatalf("oversized batch error = %v, want ErrBatchTooLarge", err)
	}
	if _, err := registry.Commit("subject-a", "order-created", 1, 0); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero revisions error = %v, want ErrInvalidArgument", err)
	}
	commitRevisions(t, registry, "subject-a", "order-created", 1, 4)
	if _, err := registry.Commit("subject-a", "order-created", 1, 4); !errors.Is(err, impl.ErrBatchExists) {
		t.Fatalf("duplicate batch error = %v, want ErrBatchExists", err)
	}
	if _, err := registry.Commit("subject-a", "order-created", 2, 1); !errors.Is(err, impl.ErrByteBudget) {
		t.Fatalf("exhausted byte budget error = %v, want ErrByteBudget", err)
	}
	if got := registry.Used("subject-a"); got != 10 {
		t.Fatalf("Used() after rejections = %d, want 10", got)
	}
	if got := registry.Version("subject-a"); got != 4 {
		t.Fatalf("Version() after rejections = %d, want 4", got)
	}
	if stats := registry.Stats(); stats.Committed != 1 || stats.Rejected == 0 {
		t.Fatalf("stats = %+v, want one commit and recorded rejections", stats)
	}
}

// Quotas.

func TestSubjectQuotaRejectsExtraSubject(t *testing.T) {
	limits := testRegistryLimits()
	limits.MaxSubjects = 2
	registry := impl.NewSchemaRegistryIndex(limits)
	openRegistrySubject(t, registry, "subject-a", 1, 20)
	openRegistrySubject(t, registry, "subject-b", 1, 20)
	if _, err := registry.Open("subject-c", 1, 20); !errors.Is(err, impl.ErrSubjectCap) {
		t.Fatalf("subject over capacity error = %v, want ErrSubjectCap", err)
	}
	if got := len(registry.SubjectIDs()); got != 2 {
		t.Fatalf("len(SubjectIDs()) = %d, want 2", got)
	}
}

func TestSchemaAndBatchQuotaRejectsExtra(t *testing.T) {
	limits := testRegistryLimits()
	limits.MaxSchemasPerSubject = 2
	limits.MaxOutstandingBatch = 2
	registry := impl.NewSchemaRegistryIndex(limits)
	openRegistrySubject(t, registry, "subject-a", 1, 100)
	attachSchema(t, registry, "subject-a", "order-created", 1)
	attachSchema(t, registry, "subject-a", "order-updated", 1)
	if _, err := registry.Attach("subject-a", "order-cancelled", 1); !errors.Is(err, impl.ErrSchemaCap) {
		t.Fatalf("schema over capacity error = %v, want ErrSchemaCap", err)
	}
	commitRevisions(t, registry, "subject-a", "order-created", 1, 1)
	commitRevisions(t, registry, "subject-a", "order-updated", 2, 1)
	if _, err := registry.Commit("subject-a", "order-created", 3, 1); !errors.Is(err, impl.ErrBatchCap) {
		t.Fatalf("batch over capacity error = %v, want ErrBatchCap", err)
	}
	if stats := registry.Stats(); stats.Committed != 2 {
		t.Fatalf("stats = %+v, want two committed batches", stats)
	}
}

// Concurrency.

func TestConcurrentCommitDifferentBatches(t *testing.T) {
	registry := newTestRegistry()
	openRegistrySubject(t, registry, "subject-a", 1, 1000)
	attachSchema(t, registry, "subject-a", "order-created", 1)
	const workers = 8
	var wg sync.WaitGroup
	errs := make([]error, workers)
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func(i int) {
			defer wg.Done()
			_, errs[i] = registry.Commit("subject-a", "order-created", uint64(i+1), 1)
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("batch %d failed: %v", i, err)
		}
	}
	if got := registry.Used("subject-a"); got != 9 {
		t.Fatalf("Used() = %d, want 9", got)
	}
	if got := registry.Version("subject-a"); got != workers {
		t.Fatalf("Version() = %d, want %d", got, workers)
	}
	if got := registry.Remaining("subject-a"); got != 991 {
		t.Fatalf("Remaining() = %d, want 991", got)
	}
	if stats := registry.Stats(); stats.Committed != workers {
		t.Fatalf("stats = %+v, want %d commits", stats, workers)
	}
}

// Generation, tombstone, export and load.

func TestOpenNextGenerationClearsOutstanding(t *testing.T) {
	registry := newTestRegistry()
	openRegistrySubject(t, registry, "subject-a", 1, 50)
	attachSchema(t, registry, "subject-a", "order-created", 1)
	commitRevisions(t, registry, "subject-a", "order-created", 1, 5)
	commitRevisions(t, registry, "subject-a", "order-created", 2, 5)
	if got := registry.Used("subject-a"); got != 11 {
		t.Fatalf("Used() = %d, want 11", got)
	}
	next := openRegistrySubject(t, registry, "subject-a", 2, 80)
	if next.Generation != 2 || next.Budget != 80 || next.Used != 1 || next.Schemas != 1 || next.Version != 0 {
		t.Fatalf("subject view = %+v, want generation 2 with a budget of 80 and a fresh version", next)
	}
	if got := registry.Used("subject-a"); got != 1 {
		t.Fatalf("Used() after the switch = %d, want the surviving reservation", got)
	}
	if got := registry.Version("subject-a"); got != 0 {
		t.Fatalf("Version() after the switch = %d, want 0", got)
	}
	if got := registry.Remaining("subject-a"); got != 79 {
		t.Fatalf("Remaining() after the switch = %d, want 79", got)
	}
	if schemas := registry.Schemas("subject-a"); len(schemas) != 1 {
		t.Fatalf("Schemas() = %+v, want the schema to survive the switch", schemas)
	}
	commitRevisions(t, registry, "subject-a", "order-created", 3, 3)
	if got := registry.Version("subject-a"); got != 3 {
		t.Fatalf("Version() = %d, want 3", got)
	}
}

func TestRetireWritesTombstoneAndPrune(t *testing.T) {
	registry := newTestRegistry()
	openRegistrySubject(t, registry, "subject-a", 1, 20)
	attachSchema(t, registry, "subject-a", "order-created", 1)
	commitRevisions(t, registry, "subject-a", "order-created", 1, 2)
	if err := registry.Retire("subject-a"); !errors.Is(err, impl.ErrRegistryBusy) {
		t.Fatalf("retire with committed batches error = %v, want ErrRegistryBusy", err)
	}
	if err := registry.Rollback("subject-a", 1); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if err := registry.Retire("subject-a"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if !registry.Retired("subject-a") {
		t.Fatalf("Retired() = false, want true")
	}
	if view, ok := registry.Subject("subject-a"); !ok || !view.Retired {
		t.Fatalf("Subject() = %+v/%v, want a retired subject", view, ok)
	}
	tombstone, ok := registry.Tombstone("subject-a")
	if !ok || tombstone.ID != "subject-a" || tombstone.Generation != 1 || tombstone.Version != 0 || tombstone.Used != 0 {
		t.Fatalf("Tombstone() = %+v/%v, want a clean tombstone of generation 1", tombstone, ok)
	}
	if got := len(registry.Tombstones()); got != 1 {
		t.Fatalf("len(Tombstones()) = %d, want 1", got)
	}
	if _, err := registry.Commit("subject-a", "order-created", 2, 1); !errors.Is(err, impl.ErrSubjectRetired) {
		t.Fatalf("commit after retire error = %v, want ErrSubjectRetired", err)
	}
	for _, id := range []string{"subject-b", "subject-c"} {
		openRegistrySubject(t, registry, id, 1, 20)
		if err := registry.Retire(id); err != nil {
			t.Fatalf("Retire(%q) failed: %v", id, err)
		}
	}
	if got := len(registry.Tombstones()); got != 3 {
		t.Fatalf("len(Tombstones()) = %d, want 3", got)
	}
	if got := registry.PruneTombstones(2); got != 1 {
		t.Fatalf("PruneTombstones(2) = %d, want 1", got)
	}
	if got := len(registry.Tombstones()); got != 2 {
		t.Fatalf("len(Tombstones()) = %d, want 2", got)
	}
	if _, ok := registry.Tombstone("subject-a"); ok {
		t.Fatalf("Tombstone() still reports the pruned subject")
	}
	if got := registry.PruneTombstones(0); got != 2 {
		t.Fatalf("PruneTombstones(0) = %d, want 2", got)
	}
	if got := len(registry.Tombstones()); got != 0 {
		t.Fatalf("len(Tombstones()) = %d, want 0", got)
	}
}

func TestExportLoadRoundTripRestoresIndex(t *testing.T) {
	registry := newTestRegistry()
	openRegistrySubject(t, registry, "subject-a", 1, 60)
	attachSchema(t, registry, "subject-a", "order-created", 2)
	commitRevisions(t, registry, "subject-a", "order-created", 5, 4)
	openRegistrySubject(t, registry, "subject-b", 1, 30)
	attachSchema(t, registry, "subject-b", "order-updated", 1)
	commitRevisions(t, registry, "subject-b", "order-updated", 6, 3)
	if err := registry.Rollback("subject-b", 6); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if err := registry.Retire("subject-b"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	snapshot, err := registry.ExportLedger()
	if err != nil {
		t.Fatalf("ExportLedger failed: %v", err)
	}
	restored := impl.NewSchemaRegistryIndex(testRegistryLimits())
	if err := restored.LoadLedger(snapshot); err != nil {
		t.Fatalf("LoadLedger failed: %v", err)
	}
	if got := restored.Limits(); got != testRegistryLimits() {
		t.Fatalf("restored Limits() = %+v, want %+v", got, testRegistryLimits())
	}
	if got := restored.Generation("subject-a"); got != 1 {
		t.Fatalf("restored Generation() = %d, want 1", got)
	}
	if got := restored.Version("subject-a"); got != 4 {
		t.Fatalf("restored Version() = %d, want 4", got)
	}
	if got := restored.Used("subject-a"); got != 10 {
		t.Fatalf("restored Used() = %d, want 10", got)
	}
	if got := restored.Remaining("subject-a"); got != 50 {
		t.Fatalf("restored Remaining() = %d, want 50", got)
	}
	if revision, ok := restored.Revision("subject-a", 5); !ok || revision.Cost != 8 || revision.Version != 4 {
		t.Fatalf("restored Revision() = %+v/%v, want the eight-byte batch at version 4", revision, ok)
	}
	if tombstones := restored.Tombstones(); len(tombstones) != 1 || tombstones[0] != "subject-b" {
		t.Fatalf("restored Tombstones() = %+v, want [subject-b]", tombstones)
	}
	if stats := restored.Stats(); stats.Used != 10 || stats.Version != 4 || stats.Tombstones != 1 {
		t.Fatalf("restored stats = %+v, want ten bytes at version 4 with one tombstone", stats)
	}
	commitRevisions(t, restored, "subject-a", "order-created", 7, 2)
	if got := restored.Version("subject-a"); got != 6 {
		t.Fatalf("Version() after restore and commit = %d, want 6", got)
	}
}

func TestLoadLedgerRejectsMalformedAndKeepsState(t *testing.T) {
	registry := newTestRegistry()
	openRegistrySubject(t, registry, "subject-a", 1, 40)
	attachSchema(t, registry, "subject-a", "order-created", 1)
	commitRevisions(t, registry, "subject-a", "order-created", 1, 2)
	if err := registry.LoadLedger(impl.SchemaSnapshot{}); !errors.Is(err, impl.ErrBadSnapshot) {
		t.Fatalf("empty snapshot error = %v, want ErrBadSnapshot", err)
	}
	if got := registry.Used("subject-a"); got != 3 {
		t.Fatalf("Used() after rejected load = %d, want 3", got)
	}
	if got := registry.Version("subject-a"); got != 2 {
		t.Fatalf("Version() after rejected load = %d, want 2", got)
	}
	if got := len(registry.SubjectIDs()); got != 1 {
		t.Fatalf("len(SubjectIDs()) after rejected load = %d, want 1", got)
	}
}
