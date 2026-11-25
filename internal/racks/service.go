// Package racks holds the racks and the bottles in their slots.
package racks

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"modernc.org/sqlite"

	"github.com/KaloyanTanev/izba/internal/db/q"
	"github.com/KaloyanTanev/izba/internal/regions"
)

// Slot is a rack position, 1-based.
type Slot struct{ Row, Col int }

var (
	// ErrSlotTaken means a slot is occupied.
	ErrSlotTaken = errors.New("One or more of the selected slots are no longer free")
	// ErrRackNotEmpty means a rack with bottles cannot be deleted.
	ErrRackNotEmpty = errors.New("This rack still holds bottles")
	// ErrRackTooSmall means a bottle sits outside the new rack size.
	ErrRackTooSmall = errors.New("A bottle sits outside the new size")
	// ErrNotFound means the rack, wine or bottle does not exist.
	ErrNotFound = errors.New("not found")
	// ErrBadSlot means a slot is outside the rack.
	ErrBadSlot = errors.New("A selected slot is outside the rack")
	// ErrUndoGone means the undo token is unknown, used or older than 15 s.
	ErrUndoGone = errors.New("This undo has expired")
)

const (
	// MaxSize is the largest rack side.
	MaxSize = 30
	// UndoWindow is how long Drink and Remove can be undone.
	UndoWindow = 15 * time.Second
)

// ValidationError maps a form field to its message.
type ValidationError map[string]string

func (v ValidationError) Error() string {
	parts := make([]string, 0, len(v))
	for k, m := range v {
		parts = append(parts, k+": "+m)
	}
	return "invalid rack: " + strings.Join(parts, "; ")
}

// RackInput is the editable data of a rack.
type RackInput struct {
	Name, Location, Description string
	Rows, Columns               int
	Staggered                   bool
}

// Rack is a rack with its bottle count.
type Rack struct {
	ID                          int64
	Name, Location, Description string
	Rows, Columns, Bottles      int
	Staggered                   bool
}

// rowLength is the number of slots in a row. In a staggered rack the bottom
// row is full and the rows above it alternate one slot short, full, ...
func rowLength(rows, columns int, staggered bool, row int) int {
	if staggered && (rows-row)%2 == 1 {
		return columns - 1
	}
	return columns
}

// RowLength is the number of slots in the row.
func (r Rack) RowLength(row int) int { return rowLength(r.Rows, r.Columns, r.Staggered, row) }

// Has reports whether the slot is in the rack.
func (r Rack) Has(sl Slot) bool {
	return sl.Row >= 1 && sl.Row <= r.Rows && sl.Col >= 1 && sl.Col <= r.RowLength(sl.Row)
}

// Capacity is the number of slots.
func (r Rack) Capacity() int {
	n := 0
	for row := 1; row <= r.Rows; row++ {
		n += r.RowLength(row)
	}
	return n
}

type undoEntry struct {
	rackID, wineID int64
	slot           Slot
	price          sql.NullInt64
	expires        time.Time
}

// Service manages racks and bottles. The zero value of Now means time.Now.
type Service struct {
	DB      *sql.DB
	Q       *q.Queries
	Regions *regions.Index
	// Now is the clock for undo expiry; tests inject one.
	Now func() time.Time

	mu   sync.Mutex
	undo map[string]undoEntry
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

func (in RackInput) normalise() (RackInput, error) {
	in.Name = strings.TrimSpace(in.Name)
	in.Location = strings.TrimSpace(in.Location)
	in.Description = strings.TrimSpace(in.Description)
	errs := ValidationError{}
	if in.Name == "" {
		errs["name"] = "This field is required."
	}
	if in.Rows < 1 || in.Rows > MaxSize {
		errs["rows"] = fmt.Sprintf("Enter a number between 1 and %d.", MaxSize)
	}
	if in.Columns < 1 || in.Columns > MaxSize {
		errs["columns"] = fmt.Sprintf("Enter a number between 1 and %d.", MaxSize)
	} else if in.Staggered && in.Columns < 2 {
		errs["columns"] = "A staggered rack needs at least 2 columns."
	}
	if len(errs) > 0 {
		return in, errs
	}
	return in, nil
}

// Validate returns the field errors of the input, or nil.
func (in RackInput) Validate() ValidationError {
	_, err := in.normalise()
	ve, _ := err.(ValidationError)
	return ve
}

// ListRacks returns every rack ordered by name.
func (s *Service) ListRacks(ctx context.Context) ([]Rack, error) {
	rows, err := s.Q.ListRacks(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]Rack, len(rows))
	for i, r := range rows {
		out[i] = Rack{ID: r.ID, Name: r.Name, Location: r.Location, Description: r.Description,
			Rows: int(r.Rows), Columns: int(r.Columns), Bottles: int(r.BottleCount), Staggered: r.Staggered}
	}
	return out, nil
}

// GetRack returns one rack, or ErrNotFound.
func (s *Service) GetRack(ctx context.Context, id int64) (Rack, error) {
	r, err := s.Q.GetRack(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return Rack{}, ErrNotFound
	}
	if err != nil {
		return Rack{}, err
	}
	return rackFromRow(r), nil
}

