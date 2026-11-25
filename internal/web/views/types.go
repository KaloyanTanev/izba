// Package views holds the templ pages.
package views

import (
	"slices"
	"strings"

	"github.com/KaloyanTanev/izba/internal/racks"
	"github.com/KaloyanTanev/izba/internal/wines"
)

// Page is what the layout needs; Styles and Scripts are paths under /static/dist/.
type Page struct {
	Title string
	// Active marks the top bar tab ("map", "cellar", "add"); "" hides the bar.
	Active  string
	Styles  []string
	Scripts []string
}

// Option is one <option> of a select.
type Option struct{ Value, Label string }

// PhotoView is one photo slot in the form.
type PhotoView struct {
	Kind, Label string
	URL         string // current image (saved photo or scan preview), "" for none
}

// FormPage is everything the wine form renders.
type FormPage struct {
	Page
	Action string
	Edit   bool
	// V holds single values by field name, L multi values (grapes, ...).
	V      map[string]string
	L      map[string][]string
	Errors map[string]string
	// Banner is a form-level error; DuplicateID links to the clashing wine.
	Banner      string
	DuplicateID int64

	Lookups   map[string][]Option // grapes, attributes, food_pairings, sources, vineyards, region, appellation
	Sizes     []Option
	Countries []Option
	Wineries  []Option
	PDO       []Option
	// PDOCountries lists the countries that have PDO regions, space separated.
	PDOCountries string
	MapStyle     string

	ScanToken string
	Photos    []PhotoView
	// NewWinery is set when the scan proposed a winery that does not exist yet.
	NewWinery NewWineryView
	// RacksJSON is the slot picker data; "" hides the Bottles section.
	RacksJSON string
}

// NewWineryView describes the "Create winery" checkbox.
type NewWineryView struct {
	Name, Address, Country string
	Show, Checked          bool
}

// Val returns the single value of a field.
func (f FormPage) Val(name string) string { return f.V[name] }

// Err returns the error text of a field.
func (f FormPage) Err(name string) string { return f.Errors[name] }

// sectionFields are the form fields of each collapsible section of the wine
// form, so a re-render can open the sections that hold an error.
var sectionFields = map[string][]string{
	"details":         {"name", "wine_type", "colour", "style", "subtype", "category", "country", "size", "grapes", "attributes", "year", "abv"},
	"characteristics": {"body", "acidity", "tannin", "barrel_months", "barrel_source", "bottle_months", "bottle_source"},
	"origin":          {"winery", "new_winery_name", "pdo_region", "region", "vineyards", "appellation", "location"},
	"purchase":        {"sources", "price"},
	"pairing":         {"pairings", "food_pairings", "serving_temp_min", "serving_temp_max", "decant_minutes", "drink_from", "drink_until", "drink_by", "rating", "tasting_notes", "comment"},
	"photos":          {"photos"}, // and every photo_<kind>
	"bottles":         {"rack", "slots"},
}

// Open reports whether a section of the wine form is rendered open: the first
// one always, the others when one of their fields has an error.
func (f FormPage) Open(section string) bool {
	if section == "details" {
		return true
	}
	for _, name := range sectionFields[section] {
		if f.Errors[name] != "" {
			return true
		}
	}
	if section == "photos" {
		for name := range f.Errors {
			if strings.HasPrefix(name, "photo_") {
				return true
			}
		}
	}
	return false
}

// Has reports whether a multi field has the value.
func (f FormPage) Has(name, v string) bool { return slices.Contains(f.L[name], v) }

// Opt builds options whose label equals the value.
func Opt(values ...string) []Option {
	out := make([]Option, len(values))
	for i, v := range values {
		out[i] = Option{v, v}
	}
	return out
}

// ScanPage is the upload and polling pages of the scan flow.
type ScanPage struct {
	Page
	Error string
	// Token is set on the polling and existing-match pages.
	Token string
	// Stage is the status text for the polling page.
	Stage string
	// Existing wine for the match page.
	ExistingID   int64
	ExistingName string
}

// ChoosePage is /wines/new.
type ChoosePage struct {
	Page
	ScanEnabled bool
}

// CellarPage is /cellar. The payload is embedded as JSON for cellar.ts.
type CellarPage struct {
	Page
	Payload racks.CellarPayload
	Banner  string
}

// RackFormPage is the create and edit form of a rack.
type RackFormPage struct {
	Page
	Action string
	Edit   bool
	V      map[string]string
	Errors map[string]string
	Banner string
}

// ToastView is the fragment shown after drinking, removing or undoing.
type ToastView struct {
	Message string
	// UndoURL is the POST target of the Undo button; "" for no button.
	UndoURL string
	Error   bool
}

// HomePage is the map page.
type HomePage struct {
	Page
	MapStyle string
}

// PanelData is the wine panel fragment.
type PanelData struct {
	Wine   wines.Wine
	WineID string
	// OpenAdd opens the Add bottles section; SlotError is shown inside it.
	OpenAdd   bool
	SlotError string
	// RacksJSON is the slot picker data; "" hides Add bottles.
	RacksJSON string
}
