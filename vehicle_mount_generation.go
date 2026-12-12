package task

// mountQuota tracks the load budget of one mount point. It shares the vehicle
// budget and the outstanding mounting quota with the vehicle table.
type mountQuota struct {
	capacity int
	loaded   int
}

// available reports the load budget still free.
func (q mountQuota) available() int {
	if q.loaded >= q.capacity {
		return 0
	}
	return q.capacity - q.loaded
}

// fits reports whether one load charge stays inside the budget.
func (q mountQuota) fits(load int) bool {
	return load > 0 && q.loaded+load <= q.capacity
}

// charge books one load charge and reports whether it fit.
func (q *mountQuota) charge(load int) bool {
	if !q.fits(load) {
		return false
	}
	q.loaded += load
	return true
}

// release returns one load charge to the budget.
func (q *mountQuota) release(load int) {
	if load <= 0 {
		return
	}
	if load >= q.loaded {
		q.loaded = 0
		return
	}
	q.loaded -= load
}

// vehicleTombstone records one retired vehicle together with the load that was
// charged to it when it retired.
type vehicleTombstone struct {
	id         string
	generation uint64
	mountings  int
	loaded     int
}

// tombstoneLog keeps retired vehicle records in retirement order.
type tombstoneLog struct {
	order []string
	byID  map[string]vehicleTombstone
}

// newTombstoneLog builds an empty tombstone log.
func newTombstoneLog() *tombstoneLog {
	return &tombstoneLog{byID: make(map[string]vehicleTombstone)}
}

// add appends one retired vehicle record if the identifier is new.
func (t *tombstoneLog) add(record vehicleTombstone) {
	if _, ok := t.byID[record.id]; ok {
		return
	}
	t.order = append(t.order, record.id)
	t.byID[record.id] = record
}

// prune keeps the newest records and reports how many older records were
// discarded.
func (t *tombstoneLog) prune(keep int) int {
	if keep < 0 {
		keep = 0
	}
	if keep >= len(t.order) {
		return 0
	}
	discard := len(t.order) - keep
	for _, id := range t.order[:discard] {
		delete(t.byID, id)
	}
	t.order = append([]string(nil), t.order[discard:]...)
	return discard
}

// Retire marks one vehicle as retired and writes its tombstone.
func (b *VehicleMountBook) Retire(vehicleID string) error {
	return errNotImplemented
}

// Retired reports whether one vehicle has been tombstoned.
func (b *VehicleMountBook) Retired(vehicleID string) bool {
	return false
}

// ExportLedger writes the whole book into one opaque snapshot.
func (b *VehicleMountBook) ExportLedger() (MountSnapshot, error) {
	return MountSnapshot{}, errNotImplemented
}

// LoadLedger replaces the whole book with one exported snapshot.
func (b *VehicleMountBook) LoadLedger(snapshot MountSnapshot) error {
	return errNotImplemented
}
