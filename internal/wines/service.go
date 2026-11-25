// Package wines is the data layer for wines: create, update, read, list and
// delete, including the rules that decide a wine's winery, PDO region and pin.
package wines

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"

	"github.com/KaloyanTanev/izba/internal/db/q"
	"github.com/KaloyanTanev/izba/internal/geo"
	"github.com/KaloyanTanev/izba/internal/photos"
	"github.com/KaloyanTanev/izba/internal/regions"
	"github.com/KaloyanTanev/izba/internal/vocab"
	"github.com/KaloyanTanev/izba/internal/wineries"
)

// ErrNotFound is returned when a wine id does not exist.
var ErrNotFound = errors.New("wine not found")

// ErrDuplicate is returned when a wine with the same identity (name, type,
// size, country and year) already exists. ID is the existing wine.
type ErrDuplicate struct{ ID int64 }

func (e ErrDuplicate) Error() string {
	return fmt.Sprintf("a wine with these details already exists (id %d)", e.ID)
}

// Input is everything the wine form posts. Lookups are given by name and are
// created on save, matched case-insensitively.
type Input struct {
	Name, WineType, Category, Country, Colour, BarrelSource, BottleSource string
	SizeLiters                                                            float64
	Year                                                                  *int
	ABV                                                                   *float64
	Body, Acidity, Tannin, BarrelMonths, BottleMonths                     *int
	ServingTempMin, ServingTempMax, DecantMinutes, DrinkFrom, DrinkUntil  *int
	Rating                                                                *int
	DrinkBy                                                               *time.Time
	PriceCents                                                            *int64
	TastingNotes, Comment                                                 string
	Grapes, Attributes, FoodPairings, Sources, Vineyards                  []string
	Region, Appellation                                                   string
	PairingsGreat, PairingsGood                                           []string
	WineryID                                                              *int64
	NewWineryName, NewWineryAddress                                       string
	NewWineryLocation                                                     *geo.Point
	PDORegionID                                                           *int64
	PDORegionSource                                                       string
	Location                                                              *geo.Point
	LocationSource                                                        string
	PDORegionChanged, LocationChanged                                     bool
	// Photos are new images by kind (FR, BA, LF, LB); ClearPhotos are kinds to remove.
	Photos      map[string][]byte
	ClearPhotos []string
	// Subtype is a style within WineType (vocab.TypeSubtypes); "" for none.
	Subtype string
}

// Service reads and writes wines.
type Service struct {
	DB      *sql.DB
	Q       *q.Queries
	Regions *regions.Index
	Photos  photos.Store
}

// normalise trims text and upper-cases the country.
func normalise(in Input) Input {
	in.Name = strings.TrimSpace(in.Name)
	in.Country = strings.ToUpper(strings.TrimSpace(in.Country))
	in.NewWineryName = strings.TrimSpace(in.NewWineryName)
	in.NewWineryAddress = strings.TrimSpace(in.NewWineryAddress)
	in.Region = strings.TrimSpace(in.Region)
	in.Appellation = strings.TrimSpace(in.Appellation)
	in.TastingNotes = strings.TrimSpace(in.TastingNotes)
	in.Comment = strings.TrimSpace(in.Comment)
	if in.Subtype == "" {
		in.Subtype = vocab.DefaultSubtype(in.WineType)
	}
	return in
}

// Create saves a new wine and returns its id. It returns ValidationError for
// bad input and ErrDuplicate for a wine that already exists.
func (s *Service) Create(ctx context.Context, in Input) (int64, error) {
	return s.save(ctx, 0, in)
}

// Update replaces the wine's fields with in.
func (s *Service) Update(ctx context.Context, id int64, in Input) error {
	_, err := s.save(ctx, id, in)
	return err
}

