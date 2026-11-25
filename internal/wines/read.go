package wines

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/KaloyanTanev/izba/internal/db/q"
	"github.com/KaloyanTanev/izba/internal/geo"
	"github.com/KaloyanTanev/izba/internal/regions"
)

// Winery is the winery a wine belongs to.
type Winery struct {
	ID                     int64
	Name, Address, Country string
	Location               *geo.Point
}

// Photo holds the URL paths of one photo.
type Photo struct{ URL, ThumbURL string }

// Bottle is one bottle of the wine in a rack slot.
type Bottle struct {
	ID, RackID int64
	RackName   string
	Row, Col   int
}

// Wine is the read model: every column, with lookups resolved to names.
type Wine struct {
	ID                                            int64
	Name, WineType, Subtype, Category, Country    string
	SizeID                                        int64
	SizeLiters                                    float64
	Year                                          *int
	ABV                                           *float64
	Colour                                        string
	Body, Acidity, Tannin                         *int
	ServingTempMin, ServingTempMax, DecantMinutes *int
	BarrelMonths, BottleMonths                    *int
	BarrelSource, BottleSource                    string
	DrinkFrom, DrinkUntil                         *int
	DrinkBy                                       *time.Time
	TastingNotes, Comment                         string
	PriceCents                                    *int64
	Rating                                        *int
	Grapes, Attributes, FoodPairings, Sources     []string
	Vineyards                                     []string
	Region, Appellation                           string
	PairingsGreat, PairingsGood                   []string
	Winery                                        *Winery
	PDORegion                                     *regions.Region
	PDORegionSource                               string
	Location                                      *geo.Point
	LocationSource                                string
	Photos                                        map[string]Photo // by kind
	Bottles                                       []Bottle
	// Pin is where the wine is drawn on the map: its location, else its PDO
	// region's point, else its country's centroid, else nil.
	Pin                  *geo.Point
	CreatedAt, UpdatedAt string
}

// Get returns one wine, or ErrNotFound.
func (s *Service) Get(ctx context.Context, id int64) (Wine, error) {
	list, err := s.load(ctx, id)
	if err != nil {
		return Wine{}, err
	}
	if len(list) == 0 {
		return Wine{}, ErrNotFound
	}
	return list[0], nil
}

// List returns every wine ordered by name then year.
func (s *Service) List(ctx context.Context) ([]Wine, error) {
	return s.load(ctx, nil)
}

// load reads one wine (id is an int64) or all of them (id is nil).
func (s *Service) load(ctx context.Context, id any) ([]Wine, error) {
	rows, err := s.Q.ListWines(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("list wines: %w", err)
	}
	if len(rows) == 0 {
		return nil, nil
	}
	wineryList, err := s.Q.ListWineries(ctx)
	if err != nil {
		return nil, err
	}
	wineryByID := map[int64]*Winery{}
	for _, w := range wineryList {
		wineryByID[w.ID] = &Winery{ID: w.ID, Name: w.Name, Address: w.Address, Country: w.Country, Location: wineryLocation(w)}
	}
	photoRows, err := s.Q.ListPhotos(ctx, id)
	if err != nil {
		return nil, err
	}
	pairRows, err := s.Q.ListWinePairings(ctx, id)
	if err != nil {
		return nil, err
	}
	bottleRows, err := s.Q.ListWineBottles(ctx, id)
	if err != nil {
		return nil, err
	}
	names := make([]map[int64][]string, len(relations))
	for i, r := range relations {
		if names[i], err = relationNames(ctx, s.DB, r, id); err != nil {
			return nil, fmt.Errorf("load %s: %w", r.lookup, err)
		}
	}

	out := make([]Wine, len(rows))
	idx := map[int64]int{}
	for i, r := range rows {
		out[i] = s.wine(r, wineryByID)
		idx[r.ID] = i
		out[i].Grapes = names[0][r.ID]
		out[i].Attributes = names[1][r.ID]
		out[i].FoodPairings = names[2][r.ID]
		out[i].Sources = names[3][r.ID]
		out[i].Vineyards = names[4][r.ID]
	}
	for _, p := range photoRows {
		i, ok := idx[p.WineID]
		if !ok {
			continue
		}
		w := &out[i]
		if w.Photos == nil {
			w.Photos = map[string]Photo{}
		}
		w.Photos[p.Kind] = Photo{URL: "/" + p.Path, ThumbURL: thumbURL(p.ThumbPath)}
	}
	for _, p := range pairRows {
		i, ok := idx[p.WineID]
		if !ok {
			continue
		}
		w := &out[i]
		if p.Strength == "great" {
			w.PairingsGreat = append(w.PairingsGreat, p.Category)
		} else {
			w.PairingsGood = append(w.PairingsGood, p.Category)
		}
	}
	for _, b := range bottleRows {
		i, ok := idx[b.WineID]
		if !ok {
			continue
		}
		w := &out[i]
		w.Bottles = append(w.Bottles, Bottle{ID: b.ID, RackID: b.RackID, RackName: b.RackName, Row: int(b.Row), Col: int(b.Col)})
	}
	for i := range out {
		out[i].Pin = pin(out[i])
	}
	return out, nil
}

