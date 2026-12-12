package task

// Generation reports the current generation of one security group.
func (x *GroupMembershipIndex) Generation(group string) uint64 {
	return 0
}

// Retire marks one security group as retired and writes its tombstone.
func (x *GroupMembershipIndex) Retire(group string) error {
	return errNotImplemented
}

// Retired reports whether one security group has been retired.
func (x *GroupMembershipIndex) Retired(group string) bool {
	return false
}

// Tombstones lists the retired security groups in retirement order.
func (x *GroupMembershipIndex) Tombstones() []GroupTombstone {
	return nil
}

// Tombstone returns the tombstone record of one retired security group.
func (x *GroupMembershipIndex) Tombstone(group string) (GroupTombstone, bool) {
	return GroupTombstone{}, false
}

// PruneTombstones keeps the newest tombstone records and reports how many
// older records were discarded.
func (x *GroupMembershipIndex) PruneTombstones(keep int) int {
	return 0
}
