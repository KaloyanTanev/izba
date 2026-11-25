package places

import (
	"context"
	"reflect"
	"testing"

	"github.com/KaloyanTanev/izba/internal/db"
	"github.com/KaloyanTanev/izba/internal/db/q"
	"github.com/KaloyanTanev/izba/internal/geo"
	"github.com/KaloyanTanev/izba/internal/regions"
	"github.com/KaloyanTanev/izba/internal/wineries"
)

var selanovtsi = geo.Point{Lon: 24.0075, Lat: 43.675}

type call struct {
	queries []string
	country string
}

type fakeGeo struct {
	point *geo.Point
	calls []call
}

func (f *fakeGeo) Geocode(_ context.Context, queries []string, country string) (geo.Point, bool) {
	f.calls = append(f.calls, call{queries, country})
	if f.point == nil {
		return geo.Point{}, false
	}
	return *f.point, true
}

func setup(t *testing.T, point *geo.Point) (*Proposer, *fakeGeo) {
	t.Helper()
	d, err := db.Open(":memory:")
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
	g := &fakeGeo{point: point}
	return &Proposer{Q: q.New(d), Regions: idx, Geo: g}, g
}

func regionID(t *testing.T, p *Proposer, country, name string) int64 {
	t.Helper()
	r := p.Regions.ByName(country, name)
	if r == nil {
		t.Fatalf("no region %s/%s", country, name)
	}
	return r.ID
}

func TestNewProducerProposedWithRegionAndPin(t *testing.T) {
	p, g := setup(t, &selanovtsi)
	got := p.Propose(context.Background(), "AHINORA WINES Ltd.", "Selanovtsi, Bulgaria", "", "BG")

	vratsa := regionID(t, p, "BG", "Vratsa")
	want := Proposal{
		NewWineryName:     "AHINORA WINES Ltd.",
		NewWineryAddress:  "Selanovtsi, Bulgaria",
		NewWineryLocation: &selanovtsi,
		PDORegionID:       &vratsa,
		PDORegionSource:   "winery",
		Location:          &selanovtsi,
		LocationSource:    "winery",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v\nwant %+v", got, want)
	}
	wantCalls := []call{{[]string{"Selanovtsi, Bulgaria", "Selanovtsi", "AHINORA WINES Ltd., Bulgaria"}, "BG"}}
	if !reflect.DeepEqual(g.calls, wantCalls) {
		t.Fatalf("calls = %+v", g.calls)
	}
}

func TestExistingWineryReusedWithoutGeocoding(t *testing.T) {
	p, g := setup(t, &selanovtsi)
	w, err := wineries.GetOrCreate(context.Background(), p.Q, "Ahinora Wines", "BG", "", &selanovtsi)
	if err != nil {
		t.Fatal(err)
	}
	got := p.Propose(context.Background(), "AHINORA WINES Ltd.", "Selanovtsi, Bulgaria", "", "BG")

	vratsa := regionID(t, p, "BG", "Vratsa")
	want := Proposal{
		WineryID:        &w.ID,
		PDORegionID:     &vratsa,
		PDORegionSource: "winery",
		Location:        &selanovtsi,
		LocationSource:  "winery",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v\nwant %+v", got, want)
	}
	if len(g.calls) != 0 {
		t.Fatalf("geocoded: %+v", g.calls)
	}
}

func TestExistingWineryWithoutLocation(t *testing.T) {
	p, g := setup(t, &selanovtsi)
	w, _ := wineries.GetOrCreate(context.Background(), p.Q, "Ahinora Wines", "BG", "", nil)
	got := p.Propose(context.Background(), "Ahinora Wines", "Selanovtsi", "", "BG")
	want := Proposal{WineryID: &w.ID}
	if !reflect.DeepEqual(got, want) || len(g.calls) != 0 {
		t.Fatalf("got %+v, calls %+v", got, g.calls)
	}

	// A label PDO still gives a region and a region pin.
	got = p.Propose(context.Background(), "Ahinora Wines", "", "Vratsa", "BG")
	r := p.Regions.ByName("BG", "Vratsa")
	if got.PDORegionSource != "label" || got.LocationSource != "region" || got.Location == nil || *got.Location != r.Point {
		t.Fatalf("got %+v", got)
	}
}

func TestLabelPDOWinsAndPinFallsBackToRegion(t *testing.T) {
	p, _ := setup(t, nil)
	got := p.Propose(context.Background(), "Some Winery", "Nowhere", "Dealu Mare", "RO")

	r := p.Regions.ByName("RO", "Dealu Mare")
	want := Proposal{
		NewWineryName:    "Some Winery",
		NewWineryAddress: "Nowhere",
		PDORegionID:      &r.ID,
		PDORegionSource:  "label",
		Location:         &r.Point,
		LocationSource:   "region",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v\nwant %+v", got, want)
	}
}

func TestNoPointNoPDO(t *testing.T) {
	p, _ := setup(t, nil)
	got := p.Propose(context.Background(), "Ahinora Wines", "", "", "BG")
	want := Proposal{NewWineryName: "Ahinora Wines"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v", got)
	}
}

func TestNothingToPropose(t *testing.T) {
	p, g := setup(t, &selanovtsi)
	if got := p.Propose(context.Background(), "", "Somewhere, BG", "", "BG"); !reflect.DeepEqual(got, Proposal{}) {
		t.Fatalf("got %+v", got)
	}
	if got := p.Propose(context.Background(), "  ", "", "", ""); !reflect.DeepEqual(got, Proposal{}) {
		t.Fatalf("got %+v", got)
	}
	if len(g.calls) != 0 {
		t.Fatalf("geocoded: %+v", g.calls)
	}
}

func TestLowercaseCountryNormalised(t *testing.T) {
	p, g := setup(t, &selanovtsi)
	got := p.Propose(context.Background(), "Ahinora Wines", "", "Vratsa", " bg ")
	if got.PDORegionSource != "label" || got.PDORegionID == nil {
		t.Fatalf("got %+v", got)
	}
	if len(g.calls) != 1 || g.calls[0].country != "BG" {
		t.Fatalf("calls = %+v", g.calls)
	}
}

func TestAddressWithoutCommaSendsNoDuplicateQuery(t *testing.T) {
	p, g := setup(t, &selanovtsi)
	p.Propose(context.Background(), "Ahinora Wines", "Selanovtsi", "", "BG")
	want := []call{{[]string{"Selanovtsi", "Ahinora Wines, Bulgaria"}, "BG"}}
	if !reflect.DeepEqual(g.calls, want) {
		t.Fatalf("calls = %+v", g.calls)
	}
}

func TestPDOWithoutCountry(t *testing.T) {
	p, g := setup(t, &selanovtsi)
	got := p.Propose(context.Background(), "Ahinora Wines", "Selanovtsi", "Vratsa", "")
	want := Proposal{NewWineryName: "Ahinora Wines", NewWineryAddress: "Selanovtsi"}
	if !reflect.DeepEqual(got, want) || len(g.calls) != 0 {
		t.Fatalf("got %+v, calls %+v", got, g.calls)
	}
}
