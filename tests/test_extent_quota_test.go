package task

import (
	"errors"
	"testing"

	impl "gsb/batch70-go-infra-extent-allocation-quota"
)

func testQuotaLimits() impl.QuotaLimits {
	return impl.QuotaLimits{
		MaxVolumes:          8,
		MaxExtentsPerVolume: 4,
		MaxBytesPerVolume:   1000,
		MaxRequestLength:    512,
		MaxTombstones:       4,
	}
}

func newTestBook() *impl.ExtentQuotaBook {
	return impl.NewExtentQuotaBook(testQuotaLimits())
}

func openVolume(t *testing.T, book *impl.ExtentQuotaBook, id string, generation uint64, capacity int) impl.VolumeView {
	t.Helper()
	view, err := book.Open(id, generation, capacity)
	if err != nil {
		t.Fatalf("Open(%q, %d, %d) failed: %v", id, generation, capacity, err)
	}
	return view
}

func attachExtent(t *testing.T, book *impl.ExtentQuotaBook, id, extent string, length int) impl.ExtentView {
	t.Helper()
	view, err := book.Attach(id, extent, length)
	if err != nil {
		t.Fatalf("Attach(%q, %q, %d) failed: %v", id, extent, length, err)
	}
	return view
}

func placeExtent(t *testing.T, book *impl.ExtentQuotaBook, id, extent string, start int) impl.ExtentView {
	t.Helper()
	view, err := book.Commit(id, extent, start)
	if err != nil {
		t.Fatalf("Commit(%q, %q, %d) failed: %v", id, extent, start, err)
	}
	return view
}

// Construction and limits.

func TestNewBookStartsEmptyAndOpensVolume(t *testing.T) {
	book := newTestBook()
	if got := len(book.VolumeIDs()); got != 0 {
		t.Fatalf("len(VolumeIDs()) = %d, want 0", got)
	}
	if _, ok := book.Volume("vol-a"); ok {
		t.Fatalf("Volume(vol-a) reported an unregistered volume")
	}
	if got := book.Remaining("vol-a"); got != 0 {
		t.Fatalf("Remaining() = %d, want 0", got)
	}
	view := openVolume(t, book, "vol-a", 1, 1000)
	if view.ID != "vol-a" || view.Generation != 1 || view.Capacity != 1000 || view.Used != 0 || view.Extents != 0 || view.Retired {
		t.Fatalf("volume view = %+v, want generation 1 with a capacity of 1000", view)
	}
	if got := book.Remaining("vol-a"); got != 1000 {
		t.Fatalf("Remaining() = %d, want 1000", got)
	}
	if stats := book.Stats(); stats.Volumes != 1 || stats.Live != 0 || stats.Bytes != 0 {
		t.Fatalf("stats = %+v, want one volume without bytes", stats)
	}
}

