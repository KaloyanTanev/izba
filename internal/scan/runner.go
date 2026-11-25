package scan

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net"

	"github.com/KaloyanTanev/izba/internal/places"
)

// Proposer suggests a winery, PDO region and pin; *places.Proposer implements it.
type Proposer interface {
	Propose(ctx context.Context, producer, producerAddress, pdo, country string) places.Proposal
}

// Result is a finished scan: validated fields, a place proposal and, if the
// user asked for it, the uploaded photos keyed "FR" and "BA".
type Result struct {
	Fields   Fields
	Proposal places.Proposal
	Photos   map[string][]byte
}

// Runner runs scans in the background.
type Runner struct {
	Model  Model
	Places Proposer
	Store  *Store
}

// Start launches a scan and returns its token at once. A nil image means that
// photo was not uploaded; the model sees the others, front first.
func (r *Runner) Start(front, back *Image, useAsPhotos bool) string {
	token := r.Store.New()
	var imgs []Image
	if front != nil {
		imgs = append(imgs, *front)
	}
	if back != nil {
		imgs = append(imgs, *back)
	}
	go r.run(token, imgs, front, back, useAsPhotos)
	return token
}

func (r *Runner) run(token string, imgs []Image, front, back *Image, useAsPhotos bool) {
	defer func() {
		if p := recover(); p != nil {
			slog.Error("scan panicked", "panic", p)
			r.fail(token, "Something went wrong while scanning the label.")
		}
	}()
	ctx := context.Background()

	raw, err := r.Model.Extract(ctx, imgs)
	if err != nil {
		slog.Warn("scan: model request failed", "err", err)
		r.fail(token, userMessage(err))
		return
	}
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(raw, &obj); err != nil || obj == nil {
		slog.Warn("scan: unreadable model output", "err", err)
		r.fail(token, userMessage(ErrBadResponse))
		return
	}
	fields := Validate(raw)

	r.Store.Set(token, Scan{Status: StatusPending, Stage: StagePlace})
	proposal := r.Places.Propose(ctx, fields.Producer, fields.ProducerAddress, fields.PDO, fields.Country)

	res := &Result{Fields: fields, Proposal: proposal}
	if useAsPhotos {
		res.Photos = map[string][]byte{}
		if front != nil {
			res.Photos["FR"] = front.Data
		}
		if back != nil {
			res.Photos["BA"] = back.Data
		}
	}
	r.Store.Set(token, Scan{Status: StatusDone, Stage: StagePlace, Result: res})
}

func (r *Runner) fail(token, msg string) {
	r.Store.Set(token, Scan{Status: StatusFailed, Message: msg})
}

// userMessage maps a model error to the text shown to the user.
func userMessage(err error) string {
	var se *StatusError
	var ne net.Error
	switch {
	case errors.Is(err, ErrBadResponse):
		return "The AI returned an answer we couldn't read."
	case errors.As(err, &se):
		switch {
		case se.Code == 401 || se.Code == 403:
			return "The AI service rejected the API key."
		case se.Code == 429:
			return "The AI service is rate-limiting requests. Try again in a minute."
		case se.Code >= 500:
			return "The AI service is having problems. Try again later."
		default:
			return "The AI service rejected the request."
		}
	case errors.Is(err, context.DeadlineExceeded), errors.As(err, &ne) && ne.Timeout():
		return "The AI service took too long to answer."
	default:
		return "Couldn't reach the AI service."
	}
}
