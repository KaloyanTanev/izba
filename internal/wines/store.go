package wines

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/KaloyanTanev/izba/internal/db/q"
)

func nullInt(p *int) sql.NullInt64 {
	if p == nil {
		return sql.NullInt64{}
	}
	return sql.NullInt64{Int64: int64(*p), Valid: true}
}

func nullStr(s string) sql.NullString { return sql.NullString{String: s, Valid: s != ""} }

func nullID(id int64, ok bool) sql.NullInt64 { return sql.NullInt64{Int64: id, Valid: ok} }

// wineParams maps the form input and the resolved place to an insert row.
func wineParams(in Input, sizeID int64, regionID, appellationID, wineryID sql.NullInt64, pl place) q.InsertWineParams {
	p := q.InsertWineParams{
		Name: in.Name, WineType: in.WineType, Subtype: in.Subtype, Category: in.Category, Country: in.Country,
		SizeID: sizeID,
		Year:   nullInt(in.Year), Colour: nullStr(in.Colour),
		Body: nullInt(in.Body), Acidity: nullInt(in.Acidity), Tannin: nullInt(in.Tannin),
		ServingTempMin: nullInt(in.ServingTempMin), ServingTempMax: nullInt(in.ServingTempMax),
		DecantMinutes: nullInt(in.DecantMinutes),
		BarrelMonths:  nullInt(in.BarrelMonths), BarrelSource: nullStr(in.BarrelSource),
		BottleMonths: nullInt(in.BottleMonths), BottleSource: nullStr(in.BottleSource),
		DrinkFrom: nullInt(in.DrinkFrom), DrinkUntil: nullInt(in.DrinkUntil),
		TastingNotes: in.TastingNotes, Rating: nullInt(in.Rating), Comment: in.Comment,
		RegionID: regionID, AppellationID: appellationID, WineryID: wineryID,
		PdoRegionSource: nullStr(pl.RegionSource), LocationSource: nullStr(pl.LocationSource),
	}
	if in.ABV != nil {
		p.Abv = sql.NullFloat64{Float64: *in.ABV, Valid: true}
	}
	if in.DrinkBy != nil {
		p.DrinkBy = sql.NullString{String: in.DrinkBy.Format(time.DateOnly), Valid: true}
	}
	if in.PriceCents != nil {
		p.PriceCents = sql.NullInt64{Int64: *in.PriceCents, Valid: true}
	}
	if pl.PDORegionID != nil {
		p.PdoRegionID = sql.NullInt64{Int64: *pl.PDORegionID, Valid: true}
	}
	if pl.Location != nil {
		p.LocationLon = sql.NullFloat64{Float64: pl.Location.Lon, Valid: true}
		p.LocationLat = sql.NullFloat64{Float64: pl.Location.Lat, Valid: true}
	}
	return p
}

func updateParams(p q.InsertWineParams, id int64) q.UpdateWineParams {
	return q.UpdateWineParams{
		Name: p.Name, WineType: p.WineType, Subtype: p.Subtype, Category: p.Category, Country: p.Country,
		SizeID: p.SizeID,
		Year:   p.Year, Abv: p.Abv, Colour: p.Colour, Body: p.Body, Acidity: p.Acidity, Tannin: p.Tannin,
		ServingTempMin: p.ServingTempMin, ServingTempMax: p.ServingTempMax, DecantMinutes: p.DecantMinutes,
		BarrelMonths: p.BarrelMonths, BarrelSource: p.BarrelSource,
		BottleMonths: p.BottleMonths, BottleSource: p.BottleSource,
		DrinkFrom: p.DrinkFrom, DrinkUntil: p.DrinkUntil, DrinkBy: p.DrinkBy,
		TastingNotes: p.TastingNotes, PriceCents: p.PriceCents, Rating: p.Rating, Comment: p.Comment,
		RegionID: p.RegionID, AppellationID: p.AppellationID, WineryID: p.WineryID,
		PdoRegionID: p.PdoRegionID, PdoRegionSource: p.PdoRegionSource,
		LocationLon: p.LocationLon, LocationLat: p.LocationLat, LocationSource: p.LocationSource,
		ID: id,
	}
}

