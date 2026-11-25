package views

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/a-h/templ"

	"github.com/KaloyanTanev/izba/internal/geo"
	"github.com/KaloyanTanev/izba/internal/racks"
	"github.com/KaloyanTanev/izba/internal/vocab"
	"github.com/KaloyanTanev/izba/internal/wines"
)

// SiteName is the cellar's name in the menu, the top bar and the tab title
// (CELLAR_NAME); NewServer sets it.
var SiteName = "Izba"

var (
	categories = options(vocab.Categories)
	ageSources = options(vocab.AgingSources)
	scale      = Opt("1", "2", "3", "4", "5")
)

func options(l vocab.List) []Option {
	out := make([]Option, len(l))
	for i, e := range l {
		out[i] = Option{e.Code, e.Label}
	}
	return out
}

// formStyle is the form's WineStyles pick; still when none is posted yet.
func formStyle(f FormPage) string {
	if v := f.Val("style"); v != "" {
		return v
	}
	return "still"
}

// formType is the wine type the form's colour and style make, or "".
func formType(f FormPage) string { return vocab.TypeOf(formStyle(f), f.Val("colour")) }

// subtypeAttrs tie a subtype chip to the style (and, for still rosé, the
// colour) that offers it.
func subtypeAttrs(wineType, subtype string) templ.Attributes {
	a := templ.Attributes{"data-style": vocab.StyleOf(wineType)}
	if subtype == vocab.DefaultSubtype(wineType) {
		a["data-default"] = "" // form.ts picks it when nothing is
	}
	if vocab.StyleOf(wineType) == "still" {
		if c := vocab.ResolvedColour(wineType, ""); c != nil {
			a["data-colour"] = *c
		}
	}
	return a
}

// slotsValue is the posted slots JSON kept across a failed save, else "[]".
func slotsValue(f FormPage) string {
	if v := f.Val("slots"); v != "" {
		return v
	}
	return "[]"
}

func foodLabel(c string) string { return vocab.FoodCategories.Label(c) }

// newWineryPlace is " (Address)" for the create-winery label, or the country
// name when there is no address.
func newWineryPlace(w NewWineryView) string {
	switch {
	case w.Address != "":
		return " (" + w.Address + ")"
	case w.Country != "":
		return " (" + w.Country + ")"
	}
	return ""
}

func optionLabel(opts []Option, value string) string {
	for _, o := range opts {
		if o.Value == value {
			return o.Label
		}
	}
	return ""
}

// typeLine is "White · Dessert · Ice wine · Sweet" for the panel header.
func typeLine(w wines.Wine) string {
	parts := []string{}
	if l := vocab.TypeName(w.WineType, w.Colour, w.Subtype); l != "" {
		parts = append(parts, l)
	}
	if l := optionLabel(categories, w.Category); l != "" {
		parts = append(parts, l)
	}
	return strings.Join(parts, " · ")
}

func regionSourceNote(source string) string { return vocab.RegionSources.Label(source) }

func agingSourceLabel(source string) string {
	if l := vocab.AgingSources.Label(source); l != "" {
		return " (" + strings.ToLower(l) + ")"
	}
	return ""
}

func countryLine(code string) string {
	if c, ok := geo.Country(code); ok {
		return c.Flag + " " + c.Name
	}
	return code
}

func euro(cents int64) string { return fmt.Sprintf("€%.2f", float64(cents)/100) }

func itoa(n int) string { return strconv.Itoa(n) }

func idStr(id int64) string { return strconv.FormatInt(id, 10) }

func sizeLabel(l float64) string { return strconv.FormatFloat(l, 'f', -1, 64) + " L" }

// tempRange is "14–17 °C" for the serving temperature, or one end alone.
func tempRange(lo, hi *int) string {
	switch {
	case lo != nil && hi != nil:
		return fmt.Sprintf("%d–%d °C", *lo, *hi)
	case lo != nil:
		return fmt.Sprintf("from %d °C", *lo)
	case hi != nil:
		return fmt.Sprintf("up to %d °C", *hi)
	}
	return ""
}

func drinkWindow(from, until *int) string {
	switch {
	case from != nil && until != nil:
		return fmt.Sprintf("%d–%d", *from, *until)
	case from != nil:
		return fmt.Sprintf("from %d", *from)
	case until != nil:
		return fmt.Sprintf("until %d", *until)
	}
	return ""
}

func monthsLabel(months *int, source string) string {
	if months == nil {
		return ""
	}
	return fmt.Sprintf("%d months%s", *months, agingSourceLabel(source))
}

func scaleLabel(n *int) string {
	if n == nil {
		return ""
	}
	return fmt.Sprintf("%d / 5", *n)
}

func foodLabels(keys []string) []string {
	out := make([]string, len(keys))
	for i, k := range keys {
		out[i] = foodLabel(k)
	}
	return out
}

func photoKinds(w wines.Wine) []PhotoView {
	var out []PhotoView
	for _, k := range vocab.PhotoKinds {
		if p, ok := w.Photos[k.Code]; ok {
			out = append(out, PhotoView{Kind: k.Code, Label: k.Label, URL: p.URL})
		}
	}
	return out
}

func slotLabel(b wines.Bottle) string {
	return fmt.Sprintf("%s · row %d · slot %d", b.RackName, b.Row, b.Col)
}

func sweetness(w wines.Wine) *int { return vocab.SweetnessLevel(w.Category) }

func fmtFloat(f float64) string { return strconv.FormatFloat(f, 'f', -1, 64) }

func plural(n int, one, many string) string {
	if n == 1 {
		return fmt.Sprintf("%d %s", n, one)
	}
	return fmt.Sprintf("%d %s", n, many)
}

// cellarStats is the line under the Cellar title.
func cellarStats(p racks.CellarPayload) string {
	bottles, slots := 0, 0
	for _, r := range p.Racks {
		bottles += len(r.Bottles)
		slots += r.Capacity()
	}
	return plural(bottles, "BOTTLE", "BOTTLES") + " · " + plural(len(p.Racks), "RACK", "RACKS") + " · " + plural(slots, "SLOT", "SLOTS")
}

// rackCaption is "location · n of m · R rows × C[, staggered]" under a rack's name.
func rackCaption(r racks.RackPayload) string {
	out := ""
	if r.Location != "" {
		out = r.Location + " · "
	}
	shape := fmt.Sprintf("%d rows × %d", r.Rows, r.Columns)
	if r.Staggered {
		shape += ", staggered"
	}
	return fmt.Sprintf("%s%d of %d · %s", out, len(r.Bottles), r.Capacity(), shape)
}

// photoTileLabel names a photo tile on the wine form.
func photoTileLabel(kind, fallback string) string {
	switch kind {
	case "FR":
		return "Front"
	case "BA":
		return "Back"
	case "LF":
		return "Front label (close-up)"
	case "LB":
		return "Back label (close-up)"
	}
	return fallback
}

func pairingClass(v string) string {
	switch v {
	case "good":
		return "pairing-chip--good"
	case "great":
		return "pairing-chip--great"
	}
	return ""
}

func pairingMark(v string) string {
	if v == "good" || v == "great" {
		return v
	}
	return ""
}

func pairingPressed(v string) string {
	if v == "good" || v == "great" {
		return "true"
	}
	return "false"
}

func pairingAria(label, v string) string {
	if v == "good" || v == "great" {
		return label + ": " + v
	}
	return label + ": not set"
}
