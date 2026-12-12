package task

import (
	"errors"
	"sync"
	"testing"

	impl "gsb/batch70-go-infra-extent-allocation-quota"
)

func TestAttachRejectsDuplicateUnknownAndOversize(t *testing.T) {
	book := newTestBook()
	openVolume(t, book, "vol-a", 1, 1000)
	if _, err := book.Attach("vol-missing", "ext-a", 10); !errors.Is(err, impl.ErrVolumeNotFound) {
		t.Fatalf("unknown volume error = %v, want ErrVolumeNotFound", err)
	}
	if _, err := book.Attach("vol-a", "ext-a", 0); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero length error = %v, want ErrInvalidArgument", err)
	}
	if _, err := book.Attach("vol-a", "ext-a", -5); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("negative length error = %v, want ErrInvalidArgument", err)
	}
	attachExtent(t, book, "vol-a", "ext-a", 10)
	if _, err := book.Attach("vol-a", "ext-a", 10); !errors.Is(err, impl.ErrExtentExists) {
		t.Fatalf("duplicate extent error = %v, want ErrExtentExists", err)
	}
	if _, err := book.Attach("vol-a", "ext-b", 900); !errors.Is(err, impl.ErrExtentTooLarge) {
		t.Fatalf("oversize request error = %v, want ErrExtentTooLarge", err)
	}
	if got := book.Remaining("vol-a"); got != 990 {
		t.Fatalf("Remaining() = %d, want 990", got)
	}
	if got := len(book.Extents("vol-a")); got != 1 {
		t.Fatalf("len(Extents()) = %d, want 1", got)
	}
}

func TestCommitRejectsOverlapAndUnknown(t *testing.T) {
	book := newTestBook()
	openVolume(t, book, "vol-a", 1, 1000)
	attachExtent(t, book, "vol-a", "ext-a", 200)
	placeExtent(t, book, "vol-a", "ext-a", 100)
	attachExtent(t, book, "vol-a", "ext-b", 200)
	if _, err := book.Commit("vol-a", "ext-b", 200); !errors.Is(err, impl.ErrSpanOverlap) {
		t.Fatalf("overlapping place error = %v, want ErrSpanOverlap", err)
	}
	if _, err := book.Commit("vol-a", "ext-b", 900); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("out of range place error = %v, want ErrInvalidArgument", err)
	}
	if _, err := book.Commit("vol-a", "ext-c", 0); !errors.Is(err, impl.ErrExtentNotFound) {
		t.Fatalf("unknown extent error = %v, want ErrExtentNotFound", err)
	}
	if _, err := book.Commit("vol-a", "ext-a", 0); !errors.Is(err, impl.ErrExtentCommitted) {
		t.Fatalf("repeated place error = %v, want ErrExtentCommitted", err)
	}
	if _, err := book.Commit("vol-missing", "ext-a", 0); !errors.Is(err, impl.ErrVolumeNotFound) {
		t.Fatalf("unknown volume error = %v, want ErrVolumeNotFound", err)
	}
	if got := book.Remaining("vol-a"); got != 800 {
		t.Fatalf("Remaining() = %d, want 800", got)
	}
	if got := len(book.Extents("vol-a")); got != 2 {
		t.Fatalf("len(Extents()) = %d, want 2", got)
	}
	if stats := book.Stats(); stats.Live != 1 {
		t.Fatalf("stats = %+v, want one live extent", stats)
	}
}

// Quotas.

