package task

// Generation reports the current generation of one managed process.
func (l *ProcessIntegrityLedger) Generation(process string) uint64 {
	return 0
}

// Retire marks one managed process as retired and writes its tombstone.
func (l *ProcessIntegrityLedger) Retire(process string) error {
	return errNotImplemented
}

// Retired reports whether one managed process has been retired.
func (l *ProcessIntegrityLedger) Retired(process string) bool {
	return false
}

// Tombstones lists the retired managed processes in retirement order.
func (l *ProcessIntegrityLedger) Tombstones() []ProcessTombstone {
	return nil
}

// Tombstone returns the tombstone record of one retired managed process.
func (l *ProcessIntegrityLedger) Tombstone(process string) (ProcessTombstone, bool) {
	return ProcessTombstone{}, false
}
