package task

// ExportLedger writes the whole index into one opaque snapshot.
func (i *MetricSeriesIndex) ExportLedger() (SeriesSnapshot, error) {
	return SeriesSnapshot{}, errNotImplemented
}

// LoadLedger replaces the whole index with one exported snapshot.
func (i *MetricSeriesIndex) LoadLedger(snapshot SeriesSnapshot) error {
	return errNotImplemented
}

// CachedBytes reports the bytes held by the current index state.
func (i *MetricSeriesIndex) CachedBytes() int64 {
	return 0
}

// EncodedSize reports the byte length of the last exported snapshot.
func (i *MetricSeriesIndex) EncodedSize() int {
	return 0
}
