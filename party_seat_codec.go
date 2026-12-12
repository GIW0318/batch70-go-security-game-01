package task

import "encoding/json"

// seatSnapshotVersion is the version written into exported snapshots.
const seatSnapshotVersion = 1

// PruneTombstones keeps the newest tombstone records and reports how many
// older records were discarded.
func (b *PartySeatBook) PruneTombstones(keep int) int {
	return 0
}

// ExportLedger writes the whole book into one opaque snapshot.
func (b *PartySeatBook) ExportLedger() (SeatSnapshot, error) {
	return SeatSnapshot{}, errNotImplemented
}

// LoadLedger replaces the whole book with one exported snapshot.
func (b *PartySeatBook) LoadLedger(snapshot SeatSnapshot) error {
	return errNotImplemented
}

// seatSnapshot is the serialized form written by ExportLedger.
type seatSnapshot struct {
	Version    int
	Limits     SeatLimits
	Seq        uint64
	Parties    []PartyView
	Roles      map[string][]RoleView
	Holdings   map[string][]SeatHoldView
	Tombstones []SeatTombstone
	Stats      SeatStats
}

// marshalSeatSnapshot encodes a snapshot.
func marshalSeatSnapshot(snap seatSnapshot) ([]byte, error) {
	return json.Marshal(snap)
}

// unmarshalSeatSnapshot decodes and version-checks a snapshot.
func unmarshalSeatSnapshot(data []byte) (seatSnapshot, error) {
	var snap seatSnapshot
	if err := json.Unmarshal(data, &snap); err != nil {
		return seatSnapshot{}, err
	}
	if snap.Version != seatSnapshotVersion {
		return seatSnapshot{}, ErrBadSnapshot
	}
	return snap, nil
}

// validSeatLimits reports whether the bounds are usable.
func validSeatLimits(limits SeatLimits) bool {
	return limits.MaxParties > 0 && limits.MaxRolesPerParty > 0 &&
		limits.MaxSeatsPerParty > 0 && limits.MaxBatchSeats > 0 &&
		limits.MaxOutstandingBatch > 0 && limits.MaxTombstones > 0
}
