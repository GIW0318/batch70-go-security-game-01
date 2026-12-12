package task

import (
	"errors"
	"sync"
	"testing"

	impl "gsb/batch70-go-infra-metric-series-index"
)

func testLimits() impl.SeriesLimits {
	return impl.SeriesLimits{
		MaxSeries:           5,
		MaxLabelsPerSeries:  4,
		MaxPointsPerSeries:  1000,
		MaxOutstandingMerge: 4,
		MaxTombstones:       6,
	}
}

func newTestIndex() *impl.MetricSeriesIndex {
	return impl.NewMetricSeriesIndex(testLimits())
}

func openSeries(t *testing.T, index *impl.MetricSeriesIndex, series string, generation uint64, capacity int) impl.SeriesView {
	t.Helper()
	view, err := index.Open(series, generation, capacity)
	if err != nil {
		t.Fatalf("Open(%q, %d, %d) failed: %v", series, generation, capacity, err)
	}
	return view
}

func attachLabel(t *testing.T, index *impl.MetricSeriesIndex, series, label, value string, points int) impl.LabelView {
	t.Helper()
	entry, err := index.Attach(series, label, value, points)
	if err != nil {
		t.Fatalf("Attach(%q, %q, %q, %d) failed: %v", series, label, value, points, err)
	}
	return entry
}

func commitMerge(t *testing.T, index *impl.MetricSeriesIndex, series string, generation uint64, batch uint64, label string) impl.MergeView {
	t.Helper()
	sealed, err := index.Commit(series, generation, batch, label)
	if err != nil {
		t.Fatalf("Commit(%q, %d, %d, %q) failed: %v", series, generation, batch, label, err)
	}
	return sealed
}

// Construction and limits.

func TestNewIndexStartsEmptyAndOpensSeries(t *testing.T) {
	index := newTestIndex()
	if got := len(index.SeriesIDs()); got != 0 {
		t.Fatalf("len(SeriesIDs()) = %d, want 0", got)
	}
	if got := index.Limits(); got != testLimits() {
		t.Fatalf("Limits() = %+v, want %+v", got, testLimits())
	}
	view := openSeries(t, index, "http.requests", 1, 500)
	if view.ID != "http.requests" || view.Generation != 1 || view.Capacity != 500 || view.Used != 0 || view.Labels != 0 || view.Merges != 0 || view.Retired {
		t.Fatalf("series view = %+v, want generation 1 with a capacity of 500", view)
	}
	if got := index.Remaining("http.requests"); got != 500 {
		t.Fatalf("Remaining() = %d, want 500", got)
	}
	if stats := index.Stats(); stats.Series != 1 || stats.Labels != 0 || stats.Points != 0 || stats.Merges != 0 {
		t.Fatalf("stats = %+v, want one series without labels", stats)
	}
}

func TestApplyLimitsReplacesAndRejectsInvalid(t *testing.T) {
	index := newTestIndex()
	limits := impl.SeriesLimits{
		MaxSeries:           2,
		MaxLabelsPerSeries:  2,
		MaxPointsPerSeries:  60,
		MaxOutstandingMerge: 2,
		MaxTombstones:       2,
	}
	applied, err := index.ApplyLimits(limits)
	if err != nil {
		t.Fatalf("ApplyLimits failed: %v", err)
	}
	if applied != limits {
		t.Fatalf("applied limits = %+v, want %+v", applied, limits)
	}
	if got := index.Limits(); got != limits {
		t.Fatalf("Limits() = %+v, want %+v", got, limits)
	}
	cases := []impl.SeriesLimits{
		{MaxSeries: 0, MaxLabelsPerSeries: 2, MaxPointsPerSeries: 60, MaxOutstandingMerge: 2, MaxTombstones: 2},
		{MaxSeries: 2, MaxLabelsPerSeries: 0, MaxPointsPerSeries: 60, MaxOutstandingMerge: 2, MaxTombstones: 2},
		{MaxSeries: 2, MaxLabelsPerSeries: 2, MaxPointsPerSeries: 0, MaxOutstandingMerge: 2, MaxTombstones: 2},
		{MaxSeries: 2, MaxLabelsPerSeries: 2, MaxPointsPerSeries: 60, MaxOutstandingMerge: 0, MaxTombstones: 2},
		{MaxSeries: 2, MaxLabelsPerSeries: 2, MaxPointsPerSeries: 60, MaxOutstandingMerge: 2, MaxTombstones: 0},
	}
	for i, invalid := range cases {
		if _, err := index.ApplyLimits(invalid); !errors.Is(err, impl.ErrInvalidArgument) {
			t.Fatalf("case %d: ApplyLimits error = %v, want ErrInvalidArgument", i, err)
		}
	}
	if got := index.Limits(); got != limits {
		t.Fatalf("Limits() = %+v, want the accepted bounds", got)
	}
}

