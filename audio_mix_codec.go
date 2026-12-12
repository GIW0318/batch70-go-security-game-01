package task

import "encoding/json"

// mixSnapshotVersion is the version written into exported snapshots.
const mixSnapshotVersion = 1

// ExportLedger writes the whole book into one opaque snapshot.
func (b *AudioMixBook) ExportLedger() (MixSnapshot, error) {
	return MixSnapshot{}, errNotImplemented
}

// LoadLedger replaces the whole book with one exported snapshot.
func (b *AudioMixBook) LoadLedger(snapshot MixSnapshot) error {
	return errNotImplemented
}

// CachedBytes reports the bytes held by the current book state.
func (b *AudioMixBook) CachedBytes() int64 {
	return 0
}

// mixSnapshot is the serialized form written by ExportLedger.
type mixSnapshot struct {
	Version int
	Limits  MixLimits
	Seq     uint64
	Voices  []VoiceView
	Order   []string
	Stripes map[string][]ChannelView
	Units   map[string][]OccupancyView
	Retired []VoiceTombstone
	Stats   MixStats
}

// marshalMixSnapshot encodes a snapshot.
func marshalMixSnapshot(snap mixSnapshot) ([]byte, error) {
	return json.Marshal(snap)
}

// unmarshalMixSnapshot decodes and version-checks a snapshot.
func unmarshalMixSnapshot(data []byte) (mixSnapshot, error) {
	var snap mixSnapshot
	if err := json.Unmarshal(data, &snap); err != nil {
		return mixSnapshot{}, err
	}
	if snap.Version != mixSnapshotVersion {
		return mixSnapshot{}, ErrBadSnapshot
	}
	return snap, nil
}
