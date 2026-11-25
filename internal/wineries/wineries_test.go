package wineries

import (
	"context"
	"testing"

	"github.com/KaloyanTanev/izba/internal/db"
	"github.com/KaloyanTanev/izba/internal/db/q"
	"github.com/KaloyanTanev/izba/internal/geo"
)

func newQ(t *testing.T) *q.Queries {
	t.Helper()
	d, err := db.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	if err := db.Migrate(d); err != nil {
		t.Fatal(err)
	}
	return q.New(d)
}

func TestGetOrCreateAndFind(t *testing.T) {
	ctx := context.Background()
	qq := newQ(t)
	loc := &geo.Point{Lon: 24.0075, Lat: 43.675}
	w, err := GetOrCreate(ctx, qq, "  AHINORA WINES Ltd. ", "BG", "Selanovtsi", loc)
	if err != nil {
		t.Fatal(err)
	}
	if w.Name != "AHINORA WINES Ltd." || w.NormalizedName != "ahinora wines" || w.Address != "Selanovtsi" ||
		w.Country != "BG" || !w.LocationLon.Valid || w.LocationLon.Float64 != 24.0075 || w.LocationLat.Float64 != 43.675 {
		t.Fatalf("winery = %+v", w)
	}

	again, err := GetOrCreate(ctx, qq, "Ahinora Wines", "BG", "", nil)
	if err != nil || again.ID != w.ID {
		t.Fatalf("second = %+v, %v; want id %d", again, err, w.ID)
	}
	found, err := Find(ctx, qq, "ahinora wines EOOD", "BG")
	if err != nil || found == nil || found.ID != w.ID {
		t.Fatalf("Find = %+v, %v", found, err)
	}
}

func TestFindMisses(t *testing.T) {
	ctx := context.Background()
	qq := newQ(t)
	if _, err := GetOrCreate(ctx, qq, "Ahinora Wines", "BG", "", nil); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ name, country string }{
		{"Ahinora Wines", "RO"}, // other country
		{"Other", "BG"},
		{"", "BG"},
		{"Ltd.", ""}, // normalises to "ltd" but not in DB
	} {
		w, err := Find(ctx, qq, c.name, c.country)
		if err != nil || w != nil {
			t.Fatalf("Find(%q,%q) = %+v, %v; want nil, nil", c.name, c.country, w, err)
		}
	}
}

func TestGetOrCreateNoLocation(t *testing.T) {
	w, err := GetOrCreate(context.Background(), newQ(t), "Vila", "BG", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	if w.LocationLon.Valid || w.LocationLat.Valid {
		t.Fatalf("location set: %+v", w)
	}
}

func TestGetOrCreateEmptyName(t *testing.T) {
	for _, name := range []string{"", "   ", " . - "} {
		if _, err := GetOrCreate(context.Background(), newQ(t), name, "BG", "", nil); err == nil {
			t.Fatalf("name %q: want error", name)
		}
	}
}

func TestGetOrCreateRaceRecoversFromUniqueViolation(t *testing.T) {
	ctx := context.Background()
	qq := newQ(t)
	// Simulate losing the race: the row appears after Find would have missed.
	// CreateWinery directly, then call the create path via createOrFind.
	first, err := qq.CreateWinery(ctx, q.CreateWineryParams{Name: "Vila", NormalizedName: "vila", Country: "BG"})
	if err != nil {
		t.Fatal(err)
	}
	got, err := create(ctx, qq, "Vila", "vila", "BG", "", nil)
	if err != nil || got.ID != first.ID {
		t.Fatalf("create after race = %+v, %v; want id %d", got, err, first.ID)
	}
}
