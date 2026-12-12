package task

// generationTable keeps the staged and sealed occluder batches of every node
// together with the tombstones of retired nodes. It is the second half of the
// index and shares the same quota and registration order as the node table.
type generationTable struct {
	staged    map[string][]OccluderRef
	sealed    map[string][]OccluderRef
	stamps    map[string]uint64
	tombstone map[string]int64
	retireSeq []string
}

// newGenerationTable builds an empty generation table.
func newGenerationTable() generationTable {
	return generationTable{
		staged:    make(map[string][]OccluderRef),
		sealed:    make(map[string][]OccluderRef),
		stamps:    make(map[string]uint64),
		tombstone: make(map[string]int64),
	}
}

// stageOccluder appends one occluder to the staged batch of a node.
func stageOccluder(g *generationTable, id string, ref OccluderRef) {
	g.staged[id] = append(g.staged[id], ref)
}

// stagedRefs copies the staged batch of one node.
func stagedRefs(g *generationTable, id string) []OccluderRef {
	refs := g.staged[id]
	out := make([]OccluderRef, len(refs))
	copy(out, refs)
	return out
}

// promoteGeneration moves the staged batch of one node into the sealed table
// and returns the new cache generation.
func promoteGeneration(g *generationTable, id string) uint64 {
	refs := g.staged[id]
	if len(refs) == 0 {
		return g.stamps[id]
	}
	next := g.stamps[id] + 1
	for i := range refs {
		refs[i].Generation = next
	}
	g.sealed[id] = append(g.sealed[id], refs...)
	delete(g.staged, id)
	g.stamps[id] = next
	return next
}

// discardStaged drops the staged batch of one node.
func discardStaged(g *generationTable, id string) {
	delete(g.staged, id)
}

// retireNode records a tombstone and drops the staged batch of one node.
func retireNode(g *generationTable, id string, at int64) {
	if _, ok := g.tombstone[id]; ok {
		return
	}
	g.tombstone[id] = at
	g.retireSeq = append(g.retireSeq, id)
	delete(g.staged, id)
}

// sealedRefs copies the sealed batch of one node.
func sealedRefs(g *generationTable, id string) []OccluderRef {
	refs := g.sealed[id]
	out := make([]OccluderRef, len(refs))
	copy(out, refs)
	return out
}

// committedGeneration reports the sealed generation of one node.
func committedGeneration(g *generationTable, id string) uint64 {
	return g.stamps[id]
}

// tombstoned reports whether one node has been retired.
func tombstoned(g *generationTable, id string) bool {
	_, ok := g.tombstone[id]
	return ok
}

// retiredList copies the tombstoned identifiers in retire order.
func retiredList(g *generationTable) []string {
	out := make([]string, len(g.retireSeq))
	copy(out, g.retireSeq)
	return out
}

// pendingCount reports how many occluders wait in the staged batch of a node.
func pendingCount(g *generationTable, id string) int {
	return len(g.staged[id])
}

// Commit promotes the staged batch of one node and bumps its cache generation.
func (x *QuadOccluderIndex) Commit(id string) (OccluderNode, error) {
	return OccluderNode{}, errNotImplemented
}

// Rollback discards the staged batch of one node without touching its sealed
// generation.
func (x *QuadOccluderIndex) Rollback(id string) (OccluderNode, error) {
	return OccluderNode{}, errNotImplemented
}

// Retire tombstones one node that has no active children.
func (x *QuadOccluderIndex) Retire(id string) (OccluderNode, error) {
	return OccluderNode{}, errNotImplemented
}

// NodeGeneration reports the sealed cache generation of one node.
func (x *QuadOccluderIndex) NodeGeneration(id string) uint64 {
	return 0
}

// LedgerGeneration reports the generation of the whole index.
func (x *QuadOccluderIndex) LedgerGeneration() uint64 {
	return 0
}

// RetiredNodes lists the tombstoned nodes in retire order.
func (x *QuadOccluderIndex) RetiredNodes() []string {
	return nil
}
