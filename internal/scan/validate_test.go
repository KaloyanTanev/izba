package scan

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func validate(s string) Fields { return Validate(json.RawMessage(s)) }

func deref[T any](p *T) any {
	if p == nil {
		return nil
	}
	return *p
}

func TestValidateJunkGivesDefaults(t *testing.T) {
	junk := `{"country":"Atlantis","body":9,"serving_temp_min":20,"serving_temp_max":10,
		"pairings":[{"category":"moon cheese","strength":"great"}],"vintage":"abc",
		"type":"purple","colour":"Red","barrel_months":500,"size":"large","abs":"strong"}`
	want := Fields{
		BarrelMonths: new(int), BottleMonths: new(int),
		BarrelSource: "assumed", BottleSource: "assumed",
	}
	for _, in := range []string{junk, `{}`, `[1,2]`, `null`, `"text"`, `not json`, ``} {
		if got := validate(in); !reflect.DeepEqual(got, want) {
			t.Errorf("Validate(%q) = %+v, want defaults", in, got)
		}
	}
}

func TestValidateText(t *testing.T) {
	long := func(n int) string { return strings.Repeat("é", n) }
	f := validate(`{"name":"  Barolo ","region":"\t","appellation":5,
		"producer":"` + long(300) + `","producer_address":"` + long(250) + `",
		"pdo":" ` + long(251) + `","tasting_notes":"` + long(1001) + `","barcode":"123"}`)
	if f.Name != "Barolo" || f.Region != "" || f.Appellation != "" {
		t.Errorf("short text: %q %q %q", f.Name, f.Region, f.Appellation)
	}
	if n := len([]rune(f.Producer)); n != 250 {
		t.Errorf("producer runes = %d", n)
	}
	if n := len([]rune(f.ProducerAddress)); n != 250 {
		t.Errorf("address runes = %d", n)
	}
	if n := len([]rune(f.PDO)); n != 250 {
		t.Errorf("pdo runes = %d", n)
	}
	if n := len([]rune(f.TastingNotes)); n != 1000 {
		t.Errorf("notes runes = %d", n)
	}
}

func TestValidateLists(t *testing.T) {
	tests := []struct {
		in   string
		want []string
	}{
		{`{"grapes":["Merlot"," Syrah ","",3,"  "]}`, []string{"Merlot", "Syrah"}},
		{`{"grapes":" Gamza "}`, []string{"Gamza"}},
		{`{"grapes":[]}`, nil},
		{`{"grapes":[1,null]}`, nil},
		{`{"grapes":7}`, nil},
	}
	for _, tc := range tests {
		if got := validate(tc.in).Grapes; !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s: grapes = %#v, want %#v", tc.in, got, tc.want)
		}
	}
	if got := validate(`{"vineyard":["A"," B"]}`).Vineyards; !reflect.DeepEqual(got, []string{"A", "B"}) {
		t.Errorf("vineyards = %v", got)
	}
}

func TestValidateYear(t *testing.T) {
	tests := []struct {
		in   string
		want any
	}{
		{`2019`, 2019}, {`2019.9`, 2019}, {`" 2019 "`, 2019}, {`"2019"`, 2019},
		{`1900`, 1900}, {`2100`, 2100}, {`1899`, nil}, {`2101`, nil}, {`1850`, nil},
		{`"NV"`, nil}, {`true`, nil}, {`null`, nil}, {`"20x9"`, nil}, {`1e400`, nil},
	}
	for _, tc := range tests {
		if got := deref(validate(`{"vintage":` + tc.in + `}`).Year); got != tc.want {
			t.Errorf("vintage %s = %v, want %v", tc.in, got, tc.want)
		}
	}
}

func TestValidateABV(t *testing.T) {
	tests := []struct {
		in   string
		want any
	}{
		{`13.5`, 13.5}, {`0`, 0.0}, {`100`, 100.0}, {`"14%"`, 14.0}, {`" 12.5 % "`, 12.5},
		{`"13"`, 13.0}, {`101`, nil}, {`-1`, nil}, {`"1.2.3%"`, nil}, {`"NaN"`, nil},
		{`"%"`, nil}, {`true`, nil},
	}
	for _, tc := range tests {
		if got := deref(validate(`{"abs":` + tc.in + `}`).ABV); got != tc.want {
			t.Errorf("abs %s = %v, want %v", tc.in, got, tc.want)
		}
	}
}

func TestValidateCountry(t *testing.T) {
	for in, want := range map[string]string{`"bg"`: "BG", `" fr "`: "FR", `"Atlantis"`: "", `7`: ""} {
		if got := validate(`{"country":` + in + `}`).Country; got != want {
			t.Errorf("country %s = %q, want %q", in, got, want)
		}
	}
}

