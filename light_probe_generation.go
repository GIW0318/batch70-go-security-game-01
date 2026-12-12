package task

// generationTable keeps the stamp of every light probe generation together
// with the tombstones of retired probes. It is the second half of the index
// and shares the same probe quota and registration order as the probe table.
type generationTable struct {
	stamps    map[string]uint64
	tombstone map[string]ProbeTombstone
	retireSeq []string
}

// newGenerationTable builds an empty generation table.
func newGenerationTable() generationTable {
	return generationTable{
		stamps:    make(map[string]uint64),
		tombstone: make(map[string]ProbeTombstone),
	}
}

// stamp reports the current generation of one probe.
func (g *generationTable) stamp(id string) uint64 {
	return g.stamps[id]
}

// advance bumps the generation of one probe and reports the new value.
func (g *generationTable) advance(id string) uint64 {
	next := g.stamps[id] + 1
	g.stamps[id] = next
	return next
}

// reset replaces the generation of one probe.
func (g *generationTable) reset(id string, generation uint64) {
	g.stamps[id] = generation
}

// record writes the tombstone of one retired probe.
func (g *generationTable) record(id string, view ProbeTombstone) {
	if _, ok := g.tombstone[id]; ok {
		return
	}
	g.tombstone[id] = view
	g.retireSeq = append(g.retireSeq, id)
}

// retired reports whether one probe has been tombstoned.
func (g *generationTable) retired(id string) bool {
	_, ok := g.tombstone[id]
	return ok
}

// tombstoneOf returns the tombstone record of one retired probe.
func (g *generationTable) tombstoneOf(id string) (ProbeTombstone, bool) {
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

// Generation reports the current generation of one probe.
func (x *LightProbeIndex) Generation(probeID string) uint64 {
	return 0
}

// Rebuild reorders the committed neighbourhood of one probe without changing
// its generation.
func (x *LightProbeIndex) Rebuild(probeID string) (ProbeView, error) {
	return ProbeView{}, errNotImplemented
}

// Retire tombstones one probe that holds no staged link.
func (x *LightProbeIndex) Retire(probeID string) (ProbeView, error) {
	return ProbeView{}, errNotImplemented
}

// Retired reports whether one probe has been tombstoned.
func (x *LightProbeIndex) Retired(probeID string) bool {
	return false
}

// Tombstones lists the retired probe identifiers in retirement order.
func (x *LightProbeIndex) Tombstones() []string {
	return nil
}

// Tombstone returns the tombstone record of one retired probe.
func (x *LightProbeIndex) Tombstone(probeID string) (ProbeTombstone, bool) {
	return ProbeTombstone{}, false
}

// PruneTombstones keeps the newest tombstone records and reports how many
// older records were discarded.
func (x *LightProbeIndex) PruneTombstones(keep int) int {
	return 0
}
