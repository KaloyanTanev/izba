-- name: FindWinery :one
SELECT * FROM winery WHERE country = ? AND normalized_name = ?;

-- name: CreateWinery :one
INSERT INTO winery (name, normalized_name, address, country, location_lon, location_lat)
VALUES (?, ?, ?, ?, ?, ?)
RETURNING *;
