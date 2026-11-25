package web

import (
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"slices"

	"github.com/KaloyanTanev/izba/internal/photos"
	"github.com/KaloyanTanev/izba/internal/scan"
	"github.com/KaloyanTanev/izba/internal/web/views"
)

func (s *server) scanRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /wines/scan", s.scanUploadPage)
	mux.HandleFunc("POST /wines/scan", s.scanStart)
	mux.HandleFunc("GET /wines/scan/{token}/status", s.scanStatus)
	mux.HandleFunc("GET /wines/scan/{token}/existing", s.scanExisting)
	mux.HandleFunc("GET /wines/scan/{token}/photo/{kind}", s.scanPhoto)
}

var scanStyles = []string{"scan.css"}

var scanUploadMeta = views.Page{Title: "Scan a label", Active: "add", Styles: scanStyles, Scripts: []string{"scan.js"}}

func (s *server) scanUploadPage(w http.ResponseWriter, r *http.Request) {
	if s.Scans == nil {
		http.NotFound(w, r)
		return
	}
	render(w, r, http.StatusOK, views.ScanUpload(views.ScanPage{Page: scanUploadMeta}))
}

func (s *server) uploadError(w http.ResponseWriter, r *http.Request, msg string) {
	render(w, r, http.StatusUnprocessableEntity, views.ScanUpload(views.ScanPage{Page: scanUploadMeta, Error: msg}))
}

// scanStart validates the photos, converts them to JPEG for the model and
// starts the scan.
func (s *server) scanStart(w http.ResponseWriter, r *http.Request) {
	if s.Scans == nil {
		http.NotFound(w, r)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxUpload)
	if err := r.ParseMultipartForm(maxUpload); err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			s.uploadError(w, r, msgTooLarge)
		} else {
			s.uploadError(w, r, "Add a front or back photo.")
		}
		return
	}
	var imgs [2]*scan.Image
	for i, name := range []string{"front", "back"} {
		data, err := formFile(r, name)
		if err != nil {
			s.uploadError(w, r, "The photo could not be read.")
			return
		}
		if data == nil {
			continue
		}
		full, _, err := photos.Process(data)
		if errors.Is(err, photos.ErrUnsupported) {
			s.uploadError(w, r, "Unsupported image format")
			return
		}
		if err != nil {
			serverError(w, r, err)
			return
		}
		imgs[i] = &scan.Image{Data: full, MediaType: photos.MediaType}
	}
	if imgs[0] == nil && imgs[1] == nil {
		s.uploadError(w, r, "Add a front or back photo.")
		return
	}
	token := s.Scans.Start(imgs[0], imgs[1], r.FormValue("use_photos") == "on")
	http.Redirect(w, r, "/wines/scan/"+token, http.StatusSeeOther)
}

func (s *server) scanFor(token string) (scan.Scan, bool) {
	if s.Scans == nil || token == "" {
		return scan.Scan{}, false
	}
	return s.Scans.Store.Get(token)
}

func renderExpired(w http.ResponseWriter, r *http.Request) {
	render(w, r, http.StatusNotFound, views.ScanExpired(views.Page{Title: "Scan expired", Active: "add", Styles: scanStyles}))
}

func stageText(sc scan.Scan) string {
	if sc.Stage == scan.StagePlace {
		return "Finding the winery…"
	}
	return "Reading the label…"
}

func (s *server) scanPage(w http.ResponseWriter, r *http.Request) {
	token := r.PathValue("token")
	sc, ok := s.scanFor(token)
	if !ok {
		renderExpired(w, r)
		return
	}
	render(w, r, http.StatusOK, views.ScanWaiting(views.ScanPage{
		Page: views.Page{Title: "Scanning the label", Active: "add", Styles: scanStyles, Scripts: []string{"scan.js"}}, Token: token, Stage: stageText(sc),
	}))
}

// scanStatus is polled by scan.ts. A finished scan answers with an X-Redirect
// header naming the next page, a failed one with the message, a running one
// with the polling element again.
func (s *server) scanStatus(w http.ResponseWriter, r *http.Request) {
	token := r.PathValue("token")
	sc, ok := s.scanFor(token)
	if !ok {
		// The page itself explains that the scan has expired.
		w.Header().Set("X-Redirect", "/wines/scan/"+url.PathEscape(token))
		return
	}
	switch sc.Status {
	case scan.StatusDone:
		dest := "/wines/new/form?scan=" + url.QueryEscape(token)
		if sc.Result != nil {
			if _, _, found := s.existingMatch(r.Context(), sc.Result.Fields); found {
				dest = "/wines/scan/" + url.PathEscape(token) + "/existing"
			}
		}
		w.Header().Set("X-Redirect", dest)
	case scan.StatusFailed:
		render(w, r, http.StatusOK, views.ScanFailed(sc.Message))
	default:
		render(w, r, http.StatusOK, views.ScanProgress(token, stageText(sc)))
	}
}

func (s *server) scanExisting(w http.ResponseWriter, r *http.Request) {
	token := r.PathValue("token")
	sc, ok := s.scanFor(token)
	if !ok {
		renderExpired(w, r)
		return
	}
	if sc.Result == nil {
		http.Redirect(w, r, "/wines/scan/"+url.PathEscape(token), http.StatusSeeOther)
		return
	}
	id, name, found := s.existingMatch(r.Context(), sc.Result.Fields)
	if !found {
		http.Redirect(w, r, "/wines/new/form?scan="+url.QueryEscape(token), http.StatusSeeOther)
		return
	}
	render(w, r, http.StatusOK, views.ScanExisting(views.ScanPage{
		Page: views.Page{Title: "Existing wine", Active: "add", Styles: scanStyles}, Token: token, ExistingID: id, ExistingName: name,
	}))
}

// scanPhoto serves a scan's photo preview from memory.
func (s *server) scanPhoto(w http.ResponseWriter, r *http.Request) {
	sc, ok := s.scanFor(r.PathValue("token"))
	kind := r.PathValue("kind")
	if !ok || sc.Result == nil || !slices.Contains([]string{"FR", "BA"}, kind) {
		http.NotFound(w, r)
		return
	}
	data := sc.Result.Photos[kind]
	if data == nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", photos.MediaType)
	w.Header().Set("Cache-Control", "private, max-age=3600")
	if _, err := w.Write(data); err != nil {
		slog.Debug("scan photo write", "err", err)
	}
}
