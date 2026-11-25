package geo

import (
	"sort"
	"strings"
)

// CountryInfo describes an ISO 3166-1 alpha-2 country.
type CountryInfo struct {
	Name     string
	Flag     string // flag emoji
	Centroid Point
}

// Country looks up an ISO2 code, case- and space-insensitively.
func Country(iso2 string) (CountryInfo, bool) {
	code := strings.ToUpper(strings.TrimSpace(iso2))
	info, ok := countries[code]
	if !ok {
		return CountryInfo{}, false
	}
	info.Flag = flag(code)
	return info, true
}

// flag builds the emoji from two regional-indicator letters.
func flag(code string) string {
	out := make([]rune, 0, 2)
	for _, r := range code {
		out = append(out, 0x1F1E6+r-'A')
	}
	return string(out)
}

// CountryCodes lists every known ISO2 code, sorted.
func CountryCodes() []string {
	codes := make([]string, 0, len(countries))
	for c := range countries {
		codes = append(codes, c)
	}
	sort.Strings(codes)
	return codes
}