func TestExtentByteAndVolumeQuotasReject(t *testing.T) {
	countLimits := testQuotaLimits()
	countLimits.MaxExtentsPerVolume = 2
	countBook := impl.NewExtentQuotaBook(countLimits)
	openVolume(t, countBook, "vol-a", 1, 1000)
	attachExtent(t, countBook, "vol-a", "ext-a", 40)
	attachExtent(t, countBook, "vol-a", "ext-b", 40)
	if _, err := countBook.Attach("vol-a", "ext-c", 10); !errors.Is(err, impl.ErrExtentCap) {
		t.Fatalf("extent count error = %v, want ErrExtentCap", err)
	}

	oversizeBook := newTestBook()
	openVolume(t, oversizeBook, "vol-a", 1, 1000)
	if _, err := oversizeBook.Attach("vol-a", "ext-a", 600); !errors.Is(err, impl.ErrExtentTooLarge) {
		t.Fatalf("single request error = %v, want ErrExtentTooLarge", err)
	}

	byteLimits := testQuotaLimits()
	byteLimits.MaxExtentsPerVolume = 3
	byteLimits.MaxBytesPerVolume = 100
	byteLimits.MaxRequestLength = 50
	byteBook := impl.NewExtentQuotaBook(byteLimits)
	openVolume(t, byteBook, "vol-a", 1, 100)
	attachExtent(t, byteBook, "vol-a", "ext-a", 60)
	if _, err := byteBook.Attach("vol-a", "ext-b", 50); !errors.Is(err, impl.ErrQuotaExhausted) {
		t.Fatalf("byte over quota error = %v, want ErrQuotaExhausted", err)
	}
	if got := byteBook.Remaining("vol-a"); got != 40 {
		t.Fatalf("Remaining() = %d, want 40", got)
	}

	volumeLimits := testQuotaLimits()
	volumeLimits.MaxVolumes = 2
	volumeBook := impl.NewExtentQuotaBook(volumeLimits)
	openVolume(t, volumeBook, "vol-a", 1, 100)
	openVolume(t, volumeBook, "vol-b", 1, 100)
	if _, err := volumeBook.Open("vol-c", 1, 100); !errors.Is(err, impl.ErrVolumeCap) {
		t.Fatalf("volume over capacity error = %v, want ErrVolumeCap", err)
	}
	if got := len(volumeBook.VolumeIDs()); got != 2 {
		t.Fatalf("len(VolumeIDs()) = %d, want 2", got)
	}
}

// Retirement.

