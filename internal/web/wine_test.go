package web

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCreateWineEveryFieldType(t *testing.T) {
	e := newTestEnv(t, false)
	f := validFields()
	f.Set("size", "0.5")
	f.Set("country", "US") // no PDO regions, so the free-text region is kept
	f["grapes"] = []string{"Mavrud", "Rubin"}
	f["attributes"] = []string{"Organic"}
	f["food_pairings"] = []string{"Lamb stew"}
	f["sources"] = []string{"Corner shop"}
	f["vineyards"] = []string{"Old hill"}
	f.Set("region", "Thracian")
	f.Set("appellation", "Mavrud Reserve")
	f.Set("year", "2019")
	f.Set("abv", "13,5")
	f.Set("body", "4")
	f.Set("colour", "red")
	f.Set("barrel_months", "12")
	f.Set("barrel_source", "label")
	f.Set("price", "12,50")
	f.Set("drink_by", "2030-05-01")
	f.Set("rating", "5")
	f.Set("pairing_beef", "great")
	f.Set("pairing_pasta", "good")
	f.Set("serving_temp_min", "14")
	f.Set("serving_temp_max", "17")
	f.Set("tasting_notes", "Dark fruit")
	f.Set("location", "24.5,43.5")
	f.Set("orig_location", "")
	rec := e.postForm("/wines", f, map[string][]byte{"photo_FR": pngBytes(t)})
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	loc := rec.Header().Get("Location")
	if !strings.HasPrefix(loc, "/map?wine=") {
		t.Fatalf("Location = %q", loc)
	}
	list, _ := e.deps.Wines.List(context.Background())
	if len(list) != 1 {
		t.Fatalf("wines = %d", len(list))
	}
	w := list[0]
	if loc != "/map?wine="+itoa(w.ID) {
		t.Errorf("Location %q does not match id %d", loc, w.ID)
	}
	if w.Name != "Mavrud Reserve" || w.SizeLiters != 0.5 || *w.Year != 2019 || *w.ABV != 13.5 || *w.Body != 4 {
		t.Errorf("bad wine: %+v", w)
	}
	if len(w.Grapes) != 2 || w.Attributes[0] != "Organic" || w.FoodPairings[0] != "Lamb stew" ||
		w.Sources[0] != "Corner shop" || w.Vineyards[0] != "Old hill" {
		t.Errorf("lookups: %+v", w)
	}
	if w.Region != "Thracian" || w.Appellation != "Mavrud Reserve" {
		t.Errorf("region/appellation: %q %q", w.Region, w.Appellation)
	}
	if w.PriceCents == nil || *w.PriceCents != 1250 {
		t.Errorf("price = %v", w.PriceCents)
	}
	if w.DrinkBy == nil || w.DrinkBy.Format("2006-01-02") != "2030-05-01" {
		t.Errorf("drink_by = %v", w.DrinkBy)
	}
	if len(w.PairingsGreat) != 1 || w.PairingsGreat[0] != "beef" || w.PairingsGood[0] != "pasta" {
		t.Errorf("pairings: %v %v", w.PairingsGreat, w.PairingsGood)
	}
	if w.Location == nil || w.Location.Lon != 24.5 || w.Location.Lat != 43.5 || w.LocationSource != "manual" {
		t.Errorf("location: %+v %q", w.Location, w.LocationSource)
	}
	if w.Photos["FR"].URL == "" {
		t.Error("front photo not saved")
	}
	// The saved photo is served; directories are not listed.
	if rec := e.get(w.Photos["FR"].ThumbURL); rec.Code != 200 || rec.Header().Get("Content-Type") != "image/jpeg" {
		t.Errorf("photo: %d %s", rec.Code, rec.Header().Get("Content-Type"))
	}
	if rec := e.get("/photos/" + itoa(w.ID) + "/"); rec.Code != 404 {
		t.Errorf("directory listing: %d", rec.Code)
	}
	if rec := e.get("/photos/"); rec.Code != 404 {
		t.Errorf("photos root listing: %d", rec.Code)
	}
}

func TestValidationErrorKeepsValues(t *testing.T) {
	e := newTestEnv(t, false)
	f := validFields()
	f.Set("year", "1800")
	f.Set("tasting_notes", "keep me")
	f["grapes"] = []string{"Mavrud"}
	f.Set("wine_type", "")
	rec := e.postForm("/wines", f, nil)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status %d", rec.Code)
	}
	mustContain(t, rec.Body.String(), "Enter a value between 1900", "Select a valid choice.", "keep me",
		`value="Mavrud Reserve"`, `value="1800"`)
	if list, _ := e.deps.Wines.List(context.Background()); len(list) != 0 {
		t.Error("wine saved despite errors")
	}
}

