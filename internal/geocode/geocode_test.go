package geocode

import (
	"context"
	"database/sql"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/KaloyanTanev/izba/internal/db"
	"github.com/KaloyanTanev/izba/internal/db/q"
	"github.com/KaloyanTanev/izba/internal/geo"
)

type fakeClock struct {
	t      time.Time
	sleeps []time.Duration
}

func (c *fakeClock) now() time.Time { return c.t }
func (c *fakeClock) sleep(d time.Duration) {
	c.sleeps = append(c.sleeps, d)
	c.t = c.t.Add(d)
}

type env struct {
	g     *Geocoder
	db    *sql.DB
	clock *fakeClock
	hits  *atomic.Int32
	last  *atomic.Pointer[http.Request]
}

// newEnv serves body for every request and counts requests.
func newEnv(t *testing.T, body string) *env {
	t.Helper()
	hits := &atomic.Int32{}
	last := &atomic.Pointer[http.Request]{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		last.Store(r)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return newEnvURL(t, srv.URL, hits, last, srv.Client())
}

func newEnvURL(t *testing.T, url string, hits *atomic.Int32, last *atomic.Pointer[http.Request], hc *http.Client) *env {
	t.Helper()
	d, err := db.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	if err := db.Migrate(d); err != nil {
		t.Fatal(err)
	}
	clock := &fakeClock{t: time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)}
	g := New(q.New(d), url, "izba-test/1.0", hc)
	g.now, g.sleep = clock.now, clock.sleep
	return &env{g: g, db: d, clock: clock, hits: hits, last: last}
}

const good = `[{"place_rank": 19, "lon": "24.0075", "lat": "43.675"}]`

func TestGeocodeHit(t *testing.T) {
	e := newEnv(t, good)
	p, ok := e.g.Geocode(context.Background(), []string{"Pleven, Bulgaria"}, " BG ")
	if !ok || p != (geo.Point{Lon: 24.0075, Lat: 43.675}) {
		t.Fatalf("got %v %v", p, ok)
	}
	r := e.last.Load()
	if r.URL.Path != "/search" {
		t.Errorf("path = %q", r.URL.Path)
	}
	v := r.URL.Query()
	if v.Get("format") != "jsonv2" || v.Get("limit") != "1" || v.Get("countrycodes") != "bg" || v.Get("q") != "Pleven, Bulgaria" {
		t.Errorf("query = %v", v)
	}
	if ua := r.Header.Get("User-Agent"); ua != "izba-test/1.0" {
		t.Errorf("User-Agent = %q", ua)
	}
}

func TestGeocodeRejects(t *testing.T) {
	cases := map[string]string{
		"empty list":       `[]`,
		"object":           `{"place_rank": 19, "lon": "1", "lat": "2"}`,
		"string":           `"hello"`,
		"junk":             `<html>nope`,
		"array of strings": `["a"]`,
		"null":             `null`,
		"low rank":         `[{"place_rank": 8, "lon": "1", "lat": "2"}]`,
		"missing rank":     `[{"lon": "1", "lat": "2"}]`,
		"nan":              `[{"place_rank": 19, "lon": "NaN", "lat": "2"}]`,
		"lon out of range": `[{"place_rank": 19, "lon": "181", "lat": "2"}]`,
		"lat out of range": `[{"place_rank": 19, "lon": "1", "lat": "-91"}]`,
		"non numeric":      `[{"place_rank": 19, "lon": "x", "lat": "2"}]`,
		"missing lat":      `[{"place_rank": 19, "lon": "1"}]`,
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			e := newEnv(t, body)
			if p, ok := e.g.Geocode(context.Background(), []string{"x"}, "bg"); ok {
				t.Fatalf("expected no result, got %v", p)
			}
		})
	}
}

func TestGeocodeHTTPError(t *testing.T) {
	hits := &atomic.Int32{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		http.Error(w, "boom", http.StatusInternalServerError)
	}))
	defer srv.Close()
	e := newEnvURL(t, srv.URL, hits, &atomic.Pointer[http.Request]{}, srv.Client())
	if _, ok := e.g.Geocode(context.Background(), []string{"x"}, "bg"); ok {
		t.Fatal("expected no result")
	}
	// Errors are not cached, so a retry hits the server again.
	e.g.Geocode(context.Background(), []string{"x"}, "bg")
	if hits.Load() != 2 {
		t.Fatalf("hits = %d, want 2", hits.Load())
	}
}

func TestGeocodeTimeout(t *testing.T) {
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-release:
		case <-r.Context().Done():
		}
	}))
	defer srv.Close()
	defer close(release)
	hc := &http.Client{Timeout: 50 * time.Millisecond}
	e := newEnvURL(t, srv.URL, &atomic.Int32{}, &atomic.Pointer[http.Request]{}, hc)
	start := time.Now()
	if _, ok := e.g.Geocode(context.Background(), []string{"x"}, "bg"); ok {
		t.Fatal("expected no result")
	}
	if time.Since(start) > 5*time.Second {
		t.Fatal("did not time out")
	}
}

func TestDefaultClientTimeout(t *testing.T) {
	g := New(nil, "http://x", "ua", nil)
	if g.hc.Timeout != 10*time.Second {
		t.Fatalf("timeout = %v", g.hc.Timeout)
	}
}

