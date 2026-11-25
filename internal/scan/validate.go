package scan

import (
	"bytes"
	"cmp"
	"encoding/json"
	"math"
	"regexp"
	"strconv"
	"strings"

	"github.com/KaloyanTanev/izba/internal/geo"
	"github.com/KaloyanTanev/izba/internal/vocab"
)

// Fields are the values of a scan that survived Validate. A zero value means
// the model gave nothing usable for that field.
type Fields struct {
	Name, Country, WineType, Category, Colour, Region, Appellation string
	Producer, ProducerAddress, PDO, TastingNotes                   string
	Subtype                                                        string // a code of vocab.SubtypesOf(WineType)
	SizeLiters, ABV                                                *float64
	Year                                                           *int
	Grapes, Vineyards                                              []string
	PairingsGreat, PairingsGood                                    []string
	Body, Acidity, Tannin                                          *int
	BarrelMonths, BottleMonths                                     *int
	BarrelSource, BottleSource                                     string
	ServingTempMin, ServingTempMax, DecantMinutes                  *int
	DrinkFrom, DrinkUntil                                          *int
}

const (
	maxShortText = 250
	maxNotes     = 1000
)

// standardSizes are the bottle sizes in litres that a measured size snaps to.
var standardSizes = []float64{0.1875, 0.375, 0.5, 0.75, 1, 1.5, 3, 4.5}

var (
	numberRe = regexp.MustCompile(`^(\d+\.?\d*|\.\d+)$`)
	sizeRe   = regexp.MustCompile(`(?i)^(\d+\.?\d*|\.\d+)\s*(ml|cl|l)?$`)
	digitsRe = regexp.MustCompile(`^[0-9]{1,6}$`)
)

// Validate turns the record_wine tool input into trusted values. Each value
// is kept only when well-formed and in range; anything else stays zero.
func Validate(raw json.RawMessage) Fields {
	in := decodeObject(raw)
	var f Fields

	f.Name = text(in["name"], 0)
	f.Region = text(in["region"], 0)
	f.Appellation = text(in["appellation"], 0)
	f.Producer = text(in["producer"], maxShortText)
	f.ProducerAddress = text(in["producer_address"], maxShortText)
	f.PDO = text(in["pdo"], maxShortText)
	f.TastingNotes = text(in["tasting_notes"], maxNotes)
	f.Grapes = stringList(in["grapes"])
	f.Vineyards = stringList(in["vineyard"])

	f.Year = year(in["vintage"])
	f.ABV = abv(in["abs"])
	f.SizeLiters = size(in["size"])

	if s, ok := in["country"].(string); ok {
		if _, known := geo.Country(s); known {
			f.Country = strings.ToUpper(strings.TrimSpace(s))
		}
	}
	f.WineType = choice(in["type"], vocab.WineTypes)
	f.Category = choice(in["sweetness"], vocab.Categories)
	f.Subtype = cmp.Or(choice(in["subtype"], vocab.SubtypesOf(f.WineType)), vocab.DefaultSubtype(f.WineType))
	if s, ok := in["colour"].(string); ok && vocab.Colours.Has(s) {
		f.Colour = s
	}

	f.Body = wholeIn(in["body"], 1, 5)
	f.Acidity = wholeIn(in["acidity"], 1, 5)
	f.Tannin = wholeIn(in["tannin"], 1, 5)
	f.DecantMinutes = wholeIn(in["decant_minutes"], 0, 240)
	f.ServingTempMin, f.ServingTempMax = orderedPair(
		wholeIn(in["serving_temp_min"], 2, 25), wholeIn(in["serving_temp_max"], 2, 25))
	f.DrinkFrom, f.DrinkUntil = orderedPair(
		wholeIn(in["drink_from"], 1900, 2200), wholeIn(in["drink_until"], 1900, 2200))

	f.BarrelMonths, f.BarrelSource = ageing(in["barrel_months"], in["barrel_source"])
	f.BottleMonths, f.BottleSource = ageing(in["bottle_months"], in["bottle_source"])
	f.PairingsGreat, f.PairingsGood = pairings(in["pairings"])
	return f
}

// decodeObject parses raw as a JSON object with numbers kept as json.Number;
// anything else gives an empty map.
func decodeObject(raw json.RawMessage) map[string]any {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var obj map[string]any
	if err := dec.Decode(&obj); err != nil || obj == nil {
		return map[string]any{}
	}
	return obj
}

// text is v trimmed and cut to limit runes (0 means no limit); "" unless v is
// a string.
func text(v any, limit int) string {
	s, ok := v.(string)
	if !ok {
		return ""
	}
	s = strings.TrimSpace(s)
	if limit > 0 {
		if r := []rune(s); len(r) > limit {
			s = strings.TrimSpace(string(r[:limit]))
		}
	}
	return s
}

// stringList reads an array of strings, or one string as a one-item list.
// Items are trimmed and blanks dropped.
func stringList(v any) []string {
	var items []any
	switch x := v.(type) {
	case string:
		items = []any{x}
	case []any:
		items = x
	}
	var out []string
	for _, it := range items {
		if s := text(it, 0); s != "" {
			out = append(out, s)
		}
	}
	return out
}

