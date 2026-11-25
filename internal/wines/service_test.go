package wines

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/KaloyanTanev/izba/internal/db"
	"github.com/KaloyanTanev/izba/internal/db/q"
	"github.com/KaloyanTanev/izba/internal/geo"
	"github.com/KaloyanTanev/izba/internal/photos"
	"github.com/KaloyanTanev/izba/internal/regions"
)

var selanovtsi = geo.Point{Lon: 24.0075, Lat: 43.675}

type env struct {
	*Service
	dir string
}

func newEnv(t *testing.T) env {
	t.Helper()
	d, err := db.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	if err := db.Migrate(d); err != nil {
		t.Fatal(err)
	}
	idx, err := regions.Load(context.Background(), d)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	return env{&Service{DB: d, Q: q.New(d), Regions: idx, Photos: photos.Store{Dir: dir}}, dir}
}

func base() Input {
	return Input{Name: "Mavrud", WineType: "RE", Category: "DR", Country: "BG", SizeLiters: 0.75}
}

func ip(n int) *int { return &n }

func (e env) region(t *testing.T, country, name string) *regions.Region {
	t.Helper()
	for _, r := range e.Regions.All() {
		if r.Country == country && r.Name == name {
			return r
		}
	}
	t.Fatalf("no region %s/%s", country, name)
	return nil
}

func (e env) create(t *testing.T, in Input) int64 {
	t.Helper()
	id, err := e.Create(context.Background(), in)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	return id
}

func (e env) get(t *testing.T, id int64) Wine {
	t.Helper()
	w, err := e.Get(context.Background(), id)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	return w
}

