package web

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/KaloyanTanev/izba/internal/geo"
	"github.com/KaloyanTanev/izba/internal/vocab"
	"github.com/KaloyanTanev/izba/internal/wines"
)

// maxUpload is the size cap of one upload request (all photos together).
const maxUpload = 32 << 20

const msgTooLarge = "Photos are too large (max 32 MB in total)."

var (
	multiFields  = []string{"grapes", "attributes", "food_pairings", "sources", "vineyards"}
	singleFields = []string{"name", "wine_type", "style", "subtype", "category", "country", "size", "year", "abv", "colour", "body", "acidity", "tannin", "barrel_months", "barrel_source", "bottle_months", "bottle_source", "winery", "pdo_region", "pdo_region_source", "region", "appellation", "location", "location_source", "new_winery_location", "orig_pdo_region", "orig_location", "price", "drink_by", "rating", "serving_temp_min", "serving_temp_max", "decant_minutes", "drink_from", "drink_until", "tasting_notes", "comment", "rack", "slots"}
)

// parsed is a posted wine form: the service input plus the raw values for re-rendering.
type parsed struct {
	In     wines.Input
	V      map[string]string
	L      map[string][]string
	Errors map[string]string
	Token  string // scan token
	// Bottles for the add form.
	RackID int64
	Slots  []Slot
	// CreateWinery records the "Create winery" checkbox, for re-rendering.
	CreateWinery bool
}

// parseWineForm reads the multipart wine form. On create, the photos of the
// scan named by the "scan" field fill any kind that is neither uploaded nor cleared.
func (s *server) parseWineForm(w http.ResponseWriter, r *http.Request, create bool) *parsed {
	p := &parsed{V: map[string]string{}, L: map[string][]string{}, Errors: map[string]string{}}
	r.Body = http.MaxBytesReader(w, r.Body, maxUpload)
	if err := r.ParseMultipartForm(maxUpload); err != nil && !errors.Is(err, http.ErrNotMultipart) {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			p.Errors["photos"] = msgTooLarge
		} else {
			p.Errors["photos"] = "The form could not be read."
		}
		return p
	}
	form := r.Form
	for _, k := range singleFields {
		p.V[k] = strings.TrimSpace(form.Get(k))
	}
	for _, k := range multiFields {
		p.L[k] = cleanList(form[k])
	}
	p.Token = form.Get("scan")
	p.CreateWinery = form.Get("create_winery") == "on"

	in := &p.In
	in.Name, in.WineType, in.Category = p.V["name"], p.V["wine_type"], p.V["category"]
	in.Subtype = p.V["subtype"]
	in.Country, in.Colour = p.V["country"], p.V["colour"]
	p.typeFields()
	in.BarrelSource, in.BottleSource = p.V["barrel_source"], p.V["bottle_source"]
	in.Region, in.Appellation = p.V["region"], p.V["appellation"]
	in.TastingNotes, in.Comment = form.Get("tasting_notes"), form.Get("comment")
	in.Grapes, in.Attributes, in.FoodPairings = p.L["grapes"], p.L["attributes"], p.L["food_pairings"]
	in.Sources, in.Vineyards = p.L["sources"], p.L["vineyards"]
	in.PDORegionSource, in.LocationSource = p.V["pdo_region_source"], p.V["location_source"]

	if v := p.V["size"]; v != "" {
		f, ok := parseFloat(v)
		if !ok {
			p.Errors["size"] = "Enter a number."
		}
		in.SizeLiters = f
	}
	p.intField("year", &in.Year)
	p.intField("body", &in.Body)
	p.intField("acidity", &in.Acidity)
	p.intField("tannin", &in.Tannin)
	p.intField("barrel_months", &in.BarrelMonths)
	p.intField("bottle_months", &in.BottleMonths)
	p.intField("serving_temp_min", &in.ServingTempMin)
	p.intField("serving_temp_max", &in.ServingTempMax)
	p.intField("decant_minutes", &in.DecantMinutes)
	p.intField("drink_from", &in.DrinkFrom)
	p.intField("drink_until", &in.DrinkUntil)
	p.intField("rating", &in.Rating)
	if v := p.V["abv"]; v != "" {
		if f, ok := parseFloat(v); ok {
			in.ABV = &f
		} else {
			p.Errors["abv"] = "Enter a number."
		}
	}
	if v := p.V["price"]; v != "" {
		if f, ok := parseFloat(v); ok {
			c := int64(math.Round(f * 100))
			in.PriceCents = &c
		} else {
			p.Errors["price"] = "Enter a number."
		}
	}
	if v := p.V["drink_by"]; v != "" {
		if t, err := time.Parse(time.DateOnly, v); err == nil {
			in.DrinkBy = &t
		} else {
			p.Errors["drink_by"] = "Enter a valid date."
		}
	}

	for _, c := range vocab.FoodCategories.Codes() {
		switch v := form.Get("pairing_" + c); v {
		case "great":
			in.PairingsGreat = append(in.PairingsGreat, c)
			p.V["pairing_"+c] = v
		case "good":
			in.PairingsGood = append(in.PairingsGood, c)
			p.V["pairing_"+c] = v
		}
	}

	// Winery: a picked one wins; otherwise the proposed new one, if ticked.
	if v := p.V["winery"]; v != "" {
		if id, err := strconv.ParseInt(v, 10, 64); err == nil {
			in.WineryID = &id
		} else {
			p.Errors["winery"] = "Select a valid choice."
		}
	} else if p.CreateWinery {
		in.NewWineryName = strings.TrimSpace(form.Get("new_winery_name"))
		in.NewWineryAddress = strings.TrimSpace(form.Get("new_winery_address"))
		in.NewWineryLocation = parsePoint(p.V["new_winery_location"])
	}
	if v := p.V["pdo_region"]; v != "" {
		if id, err := strconv.ParseInt(v, 10, 64); err == nil {
			in.PDORegionID = &id
		} else {
			p.Errors["pdo_region"] = "Select a valid choice."
		}
	}
	if v := p.V["location"]; v != "" {
		if pt := parsePoint(v); pt != nil {
			in.Location = pt
		} else {
			p.Errors["location"] = "Pick a point on the map."
		}
	}
	in.PDORegionChanged = p.V["pdo_region"] != p.V["orig_pdo_region"]
	in.LocationChanged = normPoint(p.V["location"]) != normPoint(p.V["orig_location"])

	p.readPhotos(r, create, s)
	if create {
		p.readBottles(form)
	}
	return p
}

