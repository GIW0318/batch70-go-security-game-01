// Package task keeps the device binding book of one account directory.
package task

import (
	"errors"
	"sync"
)

// errNotImplemented marks behaviour that still has to be supplied.
var errNotImplemented = errors.New("not implemented")

// Errors reported by the device binding book.
var (
	ErrInvalidArgument   = errors.New("invalid argument")
	ErrAccountExists     = errors.New("account generation already registered")
	ErrAccountNotFound   = errors.New("account not found")
	ErrAccountRetired    = errors.New("account retired")
	ErrAccountCap        = errors.New("account capacity exhausted")
	ErrStaleGeneration   = errors.New("stale generation")
	ErrBindingExists     = errors.New("device already bound")
	ErrBindingNotFound   = errors.New("device binding not found")
	ErrBindingCap        = errors.New("binding capacity exhausted")
	ErrQuotaExhausted    = errors.New("binding byte quota exhausted")
	ErrTombstoneExists   = errors.New("unbind sequence already recorded")
	ErrTombstoneNotFound = errors.New("unbind tombstone not found")
	ErrTombstoneCap      = errors.New("tombstone capacity exhausted")
	ErrAccountBusy       = errors.New("account still holds device bindings")
	ErrBadSnapshot       = errors.New("malformed device binding snapshot")
)

// BindingLimits bounds one device binding book.
type BindingLimits struct {
	MaxAccounts           int
	MaxBindingsPerAccount int
	MaxBytesPerAccount    int
	MaxTombstones         int
}

// AccountView is the public view of one account generation.
type AccountView struct {
	ID         string
	Generation uint64
	Capacity   int
	Used       int
	Bindings   int
	Tombstones int
	Retired    bool
}

// BindingView is the public view of one bound device.
type BindingView struct {
	Account     string
	Device      string
	Fingerprint string
	Bytes       int
	Generation  uint64
	Bound       bool
}

// UnbindTombstone records one released device binding.
type UnbindTombstone struct {
	Account     string
	Device      string
	Fingerprint string
	Bytes       int
	Generation  uint64
	Seq         uint64
}

// BindingStats counts the activity of one device binding book.
type BindingStats struct {
	Accounts   int
	Retired    int
	Bindings   int
	Bytes      int
	Unbound    int
	Restored   int
	Rejected   int
	Tombstones int
	Compares   int64
}

// BindingSnapshot is an opaque export of a whole device binding book.
type BindingSnapshot struct {
	payload []byte
}

// DeviceBindingBook tracks accounts, device bindings and unbind tombstones.
type DeviceBindingBook struct {
	limits     BindingLimits
	mu         sync.Mutex
	seq        uint64
	accounts   map[string]*accountEntry
	tombstones []UnbindTombstone
	encoded    int
	stats      BindingStats
}

// accountEntry is the private record of one account generation.
type accountEntry struct {
	view     AccountView
	bindings map[string]BindingView
}

// NewDeviceBindingBook builds an empty book with the given bounds.
func NewDeviceBindingBook(limits BindingLimits) *DeviceBindingBook {
	return &DeviceBindingBook{
		limits:   limits,
		accounts: make(map[string]*accountEntry),
	}
}

// ApplyLimits replaces the bounds of the book and reports them.
func (b *DeviceBindingBook) ApplyLimits(limits BindingLimits) (BindingLimits, error) {
	return BindingLimits{}, errNotImplemented
}

// Limits returns the bounds the book runs with.
func (b *DeviceBindingBook) Limits() BindingLimits {
	return BindingLimits{}
}

// Open registers one account generation or switches to a newer one.
func (b *DeviceBindingBook) Open(account string, generation uint64, capacity int) (AccountView, error) {
	return AccountView{}, errNotImplemented
}

// Attach binds one device to an account and consumes its byte quota.
func (b *DeviceBindingBook) Attach(account, device, fingerprint string, size int) (BindingView, error) {
	return BindingView{}, errNotImplemented
}

// Commit releases one device binding and records its unbind tombstone.
func (b *DeviceBindingBook) Commit(account string, generation uint64, seq uint64, device string) (UnbindTombstone, error) {
	return UnbindTombstone{}, errNotImplemented
}

// Rollback restores one released binding from its unbind tombstone.
func (b *DeviceBindingBook) Rollback(account string, seq uint64) error {
	return errNotImplemented
}

// Account returns the public view of one account generation.
func (b *DeviceBindingBook) Account(account string) (AccountView, bool) {
	return AccountView{}, false
}

// AccountIDs lists the identifiers of active accounts.
func (b *DeviceBindingBook) AccountIDs() []string {
	return nil
}

// Binding returns one bound device of an account.
func (b *DeviceBindingBook) Binding(account, device string) (BindingView, bool) {
	return BindingView{}, false
}

// Bindings lists the bound devices of one account generation.
func (b *DeviceBindingBook) Bindings(account string) []BindingView {
	return nil
}

// Bound reports how many devices are currently bound to one account.
func (b *DeviceBindingBook) Bound(account string) int {
	return 0
}

// Devices lists the device identifiers currently bound to one account.
func (b *DeviceBindingBook) Devices(account string) []string {
	return nil
}

// AccountsForDevice lists the accounts currently bound to one device.
func (b *DeviceBindingBook) AccountsForDevice(device string) []string {
	return nil
}

// Unbound reports whether the newest state of one device is an unbind tombstone.
func (b *DeviceBindingBook) Unbound(account, device string) bool {
	return false
}

// Stats reports the counters of the book.
func (b *DeviceBindingBook) Stats() BindingStats {
	return BindingStats{}
}
