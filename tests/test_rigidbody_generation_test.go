package task

import (
	"errors"
	"sync"
	"testing"

	impl "gsb/batch70-go-game-rigidbody-generation"
)

func testLimits() impl.BodyLimits {
	return impl.BodyLimits{
		MaxBodies:        8,
		MaxShapesPerBody: 4,
		MaxVersionStep:   8,
		MaxMass:          1000,
		MaxTombstones:    8,
	}
}

func newTestBook() *impl.RigidbodyBook {
	return impl.NewRigidbodyBook(testLimits())
}

func openBody(t *testing.T, book *impl.RigidbodyBook, id string, generation uint64, mass int) impl.BodyView {
	t.Helper()
	view, err := book.Open(id, generation, mass)
	if err != nil {
		t.Fatalf("Open(%q, %d, %d) failed: %v", id, generation, mass, err)
	}
	return view
}

func attachShape(t *testing.T, book *impl.RigidbodyBook, body, shape string, version uint64) impl.ShapeView {
	t.Helper()
	view, err := book.Attach(body, shape, version)
	if err != nil {
		t.Fatalf("Attach(%q, %q, %d) failed: %v", body, shape, version, err)
	}
	return view
}

func advanceShape(t *testing.T, book *impl.RigidbodyBook, body, shape string, version uint64) impl.AdvanceView {
	t.Helper()
	view, err := book.Commit(body, shape, version)
	if err != nil {
		t.Fatalf("Commit(%q, %q, %d) failed: %v", body, shape, version, err)
	}
	return view
}

// Construction and limits.

func TestNewBookStartsEmptyAndRegistersBody(t *testing.T) {
	book := newTestBook()
	if got := len(book.BodyIDs()); got != 0 {
		t.Fatalf("len(BodyIDs()) = %d, want 0", got)
	}
	if got := book.Limits(); got != testLimits() {
		t.Fatalf("Limits() = %+v, want %+v", got, testLimits())
	}
	view := openBody(t, book, "body-a", 1, 40)
	if view.ID != "body-a" || view.Generation != 1 || view.Mass != 40 || view.Shapes != 0 || view.Version != 0 || view.Retired {
		t.Fatalf("body view = %+v, want generation 1 with a mass of 40", view)
	}
	if stats := book.Stats(); stats.Bodies != 1 || stats.Shapes != 0 || stats.Advances != 0 {
		t.Fatalf("stats = %+v, want one body without shapes", stats)
	}
}