// Main lifecycle.

func TestOpenRegistersSeriesGeneration(t *testing.T) {
	index := newTestIndex()
	view := openSeries(t, index, "http.requests", 3, 450)
	if view.ID != "http.requests" || view.Generation != 3 || view.Capacity != 450 || view.Used != 0 || view.Labels != 0 || view.Merges != 0 || view.Retired {
		t.Fatalf("series view = %+v, want generation 3 with a capacity of 450", view)
	}
	if stored, ok := index.Series("http.requests"); !ok || stored.Capacity != 450 || stored.Generation != 3 {
		t.Fatalf("Series() = %+v/%v, want the registered series", stored, ok)
	}
	if got := index.Generation("http.requests"); got != 3 {
		t.Fatalf("Generation() = %d, want 3", got)
	}
	if ids := index.SeriesIDs(); len(ids) != 1 || ids[0] != "http.requests" {
		t.Fatalf("SeriesIDs() = %+v, want [http.requests]", ids)
	}
	if stats := index.Stats(); stats.Series != 1 || stats.Labels != 0 {
		t.Fatalf("stats = %+v, want one series without labels", stats)
	}
}

func TestAttachRegistersLabelSet(t *testing.T) {
	index := newTestIndex()
	openSeries(t, index, "http.requests", 1, 500)
	entry := attachLabel(t, index, "http.requests", "route", "/checkout", 60)
	if entry.Series != "http.requests" || entry.Label != "route" || entry.Value != "/checkout" || entry.Points != 60 || entry.Generation != 1 || entry.Merged {
		t.Fatalf("label = %+v, want a pending label holding sixty points", entry)
	}
	if stored, ok := index.Label("http.requests", "route"); !ok || stored.Points != 60 || stored.Merged {
		t.Fatalf("Label() = %+v/%v, want the registered label", stored, ok)
	}
	if labels := index.Labels("http.requests"); len(labels) != 1 || labels[0].Value != "/checkout" {
		t.Fatalf("Labels() = %+v, want one label set", labels)
	}
	if got := index.Remaining("http.requests"); got != 440 {
		t.Fatalf("Remaining() = %d, want 440", got)
	}
	if stats := index.Stats(); stats.Labels != 1 || stats.Points != 60 {
		t.Fatalf("stats = %+v, want one label holding sixty points", stats)
	}
}

func TestCommitMergesBatchAndRollbackUnmerges(t *testing.T) {
	index := newTestIndex()
	openSeries(t, index, "http.requests", 1, 500)
	attachLabel(t, index, "http.requests", "route", "/checkout", 60)
	sealed := commitMerge(t, index, "http.requests", 1, 7, "route")
	if sealed.Series != "http.requests" || sealed.Batch != 7 || sealed.Label != "route" || sealed.Points != 60 || sealed.Generation != 1 {
		t.Fatalf("merge = %+v, want batch 7 merging the route label", sealed)
	}
	if got := index.Outstanding("http.requests"); got != 1 {
		t.Fatalf("Outstanding() = %d, want 1", got)
	}
	if entry, ok := index.Label("http.requests", "route"); !ok || !entry.Merged {
		t.Fatalf("Label() = %+v/%v, want a merged label", entry, ok)
	}
	if stored, ok := index.Merge("http.requests", 7); !ok || stored.Points != 60 {
		t.Fatalf("Merge() = %+v/%v, want the sealed merge", stored, ok)
	}
	if err := index.Rollback("http.requests", 7); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if entry, ok := index.Label("http.requests", "route"); !ok || entry.Merged {
		t.Fatalf("Label() after rollback = %+v/%v, want a pending label", entry, ok)
	}
	if got := index.Outstanding("http.requests"); got != 0 {
		t.Fatalf("Outstanding() after rollback = %d, want 0", got)
	}
	if merges := index.Merges("http.requests"); len(merges) != 0 {
		t.Fatalf("Merges() after rollback = %+v, want none", merges)
	}
	if err := index.Rollback("http.requests", 8); !errors.Is(err, impl.ErrMergeNotFound) {
		t.Fatalf("unknown batch rollback error = %v, want ErrMergeNotFound", err)
	}
	if stats := index.Stats(); stats.RolledBack != 1 || stats.Merges != 0 || stats.Points != 60 {
		t.Fatalf("stats = %+v, want one rollback with the label still holding sixty points", stats)
	}
}

