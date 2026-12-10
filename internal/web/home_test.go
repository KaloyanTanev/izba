package web

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/KaloyanTanev/izba/internal/geo"
	"github.com/KaloyanTanev/izba/internal/racks"
	"github.com/KaloyanTanev/izba/internal/wines"
)

type jsonWine struct {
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

// homeFixture creates four wines (winery pin, region only, country only,
// country XX) plus a rack, and puts bottles in the first wine.
func homeFixture(t *testing.T, e *testEnv) (byName map[string]int64, rackID int64) {
	t.Helper()
	ctx := context.Background()
	var vratsa int64
	for _, r := range e.deps.Regions.All() {
		if r.Country == "BG" && r.Name == "Vratsa" {
			vratsa = r.ID
		}
	}
	if vratsa == 0 {
		t.Fatal("no Vratsa region")
	}
	mk := func(in wines.Input) int64 {
		t.Helper()
		in.SizeLiters = 0.75
		id, err := e.deps.Wines.Create(ctx, in)
		if err != nil {
			t.Fatalf("create %s: %v", in.Name, err)
		}
		return id
	}
	byName = map[string]int64{
		"Pinned": mk(wines.Input{
			Name: "Pinned", WineType: "RE", Category: "DR", Country: "BG",
			Location: &geo.Point{Lon: 24.5, Lat: 43.5}, LocationSource: "manual",
			PDORegionID: &vratsa, PDORegionSource: "label", Grapes: []string{"Mavrud"},
			NewWineryName: "Ahinora", NewWineryAddress: "Selanovtsi",
		}),
		"RegionOnly": mk(wines.Input{
			Name: "RegionOnly", WineType: "WH", Category: "MS", Country: "BG",
			PDORegionID: &vratsa, PDORegionSource: "manual",
		}),
		"CountryOnly": mk(wines.Input{Name: "CountryOnly", WineType: "SP", Category: "DR", Country: "FR", Colour: "white"}),
		"Nowhere":     mk(wines.Input{Name: "Nowhere", WineType: "RO", Category: "DR", Country: "BG"}),
	}
	// The form only accepts known countries; legacy data can hold others.
	if _, err := e.deps.DB.Exec(`UPDATE wine SET country = 'XX' WHERE id = ?`, byName["Nowhere"]); err != nil {
		t.Fatal(err)
	}
	rackID, err := e.deps.Racks.CreateRack(ctx, racks.RackInput{Name: "Rack A", Rows: 2, Columns: 3})
	if err != nil {
		t.Fatal(err)
	}
	err = e.deps.Racks.AddBottles(ctx, byName["Pinned"], rackID, []Slot{{Row: 1, Col: 1}, {Row: 2, Col: 3}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	return byName, rackID
}

func winesJSON(t *testing.T, e *testEnv) map[string]jsonWine {
	t.Helper()
	rec := e.get("/wines.json")
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		t.Errorf("content type %q", ct)
	}
	var body struct {
		Wines []jsonWine `json:"wines"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	out := map[string]jsonWine{}
	for _, w := range body.Wines {
		out[w.Name] = w
	}
	return out
}

func TestWinesJSONPins(t *testing.T) {
	e := newTestEnv(t, false)
	homeFixture(t, e)
	got := winesJSON(t, e)
	if len(got) != 4 {
		t.Fatalf("want 4 wines, got %d", len(got))
	}
	if p := got["Pinned"].Pin; p == nil || *p != [2]float64{24.5, 43.5} {
		t.Errorf("Pinned pin = %v", p)
	}
	var vratsaPoint geo.Point
	for _, r := range e.deps.Regions.All() {
		if r.Country == "BG" && r.Name == "Vratsa" {
			vratsaPoint = r.Point
		}
	}
	if p := got["RegionOnly"].Pin; p == nil || *p != [2]float64{vratsaPoint.Lon, vratsaPoint.Lat} {
		t.Errorf("RegionOnly pin = %v, want %v", p, vratsaPoint)
	}
	fr, _ := geo.Country("FR")
	if p := got["CountryOnly"].Pin; p == nil || *p != [2]float64{fr.Centroid.Lon, fr.Centroid.Lat} {
		t.Errorf("CountryOnly pin = %v, want %v", p, fr.Centroid)
	}
	if got["Nowhere"].Pin != nil {
		t.Errorf("Nowhere pin = %v, want null", got["Nowhere"].Pin)
	}
}

func TestWinesJSONFieldsAndFinished(t *testing.T) {
	e := newTestEnv(t, false)
	homeFixture(t, e)
	got := winesJSON(t, e)

	p := got["Pinned"]
	if p.Finished || p.Bottles != 2 {
		t.Errorf("Pinned finished=%v bottles=%d", p.Finished, p.Bottles)
	}
	if len(p.Slots) != 2 || p.Slots[0] != "Rack A · r1 · s1" || p.Slots[1] != "Rack A · r2 · s3" {
		t.Errorf("slots = %v", p.Slots)
	}
	if p.TypeKey != "red" || p.Colour == nil || *p.Colour != "red" {
		t.Errorf("typeKey=%q colour=%v", p.TypeKey, p.Colour)
	}
	if p.CountryName != "Bulgaria" || p.Flag == "" || p.Producer != "Ahinora" || len(p.Grapes) != 1 {
		t.Errorf("bad fields: %+v", p)
	}
	if p.RegionName != "Vratsa (Враца)" {
		t.Errorf("regionName = %q", p.RegionName)
	}

	if p.TypeLabel != "Red" || got["RegionOnly"].TypeLabel != "White · Semi-sweet" {
		t.Errorf("typeLabel: Pinned %q, RegionOnly %q", p.TypeLabel, got["RegionOnly"].TypeLabel)
	}
	if !got["RegionOnly"].Finished || got["RegionOnly"].Bottles != 0 {
		t.Errorf("a wine with no bottles must be finished: %+v", got["RegionOnly"])
	}
	s := got["CountryOnly"]
	if s.TypeKey != "sparkling" || s.Colour == nil || *s.Colour != "white" || len(s.Styles) != 1 || s.Styles[0] != "sparkling" {
		t.Errorf("sparkling: typeKey=%q colour=%v styles=%v", s.TypeKey, s.Colour, s.Styles)
	}
	if n := got["Nowhere"]; n.Colour == nil || *n.Colour != "rose" || n.CountryName != "XX" || n.Flag != "" {
		t.Errorf("Nowhere: %+v", n)
	}
}

func TestWinesJSONEmpty(t *testing.T) {
	e := newTestEnv(t, false)
	rec := e.get("/wines.json")
	if strings.TrimSpace(rec.Body.String()) != `{"wines":[]}` {
		t.Errorf("body = %q", rec.Body.String())
	}
}

func TestPanel(t *testing.T) {
	e := newTestEnv(t, false)
	ids, rackID := homeFixture(t, e)
	rec := e.get("/wines/" + itoa(ids["Pinned"]) + "/panel")
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}
	body := rec.Body.String()
	if strings.Contains(body, "<html") {
		t.Error("panel must be a fragment")
	}
	var reg string
	for _, r := range e.deps.Regions.All() {
		if r.Country == "BG" && r.Name == "Vratsa" {
			reg = r.RegisterURL
		}
	}
	mustContain(t, body,
		"Vratsa (Враца)", `href="`+reg+`"`, `rel="noopener"`, `target="_blank"`, "From the label",
		"Ahinora", "Selanovtsi", "Mavrud",
		"Rack A · row 1 · slot 1", "Rack A · row 2 · slot 3",
		"/wines/"+itoa(ids["Pinned"])+"/edit", "/wines/"+itoa(ids["Pinned"])+"/delete",
		"Add bottles", `name="wine_id"`, `data-racks=`, "Rack A",
	)
	// One close control and one read-only tag class, shared with the Cellar card.
	mustContain(t, body, `class="sheet__close"`, `class="tag`)
	for _, gone := range []string{"panel__close", `class="chip`} {
		if strings.Contains(body, gone) {
			t.Errorf("panel still uses %q", gone)
		}
	}
	if n := strings.Count(body, "Drank it"); n != 2 {
		t.Errorf("Drank it forms = %d, want 2", n)
	}
	if n := strings.Count(body, "/drink\""); n != 2 {
		t.Errorf("drink actions = %d, want 2", n)
	}
	if n := strings.Count(body, "/remove\""); n != 2 {
		t.Errorf("remove actions = %d, want 2", n)
	}
	_ = rackID

	if rec := e.get("/wines/9999/panel"); rec.Code != http.StatusNotFound {
		t.Errorf("missing wine: status %d", rec.Code)
	}
	if rec := e.get("/wines/abc/panel"); rec.Code != http.StatusNotFound {
		t.Errorf("bad id: status %d", rec.Code)
	}
	// Source notes.
	mustContain(t, e.get("/wines/"+itoa(ids["RegionOnly"])+"/panel").Body.String(), "Set by hand", "No bottles left")
}

func TestPanelSlotErrorIsEscaped(t *testing.T) {
	e := newTestEnv(t, false)
	ids, _ := homeFixture(t, e)
	q := url.Values{"add": {"1"}, "slot_error": {`<script>alert(1)</script>`}}
	body := e.get("/wines/" + itoa(ids["Pinned"]) + "/panel?" + q.Encode()).Body.String()
	if strings.Contains(body, "<script>alert") {
		t.Error("slot_error was not escaped")
	}
	mustContain(t, body, "&lt;script&gt;alert(1)&lt;/script&gt;", "<details", " open")
}

func TestHome(t *testing.T) {
	e := newTestEnv(t, false)
	rec := e.get("/map")
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}
	mustContain(t, rec.Body.String(),
		`data-style="https://tiles.example/style"`, `id="map"`, `id="panel"`, `id="wine-list"`,
		"/static/dist/map.js", "/static/dist/map.css", `href="/cellar"`, `href="/wines/new"`, "Show finished",
	)
	// The chip row scrolls like the Cellar's; the panel announces itself only as
	// a dialog while it is a phone sheet (sheet.ts), never as a live region.
	if body := rec.Body.String(); !strings.Contains(body, "chip-row") || strings.Contains(body, "aria-live") {
		t.Error("home: want the shared chip-row and no aria-live")
	}
	if rec := e.get("/map?wine=1&add=1&slot_error=x"); rec.Code != http.StatusOK {
		t.Errorf("status %d", rec.Code)
	}
}
