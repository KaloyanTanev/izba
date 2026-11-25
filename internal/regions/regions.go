// Package regions loads the EU wine PDO regions and finds them by name or point.
package regions

import (
	"context"
	"database/sql"
	_ "embed"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"unicode"

	"golang.org/x/text/cases"
	"golang.org/x/text/unicode/norm"

	"github.com/KaloyanTanev/izba/internal/db/q"
	"github.com/KaloyanTanev/izba/internal/geo"
	"github.com/KaloyanTanev/izba/internal/translit"
)

//go:embed data/eu_pdo_regions.json
var dataJSON []byte

// Region is one PDO region. The bounding box and polygons are kept in memory
// only, for point lookups.
type Region struct {
	ID                                     int64
	Country, Name, NativeName, RegisterURL string
	Area                                   float64
	Point                                  geo.Point

	minLon, minLat, maxLon, maxLat float64
	polygons                       [][][][2]float64 // polygon -> ring -> [lon, lat]
}

// String returns "Name (Native name)", or just the name when the native name
// is empty or the same.
func (r *Region) String() string {
	if r.NativeName == "" || r.NativeName == r.Name {
		return r.Name
	}
	return r.Name + " (" + r.NativeName + ")"
}

// contains reports whether p is inside the region: a bbox check first, then ray casting.
func (r *Region) contains(p geo.Point) bool {
	if p.Lon < r.minLon || p.Lon > r.maxLon || p.Lat < r.minLat || p.Lat > r.maxLat {
		return false
	}
	for _, poly := range r.polygons {
		if inPolygon(poly, p.Lon, p.Lat) {
			return true
		}
	}
	return false
}

func inRing(ring [][2]float64, x, y float64) bool {
	inside := false
	j := len(ring) - 1
	for i := range ring {
		xi, yi := ring[i][0], ring[i][1]
		xj, yj := ring[j][0], ring[j][1]
		if (yi > y) != (yj > y) && x < (xj-xi)*(y-yi)/(yj-yi)+xi {
			inside = !inside
		}
		j = i
	}
	return inside
}

func inPolygon(poly [][][2]float64, x, y float64) bool {
	if len(poly) == 0 || !inRing(poly[0], x, y) {
		return false
	}
	for _, hole := range poly[1:] {
		if inRing(hole, x, y) {
			return false
		}
	}
	return true
}

// Index holds every region in memory.
type Index struct {
	all       []*Region // sorted by area, then id
	byID      map[int64]*Region
	byCountry map[string][]*Region            // area-sorted
	byName    map[string]map[string][]*Region // country -> normalised name -> regions
}

type fileRegion struct {
	PdoIDs      json.RawMessage `json:"pdo_ids"`
	Country     string          `json:"country"`
	Name        string          `json:"name"`
	NativeName  string          `json:"native_name"`
	RegisterURL string          `json:"register_url"`
	Area        float64         `json:"area"`
	BBox        [4]float64      `json:"bbox"`
	Point       [2]float64      `json:"point"`
	Polygons    json.RawMessage `json:"polygons"`
}

func normCountry(s string) string { return strings.ToUpper(strings.TrimSpace(s)) }

