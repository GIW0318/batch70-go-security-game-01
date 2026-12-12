// Package task keeps the playlist generation ledger of one media library.
package task

import (
	"errors"
	"sync"
)

// errNotImplemented marks behaviour that still has to be supplied.
var errNotImplemented = errors.New("not implemented")

// Errors reported by the playlist ledger.
var (
	ErrInvalidArgument   = errors.New("invalid argument")
	ErrPlaylistExists    = errors.New("playlist generation already registered")
	ErrPlaylistNotFound  = errors.New("playlist not found")
	ErrPlaylistRetired   = errors.New("playlist retired")
	ErrPlaylistCap       = errors.New("playlist capacity exhausted")
	ErrCapacityExhausted = errors.New("playlist duration capacity exhausted")
	ErrStaleGeneration   = errors.New("stale generation")
	ErrTrackExists       = errors.New("track already attached")
	ErrTrackNotFound     = errors.New("track not found")
	ErrTrackCap          = errors.New("track capacity exhausted")
	ErrEntryExists       = errors.New("entry version already committed")
	ErrEntryNotFound     = errors.New("entry not found")
	ErrEntryCap          = errors.New("entry capacity exhausted")
	ErrEntryTooLong      = errors.New("entry duration exceeds the limit")
	ErrStaleVersion      = errors.New("stale entry version")
	ErrPlaylistBusy      = errors.New("playlist still holds entries")
	ErrTombstoneCap      = errors.New("tombstone capacity exhausted")
	ErrBadSnapshot       = errors.New("malformed playlist snapshot")
)

// PlaylistLimits bounds one playlist generation ledger.
type PlaylistLimits struct {
	MaxPlaylists           int
	MaxTracksPerPlaylist   int
	MaxEntriesPerPlaylist  int
	MaxTrackWeight         int
	MaxEntryDuration       int
	MaxCapacityPerPlaylist int
	MaxTombstones          int
}

// PlaylistView is the public view of one playlist generation.
type PlaylistView struct {
	ID         string
	Generation uint64
	Capacity   int
	Used       int
	Tracks     int
	Entries    int
	Retired    bool
}

// TrackView is the public view of one track attached to a playlist.
type TrackView struct {
	Playlist   string
	Track      string
	Kind       string
	Weight     int
	Generation uint64
}

// EntryView is the public view of one committed entry version.
type EntryView struct {
	Playlist   string
	Track      string
	Entry      string
	Version    uint64
	Duration   int
	Generation uint64
}

// PlaylistTombstone records one superseded or retired playlist generation.
type PlaylistTombstone struct {
	ID         string
	Generation uint64
	Tracks     int
	Entries    int
	Used       int
}

// PlaylistStats counts the activity of one playlist ledger.
type PlaylistStats struct {
	Playlists  int
	Retired    int
	Tracks     int
	Entries    int
	Used       int
	Committed  int
	Superseded int
	RolledBack int
	Rejected   int
	Tombstones int
	Compares   int64
}

// PlaylistSnapshot is an opaque export of a whole playlist ledger.
type PlaylistSnapshot struct {
	payload []byte
}

// PlaylistLedger tracks playlists, their tracks and versioned entries.
type PlaylistLedger struct {
	limits     PlaylistLimits
	mu         sync.Mutex
	seq        uint64
	playlists  map[string]*playlistEntry
	tombstones []PlaylistTombstone
	encoded    int
	stats      PlaylistStats
}

// playlistEntry is the private record of one playlist generation.
type playlistEntry struct {
	view    PlaylistView
	tracks  map[string]TrackView
	entries map[string]EntryView
}

// NewPlaylistLedger builds an empty ledger with the given bounds.
func NewPlaylistLedger(limits PlaylistLimits) *PlaylistLedger {
	return &PlaylistLedger{
		limits:    limits,
		playlists: make(map[string]*playlistEntry),
	}
}

// ApplyLimits replaces the bounds of the ledger and reports them.
func (l *PlaylistLedger) ApplyLimits(limits PlaylistLimits) (PlaylistLimits, error) {
	return PlaylistLimits{}, errNotImplemented
}

// Limits returns the bounds the ledger runs with.
func (l *PlaylistLedger) Limits() PlaylistLimits {
	return PlaylistLimits{}
}

// Open registers one playlist generation and reports its view.
func (l *PlaylistLedger) Open(playlistID string, generation uint64, capacity int) (PlaylistView, error) {
	return PlaylistView{}, errNotImplemented
}

// Attach registers one track on a playlist generation.
func (l *PlaylistLedger) Attach(playlistID, track, kind string, weight int) (TrackView, error) {
	return TrackView{}, errNotImplemented
}

// Commit advances one entry to a new version and charges its duration.
func (l *PlaylistLedger) Commit(playlistID, track, entry string, version uint64, duration int) (EntryView, error) {
	return EntryView{}, errNotImplemented
}

// Rollback removes one committed entry version and returns its duration.
func (l *PlaylistLedger) Rollback(playlistID, entry string, version uint64) error {
	return errNotImplemented
}

// Playlist returns the public view of one playlist generation.
func (l *PlaylistLedger) Playlist(playlistID string) (PlaylistView, bool) {
	return PlaylistView{}, false
}

// PlaylistIDs lists the identifiers of active playlists.
func (l *PlaylistLedger) PlaylistIDs() []string {
	return nil
}

// Tracks lists the tracks attached to one playlist.
func (l *PlaylistLedger) Tracks(playlistID string) []TrackView {
	return nil
}

// Track returns one track attached to a playlist.
func (l *PlaylistLedger) Track(playlistID, track string) (TrackView, bool) {
	return TrackView{}, false
}

// TrackWeight reports the weight of one track.
func (l *PlaylistLedger) TrackWeight(playlistID, track string) int {
	return 0
}

// Used reports the duration currently held by committed entries.
func (l *PlaylistLedger) Used(playlistID string) int {
	return 0
}

// Remaining reports the duration still available to one playlist.
func (l *PlaylistLedger) Remaining(playlistID string) int {
	return 0
}

// Entry returns one committed entry version of a playlist.
func (l *PlaylistLedger) Entry(playlistID, entry string) (EntryView, bool) {
	return EntryView{}, false
}

// Entries lists the committed entries of one playlist generation.
func (l *PlaylistLedger) Entries(playlistID string) []EntryView {
	return nil
}

// Stats reports the counters of the ledger.
func (l *PlaylistLedger) Stats() PlaylistStats {
	return PlaylistStats{}
}