func TestValidateChoices(t *testing.T) {
	tests := []struct {
		in                              string
		wineType, category, sub, colour string
	}{
		{`{"type":"red"}`, "RE", "", "", ""},
		{`{"type":" Federweisser "}`, "FW", "", "", ""},
		{`{"type":"rose"}`, "RO", "", "classic", ""}, // a rosé is classic unless said otherwise
		{`{"type":"rose","subtype":"clairet"}`, "RO", "", "clairet", ""},
		{`{"sweetness":"Semi-Dry"}`, "", "SD", "", ""},
		{`{"sweetness":"semi-sweet"}`, "", "MS", "", ""},
		{`{"sweetness":"feinherb"}`, "", "FH", "", ""},
		{`{"type":"sparkling","subtype":"Pet-nat"}`, "SP", "", "petnat", ""},
		{`{"type":"red","subtype":"tank"}`, "RE", "", "", ""},
		{`{"subtype":"tank"}`, "", "", "", ""},
		{`{"type":"dessert","subtype":"ICE WINE"}`, "DE", "", "ice_wine", ""},
		{`{"colour":"rose"}`, "", "", "", "rose"},
		{`{"colour":"Red"}`, "", "", "", ""},
		{`{"type":["red"],"sweetness":1}`, "", "", "", ""},
	}
	for _, tc := range tests {
		f := validate(tc.in)
		if f.WineType != tc.wineType || f.Category != tc.category || f.Subtype != tc.sub || f.Colour != tc.colour {
			t.Errorf("%s = type %q cat %q sub %q colour %q", tc.in, f.WineType, f.Category, f.Subtype, f.Colour)
		}
	}
}

func TestValidateSize(t *testing.T) {
	tests := []struct {
		in   string
		want any
	}{
		{`0.75`, 0.75}, {`"750ml"`, 0.75}, {`"75cl"`, 0.75}, {`750`, 0.75}, {`"750"`, 0.75},
		{`"1.5 L"`, 1.5}, {`"1500ml"`, 1.5}, {`1500`, 1.5}, {`"375ml"`, 0.375}, {`"37.5 cl"`, 0.375},
		{`0.375`, 0.375}, {`"187 ml"`, 0.1875}, {`"700 ml"`, 0.7}, {`" 3 l "`, 3.0}, {`"4.5L"`, 4.5},
		{`"0.7"`, 0.7}, {`"1.0 L"`, 1.0}, {`"0.333"`, 0.33},
		{`0`, nil}, {`"750 l"`, nil}, {`50000`, nil}, {`"large"`, nil}, {`"1.2.3"`, nil},
		{`true`, nil}, {`"ml"`, nil}, {`"0 ml"`, nil}, {`-1`, nil}, {`30`, 0.03}, {`"30 l"`, 30.0},
	}
	for _, tc := range tests {
		if got := deref(validate(`{"size":` + tc.in + `}`).SizeLiters); got != tc.want {
			t.Errorf("size %s = %v, want %v", tc.in, got, tc.want)
		}
	}
}

func TestValidateWholeNumbers(t *testing.T) {
	tests := []struct {
		in         string
		want       any // body, range 1..5
		wantDecant any // range 0..240
	}{
		{`3`, 3, 3}, {`"4"`, 4, 4}, {`" 5 "`, 5, 5}, {`1`, 1, 1}, {`0`, nil, 0},
		{`9`, nil, 9}, {`240`, nil, 240}, {`241`, nil, nil}, {`4.5`, nil, nil},
		{`3.0`, nil, nil}, {`"3.0"`, nil, nil}, {`"+3"`, nil, nil}, {`"-1"`, nil, nil},
		{`"1234567"`, nil, nil}, {`"0003"`, 3, 3}, {`true`, nil, nil}, {`null`, nil, nil},
		{`"٣"`, nil, nil}, {`[3]`, nil, nil},
	}
	for _, tc := range tests {
		f := validate(`{"body":` + tc.in + `,"decant_minutes":` + tc.in + `}`)
		if got := deref(f.Body); got != tc.want {
			t.Errorf("body %s = %v, want %v", tc.in, got, tc.want)
		}
		if got := deref(f.DecantMinutes); got != tc.wantDecant {
			t.Errorf("decant %s = %v, want %v", tc.in, got, tc.wantDecant)
		}
	}
	f := validate(`{"acidity":2,"tannin":"5"}`)
	if deref(f.Acidity) != 2 || deref(f.Tannin) != 5 {
		t.Errorf("acidity/tannin = %v/%v", deref(f.Acidity), deref(f.Tannin))
	}
}

