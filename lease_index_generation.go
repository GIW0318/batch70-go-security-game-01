package task

import "sort"

// compactSpans coalesces adjacent and overlapping intervals in start order.
func compactSpans(spans []span) []span {
	if len(spans) < 2 {
		return spans
	}
	sort.Slice(spans, func(i, j int) bool {
		if spans[i].start != spans[j].start {
			return spans[i].start < spans[j].start
		}
		return spans[i].end < spans[j].end
	})
	out := spans[:1]
	for _, next := range spans[1:] {
		last := &out[len(out)-1]
		if next.start <= last.end {
			if next.end > last.end {
				last.end = next.end
			}
			continue
		}
		out = append(out, next)
	}
	return out
}

// Generation reports the highest merge generation handed out.
func (x *LeaseIndex) Generation() (uint64, error) {
	return 0, errNotImplemented
}

// GenerationOf reports the merge generation of one lease.
func (x *LeaseIndex) GenerationOf(leaseID string) (uint64, error) {
	return 0, errNotImplemented
}

// Lookup reports which lease currently covers the key.
func (x *LeaseIndex) Lookup(key int64) (string, error) {
	return "", errNotImplemented
}

// Covers reports whether one lease covers the key.
func (x *LeaseIndex) Covers(leaseID string, key int64) (bool, error) {
	return false, errNotImplemented
}

// Compares reports how many segment comparisons queries have performed.
func (x *LeaseIndex) Compares() (int, error) {
	return 0, errNotImplemented
}

// Stats reports the counters of the index.
func (x *LeaseIndex) Stats() (MergeStats, error) {
	return MergeStats{}, errNotImplemented
}

// Coverage reports the total length covered by the merged index.
func (x *LeaseIndex) Coverage() (int64, error) {
	return 0, errNotImplemented
}
