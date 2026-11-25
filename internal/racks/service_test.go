package racks

import (
	"context"
	"errors"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/KaloyanTanev/izba/internal/db"
	"github.com/KaloyanTanev/izba/internal/db/q"
	"github.com/KaloyanTanev/izba/internal/photos"
	"github.com/KaloyanTanev/izba/internal/regions"
	"github.com/KaloyanTanev/izba/internal/wines"
)

type env struct {
	*Service
	wines *wines.Service
	clock *time.Time
}

func newEnv(t *testing.T) env {
	t.Helper()
	// A file database, so the concurrency test really uses several connections.
	d, err := db.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	if err := db.Migrate(d); err != nil {
		t.Fatal(err)
	}
	idx, err := regions.Load(context.Background(), d)
	if err != nil {
		t.Fatal(err)
	}
	qq := q.New(d)
	now := time.Date(2026, 11, 24, 12, 0, 0, 0, time.UTC)
	e := env{
		Service: &Service{DB: d, Q: qq, Regions: idx},
		wines:   &wines.Service{DB: d, Q: qq, Regions: idx, Photos: photos.Store{Dir: t.TempDir()}},
		clock:   &now,
	}
	e.Service.Now = func() time.Time { return *e.clock }
	return e
}

func (e env) rack(t *testing.T, rows, cols int) int64 {
	t.Helper()
	id, err := e.CreateRack(context.Background(), RackInput{Name: "Cellar", Rows: rows, Columns: cols})
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func (e env) wine(t *testing.T, in wines.Input) int64 {
	t.Helper()
	if in.Name == "" {
		in.Name = "Mavrud"
	}
	if in.WineType == "" {
		in.WineType, in.Category = "RE", "DR"
	}
	if in.Country == "" {
		in.Country = "BG"
	}
	in.SizeLiters = 0.75
	id, err := e.wines.Create(context.Background(), in)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func (e env) count(t *testing.T, query string, args ...any) int {
	t.Helper()
	var n int
	if err := e.DB.QueryRow(query, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func (e env) bottleID(t *testing.T, rack int64, row, col int) int64 {
	t.Helper()
	var id int64
	if err := e.DB.QueryRow("SELECT id FROM bottle WHERE rack_id=? AND row=? AND col=?", rack, row, col).Scan(&id); err != nil {
		t.Fatalf("no bottle at %d,%d: %v", row, col, err)
	}
	return id
}

var ctx = context.Background()

func TestAddBottlesIsAllOrNothing(t *testing.T) {
	e := newEnv(t)
	r, w := e.rack(t, 4, 4), e.wine(t, wines.Input{})
	if err := e.AddBottles(ctx, w, r, []Slot{{1, 2}}, nil); err != nil {
		t.Fatal(err)
	}
	err := e.AddBottles(ctx, w, r, []Slot{{1, 1}, {1, 2}}, nil)
	if !errors.Is(err, ErrSlotTaken) {
		t.Fatalf("err = %v, want ErrSlotTaken", err)
	}
	if n := e.count(t, "SELECT COUNT(*) FROM bottle"); n != 1 {
		t.Fatalf("bottles = %d, want 1 (nothing written)", n)
	}
}

func TestAddBottlesRejectsOutsideAndMissing(t *testing.T) {
	e := newEnv(t)
	r, w := e.rack(t, 2, 2), e.wine(t, wines.Input{})
	if err := e.AddBottles(ctx, w, r, []Slot{{3, 1}}, nil); !errors.Is(err, ErrBadSlot) {
		t.Fatalf("outside: %v", err)
	}
	if err := e.AddBottles(ctx, w, 999, []Slot{{1, 1}}, nil); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing rack: %v", err)
	}
	if err := e.AddBottles(ctx, 999, r, []Slot{{1, 1}}, nil); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing wine: %v", err)
	}
	if err := e.AddBottles(ctx, w, r, []Slot{{1, 1}, {1, 1}}, nil); !errors.Is(err, ErrSlotTaken) {
		t.Fatalf("same slot twice: %v", err)
	}
	if n := e.count(t, "SELECT COUNT(*) FROM bottle"); n != 0 {
		t.Fatalf("bottles = %d, want 0", n)
	}
}

func TestConcurrentAddOfSameSlot(t *testing.T) {
	e := newEnv(t)
	r, w := e.rack(t, 4, 4), e.wine(t, wines.Input{})
	errs := make([]error, 2)
	var wg sync.WaitGroup
	for i := range errs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			errs[i] = e.AddBottles(ctx, w, r, []Slot{{2, 2}}, nil)
		}()
	}
	wg.Wait()
	ok, taken := 0, 0
	for _, err := range errs {
		switch {
		case err == nil:
			ok++
		case errors.Is(err, ErrSlotTaken):
			taken++
		default:
			t.Fatalf("unexpected error %v", err)
		}
	}
	if ok != 1 || taken != 1 {
		t.Fatalf("ok=%d taken=%d, want 1 and 1", ok, taken)
	}
	if n := e.count(t, "SELECT COUNT(*) FROM bottle"); n != 1 {
		t.Fatalf("bottles = %d", n)
	}
}

