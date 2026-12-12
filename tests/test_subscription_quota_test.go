package task

import (
	"errors"
	"sync"
	"testing"

	impl "gsb/batch70-go-infra-subscription-quota"
)

func testSubscriptionLimits() impl.SubscriptionLimits {
	return impl.SubscriptionLimits{
		MaxSubjects:                8,
		MaxSubscriptionsPerSubject: 4,
		MaxQuotaPerSubject:         1000,
		MaxBatchSize:               64,
		MaxOutstandingBatch:        16,
		MaxTombstones:              8,
	}
}

func newTestBook() *impl.SubscriptionQuotaBook {
	return impl.NewSubscriptionQuotaBook(testSubscriptionLimits())
}

func openSubject(t *testing.T, book *impl.SubscriptionQuotaBook, id string, generation uint64, quota int) impl.SubjectView {
	t.Helper()
	view, err := book.Open(id, generation, quota)
	if err != nil {
		t.Fatalf("Open(%q, %d, %d) failed: %v", id, generation, quota, err)
	}
	return view
}

func attachSubscription(t *testing.T, book *impl.SubscriptionQuotaBook, id, subscription string, units int) impl.SubscriptionView {
	t.Helper()
	view, err := book.Attach(id, subscription, units)
	if err != nil {
		t.Fatalf("Attach(%q, %q, %d) failed: %v", id, subscription, units, err)
	}
	return view
}

func commitDispatch(t *testing.T, book *impl.SubscriptionQuotaBook, id, subscription string, batch uint64, count int) impl.DispatchView {
	t.Helper()
	sealed, err := book.Commit(id, subscription, batch, count)
	if err != nil {
		t.Fatalf("Commit(%q, %q, %d, %d) failed: %v", id, subscription, batch, count, err)
	}
	return sealed
}

// Construction and limits.

func TestNewBookStartsEmptyAndOpensSubject(t *testing.T) {
	book := newTestBook()
	if got := len(book.SubjectIDs()); got != 0 {
		t.Fatalf("len(SubjectIDs()) = %d, want 0", got)
	}
	if got := book.Used("subject-a"); got != 0 {
		t.Fatalf("Used() = %d, want 0", got)
	}
	view := openSubject(t, book, "subject-a", 1, 40)
	if view.ID != "subject-a" || view.Generation != 1 || view.Quota != 40 || view.Used != 0 || view.Subscriptions != 0 || view.Retired {
		t.Fatalf("subject view = %+v, want generation 1 with a quota of 40", view)
	}
	if got := book.Generation("subject-a"); got != 1 {
		t.Fatalf("Generation() = %d, want 1", got)
	}
	if got := book.Remaining("subject-a"); got != 40 {
		t.Fatalf("Remaining() = %d, want 40", got)
	}
	if stats := book.Stats(); stats.Subjects != 1 || stats.Used != 0 || stats.Committed != 0 {
		t.Fatalf("stats = %+v, want one subject with no dispatches", stats)
	}
}

