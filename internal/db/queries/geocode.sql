-- name: GetGeocodeCache :one
SELECT lon, lat, miss, expires_at FROM geocode_cache
WHERE query = ? AND country = ?;

-- name: UpsertGeocodeCache :exec
INSERT INTO geocode_cache (query, country, lon, lat, miss, expires_at)
VALUES (?, ?, ?, ?, ?, ?)
ON CONFLICT (query, country) DO UPDATE SET
    lon = excluded.lon,
    lat = excluded.lat,
    miss = excluded.miss,
    expires_at = excluded.expires_at,
    updated_at = CURRENT_TIMESTAMP;
