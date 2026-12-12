package task

import "encoding/json"

// lightBakeSnapshot is the serialized form written by ExportLedger.
type lightBakeSnapshot struct {
	Version   int
	Limits    BakeLimits
	Now       int64
	Gen       uint64
	Tiles     []BakeTile
	Staged    map[string][]LightSample
	Sealed    map[string][]LightSample
	Stamps    map[string]uint64
	Batches   map[string]int
	Retired   map[string]int64
	Order     []string
	RetireSeq []string
	CommitSeq []string
	Stats     BakeStats
}

// marshalLightBakeSnapshot encodes a snapshot.
func marshalLightBakeSnapshot(snap lightBakeSnapshot) ([]byte, error) {
	return json.Marshal(snap)
}

// unmarshalLightBakeSnapshot decodes and version-checks a snapshot.
func unmarshalLightBakeSnapshot(data []byte) (lightBakeSnapshot, error) {
	var snap lightBakeSnapshot
	if err := json.Unmarshal(data, &snap); err != nil {
		return lightBakeSnapshot{}, err
	}
	if snap.Version != lightBakeSnapshotVersion {
		return lightBakeSnapshot{}, ErrBadSnapshot
	}
	return snap, nil
}

// validBakeLimits reports whether the bounds are usable.
func validBakeLimits(limits BakeLimits) bool {
	return limits.MaxActiveTiles > 0 && limits.MaxLightsPerTile > 0 &&
		limits.MaxLayers > 0 && limits.MaxIrradiance > 0
}

// ExportLedger serializes the whole ledger.
func (l *TileLightLedger) ExportLedger() ([]byte, error) {
	return nil, errNotImplemented
}

// LoadLedger replaces the whole ledger state with a snapshot.
func (l *TileLightLedger) LoadLedger(data []byte) error {
	return errNotImplemented
}
