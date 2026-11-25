// Package geocode turns a winery address into a point using Nominatim.
//
// Public-instance policy: at most one request per second per process, an
// identifying User-Agent from config, results cached for 30 days, and every
// failure collapses to "no result" so a scan never fails.
package geocode

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/KaloyanTanev/izba/internal/db/q"
	"github.com/KaloyanTanev/izba/internal/geo"
)

const (
	minPlaceRank   = 16 // village/hamlet or finer; rejects country/region results
	requestTimeout = 10 * time.Second
	minInterval    = time.Second
	cacheTTL       = 30 * 24 * time.Hour
	maxBody        = 1 << 20
)

// Geocoder is a rate-limited, cached Nominatim client.
type Geocoder struct {
	q         *q.Queries
	baseURL   string
	userAgent string
	hc        *http.Client

	now   func() time.Time
	sleep func(time.Duration)

	mu   sync.Mutex // serialises requests and guards last
	last time.Time
}

// New returns a Geocoder. An empty baseURL disables geocoding. A nil hc gets a
// client with a 10 s timeout.
func New(queries *q.Queries, baseURL, userAgent string, hc *http.Client) *Geocoder {
	if hc == nil {
		hc = &http.Client{Timeout: requestTimeout}
	}
	return &Geocoder{
		q:         queries,
		baseURL:   strings.TrimRight(baseURL, "/"),
		userAgent: userAgent,
		hc:        hc,
		now:       time.Now,
		sleep:     time.Sleep,
	}
}

type lookup int

const (
	lookupHit lookup = iota
	lookupMiss
	lookupError
)

// Geocode returns the point of the first query that resolves. Empty and
// duplicate queries are skipped.
func (g *Geocoder) Geocode(ctx context.Context, queries []string, country string) (geo.Point, bool) {
	if g.baseURL == "" {
		return geo.Point{}, false
	}
	country = strings.ToLower(strings.TrimSpace(country))
	seen := map[string]bool{}
	for _, raw := range queries {
		query := strings.TrimSpace(raw)
		if query == "" || seen[query] {
			continue
		}
		seen[query] = true

		if p, miss, found := g.cacheGet(ctx, query, country); found {
			if miss {
				continue
			}
			return p, true
		}
		p, status := g.lookup(ctx, query, country)
		if status == lookupError {
			continue
		}
		g.cachePut(ctx, query, country, p, status == lookupMiss)
		if status == lookupHit {
			return p, true
		}
	}
	return geo.Point{}, false
}

func (g *Geocoder) cacheGet(ctx context.Context, query, country string) (p geo.Point, miss, found bool) {
	if g.q == nil {
		return geo.Point{}, false, false
	}
	row, err := g.q.GetGeocodeCache(ctx, q.GetGeocodeCacheParams{Query: query, Country: country})
	if errors.Is(err, sql.ErrNoRows) {
		return geo.Point{}, false, false
	}
	if err != nil {
		slog.Warn("geocoder cache read failed", "err", err)
		return geo.Point{}, false, false
	}
	exp, err := time.Parse(time.RFC3339, row.ExpiresAt)
	if err != nil || !g.now().Before(exp) {
		return geo.Point{}, false, false
	}
	if row.Miss != 0 {
		return geo.Point{}, true, true
	}
	p = geo.Point{Lon: row.Lon.Float64, Lat: row.Lat.Float64}
	if !row.Lon.Valid || !row.Lat.Valid || !p.Valid() {
		return geo.Point{}, false, false
	}
	return p, false, true
}

func (g *Geocoder) cachePut(ctx context.Context, query, country string, p geo.Point, miss bool) {
	if g.q == nil {
		return
	}
	params := q.UpsertGeocodeCacheParams{
		Query:     query,
		Country:   country,
		ExpiresAt: g.now().UTC().Add(cacheTTL).Format(time.RFC3339),
	}
	if miss {
		params.Miss = 1
	} else {
		params.Lon = sql.NullFloat64{Float64: p.Lon, Valid: true}
		params.Lat = sql.NullFloat64{Float64: p.Lat, Valid: true}
	}
	if err := g.q.UpsertGeocodeCache(ctx, params); err != nil {
		slog.Warn("geocoder cache write failed", "err", err)
	}
}

// number decodes a JSON number or a numeric string.
type number float64

func (n *number) UnmarshalJSON(b []byte) error {
	f, err := strconv.ParseFloat(strings.Trim(string(b), `"`), 64)
	if err != nil {
		return err
	}
	*n = number(f)
	return nil
}

type result struct {
	PlaceRank *number `json:"place_rank"`
	Lon       *number `json:"lon"`
	Lat       *number `json:"lat"`
}

func (g *Geocoder) lookup(ctx context.Context, query, country string) (geo.Point, lookup) {
	g.throttle()

	params := url.Values{}
	params.Set("q", query)
	params.Set("format", "jsonv2")
	params.Set("limit", "1")
	params.Set("countrycodes", country)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, g.baseURL+"/search?"+params.Encode(), nil)
	if err != nil {
		slog.Warn("geocoder request failed", "err", err)
		return geo.Point{}, lookupError
	}
	req.Header.Set("User-Agent", g.userAgent)

	resp, err := g.hc.Do(req)
	if err != nil {
		slog.Warn("geocoder request failed", "query", query, "err", err)
		return geo.Point{}, lookupError
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		slog.Warn("geocoder returned bad status", "query", query, "status", resp.StatusCode)
		return geo.Point{}, lookupError
	}
	var results []json.RawMessage
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxBody)).Decode(&results); err != nil {
		slog.Warn("geocoder response unreadable", "query", query, "err", err)
		return geo.Point{}, lookupError
	}
	if len(results) == 0 {
		return geo.Point{}, lookupMiss
	}
	var top result
	if err := json.Unmarshal(results[0], &top); err != nil {
		slog.Warn("geocoder result malformed", "query", query, "err", err)
		return geo.Point{}, lookupError
	}
	if top.PlaceRank == nil || top.Lon == nil || top.Lat == nil {
		return geo.Point{}, lookupMiss
	}
	p := geo.Point{Lon: float64(*top.Lon), Lat: float64(*top.Lat)}
	if *top.PlaceRank < minPlaceRank || !p.Valid() {
		return geo.Point{}, lookupMiss
	}
	return p, lookupHit
}

// throttle blocks until at least minInterval has passed since the previous
// request, then stamps the current time. Holding the mutex while sleeping
// queues concurrent callers in order.
func (g *Geocoder) throttle() {
	g.mu.Lock()
	defer g.mu.Unlock()
	if !g.last.IsZero() {
		if wait := minInterval - g.now().Sub(g.last); wait > 0 {
			g.sleep(wait)
		}
	}
	g.last = g.now()
}
