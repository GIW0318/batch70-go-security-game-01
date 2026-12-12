package task

import (
	"errors"
	"sync"
	"testing"

	impl "gsb/batch70-go-game-entity-snapshot-generation"
)

func testEntityLimits() impl.SnapshotLimits {
	return impl.SnapshotLimits{
		MaxEntities:          8,
		MaxSectionsPerEntity: 4,
		MaxVersionStep:       8,
		MaxSectionWeight:     12,
		MaxTombstones:        8,
	}
}

func newTestBook() *impl.EntitySnapshotBook {
	return impl.NewEntitySnapshotBook(testEntityLimits())
}

func openEntity(t *testing.T, book *impl.EntitySnapshotBook, id string, generation uint64) impl.EntityView {
	t.Helper()
	view, err := book.Open(id, generation)
	if err != nil {
		t.Fatalf("Open(%q, %d) failed: %v", id, generation, err)
	}
	return view
}

func attachSection(t *testing.T, book *impl.EntitySnapshotBook, entity, section string, weight int) impl.SectionView {
	t.Helper()
	view, err := book.Attach(entity, section, weight)
	if err != nil {
		t.Fatalf("Attach(%q, %q, %d) failed: %v", entity, section, weight, err)
	}
	return view
}

func commitVersion(t *testing.T, book *impl.EntitySnapshotBook, entity string, version uint64) impl.StepView {
	t.Helper()
	view, err := book.Commit(entity, version)
	if err != nil {
		t.Fatalf("Commit(%q, %d) failed: %v", entity, version, err)
	}
	return view
}

// Construction and limits.

func TestNewBookStartsEmptyAndRegistersEntity(t *testing.T) {
	book := newTestBook()
	if got := len(book.EntityIDs()); got != 0 {
		t.Fatalf("len(EntityIDs()) = %d, want 0", got)
	}
	if got := book.Limits(); got != testEntityLimits() {
		t.Fatalf("Limits() = %+v, want %+v", got, testEntityLimits())
	}
	view := openEntity(t, book, "entity-a", 1)
	if view.ID != "entity-a" || view.Generation != 1 || view.Version != 0 || view.Sections != 0 || view.Weight != 0 || view.Retired {
		t.Fatalf("entity view = %+v, want generation 1 without sections", view)
	}
	if stats := book.Stats(); stats.Entities != 1 || stats.Sections != 0 || stats.Steps != 0 {
		t.Fatalf("stats = %+v, want one entity without sections", stats)
	}
}

func TestApplyLimitsReplacesAndReportsLimits(t *testing.T) {
	book := newTestBook()
	limits := impl.SnapshotLimits{
		MaxEntities:          3,
		MaxSectionsPerEntity: 2,
		MaxVersionStep:       4,
		MaxSectionWeight:     6,
		MaxTombstones:        2,
	}
	applied, err := book.ApplyLimits(limits)
	if err != nil {
		t.Fatalf("ApplyLimits failed: %v", err)
	}
	if applied != limits {
		t.Fatalf("applied limits = %+v, want %+v", applied, limits)
	}
	if got := book.Limits(); got != limits {
		t.Fatalf("Limits() = %+v, want %+v", got, limits)
	}
	openEntity(t, book, "entity-a", 1)
	if view, ok := book.Entity("entity-a"); !ok || view.Generation != 1 {
		t.Fatalf("Entity() = %+v/%v, want the registered entity", view, ok)
	}
}

func TestApplyLimitsRejectsInvalidAndKeepsOld(t *testing.T) {
	book := newTestBook()
	cases := []impl.SnapshotLimits{
		{MaxEntities: 0, MaxSectionsPerEntity: 2, MaxVersionStep: 4, MaxSectionWeight: 6, MaxTombstones: 2},
		{MaxEntities: 3, MaxSectionsPerEntity: 0, MaxVersionStep: 4, MaxSectionWeight: 6, MaxTombstones: 2},
		{MaxEntities: 3, MaxSectionsPerEntity: 2, MaxVersionStep: 0, MaxSectionWeight: 6, MaxTombstones: 2},
		{MaxEntities: 3, MaxSectionsPerEntity: 2, MaxVersionStep: 4, MaxSectionWeight: 0, MaxTombstones: 2},
		{MaxEntities: 3, MaxSectionsPerEntity: 2, MaxVersionStep: 4, MaxSectionWeight: 6, MaxTombstones: 0},
	}
	for i, limits := range cases {
		if _, err := book.ApplyLimits(limits); !errors.Is(err, impl.ErrInvalidArgument) {
			t.Fatalf("case %d: ApplyLimits error = %v, want ErrInvalidArgument", i, err)
		}
	}
	if got := book.Limits(); got != testEntityLimits() {
		t.Fatalf("Limits() = %+v, want the original bounds", got)
	}
}

