package regions

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"github.com/KaloyanTanev/izba/internal/db"
	"github.com/KaloyanTanev/izba/internal/geo"
)

func openDB(t *testing.T) *sql.DB {
	t.Helper()
	d, err := db.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	if err := db.Migrate(d); err != nil {
		t.Fatal(err)
	}
	return d
}

func load(t *testing.T) *Index {
	t.Helper()
	idx, err := Load(context.Background(), openDB(t))
	if err != nil {
		t.Fatal(err)
	}
	return idx
}

func TestLoadCountsAndIdempotent(t *testing.T) {
	d := openDB(t)
	start := time.Now()
	a, err := Load(context.Background(), d)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("first load took %s", time.Since(start))
	if n := len(a.All()); n != 1170 {
		t.Fatalf("regions = %d, want 1170", n)
	}
	b, err := Load(context.Background(), d)
	if err != nil {
		t.Fatal(err)
	}
	if len(b.All()) != 1170 {
		t.Fatalf("second load regions = %d", len(b.All()))
	}
	var rows int
	if err := d.QueryRow("SELECT count(*) FROM pdo_region").Scan(&rows); err != nil || rows != 1170 {
		t.Fatalf("rows = %d, err %v", rows, err)
	}
	for _, r := range a.All() {
		r2 := b.ByID(r.ID)
		if r2 == nil || r2.Name != r.Name || r2.Country != r.Country {
			t.Fatalf("id %d changed across loads", r.ID)
		}
	}
}

func TestByPoint(t *testing.T) {
	idx := load(t)
	cases := []struct {
		name    string
		p       geo.Point
		country string
		want    string
	}{
		{"vratsa", geo.Point{Lon: 24.0075, Lat: 43.675}, "bg", "Vratsa"},
		{"vratsa no country", geo.Point{Lon: 24.0075, Lat: 43.675}, "", "Vratsa"},
		{"wrong country", geo.Point{Lon: 24.0075, Lat: 43.675}, "RO", ""},
		{"atlantic", geo.Point{Lon: -30, Lat: 40}, "", ""},
		{"smallest wins", geo.Point{Lon: 2.65, Lat: 43.05}, "", "Corbières"},
		{"smallest wins FR", geo.Point{Lon: 2.65, Lat: 43.05}, " fr ", "Corbières"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := idx.ByPoint(c.p, c.country)
			if c.want == "" {
				if got != nil {
					t.Fatalf("got %v, want nil", got)
				}
				return
			}
			if got == nil || got.Name != c.want {
				t.Fatalf("got %v, want %s", got, c.want)
			}
		})
	}
}

func TestByPointBothContain(t *testing.T) {
	idx := load(t)
	p := geo.Point{Lon: 2.65, Lat: 43.05}
	var names []string
	for _, r := range idx.All() {
		if r.Country == "FR" && r.contains(p) {
			names = append(names, r.Name)
		}
	}
	has := func(n string) bool {
		for _, x := range names {
			if x == n {
				return true
			}
		}
		return false
	}
	if !has("Corbières") || !has("Languedoc") {
		t.Fatalf("point in %v, want both Corbières and Languedoc", names)
	}
}

func TestByName(t *testing.T) {
	idx := load(t)
	for _, c := range []struct{ country, text, want string }{
		{"BG", "Враца", "Vratsa"},
		{"bg", "VRATSA PDO", "Vratsa"},
		{"RO", "Dealu Mare", "Dealu Mare"},
		{"BG", "Danube Plain", ""},
		{"BG", "Storgozia", ""},
		{"BG", "", ""},
		{"", "Vratsa", ""},
	} {
		got := idx.ByName(c.country, c.text)
		if c.want == "" && got != nil || c.want != "" && (got == nil || got.Name != c.want) {
			t.Errorf("ByName(%q, %q) = %v, want %q", c.country, c.text, got, c.want)
		}
	}
}

func TestByNameCasefold(t *testing.T) {
	idx := load(t)
	a := idx.ByName("DE", "Hessische Bergstrasse")
	b := idx.ByName("DE", "Hessische Bergstraße")
	if a == nil || a != b {
		t.Fatalf("ss vs ß: %v vs %v", a, b)
	}
}

func TestHasCountry(t *testing.T) {
	idx := load(t)
	if !idx.HasCountry("bg") || !idx.HasCountry(" BG ") {
		t.Error("BG should exist")
	}
	if idx.HasCountry("US") || idx.HasCountry("") {
		t.Error("US and empty should not exist")
	}
}

func TestString(t *testing.T) {
	if s := (&Region{Name: "Vratsa", NativeName: "Враца"}).String(); s != "Vratsa (Враца)" {
		t.Error(s)
	}
	if s := (&Region{Name: "Dealu Mare", NativeName: "Dealu Mare"}).String(); s != "Dealu Mare" {
		t.Error(s)
	}
	if s := (&Region{Name: "X"}).String(); s != "X" {
		t.Error(s)
	}
}

func TestByIDAndPoint(t *testing.T) {
	idx := load(t)
	r := idx.ByName("BG", "Vratsa")
	if r == nil || idx.ByID(r.ID) != r {
		t.Fatal("ByID mismatch")
	}
	if r.Point.Lon == 0 || r.Point.Lat == 0 {
		t.Error("point not loaded")
	}
	if idx.ByID(-1) != nil {
		t.Error("unknown id should be nil")
	}
}

func square(x0, y0, x1, y1 float64) [][2]float64 {
	return [][2]float64{{x0, y0}, {x1, y0}, {x1, y1}, {x0, y1}}
}

func TestInRing(t *testing.T) {
	ring := square(0, 0, 10, 10)
	if !inRing(ring, 5, 5) {
		t.Error("inside")
	}
	if inRing(ring, 11, 5) || inRing(ring, 5, -1) {
		t.Error("outside")
	}
}

func TestInPolygonHole(t *testing.T) {
	poly := [][][2]float64{square(0, 0, 10, 10), square(4, 4, 6, 6)}
	if !inPolygon(poly, 2, 2) {
		t.Error("in shell")
	}
	if inPolygon(poly, 5, 5) {
		t.Error("in hole")
	}
}

func TestMultiPolygonAndBBoxEdge(t *testing.T) {
	r := &Region{
		minLon: 0, minLat: 0, maxLon: 30, maxLat: 10,
		polygons: [][][][2]float64{
			{square(0, 0, 10, 10)},
			{square(20, 0, 30, 10)},
		},
	}
	if !r.contains(geo.Point{Lon: 25, Lat: 5}) || !r.contains(geo.Point{Lon: 5, Lat: 5}) {
		t.Error("inside either polygon")
	}
	if r.contains(geo.Point{Lon: 15, Lat: 5}) {
		t.Error("gap between polygons")
	}
	if r.contains(geo.Point{Lon: 31, Lat: 5}) {
		t.Error("outside bbox")
	}
	// On the bbox edge the point passes the bbox filter and the ray cast decides:
	// the left edge counts as inside, the right edge and the top edge do not.
	if !r.contains(geo.Point{Lon: 0, Lat: 5}) {
		t.Error("left bbox edge should be inside")
	}
	if r.contains(geo.Point{Lon: 30, Lat: 5}) || r.contains(geo.Point{Lon: 30, Lat: 10}) {
		t.Error("right and top bbox edges should be outside")
	}
}