// Rejections.

func TestOpenRejectsStaleAndDuplicateGeneration(t *testing.T) {
	index := newTestIndex()
	openSeries(t, index, "http.requests", 1, 300)
	if _, err := index.Open("http.requests", 1, 300); !errors.Is(err, impl.ErrSeriesExists) {
		t.Fatalf("duplicate generation error = %v, want ErrSeriesExists", err)
	}
	if _, err := index.Open("http.requests", 0, 300); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero generation error = %v, want ErrInvalidArgument", err)
	}
	next := openSeries(t, index, "http.requests", 2, 320)
	if next.Generation != 2 || next.Capacity != 320 {
		t.Fatalf("next generation = %+v, want generation 2 with a capacity of 320", next)
	}
	if _, err := index.Open("http.requests", 1, 300); !errors.Is(err, impl.ErrStaleGeneration) {
		t.Fatalf("stale generation error = %v, want ErrStaleGeneration", err)
	}
}

func TestAttachRejectsDuplicateAndZeroPoints(t *testing.T) {
	index := newTestIndex()
	openSeries(t, index, "http.requests", 1, 500)
	attachLabel(t, index, "http.requests", "route", "/checkout", 60)
	if _, err := index.Attach("http.requests", "route", "/cart", 20); !errors.Is(err, impl.ErrLabelExists) {
		t.Fatalf("duplicate label error = %v, want ErrLabelExists", err)
	}
	if _, err := index.Attach("http.requests", "method", "GET", 0); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("zero points error = %v, want ErrInvalidArgument", err)
	}
	if _, err := index.Attach("http.requests", "method", "", 10); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("empty value error = %v, want ErrInvalidArgument", err)
	}
	if _, err := index.Attach("http.requests", "", "GET", 10); !errors.Is(err, impl.ErrInvalidArgument) {
		t.Fatalf("empty label error = %v, want ErrInvalidArgument", err)
	}
	if _, err := index.Attach("http.missing", "method", "GET", 10); !errors.Is(err, impl.ErrSeriesNotFound) {
		t.Fatalf("unknown series error = %v, want ErrSeriesNotFound", err)
	}
	if got := len(index.Labels("http.requests")); got != 1 {
		t.Fatalf("len(Labels()) after rejections = %d, want 1", got)
	}
}

func TestCommitRejectsDuplicateBatchAndLabel(t *testing.T) {
	index := newTestIndex()
	openSeries(t, index, "http.requests", 1, 500)
	attachLabel(t, index, "http.requests", "route", "/checkout", 40)
	attachLabel(t, index, "http.requests", "method", "GET", 40)
	if _, err := index.Commit("http.requests", 2, 1, "route"); !errors.Is(err, impl.ErrStaleGeneration) {
		t.Fatalf("stale generation error = %v, want ErrStaleGeneration", err)
	}
	if _, err := index.Commit("http.requests", 1, 1, "host"); !errors.Is(err, impl.ErrLabelNotFound) {
		t.Fatalf("unknown label error = %v, want ErrLabelNotFound", err)
	}
	commitMerge(t, index, "http.requests", 1, 1, "route")
	if _, err := index.Commit("http.requests", 1, 1, "method"); !errors.Is(err, impl.ErrMergeExists) {
		t.Fatalf("duplicate batch error = %v, want ErrMergeExists", err)
	}
	if _, err := index.Commit("http.requests", 1, 2, "route"); !errors.Is(err, impl.ErrLabelMerged) {
		t.Fatalf("repeated label error = %v, want ErrLabelMerged", err)
	}
	if got := index.Remaining("http.requests"); got != 420 {
		t.Fatalf("Remaining() after rejections = %d, want 420", got)
	}
	if stats := index.Stats(); stats.Rejected == 0 || stats.Merges != 1 {
		t.Fatalf("stats = %+v, want one merge and recorded rejections", stats)
	}
}

