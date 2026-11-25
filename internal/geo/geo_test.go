package geo

import (
	"math"
	"reflect"
	"testing"
)

func TestPointFeature(t *testing.T) {
	f := Point{Lon: 24.0075, Lat: 43.675}.Feature()
	if f["type"] != "Feature" {
		t.Fatalf("type = %v", f["type"])
	}
	g := f["geometry"].(map[string]any)
	if g["type"] != "Point" {
		t.Fatalf("geometry type = %v", g["type"])
	}
	if !reflect.DeepEqual(g["coordinates"], []float64{24.0075, 43.675}) {
		t.Fatalf("coordinates = %v", g["coordinates"])
	}
}

func TestPointValid(t *testing.T) {
	cases := []struct {
		p    Point
		want bool
	}{
		{Point{24, 43}, true},
		{Point{-180, -90}, true},
		{Point{math.NaN(), 10}, false},
		{Point{10, math.NaN()}, false},
		{Point{10, 95}, false},
		{Point{181, 0}, false},
	}
	for _, c := range cases {
		if got := c.p.Valid(); got != c.want {
			t.Errorf("%+v.Valid() = %v, want %v", c.p, got, c.want)
		}
	}
}

func TestCountry(t *testing.T) {
	md, ok := Country(" md ")
	if !ok || md.Name != "Moldova" || md.Flag != "🇲🇩" {
		t.Fatalf("MD = %+v, %v", md, ok)
	}
	if !md.Centroid.Valid() || md.Centroid.Lon < 26 || md.Centroid.Lon > 31 {
		t.Fatalf("MD centroid = %+v", md.Centroid)
	}
	if bg, _ := Country("BG"); bg.Name != "Bulgaria" {
		t.Fatalf("BG = %+v", bg)
	}
	for _, bad := range []string{"", "ZZ", "BGR"} {
		if _, ok := Country(bad); ok {
			t.Fatalf("Country(%q) found", bad)
		}
	}
}
