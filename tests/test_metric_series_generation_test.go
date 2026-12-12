package task

import (
	"errors"
	"sync"
	"testing"

	impl "gsb/batch70-go-infra-metric-series-index"
)

// Generation, retirement and export.

func TestOpenNextGenerationResetsLabelsAndMerges(t *testing.T) {
	index := newTestIndex()
	openSeries(t, index, "http.requests", 1, 300)
	attachLabel(t, index, "http.requests", "route", "/checkout", 70)
	commitMerge(t, index, "http.requests", 1, 1, "route")
	next := openSeries(t, index, "http.requests", 2, 120)
	if next.Generation != 2 || next.Capacity != 120 || next.Used != 0 || next.Labels != 0 || next.Merges != 0 {
		t.Fatalf("series view = %+v, want a clean generation 2 with a capacity of 120", next)
	}
	if _, ok := index.Label("http.requests", "route"); ok {
		t.Fatalf("Label() still reports a label of the old generation")
	}
	if got := index.Outstanding("http.requests"); got != 0 {
		t.Fatalf("Outstanding() after the rebuild = %d, want 0", got)
	}
	if _, err := index.Commit("http.requests", 1, 2, "method"); !errors.Is(err, impl.ErrStaleGeneration) {
		t.Fatalf("commit on the old generation error = %v, want ErrStaleGeneration", err)
	}
	attachLabel(t, index, "http.requests", "method", "GET", 20)
	commitMerge(t, index, "http.requests", 2, 2, "method")
	if got := index.Remaining("http.requests"); got != 100 {
		t.Fatalf("Remaining() = %d, want 100", got)
	}
	if stats := index.Stats(); stats.Labels != 1 || stats.Points != 20 || stats.Merges != 1 {
		t.Fatalf("stats = %+v, want one label and one merge", stats)
	}
}