func TestRetireWritesTombstoneAndPrune(t *testing.T) {
	book := newTestBook()
	openVolume(t, book, "vol-a", 1, 100)
	attachExtent(t, book, "vol-a", "ext-a", 40)
	placeExtent(t, book, "vol-a", "ext-a", 0)
	if err := book.Retire("vol-a"); !errors.Is(err, impl.ErrVolumeBusy) {
		t.Fatalf("retire with an extent error = %v, want ErrVolumeBusy", err)
	}
	if err := book.Rollback("vol-a", "ext-a"); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if err := book.Retire("vol-a"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	tombstone, ok := book.Tombstone("vol-a")
	if !ok || tombstone.ID != "vol-a" || tombstone.Generation != 1 || tombstone.Extents != 0 || tombstone.Bytes != 0 {
		t.Fatalf("Tombstone() = %+v/%v, want a clean record of generation 1", tombstone, ok)
	}
	if err := book.Retire("vol-a"); !errors.Is(err, impl.ErrVolumeRetired) {
		t.Fatalf("repeated retire error = %v, want ErrVolumeRetired", err)
	}
	if err := book.Retire("vol-missing"); !errors.Is(err, impl.ErrVolumeNotFound) {
		t.Fatalf("unknown retire error = %v, want ErrVolumeNotFound", err)
	}
	if tombstones := book.Tombstones(); len(tombstones) != 1 || tombstones[0] != "vol-a" {
		t.Fatalf("Tombstones() = %+v, want [vol-a]", tombstones)
	}
	if got := book.PruneTombstones(0); got != 1 {
		t.Fatalf("PruneTombstones(0) = %d, want 1", got)
	}
	if book.Retired("vol-a") {
		t.Fatalf("Retired() = true after the tombstone was pruned")
	}

	limits := testQuotaLimits()
	limits.MaxTombstones = 1
	quota := impl.NewExtentQuotaBook(limits)
	openVolume(t, quota, "vol-b", 1, 100)
	openVolume(t, quota, "vol-c", 1, 100)
	if err := quota.Retire("vol-b"); err != nil {
		t.Fatalf("Retire(b) failed: %v", err)
	}
	if err := quota.Retire("vol-c"); !errors.Is(err, impl.ErrTombstoneCap) {
		t.Fatalf("tombstone over capacity error = %v, want ErrTombstoneCap", err)
	}
	if got := quota.PruneTombstones(0); got != 1 {
		t.Fatalf("PruneTombstones(0) = %d, want 1", got)
	}
	if err := quota.Retire("vol-c"); err != nil {
		t.Fatalf("Retire(c) after pruning failed: %v", err)
	}
}

// Export and load.

func TestExportLoadRoundTripRestoresBook(t *testing.T) {
	book := newTestBook()
	openVolume(t, book, "vol-a", 1, 1000)
	attachExtent(t, book, "vol-a", "ext-a", 200)
	placeExtent(t, book, "vol-a", "ext-a", 0)
	attachExtent(t, book, "vol-a", "ext-b", 100)
	placeExtent(t, book, "vol-a", "ext-b", 500)
	openVolume(t, book, "vol-b", 1, 500)
	attachExtent(t, book, "vol-b", "ext-c", 50)
	openVolume(t, book, "vol-c", 1, 100)
	if err := book.Retire("vol-c"); err != nil {
		t.Fatalf("Retire(c) failed: %v", err)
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
	restored := impl.NewExtentQuotaBook(testQuotaLimits())
	if err := restored.LoadLedger(snapshot); err != nil {
		t.Fatalf("LoadLedger failed: %v", err)
	}
	if got := restored.Limits(); got != testQuotaLimits() {
		t.Fatalf("restored Limits() = %+v, want %+v", got, testQuotaLimits())
	}
	if view, ok := restored.Volume("vol-a"); !ok || view.Used != 300 || view.Extents != 2 {
		t.Fatalf("restored Volume() = %+v/%v, want 300 bytes over two extents", view, ok)
	}
	if got := restored.Remaining("vol-a"); got != 700 {
		t.Fatalf("restored Remaining() = %d, want 700", got)
	}
	if extent, ok := restored.Extent("vol-a", "ext-b"); !ok || extent.Start != 500 || !extent.Committed {
		t.Fatalf("restored Extent() = %+v/%v, want ext-b placed at 500", extent, ok)
	}
	if span, ok := restored.SpanAt("vol-a", 550); !ok || span.Extent != "ext-b" {
		t.Fatalf("restored SpanAt(550) = %+v/%v, want ext-b", span, ok)
	}
	if span, ok := restored.SpanAt("vol-a", 50); !ok || span.Extent != "ext-a" {
		t.Fatalf("restored SpanAt(50) = %+v/%v, want ext-a", span, ok)
	}
	if tombstones := restored.Tombstones(); len(tombstones) != 1 || tombstones[0] != "vol-c" {
		t.Fatalf("restored Tombstones() = %+v, want [vol-c]", tombstones)
	}
	if stats := restored.Stats(); stats.Live != 2 || stats.Bytes != 350 || stats.Tombstones != 1 {
		t.Fatalf("restored stats = %+v, want two live extents, 350 bytes and one tombstone", stats)
	}
	attachExtent(t, restored, "vol-a", "ext-d", 100)
	placeExtent(t, restored, "vol-a", "ext-d", 900)
	if got := restored.Remaining("vol-a"); got != 600 {
		t.Fatalf("Remaining() after restore and place = %d, want 600", got)
	}
}

func TestLoadLedgerRejectsMalformedAndKeepsState(t *testing.T) {
	book := newTestBook()
	openVolume(t, book, "vol-a", 1, 1000)
	attachExtent(t, book, "vol-a", "ext-a", 40)
	placeExtent(t, book, "vol-a", "ext-a", 0)
	if err := book.LoadLedger(impl.BookSnapshot{}); !errors.Is(err, impl.ErrBadSnapshot) {
		t.Fatalf("empty snapshot error = %v, want ErrBadSnapshot", err)
	}
	if got := book.Remaining("vol-a"); got != 960 {
		t.Fatalf("Remaining() after rejected load = %d, want 960", got)
	}
	if _, ok := book.Extent("vol-a", "ext-a"); !ok {
		t.Fatalf("Extent() missing after rejected load")
	}
	if got := len(book.VolumeIDs()); got != 1 {
		t.Fatalf("len(VolumeIDs()) after rejected load = %d, want 1", got)
	}
	if stats := book.Stats(); stats.Live != 1 || stats.Bytes != 40 {
		t.Fatalf("stats = %+v, want one live extent holding 40 bytes", stats)
	}
}

// Concurrency.

func TestConcurrentCommitDifferentVolumes(t *testing.T) {
	book := newTestBook()
	const workers = 8
	for i := 0; i < workers; i++ {
		openVolume(t, book, volumeID(i), 1, 100)
	}
	var wg sync.WaitGroup
	errs := make([]error, workers)
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func(i int) {
			defer wg.Done()
			if _, err := book.Attach(volumeID(i), "ext-main", 50); err != nil {
				errs[i] = err
				return
			}
			_, errs[i] = book.Commit(volumeID(i), "ext-main", 0)
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("volume %d failed: %v", i, err)
		}
	}
	for i := 0; i < workers; i++ {
		if view, ok := book.Volume(volumeID(i)); !ok || view.Used != 50 {
			t.Fatalf("Volume(%q) = %+v/%v, want fifty reserved bytes", volumeID(i), view, ok)
		}
		if _, ok := book.SpanAt(volumeID(i), 0); !ok {
			t.Fatalf("SpanAt(%q, 0) missing after the concurrent place", volumeID(i))
		}
	}
	if stats := book.Stats(); stats.Live != workers || stats.Bytes != workers*50 {
		t.Fatalf("stats = %+v, want %d live extents holding %d bytes", stats, workers, workers*50)
	}
}

func volumeID(i int) string {
	return "vol-" + string(rune('a'+i))
}
