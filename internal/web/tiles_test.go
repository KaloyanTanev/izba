package web

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestTilesProxyForwardsToTheStyleOrigin(t *testing.T) {
	var gotPath, gotCookie, gotHost string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath, gotCookie, gotHost = r.URL.RequestURI(), r.Header.Get("Cookie"), r.Host
		w.Header().Set("Cache-Control", "max-age=3600")
		w.Header().Set("Content-Type", "application/vnd.mapbox-vector-tile")
		w.Header().Set("Set-Cookie", "track=1")
		_, _ = w.Write([]byte("tile"))
	}))
	defer upstream.Close()

	env := newTestEnv(t, false)
	env.deps.Cfg.MapStyleURL = upstream.URL + "/styles/liberty"
	h := NewServer(env.deps)

	req := httptest.NewRequest(http.MethodGet, "/tiles/planet/2026/5/17/11.pbf?v=1", nil)
	req.Header.Set("Cookie", "session=secret")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	body, _ := io.ReadAll(rec.Body)
	if rec.Code != http.StatusOK || string(body) != "tile" {
		t.Fatalf("got %d %q", rec.Code, body)
	}
	if gotPath != "/planet/2026/5/17/11.pbf?v=1" {
		t.Errorf("upstream path = %q", gotPath)
	}
	if gotCookie != "" {
		t.Errorf("cookie forwarded upstream: %q", gotCookie)
	}
	if gotHost != upstream.Listener.Addr().String() {
		t.Errorf("upstream host = %q", gotHost)
	}
	if rec.Header().Get("Cache-Control") != "max-age=3600" {
		t.Errorf("cache header not passed through: %q", rec.Header().Get("Cache-Control"))
	}
	if rec.Header().Get("Set-Cookie") != "" {
		t.Errorf("upstream cookie passed to the browser")
	}
	if rec.Header().Get("Content-Security-Policy") != "sandbox; default-src 'none'" ||
		rec.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Errorf("missing sandbox headers: %v", rec.Header())
	}
}

func TestTilesProxyRefusesPages(t *testing.T) {
	for _, status := range []int{http.StatusOK, http.StatusNotFound} {
		upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.WriteHeader(status)
			_, _ = w.Write([]byte("<script>alert(1)</script>"))
		}))
		env := newTestEnv(t, false)
		env.deps.Cfg.MapStyleURL = upstream.URL + "/styles/liberty"
		rec := httptest.NewRecorder()
		NewServer(env.deps).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/tiles/x.html", nil))
		upstream.Close()
		if rec.Code != http.StatusBadGateway || strings.Contains(rec.Body.String(), "script") {
			t.Errorf("upstream %d html: got %d %q", status, rec.Code, rec.Body.String())
		}
	}
}

func TestTilesProxyOffWithoutStyle(t *testing.T) {
	env := newTestEnv(t, false)
	env.deps.Cfg.MapStyleURL = ""
	h := NewServer(env.deps)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/tiles/planet", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("got %d, want 404", rec.Code)
	}
}

func TestTilesProxyIsGetOnly(t *testing.T) {
	env := newTestEnv(t, false)
	rec := env.do(httptest.NewRequest(http.MethodPost, "/tiles/planet", nil))
	if rec.Code != http.StatusMethodNotAllowed && rec.Code != http.StatusForbidden {
		t.Fatalf("got %d, want 405 or 403", rec.Code)
	}
}
