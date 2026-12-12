package task

// Generation reports the current generation of one deploy batch.
func (l *DeployBatchLedger) Generation(batch string) uint64 {
	return 0
}

// Retire marks one deploy batch as retired and writes its tombstone.
func (l *DeployBatchLedger) Retire(batch string) error {
	return errNotImplemented
}

// Retired reports whether one deploy batch has been retired.
func (l *DeployBatchLedger) Retired(batch string) bool {
	return false
}

// Tombstones lists the retired deploy batches in retirement order.
func (l *DeployBatchLedger) Tombstones() []BatchTombstone {
	return nil
}

// Tombstone returns the tombstone record of one retired deploy batch.
func (l *DeployBatchLedger) Tombstone(batch string) (BatchTombstone, bool) {
	return BatchTombstone{}, false
}

// PruneTombstones keeps the newest tombstone records and reports how many
// older records were discarded.
func (l *DeployBatchLedger) PruneTombstones(keep int) int {
	return 0
}

// Outstanding reports the number of sealed push batches of one batch.
func (l *DeployBatchLedger) Outstanding(batch string) int {
	return 0
}

// Remaining reports the host quota still available to one deploy batch.
func (l *DeployBatchLedger) Remaining(batch string) int {
	return 0
}

// ExportLedger writes the whole ledger into one opaque snapshot.
func (l *DeployBatchLedger) ExportLedger() (DeploySnapshot, error) {
	return DeploySnapshot{}, errNotImplemented
}

// LoadLedger replaces the whole ledger with one exported snapshot.
func (l *DeployBatchLedger) LoadLedger(snapshot DeploySnapshot) error {
	return errNotImplemented
}