func rackFromRow(r q.GetRackRow) Rack {
	return Rack{ID: r.ID, Name: r.Name, Location: r.Location, Description: r.Description,
		Rows: int(r.Rows), Columns: int(r.Columns), Bottles: int(r.BottleCount), Staggered: r.Staggered}
}

// CreateRack validates and inserts a rack.
func (s *Service) CreateRack(ctx context.Context, in RackInput) (int64, error) {
	in, err := in.normalise()
	if err != nil {
		return 0, err
	}
	return s.Q.InsertRack(ctx, q.InsertRackParams{Name: in.Name, Location: in.Location,
		Description: in.Description, Rows: int64(in.Rows), Columns: int64(in.Columns), Staggered: in.Staggered})
}

// UpdateRack validates and saves a rack. Losing an occupied slot (by shrinking
// it or making it staggered) returns ErrRackTooSmall.
func (s *Service) UpdateRack(ctx context.Context, id int64, in RackInput) error {
	in, err := in.normalise()
	if err != nil {
		return err
	}
	return s.inTx(ctx, func(qq *q.Queries) error {
		cells, err := qq.ListRackCells(ctx, id)
		if err != nil {
			return err
		}
		next := Rack{Rows: in.Rows, Columns: in.Columns, Staggered: in.Staggered}
		for _, c := range cells {
			if !next.Has(Slot{Row: int(c.Row), Col: int(c.Col)}) {
				return ErrRackTooSmall
			}
		}
		n, err := qq.UpdateRack(ctx, q.UpdateRackParams{Name: in.Name, Location: in.Location,
			Description: in.Description, Rows: int64(in.Rows), Columns: int64(in.Columns),
			Staggered: in.Staggered, ID: id})
		if err != nil {
			return err
		}
		if n == 0 {
			return ErrNotFound
		}
		return nil
	})
}

// DeleteRack deletes an empty rack; with bottles it returns ErrRackNotEmpty.
func (s *Service) DeleteRack(ctx context.Context, id int64) error {
	return s.inTx(ctx, func(qq *q.Queries) error {
		n, err := qq.CountRackBottles(ctx, id)
		if err != nil {
			return err
		}
		if n > 0 {
			return ErrRackNotEmpty
		}
		deleted, err := qq.DeleteRack(ctx, id)
		if err != nil {
			return err
		}
		if deleted == 0 {
			return ErrNotFound
		}
		return nil
	})
}

// inTx runs fn in a transaction (the pool takes the write lock at BEGIN).
func (s *Service) inTx(ctx context.Context, fn func(*q.Queries) error) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := fn(s.Q.WithTx(tx)); err != nil {
		return err
	}
	return tx.Commit()
}

// Constraint codes of SQLite (extended result codes).
const (
	sqliteConstraintPrimaryKey = 1555
	sqliteConstraintUnique     = 2067
	sqliteConstraintForeignKey = 787
)

func sqliteCode(err error) int {
	var se *sqlite.Error
	if errors.As(err, &se) {
		return se.Code()
	}
	return 0
}

// insertBottle inserts one bottle, mapping a slot clash to ErrSlotTaken and a
// missing rack or wine to ErrNotFound.
func insertBottle(ctx context.Context, qq *q.Queries, p q.InsertBottleParams) error {
	err := qq.InsertBottle(ctx, p)
	switch sqliteCode(err) {
	case 0:
		return err
	case sqliteConstraintUnique, sqliteConstraintPrimaryKey:
		return ErrSlotTaken
	case sqliteConstraintForeignKey:
		return ErrNotFound
	}
	return err
}

func nullPrice(p *int64) sql.NullInt64 {
	if p == nil {
		return sql.NullInt64{}
	}
	return sql.NullInt64{Int64: *p, Valid: true}
}

// AddBottles puts one bottle of the wine in each slot, in one transaction.
// On any conflict nothing is written and ErrSlotTaken is returned.
func (s *Service) AddBottles(ctx context.Context, wineID, rackID int64, slots []Slot, priceCents *int64) error {
	return s.inTx(ctx, func(qq *q.Queries) error {
		rack, err := qq.GetRack(ctx, rackID)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		for _, sl := range slots {
			if !rackFromRow(rack).Has(sl) {
				return ErrBadSlot
			}
		}
		for _, sl := range slots {
			if err := insertBottle(ctx, qq, q.InsertBottleParams{RackID: rackID, Row: int64(sl.Row),
				Col: int64(sl.Col), WineID: wineID, PriceCents: nullPrice(priceCents)}); err != nil {
				return err
			}
		}
		return nil
	})
}

// Drink removes the bottle as drunk. The returned token undoes it for 15 s.
func (s *Service) Drink(ctx context.Context, bottleID int64) (string, error) {
	return s.take(ctx, bottleID)
}

// Remove removes the bottle (a correction). The returned token undoes it for 15 s.
func (s *Service) Remove(ctx context.Context, bottleID int64) (string, error) {
	return s.take(ctx, bottleID)
}

