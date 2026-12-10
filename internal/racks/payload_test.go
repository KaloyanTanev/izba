package racks

import (
	"encoding/json"
	"testing"

	"github.com/KaloyanTanev/izba/internal/wines"
)

func (e env) place(t *testing.T, in wines.Input, rack int64, row, col int) {
	t.Helper()
	if err := e.AddBottles(ctx, e.wine(t, in), rack, []Slot{{row, col}}, nil); err != nil {
		t.Fatal(err)
	}
}

func ptr[T any](v T) *T { return &v }

func derefStr(p *string) string {
	if p == nil {
		return "<nil>"
	}
	return *p
}

func TestPayloadBasic(t *testing.T) {
	e := newEnv(t)
	r := e.rack(t, 4, 6)
	e.place(t, wines.Input{
		Name: "Reserve", Country: "DE", Year: ptr(2019), Body: ptr(4),
		PairingsGreat: []string{"beef"}, PairingsGood: []string{"pork"},
	}, r, 2, 5)

	p, err := e.Payload(ctx, r)
	if err != nil {
		t.Fatal(err)
	}
	if p.Rows != 4 || p.Columns != 6 || len(p.FoodCategories) != 21 || p.FoodCategories[0] != [2]string{"beef", "Beef"} {
		t.Fatalf("payload header = %+v", p)
	}
	b := p.Bottles[0]
	if b.Row == nil || *b.Row != 2 || *b.Column != 5 || b.Position != "Row 2 · slot 5" {
		t.Fatalf("slot = %v %v %q", b.Row, b.Column, b.Position)
	}
	if b.URL != "/map?wine="+itoa(b.WineID) || b.Year == nil || *b.Year != 2019 {
		t.Fatalf("url/year = %q %v", b.URL, b.Year)
	}
	if derefStr(b.Colour) != "red" || len(b.Styles) != 1 || b.Styles[0] != "still" || b.TypeLabel != "Red" {
		t.Fatalf("colour/styles = %v %v %q", b.Colour, b.Styles, b.TypeLabel)
	}
	if b.Sweetness == nil || *b.Sweetness != 1 || *b.Body != 4 || b.Opened {
		t.Fatalf("sweetness/body/opened = %v %v %v", b.Sweetness, b.Body, b.Opened)
	}
	if len(b.Great) != 1 || b.Great[0] != "beef" || len(b.Good) != 1 || b.Good[0] != "pork" {
		t.Fatalf("pairings = %v %v", b.Great, b.Good)
	}
	if derefStr(b.Country) != "DE" || derefStr(b.CountryName) != "Germany" || derefStr(b.Flag) == "<nil>" {
		t.Fatalf("country = %v %v %v", b.Country, b.CountryName, b.Flag)
	}
}

func TestPayloadKeysAndShape(t *testing.T) {
	e := newEnv(t)
	r := e.rack(t, 3, 3)
	e.place(t, wines.Input{}, r, 1, 1)
	p, _ := e.Payload(ctx, r)
	raw, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	var top map[string]json.RawMessage
	_ = json.Unmarshal(raw, &top)
	for _, k := range []string{"rows", "columns", "foodCategories", "foodGroups", "typeChips", "typeSubtypes", "agingSources", "bottles"} {
		if _, ok := top[k]; !ok {
			t.Errorf("payload lacks %q", k)
		}
	}
	if _, ok := top["strings"]; ok {
		t.Error("payload must not carry strings")
	}
	if string(top["typeChips"]) != `[["red","Red"],["white","White"],["rose","Rosé"],["orange","Orange"],["sparkling","Sparkling"],["dessert","Dessert"],["fortified","Fortified"]]` {
		t.Errorf("typeChips = %s", top["typeChips"])
	}
	if string(top["agingSources"]) != `{"assumed":"Assumed","designation":"Legal minimum","label":"From label"}` {
		t.Errorf("agingSources = %s", top["agingSources"])
	}
	var bottles []map[string]json.RawMessage
	_ = json.Unmarshal(top["bottles"], &bottles)
	for _, k := range []string{"id", "row", "column", "position", "wineId", "url", "name", "year", "country", "countryName", "flag",
		"region", "regionName", "colour", "styles", "subtype", "typeLabel", "sweetnessChip", "great", "good", "body", "acidity", "tannin", "sweetness",
		"barrelMonths", "bottleMonths", "barrelSource", "bottleSource", "servingTempMin", "servingTempMax",
		"decantMinutes", "drinkFrom", "drinkUntil", "opened"} {
		if _, ok := bottles[0][k]; !ok {
			t.Errorf("bottle lacks %q", k)
		}
	}
	// Empty rack: bottles is [] not null.
	empty := e.rack(t, 2, 2)
	ep, _ := e.Payload(ctx, empty)
	raw, _ = json.Marshal(ep)
	_ = json.Unmarshal(raw, &top)
	if string(top["bottles"]) != "[]" {
		t.Errorf("empty bottles = %s", top["bottles"])
	}
}