func TestApplyLimitsReplacesAndRejectsInvalid(t *testing.T) {
	book := newTestBook()
	limits := impl.SubscriptionLimits{
		MaxSubjects:                3,
		MaxSubscriptionsPerSubject: 2,
		MaxQuotaPerSubject:         50,
		MaxBatchSize:               8,
		MaxOutstandingBatch:        4,
		MaxTombstones:              2,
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
	cases := []impl.SubscriptionLimits{
		{MaxSubjects: 0, MaxSubscriptionsPerSubject: 2, MaxQuotaPerSubject: 50, MaxBatchSize: 8, MaxOutstandingBatch: 4, MaxTombstones: 2},
		{MaxSubjects: 3, MaxSubscriptionsPerSubject: 0, MaxQuotaPerSubject: 50, MaxBatchSize: 8, MaxOutstandingBatch: 4, MaxTombstones: 2},
		{MaxSubjects: 3, MaxSubscriptionsPerSubject: 2, MaxQuotaPerSubject: 0, MaxBatchSize: 8, MaxOutstandingBatch: 4, MaxTombstones: 2},
		{MaxSubjects: 3, MaxSubscriptionsPerSubject: 2, MaxQuotaPerSubject: 50, MaxBatchSize: 0, MaxOutstandingBatch: 4, MaxTombstones: 2},
		{MaxSubjects: 3, MaxSubscriptionsPerSubject: 2, MaxQuotaPerSubject: 50, MaxBatchSize: 8, MaxOutstandingBatch: 0, MaxTombstones: 2},
		{MaxSubjects: 3, MaxSubscriptionsPerSubject: 2, MaxQuotaPerSubject: 50, MaxBatchSize: 8, MaxOutstandingBatch: 4, MaxTombstones: 0},
	}
	for i, invalid := range cases {
		if _, err := book.ApplyLimits(invalid); !errors.Is(err, impl.ErrInvalidArgument) {
			t.Fatalf("case %d: ApplyLimits error = %v, want ErrInvalidArgument", i, err)
		}
	}
	if got := book.Limits(); got != limits {
		t.Fatalf("Limits() = %+v, want the accepted bounds", got)
	}
}

// Main lifecycle.

func TestOpenRegistersSubjectQuota(t *testing.T) {
	book := newTestBook()
	view := openSubject(t, book, "subject-a", 1, 60)
	if view.ID != "subject-a" || view.Generation != 1 || view.Quota != 60 || view.Used != 0 || view.Subscriptions != 0 || view.Retired {
		t.Fatalf("subject view = %+v, want generation 1 with a quota of 60", view)
	}
	if stored, ok := book.Subject("subject-a"); !ok || stored.Quota != 60 || stored.Generation != 1 {
		t.Fatalf("Subject() = %+v/%v, want the registered subject", stored, ok)
	}
	if got := book.Generation("subject-a"); got != 1 {
		t.Fatalf("Generation() = %d, want 1", got)
	}
	if stats := book.Stats(); stats.Subjects != 1 || stats.Subscriptions != 0 || stats.Used != 0 {
		t.Fatalf("stats = %+v, want one subject without subscriptions", stats)
	}
}

func TestAttachRegistersSubscriptionUnits(t *testing.T) {
	book := newTestBook()
	openSubject(t, book, "subject-a", 1, 60)
	view := attachSubscription(t, book, "subject-a", "orders", 3)
	if view.Subject != "subject-a" || view.Subscription != "orders" || view.Units != 3 || view.Generation != 1 {
		t.Fatalf("subscription = %+v, want orders with three units", view)
	}
	if got := book.SubscriptionUnits("subject-a", "orders"); got != 3 {
		t.Fatalf("SubscriptionUnits() = %d, want 3", got)
	}
	if stored, ok := book.Subscription("subject-a", "orders"); !ok || stored.Units != 3 {
		t.Fatalf("Subscription() = %+v/%v, want the attached subscription", stored, ok)
	}
	if subscriptions := book.Subscriptions("subject-a"); len(subscriptions) != 1 || subscriptions[0].Subscription != "orders" {
		t.Fatalf("Subscriptions() = %+v, want one orders subscription", subscriptions)
	}
	if got := book.Used("subject-a"); got != 3 {
		t.Fatalf("Used() = %d, want the three reserved units", got)
	}
	if got := book.Remaining("subject-a"); got != 57 {
		t.Fatalf("Remaining() = %d, want 57", got)
	}
	if stats := book.Stats(); stats.Subscriptions != 1 || stats.Used != 3 {
		t.Fatalf("stats = %+v, want one subscription reserving three units", stats)
	}
}

func TestCommitSealsDispatchAndConsumesQuota(t *testing.T) {
	book := newTestBook()
	openSubject(t, book, "subject-a", 1, 100)
	attachSubscription(t, book, "subject-a", "orders", 3)
	sealed := commitDispatch(t, book, "subject-a", "orders", 7, 5)
	if sealed.Subject != "subject-a" || sealed.Subscription != "orders" || sealed.Batch != 7 || sealed.Count != 5 || sealed.Cost != 15 || sealed.Generation != 1 {
		t.Fatalf("dispatch = %+v, want five orders costing 15", sealed)
	}
	if got := book.Used("subject-a"); got != 18 {
		t.Fatalf("Used() = %d, want 18", got)
	}
	if got := book.Remaining("subject-a"); got != 82 {
		t.Fatalf("Remaining() = %d, want 82", got)
	}
	if got := book.Outstanding("subject-a"); got != 1 {
		t.Fatalf("Outstanding() = %d, want 1", got)
	}
	if stored, ok := book.Dispatch("subject-a", 7); !ok || stored.Cost != 15 {
		t.Fatalf("Dispatch() = %+v/%v, want the committed batch", stored, ok)
	}
	if dispatches := book.Dispatches("subject-a"); len(dispatches) != 1 || dispatches[0].Batch != 7 {
		t.Fatalf("Dispatches() = %+v, want batch 7", dispatches)
	}
	if stats := book.Stats(); stats.Committed != 1 || stats.Used != 18 {
		t.Fatalf("stats = %+v, want one committed batch holding 18", stats)
	}
}

func TestRollbackReturnsQuota(t *testing.T) {
	book := newTestBook()
	openSubject(t, book, "subject-a", 1, 100)
	attachSubscription(t, book, "subject-a", "orders", 2)
	commitDispatch(t, book, "subject-a", "orders", 4, 6)
	if err := book.Rollback("subject-a", 4); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if _, ok := book.Dispatch("subject-a", 4); ok {
		t.Fatalf("Dispatch() still reports the rolled back batch")
	}
	if got := book.Used("subject-a"); got != 2 {
		t.Fatalf("Used() = %d, want the two reserved units", got)
	}
	if got := book.Remaining("subject-a"); got != 98 {
		t.Fatalf("Remaining() = %d, want 98", got)
	}
	if got := book.Outstanding("subject-a"); got != 0 {
		t.Fatalf("Outstanding() = %d, want 0", got)
	}
	if stats := book.Stats(); stats.RolledBack != 1 || stats.Committed != 1 {
		t.Fatalf("stats = %+v, want one rollback after one commit", stats)
	}
}

// Rejections.

func TestOpenRejectsStaleAndDuplicateGeneration(t *testing.T) {
	book := newTestBook()
	openSubject(t, book, "subject-a", 1, 50)
	if _, err := book.Open("subject-a", 1, 50); !errors.Is(err, impl.ErrSubjectExists) {
		t.Fatalf("duplicate generation error = %v, want ErrSubjectExists", err)
	}
	if _, err := book.Open("subject-a", 0, 50); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero generation error = %v, want ErrInvalidArgument", err)
	}
	next := openSubject(t, book, "subject-a", 2, 60)
	if next.Generation != 2 {
		t.Fatalf("next generation = %d, want 2", next.Generation)
	}
	if _, err := book.Open("subject-a", 1, 50); !errors.Is(err, impl.ErrStaleGeneration) {
		t.Fatalf("stale generation error = %v, want ErrStaleGeneration", err)
	}
}

