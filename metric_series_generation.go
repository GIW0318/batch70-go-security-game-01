package task

// Generation reports the current generation of one metric series.
func (i *MetricSeriesIndex) Generation(series string) uint64 {
	return 0
}

// Retire marks one metric series as retired and writes its tombstone.
func (i *MetricSeriesIndex) Retire(series string) error {
	return errNotImplemented
}

// Retired reports whether one metric series has been retired.
func (i *MetricSeriesIndex) Retired(series string) bool {
	return false
}

// Tombstones lists the retired metric series in retirement order.
func (i *MetricSeriesIndex) Tombstones() []SeriesTombstone {
	return nil
}

// Tombstone returns the tombstone record of one retired metric series.
func (i *MetricSeriesIndex) Tombstone(series string) (SeriesTombstone, bool) {
	return SeriesTombstone{}, false
}

// PruneTombstones keeps the newest tombstone records and reports how many
// older records were discarded.
func (i *MetricSeriesIndex) PruneTombstones(keep int) int {
	return 0
}
