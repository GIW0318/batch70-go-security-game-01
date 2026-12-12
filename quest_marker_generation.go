package task

// generationTable keeps the stamp of every marker generation together with the
// tombstones of completed markers. It is the second half of the index and shares
// the same marker quota and registration order as the marker table.
type generationTable struct {
	stamps    map[string]uint64
	tombstone map[string]TombstoneRecord
	retireSeq []string
}

// newGenerationTable builds an empty generation table.
func newGenerationTable() generationTable {
	return generationTable{
		stamps:    make(map[string]uint64),
		tombstone: make(map[string]TombstoneRecord),
	}
}

// stamp reports the current generation of one marker.
func (g *generationTable) stamp(id string) uint64 {
	return g.stamps[id]
}

// advance bumps the generation of one marker and reports the new value.
func (g *generationTable) advance(id string) uint64 {
	next := g.stamps[id] + 1
	g.stamps[id] = next
	return next
}

// reset replaces the generation of one marker.
func (g *generationTable) reset(id string, generation uint64) {
	g.stamps[id] = generation
}

// record writes the tombstone of one completed marker.
func (g *generationTable) record(id string, view TombstoneRecord) {
	if _, ok := g.tombstone[id]; ok {
		return
	}
	g.tombstone[id] = view
	g.retireSeq = append(g.retireSeq, id)
}

// tombstoned reports whether one marker has been completed.
func (g *generationTable) tombstoned(id string) bool {
	_, ok := g.tombstone[id]
	return ok
}

// tombstoneOf returns the tombstone record of one completed marker.
func (g *generationTable) tombstoneOf(id string) (TombstoneRecord, bool) {
	record, ok := g.tombstone[id]
	return record, ok
}

// retiredIDs copies the tombstoned identifiers in completion order.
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

// sortedBatchKeys sorts the batch numbers of one batch table.
func sortedBatchKeys(batches map[uint64]BatchView) []uint64 {
	keys := make([]uint64, 0, len(batches))
	for key := range batches {
		keys = append(keys, key)
	}
	for i := 1; i < len(keys); i++ {
		for j := i; j > 0 && keys[j] < keys[j-1]; j-- {
			keys[j], keys[j-1] = keys[j-1], keys[j]
		}
	}
	return keys
}

// stagedBatchList copies the staged batches of one marker in batch order.
func stagedBatchList(entry *markerEntry) []BatchView {
	keys := sortedBatchKeys(entry.staged)
	out := make([]BatchView, 0, len(keys))
	for _, key := range keys {
		out = append(out, entry.staged[key])
	}
	return out
}

// committedBatchList copies the committed batches of one marker in batch order.
func committedBatchList(entry *markerEntry) []BatchView {
	keys := sortedBatchKeys(entry.batches)
	out := make([]BatchView, 0, len(keys))
	for _, key := range keys {
		out = append(out, entry.batches[key])
	}
	return out
}

// batchBytes estimates the resident bytes of one batch table.
func batchBytes(batches map[uint64]BatchView) int64 {
	var total int64
	for _, batch := range batches {
		total += int64(len(batch.Marker) + 40)
	}
	return total
}

// Generation reports the current generation of one marker.
func (i *QuestMarkerTombstoneIndex) Generation(markerID string) uint64 {
	return 0
}

// Completions reports how many completions one marker has accumulated.
func (i *QuestMarkerTombstoneIndex) Completions(markerID string) int {
	return 0
}

// Completed reports whether one marker has run out of remaining completions.
func (i *QuestMarkerTombstoneIndex) Completed(markerID string) bool {
	return false
}

// StagedBatches lists the staged completion batches of one marker in batch
// order.
func (i *QuestMarkerTombstoneIndex) StagedBatches(markerID string) []BatchView {
	return nil
}

// Tombstones lists the tombstoned marker identifiers in completion order.
func (i *QuestMarkerTombstoneIndex) Tombstones() []string {
	return nil
}

// Tombstone returns the tombstone record of one completed marker.
func (i *QuestMarkerTombstoneIndex) Tombstone(markerID string) (TombstoneRecord, bool) {
	return TombstoneRecord{}, false
}

// PruneTombstones keeps the newest tombstone records and reports how many
// older records were discarded.
func (i *QuestMarkerTombstoneIndex) PruneTombstones(keep int) int {
	return 0
}

// CompactTombstones folds the older tombstone records of each quest into the
// newest record of that quest and reports how many records were folded.
func (i *QuestMarkerTombstoneIndex) CompactTombstones() int {
	return 0
}
