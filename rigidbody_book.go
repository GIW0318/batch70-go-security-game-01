// Package task keeps the rigid body registry of one physics world.
package task

import (
	"errors"
	"sync"
)

// errNotImplemented marks behaviour that still has to be supplied.
var errNotImplemented = errors.New("not implemented")

// Errors reported by the rigid body book.
var (
	ErrInvalidArgument   = errors.New("invalid argument")
	ErrBodyExists        = errors.New("body generation already registered")
	ErrBodyNotFound      = errors.New("body not found")
	ErrBodyRetired       = errors.New("body retired")
	ErrBodyCap           = errors.New("body capacity exhausted")
	ErrStaleGeneration   = errors.New("stale generation")
	ErrShapeExists       = errors.New("shape already attached")
	ErrShapeNotFound     = errors.New("shape not found")
	ErrShapeCap          = errors.New("shape capacity exhausted")
	ErrStaleVersion      = errors.New("stale shape version")
	ErrVersionStepTooBig = errors.New("shape version step exceeds the limit")
	ErrAdvanceNotFound   = errors.New("advance record not found")
	ErrBodyBusy          = errors.New("body still holds shape versions")
	ErrTombstoneCap      = errors.New("tombstone capacity exhausted")
	ErrBadSnapshot       = errors.New("malformed book snapshot")
)

// BodyLimits bounds one rigid body book.
type BodyLimits struct {
	MaxBodies        int
	MaxShapesPerBody int
	MaxVersionStep   uint64
	MaxMass          int
	MaxTombstones    int
}

// BodyView is the public view of one rigid body generation.
type BodyView struct {
	ID         string
	Generation uint64
	Mass       int
	Shapes     int
	Version    uint64
	Retired    bool
}

// ShapeView is one collision shape attached to a rigid body.
type ShapeView struct {
	Body       string
	Shape      string
	Version    uint64
	Generation uint64
}

// AdvanceView records one shape version advance.
type AdvanceView struct {
	Body       string
	Shape      string
	From       uint64
	To         uint64
	Generation uint64
}

// TombstoneView records one retired rigid body.
type TombstoneView struct {
	ID         string
	Generation uint64
	Shapes     int
	Version    uint64
}

// BookStats counts the activity of one rigid body book.
type BookStats struct {
	Bodies     int
	Retired    int
	Shapes     int
	Advances   int
	RolledBack int
	Rejected   int
	Tombstones int
	Compares   int64
}

// BookSnapshot is an opaque export of a whole rigid body book.
type BookSnapshot struct {
	payload []byte
}

// RigidbodyBook tracks rigid bodies, their shape versions and tombstones.
type RigidbodyBook struct {
	limits     BodyLimits
	mu         sync.Mutex
	seq        uint64
	bodies     map[string]*bodyEntry
	shapeIndex map[string]map[string]struct{}
	tombstones []TombstoneView
	encoded    int
	stats      BookStats
}

// bodyEntry is the private record of one rigid body generation.
type bodyEntry struct {
	view    BodyView
	shapes  map[string]ShapeView
	history map[string][]AdvanceView
}

// NewRigidbodyBook builds an empty book with the given bounds.
func NewRigidbodyBook(limits BodyLimits) *RigidbodyBook {
	return &RigidbodyBook{
		limits:     limits,
		bodies:     make(map[string]*bodyEntry),
		shapeIndex: make(map[string]map[string]struct{}),
	}
}

// ApplyLimits replaces the bounds of the book and reports them.
func (b *RigidbodyBook) ApplyLimits(limits BodyLimits) (BodyLimits, error) {
	return BodyLimits{}, errNotImplemented
}

// Limits returns the bounds the book runs with.
func (b *RigidbodyBook) Limits() BodyLimits {
	return BodyLimits{}
}

// Open registers one rigid body generation or replaces an older generation.
func (b *RigidbodyBook) Open(bodyID string, generation uint64, mass int) (BodyView, error) {
	return BodyView{}, errNotImplemented
}

// Attach binds one collision shape with an initial version to a body.
func (b *RigidbodyBook) Attach(bodyID, shapeID string, version uint64) (ShapeView, error) {
	return ShapeView{}, errNotImplemented
}

// Commit advances one shape to a newer version and records the step.
func (b *RigidbodyBook) Commit(bodyID, shapeID string, version uint64) (AdvanceView, error) {
	return AdvanceView{}, errNotImplemented
}

// Rollback reverts the latest shape version advance.
func (b *RigidbodyBook) Rollback(bodyID, shapeID string, version uint64) error {
	return errNotImplemented
}

// Body returns the public view of one rigid body generation.
func (b *RigidbodyBook) Body(bodyID string) (BodyView, bool) {
	return BodyView{}, false
}

// BodyIDs lists the identifiers of active rigid bodies.
func (b *RigidbodyBook) BodyIDs() []string {
	return nil
}

// Shapes lists the collision shapes attached to one rigid body.
func (b *RigidbodyBook) Shapes(bodyID string) []ShapeView {
	return nil
}

// Shape returns one collision shape of a rigid body.
func (b *RigidbodyBook) Shape(bodyID, shapeID string) (ShapeView, bool) {
	return ShapeView{}, false
}

// Lookup lists the active rigid bodies carrying one shape.
func (b *RigidbodyBook) Lookup(shapeID string) []string {
	return nil
}

// Stats reports the counters of the book.
func (b *RigidbodyBook) Stats() BookStats {
	return BookStats{}
}
