package task

import (
	"errors"
	"sync"
)

// errNotImplemented marks every operation whose behaviour still has to be
// supplied.
var errNotImplemented = errors.New("not implemented")

// Errors reported by the tile light ledger.
var (
	ErrInvalidArgument = errors.New("invalid argument")
	ErrTileExists      = errors.New("tile already registered")
	ErrTileNotFound    = errors.New("tile not found")
	ErrTileRetired     = errors.New("tile is retired")
	ErrDuplicateLight  = errors.New("light already sampled")
	ErrLightLimit      = errors.New("light limit reached")
	ErrTileQuota       = errors.New("active tile quota exhausted")
	ErrPendingBatch    = errors.New("tile still holds a pending batch")
	ErrBadSnapshot     = errors.New("malformed snapshot")
)

// Tile states kept by the ledger.
const (
	TileActive  = "active"
	TileRetired = "retired"
)

// lightBakeSnapshotVersion is the version written into exported snapshots.
const lightBakeSnapshotVersion = 1

// BakeLimits bounds one ledger.
type BakeLimits struct {
	MaxActiveTiles   int
	MaxLightsPerTile int
	MaxLayers        int
	MaxIrradiance    int64
}

// BakeTile is the externally visible state of one lightmap tile.
type BakeTile struct {
	ID         string
	Layer      int
	Irradiance int64
	Lights     int
	Batches    int
	Generation uint64
	State      string
	RetiredAt  int64
}

// LightSample is one light contribution held by a tile.
type LightSample struct {
	TileID     string
	Light      string
	Irradiance int64
	Order      int
	Generation uint64
}

// BakeStats counts the activity of one ledger.
type BakeStats struct {
	Tiles      int
	Active     int
	Retired    int
	Lights     int
	Irradiance int64
	Commits    int
	Rollbacks  int
	Rejections int
	Generation uint64
}

// TileLightLedger tracks lightmap tiles, the irradiance samples staged on each
// tile and the sealed batch generation of every committed bake.
type TileLightLedger struct {
	limits  BakeLimits
	mu      sync.Mutex
	now     int64
	gen     uint64
	tiles   map[string]*BakeTile
	order   []string
	batches batchTable
	stats   BakeStats
}

// NewTileLightLedger builds an empty ledger with the given bounds.
func NewTileLightLedger(limits BakeLimits) *TileLightLedger {
	return &TileLightLedger{
		limits:  limits,
		tiles:   make(map[string]*BakeTile),
		batches: newBatchTable(),
	}
}

// ApplyLimits replaces the bounds of the ledger.
func (l *TileLightLedger) ApplyLimits(limits BakeLimits) error {
	return errNotImplemented
}

// Limits returns the bounds the ledger was built with.
func (l *TileLightLedger) Limits() BakeLimits {
	return BakeLimits{}
}

// SetClock advances the logical clock of the ledger.
func (l *TileLightLedger) SetClock(now int64) error {
	return errNotImplemented
}

// Open registers one lightmap tile on a layer.
func (l *TileLightLedger) Open(id string, layer int) (BakeTile, error) {
	return BakeTile{}, errNotImplemented
}

// Attach stages one light contribution on a tile.
func (l *TileLightLedger) Attach(id, light string, irradiance int64) (LightSample, error) {
	return LightSample{}, errNotImplemented
}

// Detach removes one staged light contribution from a tile.
func (l *TileLightLedger) Detach(id, light string) (LightSample, error) {
	return LightSample{}, errNotImplemented
}

// Tile returns the public view of one tile.
func (l *TileLightLedger) Tile(id string) (BakeTile, bool) {
	return BakeTile{}, false
}

// LayerTiles lists the active tiles of one layer in registration order.
func (l *TileLightLedger) LayerTiles(layer int) []string {
	return nil
}

// LayerCount reports how many active tiles one layer holds.
func (l *TileLightLedger) LayerCount(layer int) int {
	return 0
}

// QuotaRemaining reports how many active tiles still fit under the quota.
func (l *TileLightLedger) QuotaRemaining() int {
	return 0
}

// Stats reports the counters of the ledger.
func (l *TileLightLedger) Stats() BakeStats {
	return BakeStats{}
}