func TestPayloadNullsForUnknown(t *testing.T) {
	e := newEnv(t)
	r := e.rack(t, 4, 6)
	e.place(t, wines.Input{Name: "Plain", WineType: "RE", Category: "DR"}, r, 1, 1)
	e.place(t, wines.Input{Name: "Fizz", WineType: "SP", Category: "DR"}, r, 1, 2)
	p, _ := e.Payload(ctx, r)
	plain, fizz := p.Bottles[0], p.Bottles[1]
	if plain.Body != nil || len(plain.Great) != 0 || len(plain.Good) != 0 || plain.DrinkFrom != nil || plain.Year != nil {
		t.Fatalf("plain = %+v", plain)
	}
	if fizz.Colour != nil {
		t.Fatalf("sparkling without colour resolved to %v", *fizz.Colour)
	}
}

func TestPayloadRegions(t *testing.T) {
	e := newEnv(t)
	r := e.rack(t, 4, 6)
	vratsa := e.regionID(t, "BG", "Vratsa")
	e.place(t, wines.Input{Name: "PDO", Country: "BG", PDORegionID: &vratsa, PDORegionSource: "manual", PDORegionChanged: true}, r, 1, 1)
	e.place(t, wines.Input{Name: "Napa", Country: "US", Region: "Napa Valley"}, r, 1, 2)
	e.place(t, wines.Input{Name: "Stale", Country: "BG"}, r, 1, 3)
	// A free-text region left on a wine of a PDO country (data from before the
	// country had regions) counts as unknown.
	if _, err := e.DB.Exec("INSERT INTO region (name) VALUES ('Danube Plain')"); err != nil {
		t.Fatal(err)
	}
	if _, err := e.DB.Exec("UPDATE wine SET region_id = (SELECT id FROM region WHERE name='Danube Plain') WHERE name='Stale'"); err != nil {
		t.Fatal(err)
	}
	e.place(t, wines.Input{Name: "Bare", Country: "US"}, r, 1, 4)

	p, err := e.Payload(ctx, r)
	if err != nil {
		t.Fatal(err)
	}
	pdo, napa, stale, bare := p.Bottles[0], p.Bottles[1], p.Bottles[2], p.Bottles[3]
	if derefStr(pdo.Region) != "pdo:"+itoa(vratsa) || derefStr(pdo.RegionName) != "Vratsa (Враца)" {
		t.Errorf("pdo = %s %s", derefStr(pdo.Region), derefStr(pdo.RegionName))
	}
	if derefStr(napa.Region) != "text:Napa Valley" || derefStr(napa.RegionName) != "Napa Valley" {
		t.Errorf("napa = %s %s", derefStr(napa.Region), derefStr(napa.RegionName))
	}
	if stale.Region != nil || stale.RegionName != nil {
		t.Errorf("stale = %s %s, want nil", derefStr(stale.Region), derefStr(stale.RegionName))
	}
	if bare.Region != nil {
		t.Errorf("bare region = %s", derefStr(bare.Region))
	}
}

