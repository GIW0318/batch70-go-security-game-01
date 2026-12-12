package task

// generationRow is one policy generation plus its tombstone marker.
type generationRow struct {
	view       Generation
	tombstoned bool
}

// generationBook is the generation and tombstone side of the ledger.
type generationBook struct {
	rows       map[string]map[uint64]*generationRow
	tombstones map[string]uint64
}

// newGenerationBook builds an empty generation table.
func newGenerationBook() generationBook {
	return generationBook{
		rows:       make(map[string]map[uint64]*generationRow),
		tombstones: make(map[string]uint64),
	}
}

// rowsOf returns the generation rows of one policy.
func (b generationBook) rowsOf(policyID string) map[uint64]*generationRow {
	return b.rows[policyID]
}