func TestDrinkThenUndoRestoresSlotAndPrice(t *testing.T) {
	e := newEnv(t)
	r, w := e.rack(t, 4, 4), e.wine(t, wines.Input{})
	price := int64(1850)
	if err := e.AddBottles(ctx, w, r, []Slot{{2, 3}}, &price); err != nil {
		t.Fatal(err)
	}
	token, err := e.Drink(ctx, e.bottleID(t, r, 2, 3))
	if err != nil || token == "" {
		t.Fatalf("Drink = %q, %v", token, err)
	}
	if n := e.count(t, "SELECT COUNT(*) FROM bottle"); n != 0 {
		t.Fatalf("bottles after drink = %d", n)
	}
	if err := e.Undo(ctx, token); err != nil {
		t.Fatal(err)
	}
	var gotWine, gotPrice int64
	if err := e.DB.QueryRow("SELECT wine_id, price_cents FROM bottle WHERE rack_id=? AND row=2 AND col=3", r).Scan(&gotWine, &gotPrice); err != nil {
		t.Fatal(err)
	}
	if gotWine != w || gotPrice != price {
		t.Fatalf("restored wine=%d price=%d", gotWine, gotPrice)
	}
	if err := e.Undo(ctx, token); !errors.Is(err, ErrUndoGone) {
		t.Fatalf("second undo = %v, want ErrUndoGone", err)
	}
}

func TestUndoAfterSlotRefilled(t *testing.T) {
	e := newEnv(t)
	r, w := e.rack(t, 4, 4), e.wine(t, wines.Input{})
	_ = e.AddBottles(ctx, w, r, []Slot{{1, 1}}, nil)
	token, err := e.Remove(ctx, e.bottleID(t, r, 1, 1))
	if err != nil {
		t.Fatal(err)
	}
	if err := e.AddBottles(ctx, w, r, []Slot{{1, 1}}, nil); err != nil {
		t.Fatal(err)
	}
	if err := e.Undo(ctx, token); !errors.Is(err, ErrSlotTaken) {
		t.Fatalf("undo = %v, want ErrSlotTaken", err)
	}
	if n := e.count(t, "SELECT COUNT(*) FROM bottle"); n != 1 {
		t.Fatalf("bottles = %d", n)
	}
}

func TestUndoExpiresAfter15Seconds(t *testing.T) {
	e := newEnv(t)
	r, w := e.rack(t, 4, 4), e.wine(t, wines.Input{})
	_ = e.AddBottles(ctx, w, r, []Slot{{1, 1}, {1, 2}}, nil)
	late, _ := e.Drink(ctx, e.bottleID(t, r, 1, 1))
	soon, _ := e.Drink(ctx, e.bottleID(t, r, 1, 2))

	*e.clock = e.clock.Add(14 * time.Second)
	if err := e.Undo(ctx, soon); err != nil {
		t.Fatalf("undo at 14 s: %v", err)
	}
	*e.clock = e.clock.Add(time.Second)
	if err := e.Undo(ctx, late); !errors.Is(err, ErrUndoGone) {
		t.Fatalf("undo at 15 s = %v, want ErrUndoGone", err)
	}
	if err := e.Undo(ctx, "nope"); !errors.Is(err, ErrUndoGone) {
		t.Fatalf("unknown token = %v", err)
	}
}

func TestUndoAfterWineDeleted(t *testing.T) {
	e := newEnv(t)
	r, w := e.rack(t, 4, 4), e.wine(t, wines.Input{})
	_ = e.AddBottles(ctx, w, r, []Slot{{1, 1}}, nil)
	token, _ := e.Drink(ctx, e.bottleID(t, r, 1, 1))
	if err := e.wines.Delete(ctx, w); err != nil {
		t.Fatal(err)
	}
	if err := e.Undo(ctx, token); !errors.Is(err, ErrUndoGone) {
		t.Fatalf("undo = %v, want ErrUndoGone", err)
	}
}

