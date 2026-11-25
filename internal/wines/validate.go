package wines

import (
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/KaloyanTanev/izba/internal/geo"
	"github.com/KaloyanTanev/izba/internal/vocab"
)

// ValidationError maps a field name to what is wrong with it.
type ValidationError map[string]string

func (v ValidationError) Error() string {
	keys := make([]string, 0, len(v))
	for k := range v {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, len(keys))
	for i, k := range keys {
		parts[i] = k + ": " + v[k]
	}
	return "invalid wine: " + strings.Join(parts, "; ")
}

// maxLiters is the largest bottle size accepted.
const maxLiters = 30

const (
	msgRequired = "This field is required."
	msgChoice   = "Select a valid choice."
)

// validate checks the ranges and cross-field rules of the wine form. in must
// already be normalised (trimmed, country upper-cased).
func validate(in Input, now time.Time) ValidationError {
	errs := ValidationError{}
	if in.Name == "" {
		errs["name"] = msgRequired
	}
	if !vocab.WineTypes.Has(in.WineType) {
		errs["wine_type"] = msgChoice
	}
	if in.Subtype != "" && !vocab.SubtypesOf(in.WineType).Has(in.Subtype) {
		errs["subtype"] = msgChoice
	}
	if in.Category != "" && !vocab.Categories.Has(in.Category) {
		errs["category"] = msgChoice
	}
	if in.Country == "" {
		errs["country"] = msgRequired
	} else if _, ok := geo.Country(in.Country); !ok {
		errs["country"] = msgChoice
	}
	if in.Colour != "" && !vocab.Colours.Has(in.Colour) {
		errs["colour"] = msgChoice
	}
	if in.BarrelSource != "" && !vocab.AgingSources.Has(in.BarrelSource) {
		errs["barrel_source"] = msgChoice
	}
	if in.BottleSource != "" && !vocab.AgingSources.Has(in.BottleSource) {
		errs["bottle_source"] = msgChoice
	}
	if !(in.SizeLiters > 0 && in.SizeLiters <= maxLiters) {
		errs["size"] = fmt.Sprintf("Enter a size above 0 and up to %d litres.", maxLiters)
	}

	rangeInt(errs, "year", in.Year, 1900, now.Year())
	if in.ABV != nil && !(*in.ABV >= 0 && *in.ABV <= 100) {
		errs["abv"] = "Enter a value between 0 and 100."
	}
	rangeInt(errs, "body", in.Body, 1, 5)
	rangeInt(errs, "acidity", in.Acidity, 1, 5)
	rangeInt(errs, "tannin", in.Tannin, 1, 5)
	rangeInt(errs, "barrel_months", in.BarrelMonths, 0, 120)
	rangeInt(errs, "bottle_months", in.BottleMonths, 0, 120)
	rangeInt(errs, "decant_minutes", in.DecantMinutes, 0, 240)
	rangeInt(errs, "serving_temp_min", in.ServingTempMin, 2, 25)
	rangeInt(errs, "serving_temp_max", in.ServingTempMax, 2, 25)
	rangeInt(errs, "drink_from", in.DrinkFrom, 1900, 2200)
	rangeInt(errs, "drink_until", in.DrinkUntil, 1900, 2200)
	rangeInt(errs, "rating", in.Rating, 1, 5)
	if in.PriceCents != nil && *in.PriceCents < 0 {
		errs["price"] = "Enter a price of 0 or more."
	}

	inverted(errs, "serving_temp_max", in.ServingTempMin, in.ServingTempMax,
		"The maximum serving temperature can't be below the minimum.")
	inverted(errs, "drink_until", in.DrinkFrom, in.DrinkUntil,
		"The last drinking year can't be before the first drinking year.")

	for _, p := range [][]string{in.PairingsGreat, in.PairingsGood} {
		for _, c := range p {
			if !vocab.FoodCategories.Has(c) {
				errs["pairings"] = "Unknown food category: " + c + "."
			}
		}
	}
	if _, bad := errs["pairings"]; !bad {
		var both []string
		for _, c := range in.PairingsGreat {
			if slices.Contains(in.PairingsGood, c) && !slices.Contains(both, c) {
				both = append(both, c)
			}
		}
		if len(both) > 0 {
			for i, c := range both {
				both[i] = strings.ReplaceAll(c, "_", " ")
			}
			errs["pairings"] = "A food category can't be both a great and a good pairing: " + strings.Join(both, ", ") + "."
		}
	}

	for kind := range in.Photos {
		if !vocab.PhotoKinds.Has(kind) {
			errs["photo_"+kind] = "Unknown photo type."
		}
	}
	for _, kind := range in.ClearPhotos {
		if !vocab.PhotoKinds.Has(kind) {
			errs["photo_"+kind] = "Unknown photo type."
		}
	}
	return errs
}

func rangeInt(errs ValidationError, field string, v *int, lo, hi int) {
	if v != nil && (*v < lo || *v > hi) {
		errs[field] = fmt.Sprintf("Enter a value between %d and %d.", lo, hi)
	}
}

func inverted(errs ValidationError, field string, low, high *int, msg string) {
	if _, bad := errs[field]; bad || low == nil || high == nil {
		return
	}
	if *low > *high {
		errs[field] = msg
	}
}
