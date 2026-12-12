package task

// ExportLedger writes the whole index into one opaque snapshot.
func (x *GroupMembershipIndex) ExportLedger() (GroupSnapshot, error) {
	return GroupSnapshot{}, errNotImplemented
}

// LoadLedger replaces the whole index with one exported snapshot.
func (x *GroupMembershipIndex) LoadLedger(snapshot GroupSnapshot) error {
	return errNotImplemented
}

// CachedBytes reports the bytes held by the current index state.
func (x *GroupMembershipIndex) CachedBytes() int64 {
	return 0
}

// EncodedSize reports the byte length of the last exported snapshot.
func (x *GroupMembershipIndex) EncodedSize() int {
	return 0
}