// Quotas.

func TestSeriesQuotaRejectsExtraSeries(t *testing.T) {
	limits := testLimits()
	limits.MaxSeries = 2
	index := impl.NewMetricSeriesIndex(limits)
	openSeries(t, index, "http.requests", 1, 100)
	openSeries(t, index, "http.errors", 1, 100)
	if _, err := index.Open("http.latency", 1, 100); !errors.Is(err, impl.ErrSeriesCap) {
		t.Fatalf("series over capacity error = %v, want ErrSeriesCap", err)
	}
	if err := index.Retire("http.requests"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	openSeries(t, index, "http.latency", 1, 100)
	if got := len(index.SeriesIDs()); got != 2 {
		t.Fatalf("len(SeriesIDs()) = %d, want 2 active series", got)
	}
}

func TestLabelAndMergeQuotaRejectsExtra(t *testing.T) {
	limits := testLimits()
	limits.MaxLabelsPerSeries = 2
	limits.MaxPointsPerSeries = 25
	limits.MaxOutstandingMerge = 1
	index := impl.NewMetricSeriesIndex(limits)
	openSeries(t, index, "http.requests", 1, 100)
	attachLabel(t, index, "http.requests", "route", "/checkout", 10)
	attachLabel(t, index, "http.requests", "method", "GET", 10)
	if _, err := index.Attach("http.requests", "host", "edge-1", 5); !errors.Is(err, impl.ErrLabelCap) {
		t.Fatalf("label over capacity error = %v, want ErrLabelCap", err)
	}
	commitMerge(t, index, "http.requests", 1, 1, "route")
	if _, err := index.Commit("http.requests", 1, 2, "method"); !errors.Is(err, impl.ErrMergeCap) {
		t.Fatalf("merge over capacity error = %v, want ErrMergeCap", err)
	}
	if err := index.Rollback("http.requests", 1); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	commitMerge(t, index, "http.requests", 1, 2, "method")
	openSeries(t, index, "http.errors", 1, 100)
	attachLabel(t, index, "http.errors", "code", "503", 10)
	if _, err := index.Attach("http.errors", "zone", "cn-north", 20); !errors.Is(err, impl.ErrQuotaExhausted) {
		t.Fatalf("point quota error = %v, want ErrQuotaExhausted", err)
	}
	if got := index.Outstanding("http.requests"); got != 1 {
		t.Fatalf("Outstanding() = %d, want 1", got)
	}
}

// Concurrency.

func TestConcurrentCommitDifferentBatches(t *testing.T) {
	limits := testLimits()
	limits.MaxLabelsPerSeries = 8
	limits.MaxPointsPerSeries = 1000
	limits.MaxOutstandingMerge = 8
	index := impl.NewMetricSeriesIndex(limits)
	openSeries(t, index, "http.requests", 1, 900)
	const workers = 8
	for i := 0; i < workers; i++ {
		attachLabel(t, index, "http.requests", labelID(i), "v", 10)
	}
	var wg sync.WaitGroup
	errs := make([]error, workers)
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func(i int) {
			defer wg.Done()
			_, errs[i] = index.Commit("http.requests", 1, uint64(i+1), labelID(i))
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("batch %d commit failed: %v", i+1, err)
		}
	}
	if got := index.Outstanding("http.requests"); got != workers {
		t.Fatalf("Outstanding() = %d, want %d", got, workers)
	}
	if got := index.Remaining("http.requests"); got != 900-workers*10 {
		t.Fatalf("Remaining() = %d, want %d", got, 900-workers*10)
	}
	for i := 0; i < workers; i++ {
		if sealed, ok := index.Merge("http.requests", uint64(i+1)); !ok || sealed.Label != labelID(i) || sealed.Points != 10 {
			t.Fatalf("batch %d = %+v/%v, want the sealed merge", i+1, sealed, ok)
		}
	}
	if stats := index.Stats(); stats.Merges != workers || stats.Rejected != 0 {
		t.Fatalf("stats = %+v, want %d sealed merges", stats, workers)
	}
}

func labelID(i int) string {
	return "label-" + string(rune('a'+i))
}
