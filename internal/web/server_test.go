package web

import (
	"strings"

	"github.com/KaloyanTanev/izba/internal/config"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestHealthz(t *testing.T) {
	h := NewServer(Deps{Cfg: config.Config{AllowedHosts: []string{"*"}}})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if rec.Code != 200 || rec.Body.String() != "ok" {
		t.Fatalf("got %d %q", rec.Code, rec.Body.String())
	}
}

func TestCrossOriginPostBlocked(t *testing.T) {
	h := NewServer(Deps{Cfg: config.Config{AllowedHosts: []string{"*"}}})
	req := httptest.NewRequest(http.MethodPost, "/healthz", nil)
	req.Header.Set("Sec-Fetch-Site", "cross-site")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("got %d, want 403", rec.Code)
	}
}

func hostStatus(t *testing.T, h http.Handler, host string) int {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	req.Host = host
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec.Code
}

func TestHostAllowList(t *testing.T) {
	h := NewServer(Deps{Cfg: config.Config{AllowedHosts: []string{"Cellar.Example.com", "proxy.test:9000"}}})
	for _, host := range []string{
		"localhost", "localhost:8086", "127.0.0.1:8086", "127.5.5.5", "[::1]:8080", "::1",
		"10.1.2.3", "172.16.0.9:80", "172.31.255.1", "192.168.1.20:8086",
		"[fd12:3456::1]:8086", "[fe80::1]", "[fe80::1%25en0]:8080", "169.254.1.1",
		"cellar.local", "Mac.LOCAL:8086", "cellar.example.com", "cellar.example.com:443", "proxy.test",
	} {
		if got := hostStatus(t, h, host); got != 200 {
			t.Errorf("host %q: got %d, want 200", host, got)
		}
	}
	for _, host := range []string{
		"example.com", "evil.test:8086", "8.8.8.8", "172.32.0.1", "172.15.0.1", "192.169.1.1",
		"[2001:db8::1]:80", "localhost.evil.com", "evil.com.local.evil.com", "notlocal", "", "[fe00::1]",
	} {
		if got := hostStatus(t, h, host); got != http.StatusMisdirectedRequest {
			t.Errorf("host %q: got %d, want 421", host, got)
		}
	}
}

func TestHostAllowListBlocksPOSTsToo(t *testing.T) {
	h := NewServer(Deps{})
	req := httptest.NewRequest(http.MethodPost, "/wines/new", nil)
	req.Host = "rebound.evil.test"
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusMisdirectedRequest {
		t.Fatalf("got %d, want 421", rec.Code)
	}
}

func TestHostWildcardDisablesCheck(t *testing.T) {
	h := NewServer(Deps{Cfg: config.Config{AllowedHosts: []string{"*"}}})
	if got := hostStatus(t, h, "anything.example.org"); got != 200 {
		t.Fatalf("got %d, want 200", got)
	}
}

// With no Sec-Fetch-Site header (older browsers, curl) the Origin header is
// compared with Host: the same host passes, another is refused.
func TestCrossOriginOriginHeaderWithoutFetchMetadata(t *testing.T) {
	h := NewServer(Deps{Cfg: config.Config{AllowedHosts: []string{"*"}}})
	post := func(origin string) int {
		req := httptest.NewRequest(http.MethodPost, "/healthz", strings.NewReader(""))
		req.Host = "192.168.1.5:8086"
		req.Header.Set("Origin", origin)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec.Code
	}
	if got := post("http://192.168.1.5:8086"); got == http.StatusForbidden {
		t.Errorf("same-host Origin got 403")
	}
	if got := post("http://evil.example"); got != http.StatusForbidden {
		t.Errorf("other-host Origin got %d, want 403", got)
	}
}