func TestApplyLimitsReplacesAndReportsLimits(t *testing.T) {
	book := newTestBook()
	limits := impl.BodyLimits{
		MaxBodies:        3,
		MaxShapesPerBody: 2,
		MaxVersionStep:   4,
		MaxMass:          50,
		MaxTombstones:    2,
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
	openBody(t, book, "body-a", 1, 50)
	if view, ok := book.Body("body-a"); !ok || view.Mass != 50 {
		t.Fatalf("Body() = %+v/%v, want a body of mass 50", view, ok)
	}
}

func TestApplyLimitsRejectsInvalidAndKeepsOld(t *testing.T) {
	book := newTestBook()
	cases := []impl.BodyLimits{
		{MaxBodies: 0, MaxShapesPerBody: 2, MaxVersionStep: 4, MaxMass: 50, MaxTombstones: 2},
		{MaxBodies: 3, MaxShapesPerBody: 0, MaxVersionStep: 4, MaxMass: 50, MaxTombstones: 2},
		{MaxBodies: 3, MaxShapesPerBody: 2, MaxVersionStep: 0, MaxMass: 50, MaxTombstones: 2},
		{MaxBodies: 3, MaxShapesPerBody: 2, MaxVersionStep: 4, MaxMass: 0, MaxTombstones: 2},
		{MaxBodies: 3, MaxShapesPerBody: 2, MaxVersionStep: 4, MaxMass: 50, MaxTombstones: 0},
	}
	for i, limits := range cases {
		if _, err := book.ApplyLimits(limits); !errors.Is(err, impl.ErrInvalidArgument) {
			t.Fatalf("case %d: ApplyLimits error = %v, want ErrInvalidArgument", i, err)
		}
	}
	if got := book.Limits(); got != testLimits() {
		t.Fatalf("Limits() = %+v, want the original bounds", got)
	}
}

// Main lifecycle.

func TestOpenRegistersBodyGeneration(t *testing.T) {
	book := newTestBook()
	view := openBody(t, book, "body-a", 1, 70)
	if view.ID != "body-a" || view.Generation != 1 || view.Mass != 70 || view.Shapes != 0 || view.Version != 0 || view.Retired {
		t.Fatalf("body view = %+v, want generation 1 with a mass of 70", view)
	}
	if stored, ok := book.Body("body-a"); !ok || stored.Mass != 70 || stored.Generation != 1 {
		t.Fatalf("Body() = %+v/%v, want the registered body", stored, ok)
	}
	if ids := book.BodyIDs(); len(ids) != 1 || ids[0] != "body-a" {
		t.Fatalf("BodyIDs() = %+v, want [body-a]", ids)
	}
	if stats := book.Stats(); stats.Bodies != 1 || stats.Retired != 0 {
		t.Fatalf("stats = %+v, want one active body", stats)
	}
}

func TestOpenAdvancesGenerationAndClearsShapes(t *testing.T) {
	book := newTestBook()
	openBody(t, book, "body-a", 1, 30)
	attachShape(t, book, "body-a", "hull", 1)
	advanceShape(t, book, "body-a", "hull", 3)
	next := openBody(t, book, "body-a", 2, 45)
	if next.Generation != 2 || next.Mass != 45 || next.Shapes != 0 || next.Version != 0 || next.Retired {
		t.Fatalf("body view = %+v, want a clean generation 2 with a mass of 45", next)
	}
	if _, ok := book.Shape("body-a", "hull"); ok {
		t.Fatalf("Shape() still reports a shape of the old generation")
	}
	if found := book.Lookup("hull"); len(found) != 0 {
		t.Fatalf("Lookup(hull) = %+v, want the old shape removed from the index", found)
	}
	if stats := book.Stats(); stats.Shapes != 0 {
		t.Fatalf("stats = %+v, want a clean generation", stats)
	}
	attachShape(t, book, "body-a", "hull", 1)
	advanceShape(t, book, "body-a", "hull", 2)
	if shape, ok := book.Shape("body-a", "hull"); !ok || shape.Version != 2 || shape.Generation != 2 {
		t.Fatalf("Shape() = %+v/%v, want version 2 of generation 2", shape, ok)
	}
}

func TestAttachBindsShapeVersion(t *testing.T) {
	book := newTestBook()
	openBody(t, book, "body-a", 1, 20)
	shape := attachShape(t, book, "body-a", "hull", 1)
	if shape.Body != "body-a" || shape.Shape != "hull" || shape.Version != 1 || shape.Generation != 1 {
		t.Fatalf("shape view = %+v, want hull at version 1", shape)
	}
	if stored, ok := book.Shape("body-a", "hull"); !ok || stored.Version != 1 {
		t.Fatalf("Shape() = %+v/%v, want the attached shape", stored, ok)
	}
	if shapes := book.Shapes("body-a"); len(shapes) != 1 || shapes[0].Shape != "hull" {
		t.Fatalf("Shapes() = %+v, want one hull shape", shapes)
	}
	if view, ok := book.Body("body-a"); !ok || view.Shapes != 1 {
		t.Fatalf("Body() = %+v/%v, want one attached shape", view, ok)
	}
	if found := book.Lookup("hull"); len(found) != 1 || found[0] != "body-a" {
		t.Fatalf("Lookup(hull) = %+v, want [body-a]", found)
	}
	if stats := book.Stats(); stats.Shapes != 1 {
		t.Fatalf("stats = %+v, want one shape", stats)
	}
}

func TestCommitAdvancesShapeVersion(t *testing.T) {
	book := newTestBook()
	openBody(t, book, "body-a", 1, 20)
	attachShape(t, book, "body-a", "hull", 1)
	advance := advanceShape(t, book, "body-a", "hull", 4)
	if advance.Body != "body-a" || advance.Shape != "hull" || advance.From != 1 || advance.To != 4 || advance.Generation != 1 {
		t.Fatalf("advance view = %+v, want hull moving from 1 to 4", advance)
	}
	if shape, ok := book.Shape("body-a", "hull"); !ok || shape.Version != 4 {
		t.Fatalf("Shape() = %+v/%v, want version 4", shape, ok)
	}
	if view, ok := book.Body("body-a"); !ok || view.Version != 4 {
		t.Fatalf("Body() = %+v/%v, want version 4", view, ok)
	}
	if stats := book.Stats(); stats.Advances != 1 {
		t.Fatalf("stats = %+v, want one advance", stats)
	}
}

func TestRollbackRevertsAdvance(t *testing.T) {
	book := newTestBook()
	openBody(t, book, "body-a", 1, 20)
	attachShape(t, book, "body-a", "hull", 1)
	advanceShape(t, book, "body-a", "hull", 2)
	advanceShape(t, book, "body-a", "hull", 4)
	if err := book.Rollback("body-a", "hull", 4); err != nil {
		t.Fatalf("Rollback(4) failed: %v", err)
	}
	if shape, ok := book.Shape("body-a", "hull"); !ok || shape.Version != 2 {
		t.Fatalf("Shape() after rollback = %+v/%v, want version 2", shape, ok)
	}
	if err := book.Rollback("body-a", "hull", 2); err != nil {
		t.Fatalf("Rollback(2) failed: %v", err)
	}
	if shape, ok := book.Shape("body-a", "hull"); !ok || shape.Version != 1 {
		t.Fatalf("Shape() after the second rollback = %+v/%v, want version 1", shape, ok)
	}
	if view, ok := book.Body("body-a"); !ok || view.Version != 1 {
		t.Fatalf("Body() after rollback = %+v/%v, want version 1", view, ok)
	}
	if err := book.Rollback("body-a", "hull", 1); !errors.Is(err, impl.ErrAdvanceNotFound) {
		t.Fatalf("rollback of the initial version error = %v, want ErrAdvanceNotFound", err)
	}
	if stats := book.Stats(); stats.RolledBack != 2 || stats.Advances != 2 {
		t.Fatalf("stats = %+v, want two advances and two rollbacks", stats)
	}
}

func TestRetireWritesTombstoneAndPrune(t *testing.T) {
	book := newTestBook()
	openBody(t, book, "body-a", 1, 15)
	attachShape(t, book, "body-a", "hull", 1)
	advanceShape(t, book, "body-a", "hull", 2)
	if err := book.Retire("body-a"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if !book.Retired("body-a") {
		t.Fatalf("Retired() = false, want true")
	}
	if view, ok := book.Body("body-a"); !ok || !view.Retired || view.Shapes != 0 {
		t.Fatalf("Body() = %+v/%v, want a retired body without shapes", view, ok)
	}
	tombstone, ok := book.Tombstone("body-a")
	if !ok || tombstone.ID != "body-a" || tombstone.Generation != 1 || tombstone.Shapes != 1 || tombstone.Version != 2 {
		t.Fatalf("Tombstone() = %+v/%v, want one hull shape at version 2", tombstone, ok)
	}
	if found := book.Lookup("hull"); len(found) != 0 {
		t.Fatalf("Lookup(hull) = %+v, want retired bodies removed from the index", found)
	}
	if _, err := book.Commit("body-a", "hull", 3); !errors.Is(err, impl.ErrBodyRetired) {
		t.Fatalf("commit after retire error = %v, want ErrBodyRetired", err)
	}
	if err := book.Retire("body-a"); !errors.Is(err, impl.ErrBodyRetired) {
		t.Fatalf("second retire error = %v, want ErrBodyRetired", err)
	}
	for _, id := range []string{"body-b", "body-c"} {
		openBody(t, book, id, 1, 10)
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
	if _, ok := book.Tombstone("body-a"); ok {
		t.Fatalf("Tombstone() still reports the pruned body")
	}
	if got := book.PruneTombstones(0); got != 2 {
		t.Fatalf("PruneTombstones(0) = %d, want 2", got)
	}
}

func TestLookupUsesShapeIndex(t *testing.T) {
	book := newTestBook()
	openBody(t, book, "body-a", 1, 10)
	openBody(t, book, "body-b", 1, 20)
	attachShape(t, book, "body-a", "hull", 1)
	attachShape(t, book, "body-b", "hull", 1)
	attachShape(t, book, "body-b", "wheel", 1)
	if found := book.Lookup("hull"); len(found) != 2 {
		t.Fatalf("Lookup(hull) = %+v, want two bodies", found)
	}
	if found := book.Lookup("wheel"); len(found) != 1 || found[0] != "body-b" {
		t.Fatalf("Lookup(wheel) = %+v, want [body-b]", found)
	}
	if found := book.Lookup("missing"); len(found) != 0 {
		t.Fatalf("Lookup(missing) = %+v, want no body", found)
	}
}

// Rejections.

func TestOpenRejectsStaleAndDuplicateGeneration(t *testing.T) {
	book := newTestBook()
	openBody(t, book, "body-a", 1, 20)
	if _, err := book.Open("body-a", 1, 20); !errors.Is(err, impl.ErrBodyExists) {
		t.Fatalf("duplicate generation error = %v, want ErrBodyExists", err)
	}
	if _, err := book.Open("body-a", 0, 20); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero generation error = %v, want ErrInvalidArgument", err)
	}
	if _, err := book.Open("body-a", 2, 0); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero mass error = %v, want ErrInvalidArgument", err)
	}
	next := openBody(t, book, "body-a", 2, 30)
	if next.Generation != 2 || next.Mass != 30 {
		t.Fatalf("next generation = %+v, want generation 2 with a mass of 30", next)
	}
	if _, err := book.Open("body-a", 1, 20); !errors.Is(err, impl.ErrStaleGeneration) {
		t.Fatalf("stale generation error = %v, want ErrStaleGeneration", err)
	}
}

func TestAttachRejectsDuplicateAndUnknownBody(t *testing.T) {
	book := newTestBook()
	openBody(t, book, "body-a", 1, 20)
	attachShape(t, book, "body-a", "hull", 1)
	if _, err := book.Attach("body-a", "hull", 1); !errors.Is(err, impl.ErrShapeExists) {
		t.Fatalf("duplicate shape error = %v, want ErrShapeExists", err)
	}
	if _, err := book.Attach("body-a", "wheel", 0); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero version error = %v, want ErrInvalidArgument", err)
	}
	if _, err := book.Attach("body-missing", "hull", 1); !errors.Is(err, impl.ErrBodyNotFound) {
		t.Fatalf("unknown body error = %v, want ErrBodyNotFound", err)
	}
	if shapes := book.Shapes("body-a"); len(shapes) != 1 {
		t.Fatalf("Shapes() = %+v, want one shape", shapes)
	}
}

