// Package vocab holds the closed vocabularies of a wine (types, sweetness,
// colours, ...) once, as ordered code/label lists. Everything that offers,
// validates or labels one of them uses these lists; the schema's CHECK
// constraints must match them (vocab_test.go in internal/db).
package vocab

import "strings"

// Entry is one allowed value: the code stored in the database and its label.
type Entry struct{ Code, Label string }

// FoodGroup is a named set of food category codes.
type FoodGroup struct {
	Code  string   `json:"code"`
	Label string   `json:"label"`
	Foods []string `json:"foods"`
}

// List is an ordered vocabulary.
type List []Entry

// Codes are the stored values, in order.
func (l List) Codes() []string {
	out := make([]string, len(l))
	for i, e := range l {
		out[i] = e.Code
	}
	return out
}

// Has reports whether code is allowed.
func (l List) Has(code string) bool {
	for _, e := range l {
		if e.Code == code {
			return true
		}
	}
	return false
}

// Label is the label of code, or "" when it is not in the list.
func (l List) Label(code string) string {
	for _, e := range l {
		if e.Code == code {
			return e.Label
		}
	}
	return ""
}

var (
	WineTypes = List{
		{"WH", "White"}, {"RE", "Red"}, {"RO", "Rosé"}, {"SP", "Sparkling"}, {"DE", "Dessert"},
		{"FO", "Fortified"}, {"OR", "Orange"}, {"FW", "Federweisser"}, {"FR", "Federroter"},
	}
	// Categories is the sweetness of a wine; empty is also valid (unknown).
	Categories = List{
		{"DR", "Dry"}, {"SD", "Semi-dry"}, {"MS", "Semi-sweet"}, {"SW", "Sweet"}, {"FH", "Feinherb"},
	}
	Colours      = List{{"red", "Red"}, {"white", "White"}, {"rose", "Rosé"}, {"orange", "Orange"}}
	AgingSources = List{{"label", "From label"}, {"designation", "Legal minimum"}, {"assumed", "Assumed"}}
	// FoodCategories are the pairing keys in display order.
	FoodCategories = List{
		{"beef", "Beef"}, {"lamb", "Lamb"}, {"veal", "Veal"}, {"pork", "Pork"}, {"game", "Game"},
		{"poultry", "Poultry"}, {"cured_meat", "Cured meat"}, {"pasta", "Pasta"}, {"mushrooms", "Mushrooms"},
		{"vegetarian", "Vegetarian"}, {"spicy", "Spicy food"}, {"shellfish", "Shellfish"},
		{"lean_fish", "Lean fish"}, {"rich_fish", "Rich fish"}, {"hard_cheese", "Hard cheese"},
		{"soft_cheese", "Soft cheese"}, {"goat_cheese", "Goat cheese"}, {"blue_cheese", "Blue cheese"},
		{"aperitif", "Aperitif"}, {"sweet_desserts", "Sweet desserts"}, {"fruity_desserts", "Fruity desserts"},
	}
	// FoodGroups gather the food categories for the Cellar's food filter;
	// every category is in exactly one group.
	FoodGroups = []FoodGroup{
		{"meat", "Meat", []string{"beef", "lamb", "veal", "pork", "game", "poultry", "cured_meat"}},
		{"fish", "Fish", []string{"shellfish", "lean_fish", "rich_fish"}},
		{"cheese", "Cheese", []string{"hard_cheese", "soft_cheese", "goat_cheese", "blue_cheese"}},
		{"veg_pasta", "Veg & pasta", []string{"pasta", "mushrooms", "vegetarian", "spicy"}},
		{"aperitif_dessert", "Aperitif & dessert", []string{"aperitif", "sweet_desserts", "fruity_desserts"}},
	}
	// Subtypes say how a sparkling, still rosé or dessert wine was made (see
	// TypeSubtypes); empty is also valid (none or unknown).
	Subtypes = List{
		{"traditional", "Traditional method"}, {"tank", "Tank method"}, {"petnat", "Pét-nat"},
		{"classic", "Classic"}, {"clairet", "Clairet"},
		{"late_harvest", "Late harvest"}, {"ice_wine", "Ice wine"}, {"dried_grape", "Dried grape"},
	}
	// TypeSubtypes are the subtypes each wine type offers, by type code; every
	// subtype belongs to exactly one type, and types not listed have none. The
	// wine form requires one for a type that has them.
	TypeSubtypes = map[string][]string{
		"SP": {"traditional", "tank", "petnat"},
		"RO": {"classic", "clairet"},
		"DE": {"late_harvest", "ice_wine", "dried_grape"},
	}
	// WineStyles are the second half of the wine form's Type, next to the
	// colour: a wine is a colour plus one style (see TypeOf).
	WineStyles = List{
		{"still", "Still"}, {"sparkling", "Sparkling"}, {"dessert", "Dessert"},
		{"fortified", "Fortified"}, {"feder", "Federwein"},
	}
	PairingStrengths = List{{"great", "Great"}, {"good", "Good"}}
	PhotoKinds       = List{{"FR", "Front"}, {"BA", "Back"}, {"LF", "Label front"}, {"LB", "Label back"}}
	// RegionSources say where a wine's PDO region came from.
	RegionSources = List{{"label", "From the label"}, {"winery", "By winery location"}, {"manual", "Set by hand"}}
	// PinSources say where a wine's map pin came from.
	PinSources = List{{"ai", "From the label"}, {"winery", "Winery location"}, {"region", "Region"}, {"manual", "Set by hand"}}
	// TypeChips are the colour/style filter chips of the rack page.
	TypeChips = List{
		{"red", "Red"}, {"white", "White"}, {"rose", "Rosé"}, {"orange", "Orange"},
		{"sparkling", "Sparkling"}, {"dessert", "Dessert"}, {"fortified", "Fortified"},
	}
	// SweetnessChips are the sweetness filter chips of the Cellar page.
	SweetnessChips = List{{"dry", "Dry"}, {"semi_dry", "Semi-dry"}, {"semi_sweet", "Semi-sweet"}, {"sweet", "Sweet"}}
)

