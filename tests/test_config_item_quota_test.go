package task

import (
	"errors"
	"sync"
	"testing"

	impl "gsb/batch70-go-infra-config-item-quota"
)

func testConfigLimits() impl.ConfigQuotaLimits {
	return impl.ConfigQuotaLimits{
		MaxNamespaces:        6,
		MaxItemsPerNamespace: 5,
		MaxBytesPerNamespace: 1000,
		MaxOutstandingBatch:  4,
		MaxTombstones:        6,
	}
}

func newTestBook() *impl.ConfigItemBook {
	return impl.NewConfigItemBook(testConfigLimits())
}

func openNamespace(t *testing.T, book *impl.ConfigItemBook, namespace string, generation uint64, capacity int) impl.NamespaceView {
	t.Helper()
	view, err := book.Open(namespace, generation, capacity)
	if err != nil {
		t.Fatalf("Open(%q, %d, %d) failed: %v", namespace, generation, capacity, err)
	}
	return view
}

func attachItem(t *testing.T, book *impl.ConfigItemBook, namespace, key string, size int) impl.ItemView {
	t.Helper()
	item, err := book.Attach(namespace, key, size)
	if err != nil {
		t.Fatalf("Attach(%q, %q, %d) failed: %v", namespace, key, size, err)
	}
	return item
}

func commitRevision(t *testing.T, book *impl.ConfigItemBook, namespace, key string, batch uint64, newSize int) impl.RevisionView {
	t.Helper()
	revision, err := book.Commit(namespace, key, batch, newSize)
	if err != nil {
		t.Fatalf("Commit(%q, %q, %d, %d) failed: %v", namespace, key, batch, newSize, err)
	}
	return revision
}

// Construction and limits.

func TestNewBookStartsEmptyAndOpensNamespace(t *testing.T) {
	book := newTestBook()
	if got := book.Limits(); got != testConfigLimits() {
		t.Fatalf("Limits() = %+v, want %+v", got, testConfigLimits())
	}
	if got := len(book.NamespaceIDs()); got != 0 {
		t.Fatalf("len(NamespaceIDs()) = %d, want 0", got)
	}
	view := openNamespace(t, book, "cfg-edge", 1, 400)
	if view.ID != "cfg-edge" || view.Generation != 1 || view.Capacity != 400 || view.Used != 0 || view.Items != 0 || view.Batches != 0 || view.Retired {
		t.Fatalf("namespace view = %+v, want generation 1 with 400 bytes", view)
	}
	if stored, ok := book.Namespace("cfg-edge"); !ok || stored.Capacity != 400 || stored.Generation != 1 {
		t.Fatalf("Namespace() = %+v/%v, want the registered namespace", stored, ok)
	}
	if got := book.Generation("cfg-edge"); got != 1 {
		t.Fatalf("Generation() = %d, want 1", got)
	}
	if got := book.Remaining("cfg-edge"); got != 400 {
		t.Fatalf("Remaining() = %d, want 400", got)
	}
	if stats := book.Stats(); stats.Namespaces != 1 || stats.Items != 0 || stats.Bytes != 0 {
		t.Fatalf("stats = %+v, want one namespace without items", stats)
	}
}

