package task

// Group returns one committed binding group of a channel.
func (x *ChannelBindingIndex) Group(channel string, group uint64) (GroupView, bool) {
	return GroupView{}, false
}

// Groups lists the committed binding groups of one channel generation.
func (x *ChannelBindingIndex) Groups(channel string) []GroupView {
	return nil
}

// Outstanding reports the number of committed binding groups of one channel.
func (x *ChannelBindingIndex) Outstanding(channel string) int {
	return 0
}

// EncodedSize reports the byte length of the last exported snapshot.
func (x *ChannelBindingIndex) EncodedSize() int {
	return 0
}