func TestAttachRejectsDuplicateAndZeroUnits(t *testing.T) {
	book := newTestBook()
	openSubject(t, book, "subject-a", 1, 60)
	attachSubscription(t, book, "subject-a", "orders", 2)
	if _, err := book.Attach("subject-a", "orders", 2); !errors.Is(err, impl.ErrSubscriptionExists) {
		t.Fatalf("duplicate subscription error = %v, want ErrSubscriptionExists", err)
	}
	if _, err := book.Attach("subject-a", "billing", 0); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero units error = %v, want ErrInvalidArgument", err)
	}
	if _, err := book.Attach("subject-missing", "orders", 1); !errors.Is(err, impl.ErrSubjectNotFound) {
		t.Fatalf("unknown subject error = %v, want ErrSubjectNotFound", err)
	}
	if subscriptions := book.Subscriptions("subject-a"); len(subscriptions) != 1 {
		t.Fatalf("Subscriptions() = %+v, want one subscription", subscriptions)
	}
}

func TestCommitRejectsDuplicateAndExhausted(t *testing.T) {
	book := newTestBook()
	openSubject(t, book, "subject-a", 1, 10)
	attachSubscription(t, book, "subject-a", "orders", 2)
	commitDispatch(t, book, "subject-a", "orders", 1, 4)
	if _, err := book.Commit("subject-a", "orders", 1, 4); !errors.Is(err, impl.ErrBatchExists) {
		t.Fatalf("duplicate batch error = %v, want ErrBatchExists", err)
	}
	if _, err := book.Commit("subject-a", "orders", 2, 1); !errors.Is(err, impl.ErrQuotaExhausted) {
		t.Fatalf("exhausted quota error = %v, want ErrQuotaExhausted", err)
	}
	if got := book.Used("subject-a"); got != 10 {
		t.Fatalf("Used() after rejections = %d, want 10", got)
	}
	if got := book.Outstanding("subject-a"); got != 1 {
		t.Fatalf("Outstanding() after rejections = %d, want 1", got)
	}
	if stats := book.Stats(); stats.Committed != 1 || stats.Rejected == 0 {
		t.Fatalf("stats = %+v, want one commit and recorded rejections", stats)
	}
}