// SubtypesOf is the subtypes of a wine type, in order; empty when it has none.
// DefaultSubtype is the subtype a wine of the type has unless said otherwise:
// a rosé that isn't a clairet is a classic one. "" when the type has none.
func DefaultSubtype(wineType string) string {
	if wineType == "RO" {
		return "classic"
	}
	return ""
}

func SubtypesOf(wineType string) List {
	out := List{}
	for _, code := range TypeSubtypes[wineType] {
		out = append(out, Entry{code, Subtypes.Label(code)})
	}
	return out
}

// TypeChipSubtypes are the follow-up chips of each type chip on the Cellar
// page; chips not listed have none.
func TypeChipSubtypes() map[string]List {
	return map[string]List{
		"rose":      SubtypesOf("RO"),
		"sparkling": SubtypesOf("SP"),
		"dessert":   SubtypesOf("DE"),
	}
}

// TypeOf is the wine type of a colour and a style from WineStyles, or ""
// when they don't make one (no colour, or a rosé or orange Federwein).
func TypeOf(style, colour string) string {
	if !Colours.Has(colour) {
		return ""
	}
	switch style {
	case "still":
		return map[string]string{"red": "RE", "white": "WH", "rose": "RO", "orange": "OR"}[colour]
	case "sparkling":
		return "SP"
	case "dessert":
		return "DE"
	case "fortified":
		return "FO"
	case "feder":
		return map[string]string{"white": "FW", "red": "FR"}[colour]
	}
	return ""
}

// StyleOf is the WineStyles code of a wine type; "" when the type is unknown.
func StyleOf(wineType string) string {
	switch wineType {
	case "RE", "WH", "RO", "OR":
		return "still"
	case "SP":
		return "sparkling"
	case "DE":
		return "dessert"
	case "FO":
		return "fortified"
	case "FW", "FR":
		return "feder"
	}
	return ""
}

// TypeName is a wine's type for display: "White · Dessert · Ice wine". The
// colour leads only for the types that don't imply one.
func TypeName(wineType, colour, subtype string) string {
	parts := []string{}
	if StyleOf(wineType) != "still" && StyleOf(wineType) != "feder" {
		if l := Colours.Label(colour); l != "" {
			parts = append(parts, l)
		}
	}
	for _, l := range []string{WineTypes.Label(wineType), Subtypes.Label(subtype)} {
		if l != "" {
			parts = append(parts, l)
		}
	}
	return strings.Join(parts, " · ")
}

// TypeLabel is TypeName plus the sweetness when the wine isn't dry:
// "White · Semi-sweet". Dry and unknown sweetness add nothing.
func TypeLabel(wineType, colour, subtype, category string) string {
	name := TypeName(wineType, colour, subtype)
	if category == "" || category == "DR" {
		return name
	}
	if name == "" {
		return Categories.Label(category)
	}
	return name + " · " + Categories.Label(category)
}

// SweetnessChip is the sweetness chip a wine category falls under; feinherb
// counts as semi-dry. "" when unknown.
func SweetnessChip(category string) string {
	return map[string]string{"DR": "dry", "SD": "semi_dry", "FH": "semi_dry", "MS": "semi_sweet", "SW": "sweet"}[category]
}

var sweetnessLevels = map[string]int{"DR": 1, "FH": 2, "SD": 2, "MS": 3, "SW": 5}

// SweetnessLevel is the 1-5 sweetness of a wine category, or nil when unknown.
func SweetnessLevel(category string) *int {
	if n, ok := sweetnessLevels[category]; ok {
		return &n
	}
	return nil
}

// ResolvedColour is the colour a wine type implies; sparkling, dessert and
// fortified wines use the colour field. Nil when unknown.
func ResolvedColour(wineType, colour string) *string {
	var c string
	switch wineType {
	case "RE", "FR":
		c = "red"
	case "WH", "FW":
		c = "white"
	case "RO":
		c = "rose"
	case "OR":
		c = "orange"
	case "SP", "DE", "FO":
		c = colour
	}
	if c == "" {
		return nil
	}
	return &c
}

// Styles are the style chips a wine matches.
func Styles(wineType, category string) []string {
	switch wineType {
	case "SP":
		return []string{"sparkling"}
	case "DE":
		return []string{"dessert"}
	case "FO":
		if category == "MS" || category == "SW" {
			return []string{"fortified", "dessert"}
		}
		return []string{"fortified"}
	}
	return []string{"still"}
}

// Wire is the lowercase ASCII name of a label ("Rosé" -> "rose"), the form
// the scan tool schema offers the model.
func Wire(label string) string {
	return strings.NewReplacer("é", "e").Replace(strings.ToLower(label))
}
