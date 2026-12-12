package task

// Retire marks one recipe as retired and writes its tombstone.
func (l *CraftingRecipeLedger) Retire(recipeID string) error {
	return errNotImplemented
}

// Retired reports whether one recipe has been retired.
func (l *CraftingRecipeLedger) Retired(recipeID string) bool {
	return false
}

// Generation reports the current generation of one recipe.
func (l *CraftingRecipeLedger) Generation(recipeID string) uint64 {
	return 0
}

// Tombstones lists the retired recipe identifiers in retirement order.
func (l *CraftingRecipeLedger) Tombstones() []string {
	return nil
}

// Tombstone returns the tombstone record of one retired recipe.
func (l *CraftingRecipeLedger) Tombstone(recipeID string) (RecipeTombstone, bool) {
	return RecipeTombstone{}, false
}

// PruneTombstones keeps the newest tombstone records and reports how many
// older records were discarded.
func (l *CraftingRecipeLedger) PruneTombstones(keep int) int {
	return 0
}

// TombstoneBytes reports the resident bytes held by the tombstone records.
func (l *CraftingRecipeLedger) TombstoneBytes() int64 {
	return 0
}
