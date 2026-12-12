package task

// ExportLedger writes the whole ledger into one opaque snapshot.
func (l *CraftingRecipeLedger) ExportLedger() (RecipeSnapshot, error) {
	return RecipeSnapshot{}, errNotImplemented
}

// LoadLedger replaces the whole ledger with one exported snapshot.
func (l *CraftingRecipeLedger) LoadLedger(snapshot RecipeSnapshot) error {
	return errNotImplemented
}

// CachedBytes reports the bytes held by the current ledger state.
func (l *CraftingRecipeLedger) CachedBytes() int64 {
	return 0
}

// EncodedSize reports the byte length of the last exported snapshot.
func (l *CraftingRecipeLedger) EncodedSize() int {
	return 0
}