func TestEmptyBaseURL(t *testing.T) {
	g := New(nil, "", "ua", nil)
	if p, ok := g.Geocode(context.Background(), []string{"x"}, "bg"); ok || p != (geo.Point{}) {
		t.Fatalf("got %v %v", p, ok)
	}
}

func TestSkipsEmptyAndDuplicateQueries(t *testing.T) {
	e := newEnv(t, `[]`)
	e.g.Geocode(context.Background(), []string{"", "  ", "a", " a ", "a", "b"}, "bg")
	if e.hits.Load() != 2 {
		t.Fatalf("hits = %d, want 2", e.hits.Load())
	}
}

func TestFirstResolvingQueryWins(t *testing.T) {
	n := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n++
		if r.URL.Query().Get("q") == "second" {
			_, _ = w.Write([]byte(good))
			return
		}
		_, _ = w.Write([]byte(`[]`))
	}))
	defer srv.Close()
	e := newEnvURL(t, srv.URL, &atomic.Int32{}, &atomic.Pointer[http.Request]{}, srv.Client())
	p, ok := e.g.Geocode(context.Background(), []string{"first", "second", "third"}, "bg")
	if !ok || !p.Valid() || n != 2 {
		t.Fatalf("p=%v ok=%v requests=%d", p, ok, n)
	}
}

func TestRateLimit(t *testing.T) {
	e := newEnv(t, `[]`)
	e.g.Geocode(context.Background(), []string{"a"}, "bg")
	if len(e.clock.sleeps) != 0 {
		t.Fatalf("first call slept: %v", e.clock.sleeps)
	}
	e.g.Geocode(context.Background(), []string{"b"}, "bg") // 0 ms later
	if len(e.clock.sleeps) != 1 || e.clock.sleeps[0] < time.Second {
		t.Fatalf("sleeps = %v, want one >= 1s", e.clock.sleeps)
	}
	e.clock.t = e.clock.t.Add(5 * time.Second)
	e.g.Geocode(context.Background(), []string{"c"}, "bg")
	if len(e.clock.sleeps) != 1 {
		t.Fatalf("slept after a long gap: %v", e.clock.sleeps)
	}
}

func TestCacheHitMakesNoRequest(t *testing.T) {
	e := newEnv(t, good)
	want, _ := e.g.Geocode(context.Background(), []string{"a"}, "BG")
	p, ok := e.g.Geocode(context.Background(), []string{"a"}, "bg ")
	if !ok || p != want || e.hits.Load() != 1 {
		t.Fatalf("p=%v ok=%v hits=%d", p, ok, e.hits.Load())
	}
}

func TestMissIsCached(t *testing.T) {
	e := newEnv(t, `[]`)
	e.g.Geocode(context.Background(), []string{"a"}, "bg")
	if _, ok := e.g.Geocode(context.Background(), []string{"a"}, "bg"); ok {
		t.Fatal("expected no result")
	}
	if e.hits.Load() != 1 {
		t.Fatalf("hits = %d, want 1", e.hits.Load())
	}
}

func TestCacheKeyIncludesCountry(t *testing.T) {
	e := newEnv(t, good)
	e.g.Geocode(context.Background(), []string{"a"}, "bg")
	e.g.Geocode(context.Background(), []string{"a"}, "ro")
	if e.hits.Load() != 2 {
		t.Fatalf("hits = %d, want 2", e.hits.Load())
	}
}

func TestCacheExpiresAfter30Days(t *testing.T) {
	e := newEnv(t, good)
	e.g.Geocode(context.Background(), []string{"a"}, "bg")
	row, err := q.New(e.db).GetGeocodeCache(context.Background(), q.GetGeocodeCacheParams{Query: "a", Country: "bg"})
	if err != nil {
		t.Fatal(err)
	}
	if want := e.clock.t.Add(30 * 24 * time.Hour).Format(time.RFC3339); row.ExpiresAt != want {
		t.Fatalf("expires_at = %q, want %q", row.ExpiresAt, want)
	}

	e.clock.t = e.clock.t.Add(30*24*time.Hour - time.Second)
	e.g.Geocode(context.Background(), []string{"a"}, "bg")
	if e.hits.Load() != 1 {
		t.Fatalf("hits = %d before expiry, want 1", e.hits.Load())
	}
	e.clock.t = e.clock.t.Add(2 * time.Second)
	if _, ok := e.g.Geocode(context.Background(), []string{"a"}, "bg"); !ok {
		t.Fatal("expected refreshed hit")
	}
	if e.hits.Load() != 2 {
		t.Fatalf("hits = %d after expiry, want 2", e.hits.Load())
	}
}

func TestCacheFailureCarriesOn(t *testing.T) {
	e := newEnv(t, good)
	e.db.Close() // every cache read and write now fails
	p, ok := e.g.Geocode(context.Background(), []string{"a"}, "bg")
	if !ok || !p.Valid() {
		t.Fatalf("got %v %v", p, ok)
	}
	e.g.Geocode(context.Background(), []string{"a"}, "bg")
	if e.hits.Load() != 2 {
		t.Fatalf("hits = %d, want 2 (uncached)", e.hits.Load())
	}
}
