package racks

import (
	"cmp"
	"context"
	"database/sql"
	"fmt"
	"slices"
	"strconv"

	"github.com/KaloyanTanev/izba/internal/db/q"
	"github.com/KaloyanTanev/izba/internal/geo"
	"github.com/KaloyanTanev/izba/internal/photos"
	"github.com/KaloyanTanev/izba/internal/vocab"
)

// Bottle is one bottle of the rack payload. Null fields are unknown, and an
// unknown value never matches an active filter in rack_filter.ts.
type Bottle struct {
	ID             int64    `json:"id"`
	Row            *int     `json:"row"`
	Column         *int     `json:"column"`
	Position       string   `json:"position"`
	WineID         int64    `json:"wineId"`
	URL            string   `json:"url"`
	Thumb          string   `json:"thumb"`
	Name           string   `json:"name"`
	Year           *int     `json:"year"`
	Country        *string  `json:"country"`
	CountryName    *string  `json:"countryName"`
	Flag           *string  `json:"flag"`
	Region         *string  `json:"region"`
	RegionName     *string  `json:"regionName"`
	Colour         *string  `json:"colour"`
	Styles         []string `json:"styles"`
	Subtype        *string  `json:"subtype"`
	TypeLabel      string   `json:"typeLabel"`
	SweetnessChip  *string  `json:"sweetnessChip"`
	Great          []string `json:"great"`
	Good           []string `json:"good"`
	Body           *int     `json:"body"`
	Acidity        *int     `json:"acidity"`
	Tannin         *int     `json:"tannin"`
	Sweetness      *int     `json:"sweetness"`
	BarrelMonths   *int     `json:"barrelMonths"`
	BottleMonths   *int     `json:"bottleMonths"`
	BarrelSource   *string  `json:"barrelSource"`
	BottleSource   *string  `json:"bottleSource"`
	ServingTempMin *int     `json:"servingTempMin"`
	ServingTempMax *int     `json:"servingTempMax"`
	DecantMinutes  *int     `json:"decantMinutes"`
	DrinkFrom      *int     `json:"drinkFrom"`
	DrinkUntil     *int     `json:"drinkUntil"`
	// Opened is always false: the Go app has no opened-bottle state. The key
	// stays because cellar.ts reads it.
	Opened bool `json:"opened"`
}

// RackPayload is what the Cellar page embeds and cellar.ts draws.
type RackPayload struct {
	ID             int64             `json:"id"`
	Name           string            `json:"name"`
	Location       string            `json:"location"`
	Description    string            `json:"description"`
	Rows           int               `json:"rows"`
	Columns        int               `json:"columns"`
	Staggered      bool              `json:"staggered"`
	FoodCategories [][2]string       `json:"foodCategories"`
	FoodGroups     []vocab.FoodGroup `json:"foodGroups"`
	TypeChips      [][2]string       `json:"typeChips"`
	SweetnessChips [][2]string       `json:"sweetnessChips"`
	AgingSources   map[string]string `json:"agingSources"`
	Bottles        []Bottle          `json:"bottles"`
	// TypeSubtypes are the follow-up chips of the type chips that have any.
	TypeSubtypes map[string][][2]string `json:"typeSubtypes"`
}

// Capacity is the number of slots.
func (p RackPayload) Capacity() int {
	return Rack{Rows: p.Rows, Columns: p.Columns, Staggered: p.Staggered}.Capacity()
}

// codeLabels is a vocabulary as the [code, label] pairs the rack page expects.
func codeLabels(l vocab.List) [][2]string {
	out := make([][2]string, len(l))
	for i, e := range l {
		out[i] = [2]string{e.Code, e.Label}
	}
	return out
}

func labelMap(l vocab.List) map[string]string {
	out := make(map[string]string, len(l))
	for _, e := range l {
		out[e.Code] = e.Label
	}
	return out
}

func nullInt(n sql.NullInt64) *int {
	if !n.Valid {
		return nil
	}
	v := int(n.Int64)
	return &v
}

func nullStr(n sql.NullString) *string {
	if !n.Valid || n.String == "" {
		return nil
	}
	return &n.String
}

// Payload builds the rack page data for one rack, or ErrNotFound.
func (s *Service) Payload(ctx context.Context, rackID int64) (RackPayload, error) {
	rack, err := s.GetRack(ctx, rackID)
	if err != nil {
		return RackPayload{}, err
	}
	thumbs, err := s.thumbs(ctx)
	if err != nil {
		return RackPayload{}, err
	}
	return s.payload(ctx, rack, thumbs)
}

// payload builds one rack's data from a rack and the wines' thumbnails.
func (s *Service) payload(ctx context.Context, rack Rack, thumbs map[int64]string) (RackPayload, error) {
	rackID := rack.ID
	rows, err := s.Q.ListRackBottles(ctx, rackID)
	if err != nil {
		return RackPayload{}, err
	}
	pairRows, err := s.Q.ListRackPairings(ctx, rackID)
	if err != nil {
		return RackPayload{}, err
	}
	pairs := map[int64]map[string]string{} // wine -> category -> strength
	for _, p := range pairRows {
		if pairs[p.WineID] == nil {
			pairs[p.WineID] = map[string]string{}
		}
		pairs[p.WineID][p.Category] = p.Strength
	}

	out := RackPayload{
		ID: rack.ID, Name: rack.Name, Location: rack.Location, Description: rack.Description,
		Rows: rack.Rows, Columns: rack.Columns, Staggered: rack.Staggered,
		FoodCategories: codeLabels(vocab.FoodCategories), FoodGroups: vocab.FoodGroups, TypeChips: codeLabels(vocab.TypeChips),
		SweetnessChips: codeLabels(vocab.SweetnessChips),
		AgingSources:   labelMap(vocab.AgingSources),
		TypeSubtypes:   map[string][][2]string{},
		Bottles:        make([]Bottle, 0, len(rows)),
	}
	for chip, subs := range vocab.TypeChipSubtypes() {
		out.TypeSubtypes[chip] = codeLabels(subs)
	}
	for _, r := range rows {
		b := s.bottle(r, rack, pairs[r.WineID])
		b.Thumb = thumbs[r.WineID]
		out.Bottles = append(out.Bottles, b)
	}
	return out, nil
}