func TestPayloadPerBottleOrderAndMissingRack(t *testing.T) {
	e := newEnv(t)
	r := e.rack(t, 4, 6)
	w := e.wine(t, wines.Input{Name: "Same", BarrelMonths: ptr(18), BottleMonths: ptr(0), BarrelSource: "label"})
	if err := e.AddBottles(ctx, w, r, []Slot{{3, 1}, {1, 2}, {1, 1}}, nil); err != nil {
		t.Fatal(err)
	}
	p, _ := e.Payload(ctx, r)
	var order [][2]int
	for _, b := range p.Bottles {
		order = append(order, [2]int{*b.Row, *b.Column})
	}
	if len(order) != 3 || order[0] != [2]int{1, 1} || order[1] != [2]int{1, 2} || order[2] != [2]int{3, 1} {
		t.Fatalf("order = %v", order)
	}
	if b := p.Bottles[0]; *b.BarrelMonths != 18 || *b.BottleMonths != 0 || derefStr(b.BarrelSource) != "label" || b.BottleSource != nil {
		t.Fatalf("aging = %v %v %v %v", b.BarrelMonths, b.BottleMonths, derefStr(b.BarrelSource), derefStr(b.BottleSource))
	}
	if _, err := e.Payload(ctx, 999); err != ErrNotFound {
		t.Fatalf("missing rack = %v", err)
	}
}

func itoa(n int64) string { b, _ := json.Marshal(n); return string(b) }

func (e env) regionID(t *testing.T, country, name string) int64 {
	t.Helper()
	for _, r := range e.Regions.All() {
		if r.Country == country && r.Name == name {
			return r.ID
		}
	}
	t.Fatalf("no region %s/%s", country, name)
	return 0
}

func TestPayloadSubtypes(t *testing.T) {
	e := newEnv(t)
	r := e.rack(t, 2, 2)
	e.place(t, wines.Input{Name: "Pet Nat", WineType: "SP", Colour: "orange", Subtype: "petnat", Category: "DR"}, r, 1, 1)
	e.place(t, wines.Input{Name: "Plain", WineType: "RE", Category: "DR"}, r, 1, 2)
	e.place(t, wines.Input{Name: "Sweetish", WineType: "WH", Category: "MS"}, r, 2, 1)
	p, _ := e.Payload(ctx, r)
	pet, plain, sweetish := p.Bottles[0], p.Bottles[1], p.Bottles[2]
	if sweetish.TypeLabel != "White · Semi-sweet" || sweetish.SweetnessChip == nil || *sweetish.SweetnessChip != "semi_sweet" {
		t.Errorf("semi-sweet = %q %v", sweetish.TypeLabel, sweetish.SweetnessChip)
	}
	if plain.SweetnessChip == nil || *plain.SweetnessChip != "dry" {
		t.Errorf("plain sweetness chip = %v", plain.SweetnessChip)
	}
	if len(p.SweetnessChips) != 4 || p.SweetnessChips[2] != [2]string{"semi_sweet", "Semi-sweet"} {
		t.Errorf("sweetness chips = %v", p.SweetnessChips)
	}
	if pet.TypeLabel != "Orange · Sparkling · Pét-nat" || pet.Subtype == nil || *pet.Subtype != "petnat" {
		t.Errorf("pet-nat = %q %v", pet.TypeLabel, pet.Subtype)
	}
	if plain.Subtype != nil || plain.TypeLabel != "Red" {
		t.Errorf("plain = %q %v", plain.TypeLabel, plain.Subtype)
	}
	if got := p.TypeSubtypes["sparkling"]; len(got) != 3 || got[2] != [2]string{"petnat", "Pét-nat"} {
		t.Errorf("sparkling follow-ups = %v", got)
	}
	if _, ok := p.TypeSubtypes["fortified"]; ok {
		t.Error("fortified has follow-ups")
	}
}
