// Package geo holds small geographic helpers.
package geo

import "math"

// Point is a WGS84 coordinate.
type Point struct{ Lon, Lat float64 }

// Valid reports whether the point is a real coordinate.
func (p Point) Valid() bool {
	if math.IsNaN(p.Lon) || math.IsNaN(p.Lat) {
		return false
	}
	return p.Lon >= -180 && p.Lon <= 180 && p.Lat >= -90 && p.Lat <= 90
}

// Feature returns a GeoJSON Point Feature.
func (p Point) Feature() map[string]any {
	return map[string]any{
		"type":       "Feature",
		"properties": map[string]any{},
		"geometry": map[string]any{
			"type":        "Point",
			"coordinates": []float64{p.Lon, p.Lat},
		},
	}
}
