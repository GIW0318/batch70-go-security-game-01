package task

// secretEntry couples one public secret view with the generation rows and
// version index that share its quotas.
type secretEntry struct {
	view        Secret
	generations map[uint64]*generationEntry
	versionIDs  map[string]struct{}
}

// generationEntry is one generation row plus its tombstone marker and rewrap
// job.
type generationEntry struct {
	view       Generation
	tombstoned bool
	versionIDs map[string]struct{}
	rewrap     *RewrapJob
}

// generationTable is the generation and tombstone side of the ledger.
type generationTable struct {
	rows       map[string]map[uint64]*generationEntry
	tombstones map[string]uint64
}

// newGenerationTable builds an empty generation table.
func newGenerationTable() generationTable {
	return generationTable{
		rows:       make(map[string]map[uint64]*generationEntry),
		tombstones: make(map[string]uint64),
	}
}

// rewrapQueue holds the per-secret queue of generations waiting for their
// version references to be rewritten.
type rewrapQueue struct {
	jobs map[string][]*RewrapJob
}

// newRewrapQueue builds an empty rewrap queue.
func newRewrapQueue() rewrapQueue {
	return rewrapQueue{jobs: make(map[string][]*RewrapJob)}
}

// liveVersions counts the version references that still make a generation
// non-tombstonable.
func (g *generationEntry) liveVersions() int {
	if g == nil {
		return 0
	}
	return len(g.versionIDs)
}
