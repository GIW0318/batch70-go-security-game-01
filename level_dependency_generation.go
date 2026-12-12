package task

// Open registers a level generation with its own budget.
func (l *LevelDependencyLedger) Open(levelID string, generation uint64, budget int) (LevelView, error) {
	return LevelView{}, errNotImplemented
}

// Generation reports the current generation of one level.
func (l *LevelDependencyLedger) Generation(levelID string) uint64 {
	return 0
}

// Retire marks one level as retired and writes its tombstone.
func (l *LevelDependencyLedger) Retire(levelID string) error {
	return errNotImplemented
}

// Retired reports whether one level has been tombstoned.
func (l *LevelDependencyLedger) Retired(levelID string) bool {
	return false
}

// Tombstones lists the retired level identifiers in retirement order.
func (l *LevelDependencyLedger) Tombstones() []string {
	return nil
}

// Tombstone returns the tombstone record of one retired level.
func (l *LevelDependencyLedger) Tombstone(levelID string) (TombstoneView, bool) {
	return TombstoneView{}, false
}
