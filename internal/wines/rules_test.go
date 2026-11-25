package wines

import (
	"context"
	"testing"
	"time"

	"github.com/KaloyanTanev/izba/internal/db"
	"github.com/KaloyanTanev/izba/internal/geo"
	"github.com/KaloyanTanev/izba/internal/regions"
)

func loadIndex(t *testing.T) *regions.Index {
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
	return idx
}

func mustDate(t *testing.T, s string) time.Time {
	t.Helper()
	d, err := time.Parse(time.DateOnly, s)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func TestApplyPlace(t *testing.T) {
	idx := loadIndex(t)
	find := func(country, name string) *regions.Region {
		for _, r := range idx.All() {
			if r.Country == country && r.Name == name {
				return r
			}
		}
		t.Fatalf("no region %s/%s", country, name)
		return nil
	}
	vratsa, plain := find("BG", "Vratsa"), find("BG", "Lovech")
	inVratsa := &geo.Point{Lon: 24.0075, Lat: 43.675}
	if found := idx.ByPoint(*inVratsa, "BG"); found == nil || found.ID != vratsa.ID {
		t.Fatalf("fixture point is not in Vratsa: %v", found)
	}
	outside := &geo.Point{Lon: 0, Lat: 0}
	picked := &geo.Point{Lon: 25, Lat: 42}

	type want struct {
		region       *regions.Region
		regionSource string
		loc          *geo.Point
		locSource    string
	}
	cases := []struct {
		name    string
		in      Input
		country string
		winery  *geo.Point
		saved   *savedPlace
		want    want
	}{
		{
			name: "winery point derives region and pin", country: "BG", winery: inVratsa,
			want: want{vratsa, "winery", inVratsa, "winery"},
		},
		{
			name: "winery outside any region keeps region empty but pins at the winery", country: "BG", winery: outside,
			want: want{nil, "", outside, "winery"},
		},
		{
			name: "label region is kept when the winery matches another", country: "BG", winery: inVratsa,
			in:   Input{PDORegionID: &plain.ID, PDORegionSource: "label"},
			want: want{plain, "label", inVratsa, "winery"},
		},
		{
			name: "label source with no region is filled from the winery", country: "BG", winery: inVratsa,
			in:   Input{PDORegionSource: "label"},
			want: want{vratsa, "winery", inVratsa, "winery"},
		},
		{
			name: "no source and a matching winery re-derives the posted region", country: "BG", winery: inVratsa,
			in:   Input{PDORegionID: &plain.ID},
			want: want{vratsa, "winery", inVratsa, "winery"},
		},
		{
			name: "posted ai pin source is invalid on create", country: "BG",
			in:   Input{Location: picked, LocationSource: "ai"},
			want: want{nil, "", picked, ""},
		},
		{
			name: "saved ai pin source is kept on update", country: "BG",
			in:    Input{Location: picked, LocationSource: "ai"},
			saved: &savedPlace{LocationSource: "ai"},
			want:  want{nil, "", picked, "ai"},
		},
		{
			name: "winery source region is re-derived", country: "BG", winery: inVratsa,
			in:   Input{PDORegionID: &plain.ID, PDORegionSource: "winery"},
			want: want{vratsa, "winery", inVratsa, "winery"},
		},
		{
			name: "no source and an unmatched winery keeps the posted region unmarked", country: "BG", winery: outside,
			in:   Input{PDORegionID: &plain.ID},
			want: want{plain, "", outside, "winery"},
		},
		{
			name: "manual region survives a matching winery", country: "BG", winery: inVratsa,
			in:   Input{PDORegionID: &plain.ID, PDORegionSource: "manual"},
			want: want{plain, "manual", inVratsa, "winery"},
		},
		{
			name: "changed region is manual", country: "BG", winery: inVratsa,
			in:   Input{PDORegionID: &plain.ID, PDORegionChanged: true},
			want: want{plain, "manual", inVratsa, "winery"},
		},
		{
			name: "hand-cleared region stays nil with manual", country: "BG", winery: inVratsa,
			in:   Input{PDORegionChanged: true},
			want: want{nil, "manual", inVratsa, "winery"},
		},
		{
			name: "invalid source is empty, falls back to the saved one", country: "BG", winery: nil,
			in:    Input{PDORegionID: &plain.ID, PDORegionSource: "nonsense"},
			saved: &savedPlace{PDORegionID: &plain.ID, RegionSource: "manual"},
			want:  want{plain, "manual", ptrPoint(plain.Point), "region"},
		},
		{
			name: "saved source is ignored when the region differs", country: "BG", winery: nil,
			in:    Input{PDORegionID: &plain.ID},
			saved: &savedPlace{PDORegionID: &vratsa.ID, RegionSource: "manual"},
			want:  want{plain, "", ptrPoint(plain.Point), "region"},
		},
		{
			name: "invalid source with nothing saved is empty", country: "BG",
			in:   Input{PDORegionSource: "nonsense"},
			want: want{nil, "", nil, ""},
		},
		{
			name: "region point pins when there is no winery", country: "BG",
			in:   Input{PDORegionID: &vratsa.ID, PDORegionSource: "label"},
			want: want{vratsa, "label", ptrPoint(vratsa.Point), "region"},
		},
		{
			name: "posted pin and source are kept with no winery and no region", country: "BG",
			in:    Input{Location: picked, LocationSource: "ai"},
			saved: &savedPlace{LocationSource: "ai"},
			want:  want{nil, "", picked, "ai"},
		},
		{
			name: "location changed is manual", country: "BG", winery: inVratsa,
			in:   Input{Location: picked, LocationChanged: true},
			want: want{vratsa, "winery", picked, "manual"},
		},
		{
			name: "manual pin is kept against the winery", country: "BG", winery: inVratsa,
			in:   Input{Location: picked, LocationSource: "manual"},
			want: want{vratsa, "winery", picked, "manual"},
		},
		{
			name: "invalid pin source falls back to the saved manual one", country: "BG", winery: inVratsa,
			in:    Input{Location: picked, LocationSource: "???"},
			saved: &savedPlace{LocationSource: "manual"},
			want:  want{vratsa, "winery", picked, "manual"},
		},
		{
			name: "hand-cleared pin stays empty with manual", country: "BG", winery: inVratsa,
			in:   Input{LocationChanged: true},
			want: want{vratsa, "winery", nil, "manual"},
		},
		{
			name: "an invalid posted point is dropped", country: "BG",
			in:   Input{Location: &geo.Point{Lon: 500, Lat: 0}, LocationSource: "ai"},
			want: want{nil, "", nil, ""},
		},
		{
			name: "unknown region id counts as none", country: "BG",
			in:   Input{PDORegionID: new(int64)},
			want: want{nil, "", nil, ""},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := applyPlace(idx, c.in, c.country, c.winery, c.saved)
			var gotRegion *regions.Region
			if got.PDORegionID != nil {
				gotRegion = idx.ByID(*got.PDORegionID)
			}
			if gotRegion != c.want.region {
				t.Errorf("region = %v, want %v", gotRegion, c.want.region)
			}
			if got.RegionSource != c.want.regionSource {
				t.Errorf("region source = %q, want %q", got.RegionSource, c.want.regionSource)
			}
			if (got.Location == nil) != (c.want.loc == nil) || (got.Location != nil && *got.Location != *c.want.loc) {
				t.Errorf("location = %v, want %v", got.Location, c.want.loc)
			}
			if got.LocationSource != c.want.locSource {
				t.Errorf("pin source = %q, want %q", got.LocationSource, c.want.locSource)
			}
		})
	}

	if !applyPlace(idx, Input{}, "BG", nil, nil).ClearFreeText || applyPlace(idx, Input{}, "US", nil, nil).ClearFreeText {
		t.Error("ClearFreeText should follow Regions.HasCountry")
	}
}

func ptrPoint(p geo.Point) *geo.Point { return &p }
