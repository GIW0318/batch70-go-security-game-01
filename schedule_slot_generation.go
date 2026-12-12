package task

// Open registers one scheduled task generation or switches to a newer one.
func (l *ScheduleSlotLedger) Open(taskID string, generation uint64, budget int) (TaskView, error) {
	return TaskView{}, errNotImplemented
}

// Generation reports the current generation of one scheduled task.
func (l *ScheduleSlotLedger) Generation(taskID string) uint64 {
	return 0
}

// Retire marks one task as retired and writes its tombstone.
func (l *ScheduleSlotLedger) Retire(taskID string) error {
	return errNotImplemented
}

// Retired reports whether one task has been tombstoned.
func (l *ScheduleSlotLedger) Retired(taskID string) bool {
	return false
}

// Tombstones lists the retired task identifiers in retirement order.
func (l *ScheduleSlotLedger) Tombstones() []string {
	return nil
}

// Tombstone returns the tombstone record of one retired task.
func (l *ScheduleSlotLedger) Tombstone(taskID string) (TriggerTombstone, bool) {
	return TriggerTombstone{}, false
}
