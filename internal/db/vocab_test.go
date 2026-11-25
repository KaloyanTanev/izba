package db

import (
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/KaloyanTanev/izba/internal/vocab"
)

// checkList is the IN (...) list of the CHECK on table.column, without the
// empty string (an allowed "unknown", not a vocabulary entry).
func checkList(t *testing.T, sqlText, table, column string) []string {
	t.Helper()
	re := regexp.MustCompile(`(?s)\b` + column + `\s+TEXT[^,]*?CHECK\s*\(\s*` + column + `\s+IN\s*\((.*?)\)\s*\)`)
	m := re.FindStringSubmatch(sqlText)
	if m == nil {
		t.Fatalf("no CHECK on %s.%s in %s", table, column, sqlText)
	}
	var out []string
	for _, part := range strings.Split(m[1], ",") {
		v := strings.Trim(strings.TrimSpace(part), "'")
		if v != "" {
			out = append(out, v)
		}
	}
	return out
}

func TestEnumChecksMatchVocab(t *testing.T) {
	d := open(t)
	cases := []struct {
		table, column string
		want          vocab.List
	}{
		{"wine", "wine_type", vocab.WineTypes},
		{"wine", "category", vocab.Categories},
		{"wine", "colour", vocab.Colours},
		{"wine", "subtype", vocab.Subtypes},
		{"wine", "barrel_source", vocab.AgingSources},
		{"wine", "bottle_source", vocab.AgingSources},
		{"wine", "pdo_region_source", vocab.RegionSources},
		{"wine", "location_source", vocab.PinSources},
		{"wine_pairing", "category", vocab.FoodCategories},
		{"wine_pairing", "strength", vocab.PairingStrengths},
		{"photo", "kind", vocab.PhotoKinds},
	}
	for _, c := range cases {
		var sqlText string
		if err := d.QueryRow(`SELECT sql FROM sqlite_master WHERE type = 'table' AND name = ?`, c.table).Scan(&sqlText); err != nil {
			t.Fatalf("%s: %v", c.table, err)
		}
		got := checkList(t, sqlText, c.table, c.column)
		if !reflect.DeepEqual(got, c.want.Codes()) {
			t.Errorf("%s.%s CHECK = %v, vocab = %v", c.table, c.column, got, c.want.Codes())
		}
	}
}
