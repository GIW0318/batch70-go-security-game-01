package task

// Attach registers one permission on a permission scope.
func (l *PermissionScopeLedger) Attach(scopeID, permission string, weight int) (PermissionView, error) {
	return PermissionView{}, errNotImplemented
}

// Permission returns one permission attached to a scope.
func (l *PermissionScopeLedger) Permission(scopeID, permission string) (PermissionView, bool) {
	return PermissionView{}, false
}

// Permissions lists the permissions attached to one scope.
func (l *PermissionScopeLedger) Permissions(scopeID string) []PermissionView {
	return nil
}

// Grant returns one sealed grant batch of a permission scope.
func (l *PermissionScopeLedger) Grant(scopeID string, batch uint64) (GrantView, bool) {
	return GrantView{}, false
}

// Grants lists the sealed grant batches of one scope generation.
func (l *PermissionScopeLedger) Grants(scopeID string) []GrantView {
	return nil
}

// Spent reports the quota currently held by sealed grant batches.
func (l *PermissionScopeLedger) Spent(scopeID string) int {
	return 0
}

// Outstanding reports the number of sealed grant batches of one scope.
func (l *PermissionScopeLedger) Outstanding(scopeID string) int {
	return 0
}

// Tombstone returns the tombstone record of one retired permission scope.
func (l *PermissionScopeLedger) Tombstone(scopeID string) (ScopeTombstone, bool) {
	return ScopeTombstone{}, false
}
