-- A staggered rack's rows alternate full and one slot short, counted up from
-- a full bottom row: bottles on a short row lie in the gaps of the row below.
ALTER TABLE rack ADD COLUMN staggered BOOLEAN NOT NULL DEFAULT 0;
