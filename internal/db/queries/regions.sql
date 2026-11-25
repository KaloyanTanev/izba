-- name: UpsertRegion :one
INSERT INTO pdo_region (
    country, name, native_name, pdo_ids, register_url, area,
    min_lon, min_lat, max_lon, max_lat, point_lon, point_lat, polygons
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT (country, name) DO UPDATE SET
    native_name = excluded.native_name,
    pdo_ids = excluded.pdo_ids,
    register_url = excluded.register_url,
    area = excluded.area,
    min_lon = excluded.min_lon,
    min_lat = excluded.min_lat,
    max_lon = excluded.max_lon,
    max_lat = excluded.max_lat,
    point_lon = excluded.point_lon,
    point_lat = excluded.point_lat,
    polygons = excluded.polygons,
    updated_at = CURRENT_TIMESTAMP
RETURNING id;