// choice maps a label the model gave (any case, spaces ignored) to the code
// of the list entry whose wire name matches.
func choice(v any, l vocab.List) string {
	s, ok := v.(string)
	if !ok {
		return ""
	}
	want := vocab.Wire(strings.TrimSpace(s))
	for _, e := range l {
		if vocab.Wire(e.Label) == want {
			return e.Code
		}
	}
	return ""
}

// year reads a harvest year from an integer, a decimal (truncated) or an
// integer string, kept within 1900..2100.
func year(v any) *int {
	var y float64
	switch x := v.(type) {
	case json.Number:
		f, err := strconv.ParseFloat(x.String(), 64)
		if err != nil {
			return nil
		}
		y = math.Trunc(f)
	case string:
		n, err := strconv.Atoi(strings.TrimSpace(x))
		if err != nil {
			return nil
		}
		y = float64(n)
	default:
		return nil
	}
	if y < 1900 || y > 2100 {
		return nil
	}
	n := int(y)
	return &n
}

// abv reads alcohol from a number or a string like "13.5 %", kept in 0..100.
func abv(v any) *float64 {
	var a float64
	switch x := v.(type) {
	case json.Number:
		f, err := x.Float64()
		if err != nil {
			return nil
		}
		a = f
	case string:
		s := strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(x), "%"))
		if !numberRe.MatchString(s) {
			return nil
		}
		f, err := strconv.ParseFloat(s, 64)
		if err != nil {
			return nil
		}
		a = f
	default:
		return nil
	}
	if a < 0 || a > 100 {
		return nil
	}
	return &a
}

// size reads a bottle size into litres: a bare number above 10 means
// millilitres, a string may carry a ml/cl/l unit. The result snaps to a
// standard size when close, else rounds to two decimals, and must be in
// (0, 30].
func size(v any) *float64 {
	var litres float64
	switch x := v.(type) {
	case json.Number:
		f, err := x.Float64()
		if err != nil {
			return nil
		}
		litres = bareLitres(f)
	case string:
		m := sizeRe.FindStringSubmatch(strings.TrimSpace(x))
		if m == nil {
			return nil
		}
		f, err := strconv.ParseFloat(m[1], 64)
		if err != nil {
			return nil
		}
		switch strings.ToLower(m[2]) {
		case "ml":
			litres = f / 1000
		case "cl":
			litres = f / 100
		case "l":
			litres = f
		default:
			litres = bareLitres(f)
		}
	default:
		return nil
	}
	litres = snapSize(litres)
	if litres <= 0 || litres > 30 {
		return nil
	}
	return &litres
}

func bareLitres(n float64) float64 {
	if n > 10 {
		return n / 1000
	}
	return n
}

func snapSize(l float64) float64 {
	for _, s := range standardSizes {
		if math.Abs(l-s) <= 0.01+1e-9 {
			return s
		}
	}
	return math.Round(l*100) / 100
}

// whole reads a whole number from a JSON integer or a string of 1-6 digits.
func whole(v any) (int, bool) {
	switch x := v.(type) {
	case json.Number:
		n, err := strconv.ParseInt(x.String(), 10, 32)
		return int(n), err == nil
	case string:
		s := strings.TrimSpace(x)
		if !digitsRe.MatchString(s) {
			return 0, false
		}
		n, _ := strconv.Atoi(s)
		return n, true
	}
	return 0, false
}

func wholeIn(v any, lo, hi int) *int {
	n, ok := whole(v)
	if !ok || n < lo || n > hi {
		return nil
	}
	return &n
}

// orderedPair drops both ends of a range that is given the wrong way round.
func orderedPair(lo, hi *int) (*int, *int) {
	if lo != nil && hi != nil && *lo > *hi {
		return nil, nil
	}
	return lo, hi
}

// ageing pairs months (0..120) with where they come from; without both it is
// 0 months, assumed.
func ageing(months, source any) (*int, string) {
	n := wholeIn(months, 0, 120)
	if s, ok := source.(string); ok && n != nil && (s == "label" || s == "designation") {
		return n, s
	}
	zero := 0
	return &zero, "assumed"
}

// pairings splits the model's food matches into great and good lists, each in
// first-seen order; a category that is great is never also good.
func pairings(v any) (great, good []string) {
	items, _ := v.([]any)
	seenGreat := map[string]bool{}
	seenGood := map[string]bool{}
	type pair struct{ category, strength string }
	var valid []pair
	for _, it := range items {
		obj, ok := it.(map[string]any)
		if !ok {
			continue
		}
		c, _ := obj["category"].(string)
		s, _ := obj["strength"].(string)
		if vocab.FoodCategories.Has(c) && vocab.PairingStrengths.Has(s) {
			valid = append(valid, pair{c, s})
		}
	}
	for _, p := range valid {
		if p.strength == "great" && !seenGreat[p.category] {
			seenGreat[p.category] = true
			great = append(great, p.category)
		}
	}
	for _, p := range valid {
		if p.strength == "good" && !seenGreat[p.category] && !seenGood[p.category] {
			seenGood[p.category] = true
			good = append(good, p.category)
		}
	}
	return great, good
}
