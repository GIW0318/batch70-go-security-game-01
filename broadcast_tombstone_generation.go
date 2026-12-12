package task

// tombstoneTable keeps the retired broadcast records in retirement order and
// answers identifier lookups. It shares the same quota as the active broadcast
// table and is compacted from the oldest end.
type tombstoneTable struct {
	order []string
	byID  map[string]BroadcastTombstone
}

// newTombstoneTable builds an empty tombstone table.
func newTombstoneTable() *tombstoneTable {
	return &tombstoneTable{byID: make(map[string]BroadcastTombstone)}
}

// add appends one retired broadcast record if the identifier is new.
func (t *tombstoneTable) add(record BroadcastTombstone) {
	if _, ok := t.byID[record.ID]; ok {
		return
	}
	t.order = append(t.order, record.ID)
	t.byID[record.ID] = record
}

// prune discards the oldest records above the keep bound and reports how many
// records were discarded.
func (t *tombstoneTable) prune(keep int) int {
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

// ids copies the retired identifiers in retirement order.
func (t *tombstoneTable) ids() []string {
	out := make([]string, len(t.order))
	copy(out, t.order)
	return out
}

// bytes reports the resident bytes of the recorded identifiers.
func (t *tombstoneTable) bytes() int64 {
	var total int64
	for _, id := range t.order {
		total += int64(len(id) + len(t.byID[id].ID))
	}
	return total
}

// Retire marks one broadcast as retired and writes its tombstone.
func (l *BroadcastTombstoneLedger) Retire(broadcastID string) error {
	return errNotImplemented
}

// Retired reports whether one broadcast has been tombstoned.
func (l *BroadcastTombstoneLedger) Retired(broadcastID string) bool {
	return false
}

// Tombstones lists the retired broadcast identifiers in retirement order.
func (l *BroadcastTombstoneLedger) Tombstones() []string {
	return nil
}

// Tombstone returns the tombstone record of one retired broadcast.
func (l *BroadcastTombstoneLedger) Tombstone(broadcastID string) (BroadcastTombstone, bool) {
	return BroadcastTombstone{}, false
}

// PruneTombstones compacts the tombstone table down to the newest records and
// reports how many older records were discarded.
func (l *BroadcastTombstoneLedger) PruneTombstones(keep int) int {
	return 0
}

// TombstoneBytes reports the resident bytes held by the tombstone records.
func (l *BroadcastTombstoneLedger) TombstoneBytes() int64 {
	return 0
}

// TombstoneCompares reports the key comparisons spent on tombstone lookups.
func (l *BroadcastTombstoneLedger) TombstoneCompares() int64 {
	return 0
}
