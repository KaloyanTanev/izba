package scan

import (
	"testing"
	"time"
)

func TestStoreExpiry(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	s := NewStore(10 * time.Minute)
	s.now = func() time.Time { return now }

	tok := s.New()
	got, ok := s.Get(tok)
	if !ok || got.Status != "pending" || got.Stage != "reading" {
		t.Fatalf("new scan: %+v %v", got, ok)
	}

	now = now.Add(9 * time.Minute)
	s.Set(tok, Scan{Status: "done"}) // refreshes the TTL
	now = now.Add(9 * time.Minute)
	if got, ok := s.Get(tok); !ok || got.Status != "done" {
		t.Fatalf("should still be alive: %+v %v", got, ok)
	}

	now = now.Add(11 * time.Minute)
	if _, ok := s.Get(tok); ok {
		t.Fatal("should have expired")
	}
}

func TestStoreSweepsOthersOnAccess(t *testing.T) {
	now := time.Now()
	s := NewStore(time.Minute)
	s.now = func() time.Time { return now }
	old := s.New()
	now = now.Add(2 * time.Minute)
	s.New() // sweeps
	s.mu.Lock()
	_, present := s.scans[old]
	s.mu.Unlock()
	if present {
		t.Fatal("expired entry not swept")
	}
}

func TestStoreUnknownToken(t *testing.T) {
	if _, ok := NewStore(time.Minute).Get("nope"); ok {
		t.Fatal("unknown token found")
	}
}

func TestStoreTokensUnique(t *testing.T) {
	s := NewStore(time.Minute)
	a, b := s.New(), s.New()
	if a == b || len(a) < 20 {
		t.Fatalf("tokens %q %q", a, b)
	}
}
