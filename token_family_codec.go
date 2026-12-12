package task

import "encoding/json"

// tokenFamilySnapshot is the serialized form written by ExportLedger.
type tokenFamilySnapshot struct {
	Version    int
	Limits     TokenFamilyLimits
	Generation uint64
	Families   []Family
	Tokens     []Token
	Tombstones []Tombstone
	Stats      TokenFamilyStats
}

// marshalTokenFamilySnapshot encodes a ledger export.
func marshalTokenFamilySnapshot(snap tokenFamilySnapshot) ([]byte, error) {
	return json.Marshal(snap)
}

// unmarshalTokenFamilySnapshot decodes a ledger export.
func unmarshalTokenFamilySnapshot(data []byte) (tokenFamilySnapshot, error) {
	var snap tokenFamilySnapshot
	if err := json.Unmarshal(data, &snap); err != nil {
		return tokenFamilySnapshot{}, err
	}
	return snap, nil
}

// validTokenFamilyLimits reports whether the bounds are usable.
func validTokenFamilyLimits(limits TokenFamilyLimits) bool {
	return limits.MaxFamilies > 0 && limits.MaxTokensPerFamily > 0 &&
		limits.MaxTokens > 0 && limits.MaxDepth >= 0 && limits.MaxTombstones >= 0
}
