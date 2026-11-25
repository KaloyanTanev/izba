// Package web holds the HTTP server.
package web

import (
	"bytes"
	"cmp"
	"context"
	"database/sql"
	"embed"
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"net/http"
	"path/filepath"
	"strings"

	"github.com/a-h/templ"

	"github.com/KaloyanTanev/izba/internal/config"
	"github.com/KaloyanTanev/izba/internal/db/q"
	"github.com/KaloyanTanev/izba/internal/photos"
	"github.com/KaloyanTanev/izba/internal/regions"
	"github.com/KaloyanTanev/izba/internal/scan"
	"github.com/KaloyanTanev/izba/internal/web/views"
	"github.com/KaloyanTanev/izba/internal/wines"
)

// static holds the front-end bundles. The dist folder is built by
// `go run ./cmd/assets` and git-ignored; a committed dist/.keep keeps the
// embed pattern valid on a fresh clone, so go vet and go test work without a build.
//
//go:embed all:static
var static embed.FS

// Deps are the server's dependencies. Scans is nil without an AI key.
type Deps struct {
	Cfg     config.Config
	DB      *sql.DB
	Q       *q.Queries
	Wines   *wines.Service
	Scans   *scan.Runner
	Regions *regions.Index
	Photos  photos.Store
	Racks   RackService
}

type server struct{ Deps }

// NewServer builds the root handler. The Host allow-list is outermost, then
// cross-origin protection, in front of every route.
func NewServer(d Deps) http.Handler {
	s := &server{d}
	views.SiteName = cmp.Or(d.Cfg.CellarName, "Izba")
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = w.Write([]byte("ok"))
	})

	mux.HandleFunc("GET /manifest.webmanifest", manifest(views.SiteName))

	sub, err := fs.Sub(static, "static")
	if err != nil {
		panic(err)
	}
	mux.Handle("GET /static/", noListing(http.StripPrefix("/static/", http.FileServerFS(sub))))
	mux.Handle("GET /photos/", noListing(http.StripPrefix("/photos/",
		http.FileServer(http.Dir(filepath.Join(d.Cfg.DataDir, "photos"))))))
	if tiles := tileProxy(d.Cfg.MapStyleURL); tiles != nil {
		mux.Handle("GET /tiles/", tiles)
	}

	s.wineRoutes(mux)
	s.scanRoutes(mux)
	s.rackRoutes(mux)
	s.homeRoutes(mux)
	return hostAllowList(d.Cfg.AllowedHosts)(http.NewCrossOriginProtection().Handler(mux))
}

// noListing answers 404 for directory paths, so file servers never list folders.
func noListing(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/") {
			http.NotFound(w, r)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// render writes a templ component with the given status. The page is
// rendered to a buffer first so a template error never sends half a page.
func render(w http.ResponseWriter, r *http.Request, status int, c templ.Component) {
	var buf bytes.Buffer
	if err := c.Render(r.Context(), &buf); err != nil {
		slog.Error("render", "path", r.URL.Path, "err", err)
		http.Error(w, "Internal server error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write(buf.Bytes())
}

func serverError(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, context.Canceled) {
		// The browser went away (navigated off, closed the tab): nobody is listening.
		slog.Debug("request canceled", "method", r.Method, "path", r.URL.Path)
		return
	}
	slog.Error("request failed", "method", r.Method, "path", r.URL.Path, "err", err)
	http.Error(w, "Internal server error", http.StatusInternalServerError)
}

// manifest serves the web app manifest, which names the app after the cellar
// for "Add to Home Screen".
func manifest(name string) http.HandlerFunc {
	body, err := json.Marshal(map[string]any{
		"name":             name,
		"short_name":       name,
		"start_url":        "/",
		"display":          "standalone",
		"background_color": "#fbf6ec",
		"theme_color":      "#fbf6ec",
		"icons": []map[string]string{
			{"src": "/static/icon-180.png", "sizes": "180x180", "type": "image/png"},
			{"src": "/static/icon-512.png", "sizes": "512x512", "type": "image/png"},
		},
	})
	if err != nil {
		panic(err)
	}
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/manifest+json")
		_, _ = w.Write(body)
	}
}