func TestCommitRejectsBadStepAndRetiredBody(t *testing.T) {
	book := newTestBook()
	openBody(t, book, "body-a", 1, 20)
	attachShape(t, book, "body-a", "hull", 1)
	if _, err := book.Commit("body-a", "hull", 1); !errors.Is(err, impl.ErrStaleVersion) {
		t.Fatalf("same version error = %v, want ErrStaleVersion", err)
	}
	if _, err := book.Commit("body-a", "hull", 10); !errors.Is(err, impl.ErrVersionStepTooBig) {
		t.Fatalf("oversize step error = %v, want ErrVersionStepTooBig", err)
	}
	advanceShape(t, book, "body-a", "hull", 2)
	if err := book.Retire("body-a"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if _, err := book.Commit("body-a", "hull", 3); !errors.Is(err, impl.ErrBodyRetired) {
		t.Fatalf("retired body error = %v, want ErrBodyRetired", err)
	}
	if got := book.Stats(); got.Rejected == 0 {
		t.Fatalf("stats = %+v, want recorded rejections", got)
	}
}

// Quotas.

func TestBodyQuotaRejectsExtraBody(t *testing.T) {
	limits := testLimits()
	limits.MaxBodies = 2
	book := impl.NewRigidbodyBook(limits)
	openBody(t, book, "body-a", 1, 10)
	openBody(t, book, "body-b", 1, 10)
	if _, err := book.Open("body-c", 1, 10); !errors.Is(err, impl.ErrBodyCap) {
		t.Fatalf("body over capacity error = %v, want ErrBodyCap", err)
	}
	if got := len(book.BodyIDs()); got != 2 {
		t.Fatalf("len(BodyIDs()) = %d, want 2", got)
	}
	if err := book.Retire("body-a"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	openBody(t, book, "body-d", 1, 10)
	if got := len(book.BodyIDs()); got != 2 {
		t.Fatalf("len(BodyIDs()) = %d, want 2 active bodies after a retirement", got)
	}
}

func TestShapeQuotaRejectsExtraShape(t *testing.T) {
	limits := testLimits()
	limits.MaxShapesPerBody = 2
	book := impl.NewRigidbodyBook(limits)
	openBody(t, book, "body-a", 1, 20)
	attachShape(t, book, "body-a", "hull", 1)
	attachShape(t, book, "body-a", "wheel", 1)
	if _, err := book.Attach("body-a", "fin", 1); !errors.Is(err, impl.ErrShapeCap) {
		t.Fatalf("shape over capacity error = %v, want ErrShapeCap", err)
	}
	if shapes := book.Shapes("body-a"); len(shapes) != 2 {
		t.Fatalf("Shapes() = %+v, want two shapes", shapes)
	}
}

// Export and load.

func TestExportLoadRoundTripRestoresBook(t *testing.T) {
	book := newTestBook()
	openBody(t, book, "body-a", 1, 25)
	attachShape(t, book, "body-a", "hull", 1)
	advanceShape(t, book, "body-a", "hull", 3)
	openBody(t, book, "body-b", 1, 35)
	attachShape(t, book, "body-b", "wheel", 1)
	advanceShape(t, book, "body-b", "wheel", 2)
	if err := book.Retire("body-b"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	snapshot, err := book.ExportBook()
	if err != nil {
		t.Fatalf("ExportBook failed: %v", err)
	}
	if got := book.EncodedSize(); got <= 0 {
		t.Fatalf("EncodedSize() = %d, want a positive byte count", got)
	}
	if got := book.CachedBytes(); got <= 0 {
		t.Fatalf("CachedBytes() = %d, want a positive byte count", got)
	}
	restored := impl.NewRigidbodyBook(testLimits())
	if err := restored.LoadBook(snapshot); err != nil {
		t.Fatalf("LoadBook failed: %v", err)
	}
	if got := restored.Limits(); got != testLimits() {
		t.Fatalf("restored Limits() = %+v, want %+v", got, testLimits())
	}
	if view, ok := restored.Body("body-a"); !ok || view.Generation != 1 || view.Mass != 25 || view.Shapes != 1 || view.Version != 3 {
		t.Fatalf("restored Body() = %+v/%v, want generation 1 with version 3", view, ok)
	}
	if shape, ok := restored.Shape("body-a", "hull"); !ok || shape.Version != 3 {
		t.Fatalf("restored Shape() = %+v/%v, want hull at version 3", shape, ok)
	}
	if view, ok := restored.Body("body-b"); !ok || !view.Retired {
		t.Fatalf("restored Body() = %+v/%v, want the retired body", view, ok)
	}
	if tombstone, ok := restored.Tombstone("body-b"); !ok || tombstone.Shapes != 1 || tombstone.Version != 2 {
		t.Fatalf("restored Tombstone() = %+v/%v, want one wheel shape at version 2", tombstone, ok)
	}
	if stats := restored.Stats(); stats.Bodies != 1 || stats.Shapes != 1 || stats.Advances != 2 || stats.Tombstones != 1 {
		t.Fatalf("restored stats = %+v, want one body, one shape, two advances and one tombstone", stats)
	}
	advanceShape(t, restored, "body-a", "hull", 4)
	if shape, ok := restored.Shape("body-a", "hull"); !ok || shape.Version != 4 {
		t.Fatalf("Shape() after restore and advance = %+v/%v, want version 4", shape, ok)
	}
}

func TestLoadBookRejectsMalformedAndKeepsState(t *testing.T) {
	book := newTestBook()
	openBody(t, book, "body-a", 1, 20)
	attachShape(t, book, "body-a", "hull", 1)
	advanceShape(t, book, "body-a", "hull", 2)
	if err := book.LoadBook(impl.BookSnapshot{}); !errors.Is(err, impl.ErrBadSnapshot) {
		t.Fatalf("empty snapshot error = %v, want ErrBadSnapshot", err)
	}
	if shape, ok := book.Shape("body-a", "hull"); !ok || shape.Version != 2 {
		t.Fatalf("Shape() after rejected load = %+v/%v, want version 2", shape, ok)
	}
	if view, ok := book.Body("body-a"); !ok || view.Shapes != 1 {
		t.Fatalf("Body() after rejected load = %+v/%v, want one shape", view, ok)
	}
	if got := len(book.BodyIDs()); got != 1 {
		t.Fatalf("len(BodyIDs()) after rejected load = %d, want 1", got)
	}
}

// Concurrency.

func TestConcurrentCommitDifferentShapes(t *testing.T) {
	limits := testLimits()
	limits.MaxShapesPerBody = 8
	book := impl.NewRigidbodyBook(limits)
	openBody(t, book, "body-a", 1, 40)
	const workers = 8
	shapes := make([]string, workers)
	for i := 0; i < workers; i++ {
		shapes[i] = shapeID(i)
		attachShape(t, book, "body-a", shapes[i], 1)
	}
	var wg sync.WaitGroup
	errs := make([]error, workers)
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func(i int) {
			defer wg.Done()
			_, errs[i] = book.Commit("body-a", shapes[i], 2)
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("shape %d advance failed: %v", i, err)
		}
	}
	for i := 0; i < workers; i++ {
		if shape, ok := book.Shape("body-a", shapes[i]); !ok || shape.Version != 2 {
			t.Fatalf("Shape(%q) = %+v/%v, want version 2", shapes[i], shape, ok)
		}
	}
	if stats := book.Stats(); stats.Advances != workers {
		t.Fatalf("stats = %+v, want %d advances", stats, workers)
	}
}

func shapeID(i int) string {
	return "shape-" + string(rune('a'+i))
}