func TestApplyLimitsReplacesAndRejectsInvalid(t *testing.T) {
	book := newTestBook()
	limits := impl.ConfigQuotaLimits{
		MaxNamespaces:        2,
		MaxItemsPerNamespace: 2,
		MaxBytesPerNamespace: 60,
		MaxOutstandingBatch:  2,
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
	cases := []impl.ConfigQuotaLimits{
		{MaxNamespaces: 0, MaxItemsPerNamespace: 2, MaxBytesPerNamespace: 60, MaxOutstandingBatch: 2, MaxTombstones: 2},
		{MaxNamespaces: 2, MaxItemsPerNamespace: 0, MaxBytesPerNamespace: 60, MaxOutstandingBatch: 2, MaxTombstones: 2},
		{MaxNamespaces: 2, MaxItemsPerNamespace: 2, MaxBytesPerNamespace: 0, MaxOutstandingBatch: 2, MaxTombstones: 2},
		{MaxNamespaces: 2, MaxItemsPerNamespace: 2, MaxBytesPerNamespace: 60, MaxOutstandingBatch: 0, MaxTombstones: 2},
		{MaxNamespaces: 2, MaxItemsPerNamespace: 2, MaxBytesPerNamespace: 60, MaxOutstandingBatch: 2, MaxTombstones: 0},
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

func TestOpenRegistersNamespaceCapacity(t *testing.T) {
	book := newTestBook()
	view := openNamespace(t, book, "cfg-payments", 2, 520)
	if view.ID != "cfg-payments" || view.Generation != 2 || view.Capacity != 520 || view.Used != 0 || view.Items != 0 || view.Batches != 0 || view.Retired {
		t.Fatalf("namespace view = %+v, want generation 2 with 520 bytes", view)
	}
	if ids := book.NamespaceIDs(); len(ids) != 1 || ids[0] != "cfg-payments" {
		t.Fatalf("NamespaceIDs() = %+v, want [cfg-payments]", ids)
	}
	if got := book.Remaining("cfg-payments"); got != 520 {
		t.Fatalf("Remaining() = %d, want 520", got)
	}
	if stats := book.Stats(); stats.Namespaces != 1 || stats.Items != 0 {
		t.Fatalf("stats = %+v, want one namespace without items", stats)
	}
}

func TestAttachRegistersItemAndReservesBytes(t *testing.T) {
	book := newTestBook()
	openNamespace(t, book, "cfg-payments", 1, 400)
	item := attachItem(t, book, "cfg-payments", "listen.port", 40)
	if item.Namespace != "cfg-payments" || item.Key != "listen.port" || item.Size != 40 || item.Generation != 1 {
		t.Fatalf("item = %+v, want listen.port holding 40 bytes", item)
	}
	if stored, ok := book.Item("cfg-payments", "listen.port"); !ok || stored.Size != 40 {
		t.Fatalf("Item() = %+v/%v, want the registered item", stored, ok)
	}
	if items := book.Items("cfg-payments"); len(items) != 1 || items[0].Key != "listen.port" {
		t.Fatalf("Items() = %+v, want one configuration item", items)
	}
	if got := book.Remaining("cfg-payments"); got != 360 {
		t.Fatalf("Remaining() = %d, want 360", got)
	}
	if stats := book.Stats(); stats.Items != 1 || stats.Bytes != 40 {
		t.Fatalf("stats = %+v, want one item holding forty bytes", stats)
	}
}

func TestCommitSealsRevisionAndAdjustsBytes(t *testing.T) {
	book := newTestBook()
	openNamespace(t, book, "cfg-payments", 1, 400)
	attachItem(t, book, "cfg-payments", "listen.port", 40)
	revision := commitRevision(t, book, "cfg-payments", "listen.port", 7, 90)
	if revision.Namespace != "cfg-payments" || revision.Key != "listen.port" || revision.Batch != 7 || revision.OldSize != 40 || revision.NewSize != 90 || revision.Generation != 1 {
		t.Fatalf("revision = %+v, want batch 7 moving forty bytes to ninety", revision)
	}
	if item, ok := book.Item("cfg-payments", "listen.port"); !ok || item.Size != 90 {
		t.Fatalf("Item() = %+v/%v, want the item at ninety bytes", item, ok)
	}
	if got := book.Remaining("cfg-payments"); got != 310 {
		t.Fatalf("Remaining() = %d, want 310", got)
	}
	if got := book.Outstanding("cfg-payments"); got != 1 {
		t.Fatalf("Outstanding() = %d, want 1", got)
	}
	if stored, ok := book.Revision("cfg-payments", 7); !ok || stored.NewSize != 90 || stored.OldSize != 40 {
		t.Fatalf("Revision() = %+v/%v, want batch 7", stored, ok)
	}
	if revisions := book.Revisions("cfg-payments"); len(revisions) != 1 || revisions[0].Batch != 7 {
		t.Fatalf("Revisions() = %+v, want batch 7", revisions)
	}
	commitRevision(t, book, "cfg-payments", "listen.port", 8, 30)
	if got := book.Remaining("cfg-payments"); got != 370 {
		t.Fatalf("Remaining() after the second revision = %d, want 370", got)
	}
	if stats := book.Stats(); stats.Sealed != 2 || stats.Bytes != 30 {
		t.Fatalf("stats = %+v, want two seals holding thirty bytes", stats)
	}
}

func TestRollbackRestoresPreviousSize(t *testing.T) {
	book := newTestBook()
	openNamespace(t, book, "cfg-payments", 1, 400)
	attachItem(t, book, "cfg-payments", "listen.port", 40)
	commitRevision(t, book, "cfg-payments", "listen.port", 5, 100)
	if got := book.Remaining("cfg-payments"); got != 300 {
		t.Fatalf("Remaining() = %d, want 300", got)
	}
	if err := book.Rollback("cfg-payments", 5); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if item, ok := book.Item("cfg-payments", "listen.port"); !ok || item.Size != 40 {
		t.Fatalf("Item() after rollback = %+v/%v, want forty bytes", item, ok)
	}
	if got := book.Remaining("cfg-payments"); got != 360 {
		t.Fatalf("Remaining() after rollback = %d, want 360", got)
	}
	if got := book.Outstanding("cfg-payments"); got != 0 {
		t.Fatalf("Outstanding() after rollback = %d, want 0", got)
	}
	if _, ok := book.Revision("cfg-payments", 5); ok {
		t.Fatalf("Revision() still reports the rolled back batch")
	}
	if err := book.Rollback("cfg-payments", 99); !errors.Is(err, impl.ErrBatchNotFound) {
		t.Fatalf("unknown batch rollback error = %v, want ErrBatchNotFound", err)
	}
	if stats := book.Stats(); stats.RolledBack != 1 || stats.Sealed != 1 {
		t.Fatalf("stats = %+v, want one rollback after one seal", stats)
	}
}

// Rejections.

func TestOpenRejectsDuplicateAndStaleGeneration(t *testing.T) {
	book := newTestBook()
	openNamespace(t, book, "cfg-payments", 1, 100)
	if _, err := book.Open("cfg-payments", 1, 100); !errors.Is(err, impl.ErrNamespaceExists) {
		t.Fatalf("duplicate generation error = %v, want ErrNamespaceExists", err)
	}
	if _, err := book.Open("cfg-payments", 0, 100); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero generation error = %v, want ErrInvalidArgument", err)
	}
	next := openNamespace(t, book, "cfg-payments", 2, 120)
	if next.Generation != 2 || next.Capacity != 120 {
		t.Fatalf("next generation = %+v, want generation 2 with 120 bytes", next)
	}
	if _, err := book.Open("cfg-payments", 1, 100); !errors.Is(err, impl.ErrStaleGeneration) {
		t.Fatalf("stale generation error = %v, want ErrStaleGeneration", err)
	}
}

func TestAttachRejectsDuplicateAndInvalidItem(t *testing.T) {
	book := newTestBook()
	openNamespace(t, book, "cfg-payments", 1, 400)
	attachItem(t, book, "cfg-payments", "listen.port", 40)
	if _, err := book.Attach("cfg-payments", "listen.port", 20); !errors.Is(err, impl.ErrItemExists) {
		t.Fatalf("duplicate item error = %v, want ErrItemExists", err)
	}
	if _, err := book.Attach("cfg-payments", "listen.host", 0); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero size error = %v, want ErrInvalidArgument", err)
	}
	if _, err := book.Attach("cfg-payments", "", 10); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("empty key error = %v, want ErrInvalidArgument", err)
	}
	if _, err := book.Attach("cfg-missing", "listen.port", 10); !errors.Is(err, impl.ErrNamespaceNotFound) {
		t.Fatalf("unknown namespace error = %v, want ErrNamespaceNotFound", err)
	}
	if got := len(book.Items("cfg-payments")); got != 1 {
		t.Fatalf("len(Items()) after rejections = %d, want 1", got)
	}
	if got := book.Remaining("cfg-payments"); got != 360 {
		t.Fatalf("Remaining() after rejections = %d, want 360", got)
	}
}