// Load upserts the bundled JSON on (country, name) in one transaction and
// builds the in-memory index with the database ids.
func Load(ctx context.Context, d *sql.DB) (*Index, error) {
	var file struct {
		Regions []fileRegion `json:"regions"`
	}
	if err := json.Unmarshal(dataJSON, &file); err != nil {
		return nil, fmt.Errorf("parse regions json: %w", err)
	}

	tx, err := d.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	queries := q.New(tx)

	idx := &Index{
		byID:      map[int64]*Region{},
		byCountry: map[string][]*Region{},
		byName:    map[string]map[string][]*Region{},
	}
	for _, fr := range file.Regions {
		id, err := queries.UpsertRegion(ctx, q.UpsertRegionParams{
			Country:     fr.Country,
			Name:        fr.Name,
			NativeName:  fr.NativeName,
			PdoIds:      string(fr.PdoIDs),
			RegisterUrl: fr.RegisterURL,
			Area:        sql.NullFloat64{Float64: fr.Area, Valid: true},
			MinLon:      sql.NullFloat64{Float64: fr.BBox[0], Valid: true},
			MinLat:      sql.NullFloat64{Float64: fr.BBox[1], Valid: true},
			MaxLon:      sql.NullFloat64{Float64: fr.BBox[2], Valid: true},
			MaxLat:      sql.NullFloat64{Float64: fr.BBox[3], Valid: true},
			PointLon:    sql.NullFloat64{Float64: fr.Point[0], Valid: true},
			PointLat:    sql.NullFloat64{Float64: fr.Point[1], Valid: true},
			Polygons:    string(fr.Polygons),
		})
		if err != nil {
			return nil, fmt.Errorf("upsert region %s/%s: %w", fr.Country, fr.Name, err)
		}
		r := &Region{
			ID: id, Country: fr.Country, Name: fr.Name, NativeName: fr.NativeName,
			RegisterURL: fr.RegisterURL, Area: fr.Area,
			Point:  geo.Point{Lon: fr.Point[0], Lat: fr.Point[1]},
			minLon: fr.BBox[0], minLat: fr.BBox[1], maxLon: fr.BBox[2], maxLat: fr.BBox[3],
		}
		if err := json.Unmarshal(fr.Polygons, &r.polygons); err != nil {
			return nil, fmt.Errorf("parse polygons %s/%s: %w", fr.Country, fr.Name, err)
		}
		idx.all = append(idx.all, r)
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}

	sort.SliceStable(idx.all, func(i, j int) bool {
		if idx.all[i].Area != idx.all[j].Area {
			return idx.all[i].Area < idx.all[j].Area
		}
		return idx.all[i].ID < idx.all[j].ID
	})
	for _, r := range idx.all {
		c := normCountry(r.Country)
		idx.byID[r.ID] = r
		idx.byCountry[c] = append(idx.byCountry[c], r)
		if idx.byName[c] == nil {
			idx.byName[c] = map[string][]*Region{}
		}
		keys := map[string]bool{normalise(r.Name): true, normalise(r.NativeName): true}
		for k := range keys {
			if k != "" {
				idx.byName[c][k] = append(idx.byName[c][k], r)
			}
		}
	}
	return idx, nil
}

// HasCountry reports whether any region exists for the country.
func (i *Index) HasCountry(country string) bool {
	return len(i.byCountry[normCountry(country)]) > 0
}

// ByName returns the single region in country matching text, else nil.
func (i *Index) ByName(country, text string) *Region {
	wanted := normalise(text)
	if wanted == "" {
		return nil
	}
	if m := i.byName[normCountry(country)][wanted]; len(m) == 1 {
		return m[0]
	}
	return nil
}

// ByPoint returns the smallest region containing p, optionally limited to a
// country; nil when none does.
func (i *Index) ByPoint(p geo.Point, country string) *Region {
	candidates := i.all
	if c := normCountry(country); c != "" {
		candidates = i.byCountry[c]
	}
	for _, r := range candidates {
		if r.contains(p) {
			return r
		}
	}
	return nil
}

// ByID returns the region with the database id, else nil.
func (i *Index) ByID(id int64) *Region { return i.byID[id] }

// All returns every region, smallest area first. Callers must not modify it.
func (i *Index) All() []*Region { return i.all }

var stopTokens = map[string]bool{
	"pdo": true, "dop": true, "aop": true, "aoc": true, "doc": true, "docg": true,
	"dok": true, "znp": true, "zgu": true, "pgi": true, "igp": true,
}

// normalise transliterates, strips accents, lower-cases, splits on
// non-alphanumerics and drops designation tokens such as "PDO" or "AOC".
func normalise(text string) string {
	text = norm.NFKD.String(translit.ToLatin(text))
	text = strings.Map(func(r rune) rune {
		if unicode.Is(unicode.Mn, r) {
			return -1
		}
		return r
	}, text)
	tokens := strings.FieldsFunc(cases.Fold().String(text), func(r rune) bool {
		return !(r >= '0' && r <= '9' || r >= 'a' && r <= 'z')
	})
	kept := tokens[:0]
	for _, t := range tokens {
		if !stopTokens[t] {
			kept = append(kept, t)
		}
	}
	return strings.Join(kept, " ")
}