// Main lifecycle.

func TestOpenRegistersEntityGeneration(t *testing.T) {
	book := newTestBook()
	view := openEntity(t, book, "entity-a", 3)
	if view.ID != "entity-a" || view.Generation != 3 || view.Version != 0 || view.Sections != 0 || view.Retired {
		t.Fatalf("entity view = %+v, want generation 3 without sections", view)
	}
	openEntity(t, book, "entity-b", 1)
	ids := book.EntityIDs()
	if len(ids) != 2 || ids[0] != "entity-a" || ids[1] != "entity-b" {
		t.Fatalf("EntityIDs() = %v, want entity-a then entity-b", ids)
	}
	if got := book.Generation("entity-a"); got != 3 {
		t.Fatalf("Generation() = %d, want 3", got)
	}
	if got := book.Version("entity-a"); got != 0 {
		t.Fatalf("Version() = %d, want 0", got)
	}
	if stats := book.Stats(); stats.Entities != 2 || stats.Retired != 0 {
		t.Fatalf("stats = %+v, want two active entities", stats)
	}
}

func TestOpenAdvancesGenerationAndSupersedesOld(t *testing.T) {
	book := newTestBook()
	openEntity(t, book, "entity-a", 1)
	attachSection(t, book, "entity-a", "transform", 3)
	commitVersion(t, book, "entity-a", 4)
	next := openEntity(t, book, "entity-a", 2)
	if next.Generation != 2 || next.Version != 0 || next.Sections != 0 || next.Weight != 0 || next.Retired {
		t.Fatalf("entity view = %+v, want a clean generation 2", next)
	}
	if _, ok := book.Section("entity-a", "transform"); ok {
		t.Fatalf("Section() still reports a section of the superseded generation")
	}
	if got := book.SectionWeight("entity-a"); got != 0 {
		t.Fatalf("SectionWeight() = %d, want 0 after the generation advance", got)
	}
	tombstone, ok := book.Tombstone("entity-a", 1)
	if !ok || tombstone.Version != 4 || tombstone.Sections != 1 || tombstone.Weight != 3 {
		t.Fatalf("Tombstone() = %+v/%v, want the superseded generation with version 4", tombstone, ok)
	}
	attachSection(t, book, "entity-a", "transform", 2)
	commitVersion(t, book, "entity-a", 1)
	if section, ok := book.Section("entity-a", "transform"); !ok || section.Generation != 2 || section.Weight != 2 {
		t.Fatalf("Section() = %+v/%v, want a section of generation 2", section, ok)
	}
}

func TestAttachRegistersSnapshotSection(t *testing.T) {
	book := newTestBook()
	openEntity(t, book, "entity-a", 1)
	section := attachSection(t, book, "entity-a", "transform", 5)
	if section.Entity != "entity-a" || section.Section != "transform" || section.Weight != 5 || section.Generation != 1 {
		t.Fatalf("section view = %+v, want transform with weight 5", section)
	}
	if stored, ok := book.Section("entity-a", "transform"); !ok || stored.Weight != 5 {
		t.Fatalf("Section() = %+v/%v, want the attached section", stored, ok)
	}
	if sections := book.Sections("entity-a"); len(sections) != 1 || sections[0].Section != "transform" {
		t.Fatalf("Sections() = %+v, want one transform section", sections)
	}
	if got := book.SectionWeight("entity-a"); got != 5 {
		t.Fatalf("SectionWeight() = %d, want 5", got)
	}
	if view, ok := book.Entity("entity-a"); !ok || view.Sections != 1 || view.Weight != 5 {
		t.Fatalf("Entity() = %+v/%v, want one section of weight 5", view, ok)
	}
	if stats := book.Stats(); stats.Sections != 1 {
		t.Fatalf("stats = %+v, want one section", stats)
	}
}

