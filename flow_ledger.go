package task

// Retire marks one flow as retired and writes its timeout tombstone.
func (l *FlowTableLedger) Retire(flowID string) error {
	return errNotImplemented
}

// Retired reports whether one flow has been tombstoned.
func (l *FlowTableLedger) Retired(flowID string) bool {
	return false
}

// Tombstones lists the retired flow identifiers in retirement order.
func (l *FlowTableLedger) Tombstones() []string {
	return nil
}

// Tombstone returns the newest tombstone record of one flow.
func (l *FlowTableLedger) Tombstone(flowID string) (FlowTombstone, bool) {
	return FlowTombstone{}, false
}

// PruneTombstones keeps the newest tombstone records and reports how many
// older records were discarded.
func (l *FlowTableLedger) PruneTombstones(keep int) int {
	return 0
}

// ByteTotal reports the bytes held by all active flows.
func (l *FlowTableLedger) ByteTotal() int {
	return 0
}

// ExportLedger writes the whole ledger into one opaque snapshot.
func (l *FlowTableLedger) ExportLedger() (FlowSnapshot, error) {
	return FlowSnapshot{}, errNotImplemented
}

// LoadLedger replaces the whole ledger with one exported snapshot.
func (l *FlowTableLedger) LoadLedger(snapshot FlowSnapshot) error {
	return errNotImplemented
}

// CachedBytes reports the bytes held by the current ledger state.
func (l *FlowTableLedger) CachedBytes() int64 {
	return 0
}

// EncodedSize reports the byte length of the last exported snapshot.
func (l *FlowTableLedger) EncodedSize() int {
	return 0
}
