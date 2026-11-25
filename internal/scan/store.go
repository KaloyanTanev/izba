package scan

import (
	"crypto/rand"
	"encoding/hex"
	"sync"
	"time"
)

// Scan statuses and stages.
const (
	StatusPending = "pending"
	StatusDone    = "done"
	StatusFailed  = "error"

	StageReading = "reading"
	StagePlace   = "place"
)

// Scan is the state of one label scan.
type Scan struct {
	Status  string // pending|done|error
	Stage   string // reading|place
	Message string
	Result  *Result
}

type entry struct {
	scan    Scan
	expires time.Time
}

// Store keeps scans in memory for a limited time. Expired entries are swept on
// every access, and every Set renews the entry's lifetime.
type Store struct {
	mu    sync.Mutex
	ttl   time.Duration
	now   func() time.Time
	scans map[string]entry
}

// NewStore creates a Store whose entries live for ttl.
func NewStore(ttl time.Duration) *Store {
	return &Store{ttl: ttl, now: time.Now, scans: map[string]entry{}}
}

// New registers a pending scan and returns its token.
func (s *Store) New() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		panic(err) // crypto/rand does not fail on supported platforms
	}
	tok := hex.EncodeToString(b)
	s.Set(tok, Scan{Status: StatusPending, Stage: StageReading})
	return tok
}

// Get returns the scan for a token, if it exists and has not expired.
func (s *Store) Get(token string) (Scan, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sweep()
	e, ok := s.scans[token]
	return e.scan, ok
}

// Set stores a scan under a token and renews its lifetime.
func (s *Store) Set(token string, sc Scan) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sweep()
	s.scans[token] = entry{scan: sc, expires: s.now().Add(s.ttl)}
}

func (s *Store) sweep() {
	now := s.now()
	for k, e := range s.scans {
		if !now.Before(e.expires) {
			delete(s.scans, k)
		}
	}
}