// Quotas.

func TestSubjectQuotaRejectsExtraSubject(t *testing.T) {
	limits := testSubscriptionLimits()
	limits.MaxSubjects = 2
	book := impl.NewSubscriptionQuotaBook(limits)
	openSubject(t, book, "subject-a", 1, 20)
	openSubject(t, book, "subject-b", 1, 20)
	if _, err := book.Open("subject-c", 1, 20); !errors.Is(err, impl.ErrSubjectCap) {
		t.Fatalf("subject over capacity error = %v, want ErrSubjectCap", err)
	}
	if got := len(book.SubjectIDs()); got != 2 {
		t.Fatalf("len(SubjectIDs()) = %d, want 2", got)
	}
}

func TestSubscriptionAndBatchQuotaRejectsExtra(t *testing.T) {
	limits := testSubscriptionLimits()
	limits.MaxSubscriptionsPerSubject = 2
	limits.MaxOutstandingBatch = 2
	book := impl.NewSubscriptionQuotaBook(limits)
	openSubject(t, book, "subject-a", 1, 100)
	attachSubscription(t, book, "subject-a", "orders", 1)
	attachSubscription(t, book, "subject-a", "billing", 1)
	if _, err := book.Attach("subject-a", "alerts", 1); !errors.Is(err, impl.ErrSubscriptionCap) {
		t.Fatalf("subscription over capacity error = %v, want ErrSubscriptionCap", err)
	}
	commitDispatch(t, book, "subject-a", "orders", 1, 1)
	commitDispatch(t, book, "subject-a", "billing", 2, 1)
	if _, err := book.Commit("subject-a", "orders", 3, 1); !errors.Is(err, impl.ErrBatchCap) {
		t.Fatalf("batch over capacity error = %v, want ErrBatchCap", err)
	}
	if got := book.Outstanding("subject-a"); got != 2 {
		t.Fatalf("Outstanding() = %d, want 2", got)
	}
}

// Concurrency.

