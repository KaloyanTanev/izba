-- name: ListRacks :many
SELECT r.id, r.name, r.location, r.description, r.rows, r.columns, r.staggered,
       (SELECT COUNT(*) FROM bottle b WHERE b.rack_id = r.id) AS bottle_count
FROM rack r
ORDER BY lower(r.name), r.id;

-- name: GetRack :one
SELECT r.id, r.name, r.location, r.description, r.rows, r.columns, r.staggered,
       (SELECT COUNT(*) FROM bottle b WHERE b.rack_id = r.id) AS bottle_count
FROM rack r
WHERE r.id = ?;

-- name: InsertRack :one
INSERT INTO rack (name, location, description, rows, columns, staggered) VALUES (?, ?, ?, ?, ?, ?) RETURNING id;

-- name: UpdateRack :execrows
UPDATE rack SET name = ?, location = ?, description = ?, rows = ?, columns = ?, staggered = ?,
    updated_at = CURRENT_TIMESTAMP
WHERE id = ?;

-- name: DeleteRack :execrows
DELETE FROM rack WHERE id = ?;

-- name: CountRackBottles :one
SELECT COUNT(*) FROM bottle WHERE rack_id = ?;

-- name: ListRackCells :many
SELECT row, col FROM bottle WHERE rack_id = ?;

-- name: InsertBottle :exec
INSERT INTO bottle (rack_id, row, col, wine_id, price_cents) VALUES (?, ?, ?, ?, ?);

-- name: GetBottle :one
SELECT id, rack_id, row, col, wine_id, price_cents FROM bottle WHERE id = ?;

-- name: DeleteBottle :execrows
DELETE FROM bottle WHERE id = ?;

-- name: MoveBottle :exec
UPDATE bottle SET rack_id = ?, row = ?, col = ?, updated_at = CURRENT_TIMESTAMP WHERE id = ?;

-- name: ListAllCells :many
SELECT rack_id, row, col FROM bottle;

-- name: ListRackBottles :many
SELECT b.id, b.row, b.col, b.wine_id,
       w.name, w.year, w.country, w.wine_type, w.subtype, w.category, w.colour, w.body, w.acidity,
       w.tannin, w.serving_temp_min, w.serving_temp_max, w.decant_minutes,
       w.barrel_months, w.bottle_months, w.barrel_source, w.bottle_source,
       w.drink_from, w.drink_until, w.pdo_region_id,
       w.region_id, COALESCE(rg.name, '') AS region_name
FROM bottle b
JOIN wine w ON w.id = b.wine_id
LEFT JOIN region rg ON rg.id = w.region_id
WHERE b.rack_id = ?
ORDER BY b.row, b.col, b.id;

-- name: ListRackPairings :many
SELECT DISTINCT p.wine_id, p.category, p.strength
FROM wine_pairing p
JOIN bottle b ON b.wine_id = p.wine_id
WHERE b.rack_id = ?;

-- name: ListWineNames :many
-- Matching is done in Go: SQLite's lower() folds ASCII only.
SELECT id, name, year FROM wine;
