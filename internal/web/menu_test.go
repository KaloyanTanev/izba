package web

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
)

func TestMenu(t *testing.T) {
	e := newTestEnv(t, false)
	loc := e.newRack(t, "Menu rack", "4", "4")
	var slots []string
	for i := 0; i < 17; i++ {
		id := e.newWine(t, fmt.Sprintf("Menu Wine %d", i))
		if i < 16 {
			slots = append(slots, fmt.Sprintf("[%d,%d]", i/4+1, i%4+1))
			if rec := e.addBottle(t, id, loc, "["+slots[i]+"]"); rec.Code != http.StatusOK {
				t.Fatalf("add bottle = %d %s", rec.Code, rec.Body)
			}
		}
	}
	rec := e.get("/")
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}
	body := rec.Body.String()
	mustContain(t, body, "Izba", `href="/map"`, `href="/cellar"`, `href="/wines/new"`, "17 WINES · 16 AVAILABLE")
	if strings.Contains(body, "topbar") {
		t.Error("menu must not render the top bar")
	}
}

func TestMenuEmpty(t *testing.T) {
	e := newTestEnv(t, false)
	mustContain(t, e.get("/").Body.String(), "0 WINES · 0 AVAILABLE")
}

func TestMenuSingular(t *testing.T) {
	e := newTestEnv(t, false)
	loc := e.newRack(t, "One rack", "1", "2")
	// Two bottles of one wine: still one wine available.
	if rec := e.addBottle(t, e.newWine(t, "Only Wine"), loc, "[[1,1],[1,2]]"); rec.Code != http.StatusOK {
		t.Fatalf("add bottles = %d %s", rec.Code, rec.Body)
	}
	mustContain(t, e.get("/").Body.String(), "1 WINE · 1 AVAILABLE")
}

func TestMapRoute(t *testing.T) {
	e := newTestEnv(t, false)
	rec := e.get("/map")
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}
	body := rec.Body.String()
	mustContain(t, body, `id="map"`, `class="topbar`, `href="/map"`)
}

func TestOldMapLinkRedirects(t *testing.T) {
	e := newTestEnv(t, false)
	rec := e.get("/?wine=5&add=1&slot_error=x")
	if rec.Code != http.StatusFound || rec.Header().Get("Location") != "/map?wine=5&add=1&slot_error=x" {
		t.Errorf("got %d %q", rec.Code, rec.Header().Get("Location"))
	}
}

func TestManifestAndIcons(t *testing.T) {
	e := newTestEnv(t, false)
	rec := e.get("/manifest.webmanifest")
	if rec.Code != http.StatusOK || !strings.HasPrefix(rec.Header().Get("Content-Type"), "application/manifest+json") {
		t.Errorf("manifest = %d %q", rec.Code, rec.Header().Get("Content-Type"))
	}
	for _, p := range []string{"/static/icon-180.png", "/static/icon-512.png"} {
		if rec := e.get(p); rec.Code != http.StatusOK {
			t.Errorf("%s = %d", p, rec.Code)
		}
	}
}
