package task

import "encoding/json"

// quotaSnapshotVersion is the version written into exported snapshots.
const quotaSnapshotVersion = 1

// ExportLedger writes the whole book into one opaque snapshot.
func (b *AssetBundleBook) ExportLedger() (BundleSnapshot, error) {
	return BundleSnapshot{}, errNotImplemented
}

// LoadLedger replaces the whole book with one exported snapshot.
func (b *AssetBundleBook) LoadLedger(snapshot BundleSnapshot) error {
	return errNotImplemented
}

// CachedBytes reports the bytes held by the current book state.
func (b *AssetBundleBook) CachedBytes() int64 {
	return 0
}

// EncodedSize reports the byte length of the last exported snapshot.
func (b *AssetBundleBook) EncodedSize() int {
	return 0
}

// quotaSnapshot is the serialized form written by ExportLedger.
type quotaSnapshot struct {
	Version    int
	Limits     BundleLimits
	Seq        uint64
	Bundles    []BundleView
	Parts      map[string][]PartView
	Charges    map[string][]ChargeView
	Order      []string
	Tombstones []BundleTombstone
	Stats      BundleStats
}

// marshalQuotaSnapshot encodes a snapshot.
func marshalQuotaSnapshot(snap quotaSnapshot) ([]byte, error) {
	return json.Marshal(snap)
}

// unmarshalQuotaSnapshot decodes and version-checks a snapshot.
func unmarshalQuotaSnapshot(data []byte) (quotaSnapshot, error) {
	var snap quotaSnapshot
	if err := json.Unmarshal(data, &snap); err != nil {
		return quotaSnapshot{}, err
	}
	if snap.Version != quotaSnapshotVersion {
		return quotaSnapshot{}, ErrBadSnapshot
	}
	return snap, nil
}

// validBundleLimits reports whether the bounds are usable.
func validBundleLimits(limits BundleLimits) bool {
	return limits.MaxBundles > 0 && limits.MaxPartsPerBundle > 0 &&
		limits.MaxBytesPerBundle > 0 && limits.MaxPartRatio > 0 &&
		limits.MaxChargeBytes > 0 && limits.MaxOutstanding > 0 &&
		limits.MaxTombstones > 0
}