func TestConcurrentCommitDifferentBatches(t *testing.T) {
	book := newTestBook()
	openSubject(t, book, "subject-a", 1, 1000)
	attachSubscription(t, book, "subject-a", "orders", 1)
	const workers = 8
	var wg sync.WaitGroup
	errs := make([]error, workers)
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func(i int) {
			defer wg.Done()
			_, errs[i] = book.Commit("subject-a", "orders", uint64(i+1), 1)
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("batch %d failed: %v", i, err)
		}
	}
	if got := book.Used("subject-a"); got != 9 {
		t.Fatalf("Used() = %d, want 9", got)
	}
	if got := book.Outstanding("subject-a"); got != workers {
		t.Fatalf("Outstanding() = %d, want %d", got, workers)
	}
	if stats := book.Stats(); stats.Committed != workers {
		t.Fatalf("stats = %+v, want %d commits", stats, workers)
	}
	for i := 0; i < workers; i++ {
		if _, ok := book.Dispatch("subject-a", uint64(i+1)); !ok {
			t.Fatalf("batch %d missing from the book", i+1)
		}
	}
}

// Generation, tombstone, export and load.

func TestOpenNextGenerationClearsOutstanding(t *testing.T) {
	book := newTestBook()
	openSubject(t, book, "subject-a", 1, 50)
	attachSubscription(t, book, "subject-a", "orders", 1)
	commitDispatch(t, book, "subject-a", "orders", 1, 5)
	commitDispatch(t, book, "subject-a", "orders", 2, 5)
	if got := book.Used("subject-a"); got != 11 {
		t.Fatalf("Used() = %d, want 11", got)
	}
	next := openSubject(t, book, "subject-a", 2, 80)
	if next.Generation != 2 || next.Quota != 80 || next.Used != 1 || next.Subscriptions != 1 {
		t.Fatalf("subject view = %+v, want generation 2 with a quota of 80 and one subscription", next)
	}
	if got := book.Used("subject-a"); got != 1 {
		t.Fatalf("Used() after the switch = %d, want the surviving reservation", got)
	}
	if got := book.Remaining("subject-a"); got != 79 {
		t.Fatalf("Remaining() after the switch = %d, want 79", got)
	}
	if got := book.Outstanding("subject-a"); got != 0 {
		t.Fatalf("Outstanding() after the switch = %d, want 0", got)
	}
	if _, ok := book.Dispatch("subject-a", 1); ok {
		t.Fatalf("Dispatch() still reports a batch of the old generation")
	}
	if subscriptions := book.Subscriptions("subject-a"); len(subscriptions) != 1 {
		t.Fatalf("Subscriptions() = %+v, want the subscription to survive the switch", subscriptions)
	}
	commitDispatch(t, book, "subject-a", "orders", 3, 4)
	if got := book.Remaining("subject-a"); got != 75 {
		t.Fatalf("Remaining() = %d, want 75", got)
	}
}

