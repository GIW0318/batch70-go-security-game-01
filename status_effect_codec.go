package task

import "encoding/json"

// statusSnapshotVersion is the version written into exported snapshots.
const statusSnapshotVersion = 1

// PruneTombstones keeps the newest tombstone records and reports how many
// older records were discarded.
func (l *StatusEffectLedger) PruneTombstones(keep int) int {
	return 0
}

// ExportLedger writes the whole ledger into one opaque snapshot.
func (l *StatusEffectLedger) ExportLedger() (StatusSnapshot, error) {
	return StatusSnapshot{}, errNotImplemented
}

// LoadLedger replaces the whole ledger with one exported snapshot.
func (l *StatusEffectLedger) LoadLedger(snapshot StatusSnapshot) error {
	return errNotImplemented
}

// statusSnapshot is the serialized form written by ExportLedger.
type statusSnapshot struct {
	Version    int
	Limits     StatusLimits
	Seq        uint64
	Effects    []EffectView
	Targets    map[string][]TargetView
	Batches    map[string][]StackView
	Tombstones []StatusTombstone
	Stats      StatusStats
}

// marshalStatusSnapshot encodes a snapshot.
func marshalStatusSnapshot(snap statusSnapshot) ([]byte, error) {
	return json.Marshal(snap)
}

// unmarshalStatusSnapshot decodes and version-checks a snapshot.
func unmarshalStatusSnapshot(data []byte) (statusSnapshot, error) {
	var snap statusSnapshot
	if err := json.Unmarshal(data, &snap); err != nil {
		return statusSnapshot{}, err
	}
	if snap.Version != statusSnapshotVersion {
		return statusSnapshot{}, ErrBadSnapshot
	}
	return snap, nil
}

// validStatusLimits reports whether the bounds are usable.
func validStatusLimits(limits StatusLimits) bool {
	return limits.MaxEffects > 0 && limits.MaxTargetsPerEffect > 0 &&
		limits.MaxStacksPerEffect > 0 && limits.MaxBatchStacks > 0 &&
		limits.MaxOutstandingBatch > 0 && limits.MaxTombstones > 0
}
