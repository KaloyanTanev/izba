package translit

import "testing"

func TestToLatin(t *testing.T) {
	tests := []struct{ source, want string }{
		{"Враца", "Vratsa"},
		{"Плевен", "Pleven"},
		{"Лясковец", "Lyaskovets"},
		{"Долината на Струма", "Dolinata na Struma"},
		{"София", "Sofia"},
		{"АХИНОРА УАЙНС", "AHINORA UAYNS"},
		{"Жеравна", "Zheravna"},
		{"ЩИТ", "SHTIT"},
		{"Σαντορίνη", "Santorini"},
		{"Νεμέα", "Nemea"},
		{"Μπουτάρη", "Boutari"},
		{"Αύρα", "Avra"},
		{"Ευρώπη", "Evropi"},
		{"Dealu Mare", "Dealu Mare"},
		{"Târnave", "Târnave"},
		// Added beyond REF.
		{"Νάουσα", "Naousa"},
		{"Σαντορίνη", "Santorini"},
		{"Μαντινεία", "Mantineia"},
		{"СОФИЯ", "SOFIA"},
		{"", ""},
		{"Вила-ЕООД 2020", "Vila-EOOD 2020"},
		// NFD input (decomposed accents) is NFC-normalised first.
		{"\u039d\u03b5\u03bc\u03b5\u0301\u03b1", "Nemea"},
		{"Ta\u0302rnave", "T\u00e2rnave"},
		{"\u0418\u0306", "Y"}, // и + combining breve composes to Й
	}
	for _, tt := range tests {
		if got := ToLatin(tt.source); got != tt.want {
			t.Errorf("ToLatin(%q) = %q, want %q", tt.source, got, tt.want)
		}
	}
}
