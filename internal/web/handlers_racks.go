package web

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/KaloyanTanev/izba/internal/db/q"
	"github.com/KaloyanTanev/izba/internal/racks"
	"github.com/KaloyanTanev/izba/internal/web/views"
)

func (s *server) rackRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /wines/search", s.searchWines)
	mux.HandleFunc("GET /cellar", s.cellarPage)
	mux.HandleFunc("GET /cellar/payload.json", s.cellarPayload)
	mux.HandleFunc("GET /cellar/racks/new", s.newRackForm)
	mux.HandleFunc("POST /cellar/racks", s.createRack)
	mux.HandleFunc("GET /cellar/racks/{id}/edit", s.editRackForm)
	mux.HandleFunc("POST /cellar/racks/{id}", s.updateRack)
	mux.HandleFunc("POST /cellar/racks/{id}/delete", s.deleteRack)
	// The slot picker and the map panel read these two.
	mux.HandleFunc("GET /racks/picker.json", s.pickerJSON)
	mux.HandleFunc("GET /racks/{id}/payload.json", s.rackPayload)
	// Old links keep working.
	mux.HandleFunc("GET /racks", redirectTo("/cellar"))
	mux.HandleFunc("GET /racks/new", redirectTo("/cellar/racks/new"))
	mux.HandleFunc("GET /racks/{id}", s.oldRackLink(""))
	mux.HandleFunc("GET /racks/{id}/edit", s.oldRackLink("/edit"))
	mux.HandleFunc("POST /bottles", s.addBottles)
	// One pattern for /bottles/undo/{token} and /bottles/{id}/{action}: they
	// overlap at /bottles/undo/drink, which ServeMux rejects as ambiguous.
	mux.HandleFunc("POST /bottles/{a}/{b}", s.bottleAction)
}

func pathID(r *http.Request, name string) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue(name), 10, 64)
	return id, err == nil && id > 0
}

// wantsFragment is true for the pages' own fetches (toast.ts postAction),
// which take a toast fragment instead of a redirect.
func wantsFragment(r *http.Request) bool { return r.Header.Get("X-Fragment") == "true" }

func (s *server) cellarPage(w http.ResponseWriter, r *http.Request) {
	s.renderCellar(w, r, http.StatusOK, "")
}

func (s *server) renderCellar(w http.ResponseWriter, r *http.Request, status int, banner string) {
	payload, err := s.Racks.CellarPayload(r.Context())
	if err != nil {
		serverError(w, r, err)
		return
	}
	page := views.Page{Title: "Cellar", Active: "cellar"}
	if len(payload.Racks) > 0 {
		page.Styles, page.Scripts = []string{"cellar.css"}, []string{"cellar.js"}
	}
	render(w, r, status, views.Cellar(views.CellarPage{Page: page, Payload: payload, Banner: banner}))
}

func (s *server) cellarPayload(w http.ResponseWriter, r *http.Request) {
	payload, err := s.Racks.CellarPayload(r.Context())
	if err != nil {
		serverError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, payload)
}

func redirectTo(to string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, to, http.StatusMovedPermanently) }
}

// oldRackLink sends /racks/{id}[/edit] to the Cellar: the rack's own place on
// the page, or its edit form.
func (s *server) oldRackLink(suffix string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := pathID(r, "id")
		if !ok {
			http.NotFound(w, r)
			return
		}
		to := "/cellar#rack-" + strconv.FormatInt(id, 10)
		if suffix != "" {
			to = "/cellar/racks/" + strconv.FormatInt(id, 10) + suffix
		}
		http.Redirect(w, r, to, http.StatusMovedPermanently)
	}
}

func (s *server) renderRackForm(w http.ResponseWriter, r *http.Request, status int, f views.RackFormPage) {
	f.Page = views.Page{Title: "New rack", Active: "cellar"}
	if f.Edit {
		f.Title = "Edit rack"
	}
	if f.Errors == nil {
		f.Errors = map[string]string{}
	}
	render(w, r, status, views.RackForm(f))
}