func thumbURL(p string) string {
	if p == "" {
		return ""
	}
	return "/" + p
}

func (s *Service) wine(r q.ListWinesRow, wineryByID map[int64]*Winery) Wine {
	w := Wine{
		ID: r.ID, Name: r.Name, WineType: r.WineType, Subtype: r.Subtype, Category: r.Category, Country: r.Country,
		SizeID: r.SizeID, SizeLiters: r.SizeLiters,
		Year: intPtr(r.Year), Colour: r.Colour.String,
		Body: intPtr(r.Body), Acidity: intPtr(r.Acidity), Tannin: intPtr(r.Tannin),
		ServingTempMin: intPtr(r.ServingTempMin), ServingTempMax: intPtr(r.ServingTempMax),
		DecantMinutes: intPtr(r.DecantMinutes),
		BarrelMonths:  intPtr(r.BarrelMonths), BarrelSource: r.BarrelSource.String,
		BottleMonths: intPtr(r.BottleMonths), BottleSource: r.BottleSource.String,
		DrinkFrom: intPtr(r.DrinkFrom), DrinkUntil: intPtr(r.DrinkUntil),
		TastingNotes: r.TastingNotes, Comment: r.Comment, Rating: intPtr(r.Rating),
		Region: r.RegionName, Appellation: r.AppellationName,
		PDORegionSource: r.PdoRegionSource.String, LocationSource: r.LocationSource.String,
		CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
	}
	if r.Abv.Valid {
		v := r.Abv.Float64
		w.ABV = &v
	}
	if r.PriceCents.Valid {
		v := r.PriceCents.Int64
		w.PriceCents = &v
	}
	if r.DrinkBy.Valid {
		if t, err := time.Parse(time.DateOnly, r.DrinkBy.String); err == nil {
			w.DrinkBy = &t
		}
	}
	if r.WineryID.Valid {
		w.Winery = wineryByID[r.WineryID.Int64]
	}
	if r.PdoRegionID.Valid {
		w.PDORegion = s.Regions.ByID(r.PdoRegionID.Int64)
	}
	if r.LocationLon.Valid && r.LocationLat.Valid {
		p := geo.Point{Lon: r.LocationLon.Float64, Lat: r.LocationLat.Float64}
		if p.Valid() {
			w.Location = &p
		}
	}
	return w
}

func intPtr(n sql.NullInt64) *int {
	if !n.Valid {
		return nil
	}
	v := int(n.Int64)
	return &v
}

// pin resolves the map position: location, region point, country centroid.
func pin(w Wine) *geo.Point {
	if w.Location != nil {
		p := *w.Location
		return &p
	}
	if w.PDORegion != nil && w.PDORegion.Point.Valid() {
		p := w.PDORegion.Point
		return &p
	}
	if c, ok := geo.Country(w.Country); ok {
		p := c.Centroid
		return &p
	}
	return nil
}

// Counts returns how many wines exist, finished ones included, and how many of
// them are available: with at least one bottle in a rack.
func (s *Service) Counts(ctx context.Context) (wines, available int, err error) {
	err = s.DB.QueryRowContext(ctx,
		`SELECT (SELECT COUNT(*) FROM wine), (SELECT COUNT(DISTINCT wine_id) FROM bottle)`).Scan(&wines, &available)
	return wines, available, err
}