func TestMove(t *testing.T) {
	e := newEnv(t)
	a, b := e.rack(t, 4, 4), e.rack(t, 2, 2)
	w := e.wine(t, wines.Input{})
	price := int64(900)
	_ = e.AddBottles(ctx, w, a, []Slot{{1, 1}}, &price)
	_ = e.AddBottles(ctx, w, b, []Slot{{1, 2}}, nil)
	id := e.bottleID(t, a, 1, 1)

	if err := e.Move(ctx, id, b, Slot{1, 2}); !errors.Is(err, ErrSlotTaken) {
		t.Fatalf("move to taken = %v", err)
	}
	if err := e.Move(ctx, id, a, Slot{1, 1}); err != nil {
		t.Fatalf("move to own slot = %v", err)
	}
	if err := e.Move(ctx, id, b, Slot{3, 1}); !errors.Is(err, ErrBadSlot) {
		t.Fatalf("move outside = %v", err)
	}
	if err := e.Move(ctx, id, b, Slot{2, 2}); err != nil {
		t.Fatalf("move to free slot in another rack = %v", err)
	}
	var rack, row, col, gotPrice int64
	if err := e.DB.QueryRow("SELECT rack_id, row, col, price_cents FROM bottle WHERE id=?", id).Scan(&rack, &row, &col, &gotPrice); err != nil {
		t.Fatal(err)
	}
	if rack != b || row != 2 || col != 2 || gotPrice != price {
		t.Fatalf("bottle at rack %d (%d,%d) price %d", rack, row, col, gotPrice)
	}
	if err := e.Move(ctx, 999, a, Slot{1, 1}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing bottle = %v", err)
	}
}

func TestRackCRUDAndGuards(t *testing.T) {
	e := newEnv(t)
	r, w := e.rack(t, 4, 4), e.wine(t, wines.Input{})
	_ = e.AddBottles(ctx, w, r, []Slot{{3, 4}}, nil)

	if err := e.DeleteRack(ctx, r); !errors.Is(err, ErrRackNotEmpty) {
		t.Fatalf("delete with bottles = %v", err)
	}
	if err := e.UpdateRack(ctx, r, RackInput{Name: "Small", Rows: 2, Columns: 4}); !errors.Is(err, ErrRackTooSmall) {
		t.Fatalf("shrink rows = %v", err)
	}
	if err := e.UpdateRack(ctx, r, RackInput{Name: "Small", Rows: 4, Columns: 3}); !errors.Is(err, ErrRackTooSmall) {
		t.Fatalf("shrink columns = %v", err)
	}
	if err := e.UpdateRack(ctx, r, RackInput{Name: " Big ", Location: "Cellar", Rows: 5, Columns: 6}); err != nil {
		t.Fatal(err)
	}
	got, err := e.GetRack(ctx, r)
	if err != nil || got.Name != "Big" || got.Rows != 5 || got.Columns != 6 || got.Bottles != 1 || got.Capacity() != 30 {
		t.Fatalf("GetRack = %+v, %v", got, err)
	}
	list, _ := e.ListRacks(ctx)
	if len(list) != 1 || list[0].Bottles != 1 {
		t.Fatalf("ListRacks = %+v", list)
	}

	_, _ = e.Drink(ctx, e.bottleID(t, r, 3, 4))
	if err := e.DeleteRack(ctx, r); err != nil {
		t.Fatal(err)
	}
	if _, err := e.GetRack(ctx, r); !errors.Is(err, ErrNotFound) {
		t.Fatalf("after delete = %v", err)
	}
	if err := e.DeleteRack(ctx, r); !errors.Is(err, ErrNotFound) {
		t.Fatalf("delete twice = %v", err)
	}
	if err := e.UpdateRack(ctx, 999, RackInput{Name: "x", Rows: 1, Columns: 1}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("update missing = %v", err)
	}
}

