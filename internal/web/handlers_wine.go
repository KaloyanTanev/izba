package web

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"

	"github.com/KaloyanTanev/izba/internal/geo"
	"github.com/KaloyanTanev/izba/internal/scan"
	"github.com/KaloyanTanev/izba/internal/vocab"
	"github.com/KaloyanTanev/izba/internal/web/views"
	"github.com/KaloyanTanev/izba/internal/wines"
)

func (s *server) wineRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /wines/new", s.choosePage)
	mux.HandleFunc("GET /wines/new/form", s.newForm)
	mux.HandleFunc("POST /wines", s.createWine)
	mux.HandleFunc("GET /wines/{a}/{b}", s.wineSubpage)
	mux.HandleFunc("POST /wines/{id}", s.updateWine)
	mux.HandleFunc("POST /wines/{id}/delete", s.deleteWine)
}

// wineSubpage serves the three two-segment GET pages under /wines (scan, edit, panel). They are
// dispatched by hand because GET /wines/scan/{token} and GET /wines/{id}/edit
// overlap at /wines/scan/edit, which ServeMux rejects as ambiguous.
func (s *server) wineSubpage(w http.ResponseWriter, r *http.Request) {
	a, b := r.PathValue("a"), r.PathValue("b")
	switch {
	case a == "scan":
		r.SetPathValue("token", b)
		s.scanPage(w, r)
	case b == "edit":
		r.SetPathValue("id", a)
		s.editForm(w, r)
	case b == "panel":
		r.SetPathValue("id", a)
		s.panel(w, r)
	default:
		http.NotFound(w, r)
	}
}

// choosePage is /wines/new: the label camera when scanning is on, else the
// choice page, which then only offers typing it in.
func (s *server) choosePage(w http.ResponseWriter, r *http.Request) {
	if s.Scans != nil {
		render(w, r, http.StatusOK, views.ScanCamera(views.ScanPage{
			Page: views.Page{Title: "Add a wine", Active: "add", Styles: scanStyles, Scripts: []string{"camera.js"}},
		}))
		return
	}
	render(w, r, http.StatusOK, views.Choose(views.ChoosePage{
		Page:        views.Page{Title: "Add a wine", Active: "add", Styles: scanStyles},
		ScanEnabled: s.Scans != nil,
	}))
}

// formState is what the form page is rendered from.
type formState struct {
	Edit        bool
	ID          int64
	V           map[string]string
	L           map[string][]string
	Errors      map[string]string
	ScanToken   string
	Photos      map[string]string // photo URL by kind
	NewWinery   views.NewWineryView
	Banner      string
	DuplicateID int64
}

// lookupFields maps a form field to its lookup table.
var lookupFields = map[string]string{
	"grapes": "grape", "attributes": "attribute", "food_pairings": "food_pairing",
	"sources": "source", "vineyards": "vineyard", "region": "region", "appellation": "appellation",
}

func (s *server) renderForm(w http.ResponseWriter, r *http.Request, status int, st formState) {
	ctx := r.Context()
	f := views.FormPage{
		Page:        views.Page{Title: "Add a wine", Active: "add", Styles: []string{"form-libs.css", "scan.css"}, Scripts: []string{"form.js", "scan.js"}},
		Action:      "/wines",
		Edit:        st.Edit,
		V:           st.V,
		L:           st.L,
		Errors:      st.Errors,
		Banner:      st.Banner,
		DuplicateID: st.DuplicateID,
		MapStyle:    s.Cfg.MapStyleURL,
		ScanToken:   st.ScanToken,
		NewWinery:   st.NewWinery,
		Lookups:     map[string][]views.Option{},
	}
	if st.Edit {
		f.Title = "Edit wine"
		f.Action = "/wines/" + strconv.FormatInt(st.ID, 10)
	}
	if f.Errors == nil {
		f.Errors = map[string]string{}
	}

	for field, table := range lookupFields {
		names, err := s.Wines.LookupNames(ctx, table)
		if err != nil {
			serverError(w, r, err)
			return
		}
		sel := st.L[field]
		if v := st.V[field]; v != "" {
			sel = append(sel[:len(sel):len(sel)], v)
		}
		f.Lookups[field] = views.Opt(withSelected(names, sel)...)
	}
	sizes, err := s.Wines.SizeLiters(ctx)
	if err != nil {
		serverError(w, r, err)
		return
	}
	var sizeNames []string
	for _, l := range sizes {
		sizeNames = append(sizeNames, formatFloat(l))
	}
	for _, n := range withSelected(sizeNames, []string{st.V["size"]}) {
		f.Sizes = append(f.Sizes, views.Option{Value: n, Label: n + " L"})
	}

	f.Countries = countryOptions()
	wineries, err := s.Q.ListWineries(ctx)
	if err != nil {
		serverError(w, r, err)
		return
	}
	for _, wy := range wineries {
		label := wy.Name
		if wy.Country != "" {
			label += " (" + wy.Country + ")"
		}
		f.Wineries = append(f.Wineries, views.Option{Value: strconv.FormatInt(wy.ID, 10), Label: label})
	}
	seen := map[string]bool{}
	var pdoCountries []string
	for _, reg := range s.Regions.All() {
		f.PDO = append(f.PDO, views.Option{Value: strconv.FormatInt(reg.ID, 10), Label: reg.Country + " · " + reg.String()})
		if !seen[reg.Country] {
			seen[reg.Country] = true
			pdoCountries = append(pdoCountries, reg.Country)
		}
	}
	f.PDOCountries = strings.Join(pdoCountries, " ")

	for _, k := range vocab.PhotoKinds {
		f.Photos = append(f.Photos, views.PhotoView{Kind: k.Code, Label: k.Label, URL: st.Photos[k.Code]})
	}
	if !st.Edit {
		j, err := s.Racks.PickerJSON(ctx)
		if err != nil {
			serverError(w, r, err)
			return
		}
		f.RacksJSON = string(j)
	}
	render(w, r, status, views.WineForm(f))
}