func TestApplyLimitsReplacesAndReportsLimits(t *testing.T) {
	book := newTestBook()
	limits := impl.QuotaLimits{
		MaxVolumes:          3,
		MaxExtentsPerVolume: 2,
		MaxBytesPerVolume:   200,
		MaxRequestLength:    64,
		MaxTombstones:       2,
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
	openVolume(t, book, "vol-a", 1, 64)
	if got := book.Remaining("vol-a"); got != 64 {
		t.Fatalf("Remaining() = %d, want 64", got)
	}
	if got := book.Limits(); got != limits {
		t.Fatalf("Limits() after open = %+v, want the accepted bounds", got)
	}
}

func TestApplyLimitsRejectsInvalidAndKeepsOld(t *testing.T) {
	book := newTestBook()
	cases := []impl.QuotaLimits{
		{MaxVolumes: 0, MaxExtentsPerVolume: 4, MaxBytesPerVolume: 1000, MaxRequestLength: 512, MaxTombstones: 4},
		{MaxVolumes: 8, MaxExtentsPerVolume: 0, MaxBytesPerVolume: 1000, MaxRequestLength: 512, MaxTombstones: 4},
		{MaxVolumes: 8, MaxExtentsPerVolume: 4, MaxBytesPerVolume: 0, MaxRequestLength: 512, MaxTombstones: 4},
		{MaxVolumes: 8, MaxExtentsPerVolume: 4, MaxBytesPerVolume: 1000, MaxRequestLength: 0, MaxTombstones: 4},
		{MaxVolumes: 8, MaxExtentsPerVolume: 4, MaxBytesPerVolume: 1000, MaxRequestLength: 512, MaxTombstones: 0},
	}
	for i, invalid := range cases {
		if _, err := book.ApplyLimits(invalid); !errors.Is(err, impl.ErrInvalidArgument) {
			t.Fatalf("case %d: ApplyLimits error = %v, want ErrInvalidArgument", i, err)
		}
	}
	if got := book.Limits(); got != testQuotaLimits() {
		t.Fatalf("Limits() = %+v, want the original bounds", got)
	}
}

// Main lifecycle.

func TestAttachReservesLength(t *testing.T) {
	book := newTestBook()
	openVolume(t, book, "vol-a", 1, 1000)
	view := attachExtent(t, book, "vol-a", "ext-a", 200)
	if view.Volume != "vol-a" || view.Extent != "ext-a" || view.Length != 200 || view.Generation != 1 || view.Committed {
		t.Fatalf("extent = %+v, want a pending 200 byte request", view)
	}
	if got := book.Remaining("vol-a"); got != 800 {
		t.Fatalf("Remaining() = %d, want 800", got)
	}
	if stored, ok := book.Volume("vol-a"); !ok || stored.Used != 200 || stored.Extents != 1 {
		t.Fatalf("Volume() = %+v/%v, want 200 reserved bytes over one extent", stored, ok)
	}
	if extents := book.Extents("vol-a"); len(extents) != 1 || extents[0].Extent != "ext-a" {
		t.Fatalf("Extents() = %+v, want [ext-a]", extents)
	}
	if _, ok := book.SpanAt("vol-a", 0); ok {
		t.Fatalf("SpanAt() reported a span before the extent was placed")
	}
	if stats := book.Stats(); stats.Extents != 1 || stats.Live != 0 || stats.Bytes != 200 {
		t.Fatalf("stats = %+v, want one pending extent reserving 200 bytes", stats)
	}
}

func TestCommitPlacesExtentAtOffset(t *testing.T) {
	book := newTestBook()
	openVolume(t, book, "vol-a", 1, 1000)
	attachExtent(t, book, "vol-a", "ext-a", 300)
	placed := placeExtent(t, book, "vol-a", "ext-a", 100)
	if placed.Start != 100 || placed.Length != 300 || !placed.Committed || placed.Generation != 1 {
		t.Fatalf("placed extent = %+v, want the 300 byte span placed at 100", placed)
	}
	if span, ok := book.SpanAt("vol-a", 200); !ok || span.Extent != "ext-a" {
		t.Fatalf("SpanAt(200) = %+v/%v, want ext-a", span, ok)
	}
	if span, ok := book.SpanAt("vol-a", 399); !ok || span.Extent != "ext-a" {
		t.Fatalf("SpanAt(399) = %+v/%v, want the last covered offset", span, ok)
	}
	if _, ok := book.SpanAt("vol-a", 400); ok {
		t.Fatalf("SpanAt(400) reported a span past the placed extent")
	}
	if stored, ok := book.Extent("vol-a", "ext-a"); !ok || !stored.Committed || stored.Start != 100 {
		t.Fatalf("Extent() = %+v/%v, want the placed extent", stored, ok)
	}
	if got := book.Remaining("vol-a"); got != 700 {
		t.Fatalf("Remaining() = %d, want 700", got)
	}
	if stats := book.Stats(); stats.Live != 1 || stats.Bytes != 300 {
		t.Fatalf("stats = %+v, want one live extent holding 300 bytes", stats)
	}
}

func TestRollbackReleasesExtentBytes(t *testing.T) {
	book := newTestBook()
	openVolume(t, book, "vol-a", 1, 1000)
	attachExtent(t, book, "vol-a", "ext-a", 250)
	placeExtent(t, book, "vol-a", "ext-a", 0)
	if err := book.Rollback("vol-a", "ext-a"); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if _, ok := book.Extent("vol-a", "ext-a"); ok {
		t.Fatalf("Extent() still reports the rolled back extent")
	}
	if _, ok := book.SpanAt("vol-a", 0); ok {
		t.Fatalf("SpanAt() still reports the rolled back span")
	}
	if got := book.Remaining("vol-a"); got != 1000 {
		t.Fatalf("Remaining() = %d, want 1000", got)
	}
	attachExtent(t, book, "vol-a", "ext-b", 100)
	if err := book.Rollback("vol-a", "ext-b"); err != nil {
		t.Fatalf("Rollback(b) failed: %v", err)
	}
	if got := book.Remaining("vol-a"); got != 1000 {
		t.Fatalf("Remaining() after the pending rollback = %d, want 1000", got)
	}
	if stats := book.Stats(); stats.RolledBack != 2 || stats.Live != 0 || stats.Bytes != 0 {
		t.Fatalf("stats = %+v, want two rollbacks and no live bytes", stats)
	}
}

func TestSpanLookupFindsCoveringExtent(t *testing.T) {
	book := newTestBook()
	openVolume(t, book, "vol-a", 1, 1000)
	attachExtent(t, book, "vol-a", "ext-a", 100)
	placeExtent(t, book, "vol-a", "ext-a", 0)
	attachExtent(t, book, "vol-a", "ext-b", 200)
	placeExtent(t, book, "vol-a", "ext-b", 400)
	cases := []struct {
		offset int
		want   string
		found  bool
	}{
		{0, "ext-a", true},
		{99, "ext-a", true},
		{100, "", false},
		{399, "", false},
		{400, "ext-b", true},
		{599, "ext-b", true},
		{600, "", false},
	}
	for _, c := range cases {
		span, ok := book.SpanAt("vol-a", c.offset)
		if ok != c.found || span.Extent != c.want {
			t.Fatalf("SpanAt(%d) = %+v/%v, want %q/%v", c.offset, span, ok, c.want, c.found)
		}
	}
	if got := len(book.Extents("vol-a")); got != 2 {
		t.Fatalf("len(Extents()) = %d, want 2", got)
	}
}

// Rejections.

func TestOpenRejectsDuplicateStaleAndRetired(t *testing.T) {
	book := newTestBook()
	openVolume(t, book, "vol-a", 1, 100)
	if _, err := book.Open("vol-a", 1, 100); !errors.Is(err, impl.ErrVolumeExists) {
		t.Fatalf("duplicate volume error = %v, want ErrVolumeExists", err)
	}
	if _, err := book.Open("vol-b", 0, 100); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero generation error = %v, want ErrInvalidArgument", err)
	}
	next := openVolume(t, book, "vol-a", 2, 200)
	if next.Generation != 2 || next.Capacity != 200 || next.Used != 0 {
		t.Fatalf("next generation = %+v, want generation 2 with a capacity of 200", next)
	}
	if _, err := book.Open("vol-a", 1, 100); !errors.Is(err, impl.ErrStaleGeneration) {
		t.Fatalf("stale generation error = %v, want ErrStaleGeneration", err)
	}
	attachExtent(t, book, "vol-a", "ext-a", 10)
	if _, err := book.Open("vol-a", 3, 300); !errors.Is(err, impl.ErrVolumeBusy) {
		t.Fatalf("re-provision with an extent error = %v, want ErrVolumeBusy", err)
	}
	if err := book.Rollback("vol-a", "ext-a"); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if err := book.Retire("vol-a"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if _, err := book.Open("vol-a", 3, 300); !errors.Is(err, impl.ErrVolumeRetired) {
		t.Fatalf("open after retire error = %v, want ErrVolumeRetired", err)
	}
}
