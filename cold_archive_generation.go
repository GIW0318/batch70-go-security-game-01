package task

// Open registers one archive generation and reports its view.
func (l *ColdArchiveLedger) Open(archiveID string, generation uint64, capacity int) (ArchiveView, error) {
	return ArchiveView{}, errNotImplemented
}

// Generation reports the current generation of one archive.
func (l *ColdArchiveLedger) Generation(archiveID string) uint64 {
	return 0
}

// Retire marks one archive as retired and writes its tombstone.
func (l *ColdArchiveLedger) Retire(archiveID string) error {
	return errNotImplemented
}

// Retired reports whether one archive has been tombstoned.
func (l *ColdArchiveLedger) Retired(archiveID string) bool {
	return false
}

// Tombstones lists the tombstoned archive identifiers in write order.
func (l *ColdArchiveLedger) Tombstones() []string {
	return nil
}

// Tombstone returns the newest tombstone record of one archive.
func (l *ColdArchiveLedger) Tombstone(archiveID string) (ArchiveTombstone, bool) {
	return ArchiveTombstone{}, false
}

// PruneTombstones keeps the newest tombstone records and reports how many
// older records were discarded.
func (l *ColdArchiveLedger) PruneTombstones(keep int) int {
	return 0
}
