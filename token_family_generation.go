package task

// generationTable keeps the tombstone index shared by the family ledger.
type generationTable struct {
	marks map[string]*Tombstone
	order []string
}

// newGenerationTable builds an empty tombstone index.
func newGenerationTable() *generationTable {
	return &generationTable{marks: make(map[string]*Tombstone)}
}

// add records one tombstone.
func (g *generationTable) add(mark Tombstone) error {
	if _, ok := g.marks[mark.TokenID]; ok {
		return ErrTokenExists
	}
	stored := mark
	g.marks[mark.TokenID] = &stored
	g.order = append(g.order, mark.TokenID)
	return nil
}

// get returns one tombstone.
func (g *generationTable) get(tokenID string) (Tombstone, bool) {
	mark, ok := g.marks[tokenID]
	if !ok {
		return Tombstone{}, false
	}
	return *mark, true
}

// list returns every tombstone in revocation order.
func (g *generationTable) list() []Tombstone {
	result := make([]Tombstone, 0, len(g.order))
	for _, tokenID := range g.order {
		if mark, ok := g.marks[tokenID]; ok {
			result = append(result, *mark)
		}
	}
	return result
}

// count reports how many tombstones are held.
func (g *generationTable) count() int {
	return len(g.order)
}

// compact drops the oldest tombstones beyond keep.
func (g *generationTable) compact(keep int) int {
	if keep < 0 || keep >= len(g.order) {
		return 0
	}
	drop := len(g.order) - keep
	for _, tokenID := range g.order[:drop] {
		delete(g.marks, tokenID)
	}
	g.order = append([]string(nil), g.order[drop:]...)
	return drop
}

// descendantIDs lists root and every token derived from it in issuance order.
func descendantIDs(root string, tokens map[string]*tokenEntry, order []string) []string {
	children := make(map[string][]string)
	for _, tokenID := range order {
		entry, ok := tokens[tokenID]
		if !ok || entry.view.ParentID == "" {
			continue
		}
		children[entry.view.ParentID] = append(children[entry.view.ParentID], tokenID)
	}
	result := make([]string, 0, len(tokens))
	queue := []string{root}
	for len(queue) > 0 {
		tokenID := queue[0]
		queue = queue[1:]
		if _, ok := tokens[tokenID]; !ok {
			continue
		}
		result = append(result, tokenID)
		queue = append(queue, children[tokenID]...)
	}
	return result
}
