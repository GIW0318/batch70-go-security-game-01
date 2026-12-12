package task

// ExportLedger writes the whole index into one opaque snapshot.
func (x *PatrolRouteIndex) ExportLedger() (RouteSnapshot, error) {
	return RouteSnapshot{}, errNotImplemented
}

// LoadLedger replaces the whole index with one exported snapshot.
func (x *PatrolRouteIndex) LoadLedger(snapshot RouteSnapshot) error {
	return errNotImplemented
}

// CachedBytes reports the bytes held by the current index state.
func (x *PatrolRouteIndex) CachedBytes() int64 {
	return 0
}

// EncodedSize reports the byte length of the last exported snapshot.
func (x *PatrolRouteIndex) EncodedSize() int {
	return 0
}

// Outstanding reports the number of committed waypoints of one route.
func (x *PatrolRouteIndex) Outstanding(routeID string) int {
	return 0
}

// Compares reports the key comparisons spent on waypoint lookups.
func (x *PatrolRouteIndex) Compares() int64 {
	return 0
}