// withSelected returns names plus any selected value missing from them
// (case-insensitively), so values from a scan or a failed post stay selectable.
func withSelected(names, selected []string) []string {
	have := map[string]bool{}
	for _, n := range names {
		have[strings.ToLower(n)] = true
	}
	out := append([]string(nil), names...)
	for _, v := range selected {
		if v = strings.TrimSpace(v); v != "" && !have[strings.ToLower(v)] {
			have[strings.ToLower(v)] = true
			out = append(out, v)
		}
	}
	return out
}

func countryOptions() []views.Option {
	var out []views.Option
	for _, code := range geo.CountryCodes() {
		c, _ := geo.Country(code)
		out = append(out, views.Option{Value: code, Label: c.Flag + " " + c.Name})
	}
	sort.SliceStable(out, func(i, j int) bool {
		return out[i].Label[strings.Index(out[i].Label, " "):] < out[j].Label[strings.Index(out[j].Label, " "):]
	})
	return out
}

func formatFloat(f float64) string { return strconv.FormatFloat(f, 'f', -1, 64) }

func (s *server) newForm(w http.ResponseWriter, r *http.Request) {
	token := r.URL.Query().Get("scan")
	if token == "" {
		v, l := emptyValues()
		s.renderForm(w, r, http.StatusOK, formState{V: v, L: l})
		return
	}
	sc, ok := s.scanFor(token)
	if !ok {
		renderExpired(w, r)
		return
	}
	if sc.Status != scan.StatusDone || sc.Result == nil {
		http.Redirect(w, r, "/wines/scan/"+url.PathEscape(token), http.StatusSeeOther)
		return
	}
	if r.URL.Query().Get("existing") != "skip" {
		if _, _, found := s.existingMatch(r.Context(), sc.Result.Fields); found {
			http.Redirect(w, r, "/wines/scan/"+url.PathEscape(token)+"/existing", http.StatusSeeOther)
			return
		}
	}
	v, l, nw := scanValues(sc.Result)
	photos := map[string]string{}
	for kind := range sc.Result.Photos {
		photos[kind] = "/wines/scan/" + url.PathEscape(token) + "/photo/" + kind
	}
	st := formState{V: v, L: l, ScanToken: token, NewWinery: nw, Photos: photos}
	if r.URL.Query().Get("existing") == "skip" {
		st.Banner = "You already have a wine with this name, type, size, country and year — change one of them to save it as a new wine."
	}
	s.renderForm(w, r, http.StatusOK, st)
}

