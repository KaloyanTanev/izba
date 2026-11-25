package web

import (
	"context"

	"github.com/KaloyanTanev/izba/internal/racks"
)

// Slot is a rack position, 1-based.
type Slot = racks.Slot

// ErrSlotTaken is the error AddBottles returns when a slot is occupied.
var ErrSlotTaken = racks.ErrSlotTaken

// RackService is what the web layer needs from the racks package.
type RackService interface {
	// AddBottles puts one bottle of the wine in each slot, in one transaction.
	// It returns ErrSlotTaken when a slot is no longer free, writing nothing.
	AddBottles(ctx context.Context, wineID, rackID int64, slots []Slot, priceCents *int64) error
	// PickerJSON is the slot picker data: [{id, name, rows, columns, cells:[{row, column, state}]}].
	PickerJSON(ctx context.Context) ([]byte, error)

	ListRacks(ctx context.Context) ([]racks.Rack, error)
	GetRack(ctx context.Context, id int64) (racks.Rack, error)
	CreateRack(ctx context.Context, in racks.RackInput) (int64, error)
	UpdateRack(ctx context.Context, id int64, in racks.RackInput) error
	DeleteRack(ctx context.Context, id int64) error
	CellarPayload(ctx context.Context) (racks.CellarPayload, error)
	Payload(ctx context.Context, rackID int64) (racks.RackPayload, error)
	Drink(ctx context.Context, bottleID int64) (string, error)
	Remove(ctx context.Context, bottleID int64) (string, error)
	Undo(ctx context.Context, token string) error
	Move(ctx context.Context, bottleID, rackID int64, s Slot) error
}