// CellarPayload is every rack's payload, in creation order.
type CellarPayload struct {
	Racks []RackPayload `json:"racks"`
}

// CellarPayload builds the Cellar page data: one payload per rack, oldest
// rack first.
func (s *Service) CellarPayload(ctx context.Context) (CellarPayload, error) {
	list, err := s.ListRacks(ctx)
	if err != nil {
		return CellarPayload{}, err
	}
	slices.SortFunc(list, func(a, b Rack) int { return cmp.Compare(a.ID, b.ID) })
	out := CellarPayload{Racks: make([]RackPayload, 0, len(list))}
	thumbs, err := s.thumbs(ctx)
	if err != nil {
		return CellarPayload{}, err
	}
	for _, r := range list {
		p, err := s.payload(ctx, r, thumbs)
		if err != nil {
			return CellarPayload{}, err
		}
		out.Racks = append(out.Racks, p)
	}
	return out, nil
}

// thumbs maps a wine to its thumbnail (see photos.PickThumb); wines without a
// photo are absent.
func (s *Service) thumbs(ctx context.Context) (map[int64]string, error) {
	rows, err := s.Q.ListPhotos(ctx, nil)
	if err != nil {
		return nil, err
	}
	kinds := map[int64]map[string]string{}
	for _, r := range rows {
		if kinds[r.WineID] == nil {
			kinds[r.WineID] = map[string]string{}
		}
		kinds[r.WineID][r.Kind] = "/" + cmp.Or(r.ThumbPath, r.Path)
	}
	out := make(map[int64]string, len(kinds))
	for id, byKind := range kinds {
		out[id] = photos.PickThumb(byKind)
	}
	return out, nil
}
func (s *Service) bottle(r q.ListRackBottlesRow, rack Rack, pairing map[string]string) Bottle {
	var row, col *int
	position := "No slot"
	if sl := (Slot{Row: int(r.Row), Col: int(r.Col)}); rack.Has(sl) {
		row, col = &sl.Row, &sl.Col
		position = fmt.Sprintf("Row %d · slot %d", sl.Row, sl.Col)
	}
	b := Bottle{
		ID: r.ID, Row: row, Column: col, Position: position,
		WineID: r.WineID, URL: "/map?wine=" + strconv.FormatInt(r.WineID, 10),
		Name: r.Name, Year: nullInt(r.Year),
		Colour: vocab.ResolvedColour(r.WineType, r.Colour.String), Styles: vocab.Styles(r.WineType, r.Category),
		Subtype:       nullStr(sql.NullString{String: r.Subtype, Valid: true}),
		TypeLabel:     vocab.TypeLabel(r.WineType, r.Colour.String, r.Subtype, r.Category),
		SweetnessChip: nullStr(sql.NullString{String: vocab.SweetnessChip(r.Category), Valid: true}),
		Great:         []string{}, Good: []string{},
		Body: nullInt(r.Body), Acidity: nullInt(r.Acidity), Tannin: nullInt(r.Tannin),
		Sweetness:    vocab.SweetnessLevel(r.Category),
		BarrelMonths: nullInt(r.BarrelMonths), BottleMonths: nullInt(r.BottleMonths),
		BarrelSource: nullStr(r.BarrelSource), BottleSource: nullStr(r.BottleSource),
		ServingTempMin: nullInt(r.ServingTempMin), ServingTempMax: nullInt(r.ServingTempMax),
		DecantMinutes: nullInt(r.DecantMinutes),
		DrinkFrom:     nullInt(r.DrinkFrom), DrinkUntil: nullInt(r.DrinkUntil),
	}
	for _, fc := range vocab.FoodCategories {
		switch pairing[fc.Code] {
		case "great":
			b.Great = append(b.Great, fc.Code)
		case "good":
			b.Good = append(b.Good, fc.Code)
		}
	}
	if r.Country != "" {
		c := r.Country
		b.Country = &c
		if info, ok := geo.Country(c); ok {
			name, flag := info.Name, info.Flag
			b.CountryName, b.Flag = &name, &flag
		}
	}
	b.Region, b.RegionName = s.region(r)
	return b
}

// region is the filter key and label of a wine's region; nil when unknown. A
// free-text region only counts in countries without PDO regions, where it is
// the only region data there is.
func (s *Service) region(r q.ListRackBottlesRow) (key, name *string) {
	if r.PdoRegionID.Valid && s.Regions != nil {
		if reg := s.Regions.ByID(r.PdoRegionID.Int64); reg != nil {
			k, n := "pdo:"+strconv.FormatInt(reg.ID, 10), reg.String()
			return &k, &n
		}
	}
	if r.RegionID.Valid && r.RegionName != "" && (s.Regions == nil || !s.Regions.HasCountry(r.Country)) {
		k, n := "text:"+r.RegionName, r.RegionName
		return &k, &n
	}
	return nil, nil
}
