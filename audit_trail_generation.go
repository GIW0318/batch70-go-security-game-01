package task

// Open registers one audit trail generation or switches to a newer one.
func (l *AuditTrailIndex) Open(trailID string, generation uint64, capacity int) (TrailView, error) {
	return TrailView{}, errNotImplemented
}

// Generation reports the current generation of one audit trail.
func (l *AuditTrailIndex) Generation(trailID string) uint64 {
	return 0
}

// Retire marks one audit trail as retired and writes its tombstone.
func (l *AuditTrailIndex) Retire(trailID string) error {
	return errNotImplemented
}

// Retired reports whether one audit trail has been tombstoned.
func (l *AuditTrailIndex) Retired(trailID string) bool {
	return false
}

// Tombstones lists the retired audit trail identifiers in retirement order.
func (l *AuditTrailIndex) Tombstones() []string {
	return nil
}

// Tombstone returns the tombstone record of one retired audit trail.
func (l *AuditTrailIndex) Tombstone(trailID string) (TrailTombstone, bool) {
	return TrailTombstone{}, false
}

// TrailIDs lists the identifiers of active audit trails.
func (l *AuditTrailIndex) TrailIDs() []string {
	return nil
}
