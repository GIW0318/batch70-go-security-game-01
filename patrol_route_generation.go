package task

// waypointTable keeps the staged and committed waypoints of one route. The
// ordered list is the merge index; the tombstone index shares the same quota
// and generation as the route table.
type waypointTable struct {
	staged    map[string]WaypointView
	committed map[string]WaypointView
	order     []string
	compares  int64
}

// newWaypointTable builds an empty waypoint table.
func newWaypointTable() *waypointTable {
	return &waypointTable{
		staged:    make(map[string]WaypointView),
		committed: make(map[string]WaypointView),
	}
}

// merge inserts one waypoint into the ordered list and counts key comparisons.
func (t *waypointTable) merge(view WaypointView) {
	lo, hi := 0, len(t.order)
	for lo < hi {
		mid := int(uint(lo+hi) >> 1)
		t.compares++
		if t.committed[t.order[mid]].Position < view.Position {
			lo = mid + 1
		} else {
			hi = mid
		}
	}
	t.order = append(t.order, "")
	copy(t.order[lo+1:], t.order[lo:])
	t.order[lo] = view.Key
	t.committed[view.Key] = view
}

// ordered copies the committed waypoints in position order.
func (t *waypointTable) ordered() []WaypointView {
	out := make([]WaypointView, 0, len(t.order))
	for _, key := range t.order {
		out = append(out, t.committed[key])
	}
	return out
}

// committedCount reports how many waypoints are committed.
func (t *waypointTable) committedCount() int {
	return len(t.committed)
}

// stagedCount reports how many waypoints wait for a commit.
func (t *waypointTable) stagedCount() int {
	return len(t.staged)
}

// reset clears both halves of the table.
func (t *waypointTable) reset() {
	t.staged = make(map[string]WaypointView)
	t.committed = make(map[string]WaypointView)
	t.order = nil
}

// tombstoneIndex keeps the retired waypoint records in retirement order.
type tombstoneIndex struct {
	order []string
	byID  map[string]RouteTombstone
}

// newTombstoneIndex builds an empty tombstone index.
func newTombstoneIndex() *tombstoneIndex {
	return &tombstoneIndex{byID: make(map[string]RouteTombstone)}
}

// add appends one retired waypoint record if the key is new.
func (t *tombstoneIndex) add(record RouteTombstone) {
	if _, ok := t.byID[record.Key]; ok {
		return
	}
	t.order = append(t.order, record.Key)
	t.byID[record.Key] = record
}

// compact discards the oldest records above the keep bound and reports how many
// records were discarded.
func (t *tombstoneIndex) compact(keep int) int {
	if keep < 0 {
		keep = 0
	}
	if keep >= len(t.order) {
		return 0
	}
	discard := len(t.order) - keep
	for _, key := range t.order[:discard] {
		delete(t.byID, key)
	}
	t.order = append([]string(nil), t.order[discard:]...)
	return discard
}

// ids copies the retired waypoint keys in retirement order.
func (t *tombstoneIndex) ids() []string {
	out := make([]string, len(t.order))
	copy(out, t.order)
	return out
}

// bytes reports the resident bytes of the recorded keys.
func (t *tombstoneIndex) bytes() int64 {
	var total int64
	for _, key := range t.order {
		total += int64(len(key) + len(t.byID[key].Key))
	}
	return total
}

// Retire retires one route and writes a tombstone for every committed
// waypoint.
func (x *PatrolRouteIndex) Retire(routeID string) error {
	return errNotImplemented
}

// Retired reports whether one route has been retired.
func (x *PatrolRouteIndex) Retired(routeID string) bool {
	return false
}

// Tombstones lists the retired waypoint keys in retirement order.
func (x *PatrolRouteIndex) Tombstones() []string {
	return nil
}

// Tombstone returns the tombstone record of one retired waypoint.
func (x *PatrolRouteIndex) Tombstone(key string) (RouteTombstone, bool) {
	return RouteTombstone{}, false
}

// CompactTombstones keeps the newest tombstone records and reports how many
// older records were discarded.
func (x *PatrolRouteIndex) CompactTombstones(keep int) int {
	return 0
}

// TombstoneBytes reports the resident bytes held by the tombstone records.
func (x *PatrolRouteIndex) TombstoneBytes() int64 {
	return 0
}

// TombstoneCompares reports the key comparisons spent on tombstone lookups.
func (x *PatrolRouteIndex) TombstoneCompares() int64 {
	return 0
}