func (s *server) newRackForm(w http.ResponseWriter, r *http.Request) {
	s.renderRackForm(w, r, http.StatusOK, views.RackFormPage{
		Action: "/cellar/racks", V: map[string]string{"rows": "4", "columns": "6"},
	})
}

// rackInput reads the rack form. Fields that are not whole numbers come back
// as errors and as 0 (which the service rejects too).
func rackInput(r *http.Request) (racks.RackInput, map[string]string, map[string]string) {
	v := map[string]string{
		"name": r.PostFormValue("name"), "location": r.PostFormValue("location"),
		"description": r.PostFormValue("description"),
		"rows":        strings.TrimSpace(r.PostFormValue("rows")), "columns": strings.TrimSpace(r.PostFormValue("columns")),
		"staggered": r.PostFormValue("staggered"),
	}
	errs := map[string]string{}
	in := racks.RackInput{Name: v["name"], Location: v["location"], Description: v["description"],
		Staggered: v["staggered"] != ""}
	for field, dst := range map[string]*int{"rows": &in.Rows, "columns": &in.Columns} {
		n, err := strconv.Atoi(v[field])
		if err != nil {
			errs[field] = "Enter a whole number."
			continue
		}
		*dst = n
	}
	if len(errs) > 0 { // still report the other fields' problems
		for field, msg := range in.Validate() {
			if _, bad := errs[field]; !bad {
				errs[field] = msg
			}
		}
	}
	return in, v, errs
}

func (s *server) createRack(w http.ResponseWriter, r *http.Request) {
	in, v, errs := rackInput(r)
	f := views.RackFormPage{Action: "/cellar/racks", V: v, Errors: errs}
	if len(errs) == 0 {
		_, err := s.Racks.CreateRack(r.Context(), in)
		if err == nil {
			http.Redirect(w, r, "/cellar", http.StatusSeeOther)
			return
		}
		var ve racks.ValidationError
		if !errors.As(err, &ve) {
			serverError(w, r, err)
			return
		}
		f.Errors = ve
	}
	f.Banner = "Please correct the errors below."
	s.renderRackForm(w, r, http.StatusUnprocessableEntity, f)
}

func (s *server) editRackForm(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r, "id")
	if !ok {
		http.NotFound(w, r)
		return
	}
	rack, err := s.Racks.GetRack(r.Context(), id)
	if errors.Is(err, racks.ErrNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		serverError(w, r, err)
		return
	}
	s.renderRackForm(w, r, http.StatusOK, views.RackFormPage{
		Edit: true, Action: "/cellar/racks/" + strconv.FormatInt(id, 10),
		V: map[string]string{
			"name": rack.Name, "location": rack.Location, "description": rack.Description,
			"rows": strconv.Itoa(rack.Rows), "columns": strconv.Itoa(rack.Columns),
			"staggered": map[bool]string{true: "on"}[rack.Staggered],
		},
	})
}

func (s *server) updateRack(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r, "id")
	if !ok {
		http.NotFound(w, r)
		return
	}
	in, v, errs := rackInput(r)
	f := views.RackFormPage{Edit: true, Action: "/cellar/racks/" + strconv.FormatInt(id, 10), V: v, Errors: errs}
	if len(errs) == 0 {
		err := s.Racks.UpdateRack(r.Context(), id, in)
		var ve racks.ValidationError
		switch {
		case err == nil:
			http.Redirect(w, r, "/cellar", http.StatusSeeOther)
			return
		case errors.Is(err, racks.ErrNotFound):
			http.NotFound(w, r)
			return
		case errors.Is(err, racks.ErrRackTooSmall):
			f.Banner = "A bottle sits outside the new size. Move or remove it first."
			s.renderRackForm(w, r, http.StatusUnprocessableEntity, f)
			return
		case errors.As(err, &ve):
			f.Errors = ve
		default:
			serverError(w, r, err)
			return
		}
	}
	f.Banner = "Please correct the errors below."
	s.renderRackForm(w, r, http.StatusUnprocessableEntity, f)
}