func TestRackValidation(t *testing.T) {
	e := newEnv(t)
	for _, in := range []RackInput{
		{Name: "", Rows: 3, Columns: 3},
		{Name: "x", Rows: 0, Columns: 3},
		{Name: "x", Rows: 3, Columns: 31},
	} {
		var ve ValidationError
		if _, err := e.CreateRack(ctx, in); !errors.As(err, &ve) || len(ve) != 1 {
			t.Errorf("CreateRack(%+v) = %v, want one field error", in, err)
		}
	}
	if _, err := e.CreateRack(ctx, RackInput{Name: "x", Rows: 30, Columns: 1}); err != nil {
		t.Fatalf("30 rows: %v", err)
	}
}

func TestPickerStatesAndJSON(t *testing.T) {
	e := newEnv(t)
	r, w := e.rack(t, 2, 3), e.wine(t, wines.Input{})
	_ = e.AddBottles(ctx, w, r, []Slot{{2, 1}}, nil)

	p, err := e.Picker(ctx)
	if err != nil || len(p) != 1 || len(p[0].Cells) != 6 {
		t.Fatalf("Picker = %+v, %v", p, err)
	}
	for _, c := range p[0].Cells {
		want := "free"
		if c.Row == 2 && c.Column == 1 {
			want = "occupied"
		}
		if c.State != want {
			t.Errorf("cell %d,%d = %s, want %s", c.Row, c.Column, c.State, want)
		}
	}
	j, _ := e.PickerJSON(ctx)
	if want := `{"id":` + "1" + `,"name":"Cellar","rows":2,"columns":3,"staggered":false,"cells":[{"row":1,"column":1,"state":"free"}`; string(j)[1:len(want)+1] != want {
		t.Fatalf("json = %s", j)
	}

	empty := newEnv(t)
	if j, _ := empty.PickerJSON(ctx); string(j) != "[]" {
		t.Fatalf("empty picker = %s", j)
	}
}

func TestStaggeredRack(t *testing.T) {
	e := newEnv(t)
	// 4 rows from the top: 6, 7, 6, 7 (the bottom row is full).
	id, err := e.CreateRack(ctx, RackInput{Name: "Wall", Rows: 4, Columns: 7, Staggered: true})
	if err != nil {
		t.Fatal(err)
	}
	r, _ := e.GetRack(ctx, id)
	if !r.Staggered || r.Capacity() != 26 {
		t.Fatalf("rack = %+v, capacity %d", r, r.Capacity())
	}
	for row, want := range map[int]int{1: 6, 2: 7, 3: 6, 4: 7} {
		if got := r.RowLength(row); got != want {
			t.Errorf("row %d length = %d, want %d", row, got, want)
		}
	}
	if odd := (Rack{Rows: 3, Columns: 7, Staggered: true}); odd.RowLength(1) != 7 || odd.RowLength(2) != 6 || odd.Capacity() != 20 {
		t.Errorf("3 rows: lengths %d %d, capacity %d", odd.RowLength(1), odd.RowLength(2), odd.Capacity())
	}

	w := e.wine(t, wines.Input{})
	if err := e.AddBottles(ctx, w, id, []Slot{{1, 7}}, nil); !errors.Is(err, ErrBadSlot) {
		t.Fatalf("add to the missing slot = %v", err)
	}
	if err := e.AddBottles(ctx, w, id, []Slot{{1, 6}, {2, 7}}, nil); err != nil {
		t.Fatal(err)
	}
	p, _ := e.Picker(ctx)
	if len(p[0].Cells) != 26 || !p[0].Staggered {
		t.Fatalf("picker = %d cells, staggered %v", len(p[0].Cells), p[0].Staggered)
	}
	pay, _ := e.Payload(ctx, id)
	if !pay.Staggered || pay.Capacity() != 26 {
		t.Fatalf("payload staggered %v, capacity %d", pay.Staggered, pay.Capacity())
	}

	// Back to a plain grid and staggered again: fine while no bottle is in a
	// slot that a short row loses.
	if err := e.UpdateRack(ctx, id, RackInput{Name: "Wall", Rows: 4, Columns: 7}); err != nil {
		t.Fatal(err)
	}
	if err := e.AddBottles(ctx, w, id, []Slot{{3, 7}}, nil); err != nil {
		t.Fatal(err)
	}
	if err := e.UpdateRack(ctx, id, RackInput{Name: "Wall", Rows: 4, Columns: 7, Staggered: true}); !errors.Is(err, ErrRackTooSmall) {
		t.Fatalf("stagger over a bottle = %v", err)
	}
	if err := (RackInput{Name: "x", Rows: 2, Columns: 1, Staggered: true}).Validate(); err["columns"] == "" {
		t.Errorf("staggered 1 column accepted")
	}
}