func TestRetireWritesTombstoneAndPrune(t *testing.T) {
	index := newTestIndex()
	if err := index.Retire("http.missing"); !errors.Is(err, impl.ErrSeriesNotFound) {
		t.Fatalf("unknown retire error = %v, want ErrSeriesNotFound", err)
	}
	openSeries(t, index, "http.requests", 1, 300)
	attachLabel(t, index, "http.requests", "route", "/checkout", 50)
	commitMerge(t, index, "http.requests", 1, 1, "route")
	if err := index.Retire("http.requests"); !errors.Is(err, impl.ErrSeriesBusy) {
		t.Fatalf("retire with a sealed merge error = %v, want ErrSeriesBusy", err)
	}
	if err := index.Rollback("http.requests", 1); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if err := index.Retire("http.requests"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	if !index.Retired("http.requests") {
		t.Fatalf("Retired() = false, want true")
	}
	if view, ok := index.Series("http.requests"); !ok || !view.Retired || view.Used != 0 || view.Labels != 0 || view.Merges != 0 {
		t.Fatalf("Series() = %+v/%v, want a clean retired series", view, ok)
	}
	tombstone, ok := index.Tombstone("http.requests")
	if !ok || tombstone.Series != "http.requests" || tombstone.Generation != 1 || tombstone.Labels != 1 || tombstone.Points != 50 || tombstone.Merges != 1 {
		t.Fatalf("Tombstone() = %+v/%v, want one tombstone holding the purged label", tombstone, ok)
	}
	if _, err := index.Commit("http.requests", 1, 2, "method"); !errors.Is(err, impl.ErrSeriesRetired) {
		t.Fatalf("commit after retire error = %v, want ErrSeriesRetired", err)
	}
	if _, err := index.Attach("http.requests", "method", "GET", 10); !errors.Is(err, impl.ErrSeriesRetired) {
		t.Fatalf("attach after retire error = %v, want ErrSeriesRetired", err)
	}
	if err := index.Retire("http.requests"); !errors.Is(err, impl.ErrSeriesRetired) {
		t.Fatalf("repeated retire error = %v, want ErrSeriesRetired", err)
	}
	for _, series := range []string{"http.errors", "http.latency"} {
		openSeries(t, index, series, 1, 20)
		if err := index.Retire(series); err != nil {
			t.Fatalf("Retire(%q) failed: %v", series, err)
		}
	}
	if got := len(index.Tombstones()); got != 3 {
		t.Fatalf("len(Tombstones()) = %d, want 3", got)
	}
	if got := index.PruneTombstones(2); got != 1 {
		t.Fatalf("PruneTombstones(2) = %d, want 1", got)
	}
	if got := len(index.Tombstones()); got != 2 {
		t.Fatalf("len(Tombstones()) = %d, want 2", got)
	}
	if got := index.PruneTombstones(0); got != 2 {
		t.Fatalf("PruneTombstones(0) = %d, want 2", got)
	}
	if _, ok := index.Tombstone("http.requests"); ok {
		t.Fatalf("Tombstone() still reports the pruned series")
	}
}

func TestRetireRejectsOutstandingMerge(t *testing.T) {
	index := newTestIndex()
	openSeries(t, index, "http.requests", 1, 200)
	attachLabel(t, index, "http.requests", "route", "/checkout", 30)
	commitMerge(t, index, "http.requests", 1, 4, "route")
	if err := index.Retire("http.requests"); !errors.Is(err, impl.ErrSeriesBusy) {
		t.Fatalf("retire with an outstanding merge error = %v, want ErrSeriesBusy", err)
	}
	if got := len(index.SeriesIDs()); got != 1 {
		t.Fatalf("len(SeriesIDs()) after rejected retire = %d, want 1", got)
	}
	if got := index.Outstanding("http.requests"); got != 1 {
		t.Fatalf("Outstanding() after rejected retire = %d, want 1", got)
	}
}

// Export and load.

func TestExportLoadRoundTripRestoresIndex(t *testing.T) {
	index := newTestIndex()
	openSeries(t, index, "http.requests", 1, 400)
	attachLabel(t, index, "http.requests", "route", "/checkout", 60)
	commitMerge(t, index, "http.requests", 1, 1, "route")
	openSeries(t, index, "http.errors", 1, 100)
	attachLabel(t, index, "http.errors", "code", "503", 10)
	if err := index.Retire("http.errors"); err != nil {
		t.Fatalf("Retire failed: %v", err)
	}
	snapshot, err := index.ExportLedger()
	if err != nil {
		t.Fatalf("ExportLedger failed: %v", err)
	}
	if got := index.EncodedSize(); got <= 0 {
		t.Fatalf("EncodedSize() = %d, want a positive byte count", got)
	}
	if got := index.CachedBytes(); got <= 0 {
		t.Fatalf("CachedBytes() = %d, want a positive byte count", got)
	}
	restored := impl.NewMetricSeriesIndex(testLimits())
	if err := restored.LoadLedger(snapshot); err != nil {
		t.Fatalf("LoadLedger failed: %v", err)
	}
	if got := restored.Limits(); got != testLimits() {
		t.Fatalf("restored Limits() = %+v, want %+v", got, testLimits())
	}
	view, ok := restored.Series("http.requests")
	if !ok || view.Generation != 1 || view.Capacity != 400 || view.Used != 60 || view.Labels != 1 || view.Merges != 1 {
		t.Fatalf("restored Series() = %+v/%v, want one merged label holding sixty points", view, ok)
	}
	if entry, ok := restored.Label("http.requests", "route"); !ok || !entry.Merged || entry.Points != 60 {
		t.Fatalf("restored Label() = %+v/%v, want the merged label", entry, ok)
	}
	if sealed, ok := restored.Merge("http.requests", 1); !ok || sealed.Label != "route" || sealed.Points != 60 {
		t.Fatalf("restored Merge() = %+v/%v, want the sealed merge", sealed, ok)
	}
	if got := restored.Outstanding("http.requests"); got != 1 {
		t.Fatalf("restored Outstanding() = %d, want 1", got)
	}
	if got := restored.Remaining("http.requests"); got != 340 {
		t.Fatalf("restored Remaining() = %d, want 340", got)
	}
	if tombstones := restored.Tombstones(); len(tombstones) != 1 || tombstones[0].Series != "http.errors" || tombstones[0].Labels != 1 || tombstones[0].Points != 10 {
		t.Fatalf("restored Tombstones() = %+v, want the retired series tombstone", tombstones)
	}
	if stats := restored.Stats(); stats.Series != 1 || stats.Retired != 1 || stats.Labels != 1 || stats.Points != 60 || stats.Merges != 1 || stats.Tombstones != 1 {
		t.Fatalf("restored stats = %+v, want one active series and one tombstone", stats)
	}
	attachLabel(t, restored, "http.requests", "method", "GET", 20)
	commitMerge(t, restored, "http.requests", 1, 2, "method")
	if got := restored.Outstanding("http.requests"); got != 2 {
		t.Fatalf("Outstanding() after restore and commit = %d, want 2", got)
	}
}

func TestLoadLedgerRejectsMalformedAndKeepsState(t *testing.T) {
	index := newTestIndex()
	openSeries(t, index, "http.requests", 1, 200)
	attachLabel(t, index, "http.requests", "route", "/checkout", 25)
	commitMerge(t, index, "http.requests", 1, 1, "route")
	if err := index.LoadLedger(impl.SeriesSnapshot{}); !errors.Is(err, impl.ErrBadSnapshot) {
		t.Fatalf("empty snapshot error = %v, want ErrBadSnapshot", err)
	}
	if got := index.Remaining("http.requests"); got != 175 {
		t.Fatalf("Remaining() after rejected load = %d, want 175", got)
	}
	if entry, ok := index.Label("http.requests", "route"); !ok || !entry.Merged {
		t.Fatalf("Label() after rejected load = %+v/%v, want the merged label", entry, ok)
	}
	if got := index.Outstanding("http.requests"); got != 1 {
		t.Fatalf("Outstanding() after rejected load = %d, want 1", got)
	}
	if got := len(index.SeriesIDs()); got != 1 {
		t.Fatalf("len(SeriesIDs()) after rejected load = %d, want 1", got)
	}
}

// Concurrency and rebuilds.

func TestConcurrentAttachDifferentLabels(t *testing.T) {
	limits := testLimits()
	limits.MaxLabelsPerSeries = 8
	limits.MaxPointsPerSeries = 1000
	index := impl.NewMetricSeriesIndex(limits)
	openSeries(t, index, "http.requests", 1, 800)
	const workers = 8
	var wg sync.WaitGroup
	errs := make([]error, workers)
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func(i int) {
			defer wg.Done()
			_, errs[i] = index.Attach("http.requests", labelID(i), "v", 10)
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("label %d attach failed: %v", i, err)
		}
	}
	if got := len(index.Labels("http.requests")); got != workers {
		t.Fatalf("len(Labels()) = %d, want %d", got, workers)
	}
	if got := index.Remaining("http.requests"); got != 800-workers*10 {
		t.Fatalf("Remaining() = %d, want %d", got, 800-workers*10)
	}
	if stats := index.Stats(); stats.Labels != workers || stats.Points != workers*10 {
		t.Fatalf("stats = %+v, want %d labels and %d points", stats, workers, workers*10)
	}
}

func TestGenerationRebuildReleasesPoints(t *testing.T) {
	index := newTestIndex()
	openSeries(t, index, "http.requests", 1, 100)
	attachLabel(t, index, "http.requests", "route", "/checkout", 90)
	if _, err := index.Attach("http.requests", "method", "GET", 20); !errors.Is(err, impl.ErrQuotaExhausted) {
		t.Fatalf("over capacity error = %v, want ErrQuotaExhausted", err)
	}
	rebuilt := openSeries(t, index, "http.requests", 2, 100)
	if rebuilt.Used != 0 || rebuilt.Labels != 0 {
		t.Fatalf("rebuilt series = %+v, want the old points released", rebuilt)
	}
	if got := index.Remaining("http.requests"); got != 100 {
		t.Fatalf("Remaining() after rebuild = %d, want 100", got)
	}
	reused := attachLabel(t, index, "http.requests", "method", "GET", 20)
	if reused.Generation != 2 || reused.Points != 20 || reused.Merged {
		t.Fatalf("label after rebuild = %+v, want a pending label of the new generation", reused)
	}
	if got := index.Remaining("http.requests"); got != 80 {
		t.Fatalf("Remaining() after rebuild and attach = %d, want 80", got)
	}
}
