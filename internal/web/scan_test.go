package web

import (
	"bytes"
	"context"
	"image/jpeg"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/KaloyanTanev/izba/internal/photos"
)

// startScan posts two small PNGs and returns the token.
func startScan(t *testing.T, e *testEnv, extra map[string][]string) string {
	t.Helper()
	fields := map[string][]string{"use_photos": {"on"}}
	for k, v := range extra {
		fields[k] = v
	}
	rec := e.postForm("/wines/scan", fields, map[string][]byte{"front": pngBytes(t), "back": pngBytes(t)})
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("scan POST: %d %s", rec.Code, rec.Body.String())
	}
	loc := rec.Header().Get("Location")
	if !strings.HasPrefix(loc, "/wines/scan/") {
		t.Fatalf("Location = %q", loc)
	}
	return strings.TrimPrefix(loc, "/wines/scan/")
}

// pollDone polls the status endpoint until it sends X-Redirect.
func pollDone(t *testing.T, e *testEnv, token string) string {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		rec := e.get("/wines/scan/" + token + "/status")
		if to := rec.Header().Get("X-Redirect"); to != "" {
			return to
		}
		if rec.Code != 200 {
			t.Fatalf("status poll: %d", rec.Code)
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("scan did not finish")
	return ""
}

func TestScanFlowPrefillsForm(t *testing.T) {
	e := newTestEnv(t, true)
	token := startScan(t, e, nil)

	page := e.get("/wines/scan/" + token)
	mustContain(t, page.Body.String(), `data-poll="/wines/scan/`+token+`/status"`)

	redirect := pollDone(t, e, token)
	if redirect != "/wines/new/form?scan="+token {
		t.Fatalf("X-Redirect = %q", redirect)
	}
	if len(e.model.imgs) != 2 || e.model.imgs[0].MediaType != photos.MediaType {
		t.Fatalf("model images: %+v", e.model.imgs)
	}
	if _, err := jpeg.Decode(bytes.NewReader(e.model.imgs[0].Data)); err != nil {
		t.Errorf("model did not get a processed JPEG: %v", err)
	}

	rec := e.get(redirect)
	if rec.Code != 200 {
		t.Fatalf("form: %d", rec.Code)
	}
	body := rec.Body.String()
	mustContain(t, body, `value="Scanned Mavrud"`, "Create winery: AHINORA WINES Ltd. (Selanovtsi, Bulgaria)",
		`name="create_winery" value="on" checked`, `/wines/scan/`+token+`/photo/FR`, `/wines/scan/`+token+`/photo/BA`,
		`name="new_winery_name" value="AHINORA WINES Ltd."`, `<option value="Mavrud" selected`)

	// The scan preview is served from memory.
	if p := e.get("/wines/scan/" + token + "/photo/FR"); p.Code != 200 || p.Header().Get("Content-Type") != "image/jpeg" {
		t.Errorf("preview: %d %s", p.Code, p.Header().Get("Content-Type"))
	}
	if p := e.get("/wines/scan/" + token + "/photo/XX"); p.Code != 404 {
		t.Errorf("bad kind: %d", p.Code)
	}

	// Saving uses the scan photos and creates the winery.
	f := validFields()
	f.Set("name", "Scanned Mavrud")
	f.Set("scan", token)
	f.Set("create_winery", "on")
	f.Set("new_winery_name", "AHINORA WINES Ltd.")
	f.Set("new_winery_address", "Selanovtsi, Bulgaria")
	if rec := e.postForm("/wines", f, nil); rec.Code != 303 {
		t.Fatalf("save: %d %s", rec.Code, rec.Body.String())
	}
	w, err := e.deps.Wines.Get(context.Background(), 1)
	if err != nil {
		t.Fatal(err)
	}
	if w.Winery == nil || w.Winery.Name != "AHINORA WINES Ltd." {
		t.Errorf("winery: %+v", w.Winery)
	}
	if w.Photos["FR"].URL == "" || w.Photos["BA"].URL == "" {
		t.Errorf("scan photos not saved: %+v", w.Photos)
	}
}

func TestScanSavePhotoCleared(t *testing.T) {
	e := newTestEnv(t, true)
	token := startScan(t, e, nil)
	pollDone(t, e, token)
	f := validFields()
	f.Set("scan", token)
	f.Set("clear_BA", "on")
	if rec := e.postForm("/wines", f, nil); rec.Code != 303 {
		t.Fatalf("save: %d", rec.Code)
	}
	w, _ := e.deps.Wines.Get(context.Background(), 1)
	if w.Photos["FR"].URL == "" || w.Photos["BA"].URL != "" {
		t.Errorf("photos: %+v", w.Photos)
	}
}

func TestScanNotCreatingWineryWhenUnticked(t *testing.T) {
	e := newTestEnv(t, true)
	f := validFields()
	f.Set("new_winery_name", "AHINORA WINES Ltd.")
	if rec := e.postForm("/wines", f, nil); rec.Code != 303 {
		t.Fatalf("save: %d", rec.Code)
	}
	w, _ := e.deps.Wines.Get(context.Background(), 1)
	if w.Winery != nil {
		t.Errorf("winery created without the tick: %+v", w.Winery)
	}
}

func TestScanExistingMatch(t *testing.T) {
	e := newTestEnv(t, true)
	f := validFields()
	f.Set("name", "scanned mavrud") // case-insensitive match
	f.Set("year", "2019")
	if rec := e.postForm("/wines", f, nil); rec.Code != 303 {
		t.Fatalf("seed: %d", rec.Code)
	}
	token := startScan(t, e, nil)
	redirect := pollDone(t, e, token)
	if redirect != "/wines/scan/"+token+"/existing" {
		t.Fatalf("X-Redirect = %q", redirect)
	}
	rec := e.get(redirect)
	mustContain(t, rec.Body.String(), "You already have this wine. Add bottles to it?", `href="/map?wine=1&amp;add=1"`,
		`href="/wines/new/form?scan=`+token+`&amp;existing=skip"`)

	// The form itself also asks, unless told to skip.
	if rec := e.get("/wines/new/form?scan=" + token); rec.Code != http.StatusSeeOther ||
		rec.Header().Get("Location") != "/wines/scan/"+token+"/existing" {
		t.Errorf("form without skip: %d %q", rec.Code, rec.Header().Get("Location"))
	}
	if rec := e.get("/wines/new/form?scan=" + token + "&existing=skip"); rec.Code != 200 {
		t.Errorf("form with skip: %d", rec.Code)
	}
}

func TestScanExpiredToken(t *testing.T) {
	e := newTestEnv(t, true)
	for _, path := range []string{
		"/wines/scan/nope", "/wines/scan/nope/existing", "/wines/new/form?scan=nope", "/wines/scan/nope/photo/FR",
	} {
		rec := e.get(path)
		if rec.Code != http.StatusNotFound {
			t.Errorf("%s: %d", path, rec.Code)
		}
		if path != "/wines/scan/nope/photo/FR" {
			mustContain(t, rec.Body.String(), "This scan has expired.", `href="/wines/new"`)
		}
	}
	rec := e.get("/wines/scan/nope/status")
	if rec.Header().Get("X-Redirect") != "/wines/scan/nope" {
		t.Errorf("status of expired scan: %d %q", rec.Code, rec.Header().Get("X-Redirect"))
	}
}

func TestScanUploadValidation(t *testing.T) {
	e := newTestEnv(t, true)
	rec := e.postForm("/wines/scan", nil, nil)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("no photos: %d", rec.Code)
	}
	mustContain(t, rec.Body.String(), "Add a front or back photo.")

	rec = e.postForm("/wines/scan", nil, map[string][]byte{"front": []byte("GIF89 nope")})
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("bad image: %d", rec.Code)
	}
	mustContain(t, rec.Body.String(), "Unsupported image format")
	if e.model.imgs != nil {
		t.Error("model was called for an unsupported image")
	}

	// One photo is enough.
	rec = e.postForm("/wines/scan", nil, map[string][]byte{"back": pngBytes(t)})
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("back only: %d", rec.Code)
	}
	// Let the started scan finish so it does not outlive the test's DB.
	pollDone(t, e, strings.TrimPrefix(rec.Header().Get("Location"), "/wines/scan/"))

	big := make([]byte, 33<<20)
	rec = e.postForm("/wines/scan", nil, map[string][]byte{"front": big})
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("too large: %d", rec.Code)
	}
	mustContain(t, rec.Body.String(), "Photos are too large (max 32 MB in total).")
}

