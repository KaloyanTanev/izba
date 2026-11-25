package wineries

import "testing"

func TestNormalizeProducerName(t *testing.T) {
	tests := []struct{ name, in, want string }{
		{"legal forms and case", "AHINORA WINES Ltd.", "ahinora wines"},
		{"plain", "Ahinora Wines", "ahinora wines"},
		{"cyrillic", "АХИНОРА УАЙНС ЕООД", "ahinora uayns"},
		{"accents and punctuation", "Château Haut-Gléon SAS", "chateau haut gleon"},
		{"dotted legal form", "Cantina Rossi S.p.A.", "cantina rossi"},
		{"cyrillic legal form", "Вила ЕООД", "vila"},
		{"only legal forms kept", "Co", "co"},
		{"empty", "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := NormalizeProducerName(tt.in); got != tt.want {
				t.Errorf("NormalizeProducerName(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestNormalizeProducerNameCasefold(t *testing.T) {
	if a, b := NormalizeProducerName("Weingut Groß"), NormalizeProducerName("Weingut Gross"); a != b {
		t.Errorf("%q != %q", a, b)
	}
}
