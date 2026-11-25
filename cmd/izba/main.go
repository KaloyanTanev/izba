package main

import (
	"context"
	"database/sql"
	"errors"
	"flag"
	"fmt"
	"log"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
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
	"github.com/KaloyanTanev/izba/internal/web"
	"github.com/KaloyanTanev/izba/internal/wines"
)

const usage = `usage: izba <command>

  serve [--fake-scan]   run the web app (--fake-scan: dev only, canned scans)`

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, usage)
		os.Exit(2)
	}
	var err error
	switch os.Args[1] {
	case "serve":
		err = serve()
	default:
		fmt.Fprintln(os.Stderr, usage)
		os.Exit(2)
	}
	if err != nil {
		log.Fatal(err)
	}
}

// app is what every command needs: the open database and the services on it.
type app struct {
	cfg   config.Config
	db    *sql.DB
	q     *q.Queries
	idx   *regions.Index
	store photos.Store
	wines *wines.Service
	racks *racks.Service
}

// openApp opens and migrates the database under cfg.DataDir. Call close last:
// it lets SQLite checkpoint the WAL.
func openApp(ctx context.Context) (a *app, closeFn func() error, err error) {
	cfg := config.Load()
	if err := os.MkdirAll(cfg.DataDir, 0o755); err != nil {
		return nil, nil, err
	}
	d, err := db.Open(filepath.Join(cfg.DataDir, "cellar.db"))
	if err != nil {
		return nil, nil, err
	}
	if err := db.Migrate(d); err != nil {
		d.Close()
		return nil, nil, err
	}
	idx, err := regions.Load(ctx, d)
	if err != nil {
		d.Close()
		return nil, nil, fmt.Errorf("load regions: %w", err)
	}
	qq := q.New(d)
	store := photos.Store{Dir: cfg.DataDir}
	return &app{
		cfg: cfg, db: d, q: qq, idx: idx, store: store,
		wines: &wines.Service{DB: d, Q: qq, Regions: idx, Photos: store},
		racks: &racks.Service{DB: d, Q: qq, Regions: idx},
	}, d.Close, nil
}

func serve() (err error) {
	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	fakeScan := fs.Bool("fake-scan", false, "dev only: scan with a canned model, no AI key or network (used by the e2e tests)")
	if err := fs.Parse(os.Args[2:]); err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	a, closeApp, err := openApp(ctx)
	if err != nil {
		return err
	}
	defer func() {
		if cerr := closeApp(); cerr != nil && err == nil {
			err = cerr
		}
	}()
	cfg, qq, idx := a.cfg, a.q, a.idx
	if *fakeScan {
		cfg.GeocoderURL = "" // no Nominatim calls
	}
	deps := web.Deps{
		Cfg:     cfg,
		DB:      a.db,
		Q:       qq,
		Regions: idx,
		Photos:  a.store,
		Wines:   a.wines,
		Racks:   a.racks,
	}
	switch {
	case *fakeScan:
		slog.Warn("--fake-scan: every scan returns the same canned wine (dev only)")
		deps.Scans = &scan.Runner{
			Model:  fakeModel{},
			Places: &places.Proposer{Q: qq, Regions: idx, Geo: geocode.New(qq, cfg.GeocoderURL, cfg.GeocoderUserAgent, nil)},
			Store:  scan.NewStore(6 * time.Hour),
		}
	case cfg.AIAPIKey != "":
		deps.Scans = &scan.Runner{
			Model:  scan.NewAnthropic(cfg.AIAPIKey, cfg.AIModel),
			Places: &places.Proposer{Q: qq, Regions: idx, Geo: geocode.New(qq, cfg.GeocoderURL, cfg.GeocoderUserAgent, nil)},
			Store:  scan.NewStore(6 * time.Hour),
		}
	default:
		slog.Info("AI_API_KEY is not set: label scanning is disabled")
	}

	// No WriteTimeout: photo uploads and downloads can be slow on a phone.
	srv := &http.Server{
		Addr:              cfg.ListenAddr,
		Handler:           web.NewServer(deps),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       120 * time.Second,
	}
	errc := make(chan error, 1)
	go func() { errc <- srv.ListenAndServe() }()
	slog.Info("listening", "addr", cfg.ListenAddr)

	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}
	slog.Info("shutting down")
	// In-flight scans are not awaited: they live only in memory, a restart drops
	// pending scans by design, and each one ends on its own when its AI call returns.
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