func TestCommitAdvancesVersionAndRecordsStep(t *testing.T) {
	book := newTestBook()
	openEntity(t, book, "entity-a", 1)
	attachSection(t, book, "entity-a", "transform", 5)
	step := commitVersion(t, book, "entity-a", 4)
	if step.Entity != "entity-a" || step.From != 0 || step.To != 4 || step.Sections != 1 || step.Weight != 5 || step.Generation != 1 {
		t.Fatalf("step view = %+v, want transform weight 5 moving from 0 to 4", step)
	}
	if got := book.Version("entity-a"); got != 4 {
		t.Fatalf("Version() = %d, want 4", got)
	}
	if view, ok := book.Entity("entity-a"); !ok || view.Version != 4 {
		t.Fatalf("Entity() = %+v/%v, want version 4", view, ok)
	}
	if stored, ok := book.Step("entity-a", 4); !ok || stored.From != 0 || stored.To != 4 {
		t.Fatalf("Step() = %+v/%v, want the recorded step", stored, ok)
	}
	second := commitVersion(t, book, "entity-a", 6)
	if second.From != 4 || second.To != 6 {
		t.Fatalf("second step = %+v, want a step from 4 to 6", second)
	}
	if steps := book.Steps("entity-a"); len(steps) != 2 || steps[0].To != 4 || steps[1].To != 6 {
		t.Fatalf("Steps() = %+v, want two steps ending at 4 and 6", steps)
	}
	if stats := book.Stats(); stats.Steps != 2 {
		t.Fatalf("stats = %+v, want two steps", stats)
	}
}

func TestRollbackRevertsVersionStep(t *testing.T) {
	book := newTestBook()
	openEntity(t, book, "entity-a", 1)
	attachSection(t, book, "entity-a", "transform", 1)
	commitVersion(t, book, "entity-a", 2)
	commitVersion(t, book, "entity-a", 5)
	if err := book.Rollback("entity-a", 5); err != nil {
		t.Fatalf("Rollback(5) failed: %v", err)
	}
	if got := book.Version("entity-a"); got != 2 {
		t.Fatalf("Version() after rollback = %d, want 2", got)
	}
	if _, ok := book.Step("entity-a", 5); ok {
		t.Fatalf("Step(5) still reports the rolled back step")
	}
	if err := book.Rollback("entity-a", 2); err != nil {
		t.Fatalf("Rollback(2) failed: %v", err)
	}
	if got := book.Version("entity-a"); got != 0 {
		t.Fatalf("Version() after the second rollback = %d, want 0", got)
	}
	if err := book.Rollback("entity-a", 0); !errors.Is(err, impl.ErrStepNotFound) {
		t.Fatalf("rollback of the initial version error = %v, want ErrStepNotFound", err)
	}
	if stats := book.Stats(); stats.RolledBack != 2 || stats.Steps != 2 {
		t.Fatalf("stats = %+v, want two steps and two rollbacks", stats)
	}
}

func TestRetireWritesTombstoneAndPrune(t *testing.T) {
	book := newTestBook()
	openEntity(t, book, "entity-a", 1)
	attachSection(t, book, "entity-a", "transform", 2)
	commitVersion(t, book, "entity-a", 3)
	if err := book.Retire("entity-a"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if !book.Retired("entity-a") {
		t.Fatalf("Retired() = false, want true")
	}
	if view, ok := book.Entity("entity-a"); !ok || !view.Retired || view.Sections != 0 {
		t.Fatalf("Entity() = %+v/%v, want a retired entity without sections", view, ok)
	}
	tombstone, ok := book.Tombstone("entity-a", 1)
	if !ok || tombstone.ID != "entity-a" || tombstone.Version != 3 || tombstone.Sections != 1 || tombstone.Weight != 2 {
		t.Fatalf("Tombstone() = %+v/%v, want one transform section at version 3", tombstone, ok)
	}
	if _, ok := book.Section("entity-a", "transform"); ok {
		t.Fatalf("Section() still reports a section of the retired entity")
	}
	if _, err := book.Commit("entity-a", 5); !errors.Is(err, impl.ErrEntityRetired) {
		t.Fatalf("commit after retire error = %v, want ErrEntityRetired", err)
	}
	if err := book.Retire("entity-a"); !errors.Is(err, impl.ErrEntityRetired) {
		t.Fatalf("second retire error = %v, want ErrEntityRetired", err)
	}
	for _, id := range []string{"entity-b", "entity-c"} {
		openEntity(t, book, id, 1)
		if err := book.Retire(id); err != nil {
			t.Fatalf("Retire(%q) failed: %v", id, err)
		}
	}
	if got := len(book.Tombstones()); got != 3 {
		t.Fatalf("len(Tombstones()) = %d, want 3", got)
	}
	if got := book.PruneTombstones(2); got != 1 {
		t.Fatalf("PruneTombstones(2) = %d, want 1", got)
	}
	if got := len(book.Tombstones()); got != 2 {
		t.Fatalf("len(Tombstones()) = %d, want 2", got)
	}
	if _, ok := book.Tombstone("entity-a", 1); ok {
		t.Fatalf("Tombstone() still reports the pruned generation")
	}
	if got := book.PruneTombstones(0); got != 2 {
		t.Fatalf("PruneTombstones(0) = %d, want 2", got)
	}
}

// Rejections.

func TestOpenRejectsDuplicateAndStaleGeneration(t *testing.T) {
	book := newTestBook()
	if _, err := book.Open("", 1); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("empty identifier error = %v, want ErrInvalidArgument", err)
	}
	openEntity(t, book, "entity-a", 1)
	if _, err := book.Open("entity-a", 1); !errors.Is(err, impl.ErrEntityExists) {
		t.Fatalf("duplicate generation error = %v, want ErrEntityExists", err)
	}
	if _, err := book.Open("entity-a", 0); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero generation error = %v, want ErrInvalidArgument", err)
	}
	next := openEntity(t, book, "entity-a", 2)
	if next.Generation != 2 || next.Version != 0 {
		t.Fatalf("next generation = %+v, want a clean generation 2", next)
	}
	if _, err := book.Open("entity-a", 1); !errors.Is(err, impl.ErrStaleGeneration) {
		t.Fatalf("stale generation error = %v, want ErrStaleGeneration", err)
	}
	if stats := book.Stats(); stats.Rejected < 3 {
		t.Fatalf("stats = %+v, want at least three rejections", stats)
	}
}

