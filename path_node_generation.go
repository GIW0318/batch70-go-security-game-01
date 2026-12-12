package task

// generationTable keeps the stamp of every node generation together with the
// tombstones of retired nodes. It is the second half of the index and shares
// the same node quota and registration order as the node table.
type generationTable struct {
	stamps    map[string]uint64
	tombstone map[string]TombstoneView
	retireSeq []string
}

// newGenerationTable builds an empty generation table.
func newGenerationTable() generationTable {
	return generationTable{
		stamps:    make(map[string]uint64),
		tombstone: make(map[string]TombstoneView),
	}
}

// stamp reports the current generation of one node.
func (g *generationTable) stamp(id string) uint64 {
	return g.stamps[id]
}

// advance bumps the generation of one node and reports the new value.
func (g *generationTable) advance(id string) uint64 {
	next := g.stamps[id] + 1
	g.stamps[id] = next
	return next
}

// reset replaces the generation of one node.
func (g *generationTable) reset(id string, generation uint64) {
	g.stamps[id] = generation
}

// record writes the tombstone of one retired node.
func (g *generationTable) record(id string, view TombstoneView) {
	if _, ok := g.tombstone[id]; ok {
		return
	}
	g.tombstone[id] = view
	g.retireSeq = append(g.retireSeq, id)
}

// tombstoned reports whether one node has been retired.
func (g *generationTable) tombstoned(id string) bool {
	_, ok := g.tombstone[id]
	return ok
}

// tombstoneOf returns the tombstone record of one retired node.
func (g *generationTable) tombstoneOf(id string) (TombstoneView, bool) {
	view, ok := g.tombstone[id]
	return view, ok
}

// retiredIDs copies the tombstoned identifiers in retirement order.
func (g *generationTable) retiredIDs() []string {
	out := make([]string, len(g.retireSeq))
	copy(out, g.retireSeq)
	return out
}

// prune keeps the newest tombstones and reports how many older records were
// dropped.
func (g *generationTable) prune(keep int) int {
	if keep < 0 {
		keep = 0
	}
	if keep >= len(g.retireSeq) {
		return 0
	}
	drop := len(g.retireSeq) - keep
	for _, id := range g.retireSeq[:drop] {
		delete(g.tombstone, id)
	}
	g.retireSeq = append([]string(nil), g.retireSeq[drop:]...)
	return drop
}

// Retire tombstones one node that holds no staged weight sample.
func (x *PathNodeIndex) Retire(nodeID string) error {
	return errNotImplemented
}

// Retired reports whether one node has been retired.
func (x *PathNodeIndex) Retired(nodeID string) bool {
	return false
}

// Tombstones lists the retired node identifiers in retirement order.
func (x *PathNodeIndex) Tombstones() []string {
	return nil
}

// Tombstone returns the tombstone record of one retired node.
func (x *PathNodeIndex) Tombstone(nodeID string) (TombstoneView, bool) {
	return TombstoneView{}, false
}

// PruneTombstones keeps the newest tombstone records and reports how many
// older records were discarded.
func (x *PathNodeIndex) PruneTombstones(keep int) int {
	return 0
}
