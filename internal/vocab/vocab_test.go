package vocab

import "testing"

func derefStr(p *string) string {
	if p == nil {
		return "<nil>"
	}
	return *p
}

func TestColourStylesAndSweetness(t *testing.T) {
	colours := map[[2]string]string{
		{"RE", ""}: "red", {"WH", ""}: "white", {"RO", ""}: "rose", {"OR", ""}: "orange",
		{"FW", ""}: "white", {"FR", ""}: "red",
		{"SP", "rose"}: "rose", {"DE", "white"}: "white", {"FO", "red"}: "red",
		{"SP", ""}: "", {"RE", "white"}: "red", // a fixed type ignores the colour field
	}
	for in, want := range colours {
		if got := derefStr(ResolvedColour(in[0], in[1])); got != want && !(want == "" && got == "<nil>") {
			t.Errorf("ResolvedColour(%s,%q) = %s, want %q", in[0], in[1], got, want)
		}
	}
	styles := map[[2]string]string{
		{"SP", "DR"}: "sparkling", {"DE", "SW"}: "dessert", {"FO", "DR"}: "fortified",
		{"FO", "MS"}: "fortified,dessert", {"FO", "SW"}: "fortified,dessert", {"RE", "DR"}: "still",
	}
	for in, want := range styles {
		got := ""
		for i, s := range Styles(in[0], in[1]) {
			if i > 0 {
				got += ","
			}
			got += s
		}
		if got != want {
			t.Errorf("Styles(%v) = %s, want %s", in, got, want)
		}
	}
	for cat, want := range map[string]int{"DR": 1, "FH": 2, "SD": 2, "MS": 3, "SW": 5} {
		if got := SweetnessLevel(cat); got == nil || *got != want {
			t.Errorf("SweetnessLevel(%s) = %v, want %d", cat, got, want)
		}
	}
	if SweetnessLevel("") != nil {
		t.Error("unknown category has a level")
	}
}

func TestWire(t *testing.T) {
	for label, want := range map[string]string{"Rosé": "rose", "Semi-dry": "semi-dry", "Semi-sweet": "semi-sweet", "Pét-nat": "pet-nat"} {
		if got := Wire(label); got != want {
			t.Errorf("Wire(%q) = %q, want %q", label, got, want)
		}
	}
}

func TestList(t *testing.T) {
	if !WineTypes.Has("RE") || WineTypes.Has("XX") || WineTypes.Label("RO") != "Rosé" || WineTypes.Label("XX") != "" {
		t.Error("Has/Label broken")
	}
	if got := PairingStrengths.Codes(); len(got) != 2 || got[0] != "great" {
		t.Errorf("Codes = %v", got)
	}
}

func TestFoodGroupsCoverEveryCategoryOnce(t *testing.T) {
	seen := map[string]string{}
	for _, g := range FoodGroups {
		for _, f := range g.Foods {
			if !FoodCategories.Has(f) {
				t.Errorf("group %s: unknown food %q", g.Code, f)
			}
			if prev, ok := seen[f]; ok {
				t.Errorf("food %q in %s and %s", f, prev, g.Code)
			}
			seen[f] = g.Code
		}
	}
	for _, c := range FoodCategories.Codes() {
		if _, ok := seen[c]; !ok {
			t.Errorf("food %q is in no group", c)
		}
	}
}

func TestSubtypesBelongToOneType(t *testing.T) {
	seen := map[string]string{}
	for typ, codes := range TypeSubtypes {
		if !WineTypes.Has(typ) {
			t.Errorf("unknown wine type %q", typ)
		}
		for _, c := range codes {
			if !Subtypes.Has(c) {
				t.Errorf("type %s: unknown subtype %q", typ, c)
			}
			if prev, ok := seen[c]; ok {
				t.Errorf("subtype %q in %s and %s", c, prev, typ)
			}
			seen[c] = typ
		}
	}
	for _, c := range Subtypes.Codes() {
		if _, ok := seen[c]; !ok {
			t.Errorf("subtype %q is in no type", c)
		}
	}
	if got := SubtypesOf("SP"); len(got) != 3 || got[2] != (Entry{"petnat", "Pét-nat"}) {
		t.Errorf("SubtypesOf(SP) = %v", got)
	}
	if len(SubtypesOf("RE")) != 0 || len(SubtypesOf("FO")) != 0 {
		t.Error("red or fortified has subtypes")
	}
}

func TestTypeOfAndStyleOf(t *testing.T) {
	cases := []struct{ style, colour, want string }{
		{"still", "red", "RE"}, {"still", "white", "WH"}, {"still", "rose", "RO"}, {"still", "orange", "OR"},
		{"sparkling", "rose", "SP"}, {"dessert", "red", "DE"}, {"fortified", "white", "FO"},
		{"feder", "white", "FW"}, {"feder", "red", "FR"}, {"feder", "rose", ""},
		{"dessert", "", ""}, {"", "red", ""}, {"fizzy", "red", ""},
	}
	for _, c := range cases {
		if got := TypeOf(c.style, c.colour); got != c.want {
			t.Errorf("TypeOf(%q, %q) = %q, want %q", c.style, c.colour, got, c.want)
		}
	}
	for _, code := range WineTypes.Codes() {
		style := StyleOf(code)
		colour := ResolvedColour(code, "white")
		if !WineStyles.Has(style) || colour == nil || TypeOf(style, *colour) != code {
			t.Errorf("type %s does not round-trip through style %q", code, style)
		}
	}
	if got := TypeName("DE", "white", "ice_wine"); got != "White · Dessert · Ice wine" {
		t.Errorf("TypeName = %q", got)
	}
	if got := TypeName("RE", "red", ""); got != "Red" {
		t.Errorf("TypeName(RE) = %q", got)
	}
}

func TestTypeLabelAndSweetnessChip(t *testing.T) {
	for _, c := range []struct{ wineType, colour, subtype, category, want string }{
		{"WH", "", "", "MS", "White · Semi-sweet"},
		{"RE", "", "", "SD", "Red · Semi-dry"},
		{"RE", "", "", "DR", "Red"},
		{"WH", "", "", "", "White"},
		{"DE", "white", "ice_wine", "SW", "White · Dessert · Ice wine · Sweet"},
	} {
		if got := TypeLabel(c.wineType, c.colour, c.subtype, c.category); got != c.want {
			t.Errorf("TypeLabel(%s, %s) = %q, want %q", c.wineType, c.category, got, c.want)
		}
	}
	for category, want := range map[string]string{"DR": "dry", "SD": "semi_dry", "FH": "semi_dry", "MS": "semi_sweet", "SW": "sweet", "": ""} {
		if got := SweetnessChip(category); got != want {
			t.Errorf("SweetnessChip(%q) = %q, want %q", category, got, want)
		}
		if want != "" && !SweetnessChips.Has(want) {
			t.Errorf("chip %q is not in SweetnessChips", want)
		}
	}
}