func TestCommitRejectsUnknownItemAndOverQuota(t *testing.T) {
	book := newTestBook()
	openNamespace(t, book, "cfg-payments", 1, 100)
	attachItem(t, book, "cfg-payments", "listen.port", 60)
	if _, err := book.Commit("cfg-payments", "listen.port", 1, 120); !errors.Is(err, impl.ErrByteQuota) {
		t.Fatalf("over quota error = %v, want ErrByteQuota", err)
	}
	if _, err := book.Commit("cfg-payments", "listen.host", 1, 20); !errors.Is(err, impl.ErrItemNotFound) {
		t.Fatalf("unknown item error = %v, want ErrItemNotFound", err)
	}
	commitRevision(t, book, "cfg-payments", "listen.port", 1, 70)
	if _, err := book.Commit("cfg-payments", "listen.port", 1, 80); !errors.Is(err, impl.ErrBatchExists) {
		t.Fatalf("duplicate batch error = %v, want ErrBatchExists", err)
	}
	if _, err := book.Commit("cfg-payments", "listen.port", 2, 200); !errors.Is(err, impl.ErrByteQuota) {
		t.Fatalf("second over quota error = %v, want ErrByteQuota", err)
	}
	if got := book.Remaining("cfg-payments"); got != 30 {
		t.Fatalf("Remaining() after rejections = %d, want 30", got)
	}
	if stats := book.Stats(); stats.Sealed != 1 || stats.Rejected == 0 {
		t.Fatalf("stats = %+v, want one seal and recorded rejections", stats)
	}
}

