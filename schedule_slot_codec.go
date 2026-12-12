package task

// ExportLedger writes the whole ledger into one opaque snapshot.
func (l *ScheduleSlotLedger) ExportLedger() (ScheduleSnapshot, error) {
	return ScheduleSnapshot{}, errNotImplemented
}

// LoadLedger replaces the whole ledger with one exported snapshot.
func (l *ScheduleSlotLedger) LoadLedger(snapshot ScheduleSnapshot) error {
	return errNotImplemented
}

// CachedBytes reports the bytes held by the current ledger state.
func (l *ScheduleSlotLedger) CachedBytes() int64 {
	return 0
}

// PruneTombstones keeps the newest tombstone records and reports how many
// older records were discarded.
func (l *ScheduleSlotLedger) PruneTombstones(keep int) int {
	return 0
}