func (s *server) deleteRack(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r, "id")
	if !ok {
		http.NotFound(w, r)
		return
	}
	switch err := s.Racks.DeleteRack(r.Context(), id); {
	case err == nil, errors.Is(err, racks.ErrNotFound):
		http.Redirect(w, r, "/cellar", http.StatusSeeOther)
	case errors.Is(err, racks.ErrRackNotEmpty):
		s.renderCellar(w, r, http.StatusConflict, "That rack still holds bottles. Move or remove them before deleting it.")
	default:
		serverError(w, r, err)
	}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func (s *server) rackPayload(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r, "id")
	if !ok {
		http.NotFound(w, r)
		return
	}
	payload, err := s.Racks.Payload(r.Context(), id)
	if errors.Is(err, racks.ErrNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		serverError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, payload)
}

func (s *server) pickerJSON(w http.ResponseWriter, r *http.Request) {
	b, err := s.Racks.PickerJSON(r.Context())
	if err != nil {
		serverError(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(b)
}

// searchLimit caps the rack page's wine search results.
const searchLimit = 20

// searchWines answers the rack page's "Put a bottle here" search.
func (s *server) searchWines(w http.ResponseWriter, r *http.Request) {
	rows, err := s.Q.ListWineNames(r.Context())
	if err != nil {
		serverError(w, r, err)
		return
	}
	// The cellar is small, so filter in Go: SQLite's lower() is ASCII-only and
	// would miss "вино" for "ВИНО".
	query := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("q")))
	var found []q.ListWineNamesRow
	for _, row := range rows {
		if strings.Contains(strings.ToLower(row.Name), query) {
			found = append(found, row)
		}
	}
	slices.SortFunc(found, func(a, b q.ListWineNamesRow) int {
		return cmp.Or(
			cmp.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)),
			cmp.Compare(a.Year.Int64, b.Year.Int64), // a NULL year sorts first
			cmp.Compare(a.ID, b.ID),
		)
	})
	found = found[:min(len(found), searchLimit)]
	type hit struct {
		ID   int64  `json:"id"`
		Name string `json:"name"`
		Year *int64 `json:"year"`
	}
	out := make([]hit, len(found))
	for i, row := range found {
		out[i] = hit{ID: row.ID, Name: row.Name}
		if row.Year.Valid {
			y := row.Year.Int64
			out[i].Year = &y
		}
	}
	writeJSON(w, http.StatusOK, out)
}

// bottleReply answers a bottle action. The pages' fetches get a toast
// fragment; a plain form post is redirected on success.
func bottleReply(w http.ResponseWriter, r *http.Request, status int, t views.ToastView, redirect string) {
	if wantsFragment(r) {
		render(w, r, status, views.Toast(t))
		return
	}
	if status < 400 {
		http.Redirect(w, r, redirect, http.StatusSeeOther)
		return
	}
	http.Error(w, t.Message, status)
}

// bottleErr maps a racks error to a status and message.
func bottleErr(err error) (int, string, bool) {
	switch {
	case errors.Is(err, racks.ErrSlotTaken):
		return http.StatusConflict, racks.ErrSlotTaken.Error(), true
	case errors.Is(err, racks.ErrBadSlot):
		return http.StatusBadRequest, racks.ErrBadSlot.Error(), true
	case errors.Is(err, racks.ErrNotFound):
		return http.StatusNotFound, "That bottle, rack or wine no longer exists.", true
	case errors.Is(err, racks.ErrUndoGone):
		return http.StatusGone, "It is too late to undo that.", true
	}
	return 0, "", false
}

func (s *server) bottleFailed(w http.ResponseWriter, r *http.Request, err error) {
	status, msg, known := bottleErr(err)
	if !known {
		serverError(w, r, err)
		return
	}
	bottleReply(w, r, status, views.ToastView{Message: msg, Error: true}, "/cellar")
}

