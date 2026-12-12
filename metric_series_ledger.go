// Package task keeps the metric series index of one observability pipeline.
package task

import (
	"errors"
	"sync"
)

// errNotImplemented marks behaviour that still has to be supplied.
var errNotImplemented = errors.New("not implemented")

// Errors reported by the metric series index.
var (
	ErrInvalidArgument = errors.New("invalid argument")
	ErrSeriesCap       = errors.New("metric series capacity exhausted")
	ErrSeriesExists    = errors.New("series generation already registered")
	ErrSeriesNotFound  = errors.New("metric series not found")
	ErrSeriesRetired   = errors.New("metric series retired")
	ErrSeriesBusy      = errors.New("series still holds unmerged batches")
	ErrStaleGeneration = errors.New("stale generation")
	ErrLabelExists     = errors.New("label already registered")
	ErrLabelNotFound   = errors.New("label not found")
	ErrLabelMerged     = errors.New("label already merged")
	ErrLabelCap        = errors.New("label capacity exhausted")
	ErrQuotaExhausted  = errors.New("sample point quota exhausted")
	ErrMergeExists     = errors.New("merge batch already sealed")
	ErrMergeNotFound   = errors.New("merge batch not found")
	ErrMergeCap        = errors.New("outstanding merge capacity exhausted")
	ErrTombstoneCap    = errors.New("tombstone capacity exhausted")
	ErrBadSnapshot     = errors.New("malformed metric series snapshot")
)

// SeriesLimits bounds one metric series index.
type SeriesLimits struct {
	MaxSeries           int
	MaxLabelsPerSeries  int
	MaxPointsPerSeries  int
	MaxOutstandingMerge int
	MaxTombstones       int
}

// SeriesView is the public view of one metric series generation.
type SeriesView struct {
	ID         string
	Generation uint64
	Capacity   int
	Used       int
	Labels     int
	Merges     int
	Retired    bool
}

// LabelView is the public view of one registered label set.
type LabelView struct {
	Series     string
	Label      string
	Value      string
	Points     int
	Generation uint64
	Merged     bool
}

// MergeView is the public view of one sealed merge batch.
type MergeView struct {
	Series     string
	Batch      uint64
	Label      string
	Points     int
	Generation uint64
}

// SeriesTombstone records one retired metric series.
type SeriesTombstone struct {
	Series     string
	Generation uint64
	Labels     int
	Points     int
	Merges     int
}

// SeriesStats counts the activity of one metric series index.
type SeriesStats struct {
	Series     int
	Retired    int
	Labels     int
	Points     int
	Merges     int
	RolledBack int
	Rejected   int
	Tombstones int
	Compares   int64
}

// SeriesSnapshot is an opaque export of a whole metric series index.
type SeriesSnapshot struct {
	payload []byte
}

// MetricSeriesIndex tracks metric series generations, labels and merge batches.
type MetricSeriesIndex struct {
	limits     SeriesLimits
	mu         sync.Mutex
	seq        uint64
	series     map[string]*seriesEntry
	tombstones []SeriesTombstone
	encoded    int
	stats      SeriesStats
}

// seriesEntry is the private record of one metric series generation.
type seriesEntry struct {
	view   SeriesView
	sealed int
	labels map[string]LabelView
	merges map[uint64]MergeView
}

// NewMetricSeriesIndex builds an empty index with the given bounds.
func NewMetricSeriesIndex(limits SeriesLimits) *MetricSeriesIndex {
	return &MetricSeriesIndex{
		limits: limits,
		series: make(map[string]*seriesEntry),
	}
}

// ApplyLimits replaces the bounds of the index and reports them.
func (i *MetricSeriesIndex) ApplyLimits(limits SeriesLimits) (SeriesLimits, error) {
	return SeriesLimits{}, errNotImplemented
}

// Limits returns the bounds the index runs with.
func (i *MetricSeriesIndex) Limits() SeriesLimits {
	return SeriesLimits{}
}

// Open registers one metric series generation or rebuilds it at a newer one.
func (i *MetricSeriesIndex) Open(series string, generation uint64, capacity int) (SeriesView, error) {
	return SeriesView{}, errNotImplemented
}

// Attach registers one label set and consumes its sample point quota.
func (i *MetricSeriesIndex) Attach(series, label, value string, points int) (LabelView, error) {
	return LabelView{}, errNotImplemented
}

// Commit seals one label set into a merge batch and marks it as merged.
func (i *MetricSeriesIndex) Commit(series string, generation uint64, batch uint64, label string) (MergeView, error) {
	return MergeView{}, errNotImplemented
}

// Rollback discards one sealed merge batch and returns its label to the index.
func (i *MetricSeriesIndex) Rollback(series string, batch uint64) error {
	return errNotImplemented
}

// Series returns the public view of one metric series generation.
func (i *MetricSeriesIndex) Series(series string) (SeriesView, bool) {
	return SeriesView{}, false
}

// SeriesIDs lists the identifiers of active metric series.
func (i *MetricSeriesIndex) SeriesIDs() []string {
	return nil
}

// Label returns one registered label set of a series.
func (i *MetricSeriesIndex) Label(series, label string) (LabelView, bool) {
	return LabelView{}, false
}

// Labels lists the registered label sets of one series.
func (i *MetricSeriesIndex) Labels(series string) []LabelView {
	return nil
}

// Merge returns one sealed merge batch of a series.
func (i *MetricSeriesIndex) Merge(series string, batch uint64) (MergeView, bool) {
	return MergeView{}, false
}

// Merges lists the sealed merge batches of one series generation.
func (i *MetricSeriesIndex) Merges(series string) []MergeView {
	return nil
}

// Outstanding reports the number of sealed merge batches of one series.
func (i *MetricSeriesIndex) Outstanding(series string) int {
	return 0
}

// Remaining reports the sample point quota still available to one series.
func (i *MetricSeriesIndex) Remaining(series string) int {
	return 0
}

// Stats reports the counters of the index.
func (i *MetricSeriesIndex) Stats() SeriesStats {
	return SeriesStats{}
}