func (p *parsed) intField(name string, dst **int) {
	v := p.V[name]
	if v == "" {
		return
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		p.Errors[name] = "Enter a whole number."
		return
	}
	*dst = &n
}

// readPhotos collects uploaded files, scan photos and cleared kinds.
func (p *parsed) readPhotos(r *http.Request, create bool, s *server) {
	p.In.Photos = map[string][]byte{}
	var scanned map[string][]byte
	if create && p.Token != "" && s.Scans != nil {
		if sc, ok := s.Scans.Store.Get(p.Token); ok && sc.Result != nil {
			scanned = sc.Result.Photos
		}
	}
	for _, kind := range vocab.PhotoKinds.Codes() {
		if r.Form.Get("clear_"+kind) == "on" {
			p.In.ClearPhotos = append(p.In.ClearPhotos, kind)
			continue
		}
		data, err := formFile(r, "photo_"+kind)
		switch {
		case err != nil:
			p.Errors["photo_"+kind] = "The photo could not be read."
		case data != nil:
			p.In.Photos[kind] = data
		case scanned[kind] != nil:
			p.In.Photos[kind] = scanned[kind]
		}
	}
}

// readBottles reads the slot picker: a rack id and [[row,col],...].
func (p *parsed) readBottles(form url.Values) {
	raw := strings.TrimSpace(form.Get("slots"))
	if raw == "" || raw == "[]" {
		return
	}
	var pairs [][2]int
	if err := json.Unmarshal([]byte(raw), &pairs); err != nil {
		p.Errors["slots"] = "The selected slots could not be read."
		return
	}
	id, err := strconv.ParseInt(form.Get("rack"), 10, 64)
	if err != nil {
		p.Errors["slots"] = "Pick a rack."
		return
	}
	p.RackID = id
	for _, pr := range pairs {
		p.Slots = append(p.Slots, Slot{Row: pr[0], Col: pr[1]})
	}
}

// formFile returns the bytes of an uploaded file, or nil when none was sent.
func formFile(r *http.Request, name string) ([]byte, error) {
	if r.MultipartForm == nil {
		return nil, nil
	}
	hs := r.MultipartForm.File[name]
	if len(hs) == 0 || hs[0].Size == 0 {
		return nil, nil
	}
	f, err := hs[0].Open()
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(f)
}

func cleanList(in []string) []string {
	var out []string
	for _, v := range in {
		if v = strings.TrimSpace(v); v != "" {
			out = append(out, v)
		}
	}
	return out
}

// parseFloat accepts a decimal point or comma.
func parseFloat(s string) (float64, bool) {
	f, err := strconv.ParseFloat(strings.ReplaceAll(strings.TrimSpace(s), ",", "."), 64)
	return f, err == nil && !math.IsNaN(f) && !math.IsInf(f, 0)
}

// parsePoint reads "lon,lat"; it returns nil for empty or invalid input.
func parsePoint(s string) *geo.Point {
	lon, lat, ok := strings.Cut(strings.TrimSpace(s), ",")
	if !ok {
		return nil
	}
	x, ok1 := parseFloat(lon)
	y, ok2 := parseFloat(lat)
	if !ok1 || !ok2 {
		return nil
	}
	p := geo.Point{Lon: x, Lat: y}
	if !p.Valid() {
		return nil
	}
	return &p
}

// formatPoint is the canonical "lon,lat" text of a point.
func formatPoint(p *geo.Point) string {
	if p == nil {
		return ""
	}
	return fmt.Sprintf("%.6f,%.6f", p.Lon, p.Lat)
}

// normPoint normalises posted point text so equal points compare equal.
func normPoint(s string) string { return formatPoint(parsePoint(s)) }

// typeFields turns the form's colour and style into the wine type (a post
// without a style keeps its wine_type), and requires a subtype for a type
// that has them. Only the form requires it: wines saved before subtypes
// existed still update elsewhere.
func (p *parsed) typeFields() {
	in := &p.In
	if style := p.V["style"]; style != "" {
		in.WineType = vocab.TypeOf(style, in.Colour)
		p.V["wine_type"] = in.WineType
		switch {
		case in.Colour == "":
			p.Errors["wine_type"] = "Pick a colour."
		case in.WineType == "":
			p.Errors["wine_type"] = "Federwein is white or red."
		}
	}
	if in.Subtype == "" {
		in.Subtype = vocab.DefaultSubtype(in.WineType)
	}
	if in.Subtype == "" && len(vocab.SubtypesOf(in.WineType)) > 0 {
		p.Errors["subtype"] = "Pick how it was made."
	}
}
