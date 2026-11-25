package wines

import (
	"slices"
	"strings"

	"github.com/KaloyanTanev/izba/internal/geo"
	"github.com/KaloyanTanev/izba/internal/regions"
)

// Where a PDO region or a map pin came from.
const (
	SourceLabel  = "label"
	SourceWinery = "winery"
	SourceRegion = "region"
	SourceManual = "manual"
	SourceAI     = "ai"
)

var (
	regionSources = []string{SourceLabel, SourceWinery, SourceManual}
	pinSources    = []string{SourceAI, SourceWinery, SourceRegion, SourceManual}
)

// savedPlace is the place state already stored for the wine being updated.
// A nil *savedPlace means the wine is new.
type savedPlace struct {
	PDORegionID    *int64
	RegionSource   string
	LocationSource string
}

// place is the outcome of applyPlace.
type place struct {
	PDORegionID    *int64
	RegionSource   string // "" means NULL
	ClearFreeText  bool   // the free-text region must be dropped
	Location       *geo.Point
	LocationSource string // "" means NULL
}

// applyPlace decides a wine's PDO region, free-text region and map pin, and
// the source of each, so a rescan never overwrites a value set by hand.
// wineryPoint is the winery's location, nil when there is none.
func applyPlace(idx *regions.Index, in Input, country string, wineryPoint *geo.Point, saved *savedPlace) place {
	var out place

	// An unknown region id counts as no region.
	var region *regions.Region
	if in.PDORegionID != nil {
		region = idx.ByID(*in.PDORegionID)
	}
	var savedRegionSource, savedPinSource string
	if saved != nil {
		savedPinSource = saved.LocationSource
		if sameID(saved.PDORegionID, region) {
			savedRegionSource = saved.RegionSource
		}
	}

	var regionSource string
	if in.PDORegionChanged {
		regionSource = SourceManual
	} else {
		regionSource = validSource(in.PDORegionSource, regionSources, savedRegionSource)
	}
	// Derive the region from the winery point unless set by hand. A label
	// region is only replaced when it is empty.
	if regionSource != SourceManual && wineryPoint != nil && (regionSource != SourceLabel || region == nil) {
		if found := idx.ByPoint(*wineryPoint, country); found != nil {
			region, regionSource = found, SourceWinery
		}
	}
	if region != nil {
		out.PDORegionID = &region.ID
	}
	// A hand-cleared region keeps the "manual" mark; otherwise no region, no source.
	if region != nil || regionSource == SourceManual {
		out.RegionSource = regionSource
	}
	out.ClearFreeText = idx.HasCountry(country)

	allowedPins := pinSources
	if saved == nil { // only older rows carry "ai"
		allowedPins = []string{SourceWinery, SourceRegion, SourceManual}
	}
	pinSource := validSource(in.LocationSource, allowedPins, savedPinSource)
	if in.Location != nil && in.Location.Valid() {
		loc := *in.Location
		out.Location = &loc
	}
	switch {
	case in.LocationChanged:
		pinSource = SourceManual
	case pinSource == SourceManual:
	case wineryPoint != nil:
		loc := *wineryPoint
		out.Location, pinSource = &loc, SourceWinery
	case region != nil:
		loc := region.Point
		out.Location, pinSource = &loc, SourceRegion
	}
	if out.Location != nil || pinSource == SourceManual {
		out.LocationSource = pinSource
	}
	return out
}

func sameID(saved *int64, r *regions.Region) bool {
	if saved == nil || r == nil {
		return saved == nil && r == nil
	}
	return *saved == r.ID
}

// validSource returns posted when it is one of allowed, else fallback.
func validSource(posted string, allowed []string, fallback string) string {
	posted = strings.TrimSpace(posted)
	if slices.Contains(allowed, posted) {
		return posted
	}
	return fallback
}
