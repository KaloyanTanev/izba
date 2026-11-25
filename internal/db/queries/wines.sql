-- name: GetSizeByLiters :one
SELECT id FROM size WHERE liters = ?;

-- name: InsertSize :one
INSERT INTO size (liters) VALUES (?) RETURNING id;

-- name: InsertWine :one
INSERT INTO wine (
    name, wine_type, category, country, size_id, year, abv, colour, body, acidity, tannin,
    serving_temp_min, serving_temp_max, decant_minutes, barrel_months, barrel_source,
    bottle_months, bottle_source, drink_from, drink_until, drink_by, tasting_notes,
    price_cents, rating, comment, region_id, appellation_id, winery_id, pdo_region_id,
    pdo_region_source, location_lon, location_lat, location_source, subtype
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
RETURNING id;

-- name: UpdateWine :exec
UPDATE wine SET
    name = ?, wine_type = ?, category = ?, country = ?, size_id = ?, year = ?, abv = ?,
    colour = ?, body = ?, acidity = ?, tannin = ?, serving_temp_min = ?, serving_temp_max = ?,
    decant_minutes = ?, barrel_months = ?, barrel_source = ?, bottle_months = ?,
    bottle_source = ?, drink_from = ?, drink_until = ?, drink_by = ?, tasting_notes = ?,
    price_cents = ?, rating = ?, comment = ?, region_id = ?, appellation_id = ?,
    winery_id = ?, pdo_region_id = ?, pdo_region_source = ?, location_lon = ?,
    location_lat = ?, location_source = ?, subtype = ?, updated_at = CURRENT_TIMESTAMP
WHERE id = ?;

-- name: GetWinePlace :one
SELECT pdo_region_id, pdo_region_source, location_source FROM wine WHERE id = ?;

-- name: ListWines :many
SELECT w.*, s.liters AS size_liters,
       COALESCE(r.name, '') AS region_name,
       COALESCE(a.name, '') AS appellation_name
FROM wine w
JOIN size s ON s.id = w.size_id
LEFT JOIN region r ON r.id = w.region_id
LEFT JOIN appellation a ON a.id = w.appellation_id
WHERE (sqlc.narg('id') IS NULL OR w.id = sqlc.narg('id'))
ORDER BY lower(w.name), w.year, w.id;

-- name: DeleteWine :execrows
DELETE FROM wine WHERE id = ?;

-- name: FindDuplicateWine :one
SELECT w.id FROM wine w JOIN size s ON s.id = w.size_id
WHERE lower(w.name) = lower(?) AND w.wine_type = ? AND s.liters = ? AND w.country = ?
  AND coalesce(w.year, 0) = ? AND w.id <> ?
LIMIT 1;

-- name: ListWineries :many
SELECT * FROM winery;

-- name: ListPhotos :many
SELECT wine_id, kind, path, thumb_path FROM photo
WHERE (sqlc.narg('wine_id') IS NULL OR wine_id = sqlc.narg('wine_id'))
ORDER BY id;

-- name: ListWinePhotos :many
SELECT kind, path, thumb_path FROM photo WHERE wine_id = ?;

-- name: UpsertPhoto :exec
INSERT INTO photo (wine_id, kind, path, thumb_path) VALUES (?, ?, ?, ?)
ON CONFLICT (wine_id, kind) DO UPDATE SET
    path = excluded.path, thumb_path = excluded.thumb_path, updated_at = CURRENT_TIMESTAMP;

-- name: DeletePhoto :exec
DELETE FROM photo WHERE wine_id = ? AND kind = ?;

-- name: DeleteWinePairings :exec
DELETE FROM wine_pairing WHERE wine_id = ?;

-- name: InsertWinePairing :exec
INSERT INTO wine_pairing (wine_id, category, strength) VALUES (?, ?, ?);

-- name: ListWinePairings :many
SELECT wine_id, category, strength FROM wine_pairing
WHERE (sqlc.narg('wine_id') IS NULL OR wine_id = sqlc.narg('wine_id'))
ORDER BY id;

-- name: ListWineBottles :many
SELECT b.id, b.rack_id, r.name AS rack_name, b.row, b.col, b.wine_id
FROM bottle b JOIN rack r ON r.id = b.rack_id
WHERE (sqlc.narg('wine_id') IS NULL OR b.wine_id = sqlc.narg('wine_id'))
ORDER BY r.name, b.row, b.col;