func (s *server) createWine(w http.ResponseWriter, r *http.Request) {
	p := s.parseWineForm(w, r, true)
	st := formState{V: p.V, L: p.L, Errors: p.Errors, ScanToken: p.Token}
	st.Photos = s.scanPhotoURLs(p.Token, p.In.ClearPhotos)
	if sc, ok := s.scanFor(p.Token); ok && sc.Result != nil {
		_, _, st.NewWinery = scanValues(sc.Result)
		st.NewWinery.Checked = p.CreateWinery
	}
	if len(p.Errors) > 0 {
		st.Banner = "Please correct the errors below."
		s.renderForm(w, r, http.StatusUnprocessableEntity, st)
		return
	}
	id, err := s.Wines.Create(r.Context(), p.In)
	if s.saveFailed(w, r, err, &st) {
		return
	}
	dest := fmt.Sprintf("/map?wine=%d", id)
	// The wine save above and AddBottles are deliberately two transactions: a
	// taken slot must not lose the wine the user just filled in. The wine stays
	// saved and the redirect opens its panel with the slot error.
	if len(p.Slots) > 0 {
		if err := s.Racks.AddBottles(r.Context(), id, p.RackID, p.Slots, p.In.PriceCents); err != nil {
			msg := "The bottles could not be added. Add them from the wine's panel."
			if errors.Is(err, ErrSlotTaken) {
				msg = ErrSlotTaken.Error()
			} else {
				slog.Error("add bottles", "wine", id, "err", err)
			}
			dest += "&add=1&slot_error=" + url.QueryEscape(msg)
		}
	}
	http.Redirect(w, r, dest, http.StatusSeeOther)
}

// saveFailed handles an error from Create or Update, re-rendering the form for
// the ones the user can fix. It reports whether the request is finished.
func (s *server) saveFailed(w http.ResponseWriter, r *http.Request, err error, st *formState) bool {
	if err == nil {
		return false
	}
	var dup wines.ErrDuplicate
	var ve wines.ValidationError
	switch {
	case errors.As(err, &dup):
		st.Banner = "You already have this wine."
		st.DuplicateID = dup.ID
		s.renderForm(w, r, http.StatusUnprocessableEntity, *st)
	case errors.As(err, &ve):
		st.Errors = ve
		st.Banner = "Please correct the errors below."
		s.renderForm(w, r, http.StatusUnprocessableEntity, *st)
	case errors.Is(err, wines.ErrNotFound):
		http.NotFound(w, r)
	default:
		serverError(w, r, err)
	}
	return true
}

func wineID(r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	return id, err == nil && id > 0
}

func (s *server) editForm(w http.ResponseWriter, r *http.Request) {
	id, ok := wineID(r)
	if !ok {
		http.NotFound(w, r)
		return
	}
	wine, err := s.Wines.Get(r.Context(), id)
	if errors.Is(err, wines.ErrNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		serverError(w, r, err)
		return
	}
	v, l := wineValues(wine)
	s.renderForm(w, r, http.StatusOK, formState{Edit: true, ID: id, V: v, L: l, Photos: winePhotoURLs(wine)})
}

func (s *server) updateWine(w http.ResponseWriter, r *http.Request) {
	id, ok := wineID(r)
	if !ok {
		http.NotFound(w, r)
		return
	}
	wine, err := s.Wines.Get(r.Context(), id)
	if errors.Is(err, wines.ErrNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		serverError(w, r, err)
		return
	}
	p := s.parseWineForm(w, r, false)
	st := formState{Edit: true, ID: id, V: p.V, L: p.L, Errors: p.Errors, Photos: winePhotoURLs(wine)}
	if len(p.Errors) > 0 {
		st.Banner = "Please correct the errors below."
		if p.V["name"] == "" && p.Errors["photos"] != "" { // the body was never read
			st.V, st.L = wineValues(wine)
		}
		s.renderForm(w, r, http.StatusUnprocessableEntity, st)
		return
	}
	if s.saveFailed(w, r, s.Wines.Update(r.Context(), id, p.In), &st) {
		return
	}
	http.Redirect(w, r, fmt.Sprintf("/map?wine=%d", id), http.StatusSeeOther)
}

func (s *server) deleteWine(w http.ResponseWriter, r *http.Request) {
	id, ok := wineID(r)
	if !ok {
		http.NotFound(w, r)
		return
	}
	if err := s.Wines.Delete(r.Context(), id); err != nil && !errors.Is(err, wines.ErrNotFound) {
		serverError(w, r, err)
		return
	}
	http.Redirect(w, r, "/map", http.StatusSeeOther)
}

// existingMatch finds a saved wine with the scanned name, type, size, country and year.
func (s *server) existingMatch(ctx context.Context, f scan.Fields) (id int64, name string, found bool) {
	if f.Name == "" || f.WineType == "" || f.Country == "" {
		return 0, "", false
	}
	// The form saves a missing size as the default, so match on that too.
	size, _ := parseFloat(defaultSize)
	if f.SizeLiters != nil {
		size = *f.SizeLiters
	}
	id, ok, err := s.Wines.FindDuplicate(ctx, f.Name, f.WineType, size, f.Country, f.Year)
	if err != nil {
		slog.Warn("existing wine check failed", "err", err)
		return 0, "", false
	}
	if !ok {
		return 0, "", false
	}
	if w, err := s.Wines.Get(ctx, id); err == nil {
		name = w.Name
	}
	return id, name, true
}
