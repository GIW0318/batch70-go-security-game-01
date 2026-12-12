// Package task keeps the capability ledger for security services.
package task

import (
	"errors"
	"sync"
)

// errNotImplemented marks behaviour that still has to be supplied.
var errNotImplemented = errors.New("not implemented")

// Errors reported by the service capability ledger.
var (
	ErrInvalidArgument    = errors.New("invalid argument")
	ErrServiceExists      = errors.New("service generation already registered")
	ErrServiceNotFound    = errors.New("service not found")
	ErrServiceRetired     = errors.New("service retired")
	ErrServiceBusy        = errors.New("service still holds outstanding grants")
	ErrServiceCap         = errors.New("service capacity exhausted")
	ErrStaleGeneration    = errors.New("stale generation")
	ErrCapabilityExists   = errors.New("capability already attached")
	ErrCapabilityNotFound = errors.New("capability not found")
	ErrCapabilityCap      = errors.New("capability capacity exhausted")
	ErrBudgetExhausted    = errors.New("capability budget exhausted")
	ErrGrantExists        = errors.New("grant already committed")
	ErrGrantNotFound      = errors.New("grant not found")
	ErrGrantCap           = errors.New("outstanding grant capacity exhausted")
	ErrTombstoneCap       = errors.New("tombstone capacity exhausted")
	ErrBadSnapshot        = errors.New("malformed capability snapshot")
)

// CapabilityLimits bounds one service capability ledger.
type CapabilityLimits struct {
	MaxServices               int
	MaxCapabilitiesPerService int
	MaxBudgetPerService       int
	MaxOutstandingGrant       int
	MaxTombstones             int
}

// ServiceView is the public view of one service generation.
type ServiceView struct {
	ID           string
	Generation   uint64
	Budget       int
	Granted      int
	Capabilities int
	Outstanding  int
	Retired      bool
}

// CapabilityView is the public view of one capability attached to a service.
type CapabilityView struct {
	Service    string
	Capability string
	Weight     int
	Generation uint64
}

// GrantView is the public view of one committed capability grant.
type GrantView struct {
	Service    string
	Grant      uint64
	Capability string
	Count      int
	Cost       int
	Generation uint64
}

// ServiceTombstone records one retired security service.
type ServiceTombstone struct {
	Service      string
	Generation   uint64
	Capabilities int
	Committed    int
	Grants       int
}

// CapabilityStats counts the activity of one service capability ledger.
type CapabilityStats struct {
	Services     int
	Retired      int
	Capabilities int
	Granted      int
	Committed    int
	RolledBack   int
	Rejected     int
	Tombstones   int
	Compares     int64
}

// ServiceSnapshot is an opaque export of a whole capability ledger.
type ServiceSnapshot struct {
	payload []byte
}

// ServiceCapabilityLedger tracks service budgets, capability weights and grants.
type ServiceCapabilityLedger struct {
	limits     CapabilityLimits
	mu         sync.Mutex
	seq        uint64
	services   map[string]*serviceEntry
	tombstones []ServiceTombstone
	encoded    int
	stats      CapabilityStats
}

// serviceEntry is the private record of one service generation.
type serviceEntry struct {
	view         ServiceView
	capabilities map[string]CapabilityView
	grants       map[uint64]GrantView
}

// NewServiceCapabilityLedger builds an empty ledger with the given bounds.
func NewServiceCapabilityLedger(limits CapabilityLimits) *ServiceCapabilityLedger {
	return &ServiceCapabilityLedger{
		limits:   limits,
		services: make(map[string]*serviceEntry),
	}
}

// ApplyLimits replaces the bounds of the ledger and reports them.
func (l *ServiceCapabilityLedger) ApplyLimits(limits CapabilityLimits) (CapabilityLimits, error) {
	return CapabilityLimits{}, errNotImplemented
}

// Limits returns the bounds the ledger runs with.
func (l *ServiceCapabilityLedger) Limits() CapabilityLimits {
	return CapabilityLimits{}
}

// Open registers one service generation or switches to a newer one.
func (l *ServiceCapabilityLedger) Open(service string, generation uint64, budget int) (ServiceView, error) {
	return ServiceView{}, errNotImplemented
}

// Attach attaches one capability weight to a service generation.
func (l *ServiceCapabilityLedger) Attach(service, capability string, weight int) (CapabilityView, error) {
	return CapabilityView{}, errNotImplemented
}

// Commit consumes budget for one capability grant.
func (l *ServiceCapabilityLedger) Commit(service, capability string, grant uint64, count int) (GrantView, error) {
	return GrantView{}, errNotImplemented
}

// Rollback revokes one committed grant and returns its budget.
func (l *ServiceCapabilityLedger) Rollback(service string, grant uint64) error {
	return errNotImplemented
}

// Retire retires one service and writes its tombstone.
func (l *ServiceCapabilityLedger) Retire(service string) error {
	return errNotImplemented
}

// Service returns the public view of one service generation.
func (l *ServiceCapabilityLedger) Service(service string) (ServiceView, bool) {
	return ServiceView{}, false
}

// ServiceIDs lists the identifiers of active services.
func (l *ServiceCapabilityLedger) ServiceIDs() []string {
	return nil
}

// Stats reports the counters of the ledger.
func (l *ServiceCapabilityLedger) Stats() CapabilityStats {
	return CapabilityStats{}
}