func TestValidateRanges(t *testing.T) {
	tests := []struct {
		in                    string
		tempMin, tempMax      any
		drinkFrom, drinkUntil any
	}{
		{`{"serving_temp_min":8,"serving_temp_max":12,"drink_from":2024,"drink_until":2030}`, 8, 12, 2024, 2030},
		{`{"serving_temp_min":14,"serving_temp_max":10,"drink_from":2030,"drink_until":2024}`, nil, nil, nil, nil},
		{`{"serving_temp_min":10,"serving_temp_max":10,"drink_from":2030,"drink_until":2030}`, 10, 10, 2030, 2030},
		{`{"serving_temp_min":1,"serving_temp_max":26,"drink_from":1899,"drink_until":2201}`, nil, nil, nil, nil},
		{`{"serving_temp_min":2,"serving_temp_max":25,"drink_from":1900,"drink_until":2200}`, 2, 25, 1900, 2200},
		{`{"serving_temp_min":30,"serving_temp_max":10,"drink_from":2020}`, nil, 10, 2020, nil},
		{`{"serving_temp_min":"8","drink_until":"2031"}`, 8, nil, nil, 2031},
	}
	for _, tc := range tests {
		f := validate(tc.in)
		got := []any{deref(f.ServingTempMin), deref(f.ServingTempMax), deref(f.DrinkFrom), deref(f.DrinkUntil)}
		want := []any{tc.tempMin, tc.tempMax, tc.drinkFrom, tc.drinkUntil}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s = %v, want %v", tc.in, got, want)
		}
	}
}

func TestValidateAgeing(t *testing.T) {
	tests := []struct {
		in        string
		barrel    int
		barrelSrc string
		bottle    int
		bottleSrc string
	}{
		{`{}`, 0, "assumed", 0, "assumed"},
		{`{"barrel_months":12,"barrel_source":"label","bottle_months":24,"bottle_source":"designation"}`,
			12, "label", 24, "designation"},
		{`{"barrel_months":"18","barrel_source":"designation"}`, 18, "designation", 0, "assumed"},
		{`{"barrel_months":12}`, 0, "assumed", 0, "assumed"},
		{`{"barrel_source":"label"}`, 0, "assumed", 0, "assumed"},
		{`{"barrel_months":12,"barrel_source":"assumed"}`, 0, "assumed", 0, "assumed"},
		{`{"barrel_months":121,"barrel_source":"label"}`, 0, "assumed", 0, "assumed"},
		{`{"bottle_months":0,"bottle_source":"label"}`, 0, "assumed", 0, "label"},
		{`{"bottle_months":120,"bottle_source":"label"}`, 0, "assumed", 120, "label"},
		{`{"bottle_months":2.5,"bottle_source":"label"}`, 0, "assumed", 0, "assumed"},
		{`{"bottle_months":-3,"bottle_source":"label"}`, 0, "assumed", 0, "assumed"},
	}
	for _, tc := range tests {
		f := validate(tc.in)
		if f.BarrelMonths == nil || f.BottleMonths == nil {
			t.Fatalf("%s: nil months", tc.in)
		}
		if *f.BarrelMonths != tc.barrel || f.BarrelSource != tc.barrelSrc ||
			*f.BottleMonths != tc.bottle || f.BottleSource != tc.bottleSrc {
			t.Errorf("%s = %d/%s %d/%s", tc.in, *f.BarrelMonths, f.BarrelSource, *f.BottleMonths, f.BottleSource)
		}
	}
}

func TestValidatePairings(t *testing.T) {
	tests := []struct {
		in          string
		great, good []string
	}{
		{`[]`, nil, nil},
		{`"beef"`, nil, nil},
		{`[{"category":"beef","strength":"great"},{"category":"pasta","strength":"good"}]`,
			[]string{"beef"}, []string{"pasta"}},
		{`[{"category":"pasta","strength":"good"},{"category":"beef","strength":"great"},
			{"category":"pasta","strength":"good"},{"category":"beef","strength":"great"},
			{"category":"lamb","strength":"good"}]`,
			[]string{"beef"}, []string{"pasta", "lamb"}},
		{`[{"category":"pork","strength":"good"},{"category":"pork","strength":"great"}]`,
			[]string{"pork"}, nil},
		{`[{"category":"pork","strength":"great"},{"category":"pork","strength":"good"}]`,
			[]string{"pork"}, nil},
		{`[{"category":"moon","strength":"great"},{"category":"beef","strength":"awesome"},
			"beef",{"category":7,"strength":"good"},{"category":"game"},{"category":"game","strength":"good"}]`,
			nil, []string{"game"}},
	}
	for _, tc := range tests {
		f := validate(`{"pairings":` + tc.in + `}`)
		if !reflect.DeepEqual(f.PairingsGreat, tc.great) || !reflect.DeepEqual(f.PairingsGood, tc.good) {
			t.Errorf("%s = %#v / %#v, want %#v / %#v", tc.in, f.PairingsGreat, f.PairingsGood, tc.great, tc.good)
		}
	}
}
