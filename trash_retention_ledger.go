package task

// Retire removes one trash entry after its retained bytes are returned and
// reports what was released.
func (l *TrashRetentionLedger) Retire(entryID string) (PurgeReport, error) {
	return PurgeReport{}, errNotImplemented
}

// Purged reports whether one trash entry has been purged.
func (l *TrashRetentionLedger) Purged(entryID string) bool {
	return false
}

// PurgeLog lists the purged trash entry identifiers in purge order.
func (l *TrashRetentionLedger) PurgeLog() []string {
	return nil
}

// Outstanding reports the retained bytes still held by one trash entry.
func (l *TrashRetentionLedger) Outstanding(entryID string) int64 {
	return 0
}

// CachedBytes reports the bytes held by the current ledger state.
func (l *TrashRetentionLedger) CachedBytes() int64 {
	return 0
}
