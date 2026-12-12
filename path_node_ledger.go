package task

// mergedEdges copies the committed edge table of one node in target order.
func mergedEdges(node *nodeEntry) []EdgeView {
	keys := sortedEdgeKeys(node.edges)
	out := make([]EdgeView, 0, len(keys))
	for _, key := range keys {
		out = append(out, node.edges[key])
	}
	return out
}

// stagedEdgeList copies the staged weight samples of one node in target order.
func stagedEdgeList(node *nodeEntry) []EdgeView {
	keys := sortedSampleKeys(node.staged)
	out := make([]EdgeView, 0, len(keys))
	for _, key := range keys {
		sample := node.staged[key]
		out = append(out, EdgeView{
			Node:       node.view.ID,
			Target:     key,
			Weight:     sample.weight,
			Samples:    sample.samples,
			Generation: node.view.Generation,
		})
	}
	return out
}

// sortedEdgeKeys sorts the targets of one committed edge table.
func sortedEdgeKeys(edges map[string]EdgeView) []string {
	keys := make([]string, 0, len(edges))
	for key := range edges {
		keys = append(keys, key)
	}
	sortIDs(keys)
	return keys
}

// sortedSampleKeys sorts the targets of one staged sample table.
func sortedSampleKeys(samples map[string]*sampleSet) []string {
	keys := make([]string, 0, len(samples))
	for key := range samples {
		keys = append(keys, key)
	}
	sortIDs(keys)
	return keys
}

// sortIDs orders identifiers lexicographically without pulling in the standard
// sort package at every call site.
func sortIDs(values []string) {
	for i := 1; i < len(values); i++ {
		for j := i; j > 0 && values[j] < values[j-1]; j-- {
			values[j], values[j-1] = values[j-1], values[j]
		}
	}
}

// totalEdgeWeight sums the merged weights of one node.
func totalEdgeWeight(edges map[string]EdgeView) int {
	var sum int
	for _, edge := range edges {
		sum += edge.Weight
	}
	return sum
}

// totalNodeSamples sums the merged and staged sample counts of one node.
func totalNodeSamples(node *nodeEntry) int {
	var sum int
	for _, edge := range node.edges {
		sum += edge.Samples
	}
	for _, sample := range node.staged {
		sum += sample.samples
	}
	return sum
}

// edgeBytes estimates the resident bytes of one node edge table.
func edgeBytes(node *nodeEntry) int64 {
	var total int64
	for _, edge := range node.edges {
		total += int64(len(edge.Node) + len(edge.Target) + 32)
	}
	for target, sample := range node.staged {
		total += int64(len(node.view.ID) + len(target) + 32 + sample.samples*8)
	}
	return total
}

// Edge returns one merged edge of a node.
func (x *PathNodeIndex) Edge(nodeID, target string) (EdgeView, bool) {
	return EdgeView{}, false
}

// Edges lists the merged edges of one node in target order.
func (x *PathNodeIndex) Edges(nodeID string) []EdgeView {
	return nil
}

// EdgeCount reports how many merged edges one node holds.
func (x *PathNodeIndex) EdgeCount(nodeID string) int {
	return 0
}

// EdgeTotal reports how many merged edges the whole index holds.
func (x *PathNodeIndex) EdgeTotal() int {
	return 0
}

// Generation reports the current generation of one node.
func (x *PathNodeIndex) Generation(nodeID string) uint64 {
	return 0
}
