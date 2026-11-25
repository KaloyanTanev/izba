package wineries

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"

	"github.com/KaloyanTanev/izba/internal/db/q"
	"github.com/KaloyanTanev/izba/internal/geo"
)

// ErrEmptyName is returned by GetOrCreate for a name that normalises to nothing.
var ErrEmptyName = errors.New("a winery needs a name")

func normCountry(c string) string { return strings.ToUpper(strings.TrimSpace(c)) }

// Find returns the winery whose normalised name and country match, or nil, nil.
func Find(ctx context.Context, qq *q.Queries, name, country string) (*q.Winery, error) {
	normalized := NormalizeProducerName(name)
	if normalized == "" {
		return nil, nil
	}
	w, err := qq.FindWinery(ctx, q.FindWineryParams{Country: normCountry(country), NormalizedName: normalized})
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("find winery: %w", err)
	}
	return &w, nil
}

// GetOrCreate returns the matching winery, creating it when missing. A name
// that normalises to nothing is an error. Losing a create race to a concurrent
// request returns the winner's row.
func GetOrCreate(ctx context.Context, qq *q.Queries, name, country, address string, loc *geo.Point) (q.Winery, error) {
	name = strings.TrimSpace(name)
	normalized := NormalizeProducerName(name)
	if normalized == "" {
		return q.Winery{}, ErrEmptyName
	}
	country = normCountry(country)
	if w, err := Find(ctx, qq, name, country); err != nil || w != nil {
		if err != nil {
			return q.Winery{}, err
		}
		return *w, nil
	}
	return create(ctx, qq, name, normalized, country, address, loc)
}

func create(ctx context.Context, qq *q.Queries, name, normalized, country, address string, loc *geo.Point) (q.Winery, error) {
	p := q.CreateWineryParams{Name: name, NormalizedName: normalized, Address: address, Country: country}
	if loc != nil && loc.Valid() {
		p.LocationLon = sql.NullFloat64{Float64: loc.Lon, Valid: true}
		p.LocationLat = sql.NullFloat64{Float64: loc.Lat, Valid: true}
	}
	w, err := qq.CreateWinery(ctx, p)
	if err == nil {
		return w, nil
	}
	var se *sqlite.Error
	if errors.As(err, &se) && se.Code() == sqlite3.SQLITE_CONSTRAINT_UNIQUE {
		existing, ferr := Find(ctx, qq, name, country)
		if ferr != nil {
			return q.Winery{}, ferr
		}
		if existing != nil {
			return *existing, nil
		}
	}
	return q.Winery{}, fmt.Errorf("create winery: %w", err)
}
