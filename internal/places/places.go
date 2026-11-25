// Package places turns a scanned label's producer, address and PDO into a
// winery, a PDO region and a map pin.
package places

import (
	"context"
	"log/slog"
	"strings"

	"github.com/KaloyanTanev/izba/internal/db/q"
	"github.com/KaloyanTanev/izba/internal/geo"
	"github.com/KaloyanTanev/izba/internal/regions"
	"github.com/KaloyanTanev/izba/internal/wineries"
)

// Geocoder resolves address queries to a point; the geocode package implements it.
type Geocoder interface {
	Geocode(ctx context.Context, queries []string, country string) (geo.Point, bool)
}

// Proposal is the place data suggested for a scanned wine.
type Proposal struct {
	WineryID          *int64
	NewWineryName     string
	NewWineryAddress  string
	NewWineryLocation *geo.Point
	PDORegionID       *int64
	PDORegionSource   string // "label" or "winery"
	Location          *geo.Point
	LocationSource    string // "winery" or "region"
}

// Proposer builds Proposals.
type Proposer struct {
	Q       *q.Queries
	Regions *regions.Index
	Geo     Geocoder
}

// Propose resolves the producer to an existing or new winery, the PDO to a
// region (label text first, else the winery's point) and picks a pin: the
// winery point, else the region point.
func (p *Proposer) Propose(ctx context.Context, producer, producerAddress, pdo, country string) Proposal {
	producer = strings.TrimSpace(producer)
	address := strings.TrimSpace(producerAddress)
	pdo = strings.TrimSpace(pdo)
	country = strings.ToUpper(strings.TrimSpace(country))

	var out Proposal
	var point *geo.Point

	var winery *q.Winery
	if producer != "" && country != "" {
		w, err := wineries.Find(ctx, p.Q, producer, country)
		if err != nil {
			slog.Warn("winery lookup failed", "err", err)
		}
		winery = w
	}
	switch {
	case winery != nil:
		out.WineryID = &winery.ID
		if winery.LocationLon.Valid && winery.LocationLat.Valid {
			pt := geo.Point{Lon: winery.LocationLon.Float64, Lat: winery.LocationLat.Float64}
			if pt.Valid() {
				point = &pt
			}
		}
	case producer != "":
		out.NewWineryName = producer
		out.NewWineryAddress = address
		if country != "" {
			if pt, ok := p.Geo.Geocode(ctx, geocodeQueries(producer, address, country), country); ok {
				point = &pt
				out.NewWineryLocation = &pt
			}
		}
	}

	var region *regions.Region
	if pdo != "" {
		region = p.Regions.ByName(country, pdo)
	}
	if region != nil {
		out.PDORegionSource = "label"
	} else if point != nil {
		if region = p.Regions.ByPoint(*point, country); region != nil {
			out.PDORegionSource = "winery"
		}
	}
	if region != nil {
		out.PDORegionID = &region.ID
	}

	switch {
	case point != nil:
		out.Location = point
		out.LocationSource = "winery"
	case region != nil:
		pt := region.Point
		out.Location = &pt
		out.LocationSource = "region"
	}
	return out
}

// geocodeQueries returns the address, its town (text before the first comma)
// and "<producer>, <country name>", leaving out empties and repeats.
func geocodeQueries(producer, address, country string) []string {
	name := country
	if info, ok := geo.Country(country); ok {
		name = info.Name
	}
	town, _, _ := strings.Cut(address, ",")
	var out []string
	seen := map[string]bool{}
	for _, s := range []string{address, strings.TrimSpace(town), producer + ", " + name} {
		if s != "" && !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}
