package web

import (
	"net/url"
	"strconv"

	"github.com/KaloyanTanev/izba/internal/geo"
	"github.com/KaloyanTanev/izba/internal/scan"
	"github.com/KaloyanTanev/izba/internal/vocab"
	"github.com/KaloyanTanev/izba/internal/web/views"
	"github.com/KaloyanTanev/izba/internal/wines"
)

const defaultSize = "0.75"

func emptyValues() (map[string]string, map[string][]string) {
	return map[string]string{"size": defaultSize}, map[string][]string{}
}

func intStr(p *int) string {
	if p == nil {
		return ""
	}
	return strconv.Itoa(*p)
}

func floatStr(p *float64) string {
	if p == nil {
		return ""
	}
	return formatFloat(*p)
}

func idStr(id int64) string { return strconv.FormatInt(id, 10) }

// pairingValues sets pairing_<category> to great or good.
func pairingValues(v map[string]string, great, good []string) {
	for _, c := range good {
		v["pairing_"+c] = "good"
	}
	for _, c := range great {
		v["pairing_"+c] = "great"
	}
}

// typeValues set the form's colour and style chips from a wine type and its
// colour field; a type that fixes its colour wins over the field.
func typeValues(v map[string]string, wineType, colour string) {
	v["style"] = vocab.StyleOf(wineType)
	v["colour"] = ""
	if c := vocab.ResolvedColour(wineType, colour); c != nil {
		v["colour"] = *c
	}
}

// wineValues are the form values of a saved wine. orig_* hold the place values
// the form was rendered with.
func wineValues(w wines.Wine) (map[string]string, map[string][]string) {
	v := map[string]string{
		"name": w.Name, "wine_type": w.WineType, "subtype": w.Subtype, "category": w.Category, "country": w.Country,
		"size": formatFloat(w.SizeLiters), "year": intStr(w.Year), "abv": floatStr(w.ABV),
		"body": intStr(w.Body), "acidity": intStr(w.Acidity), "tannin": intStr(w.Tannin),
		"barrel_months": intStr(w.BarrelMonths), "barrel_source": w.BarrelSource,
		"bottle_months": intStr(w.BottleMonths), "bottle_source": w.BottleSource,
		"serving_temp_min": intStr(w.ServingTempMin), "serving_temp_max": intStr(w.ServingTempMax),
		"decant_minutes": intStr(w.DecantMinutes), "drink_from": intStr(w.DrinkFrom), "drink_until": intStr(w.DrinkUntil),
		"rating": intStr(w.Rating), "tasting_notes": w.TastingNotes, "comment": w.Comment,
		"region": w.Region, "appellation": w.Appellation,
		"pdo_region_source": w.PDORegionSource, "location_source": w.LocationSource,
	}
	typeValues(v, w.WineType, w.Colour)
	if w.PriceCents != nil {
		v["price"] = strconv.FormatFloat(float64(*w.PriceCents)/100, 'f', 2, 64)
	}
	if w.DrinkBy != nil {
		v["drink_by"] = w.DrinkBy.Format("2006-01-02")
	}
	if w.Winery != nil {
		v["winery"] = idStr(w.Winery.ID)
	}
	if w.PDORegion != nil {
		v["pdo_region"] = idStr(w.PDORegion.ID)
	}
	v["orig_pdo_region"] = v["pdo_region"]
	v["location"] = formatPoint(w.Location)
	v["orig_location"] = v["location"]
	pairingValues(v, w.PairingsGreat, w.PairingsGood)
	l := map[string][]string{
		"grapes": w.Grapes, "attributes": w.Attributes, "food_pairings": w.FoodPairings,
		"sources": w.Sources, "vineyards": w.Vineyards,
	}
	return v, l
}

// scanValues are the form values proposed by a scan. The orig_* values are the
// proposed place, so an untouched form saves with the scan's sources.
func scanValues(res *scan.Result) (map[string]string, map[string][]string, views.NewWineryView) {
	f, pr := res.Fields, res.Proposal
	v := map[string]string{
		"name": f.Name, "wine_type": f.WineType, "subtype": f.Subtype, "category": f.Category, "country": f.Country,
		"size": defaultSize, "year": intStr(f.Year), "abv": floatStr(f.ABV),
		"body": intStr(f.Body), "acidity": intStr(f.Acidity), "tannin": intStr(f.Tannin),
		"barrel_months": intStr(f.BarrelMonths), "barrel_source": f.BarrelSource,
		"bottle_months": intStr(f.BottleMonths), "bottle_source": f.BottleSource,
		"serving_temp_min": intStr(f.ServingTempMin), "serving_temp_max": intStr(f.ServingTempMax),
		"decant_minutes": intStr(f.DecantMinutes), "drink_from": intStr(f.DrinkFrom), "drink_until": intStr(f.DrinkUntil),
		"tasting_notes": f.TastingNotes, "region": f.Region, "appellation": f.Appellation,
		"pdo_region_source": pr.PDORegionSource, "location_source": pr.LocationSource,
	}
	typeValues(v, f.WineType, f.Colour)
	if f.SizeLiters != nil {
		v["size"] = formatFloat(*f.SizeLiters)
	}
	if pr.WineryID != nil {
		v["winery"] = idStr(*pr.WineryID)
	}
	if pr.PDORegionID != nil {
		v["pdo_region"] = idStr(*pr.PDORegionID)
	}
	v["orig_pdo_region"] = v["pdo_region"]
	v["location"] = formatPoint(pr.Location)
	v["orig_location"] = v["location"]
	v["new_winery_location"] = formatPoint(pr.NewWineryLocation)
	pairingValues(v, f.PairingsGreat, f.PairingsGood)
	l := map[string][]string{"grapes": f.Grapes, "vineyards": f.Vineyards}

	var nw views.NewWineryView
	if pr.NewWineryName != "" {
		nw = views.NewWineryView{Name: pr.NewWineryName, Address: pr.NewWineryAddress, Show: true, Checked: true}
		if c, ok := geo.Country(f.Country); ok {
			nw.Country = c.Name
		}
	}
	return v, l, nw
}

func winePhotoURLs(w wines.Wine) map[string]string {
	out := map[string]string{}
	for kind, p := range w.Photos {
		out[kind] = p.ThumbURL
		if out[kind] == "" {
			out[kind] = p.URL
		}
	}
	return out
}

// scanPhotoURLs are the preview URLs of a scan's photos, minus cleared kinds.
func (s *server) scanPhotoURLs(token string, cleared []string) map[string]string {
	out := map[string]string{}
	sc, ok := s.scanFor(token)
	if !ok || sc.Result == nil {
		return out
	}
	for kind := range sc.Result.Photos {
		out[kind] = "/wines/scan/" + url.PathEscape(token) + "/photo/" + kind
	}
	for _, k := range cleared {
		delete(out, k)
	}
	return out
}
