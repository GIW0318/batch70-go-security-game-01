package task

// Generation reports the current generation of one volume.
func (l *VolumeLedger) Generation(volumeID string) uint64 {
	return 0
}

// ReadOnly reports whether one volume has been frozen as read only.
func (l *VolumeLedger) ReadOnly(volumeID string) bool {
	return false
}

// Retire freezes one volume as read only and writes its tombstone.
func (l *VolumeLedger) Retire(volumeID string) error {
	return errNotImplemented
}

// Tombstones lists the frozen volumes in retirement order.
func (l *VolumeLedger) Tombstones() []VolumeTombstone {
	return nil
}

// Tombstone returns the tombstone record of one frozen volume.
func (l *VolumeLedger) Tombstone(volumeID string) (VolumeTombstone, bool) {
	return VolumeTombstone{}, false
}

// PruneTombstones keeps the newest tombstone records and reports how many
// older records were discarded.
func (l *VolumeLedger) PruneTombstones(keep int) int {
	return 0
}
