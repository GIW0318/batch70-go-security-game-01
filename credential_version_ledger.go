package task

// Attach registers one version kind on a credential.
func (l *CredentialVersionLedger) Attach(credentialID, kind string, weight int) (VersionKindView, error) {
	return VersionKindView{}, errNotImplemented
}

// Kind returns one version kind attached to a credential.
func (l *CredentialVersionLedger) Kind(credentialID, kind string) (VersionKindView, bool) {
	return VersionKindView{}, false
}

// Kinds lists the version kinds attached to one credential.
func (l *CredentialVersionLedger) Kinds(credentialID string) []VersionKindView {
	return nil
}

// Batch returns one sealed version batch of a credential.
func (l *CredentialVersionLedger) Batch(credentialID string, batch uint64) (VersionBatchView, bool) {
	return VersionBatchView{}, false
}

// Batches lists the sealed version batches of one credential generation.
func (l *CredentialVersionLedger) Batches(credentialID string) []VersionBatchView {
	return nil
}

// Spent reports the version budget currently held by sealed batches.
func (l *CredentialVersionLedger) Spent(credentialID string) int {
	return 0
}

// Outstanding reports the number of sealed version batches of one credential.
func (l *CredentialVersionLedger) Outstanding(credentialID string) int {
	return 0
}

// Retired reports whether one credential has been tombstoned.
func (l *CredentialVersionLedger) Retired(credentialID string) bool {
	return false
}
