package web

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"github.com/KaloyanTanev/izba/internal/racks"
)

func (e *testEnv) postURLEncoded(path string, v url.Values, fragment bool) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(v.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if fragment {
		req.Header.Set("X-Fragment", "true")
	}
	return e.do(req)
}

func (e *testEnv) newRack(t *testing.T, name string, rows, cols string) string {
	t.Helper()
	rec := e.postURLEncoded("/cellar/racks", url.Values{"name": {name}, "rows": {rows}, "columns": {cols}}, false)
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/cellar" {
		t.Fatalf("create rack = %d %q %s", rec.Code, rec.Header().Get("Location"), rec.Body)
	}
	var id int64
	if err := e.deps.DB.QueryRow("SELECT id FROM rack WHERE name = ?", name).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return "/cellar/racks/" + itoa(id)
}

func (e *testEnv) newWine(t *testing.T, name string) int64 {
	t.Helper()
	v := validFields()
	v.Set("name", name)
	rec := e.postForm("/wines", v, nil)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("create wine = %d %s", rec.Code, rec.Body)
	}
	var id int64
	if err := e.deps.DB.QueryRow("SELECT id FROM wine WHERE name = ?", name).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func (e *testEnv) addBottle(t *testing.T, wine int64, rackPath, slots string) *httptest.ResponseRecorder {
	t.Helper()
	return e.postURLEncoded("/bottles", url.Values{
		"wine_id": {itoa(wine)}, "rack_id": {strings.TrimPrefix(rackPath, "/cellar/racks/")}, "slots": {slots},
	}, true)
}

func (e *testEnv) bottleIDAt(t *testing.T, row, col int) string {
	t.Helper()
	var id int64
	if err := e.deps.DB.QueryRow("SELECT id FROM bottle WHERE row=? AND col=?", row, col).Scan(&id); err != nil {
		t.Fatalf("no bottle at %d,%d: %v", row, col, err)
	}
	return itoa(id)
}

func TestCellarPageEmbedsEveryRack(t *testing.T) {
	e := newTestEnv(t, false)
	b := e.newRack(t, "Zeta", "4", "6")
	e.newRack(t, "Alpha", "2", "3")
	wine := e.newWine(t, "Rack Wine")
	if rec := e.addBottle(t, wine, b, "[[2,5]]"); rec.Code != http.StatusOK {
		t.Fatalf("add = %d %s", rec.Code, rec.Body)
	}

	rec := e.get("/cellar")
	if rec.Code != http.StatusOK {
		t.Fatalf("page = %d", rec.Code)
	}
	body := rec.Body.String()
	mustContain(t, body, `id="cellar"`, `id="cellar-data"`, `type="application/json"`,
		`"rows":4`, `"columns":6`, `"name":"Rack Wine"`, `"position":"Row 2 · slot 5"`,
		`/static/dist/cellar.js`, `/static/dist/cellar.css`, "Cellar", "1 BOTTLE · 2 RACKS · 30 SLOTS",
		`href="/cellar/racks/new"`, "Add rack", `href="/cellar/racks/`)
	// Creation order, not alphabetical.
	zeta, alpha := strings.Index(body, `"name":"Zeta"`), strings.Index(body, `"name":"Alpha"`)
	if zeta < 0 || alpha < 0 || zeta > alpha {
		t.Errorf("racks are not in creation order (Zeta at %d, Alpha at %d)", zeta, alpha)
	}
	if strings.Contains(body, `"strings"`) {
		t.Error("payload embeds strings")
	}
	m := regexp.MustCompile(`(?s)<script id="cellar-data" type="application/json">(.*?)</script>`).FindStringSubmatch(body)
	if m == nil {
		t.Fatal("no payload script")
	}
	var p racks.CellarPayload
	if err := json.Unmarshal([]byte(m[1]), &p); err != nil || len(p.Racks) != 2 || len(p.Racks[0].Bottles) != 1 {
		t.Fatalf("payload = %v, %v", p, err)
	}
	if p.Racks[0].Name != "Zeta" || p.Racks[0].ID == 0 {
		t.Errorf("rack 0 = %+v", p.Racks[0])
	}
	// Rack create/edit/delete forms live under /cellar/racks only.
	if strings.Contains(body, `action="/racks`) || strings.Contains(body, `href="/racks`) {
		t.Error("cellar page still links old /racks URLs")
	}
}

