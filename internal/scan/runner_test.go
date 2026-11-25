package scan

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	"github.com/KaloyanTanev/izba/internal/places"
)

type fakeModel struct {
	calls atomic.Int32
	imgs  []Image
	raw   string
	err   error
	boom  bool
}

func (m *fakeModel) Extract(_ context.Context, imgs []Image) (json.RawMessage, error) {
	m.calls.Add(1)
	m.imgs = imgs
	if m.boom {
		panic("model exploded")
	}
	return json.RawMessage(m.raw), m.err
}

type fakeProposer struct {
	producer, address, pdo, country string
	out                             places.Proposal
}

func (p *fakeProposer) Propose(_ context.Context, producer, address, pdo, country string) places.Proposal {
	p.producer, p.address, p.pdo, p.country = producer, address, pdo, country
	return p.out
}

func newRunner(m Model, p Proposer) *Runner {
	return &Runner{Model: m, Places: p, Store: NewStore(time.Minute)}
}

func wait(t *testing.T, s *Store, tok string) Scan {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if sc, ok := s.Get(tok); ok && sc.Status != "pending" {
			return sc
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("scan never finished")
	return Scan{}
}

var (
	front = &Image{Data: []byte("front"), MediaType: "image/jpeg"}
	back  = &Image{Data: []byte("back"), MediaType: "image/png"}
)

func TestRunnerDone(t *testing.T) {
	wid := int64(7)
	m := &fakeModel{raw: `{"name":"Barolo","country":"IT","producer":" Giacomo ","producer_address":"Alba","pdo":"Barolo"}`}
	p := &fakeProposer{out: places.Proposal{WineryID: &wid, LocationSource: "winery"}}
	r := newRunner(m, p)

	tok := r.Start(front, back, true)
	sc := wait(t, r.Store, tok)

	if sc.Status != "done" || sc.Result == nil {
		t.Fatalf("scan: %+v", sc)
	}
	if sc.Result.Fields.Name != "Barolo" || sc.Result.Fields.Country != "IT" {
		t.Fatalf("fields: %+v", sc.Result.Fields)
	}
	if sc.Result.Proposal.WineryID == nil || *sc.Result.Proposal.WineryID != 7 {
		t.Fatalf("proposal: %+v", sc.Result.Proposal)
	}
	if p.producer != "Giacomo" || p.address != "Alba" || p.pdo != "Barolo" || p.country != "IT" {
		t.Fatalf("propose args: %+v", p)
	}
	if string(sc.Result.Photos["FR"]) != "front" || string(sc.Result.Photos["BA"]) != "back" || len(sc.Result.Photos) != 2 {
		t.Fatalf("photos: %v", sc.Result.Photos)
	}
	if n := m.calls.Load(); n != 1 {
		t.Fatalf("Extract called %d times", n)
	}
	if len(m.imgs) != 2 || string(m.imgs[0].Data) != "front" || string(m.imgs[1].Data) != "back" {
		t.Fatalf("image order: %+v", m.imgs)
	}
}

func TestRunnerPhotosOnlyWhenAsked(t *testing.T) {
	m := &fakeModel{raw: `{"name":"X"}`}
	r := newRunner(m, &fakeProposer{})
	sc := wait(t, r.Store, r.Start(front, nil, false))
	if sc.Status != "done" || len(sc.Result.Photos) != 0 {
		t.Fatalf("%+v", sc)
	}
	if len(m.imgs) != 1 {
		t.Fatalf("expected 1 image, got %d", len(m.imgs))
	}
}

func TestRunnerBackOnlyPhotoKey(t *testing.T) {
	m := &fakeModel{raw: `{"name":"X"}`}
	r := newRunner(m, &fakeProposer{})
	sc := wait(t, r.Store, r.Start(nil, back, true))
	if len(sc.Result.Photos) != 1 || string(sc.Result.Photos["BA"]) != "back" {
		t.Fatalf("photos: %v", sc.Result.Photos)
	}
}

func TestRunnerErrorMapping(t *testing.T) {
	tests := []struct {
		err  error
		want string
	}{
		{&StatusError{Code: 401}, "The AI service rejected the API key."},
		{&StatusError{Code: 403}, "The AI service rejected the API key."},
		{&StatusError{Code: 429}, "The AI service is rate-limiting requests. Try again in a minute."},
		{&StatusError{Code: 503}, "The AI service is having problems. Try again later."},
		{context.DeadlineExceeded, "The AI service took too long to answer."},
		{fmt.Errorf("wrapped: %w", context.DeadlineExceeded), "The AI service took too long to answer."},
		{errors.New("dial tcp: connection refused"), "Couldn't reach the AI service."},
		{ErrBadResponse, "The AI returned an answer we couldn't read."},
	}
	for _, tc := range tests {
		m := &fakeModel{err: tc.err}
		r := newRunner(m, &fakeProposer{})
		sc := wait(t, r.Store, r.Start(front, nil, false))
		if sc.Status != "error" || sc.Message != tc.want || sc.Result != nil {
			t.Errorf("%v: got %+v want message %q", tc.err, sc, tc.want)
		}
		if n := m.calls.Load(); n != 1 {
			t.Errorf("%v: Extract called %d times", tc.err, n)
		}
	}
}

func TestRunnerNonObjectAnswerIsUnreadable(t *testing.T) {
	r := newRunner(&fakeModel{raw: `not json`}, &fakeProposer{})
	sc := wait(t, r.Store, r.Start(front, nil, false))
	if sc.Status != "error" || sc.Message != "The AI returned an answer we couldn't read." {
		t.Fatalf("%+v", sc)
	}
}

func TestRunnerPanicBecomesError(t *testing.T) {
	r := newRunner(&fakeModel{boom: true}, &fakeProposer{})
	sc := wait(t, r.Store, r.Start(front, nil, false))
	if sc.Status != "error" || sc.Message == "" {
		t.Fatalf("%+v", sc)
	}
}

func TestRunnerProposerPanicBecomesError(t *testing.T) {
	r := newRunner(&fakeModel{raw: `{"name":"X"}`}, panicProposer{})
	sc := wait(t, r.Store, r.Start(front, nil, false))
	if sc.Status != "error" {
		t.Fatalf("%+v", sc)
	}
}

type panicProposer struct{}

func (panicProposer) Propose(context.Context, string, string, string, string) places.Proposal {
	panic("boom")
}