// save creates (id == 0) or updates a wine in one transaction.
//
// Photos: every new image is processed before the transaction starts, so a bad
// one fails with a ValidationError before any DB work. The processed bytes are
// written inside the transaction, just before commit, and the files written so
// far are removed whenever the save fails. Files of replaced or cleared photos are
// removed only after the commit.
func (s *Service) save(ctx context.Context, id int64, in Input) (_ int64, err error) {
	in = normalise(in)
	if errs := validate(in, time.Now()); len(errs) > 0 {
		return 0, errs
	}
	if in.PDORegionID != nil && s.Regions.ByID(*in.PDORegionID) == nil {
		return 0, ValidationError{"pdo_region": msgChoice}
	}

	// Process images before taking the write lock; a bad one fails here.
	processed := map[string]processedPhoto{}
	for kind, data := range in.Photos {
		if len(data) == 0 {
			continue
		}
		full, thumb, perr := photos.Process(data)
		if perr != nil {
			if errors.Is(perr, photos.ErrUnsupported) {
				return 0, ValidationError{"photo_" + kind: "Unsupported image format"}
			}
			return 0, fmt.Errorf("process photo %s: %w", kind, perr)
		}
		processed[kind] = processedPhoto{full, thumb}
	}

	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	qq := s.Q.WithTx(tx)

	var written []string
	defer func() {
		if err != nil {
			s.Photos.Remove(written...)
		}
	}()

	winery, err := s.resolveWinery(ctx, qq, in)
	if err != nil {
		return 0, err
	}
	var wineryPoint *geo.Point
	var wineryID sql.NullInt64
	if winery != nil {
		wineryID = sql.NullInt64{Int64: winery.ID, Valid: true}
		wineryPoint = wineryLocation(*winery)
	}

	sizeID, err := sizeID(ctx, qq, in.SizeLiters)
	if err != nil {
		return 0, err
	}
	if dup, ok, err := findDuplicate(ctx, qq, in.Name, in.WineType, in.SizeLiters, in.Country, in.Year, id); err != nil {
		return 0, err
	} else if ok {
		return 0, ErrDuplicate{ID: dup}
	}

	var saved *savedPlace
	if id != 0 {
		row, err := qq.GetWinePlace(ctx, id)
		if errors.Is(err, sql.ErrNoRows) {
			return 0, ErrNotFound
		}
		if err != nil {
			return 0, err
		}
		saved = &savedPlace{RegionSource: row.PdoRegionSource.String, LocationSource: row.LocationSource.String}
		if row.PdoRegionID.Valid {
			v := row.PdoRegionID.Int64
			saved.PDORegionID = &v
		}
	}
	pl := applyPlace(s.Regions, in, in.Country, wineryPoint, saved)

	regionID, err := optionalLookup(ctx, tx, "region", in.Region, pl.ClearFreeText)
	if err != nil {
		return 0, err
	}
	appellationID, err := optionalLookup(ctx, tx, "appellation", in.Appellation, false)
	if err != nil {
		return 0, err
	}

	p := wineParams(in, sizeID, regionID, appellationID, wineryID, pl)
	if id == 0 {
		id, err = qq.InsertWine(ctx, p)
	} else {
		err = qq.UpdateWine(ctx, updateParams(p, id))
	}
	if err != nil {
		if isUnique(err) {
			if dup, ok, ferr := findDuplicate(ctx, qq, in.Name, in.WineType, in.SizeLiters, in.Country, in.Year, id); ferr == nil && ok {
				return 0, ErrDuplicate{ID: dup}
			}
		}
		return 0, fmt.Errorf("save wine: %w", err)
	}

	if err := saveRelations(ctx, tx, qq, id, in); err != nil {
		return 0, err
	}
	stale, err := s.savePhotos(ctx, qq, id, in, processed, &written)
	if err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("commit wine: %w", err)
	}
	s.Photos.Remove(stale...)
	return id, nil
}

func wineryLocation(w q.Winery) *geo.Point {
	if !w.LocationLon.Valid || !w.LocationLat.Valid {
		return nil
	}
	p := geo.Point{Lon: w.LocationLon.Float64, Lat: w.LocationLat.Float64}
	if !p.Valid() {
		return nil
	}
	return &p
}

// resolveWinery returns the winery to attach: the chosen one, else one found
// or created from the new-winery fields, else nil.
func (s *Service) resolveWinery(ctx context.Context, qq *q.Queries, in Input) (*q.Winery, error) {
	if in.WineryID != nil {
		list, err := qq.ListWineries(ctx)
		if err != nil {
			return nil, err
		}
		for i := range list {
			if list[i].ID == *in.WineryID {
				return &list[i], nil
			}
		}
		return nil, ValidationError{"winery": msgChoice}
	}
	if in.NewWineryName == "" {
		return nil, nil
	}
	w, err := wineries.GetOrCreate(ctx, qq, in.NewWineryName, in.Country, in.NewWineryAddress, in.NewWineryLocation)
	if err != nil {
		if errors.Is(err, wineries.ErrEmptyName) {
			return nil, ValidationError{"new_winery_name": "Enter a real winery name"}
		}
		return nil, err
	}
	return &w, nil
}