// relation is a many-to-many lookup: names live in lookup, links in join.
// The names are fixed here and never come from user input, so they are safe to
// put in SQL. sqlc cannot parameterise table names, hence database/sql.
type relation struct {
	lookup, join, col string
	names             func(Input) []string
}

var relations = []relation{
	{"grape", "wine_grape", "grape_id", func(in Input) []string { return in.Grapes }},
	{"attribute", "wine_attribute", "attribute_id", func(in Input) []string { return in.Attributes }},
	{"food_pairing", "wine_food_pairing", "food_pairing_id", func(in Input) []string { return in.FoodPairings }},
	{"source", "wine_source", "source_id", func(in Input) []string { return in.Sources }},
	{"vineyard", "wine_vineyard", "vineyard_id", func(in Input) []string { return in.Vineyards }},
}

// lookupID returns the id of the named row of a lookup table, creating it when
// missing. Names match case-insensitively (the column is COLLATE NOCASE).
func lookupID(ctx context.Context, tx *sql.Tx, table, name string) (int64, error) {
	var id int64
	err := tx.QueryRowContext(ctx,
		"INSERT INTO "+table+" (name) VALUES (?) ON CONFLICT (name) DO UPDATE SET name = name RETURNING id", name).Scan(&id)
	if err != nil {
		return 0, fmt.Errorf("save %s %q: %w", table, name, err)
	}
	return id, nil
}

// optionalLookup is lookupID for a single optional name; skip drops it.
func optionalLookup(ctx context.Context, tx *sql.Tx, table, name string, skip bool) (sql.NullInt64, error) {
	if name == "" || skip {
		return sql.NullInt64{}, nil
	}
	id, err := lookupID(ctx, tx, table, name)
	return nullID(id, err == nil), err
}

// cleanNames trims, drops blanks and drops case-insensitive repeats, keeping order.
func cleanNames(names []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, n := range names {
		n = strings.TrimSpace(n)
		if k := strings.ToLower(n); n != "" && !seen[k] {
			seen[k] = true
			out = append(out, n)
		}
	}
	return out
}

// saveRelations replaces the wine's lookup links and food pairings.
func saveRelations(ctx context.Context, tx *sql.Tx, qq *q.Queries, id int64, in Input) error {
	for _, r := range relations {
		if _, err := tx.ExecContext(ctx, "DELETE FROM "+r.join+" WHERE wine_id = ?", id); err != nil {
			return err
		}
		for _, name := range cleanNames(r.names(in)) {
			lid, err := lookupID(ctx, tx, r.lookup, name)
			if err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, "INSERT OR IGNORE INTO "+r.join+" (wine_id, "+r.col+") VALUES (?, ?)", id, lid); err != nil {
				return err
			}
		}
	}
	if err := qq.DeleteWinePairings(ctx, id); err != nil {
		return err
	}
	for strength, cats := range map[string][]string{"great": in.PairingsGreat, "good": in.PairingsGood} {
		for _, c := range cleanNames(cats) {
			if err := qq.InsertWinePairing(ctx, q.InsertWinePairingParams{WineID: id, Category: c, Strength: strength}); err != nil {
				return fmt.Errorf("save pairing: %w", err)
			}
		}
	}
	return nil
}

// relationNames returns each wine's names for a relation, in the order saved.
// wineID nil means every wine.
func relationNames(ctx context.Context, d *sql.DB, r relation, wineID any) (map[int64][]string, error) {
	rows, err := d.QueryContext(ctx,
		"SELECT j.wine_id, l.name FROM "+r.join+" j JOIN "+r.lookup+" l ON l.id = j."+r.col+
			" WHERE (? IS NULL OR j.wine_id = ?) ORDER BY j.rowid", wineID, wineID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64][]string{}
	for rows.Next() {
		var id int64
		var name string
		if err := rows.Scan(&id, &name); err != nil {
			return nil, err
		}
		out[id] = append(out[id], name)
	}
	return out, rows.Err()
}