func TestAttachRejectsDuplicateSectionAndBadWeight(t *testing.T) {
	book := newTestBook()
	openEntity(t, book, "entity-a", 1)
	attachSection(t, book, "entity-a", "transform", 2)
	if _, err := book.Attach("entity-a", "transform", 2); !errors.Is(err, impl.ErrSectionExists) {
		t.Fatalf("duplicate section error = %v, want ErrSectionExists", err)
	}
	for _, weight := range []int{0, -1, 13} {
		if _, err := book.Attach("entity-a", "collider", weight); !errors.Is(err, impl.ErrInvalidArgument) {
			t.Fatalf("weight %d error = %v, want ErrInvalidArgument", weight, err)
		}
	}
	if _, err := book.Attach("entity-missing", "transform", 1); !errors.Is(err, impl.ErrEntityNotFound) {
		t.Fatalf("unknown entity error = %v, want ErrEntityNotFound", err)
	}
	if sections := book.Sections("entity-a"); len(sections) != 1 {
		t.Fatalf("Sections() = %+v, want one section", sections)
	}
}

func TestCommitRejectsStaleVersionAndRetiredEntity(t *testing.T) {
	book := newTestBook()
	openEntity(t, book, "entity-a", 1)
	attachSection(t, book, "entity-a", "transform", 1)
	if _, err := book.Commit("entity-a", 0); !errors.Is(err, impl.ErrStaleVersion) {
		t.Fatalf("zero version error = %v, want ErrStaleVersion", err)
	}
	commitVersion(t, book, "entity-a", 2)
	if _, err := book.Commit("entity-a", 2); !errors.Is(err, impl.ErrStaleVersion) {
		t.Fatalf("same version error = %v, want ErrStaleVersion", err)
	}
	if _, err := book.Commit("entity-a", 12); !errors.Is(err, impl.ErrVersionStepTooBig) {
		t.Fatalf("oversize step error = %v, want ErrVersionStepTooBig", err)
	}
	if _, err := book.Commit("entity-missing", 1); !errors.Is(err, impl.ErrEntityNotFound) {
		t.Fatalf("unknown entity error = %v, want ErrEntityNotFound", err)
	}
	if err := book.Retire("entity-a"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if _, err := book.Commit("entity-a", 4); !errors.Is(err, impl.ErrEntityRetired) {
		t.Fatalf("retired entity error = %v, want ErrEntityRetired", err)
	}
	if got := book.Stats(); got.Rejected == 0 {
		t.Fatalf("stats = %+v, want recorded rejections", got)
	}
}

// Quotas.

func TestEntityAndSectionQuotaRejectExtra(t *testing.T) {
	limits := testEntityLimits()
	limits.MaxEntities = 2
	book := impl.NewEntitySnapshotBook(limits)
	openEntity(t, book, "entity-a", 1)
	openEntity(t, book, "entity-b", 1)
	if _, err := book.Open("entity-c", 1); !errors.Is(err, impl.ErrEntityCap) {
		t.Fatalf("entity over capacity error = %v, want ErrEntityCap", err)
	}
	if err := book.Retire("entity-a"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	openEntity(t, book, "entity-d", 1)
	if got := len(book.EntityIDs()); got != 2 {
		t.Fatalf("len(EntityIDs()) = %d, want 2 active entities", got)
	}
	sectionLimits := testEntityLimits()
	sectionLimits.MaxSectionsPerEntity = 2
	sectionBook := impl.NewEntitySnapshotBook(sectionLimits)
	openEntity(t, sectionBook, "entity-a", 1)
	attachSection(t, sectionBook, "entity-a", "transform", 1)
	attachSection(t, sectionBook, "entity-a", "collider", 1)
	if _, err := sectionBook.Attach("entity-a", "material", 1); !errors.Is(err, impl.ErrSectionCap) {
		t.Fatalf("section over capacity error = %v, want ErrSectionCap", err)
	}
	if sections := sectionBook.Sections("entity-a"); len(sections) != 2 {
		t.Fatalf("Sections() = %+v, want two sections", sections)
	}
}

// Export and load.

func TestExportLoadRoundTripRestoresBook(t *testing.T) {
	book := newTestBook()
	openEntity(t, book, "entity-a", 1)
	attachSection(t, book, "entity-a", "transform", 3)
	commitVersion(t, book, "entity-a", 4)
	openEntity(t, book, "entity-b", 1)
	attachSection(t, book, "entity-b", "collider", 2)
	commitVersion(t, book, "entity-b", 2)
	if err := book.Retire("entity-b"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	snapshot, err := book.ExportLedger()
	if err != nil {
		t.Fatalf("ExportLedger failed: %v", err)
	}
	if got := book.EncodedSize(); got <= 0 {
		t.Fatalf("EncodedSize() = %d, want a positive byte count", got)
	}
	if got := book.CachedBytes(); got <= 0 {
		t.Fatalf("CachedBytes() = %d, want a positive byte count", got)
	}
	restored := impl.NewEntitySnapshotBook(testEntityLimits())
	if err := restored.LoadLedger(snapshot); err != nil {
		t.Fatalf("LoadLedger failed: %v", err)
	}
	if got := restored.Limits(); got != testEntityLimits() {
		t.Fatalf("restored Limits() = %+v, want %+v", got, testEntityLimits())
	}
	if view, ok := restored.Entity("entity-a"); !ok || view.Generation != 1 || view.Version != 4 || view.Sections != 1 {
		t.Fatalf("restored Entity() = %+v/%v, want generation 1 at version 4", view, ok)
	}
	if section, ok := restored.Section("entity-a", "transform"); !ok || section.Weight != 3 || section.Generation != 1 {
		t.Fatalf("restored Section() = %+v/%v, want transform of weight 3", section, ok)
	}
	if view, ok := restored.Entity("entity-b"); !ok || !view.Retired {
		t.Fatalf("restored Entity() = %+v/%v, want the retired entity", view, ok)
	}
	if tombstone, ok := restored.Tombstone("entity-b", 1); !ok || tombstone.Version != 2 || tombstone.Sections != 1 {
		t.Fatalf("restored Tombstone() = %+v/%v, want one collider section at version 2", tombstone, ok)
	}
	if restored.Stats() != book.Stats() {
		t.Fatalf("restored stats = %+v, want %+v", restored.Stats(), book.Stats())
	}
	commitVersion(t, restored, "entity-a", 6)
	if got := restored.Version("entity-a"); got != 6 {
		t.Fatalf("Version() after restore and commit = %d, want 6", got)
	}
	if err := book.LoadLedger(impl.BookSnapshot{}); !errors.Is(err, impl.ErrBadSnapshot) {
		t.Fatalf("empty snapshot error = %v, want ErrBadSnapshot", err)
	}
	if got := book.Version("entity-a"); got != 4 {
		t.Fatalf("Version() after rejected load = %d, want 4", got)
	}
}

// Concurrency.

func TestConcurrentCommitDifferentEntities(t *testing.T) {
	limits := testEntityLimits()
	limits.MaxEntities = 8
	book := impl.NewEntitySnapshotBook(limits)
	const workers = 8
	ids := make([]string, workers)
	for i := 0; i < workers; i++ {
		ids[i] = entityID(i)
		openEntity(t, book, ids[i], 1)
		attachSection(t, book, ids[i], "transform", 1)
	}
	var wg sync.WaitGroup
	errs := make([]error, workers)
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func(i int) {
			defer wg.Done()
			_, errs[i] = book.Commit(ids[i], 2)
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("entity %d commit failed: %v", i, err)
		}
	}
	for i := 0; i < workers; i++ {
		if got := book.Version(ids[i]); got != 2 {
			t.Fatalf("Version(%q) = %d, want 2", ids[i], got)
		}
	}
	if stats := book.Stats(); stats.Steps != workers {
		t.Fatalf("stats = %+v, want %d steps", stats, workers)
	}
}

func entityID(i int) string {
	return "entity-" + string(rune('a'+i))
}
