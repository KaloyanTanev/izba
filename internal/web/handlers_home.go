package web

import (
	"cmp"
	"errors"
	"fmt"
	"net/http"
	"strconv"

	"github.com/KaloyanTanev/izba/internal/geo"
	"github.com/KaloyanTanev/izba/internal/photos"
	"github.com/KaloyanTanev/izba/internal/vocab"
	"github.com/KaloyanTanev/izba/internal/web/views"
	"github.com/KaloyanTanev/izba/internal/wines"
)

func (s *server) homeRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /{$}", s.menu)
	mux.HandleFunc("GET /map", s.home)
	mux.HandleFunc("GET /wines.json", s.winesJSON)
}

// menu is the start page. Old map links (/?wine=5&add=1) keep working: any
// query string sends the visitor on to /map.
func (s *server) menu(w http.ResponseWriter, r *http.Request) {
	if r.URL.RawQuery != "" {
		http.Redirect(w, r, "/map?"+r.URL.RawQuery, http.StatusFound)
		return
	}
	wines, available, err := s.Wines.Counts(r.Context())
	if err != nil {
		serverError(w, r, err)
		return
	}
	render(w, r, http.StatusOK, views.Menu(views.Page{Title: "Menu"}, wines, available))
}

func (s *server) home(w http.ResponseWriter, r *http.Request) {
	render(w, r, http.StatusOK, views.Home(views.HomePage{
		Page: views.Page{
			Title:   "Map",
			Active:  "map",
			Styles:  []string{"map.css"},
			Scripts: []string{"map.js"},
		},
		MapStyle: s.Cfg.MapStyleURL,
	}))
}

// mapWine is one entry of /wines.json. Colour is null when unknown, and an
// unknown colour never matches an active filter in map.ts.
type mapWine struct {
	ID          int64       `json:"id"`
	Name        string      `json:"name"`
	Year        *int        `json:"year"`
	Country     string      `json:"country"`
	CountryName string      `json:"countryName"`
	Flag        string      `json:"flag"`
	RegionName  string      `json:"regionName"`
	TypeKey     string      `json:"typeKey"`
	TypeLabel   string      `json:"typeLabel"`
	Colour      *string     `json:"colour"`
	Styles      []string    `json:"styles"`
	Producer    string      `json:"producer"`
	Grapes      []string    `json:"grapes"`
	Bottles     int         `json:"bottles"`
	Slots       []string    `json:"slots"`
	Finished    bool        `json:"finished"`
	Thumb       string      `json:"thumb"`
	Pin         *[2]float64 `json:"pin"`
}

// typeKey is the one word a pin and a row are labelled with: the style for
// sparkling, dessert and fortified wines, else the colour, else "unknown".
func typeKey(wineType string, colour *string, styles []string) string {
	switch wineType {
	case "SP", "DE", "FO":
		return styles[0]
	}
	if colour != nil {
		return *colour
	}
	return "unknown"
}

func toMapWine(w wines.Wine) mapWine {
	colour := vocab.ResolvedColour(w.WineType, w.Colour)
	styles := vocab.Styles(w.WineType, w.Category)
	m := mapWine{
		ID: w.ID, Name: w.Name, Year: w.Year, Country: w.Country, CountryName: w.Country,
		TypeKey: typeKey(w.WineType, colour, styles), Colour: colour, Styles: styles,
		TypeLabel: vocab.TypeLabel(w.WineType, w.Colour, w.Subtype, w.Category),
		Grapes:    nonNil(w.Grapes), Bottles: len(w.Bottles), Slots: []string{}, Finished: len(w.Bottles) == 0,
	}
	if c, ok := geo.Country(w.Country); ok {
		m.CountryName, m.Flag = c.Name, c.Flag
	}
	switch {
	case w.PDORegion != nil:
		m.RegionName = w.PDORegion.String()
	default:
		m.RegionName = w.Region
	}
	if w.Winery != nil {
		m.Producer = w.Winery.Name
	}
	for _, b := range w.Bottles {
		m.Slots = append(m.Slots, fmt.Sprintf("%s · r%d · s%d", b.RackName, b.Row, b.Col))
	}
	byKind := map[string]string{}
	for kind, p := range w.Photos {
		byKind[kind] = cmp.Or(p.ThumbURL, p.URL)
	}
	m.Thumb = photos.PickThumb(byKind)
	if w.Pin != nil {
		m.Pin = &[2]float64{w.Pin.Lon, w.Pin.Lat}
	}
	return m
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

func (s *server) winesJSON(w http.ResponseWriter, r *http.Request) {
	list, err := s.Wines.List(r.Context())
	if err != nil {
		serverError(w, r, err)
		return
	}
	out := make([]mapWine, len(list))
	for i, wine := range list {
		out[i] = toMapWine(wine)
	}
	writeJSON(w, http.StatusOK, map[string]any{"wines": out})
}

// panel serves the wine panel fragment. add=1 opens the Add bottles section
// and slot_error is shown in it (the wine form redirects here when it could
// not place the bottles).
func (s *server) panel(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r, "id")
	if !ok {
		http.NotFound(w, r)
		return
	}
	wine, err := s.Wines.Get(r.Context(), id)
	if errors.Is(err, wines.ErrNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		serverError(w, r, err)
		return
	}
	p := views.PanelData{
		Wine: wine, OpenAdd: r.URL.Query().Get("add") == "1", SlotError: r.URL.Query().Get("slot_error"),
		WineID: strconv.FormatInt(id, 10),
	}
	b, err := s.Racks.PickerJSON(r.Context())
	if err != nil {
		serverError(w, r, err)
		return
	}
	p.RacksJSON = string(b)
	w.Header().Set("Cache-Control", "no-store")
	render(w, r, http.StatusOK, views.Panel(p))
}
