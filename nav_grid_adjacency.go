package task

// committedEdges copies the adjacency table of one cell in neighbour order.
func committedEdges(cell *cellEntry) []EdgeView {
	keys := sortedEdgeKeys(cell.edges)
	out := make([]EdgeView, 0, len(keys))
	for _, key := range keys {
		out = append(out, cell.edges[key])
	}
	return out
}

// stagedEdgeList copies the staged edges of one cell in neighbour order.
func stagedEdgeList(cell *cellEntry) []EdgeView {
	keys := sortedEdgeKeys(cell.staged)
	out := make([]EdgeView, 0, len(keys))
	for _, key := range keys {
		out = append(out, cell.staged[key])
	}
	return out
}

// sortedEdgeKeys sorts the neighbour identifiers of one edge table.
func sortedEdgeKeys(edges map[string]EdgeView) []string {
	keys := make([]string, 0, len(edges))
	for key := range edges {
		keys = append(keys, key)
	}
	sortStrings(keys)
	return keys
}

// sortStrings orders identifiers lexicographically without pulling in the
// standard sort package at every call site.
func sortStrings(values []string) {
	for i := 1; i < len(values); i++ {
		for j := i; j > 0 && values[j] < values[j-1]; j-- {
			values[j], values[j-1] = values[j-1], values[j]
		}
	}
}

// totalWidth sums the widths of one edge table.
func totalWidth(edges map[string]EdgeView) int {
	var sum int
	for _, edge := range edges {
		sum += edge.Width
	}
	return sum
}

// mergedEdgeCount reports committed plus staged edges of one cell.
func mergedEdgeCount(cell *cellEntry) int {
	return len(cell.edges) + len(cell.staged)
}

// edgeBytes estimates the resident bytes of one cell edge table.
func edgeBytes(cell *cellEntry) int64 {
	var total int64
	for _, edge := range cell.edges {
		total += int64(len(edge.Cell) + len(edge.Neighbor) + 32)
	}
	for _, edge := range cell.staged {
		total += int64(len(edge.Cell) + len(edge.Neighbor) + 32)
	}
	return total
}

// Neighbor returns one committed neighbour edge of a cell.
func (x *NavGridIndex) Neighbor(cellID, neighbor string) (EdgeView, bool) {
	return EdgeView{}, false
}

// Neighbors lists the committed neighbour identifiers of one cell in order.
func (x *NavGridIndex) Neighbors(cellID string) []string {
	return nil
}

// EdgeCount reports how many committed edges one cell holds.
func (x *NavGridIndex) EdgeCount(cellID string) int {
	return 0
}

// EdgeTotal reports how many committed edges the whole index holds.
func (x *NavGridIndex) EdgeTotal() int {
	return 0
}

// StagedEdges lists the staged edges of one cell in neighbour order.
func (x *NavGridIndex) StagedEdges(cellID string) []EdgeView {
	return nil
}

// CachedBytes reports the bytes held by the current adjacency tables.
func (x *NavGridIndex) CachedBytes() int64 {
	return 0
}