func (s *server) addBottles(w http.ResponseWriter, r *http.Request) {
	bad := func(msg string) {
		bottleReply(w, r, http.StatusBadRequest, views.ToastView{Message: msg, Error: true}, "/cellar")
	}
	if err := r.ParseForm(); err != nil {
		bad("The form could not be read.")
		return
	}
	wineID, err1 := strconv.ParseInt(r.PostFormValue("wine_id"), 10, 64)
	rackID, err2 := strconv.ParseInt(r.PostFormValue("rack_id"), 10, 64)
	var pairs [][2]int
	err3 := json.Unmarshal([]byte(r.PostFormValue("slots")), &pairs)
	if err1 != nil || err2 != nil || err3 != nil || len(pairs) == 0 {
		bad("Pick a wine, a rack and at least one slot.")
		return
	}
	var price *int64
	if v := strings.TrimSpace(r.PostFormValue("price")); v != "" {
		f, ok := parseFloat(v)
		if !ok || f < 0 {
			bad("Enter the price as a number.")
			return
		}
		c := int64(math.Round(f * 100))
		price = &c
	}
	slots := make([]Slot, len(pairs))
	for i, p := range pairs {
		slots[i] = Slot{Row: p[0], Col: p[1]}
	}
	if err := s.Racks.AddBottles(r.Context(), wineID, rackID, slots, price); err != nil {
		s.bottleFailed(w, r, err)
		return
	}
	msg := "Bottle added."
	if len(slots) > 1 {
		msg = strconv.Itoa(len(slots)) + " bottles added."
	}
	bottleReply(w, r, http.StatusOK, views.ToastView{Message: msg}, "/cellar#rack-"+strconv.FormatInt(rackID, 10))
}

// bottleAction serves POST /bottles/undo/{token} and POST /bottles/{id}/{drink,remove,move}.
func (s *server) bottleAction(w http.ResponseWriter, r *http.Request) {
	a, b := r.PathValue("a"), r.PathValue("b")
	if a == "undo" {
		s.undoBottle(w, r, b)
		return
	}
	id, err := strconv.ParseInt(a, 10, 64)
	if err != nil || id < 1 {
		http.NotFound(w, r)
		return
	}
	switch b {
	case "drink":
		s.takeBottle(w, r, id, "Enjoy! Marked as drunk.", s.Racks.Drink)
	case "remove":
		s.takeBottle(w, r, id, "Bottle removed.", s.Racks.Remove)
	case "move":
		s.moveBottle(w, r, id)
	default:
		http.NotFound(w, r)
	}
}

func (s *server) takeBottle(w http.ResponseWriter, r *http.Request, id int64, msg string, take func(ctx context.Context, id int64) (string, error)) {
	token, err := take(r.Context(), id)
	if err != nil {
		s.bottleFailed(w, r, err)
		return
	}
	bottleReply(w, r, http.StatusOK, views.ToastView{Message: msg, UndoURL: "/bottles/undo/" + url.PathEscape(token)}, "/cellar")
}

func (s *server) undoBottle(w http.ResponseWriter, r *http.Request, token string) {
	if err := s.Racks.Undo(r.Context(), token); err != nil {
		s.bottleFailed(w, r, err)
		return
	}
	bottleReply(w, r, http.StatusOK, views.ToastView{Message: "Bottle put back."}, "/cellar")
}

func (s *server) moveBottle(w http.ResponseWriter, r *http.Request, id int64) {
	if err := r.ParseForm(); err != nil {
		bottleReply(w, r, http.StatusBadRequest, views.ToastView{Message: "The form could not be read.", Error: true}, "/cellar")
		return
	}
	rackID, err1 := strconv.ParseInt(r.PostFormValue("rack_id"), 10, 64)
	row, err2 := strconv.Atoi(r.PostFormValue("row"))
	col, err3 := strconv.Atoi(r.PostFormValue("col"))
	if err1 != nil || err2 != nil || err3 != nil {
		bottleReply(w, r, http.StatusBadRequest, views.ToastView{Message: "Pick a rack and a slot.", Error: true}, "/cellar")
		return
	}
	if err := s.Racks.Move(r.Context(), id, rackID, Slot{Row: row, Col: col}); err != nil {
		s.bottleFailed(w, r, err)
		return
	}
	bottleReply(w, r, http.StatusOK, views.ToastView{Message: "Bottle moved."}, "/cellar#rack-"+strconv.FormatInt(rackID, 10))
}