func (s *Service) take(ctx context.Context, bottleID int64) (string, error) {
	var e undoEntry
	err := s.inTx(ctx, func(qq *q.Queries) error {
		b, err := qq.GetBottle(ctx, bottleID)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if _, err := qq.DeleteBottle(ctx, bottleID); err != nil {
			return err
		}
		e = undoEntry{rackID: b.RackID, wineID: b.WineID, slot: Slot{int(b.Row), int(b.Col)}, price: b.PriceCents}
		return nil
	})
	if err != nil {
		return "", err
	}
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	token := base64.RawURLEncoding.EncodeToString(buf)
	now := s.now()
	e.expires = now.Add(UndoWindow)

	s.mu.Lock()
	defer s.mu.Unlock()
	if s.undo == nil {
		s.undo = map[string]undoEntry{}
	}
	for t, old := range s.undo {
		if !now.Before(old.expires) {
			delete(s.undo, t)
		}
	}
	s.undo[token] = e
	return token, nil
}

// Undo puts a drunk or removed bottle back, with the same wine, slot and
// price. It returns ErrUndoGone for an unknown or expired token and
// ErrSlotTaken when the slot was refilled meanwhile.
func (s *Service) Undo(ctx context.Context, token string) error {
	s.mu.Lock()
	e, ok := s.undo[token]
	if ok && !s.now().Before(e.expires) {
		delete(s.undo, token)
		ok = false
	}
	s.mu.Unlock()
	if !ok {
		return ErrUndoGone
	}
	err := s.inTx(ctx, func(qq *q.Queries) error {
		return insertBottle(ctx, qq, q.InsertBottleParams{RackID: e.rackID, Row: int64(e.slot.Row),
			Col: int64(e.slot.Col), WineID: e.wineID, PriceCents: e.price})
	})
	if errors.Is(err, ErrNotFound) { // the wine or rack was deleted meanwhile
		err = ErrUndoGone
	}
	if err == nil || errors.Is(err, ErrUndoGone) {
		s.mu.Lock()
		delete(s.undo, token)
		s.mu.Unlock()
	}
	return err
}

// Move puts the bottle in a free slot of the given rack. Moving it to its
// own slot does nothing; an occupied slot returns ErrSlotTaken.
func (s *Service) Move(ctx context.Context, bottleID, rackID int64, sl Slot) error {
	return s.inTx(ctx, func(qq *q.Queries) error {
		b, err := qq.GetBottle(ctx, bottleID)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if b.RackID == rackID && int(b.Row) == sl.Row && int(b.Col) == sl.Col {
			return nil
		}
		rack, err := qq.GetRack(ctx, rackID)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if !rackFromRow(rack).Has(sl) {
			return ErrBadSlot
		}
		err = qq.MoveBottle(ctx, q.MoveBottleParams{RackID: rackID, Row: int64(sl.Row), Col: int64(sl.Col), ID: bottleID})
		if c := sqliteCode(err); c == sqliteConstraintUnique || c == sqliteConstraintPrimaryKey {
			return ErrSlotTaken
		}
		return err
	})
}

// PickerCell is one slot of the slot picker.
type PickerCell struct {
	Row    int    `json:"row"`
	Column int    `json:"column"`
	State  string `json:"state"` // "free" or "occupied"
}

// PickerRack is one rack of the slot picker.
type PickerRack struct {
	ID      int64  `json:"id"`
	Name    string `json:"name"`
	Rows    int    `json:"rows"`
	Columns int    `json:"columns"`
	// Staggered racks have rows one slot short (see Rack.RowLength).
	Staggered bool         `json:"staggered"`
	Cells     []PickerCell `json:"cells"`
}

// Picker returns every rack with the state of each slot.
func (s *Service) Picker(ctx context.Context) ([]PickerRack, error) {
	list, err := s.ListRacks(ctx)
	if err != nil {
		return nil, err
	}
	cells, err := s.Q.ListAllCells(ctx)
	if err != nil {
		return nil, err
	}
	taken := map[int64]map[Slot]bool{}
	for _, c := range cells {
		if taken[c.RackID] == nil {
			taken[c.RackID] = map[Slot]bool{}
		}
		taken[c.RackID][Slot{int(c.Row), int(c.Col)}] = true
	}
	out := make([]PickerRack, len(list))
	for i, r := range list {
		pr := PickerRack{ID: r.ID, Name: r.Name, Rows: r.Rows, Columns: r.Columns, Staggered: r.Staggered,
			Cells: make([]PickerCell, 0, r.Capacity())}
		for row := 1; row <= r.Rows; row++ {
			for col := 1; col <= r.RowLength(row); col++ {
				state := "free"
				if taken[r.ID][Slot{row, col}] {
					state = "occupied"
				}
				pr.Cells = append(pr.Cells, PickerCell{Row: row, Column: col, State: state})
			}
		}
		out[i] = pr
	}
	return out, nil
}

// PickerJSON is Picker as JSON: [{id, name, rows, columns, staggered, cells:[{row, column, state}]}].
func (s *Service) PickerJSON(ctx context.Context) ([]byte, error) {
	p, err := s.Picker(ctx)
	if err != nil {
		return nil, err
	}
	return json.Marshal(p)
}
