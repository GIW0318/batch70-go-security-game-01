package task

// Open registers a bus generation and reports its view.
func (l *LoudnessMeterLedger) Open(busID string, generation uint64, budget int) (BusView, error) {
	return BusView{}, errNotImplemented
}

// Generation reports the current generation of one bus.
func (l *LoudnessMeterLedger) Generation(busID string) uint64 {
	return 0
}

// Retire removes one meter point and writes its tombstone.
func (l *LoudnessMeterLedger) Retire(busID, point string) error {
	return errNotImplemented
}

// Retired reports whether one meter point has been tombstoned.
func (l *LoudnessMeterLedger) Retired(busID, point string) bool {
	return false
}

// Tombstones lists the retired meter point identifiers in retirement order.
func (l *LoudnessMeterLedger) Tombstones() []string {
	return nil
}

// Tombstone returns the tombstone record of one retired meter point.
func (l *LoudnessMeterLedger) Tombstone(busID, point string) (MeterTombstone, bool) {
	return MeterTombstone{}, false
}

// PruneTombstones keeps the newest tombstone records and reports how many
// older records were discarded.
func (l *LoudnessMeterLedger) PruneTombstones(keep int) int {
	return 0
}