func TestNonNumericYearIsFieldError(t *testing.T) {
	e := newTestEnv(t, false)
	f := validFields()
	f.Set("year", "abc")
	rec := e.postForm("/wines", f, nil)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status %d", rec.Code)
	}
	mustContain(t, rec.Body.String(), "Enter a whole number.")
}

func TestDuplicateLinksToExisting(t *testing.T) {
	e := newTestEnv(t, false)
	if rec := e.postForm("/wines", validFields(), nil); rec.Code != 303 {
		t.Fatalf("first: %d", rec.Code)
	}
	rec := e.postForm("/wines", validFields(), nil)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status %d", rec.Code)
	}
	mustContain(t, rec.Body.String(), "You already have this wine", `href="/map?wine=1"`)
}

func TestUnsupportedPhotoIsFieldError(t *testing.T) {
	e := newTestEnv(t, false)
	rec := e.postForm("/wines", validFields(), map[string][]byte{"photo_FR": []byte("not an image")})
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status %d", rec.Code)
	}
	mustContain(t, rec.Body.String(), "Unsupported image format")
}

func TestTooLargeUpload(t *testing.T) {
	e := newTestEnv(t, false)
	big := make([]byte, 33<<20)
	rec := e.postForm("/wines", validFields(), map[string][]byte{"photo_FR": big})
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status %d", rec.Code)
	}
	mustContain(t, rec.Body.String(), "Photos are too large (max 32 MB in total).")
}

func TestPostedLocationChangeMarksManual(t *testing.T) {
	e := newTestEnv(t, false)
	ctx := context.Background()
	bg := e.deps.Regions.All()[0]
	f := validFields()
	f.Set("country", bg.Country)
	f.Set("pdo_region", itoa(bg.ID))
	f.Set("pdo_region_source", "label")
	f.Set("orig_pdo_region", itoa(bg.ID))
	f.Set("location", "10.000000,45.000000")
	f.Set("location_source", "region")
	f.Set("orig_location", "10,45")
	if rec := e.postForm("/wines", f, nil); rec.Code != 303 {
		t.Fatalf("create: %d %s", rec.Code, rec.Body.String())
	}
	w, _ := e.deps.Wines.Get(ctx, 1)
	if w.PDORegionSource != "label" || w.LocationSource != "region" {
		t.Fatalf("unchanged post: %q %q", w.PDORegionSource, w.LocationSource)
	}

	// Move the pin: location differs from orig_location, region is untouched.
	f.Set("location", "11.5,45.5")
	if rec := e.postForm("/wines/1", f, nil); rec.Code != 303 {
		t.Fatalf("update: %d %s", rec.Code, rec.Body.String())
	}
	w, _ = e.deps.Wines.Get(ctx, 1)
	if w.LocationSource != "manual" || w.Location.Lon != 11.5 {
		t.Errorf("moved pin: %q %+v", w.LocationSource, w.Location)
	}
	if w.PDORegionSource != "label" {
		t.Errorf("region source = %q, want label", w.PDORegionSource)
	}

	// Clear the region: it differs from orig_pdo_region.
	f.Set("pdo_region", "")
	if rec := e.postForm("/wines/1", f, nil); rec.Code != 303 {
		t.Fatalf("update: %d", rec.Code)
	}
	w, _ = e.deps.Wines.Get(ctx, 1)
	if w.PDORegion != nil || w.PDORegionSource != "manual" {
		t.Errorf("cleared region: %v %q", w.PDORegion, w.PDORegionSource)
	}
}

func TestEditFormPrefilledAndDelete(t *testing.T) {
	e := newTestEnv(t, false)
	f := validFields()
	f["grapes"] = []string{"Mavrud"}
	e.postForm("/wines", f, map[string][]byte{"photo_FR": pngBytes(t)})
	rec := e.get("/wines/1/edit")
	if rec.Code != 200 {
		t.Fatalf("edit page: %d", rec.Code)
	}
	mustContain(t, rec.Body.String(), `value="Mavrud Reserve"`, `action="/wines/1"`, "Delete wine", `<option value="Mavrud" selected`,
		`name="orig_pdo_region"`)
	if rec := e.get("/wines/99/edit"); rec.Code != 404 {
		t.Errorf("missing wine: %d", rec.Code)
	}
	rec = e.postForm("/wines/1/delete", nil, nil)
	if rec.Code != 303 || rec.Header().Get("Location") != "/map" {
		t.Fatalf("delete: %d %q", rec.Code, rec.Header().Get("Location"))
	}
	if list, _ := e.deps.Wines.List(context.Background()); len(list) != 0 {
		t.Error("wine not deleted")
	}
	if entries, _ := os.ReadDir(filepath.Join(e.dir, "photos", "1")); len(entries) != 0 {
		t.Error("photo files remain")
	}
}