func TestCellarPayloadJSON(t *testing.T) {
	e := newTestEnv(t, false)
	e.newRack(t, "One", "2", "2")
	e.newRack(t, "Two", "2", "2")
	rec := e.get("/cellar/payload.json")
	if rec.Code != 200 {
		t.Fatalf("status %d", rec.Code)
	}
	var p struct {
		Racks []struct {
			ID   int64  `json:"id"`
			Name string `json:"name"`
		} `json:"racks"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &p); err != nil || len(p.Racks) != 2 || p.Racks[0].ID == 0 || p.Racks[1].Name != "Two" {
		t.Fatalf("payload = %+v, %v", p, err)
	}
}

func TestCellarPayloadThumb(t *testing.T) {
	e := newTestEnv(t, false)
	loc := e.newRack(t, "Thumbs", "2", "2")
	f := validFields()
	f.Set("name", "With Photo")
	if rec := e.postForm("/wines", f, map[string][]byte{"photo_FR": pngBytes(t)}); rec.Code != http.StatusSeeOther {
		t.Fatalf("create wine = %d %s", rec.Code, rec.Body)
	}
	var id int64
	if err := e.deps.DB.QueryRow("SELECT id FROM wine WHERE name = 'With Photo'").Scan(&id); err != nil {
		t.Fatal(err)
	}
	plain := e.newWine(t, "No Photo")
	e.addBottle(t, id, loc, "[[1,1]]")
	e.addBottle(t, plain, loc, "[[1,2]]")
	var p racks.CellarPayload
	if err := json.Unmarshal(e.get("/cellar/payload.json").Body.Bytes(), &p); err != nil {
		t.Fatal(err)
	}
	thumbs := map[string]string{}
	for _, b := range p.Racks[0].Bottles {
		thumbs[b.Name] = b.Thumb
	}
	if !strings.HasPrefix(thumbs["With Photo"], "/photos/") || thumbs["No Photo"] != "" {
		t.Fatalf("thumbs = %v", thumbs)
	}
	if rec := e.get(thumbs["With Photo"]); rec.Code != 200 {
		t.Errorf("thumb %q = %d", thumbs["With Photo"], rec.Code)
	}
}

func TestCellarEmpty(t *testing.T) {
	e := newTestEnv(t, false)
	rec := e.get("/cellar")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	body := rec.Body.String()
	mustContain(t, body, "No racks yet", "Add rack", `href="/cellar/racks/new"`, "0 BOTTLES · 0 RACKS · 0 SLOTS")
}

func TestOldRackURLsRedirect(t *testing.T) {
	e := newTestEnv(t, false)
	loc := e.newRack(t, "Old", "2", "2")
	id := strings.TrimPrefix(loc, "/cellar/racks/")
	for from, to := range map[string]string{
		"/racks":                 "/cellar",
		"/racks/" + id:           "/cellar#rack-" + id,
		"/racks/new":             "/cellar/racks/new",
		"/racks/" + id + "/edit": "/cellar/racks/" + id + "/edit",
	} {
		rec := e.get(from)
		if rec.Code != http.StatusMovedPermanently || rec.Header().Get("Location") != to {
			t.Errorf("%s = %d %q, want 301 %q", from, rec.Code, rec.Header().Get("Location"), to)
		}
	}
	// The JSON the slot picker and map panel use stays where it was.
	if rec := e.get("/racks/picker.json"); rec.Code != 200 {
		t.Errorf("picker.json = %d", rec.Code)
	}
	if rec := e.get("/racks/" + id + "/payload.json"); rec.Code != 200 {
		t.Errorf("payload.json = %d", rec.Code)
	}
	// A rack that does not exist still redirects; the Cellar just has no such anchor.
	if rec := e.get("/racks/999"); rec.Code != http.StatusMovedPermanently || rec.Header().Get("Location") != "/cellar#rack-999" {
		t.Errorf("/racks/999 = %d %q", rec.Code, rec.Header().Get("Location"))
	}
	if e.get("/racks/abc").Code != http.StatusNotFound {
		t.Error("non-numeric rack id should 404")
	}
	if e.get("/cellar/racks/999/edit").Code != http.StatusNotFound {
		t.Error("missing rack edit should 404")
	}
}

func TestRackFormValidationAndEdit(t *testing.T) {
	e := newTestEnv(t, false)
	rec := e.postURLEncoded("/cellar/racks", url.Values{"name": {""}, "rows": {"0"}, "columns": {"x"}}, false)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d", rec.Code)
	}
	mustContain(t, rec.Body.String(), "This field is required.", "Enter a number between 1 and 30.", "Enter a whole number.")

	loc := e.newRack(t, "Old", "4", "4")
	mustContain(t, e.get(loc+"/edit").Body.String(), `value="Old"`, "Delete rack")
	rec = e.postURLEncoded(loc, url.Values{"name": {"New"}, "location": {"Hall"}, "rows": {"5"}, "columns": {"5"}}, false)
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/cellar" {
		t.Fatalf("update = %d", rec.Code)
	}
	mustContain(t, e.get("/cellar").Body.String(), "New", "Hall")

	wine := e.newWine(t, "Corner")
	e.addBottle(t, wine, loc, "[[5,5]]")
	rec = e.postURLEncoded(loc, url.Values{"name": {"New"}, "rows": {"4"}, "columns": {"5"}}, false)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("shrink = %d", rec.Code)
	}
	mustContain(t, rec.Body.String(), "A bottle sits outside the new size")

	rec = e.postURLEncoded(loc+"/delete", url.Values{}, false)
	if rec.Code != http.StatusConflict {
		t.Fatalf("delete with bottles = %d", rec.Code)
	}
	mustContain(t, rec.Body.String(), "still holds bottles", "Cellar")
	e.postURLEncoded("/bottles/"+e.bottleIDAt(t, 5, 5)+"/remove", url.Values{}, true)
	if rec := e.postURLEncoded(loc+"/delete", url.Values{}, false); rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/cellar" {
		t.Fatalf("delete empty = %d", rec.Code)
	}
	if e.get(loc+"/edit").Code != http.StatusNotFound {
		t.Error("deleted rack still served")
	}
}

func TestDrinkReturnsToastWithUndo(t *testing.T) {
	e := newTestEnv(t, false)
	loc := e.newRack(t, "Cellar", "4", "4")
	wine := e.newWine(t, "Drinkable")
	e.addBottle(t, wine, loc, "[[1,1]]")

	rec := e.postURLEncoded("/bottles/"+e.bottleIDAt(t, 1, 1)+"/drink", url.Values{}, true)
	if rec.Code != http.StatusOK {
		t.Fatalf("drink = %d %s", rec.Code, rec.Body)
	}
	m := regexp.MustCompile(`data-undo="(/bottles/undo/[A-Za-z0-9_-]+)"`).FindStringSubmatch(rec.Body.String())
	if m == nil {
		t.Fatalf("no undo url in %s", rec.Body)
	}
	mustContain(t, rec.Body.String(), `class="toast"`, "Undo")
	var n int
	_ = e.deps.DB.QueryRow("SELECT COUNT(*) FROM bottle").Scan(&n)
	if n != 0 {
		t.Fatalf("bottles = %d after drink", n)
	}

	rec = e.postURLEncoded(m[1], url.Values{}, true)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "put back") {
		t.Fatalf("undo = %d %s", rec.Code, rec.Body)
	}
	_ = e.deps.DB.QueryRow("SELECT COUNT(*) FROM bottle").Scan(&n)
	if n != 1 {
		t.Fatalf("bottles = %d after undo", n)
	}
	if rec := e.postURLEncoded(m[1], url.Values{}, true); rec.Code != http.StatusGone || !strings.Contains(rec.Body.String(), "toast--error") {
		t.Fatalf("second undo = %d %s", rec.Code, rec.Body)
	}
}

func TestRemoveMoveAndPlainFormRedirect(t *testing.T) {
	e := newTestEnv(t, false)
	a := e.newRack(t, "A", "3", "3")
	b := e.newRack(t, "B", "2", "2")
	wine := e.newWine(t, "Mover")
	e.addBottle(t, wine, a, "[[1,1],[1,2]]")
	other := e.newWine(t, "Blocker")
	e.addBottle(t, other, b, "[[1,1]]")
	bid := e.bottleIDAt(t, 1, 2)
	bRack := strings.TrimPrefix(b, "/cellar/racks/")

	rec := e.postURLEncoded("/bottles/"+bid+"/move", url.Values{"rack_id": {bRack}, "row": {"1"}, "col": {"1"}}, true)
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "no longer free") {
		t.Fatalf("move to taken = %d %s", rec.Code, rec.Body)
	}
	rec = e.postURLEncoded("/bottles/"+bid+"/move", url.Values{"rack_id": {bRack}, "row": {"2"}, "col": {"2"}}, true)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "moved") {
		t.Fatalf("move = %d %s", rec.Code, rec.Body)
	}
	rec = e.postURLEncoded("/bottles/"+bid+"/move", url.Values{"rack_id": {bRack}, "row": {"9"}, "col": {"9"}}, true)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("move outside = %d", rec.Code)
	}
	if rec := e.postURLEncoded("/bottles/"+bid+"/move", url.Values{"row": {"1"}}, true); rec.Code != http.StatusBadRequest {
		t.Fatalf("move without rack = %d", rec.Code)
	}

	// Without the fragment header a successful move redirects to the target rack.
	rec = e.postURLEncoded("/bottles/"+bid+"/move", url.Values{"rack_id": {bRack}, "row": {"2"}, "col": {"1"}}, false)
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/cellar#rack-"+bRack {
		t.Fatalf("plain move = %d %q", rec.Code, rec.Header().Get("Location"))
	}
	rec = e.postURLEncoded("/bottles/"+bid+"/remove", url.Values{}, true)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "/bottles/undo/") {
		t.Fatalf("remove = %d %s", rec.Code, rec.Body)
	}
	if rec := e.postURLEncoded("/bottles/"+bid+"/remove", url.Values{}, true); rec.Code != http.StatusNotFound {
		t.Fatalf("remove twice = %d", rec.Code)
	}
	if rec := e.postURLEncoded("/bottles/"+bid+"/explode", url.Values{}, true); rec.Code != http.StatusNotFound {
		t.Fatalf("unknown action = %d", rec.Code)
	}
}

func TestAddBottlesSlotTakenWritesNothing(t *testing.T) {
	e := newTestEnv(t, false)
	loc := e.newRack(t, "Cellar", "4", "4")
	wine := e.newWine(t, "Twice")
	e.addBottle(t, wine, loc, "[[1,2]]")
	rec := e.addBottle(t, wine, loc, "[[1,1],[1,2]]")
	if rec.Code != http.StatusConflict {
		t.Fatalf("status = %d", rec.Code)
	}
	mustContain(t, rec.Body.String(), "One or more of the selected slots are no longer free", "toast--error")
	var n int
	_ = e.deps.DB.QueryRow("SELECT COUNT(*) FROM bottle").Scan(&n)
	if n != 1 {
		t.Fatalf("bottles = %d, want 1", n)
	}
	if rec := e.addBottle(t, wine, loc, "nonsense"); rec.Code != http.StatusBadRequest {
		t.Fatalf("bad slots = %d", rec.Code)
	}
}

func TestAddBottleWithPrice(t *testing.T) {
	e := newTestEnv(t, false)
	loc := e.newRack(t, "Cellar", "4", "4")
	wine := e.newWine(t, "Priced")
	rec := e.postURLEncoded("/bottles", url.Values{"wine_id": {itoa(wine)}, "rack_id": {strings.TrimPrefix(loc, "/cellar/racks/")},
		"slots": {"[[3,3]]"}, "price": {"12,50"}}, false)
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/cellar#rack-"+strings.TrimPrefix(loc, "/cellar/racks/") {
		t.Fatalf("add = %d %q", rec.Code, rec.Header().Get("Location"))
	}
	var cents int64
	if err := e.deps.DB.QueryRow("SELECT price_cents FROM bottle").Scan(&cents); err != nil || cents != 1250 {
		t.Fatalf("price = %d, %v", cents, err)
	}
}

func TestSearchAndPicker(t *testing.T) {
	e := newTestEnv(t, false)
	e.newWine(t, "Mavrud Reserve")
	e.newWine(t, "Dimyat")
	rec := e.get("/wines/search?q=MAVR")
	if rec.Code != 200 || rec.Header().Get("Content-Type") != "application/json" {
		t.Fatalf("search = %d %q", rec.Code, rec.Header().Get("Content-Type"))
	}
	var hits []struct {
		ID   int64
		Name string
		Year *int
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &hits); err != nil || len(hits) != 1 || hits[0].Name != "Mavrud Reserve" {
		t.Fatalf("hits = %+v, %v (%s)", hits, err, rec.Body)
	}
	if rec := e.get("/wines/search?q=zzz"); strings.TrimSpace(rec.Body.String()) != "[]" {
		t.Fatalf("no hits = %s", rec.Body)
	}
	if rec := e.get("/wines/search"); strings.Count(rec.Body.String(), `"name"`) != 2 {
		t.Fatalf("empty query = %s", rec.Body)
	}
	for i := range 25 {
		e.newWine(t, "Bulk "+strings.Repeat("x", i+1))
	}
	if rec := e.get("/wines/search?q=bulk"); strings.Count(rec.Body.String(), `"name"`) != 20 {
		t.Fatalf("limit: %d hits", strings.Count(rec.Body.String(), `"name"`))
	}

	e.newRack(t, "Cellar", "2", "2")
	rec = e.get("/racks/picker.json")
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"cells":[{"row":1,"column":1,"state":"free"}`) {
		t.Fatalf("picker = %d %s", rec.Code, rec.Body)
	}
}

func TestSearchIsCaseInsensitiveBeyondASCII(t *testing.T) {
	e := newTestEnv(t, false)
	e.newWine(t, "Мавруд Резерва")
	e.newWine(t, "Dimyat")
	for _, q := range []string{"мавруд", "МАВРУД", "резерВА"} {
		rec := e.get("/wines/search?q=" + url.QueryEscape(q))
		if !strings.Contains(rec.Body.String(), "Мавруд Резерва") || strings.Contains(rec.Body.String(), "Dimyat") {
			t.Errorf("q=%q: %s", q, rec.Body)
		}
	}
}

func TestRackRoutesAreCrossOriginProtected(t *testing.T) {
	e := newTestEnv(t, false)
	loc := e.newRack(t, "Cellar", "2", "2")
	req := httptest.NewRequest(http.MethodPost, loc+"/delete", nil)
	req.Header.Set("Sec-Fetch-Site", "cross-site")
	if rec := e.do(req); rec.Code != http.StatusForbidden {
		t.Fatalf("cross-site delete = %d", rec.Code)
	}
}