func TestRetireWritesTombstoneAndPrune(t *testing.T) {
	book := newTestBook()
	openSubject(t, book, "subject-a", 1, 20)
	attachSubscription(t, book, "subject-a", "orders", 1)
	commitDispatch(t, book, "subject-a", "orders", 1, 2)
	if err := book.Retire("subject-a"); !errors.Is(err, impl.ErrQuotaBusy) {
		t.Fatalf("retire with committed batches error = %v, want ErrQuotaBusy", err)
	}
	if err := book.Rollback("subject-a", 1); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if err := book.Retire("subject-a"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if !book.Retired("subject-a") {
		t.Fatalf("Retired() = false, want true")
	}
	if view, ok := book.Subject("subject-a"); !ok || !view.Retired {
		t.Fatalf("Subject() = %+v/%v, want a retired subject", view, ok)
	}
	tombstone, ok := book.Tombstone("subject-a")
	if !ok || tombstone.ID != "subject-a" || tombstone.Generation != 1 || tombstone.Used != 0 {
		t.Fatalf("Tombstone() = %+v/%v, want a clean tombstone of generation 1", tombstone, ok)
	}
	if got := len(book.Tombstones()); got != 1 {
		t.Fatalf("len(Tombstones()) = %d, want 1", got)
	}
	if _, err := book.Commit("subject-a", "orders", 2, 1); !errors.Is(err, impl.ErrSubjectRetired) {
		t.Fatalf("commit after retire error = %v, want ErrSubjectRetired", err)
	}
	for _, id := range []string{"subject-b", "subject-c"} {
		openSubject(t, book, id, 1, 20)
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
	if _, ok := book.Tombstone("subject-a"); ok {
		t.Fatalf("Tombstone() still reports the pruned subject")
	}
	if got := book.PruneTombstones(0); got != 2 {
		t.Fatalf("PruneTombstones(0) = %d, want 2", got)
	}
	if got := len(book.Tombstones()); got != 0 {
		t.Fatalf("len(Tombstones()) = %d, want 0", got)
	}
}

func TestExportLoadRoundTripRestoresBook(t *testing.T) {
	book := newTestBook()
	openSubject(t, book, "subject-a", 1, 60)
	attachSubscription(t, book, "subject-a", "orders", 2)
	commitDispatch(t, book, "subject-a", "orders", 5, 4)
	openSubject(t, book, "subject-b", 1, 30)
	attachSubscription(t, book, "subject-b", "billing", 1)
	commitDispatch(t, book, "subject-b", "billing", 6, 3)
	if err := book.Rollback("subject-b", 6); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if err := book.Retire("subject-b"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	snapshot, err := book.ExportLedger()
	if err != nil {
		t.Fatalf("ExportLedger failed: %v", err)
	}
	if got := book.CachedBytes(); got <= 0 {
		t.Fatalf("CachedBytes() = %d, want a positive byte count", got)
	}
	restored := impl.NewSubscriptionQuotaBook(testSubscriptionLimits())
	if err := restored.LoadLedger(snapshot); err != nil {
		t.Fatalf("LoadLedger failed: %v", err)
	}
	if got := restored.Limits(); got != testSubscriptionLimits() {
		t.Fatalf("restored Limits() = %+v, want %+v", got, testSubscriptionLimits())
	}
	if got := restored.Generation("subject-a"); got != 1 {
		t.Fatalf("restored Generation() = %d, want 1", got)
	}
	if got := restored.Used("subject-a"); got != 10 {
		t.Fatalf("restored Used() = %d, want 10", got)
	}
	if got := restored.Remaining("subject-a"); got != 50 {
		t.Fatalf("restored Remaining() = %d, want 50", got)
	}
	if dispatch, ok := restored.Dispatch("subject-a", 5); !ok || dispatch.Cost != 8 {
		t.Fatalf("restored Dispatch() = %+v/%v, want the eight-unit batch", dispatch, ok)
	}
	if tombstones := restored.Tombstones(); len(tombstones) != 1 || tombstones[0] != "subject-b" {
		t.Fatalf("restored Tombstones() = %+v, want [subject-b]", tombstones)
	}
	if stats := restored.Stats(); stats.Used != 10 || stats.Tombstones != 1 {
		t.Fatalf("restored stats = %+v, want ten used and one tombstone", stats)
	}
	commitDispatch(t, restored, "subject-a", "orders", 7, 2)
	if got := restored.Used("subject-a"); got != 14 {
		t.Fatalf("Used() after restore and commit = %d, want 14", got)
	}
}

func TestLoadLedgerRejectsMalformedAndKeepsState(t *testing.T) {
	book := newTestBook()
	openSubject(t, book, "subject-a", 1, 40)
	attachSubscription(t, book, "subject-a", "orders", 1)
	commitDispatch(t, book, "subject-a", "orders", 1, 2)
	if err := book.LoadLedger(impl.SubscriptionSnapshot{}); !errors.Is(err, impl.ErrBadSnapshot) {
		t.Fatalf("empty snapshot error = %v, want ErrBadSnapshot", err)
	}
	if got := book.Used("subject-a"); got != 3 {
		t.Fatalf("Used() after rejected load = %d, want 3", got)
	}
	if _, ok := book.Dispatch("subject-a", 1); !ok {
		t.Fatalf("Dispatch() missing after rejected load")
	}
	if got := len(book.SubjectIDs()); got != 1 {
		t.Fatalf("len(SubjectIDs()) after rejected load = %d, want 1", got)
	}
}