func TestEmptyFormShowsLookups(t *testing.T) {
	e := newTestEnv(t, false)
	f := validFields()
	f["grapes"] = []string{"Mavrud"}
	e.postForm("/wines", f, nil)
	rec := e.get("/wines/new/form")
	if rec.Code != 200 {
		t.Fatalf("status %d", rec.Code)
	}
	body := rec.Body.String()
	mustContain(t, body, `<option value="Mavrud"`, `data-style="https://tiles.example/style"`, "Details", "Characteristics",
		"Origin", "Purchase", "Pairing", "Photos", `data-tom="multi-create"`)
	if !strings.Contains(body, "<summary>Bottles") {
		t.Error("Bottles section missing on the create form")
	}
}

func TestChoosePageNotesMissingKey(t *testing.T) {
	e := newTestEnv(t, false)
	mustContain(t, e.get("/wines/new").Body.String(), "Set AI_API_KEY to enable label scanning", "choose__row--off")
	e = newTestEnv(t, true)
	body := e.get("/wines/new").Body.String()
	// With scanning on, Add wine is the label camera; picking photos and
	// typing it in stay one tap away.
	mustContain(t, body, `id="camera-video"`, `id="camera-shutter"`, "/static/dist/camera.js",
		`href="/wines/scan"`, `href="/wines/new/form"`)
	if strings.Contains(body, "AI_API_KEY") {
		t.Error("key note shown while scanning is enabled")
	}
}

func TestCrossOriginPostToWinesBlocked(t *testing.T) {
	e := newTestEnv(t, false)
	req := newPost("/wines", validFields())
	req.Header.Set("Sec-Fetch-Site", "cross-site")
	if rec := e.do(req); rec.Code != http.StatusForbidden {
		t.Fatalf("got %d, want 403", rec.Code)
	}
}

func newPost(path string, v url.Values) *http.Request {
	req := httptestPost(path, strings.NewReader(v.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	return req
}

type fakeRacks struct {
	RackService    // the rack pages are not under test here
	wineID, rackID int64
	slots          []Slot
	err            error
}

func (r *fakeRacks) AddBottles(_ context.Context, wineID, rackID int64, slots []Slot, _ *int64) error {
	r.wineID, r.rackID, r.slots = wineID, rackID, slots
	return r.err
}
func (r *fakeRacks) PickerJSON(context.Context) ([]byte, error) {
	return []byte(`[{"id":1,"name":"Cellar","rows":2,"columns":2,"cells":[]}]`), nil
}

func TestBottlesSectionAndAddBottles(t *testing.T) {
	e := newTestEnv(t, false)
	racks := &fakeRacks{}
	e.deps.Racks = racks
	e.h = NewServer(e.deps)
	mustContain(t, e.get("/wines/new/form").Body.String(), "<summary>Bottles</summary>", `id="slot-picker"`, "Cellar")

	f := validFields()
	f.Set("rack", "1")
	f.Set("slots", "[[1,2],[2,1]]")
	rec := e.postForm("/wines", f, nil)
	if rec.Code != 303 || rec.Header().Get("Location") != "/map?wine=1" {
		t.Fatalf("create: %d %q", rec.Code, rec.Header().Get("Location"))
	}
	if racks.wineID != 1 || racks.rackID != 1 || len(racks.slots) != 2 || racks.slots[0] != (Slot{Row: 1, Col: 2}) {
		t.Errorf("AddBottles got %+v", racks)
	}

	// A taken slot: the wine stays saved and the redirect carries the error.
	racks.err = ErrSlotTaken
	f.Set("name", "Second")
	rec = e.postForm("/wines", f, nil)
	loc := rec.Header().Get("Location")
	if rec.Code != 303 || !strings.HasPrefix(loc, "/map?wine=2&add=1&slot_error=") {
		t.Fatalf("slot taken: %d %q", rec.Code, loc)
	}
	if list, _ := e.deps.Wines.List(context.Background()); len(list) != 2 {
		t.Errorf("wines = %d, want 2", len(list))
	}
}

func TestFailedSaveKeepsSlotsAndRack(t *testing.T) {
	e := newTestEnv(t, false)
	e.deps.Racks = &fakeRacks{}
	e.h = NewServer(e.deps)
	f := validFields()
	f.Set("name", "")
	f.Set("rack", "1")
	f.Set("slots", "[[1,2]]")
	rec := e.postForm("/wines", f, nil)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status %d", rec.Code)
	}
	mustContain(t, rec.Body.String(), `name="slots" value="[[1,2]]"`, `data-selected="1"`)
}

// openSections lists the titles of the <details> sections rendered open.
func openSections(body string) []string {
	var out []string
	for _, part := range strings.Split(body, "<details")[1:] {
		head, _, _ := strings.Cut(part, "</summary>")
		tag, rest, _ := strings.Cut(head, ">")
		_, title, _ := strings.Cut(rest, "<summary>")
		if strings.Contains(tag, "open") {
			out = append(out, title)
		}
	}
	return out
}

func TestErrorsOpenTheirFormSections(t *testing.T) {
	e := newTestEnv(t, false)
	cases := []struct{ field, value, section string }{
		{"price", "-5", "Purchase"},
		{"body", "9", "Characteristics"},
		{"serving_temp_min", "abc", "Pairing &amp; notes"},
	}
	for _, c := range cases {
		f := validFields()
		f.Set(c.field, c.value)
		rec := e.postForm("/wines", f, nil)
		if rec.Code != http.StatusUnprocessableEntity {
			t.Fatalf("%s: status %d", c.field, rec.Code)
		}
		got := openSections(rec.Body.String())
		if len(got) != 2 || got[0] != "Details" || got[1] != c.section {
			t.Errorf("%s: open sections = %q, want Details and %q", c.field, got, c.section)
		}
	}
	// The blank form opens only the first section.
	if got := openSections(e.get("/wines/new/form").Body.String()); len(got) != 1 || got[0] != "Details" {
		t.Errorf("fresh form open sections = %q", got)
	}
}

func TestFormKeepsPairingChipsAfter422(t *testing.T) {
	e := newTestEnv(t, false)
	f := validFields()
	f.Set("name", "")
	f.Set("pairing_lamb", "great")
	f.Set("pairing_pork", "good")
	rec := e.postForm("/wines", f, nil)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status %d", rec.Code)
	}
	mustContain(t, rec.Body.String(),
		`<input type="hidden" name="pairing_lamb" value="great">`,
		`<input type="hidden" name="pairing_pork" value="good">`,
		`pairing-chip pairing-chip--great`, `aria-label="Lamb: great"`)
}

