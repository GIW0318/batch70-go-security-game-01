package task

// Open registers one achievement generation and reports its view.
func (l *AchievementLedger) Open(achievementID string, generation uint64, target int) (AchievementView, error) {
	return AchievementView{}, errNotImplemented
}

// Retire marks one achievement as retired and writes its tombstone.
func (l *AchievementLedger) Retire(achievementID string) error {
	return errNotImplemented
}

// Retired reports whether one achievement has been retired.
func (l *AchievementLedger) Retired(achievementID string) bool {
	return false
}

// Generation reports the current generation of one achievement.
func (l *AchievementLedger) Generation(achievementID string) uint64 {
	return 0
}

// Tombstones lists the retired achievement identifiers in retirement order.
func (l *AchievementLedger) Tombstones() []string {
	return nil
}

// Tombstone returns the tombstone record of one retired achievement.
func (l *AchievementLedger) Tombstone(achievementID string) (TombstoneView, bool) {
	return TombstoneView{}, false
}

// PruneTombstones keeps the newest tombstone records and reports how many
// older records were discarded.
func (l *AchievementLedger) PruneTombstones(keep int) int {
	return 0
}