// sizeID returns the id of the size row with exactly these liters, inserting
// one when none exists.
func sizeID(ctx context.Context, qq *q.Queries, liters float64) (int64, error) {
	id, err := qq.GetSizeByLiters(ctx, liters)
	if errors.Is(err, sql.ErrNoRows) {
		return qq.InsertSize(ctx, liters)
	}
	return id, err
}

func isUnique(err error) bool {
	var se *sqlite.Error
	return errors.As(err, &se) && se.Code() == sqlite3.SQLITE_CONSTRAINT_UNIQUE
}

// FindDuplicate returns the id of a wine with the same lower-cased name, type,
// size, country and year, if any.
func (s *Service) FindDuplicate(ctx context.Context, name, wineType string, sizeLiters float64, country string, year *int) (int64, bool, error) {
	return findDuplicate(ctx, s.Q, strings.TrimSpace(name), wineType, sizeLiters, strings.ToUpper(strings.TrimSpace(country)), year, 0)
}

// findDuplicate ignores the wine excludeID (0 for none).
func findDuplicate(ctx context.Context, qq *q.Queries, name, wineType string, liters float64, country string, year *int, excludeID int64) (int64, bool, error) {
	var y int64 // a NULL year is stored as 0 in the unique index
	if year != nil {
		y = int64(*year)
	}
	id, err := qq.FindDuplicateWine(ctx, q.FindDuplicateWineParams{
		LOWER: name, WineType: wineType, Liters: liters, Country: country,
		Year: sql.NullInt64{Int64: y, Valid: true}, ID: excludeID,
	})
	if errors.Is(err, sql.ErrNoRows) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, fmt.Errorf("find duplicate: %w", err)
	}
	return id, true, nil
}

// Delete removes the wine, its bottles and (after the row is gone) its photo
// files.
func (s *Service) Delete(ctx context.Context, id int64) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	qq := s.Q.WithTx(tx)

	rows, err := qq.ListWinePhotos(ctx, id)
	if err != nil {
		return err
	}
	var paths []string
	for _, r := range rows {
		paths = append(paths, r.Path, r.ThumbPath)
	}
	n, err := qq.DeleteWine(ctx, id)
	if err != nil {
		return fmt.Errorf("delete wine: %w", err)
	}
	if n == 0 {
		return ErrNotFound
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit delete: %w", err)
	}
	s.Photos.Remove(paths...)
	return nil
}

type processedPhoto struct{ full, thumb []byte }

// savePhotos applies Photos and ClearPhotos. It returns the files of replaced
// or cleared photos, to remove after commit; new files are appended to written.
func (s *Service) savePhotos(ctx context.Context, qq *q.Queries, id int64, in Input, processed map[string]processedPhoto, written *[]string) ([]string, error) {
	if len(in.Photos) == 0 && len(in.ClearPhotos) == 0 {
		return nil, nil
	}
	old, err := qq.ListPhotos(ctx, id)
	if err != nil {
		return nil, err
	}
	oldByKind := map[string]q.ListPhotosRow{}
	for _, r := range old {
		oldByKind[r.Kind] = r
	}
	var stale []string
	drop := func(kind string) {
		if r, ok := oldByKind[kind]; ok {
			stale = append(stale, r.Path, r.ThumbPath)
		}
	}

	kinds := make([]string, 0, len(processed))
	for k := range processed {
		kinds = append(kinds, k)
	}
	slices.Sort(kinds)
	for _, kind := range kinds {
		path, thumb, err := s.Photos.SaveProcessed(id, kind, processed[kind].full, processed[kind].thumb)
		if err != nil {
			return nil, fmt.Errorf("save photo %s: %w", kind, err)
		}
		*written = append(*written, path, thumb)
		if err := qq.UpsertPhoto(ctx, q.UpsertPhotoParams{WineID: id, Kind: kind, Path: path, ThumbPath: thumb}); err != nil {
			return nil, fmt.Errorf("save photo row: %w", err)
		}
		drop(kind)
	}
	for _, kind := range in.ClearPhotos {
		if _, ok := processed[kind]; ok {
			continue // replaced above
		}
		if _, ok := oldByKind[kind]; !ok {
			continue
		}
		if err := qq.DeletePhoto(ctx, q.DeletePhotoParams{WineID: id, Kind: kind}); err != nil {
			return nil, err
		}
		drop(kind)
	}
	return stale, nil
}
