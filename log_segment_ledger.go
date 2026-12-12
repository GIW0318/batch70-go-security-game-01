package task

// Outstanding reports the number of sealed compaction batches of one stream.
func (x *LogSegmentIndex) Outstanding(stream string) int {
	return 0
}

// Remaining reports the byte quota still available to one stream.
func (x *LogSegmentIndex) Remaining(stream string) int {
	return 0
}

// CachedBytes reports the bytes held by the current index state.
func (x *LogSegmentIndex) CachedBytes() int64 {
	return 0
}

// EncodedSize reports the byte length of the last exported snapshot.
func (x *LogSegmentIndex) EncodedSize() int {
	return 0
}