func pngBytes(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 40, 60))
	for x := range 40 {
		for y := range 60 {
			img.Set(x, y, color.RGBA{R: uint8(x * 6), G: uint8(y * 4), B: 90, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func (e env) count(t *testing.T, query string, args ...any) int {
	t.Helper()
	var n int
	if err := e.DB.QueryRow(query, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func countFiles(t *testing.T, dir string) int {
	t.Helper()
	n := 0
	_ = filepath.WalkDir(dir, func(_ string, d os.DirEntry, _ error) error {
		if d != nil && !d.IsDir() {
			n++
		}
		return nil
	})
	return n
}

func TestSharedWineryAndDerivedPlace(t *testing.T) {
	e := newEnv(t)
	a := base()
	a.NewWineryName, a.NewWineryLocation = "AHINORA WINES Ltd.", &selanovtsi
	idA := e.create(t, a)
	b := base()
	b.Name, b.NewWineryName = "Dimyat", "Ahinora Wines"
	idB := e.create(t, b)

	wa, wb := e.get(t, idA), e.get(t, idB)
	if wa.Winery == nil || wb.Winery == nil || wa.Winery.ID != wb.Winery.ID {
		t.Fatalf("wineries differ: %+v %+v", wa.Winery, wb.Winery)
	}
	if wa.PDORegion == nil || wa.PDORegion.Name != "Vratsa" || wa.PDORegionSource != "winery" {
		t.Fatalf("region = %v %q", wa.PDORegion, wa.PDORegionSource)
	}
	if wa.LocationSource != "winery" || wa.Location == nil || *wa.Location != selanovtsi {
		t.Fatalf("pin = %v %q", wa.Location, wa.LocationSource)
	}
	if wb.PDORegion == nil || wb.PDORegionSource != "winery" {
		t.Fatalf("second wine region = %v %q", wb.PDORegion, wb.PDORegionSource)
	}
}

func TestEmptyWineryNameIsValidationError(t *testing.T) {
	e := newEnv(t)
	in := base()
	in.NewWineryName = "..."
	_, err := e.Create(context.Background(), in)
	var ve ValidationError
	if !errors.As(err, &ve) || ve["new_winery_name"] != "Enter a real winery name" {
		t.Fatalf("err = %v", err)
	}
}

func TestFreeTextRegionClearedOnlyWhenCountryHasPDO(t *testing.T) {
	e := newEnv(t)
	bg := base()
	bg.Region = "Storgozia"
	us := base()
	us.Country, us.Region, us.Appellation = "US", "Napa Valley", "Oakville"
	bgW, usW := e.get(t, e.create(t, bg)), e.get(t, e.create(t, us))
	if bgW.Region != "" {
		t.Errorf("BG region = %q, want empty", bgW.Region)
	}
	if usW.Region != "Napa Valley" || usW.Appellation != "Oakville" {
		t.Errorf("US region/appellation = %q/%q", usW.Region, usW.Appellation)
	}
}

func TestManualRegionSticks(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	in := base()
	in.NewWineryName, in.NewWineryLocation = "Ahinora Wines", &selanovtsi
	id := e.create(t, in)

	other := e.region(t, "BG", "Lovech")
	if other.ID == *ptrID(e.get(t, id).PDORegion) {
		t.Fatal("test regions collide")
	}
	in.WineryID = &e.get(t, id).Winery.ID
	in.NewWineryName = ""
	in.PDORegionID, in.PDORegionChanged = &other.ID, true
	if err := e.Update(ctx, id, in); err != nil {
		t.Fatal(err)
	}
	w := e.get(t, id)
	if w.PDORegion == nil || w.PDORegion.ID != other.ID || w.PDORegionSource != "manual" {
		t.Fatalf("after manual change: %v %q", w.PDORegion, w.PDORegionSource)
	}

	// A later save posts the stored value back, unchanged, with its source.
	in.PDORegionChanged, in.PDORegionSource = false, "manual"
	if err := e.Update(ctx, id, in); err != nil {
		t.Fatal(err)
	}
	w = e.get(t, id)
	if w.PDORegion.ID != other.ID || w.PDORegionSource != "manual" {
		t.Fatalf("manual region lost: %v %q", w.PDORegion, w.PDORegionSource)
	}

	// Even a lost source falls back to the saved "manual".
	in.PDORegionSource = "bogus"
	if err := e.Update(ctx, id, in); err != nil {
		t.Fatal(err)
	}
	if w = e.get(t, id); w.PDORegion.ID != other.ID || w.PDORegionSource != "manual" {
		t.Fatalf("bogus source: %v %q", w.PDORegion, w.PDORegionSource)
	}

	// Clearing it by hand stays cleared.
	in.PDORegionID, in.PDORegionChanged, in.PDORegionSource = nil, true, ""
	if err := e.Update(ctx, id, in); err != nil {
		t.Fatal(err)
	}
	in.PDORegionChanged = false
	if err := e.Update(ctx, id, in); err != nil {
		t.Fatal(err)
	}
	if w = e.get(t, id); w.PDORegion != nil || w.PDORegionSource != "manual" {
		t.Fatalf("cleared region = %v %q", w.PDORegion, w.PDORegionSource)
	}
}

func ptrID(r *regions.Region) *int64 {
	if r == nil {
		return new(int64)
	}
	return &r.ID
}

func TestLocationChangeIsManual(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	in := base()
	in.NewWineryName, in.NewWineryLocation = "Ahinora Wines", &selanovtsi
	id := e.create(t, in)

	picked := geo.Point{Lon: 25.5, Lat: 42.5}
	in.Location, in.LocationChanged = &picked, true
	if err := e.Update(ctx, id, in); err != nil {
		t.Fatal(err)
	}
	w := e.get(t, id)
	if w.LocationSource != "manual" || w.Location == nil || *w.Location != picked {
		t.Fatalf("pin = %v %q", w.Location, w.LocationSource)
	}
	// Saved again with the manual pin posted back: the winery does not take over.
	in.LocationChanged, in.LocationSource = false, "manual"
	if err := e.Update(ctx, id, in); err != nil {
		t.Fatal(err)
	}
	if w = e.get(t, id); w.LocationSource != "manual" || *w.Location != picked {
		t.Fatalf("pin after resave = %v %q", w.Location, w.LocationSource)
	}
}

func TestRegionPointPinAndFallbacks(t *testing.T) {
	e := newEnv(t)
	vratsa := e.region(t, "BG", "Vratsa")
	in := base()
	in.PDORegionID, in.PDORegionSource = &vratsa.ID, "label"
	w := e.get(t, e.create(t, in))
	if w.LocationSource != "region" || w.Location == nil || *w.Location != vratsa.Point {
		t.Fatalf("pin = %v %q", w.Location, w.LocationSource)
	}

	// No location and no region: the pin falls back to the country centroid.
	in = base()
	in.Name, in.Country = "Plain", "FR"
	w = e.get(t, e.create(t, in))
	c, _ := geo.Country("FR")
	if w.Location != nil || w.Pin == nil || *w.Pin != c.Centroid {
		t.Fatalf("location %v pin %v", w.Location, w.Pin)
	}
	list, err := e.List(context.Background())
	if err != nil || len(list) != 2 {
		t.Fatalf("List = %d, %v", len(list), err)
	}
}

func TestEmptySweetnessSaves(t *testing.T) {
	e := newEnv(t)
	in := base()
	in.Category = ""
	if w := e.get(t, e.create(t, in)); w.Category != "" {
		t.Fatalf("category = %q", w.Category)
	}
	in.Category = "XX"
	var ve ValidationError
	if _, err := e.Create(context.Background(), in); !errors.As(err, &ve) || ve["category"] == "" {
		t.Fatalf("bad category err = %v", err)
	}
}

func TestLookupsCreatedOnceCaseInsensitive(t *testing.T) {
	e := newEnv(t)
	a := base()
	a.Grapes, a.Attributes, a.Vineyards = []string{"Mavrud", "mavrud", "Rubin"}, []string{"Organic"}, []string{"Hill"}
	a.FoodPairings, a.Sources = []string{"Lamb roast"}, []string{"Shop"}
	b := base()
	b.Name = "Other"
	b.Grapes, b.Attributes, b.Vineyards = []string{"MAVRUD"}, []string{"organic"}, []string{"HILL"}
	b.FoodPairings, b.Sources = []string{"lamb ROAST"}, []string{"SHOP"}
	e.create(t, a)
	idB := e.create(t, b)
	for _, table := range []string{"grape", "attribute", "vineyard", "food_pairing", "source"} {
		var n int
		if err := e.DB.QueryRow("SELECT count(*) FROM " + table).Scan(&n); err != nil {
			t.Fatal(err)
		}
		want := 1
		if table == "grape" {
			want = 2
		}
		if n != want {
			t.Errorf("%s rows = %d, want %d", table, n, want)
		}
	}
	w := e.get(t, idB)
	if len(w.Grapes) != 1 || w.Grapes[0] != "Mavrud" || w.Vineyards[0] != "Hill" {
		t.Errorf("lookups = %v %v", w.Grapes, w.Vineyards)
	}
}

func TestFindDuplicateAndErrDuplicate(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	in := base()
	in.Year = ip(2019)
	id := e.create(t, in)

	got, ok, err := e.FindDuplicate(ctx, "MAVRUD", "RE", 0.75, "bg", ip(2019))
	if err != nil || !ok || got != id {
		t.Fatalf("FindDuplicate = %d %v %v", got, ok, err)
	}
	if _, ok, _ := e.FindDuplicate(ctx, "Mavrud", "RE", 0.75, "BG", ip(2020)); ok {
		t.Error("a different year must not be a duplicate")
	}
	if _, ok, _ := e.FindDuplicate(ctx, "Mavrud", "RE", 1.5, "BG", ip(2019)); ok {
		t.Error("a different size must not be a duplicate")
	}

	dup := in
	dup.Name = "  mavrud "
	_, err = e.Create(ctx, dup)
	var ed ErrDuplicate
	if !errors.As(err, &ed) || ed.ID != id {
		t.Fatalf("err = %v", err)
	}
	dup.Year = ip(2020)
	other := e.create(t, dup)

	// Updating onto another wine's identity is a duplicate; onto its own is fine.
	dup.Year = ip(2019)
	if err := e.Update(ctx, other, dup); !errors.As(err, &ed) || ed.ID != id {
		t.Fatalf("update err = %v", err)
	}
	if err := e.Update(ctx, id, in); err != nil {
		t.Fatalf("self update: %v", err)
	}
	// Wines without a year clash too.
	nv := base()
	nv.Name = "NV"
	e.create(t, nv)
	if _, err := e.Create(ctx, nv); !errors.As(err, &ed) {
		t.Fatalf("no-year duplicate err = %v", err)
	}
}

func TestSizeRowCreatedForNewSize(t *testing.T) {
	e := newEnv(t)
	in := base()
	in.SizeLiters = 0.75
	w := e.get(t, e.create(t, in))
	if w.SizeLiters != 0.75 {
		t.Fatalf("size = %v", w.SizeLiters)
	}
	in.Name, in.SizeLiters = "Big", 6
	w = e.get(t, e.create(t, in))
	if w.SizeLiters != 6 {
		t.Fatalf("size = %v", w.SizeLiters)
	}
	if n := e.count(t, "SELECT count(*) FROM size"); n != 9 {
		t.Fatalf("size rows = %d, want 9", n)
	}
}

func TestValidation(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	cases := []struct {
		name  string
		edit  func(*Input)
		field string
	}{
		{"serving temp inverted", func(in *Input) { in.ServingTempMin, in.ServingTempMax = ip(20), ip(10) }, "serving_temp_max"},
		{"serving temp range", func(in *Input) { in.ServingTempMin = ip(1) }, "serving_temp_min"},
		{"body 6", func(in *Input) { in.Body = ip(6) }, "body"},
		{"acidity 0", func(in *Input) { in.Acidity = ip(0) }, "acidity"},
		{"drink window", func(in *Input) { in.DrinkFrom, in.DrinkUntil = ip(2030), ip(2025) }, "drink_until"},
		{"drink year range", func(in *Input) { in.DrinkFrom = ip(1800) }, "drink_from"},
		{"pairing in both", func(in *Input) { in.PairingsGreat, in.PairingsGood = []string{"beef", "pasta"}, []string{"pasta"} }, "pairings"},
		{"unknown pairing", func(in *Input) { in.PairingsGood = []string{"cake"} }, "pairings"},
		{"year too early", func(in *Input) { in.Year = ip(1899) }, "year"},
		{"year in future", func(in *Input) { in.Year = ip(9999) }, "year"},
		{"abv", func(in *Input) { v := 101.0; in.ABV = &v }, "abv"},
		{"months", func(in *Input) { in.BarrelMonths = ip(121) }, "barrel_months"},
		{"decant", func(in *Input) { in.DecantMinutes = ip(241) }, "decant_minutes"},
		{"rating", func(in *Input) { in.Rating = ip(6) }, "rating"},
		{"size zero", func(in *Input) { in.SizeLiters = 0 }, "size"},
		{"size huge", func(in *Input) { in.SizeLiters = 30.5 }, "size"},
		{"no name", func(in *Input) { in.Name = " " }, "name"},
		{"bad type", func(in *Input) { in.WineType = "XX" }, "wine_type"},
		{"subtype of another type", func(in *Input) { in.WineType, in.Subtype = "RE", "petnat" }, "subtype"},
		{"unknown subtype", func(in *Input) { in.WineType, in.Subtype = "SP", "cava" }, "subtype"},
		{"no country", func(in *Input) { in.Country = "" }, "country"},
		{"bad country", func(in *Input) { in.Country = "ZZ" }, "country"},
		{"bad source", func(in *Input) { in.BarrelSource = "guess" }, "barrel_source"},
		{"unknown pdo region", func(in *Input) { id := int64(999999); in.PDORegionID = &id }, "pdo_region"},
		{"unknown winery", func(in *Input) { id := int64(999999); in.WineryID = &id }, "winery"},
		{"bad photo kind", func(in *Input) { in.Photos = map[string][]byte{"XX": {1}} }, "photo_XX"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			in := base()
			c.edit(&in)
			_, err := e.Create(ctx, in)
			var ve ValidationError
			if !errors.As(err, &ve) || ve[c.field] == "" {
				t.Fatalf("err = %v, want a %s error", err, c.field)
			}
		})
	}
	if n := e.count(t, "SELECT count(*) FROM wine"); n != 0 {
		t.Fatalf("%d wines saved by invalid input", n)
	}
	// Boundary values pass.
	ok := base()
	ok.ServingTempMin, ok.ServingTempMax = ip(2), ip(25)
	ok.Body, ok.Year, ok.Rating = ip(5), ip(1900), ip(5)
	ok.DrinkFrom, ok.DrinkUntil = ip(2200), ip(2200)
	e.create(t, ok)
}

func TestRoundTripAllFields(t *testing.T) {
	e := newEnv(t)
	abv, price := 13.5, int64(1250)
	drinkBy := mustDate(t, "2031-05-01")
	in := Input{
		Name: "Reserve", WineType: "RE", Category: "DR", Country: "BG", Colour: "red",
		BarrelSource: "label", BottleSource: "assumed", SizeLiters: 1.5,
		Year: ip(2018), ABV: &abv, Body: ip(4), Acidity: ip(3), Tannin: ip(5), BarrelMonths: ip(12), BottleMonths: ip(6),
		ServingTempMin: ip(16), ServingTempMax: ip(18), DecantMinutes: ip(30), DrinkFrom: ip(2024), DrinkUntil: ip(2035),
		Rating: ip(4), DrinkBy: &drinkBy, PriceCents: &price, TastingNotes: "dark", Comment: "gift",
		Grapes: []string{"Mavrud"}, PairingsGreat: []string{"beef"}, PairingsGood: []string{"lamb"},
		NewWineryName: "Ahinora", NewWineryAddress: "Selanovtsi",
	}
	w := e.get(t, e.create(t, in))
	if w.Name != "Reserve" || w.Colour != "red" || w.BarrelSource != "label" || w.SizeLiters != 1.5 ||
		*w.Year != 2018 || *w.ABV != 13.5 || *w.Tannin != 5 || *w.PriceCents != 1250 ||
		w.DrinkBy.Format("2006-01-02") != "2031-05-01" || w.Winery.Address != "Selanovtsi" ||
		len(w.PairingsGreat) != 1 || w.PairingsGreat[0] != "beef" || w.PairingsGood[0] != "lamb" ||
		w.TastingNotes != "dark" || w.CreatedAt == "" {
		t.Fatalf("wine = %+v", w)
	}
	// Update clears optionals and bumps updated_at handling.
	if _, err := e.DB.Exec("UPDATE wine SET updated_at = '2000-01-01 00:00:00'"); err != nil {
		t.Fatal(err)
	}
	if err := e.Update(context.Background(), w.ID, base()); err != nil {
		t.Fatal(err)
	}
	u := e.get(t, w.ID)
	if u.Year != nil || u.ABV != nil || u.DrinkBy != nil || u.PriceCents != nil || u.Colour != "" ||
		len(u.Grapes) != 0 || len(u.PairingsGreat) != 0 || u.Winery != nil || u.UpdatedAt == "2000-01-01 00:00:00" {
		t.Fatalf("after clear: %+v", u)
	}
}

func TestGetMissing(t *testing.T) {
	e := newEnv(t)
	if _, err := e.Get(context.Background(), 42); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Get err = %v", err)
	}
	if err := e.Update(context.Background(), 42, base()); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Update err = %v", err)
	}
	if err := e.Delete(context.Background(), 42); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Delete err = %v", err)
	}
}

func TestPhotosSaveReplaceClear(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	in := base()
	in.Photos = map[string][]byte{"FR": pngBytes(t), "BA": pngBytes(t)}
	id := e.create(t, in)
	w := e.get(t, id)
	if len(w.Photos) != 2 || !strings.HasPrefix(w.Photos["FR"].URL, "/photos/") || strings.Contains(w.Photos["FR"].URL, "/photos/photos/") ||
		strings.Contains(w.Photos["FR"].ThumbURL, "/photos/photos/") || w.Photos["FR"].ThumbURL == "" {
		t.Fatalf("photos = %+v", w.Photos)
	}
	if n := countFiles(t, e.dir); n != 4 {
		t.Fatalf("files = %d, want 4", n)
	}
	oldFR := w.Photos["FR"].URL

	in.Photos = map[string][]byte{"FR": pngBytes(t)}
	in.ClearPhotos = []string{"BA"}
	if err := e.Update(ctx, id, in); err != nil {
		t.Fatal(err)
	}
	w = e.get(t, id)
	if len(w.Photos) != 1 || w.Photos["FR"].URL == oldFR {
		t.Fatalf("photos = %+v", w.Photos)
	}
	if n := countFiles(t, e.dir); n != 2 {
		t.Fatalf("files after replace+clear = %d, want 2", n)
	}
	// A save without photo input leaves them alone.
	in.Photos, in.ClearPhotos = nil, nil
	if err := e.Update(ctx, id, in); err != nil {
		t.Fatal(err)
	}
	if w = e.get(t, id); len(w.Photos) != 1 {
		t.Fatalf("photos lost: %+v", w.Photos)
	}
}

func TestBadImageRollsBackEverything(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	in := base()
	in.Photos = map[string][]byte{"FR": pngBytes(t), "BA": []byte("not an image")}
	_, err := e.Create(ctx, in)
	var ve ValidationError
	if !errors.As(err, &ve) || ve["photo_BA"] != "Unsupported image format" {
		t.Fatalf("err = %v", err)
	}
	if n := e.count(t, "SELECT count(*) FROM wine"); n != 0 || countFiles(t, e.dir) != 0 {
		t.Fatalf("wines %d, files %d; want nothing left behind", n, countFiles(t, e.dir))
	}
	// Same on update: the wine keeps its old photo and no new files remain.
	in.Photos = map[string][]byte{"FR": pngBytes(t)}
	id := e.create(t, in)
	in.Photos = map[string][]byte{"FR": pngBytes(t), "LF": []byte("junk")}
	if err := e.Update(ctx, id, in); !errors.As(err, &ve) {
		t.Fatalf("update err = %v", err)
	}
	if got := countFiles(t, e.dir); got != 2 {
		t.Fatalf("files = %d, want 2", got)
	}
}

func TestDeleteRemovesBottlesAndPhotoFiles(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	in := base()
	in.Photos = map[string][]byte{"FR": pngBytes(t), "LB": pngBytes(t)}
	id := e.create(t, in)
	keep := base()
	keep.Name = "Keeper"
	keep.Photos = map[string][]byte{"FR": pngBytes(t)}
	keepID := e.create(t, keep)

	if _, err := e.DB.Exec("INSERT INTO rack (id, name, rows, columns) VALUES (1, 'Cellar', 3, 3)"); err != nil {
		t.Fatal(err)
	}
	for _, c := range []int{1, 2} {
		if _, err := e.DB.Exec("INSERT INTO bottle (rack_id, row, col, wine_id) VALUES (1, 1, ?, ?)", c, id); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := e.DB.Exec("INSERT INTO bottle (rack_id, row, col, wine_id) VALUES (1, 2, 1, ?)", keepID); err != nil {
		t.Fatal(err)
	}
	if w := e.get(t, id); len(w.Bottles) != 2 || w.Bottles[0].RackName != "Cellar" || w.Bottles[1].Col != 2 {
		t.Fatalf("bottles = %+v", w.Bottles)
	}

	if err := e.Delete(ctx, id); err != nil {
		t.Fatal(err)
	}
	bottles := e.count(t, "SELECT count(*) FROM bottle WHERE wine_id = ?", id)
	photoRows := e.count(t, "SELECT count(*) FROM photo WHERE wine_id = ?", id)
	if bottles != 0 || photoRows != 0 {
		t.Fatalf("bottles %d, photo rows %d", bottles, photoRows)
	}
	if n := countFiles(t, e.dir); n != 2 { // only the other wine's photo and thumbnail
		t.Fatalf("files = %d, want 2", n)
	}
	if _, err := os.Stat(filepath.Join(e.dir, "photos", strconv.FormatInt(id, 10))); !os.IsNotExist(err) {
		t.Fatalf("wine photo dir still there: %v", err)
	}
	if w := e.get(t, keepID); len(w.Bottles) != 1 || len(w.Photos) != 1 {
		t.Fatalf("other wine damaged: %+v", w)
	}
}

func TestListOrdersAndHydratesEveryWine(t *testing.T) {
	e := newEnv(t)
	b := base()
	b.Name, b.Grapes = "beta", []string{"X"}
	a := base()
	a.Name, a.Grapes, a.PairingsGreat = "Alpha", []string{"Y"}, []string{"pork"}
	e.create(t, b)
	e.create(t, a)
	list, err := e.List(context.Background())
	if err != nil || len(list) != 2 {
		t.Fatalf("List = %d, %v", len(list), err)
	}
	if list[0].Name != "Alpha" || list[0].Grapes[0] != "Y" || list[0].PairingsGreat[0] != "pork" || list[1].Grapes[0] != "X" {
		t.Fatalf("list = %+v", list)
	}
}

func TestRepeatedPairingKeysAreDeduplicated(t *testing.T) {
	e := newEnv(t)
	in := base()
	in.PairingsGreat = []string{"beef", "beef"}
	in.PairingsGood = []string{"pasta", "pasta"}
	w := e.get(t, e.create(t, in))
	if len(w.PairingsGreat) != 1 || len(w.PairingsGood) != 1 {
		t.Fatalf("pairings = %v %v", w.PairingsGreat, w.PairingsGood)
	}
}

func TestCreateIgnoresPostedAISource(t *testing.T) {
	e := newEnv(t)
	in := base()
	in.Location, in.LocationSource = &selanovtsi, "ai"
	w := e.get(t, e.create(t, in))
	if w.LocationSource != "" {
		t.Fatalf("pin source = %q, want empty", w.LocationSource)
	}
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func TestCounts(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	if w, a, err := e.Counts(ctx); err != nil || w != 0 || a != 0 {
		t.Fatalf("empty = %d, %d, %v", w, a, err)
	}
	e.create(t, base())
	in := base()
	in.Name = "Other"
	e.create(t, in)
	if w, a, err := e.Counts(ctx); err != nil || w != 2 || a != 0 {
		t.Fatalf("two wines = %d, %d, %v", w, a, err)
	}
}

func TestSubtypeIsSavedAndUpdated(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	in := base()
	in.WineType, in.Subtype = "SP", "petnat"
	id, err := e.Create(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	w, err := e.Get(ctx, id)
	if err != nil || w.Subtype != "petnat" {
		t.Fatalf("subtype = %q, %v", w.Subtype, err)
	}
	up := base()
	up.WineType, up.Subtype = "RO", "clairet"
	if err := e.Update(ctx, id, up); err != nil {
		t.Fatal(err)
	}
	if w, _ = e.Get(ctx, id); w.Subtype != "clairet" {
		t.Fatalf("subtype after update = %q", w.Subtype)
	}
}