func TestScanUploadPageWithoutKey(t *testing.T) {
	e := newTestEnv(t, false)
	if rec := e.get("/wines/scan"); rec.Code != http.StatusNotFound {
		t.Errorf("GET without key: %d", rec.Code)
	}
	if rec := e.postForm("/wines/scan", nil, map[string][]byte{"front": pngBytes(t)}); rec.Code != http.StatusNotFound {
		t.Errorf("POST without key: %d", rec.Code)
	}
	e = newTestEnv(t, true)
	rec := e.get("/wines/scan")
	mustContain(t, rec.Body.String(), `name="front"`, `name="back"`, `name="use_photos"`, "checked")
}

func TestScanFailureShowsMessage(t *testing.T) {
	e := newTestEnv(t, true)
	e.model.raw = "not json"
	token := startScan(t, e, nil)
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		rec := e.get("/wines/scan/" + token + "/status")
		if strings.Contains(rec.Body.String(), "scan-error") {
			mustContain(t, rec.Body.String(), "The AI returned an answer we couldn&#39;t read.", `href="/wines/new"`, `href="/wines/new/form"`)
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("no failure shown")
}

func TestScanExistingMatchWithoutSizeUsesDefault(t *testing.T) {
	e := newTestEnv(t, true)
	e.model.raw = `{"name":"Scanned Mavrud","vintage":2019,"country":"BG","type":"red","sweetness":"dry"}`
	f := validFields() // size 0.75
	f.Set("name", "Scanned Mavrud")
	f.Set("year", "2019")
	if rec := e.postForm("/wines", f, nil); rec.Code != 303 {
		t.Fatalf("seed: %d", rec.Code)
	}
	token := startScan(t, e, nil)
	if redirect := pollDone(t, e, token); redirect != "/wines/scan/"+token+"/existing" {
		t.Fatalf("X-Redirect = %q", redirect)
	}
	rec := e.get("/wines/new/form?scan=" + token + "&existing=skip")
	mustContain(t, rec.Body.String(), "You already have a wine with this name, type, size, country and year")
}