func TestTypeFromColourAndStyle(t *testing.T) {
	e := newTestEnv(t, false)
	f := validFields()
	f.Del("wine_type")
	f.Set("colour", "white")
	f.Set("style", "dessert")
	f.Set("subtype", "ice_wine")
	if rec := e.postForm("/wines", f, nil); rec.Code != http.StatusSeeOther {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	list, _ := e.deps.Wines.List(context.Background())
	if len(list) != 1 || list[0].WineType != "DE" || list[0].Colour != "white" || list[0].Subtype != "ice_wine" {
		t.Fatalf("saved %+v", list)
	}
	// The edit form ticks the same chips.
	rec := e.do(httptest.NewRequest(http.MethodGet, "/wines/"+itoa(list[0].ID)+"/edit", nil))
	body := rec.Body.String()
	for _, want := range []string{`value="white" checked`, `value="dessert" checked`, `value="ice_wine" checked`} {
		if !strings.Contains(body, want) {
			t.Errorf("edit form lacks %s", want)
		}
	}
}

func TestRoseIsClassicUnlessPicked(t *testing.T) {
	e := newTestEnv(t, false)
	f := validFields()
	f.Del("wine_type")
	f.Set("colour", "rose")
	f.Set("style", "still")
	f.Set("subtype", "")
	if rec := e.postForm("/wines", f, nil); rec.Code != http.StatusSeeOther {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	var sub string
	if err := e.deps.DB.QueryRow(`SELECT subtype FROM wine WHERE wine_type = 'RO'`).Scan(&sub); err != nil || sub != "classic" {
		t.Fatalf("subtype = %q, %v", sub, err)
	}
}

func TestTypeFieldErrors(t *testing.T) {
	cases := []struct{ colour, style, subtype, field, msg string }{
		{"", "dessert", "ice_wine", "wine_type", "Pick a colour."},
		{"rose", "feder", "", "wine_type", "Federwein is white or red."},
		{"red", "sparkling", "", "subtype", "Pick how it was made."},
		{"red", "still", "petnat", "subtype", "Select a valid choice."},
	}
	for _, c := range cases {
		e := newTestEnv(t, false)
		f := validFields()
		f.Del("wine_type")
		f.Set("colour", c.colour)
		f.Set("style", c.style)
		f.Set("subtype", c.subtype)
		rec := e.postForm("/wines", f, nil)
		if rec.Code != http.StatusUnprocessableEntity {
			t.Errorf("%+v: status %d", c, rec.Code)
			continue
		}
		mustContain(t, rec.Body.String(), c.msg)
	}
}