func TestRollbackRejectsUnknownNamespaceAndBatch(t *testing.T) {
	book := newTestBook()
	openNamespace(t, book, "cfg-payments", 1, 100)
	attachItem(t, book, "cfg-payments", "listen.port", 20)
	if err := book.Rollback("cfg-missing", 1); !errors.Is(err, impl.ErrNamespaceNotFound) {
		t.Fatalf("unknown namespace rollback error = %v, want ErrNamespaceNotFound", err)
	}
	if err := book.Rollback("cfg-payments", 1); !errors.Is(err, impl.ErrBatchNotFound) {
		t.Fatalf("unknown batch rollback error = %v, want ErrBatchNotFound", err)
	}
	if got := book.Remaining("cfg-payments"); got != 80 {
		t.Fatalf("Remaining() after rejected rollbacks = %d, want 80", got)
	}
}

// Quotas.

func TestNamespaceQuotaRejectsExtraNamespace(t *testing.T) {
	limits := testConfigLimits()
	limits.MaxNamespaces = 2
	book := impl.NewConfigItemBook(limits)
	openNamespace(t, book, "cfg-a", 1, 50)
	openNamespace(t, book, "cfg-b", 1, 50)
	if _, err := book.Open("cfg-c", 1, 50); !errors.Is(err, impl.ErrNamespaceCap) {
		t.Fatalf("namespace over capacity error = %v, want ErrNamespaceCap", err)
	}
	if err := book.Retire("cfg-a"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	openNamespace(t, book, "cfg-c", 1, 50)
	if got := len(book.NamespaceIDs()); got != 2 {
		t.Fatalf("len(NamespaceIDs()) = %d, want 2 active namespaces", got)
	}
}

func TestItemAndBatchQuotaRejectsExtra(t *testing.T) {
	limits := testConfigLimits()
	limits.MaxItemsPerNamespace = 2
	limits.MaxBytesPerNamespace = 1000
	limits.MaxOutstandingBatch = 1
	book := impl.NewConfigItemBook(limits)
	openNamespace(t, book, "cfg-payments", 1, 400)
	attachItem(t, book, "cfg-payments", "listen.port", 10)
	attachItem(t, book, "cfg-payments", "listen.host", 10)
	if _, err := book.Attach("cfg-payments", "listen.tls", 10); !errors.Is(err, impl.ErrItemCap) {
		t.Fatalf("item over capacity error = %v, want ErrItemCap", err)
	}
	commitRevision(t, book, "cfg-payments", "listen.port", 1, 20)
	if _, err := book.Commit("cfg-payments", "listen.host", 2, 20); !errors.Is(err, impl.ErrBatchCap) {
		t.Fatalf("batch over capacity error = %v, want ErrBatchCap", err)
	}
	if got := book.Outstanding("cfg-payments"); got != 1 {
		t.Fatalf("Outstanding() = %d, want 1", got)
	}
}

// Generation, tombstone and concurrency.

func TestOpenNextGenerationClearsItemsAndBatches(t *testing.T) {
	book := newTestBook()
	openNamespace(t, book, "cfg-payments", 1, 200)
	attachItem(t, book, "cfg-payments", "listen.port", 50)
	commitRevision(t, book, "cfg-payments", "listen.port", 1, 80)
	next := openNamespace(t, book, "cfg-payments", 2, 120)
	if next.Generation != 2 || next.Capacity != 120 || next.Used != 0 || next.Items != 0 || next.Batches != 0 {
		t.Fatalf("namespace view = %+v, want a clean generation 2 with 120 bytes", next)
	}
	if _, ok := book.Item("cfg-payments", "listen.port"); ok {
		t.Fatalf("Item() still reports an item of the old generation")
	}
	if got := book.Outstanding("cfg-payments"); got != 0 {
		t.Fatalf("Outstanding() after the switch = %d, want 0", got)
	}
	attachItem(t, book, "cfg-payments", "listen.host", 20)
	commitRevision(t, book, "cfg-payments", "listen.host", 2, 40)
	if got := book.Remaining("cfg-payments"); got != 80 {
		t.Fatalf("Remaining() = %d, want 80", got)
	}
	if stats := book.Stats(); stats.Items != 1 || stats.Bytes != 40 || stats.Sealed != 1 {
		t.Fatalf("stats = %+v, want one item and one seal", stats)
	}
}

func TestRetireWritesTombstoneAndRejectsBusy(t *testing.T) {
	book := newTestBook()
	if err := book.Retire("cfg-missing"); !errors.Is(err, impl.ErrNamespaceNotFound) {
		t.Fatalf("unknown retire error = %v, want ErrNamespaceNotFound", err)
	}
	openNamespace(t, book, "cfg-payments", 1, 200)
	attachItem(t, book, "cfg-payments", "listen.port", 30)
	commitRevision(t, book, "cfg-payments", "listen.port", 1, 50)
	if err := book.Retire("cfg-payments"); !errors.Is(err, impl.ErrNamespaceBusy) {
		t.Fatalf("retire with a sealed batch error = %v, want ErrNamespaceBusy", err)
	}
	if err := book.Rollback("cfg-payments", 1); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if err := book.Retire("cfg-payments"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if !book.Retired("cfg-payments") {
		t.Fatalf("Retired() = false, want true")
	}
	if view, ok := book.Namespace("cfg-payments"); !ok || !view.Retired || view.Used != 0 || view.Items != 0 || view.Batches != 0 {
		t.Fatalf("Namespace() = %+v/%v, want a clean retired namespace", view, ok)
	}
	tombstone, ok := book.Tombstone("cfg-payments")
	if !ok || tombstone.Namespace != "cfg-payments" || tombstone.Generation != 1 || tombstone.Items != 1 || tombstone.Bytes != 30 || tombstone.Batches != 1 {
		t.Fatalf("Tombstone() = %+v/%v, want one tombstone holding the purged item", tombstone, ok)
	}
	if _, err := book.Commit("cfg-payments", "listen.port", 2, 10); !errors.Is(err, impl.ErrNamespaceRetired) {
		t.Fatalf("commit after retire error = %v, want ErrNamespaceRetired", err)
	}
	if err := book.Retire("cfg-payments"); !errors.Is(err, impl.ErrNamespaceRetired) {
		t.Fatalf("repeated retire error = %v, want ErrNamespaceRetired", err)
	}
	for _, namespace := range []string{"cfg-b", "cfg-c"} {
		openNamespace(t, book, namespace, 1, 20)
		if err := book.Retire(namespace); err != nil {
			t.Fatalf("Retire(%q) failed: %v", namespace, err)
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
	if got := book.PruneTombstones(0); got != 2 {
		t.Fatalf("PruneTombstones(0) = %d, want 2", got)
	}
	if _, ok := book.Tombstone("cfg-payments"); ok {
		t.Fatalf("Tombstone() still reports the pruned namespace")
	}
}

func TestConcurrentCommitDifferentKeys(t *testing.T) {
	limits := testConfigLimits()
	limits.MaxItemsPerNamespace = 8
	limits.MaxOutstandingBatch = 8
	limits.MaxBytesPerNamespace = 1000
	book := impl.NewConfigItemBook(limits)
	openNamespace(t, book, "cfg-payments", 1, 1000)
	const workers = 8
	for i := 0; i < workers; i++ {
		attachItem(t, book, "cfg-payments", configKey(i), 10)
	}
	var wg sync.WaitGroup
	errs := make([]error, workers)
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func(i int) {
			defer wg.Done()
			_, errs[i] = book.Commit("cfg-payments", configKey(i), uint64(i+1), 20)
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("batch %d commit failed: %v", i+1, err)
		}
	}
	if got := book.Remaining("cfg-payments"); got != 1000-workers*20 {
		t.Fatalf("Remaining() = %d, want %d", got, 1000-workers*20)
	}
	if got := book.Outstanding("cfg-payments"); got != workers {
		t.Fatalf("Outstanding() = %d, want %d", got, workers)
	}
	for i := 0; i < workers; i++ {
		if item, ok := book.Item("cfg-payments", configKey(i)); !ok || item.Size != 20 {
			t.Fatalf("item %d = %+v/%v, want twenty bytes", i, item, ok)
		}
	}
	if stats := book.Stats(); stats.Sealed != workers || stats.Rejected != 0 {
		t.Fatalf("stats = %+v, want %d seals", stats, workers)
	}
}

// Export and load.

func TestExportLoadRoundTripAndMalformedLoad(t *testing.T) {
	book := newTestBook()
	openNamespace(t, book, "cfg-payments", 1, 300)
	attachItem(t, book, "cfg-payments", "listen.port", 40)
	commitRevision(t, book, "cfg-payments", "listen.port", 1, 70)
	openNamespace(t, book, "cfg-audit", 1, 100)
	attachItem(t, book, "cfg-audit", "retain.days", 10)
	if err := book.Retire("cfg-audit"); err != nil {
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
	restored := impl.NewConfigItemBook(testConfigLimits())
	if err := restored.LoadLedger(snapshot); err != nil {
		t.Fatalf("LoadLedger failed: %v", err)
	}
	if got := restored.Limits(); got != testConfigLimits() {
		t.Fatalf("restored Limits() = %+v, want %+v", got, testConfigLimits())
	}
	view, ok := restored.Namespace("cfg-payments")
	if !ok || view.Generation != 1 || view.Capacity != 300 || view.Used != 70 || view.Items != 1 || view.Batches != 1 {
		t.Fatalf("restored Namespace() = %+v/%v, want one sealed revision holding seventy bytes", view, ok)
	}
	if item, ok := restored.Item("cfg-payments", "listen.port"); !ok || item.Size != 70 {
		t.Fatalf("restored Item() = %+v/%v, want seventy bytes", item, ok)
	}
	if revision, ok := restored.Revision("cfg-payments", 1); !ok || revision.OldSize != 40 || revision.NewSize != 70 {
		t.Fatalf("restored Revision() = %+v/%v, want batch 1", revision, ok)
	}
	if got := restored.Remaining("cfg-payments"); got != 230 {
		t.Fatalf("restored Remaining() = %d, want 230", got)
	}
	if tombstones := restored.Tombstones(); len(tombstones) != 1 || tombstones[0].Namespace != "cfg-audit" || tombstones[0].Bytes != 10 {
		t.Fatalf("restored Tombstones() = %+v, want the retired audit namespace", tombstones)
	}
	if stats := restored.Stats(); stats.Namespaces != 1 || stats.Retired != 1 || stats.Items != 1 || stats.Bytes != 70 || stats.Sealed != 1 {
		t.Fatalf("restored stats = %+v, want one active namespace and one tombstone", stats)
	}
	if err := restored.LoadLedger(impl.ConfigSnapshot{}); !errors.Is(err, impl.ErrBadSnapshot) {
		t.Fatalf("empty snapshot error = %v, want ErrBadSnapshot", err)
	}
	if got := restored.Remaining("cfg-payments"); got != 230 {
		t.Fatalf("Remaining() after rejected load = %d, want 230", got)
	}
	if got := len(restored.NamespaceIDs()); got != 1 {
		t.Fatalf("len(NamespaceIDs()) after rejected load = %d, want 1", got)
	}
}

func configKey(i int) string {
	return "service.setting." + string(rune('a'+i))
}
