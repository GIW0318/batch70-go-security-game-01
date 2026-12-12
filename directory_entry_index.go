// Package task keeps the directory entry index of one storage namespace.
package task

import (
	"errors"
	"sync"
)

// errNotImplemented marks behaviour that still has to be supplied.
var errNotImplemented = errors.New("not implemented")

// Errors reported by the directory entry index.
var (
	ErrInvalidArgument   = errors.New("invalid argument")
	ErrDirectoryExists   = errors.New("directory generation already registered")
	ErrDirectoryNotFound = errors.New("directory not found")
	ErrDirectoryRetired  = errors.New("directory retired")
	ErrDirectoryCap      = errors.New("directory capacity exhausted")
	ErrStaleGeneration   = errors.New("stale generation")
	ErrNameNotFound      = errors.New("name binding not found")
	ErrNameCap           = errors.New("name binding capacity exhausted")
	ErrNameTooLong       = errors.New("name exceeds the byte limit")
	ErrEntryExists       = errors.New("entry already committed")
	ErrEntryNotFound     = errors.New("entry not found")
	ErrEntryBusy         = errors.New("directory still holds committed entries")
	ErrEntryCap          = errors.New("entry capacity exhausted")
	ErrTombstoneCap      = errors.New("tombstone capacity exhausted")
	ErrBadSnapshot       = errors.New("malformed directory snapshot")
)

// DirectoryLimits bounds one directory entry index.
type DirectoryLimits struct {
	MaxDirectories         int
	MaxNamesPerDirectory   int
	MaxEntriesPerDirectory int
	MaxNameBytes           int
	MaxEntryBytes          int
	MaxTombstones          int
}

// DirectoryView is the public view of one directory generation.
type DirectoryView struct {
	ID         string
	Generation uint64
	Capacity   int
	Entries    int
	Names      int
	Bytes      int
	Retired    bool
}

// NameView is the public view of one merged name binding.
type NameView struct {
	Directory  string
	Name       string
	Target     string
	Generation uint64
}

// EntryView is the public view of one committed directory entry.
type EntryView struct {
	Directory  string
	Name       string
	Entry      uint64
	Bytes      int
	Generation uint64
}

// DirectoryTombstone records one retired directory generation.
type DirectoryTombstone struct {
	ID         string
	Generation uint64
	Entries    int
	Names      int
}

// DirectoryStats counts the activity of one directory entry index.
type DirectoryStats struct {
	Directories int
	Retired     int
	Names       int
	Entries     int
	Bytes       int
	RolledBack  int
	Rejected    int
	Tombstones  int
	Compares    int64
}

// DirectorySnapshot is an opaque export of a whole directory entry index.
type DirectorySnapshot struct {
	payload []byte
}

// DirectoryEntryIndex tracks directory generations, name bindings and entries.
type DirectoryEntryIndex struct {
	limits      DirectoryLimits
	mu          sync.Mutex
	seq         uint64
	directories map[string]*directoryEntry
	tombstones  []DirectoryTombstone
	encoded     int
	stats       DirectoryStats
}

// directoryEntry is the private record of one directory generation.
type directoryEntry struct {
	view    DirectoryView
	names   map[string]NameView
	entries map[string]EntryView
}

// NewDirectoryEntryIndex builds an empty index with the given bounds.
func NewDirectoryEntryIndex(limits DirectoryLimits) *DirectoryEntryIndex {
	return &DirectoryEntryIndex{
		limits:      limits,
		directories: make(map[string]*directoryEntry),
	}
}

// ApplyLimits replaces the bounds of the index and reports them.
func (x *DirectoryEntryIndex) ApplyLimits(limits DirectoryLimits) (DirectoryLimits, error) {
	return DirectoryLimits{}, errNotImplemented
}

// Limits returns the bounds the index runs with.
func (x *DirectoryEntryIndex) Limits() DirectoryLimits {
	return DirectoryLimits{}
}

// Attach merges one name binding into a directory generation.
func (x *DirectoryEntryIndex) Attach(directoryID, name, target string) (NameView, error) {
	return NameView{}, errNotImplemented
}

// Commit stores one directory entry under an attached name.
func (x *DirectoryEntryIndex) Commit(directoryID, name string, bytes int) (EntryView, error) {
	return EntryView{}, errNotImplemented
}

// Rollback discards one committed entry and returns its byte quota.
func (x *DirectoryEntryIndex) Rollback(directoryID, name string) error {
	return errNotImplemented
}

// Directory returns the public view of one directory generation.
func (x *DirectoryEntryIndex) Directory(directoryID string) (DirectoryView, bool) {
	return DirectoryView{}, false
}

// DirectoryIDs lists the identifiers of active directories.
func (x *DirectoryEntryIndex) DirectoryIDs() []string {
	return nil
}

// Names lists the merged name bindings of one directory generation.
func (x *DirectoryEntryIndex) Names(directoryID string) []NameView {
	return nil
}

// Lookup lists the active directories carrying one name binding.
func (x *DirectoryEntryIndex) Lookup(name string) []string {
	return nil
}

// Remaining reports the entry slots still available to one directory.
func (x *DirectoryEntryIndex) Remaining(directoryID string) int {
	return 0
}

// Stats reports the counters of the index.
func (x *DirectoryEntryIndex) Stats() DirectoryStats {
	return DirectoryStats{}
}

// ExportLedger writes the whole index into one opaque snapshot.
func (x *DirectoryEntryIndex) ExportLedger() (DirectorySnapshot, error) {
	return DirectorySnapshot{}, errNotImplemented
}

// LoadLedger replaces the whole index with one exported snapshot.
func (x *DirectoryEntryIndex) LoadLedger(snapshot DirectorySnapshot) error {
	return errNotImplemented
}
