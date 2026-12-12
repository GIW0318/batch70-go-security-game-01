package task

// Open registers one frame lane generation with its frame capacity.
func (x *FrameTimestampIndex) Open(laneID string, generation uint64, capacity int) (LaneView, error) {
	return LaneView{}, errNotImplemented
}

// Attach registers one frame timestamp on a lane.
func (x *FrameTimestampIndex) Attach(laneID, frame string, timestamp int64) (FrameView, error) {
	return FrameView{}, errNotImplemented
}

// Commit seals one time-order merge over the oldest pending frames of a lane.
func (x *FrameTimestampIndex) Commit(laneID string, seq uint64, count int) (MergeView, error) {
	return MergeView{}, errNotImplemented
}

// Rollback unmerges one sealed batch and returns its frames to the pending set.
func (x *FrameTimestampIndex) Rollback(laneID string, seq uint64) error {
	return errNotImplemented
}

// Retire marks one frame lane as retired and writes its tombstone.
func (x *FrameTimestampIndex) Retire(laneID string) error {
	return errNotImplemented
}

// Retired reports whether one frame lane has been retired.
func (x *FrameTimestampIndex) Retired(laneID string) bool {
	return false
}
