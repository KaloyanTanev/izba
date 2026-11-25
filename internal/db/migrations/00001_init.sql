CREATE TABLE size (
    id INTEGER PRIMARY KEY,
    liters REAL NOT NULL UNIQUE,
    created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
);

INSERT INTO size (liters) VALUES (0.1875), (0.375), (0.5), (0.75), (1.0), (1.5), (3.0), (4.5);

CREATE TABLE grape (
    id INTEGER PRIMARY KEY,
    name TEXT NOT NULL UNIQUE COLLATE NOCASE,
    created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE attribute (
    id INTEGER PRIMARY KEY,
    name TEXT NOT NULL UNIQUE COLLATE NOCASE,
    created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE food_pairing (
    id INTEGER PRIMARY KEY,
    name TEXT NOT NULL UNIQUE COLLATE NOCASE,
    created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE source (
    id INTEGER PRIMARY KEY,
    name TEXT NOT NULL UNIQUE COLLATE NOCASE,
    created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE vineyard (
    id INTEGER PRIMARY KEY,
    name TEXT NOT NULL UNIQUE COLLATE NOCASE,
    created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE region (
    id INTEGER PRIMARY KEY,
    name TEXT NOT NULL UNIQUE COLLATE NOCASE,
    created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE appellation (
    id INTEGER PRIMARY KEY,
    name TEXT NOT NULL UNIQUE COLLATE NOCASE,
    created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE winery (
    id INTEGER PRIMARY KEY,
    name TEXT NOT NULL,
    normalized_name TEXT NOT NULL,
    address TEXT NOT NULL DEFAULT '',
    country TEXT NOT NULL DEFAULT '',
    website TEXT NOT NULL DEFAULT '',
    location_lon REAL,
    location_lat REAL,
    created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (country, normalized_name)
);

CREATE TABLE pdo_region (
    id INTEGER PRIMARY KEY,
    country TEXT NOT NULL,
    name TEXT NOT NULL,
    native_name TEXT NOT NULL DEFAULT '',
    pdo_ids TEXT NOT NULL DEFAULT '[]',
    register_url TEXT NOT NULL DEFAULT '',
    area REAL,
    min_lon REAL,
    min_lat REAL,
    max_lon REAL,
    max_lat REAL,
    point_lon REAL,
    point_lat REAL,
    polygons TEXT NOT NULL DEFAULT '[]',
    created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (country, name)
);

CREATE TABLE rack (
    id INTEGER PRIMARY KEY,
    name TEXT NOT NULL,
    location TEXT NOT NULL DEFAULT '',
    description TEXT NOT NULL DEFAULT '',
    rows INTEGER NOT NULL CHECK (rows BETWEEN 1 AND 30),
    columns INTEGER NOT NULL CHECK (columns BETWEEN 1 AND 30),
    created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE wine (
    id INTEGER PRIMARY KEY,
    name TEXT NOT NULL,
    wine_type TEXT NOT NULL CHECK (wine_type IN ('WH','RE','RO','SP','DE','FO','OR','FW','FR')),
    category TEXT NOT NULL CHECK (category IN ('DR','SD','MS','SW','FH')),
    country TEXT NOT NULL DEFAULT '',
    size_id INTEGER NOT NULL REFERENCES size(id),
    year INTEGER,
    abv REAL,
    colour TEXT CHECK (colour IN ('red','white','rose','orange')),
    body INTEGER CHECK (body BETWEEN 1 AND 5),
    acidity INTEGER CHECK (acidity BETWEEN 1 AND 5),
    tannin INTEGER CHECK (tannin BETWEEN 1 AND 5),
    serving_temp_min INTEGER,
    serving_temp_max INTEGER,
    decant_minutes INTEGER,
    barrel_months INTEGER,
    barrel_source TEXT CHECK (barrel_source IN ('label','designation','assumed')),
    bottle_months INTEGER,
    bottle_source TEXT CHECK (bottle_source IN ('label','designation','assumed')),
    drink_from INTEGER,
    drink_until INTEGER,
    drink_by TEXT,
    tasting_notes TEXT NOT NULL DEFAULT '',
    price_cents INTEGER,
    rating INTEGER CHECK (rating BETWEEN 1 AND 5),
    comment TEXT NOT NULL DEFAULT '',
    region_id INTEGER REFERENCES region(id) ON DELETE SET NULL,
    appellation_id INTEGER REFERENCES appellation(id) ON DELETE SET NULL,
    winery_id INTEGER REFERENCES winery(id) ON DELETE SET NULL,
    pdo_region_id INTEGER REFERENCES pdo_region(id) ON DELETE SET NULL,
    pdo_region_source TEXT CHECK (pdo_region_source IN ('label','winery','manual')),
    location_lon REAL,
    location_lat REAL,
    location_source TEXT CHECK (location_source IN ('ai','winery','region','manual')),
    created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE UNIQUE INDEX wine_identity ON wine(lower(name), wine_type, size_id, country, coalesce(year, 0));

CREATE TABLE wine_grape (
    wine_id INTEGER NOT NULL REFERENCES wine(id) ON DELETE CASCADE,
    grape_id INTEGER NOT NULL REFERENCES grape(id) ON DELETE CASCADE,
    PRIMARY KEY (wine_id, grape_id)
);

CREATE TABLE wine_attribute (
    wine_id INTEGER NOT NULL REFERENCES wine(id) ON DELETE CASCADE,
    attribute_id INTEGER NOT NULL REFERENCES attribute(id) ON DELETE CASCADE,
    PRIMARY KEY (wine_id, attribute_id)
);

CREATE TABLE wine_food_pairing (
    wine_id INTEGER NOT NULL REFERENCES wine(id) ON DELETE CASCADE,
    food_pairing_id INTEGER NOT NULL REFERENCES food_pairing(id) ON DELETE CASCADE,
    PRIMARY KEY (wine_id, food_pairing_id)
);

CREATE TABLE wine_source (
    wine_id INTEGER NOT NULL REFERENCES wine(id) ON DELETE CASCADE,
    source_id INTEGER NOT NULL REFERENCES source(id) ON DELETE CASCADE,
    PRIMARY KEY (wine_id, source_id)
);

CREATE TABLE wine_vineyard (
    wine_id INTEGER NOT NULL REFERENCES wine(id) ON DELETE CASCADE,
    vineyard_id INTEGER NOT NULL REFERENCES vineyard(id) ON DELETE CASCADE,
    PRIMARY KEY (wine_id, vineyard_id)
);

CREATE TABLE wine_pairing (
    id INTEGER PRIMARY KEY,
    wine_id INTEGER NOT NULL REFERENCES wine(id) ON DELETE CASCADE,
    category TEXT NOT NULL CHECK (category IN ('DR','SD','MS','SW','FH')),
    strength TEXT NOT NULL CHECK (strength IN ('great','good')),
    created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (wine_id, category)
);

CREATE TABLE photo (
    id INTEGER PRIMARY KEY,
    wine_id INTEGER NOT NULL REFERENCES wine(id) ON DELETE CASCADE,
    kind TEXT NOT NULL CHECK (kind IN ('FR','BA','LF','LB')),
    path TEXT NOT NULL,
    thumb_path TEXT NOT NULL DEFAULT '',
    created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (wine_id, kind)
);

CREATE TABLE bottle (
    id INTEGER PRIMARY KEY,
    rack_id INTEGER NOT NULL REFERENCES rack(id) ON DELETE RESTRICT,
    row INTEGER NOT NULL CHECK (row BETWEEN 1 AND 30),
    col INTEGER NOT NULL CHECK (col BETWEEN 1 AND 30),
    wine_id INTEGER NOT NULL REFERENCES wine(id) ON DELETE CASCADE,
    price_cents INTEGER,
    created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (rack_id, row, col)
);

CREATE INDEX bottle_wine ON bottle(wine_id);

CREATE TABLE geocode_cache (
    id INTEGER PRIMARY KEY,
    query TEXT NOT NULL,
    country TEXT NOT NULL DEFAULT '',
    lon REAL,
    lat REAL,
    miss INTEGER NOT NULL DEFAULT 0,
    expires_at TEXT NOT NULL,
    created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (query, country)
);
