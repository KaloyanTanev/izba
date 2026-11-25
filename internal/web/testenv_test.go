package web

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/KaloyanTanev/izba/internal/config"
	"github.com/KaloyanTanev/izba/internal/db"
	"github.com/KaloyanTanev/izba/internal/db/q"
	"github.com/KaloyanTanev/izba/internal/geocode"
	"github.com/KaloyanTanev/izba/internal/photos"
	"github.com/KaloyanTanev/izba/internal/places"
	"github.com/KaloyanTanev/izba/internal/racks"
	"github.com/KaloyanTanev/izba/internal/regions"
	"github.com/KaloyanTanev/izba/internal/scan"
	"github.com/KaloyanTanev/izba/internal/wines"
)

// fakeModel returns canned JSON and records the images it was given.
type fakeModel struct {
	raw  string
	imgs []scan.Image
}

func (m *fakeModel) Extract(_ context.Context, imgs []scan.Image) (json.RawMessage, error) {
	m.imgs = imgs
	return json.RawMessage(m.raw), nil
}

const scannedJSON = `{"name":"Scanned Mavrud","vintage":2019,"country":"BG","type":"red","sweetness":"dry",
"size":0.75,"producer":"AHINORA WINES Ltd.","producer_address":"Selanovtsi, Bulgaria","grapes":["Mavrud"]}`

type testEnv struct {
	h     http.Handler
	deps  Deps
	model *fakeModel
	dir   string
}

func newTestEnv(t *testing.T, withScans bool) *testEnv {
	t.Helper()
	d, err := db.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	if err := db.Migrate(d); err != nil {
		t.Fatal(err)
	}
	idx, err := regions.Load(context.Background(), d)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	qq := q.New(d)
	store := photos.Store{Dir: dir}
	deps := Deps{
		Cfg:     config.Config{DataDir: dir, MapStyleURL: "https://tiles.example/style", AllowedHosts: []string{"*"}},
		DB:      d,
		Q:       qq,
		Regions: idx,
		Photos:  store,
		Wines:   &wines.Service{DB: d, Q: qq, Regions: idx, Photos: store},
		Racks:   &racks.Service{DB: d, Q: qq, Regions: idx},
	}
	model := &fakeModel{raw: scannedJSON}
	if withScans {
		deps.Scans = &scan.Runner{
			Model:  model,
			Places: &places.Proposer{Q: qq, Regions: idx, Geo: geocode.New(qq, "", "test", nil)},
			Store:  scan.NewStore(time.Hour),
		}
	}
	return &testEnv{h: NewServer(deps), deps: deps, model: model, dir: dir}
}

func (e *testEnv) do(req *http.Request) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, req)
	return rec
}

func (e *testEnv) get(path string) *httptest.ResponseRecorder {
	return e.do(httptest.NewRequest(http.MethodGet, path, nil))
}

// postForm sends a multipart POST. files maps a field name to file bytes.
func (e *testEnv) postForm(path string, fields url.Values, files map[string][]byte) *httptest.ResponseRecorder {
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	for k, vs := range fields {
		for _, v := range vs {
			_ = mw.WriteField(k, v)
		}
	}
	for k, data := range files {
		fw, _ := mw.CreateFormFile(k, k+".png")
		_, _ = fw.Write(data)
	}
	_ = mw.Close()
	req := httptest.NewRequest(http.MethodPost, path, &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	return e.do(req)
}

func pngBytes(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 8, 8))
	for x := range 8 {
		img.Set(x, x, color.RGBA{200, 0, 0, 255})
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func validFields() url.Values {
	return url.Values{
		"name": {"Mavrud Reserve"}, "wine_type": {"RE"}, "category": {"DR"}, "country": {"BG"}, "size": {"0.75"},
	}
}

func mustContain(t *testing.T, body string, subs ...string) {
	t.Helper()
	for _, s := range subs {
		if !strings.Contains(body, s) {
			t.Errorf("body does not contain %q", s)
		}
	}
}

func httptestPost(path string, body *strings.Reader) *http.Request {
	return httptest.NewRequest(http.MethodPost, path, body)
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }
