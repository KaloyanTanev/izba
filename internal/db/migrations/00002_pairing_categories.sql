-- wine_pairing.category holds a food category (beef, pasta, ...). 00001 copied
-- the wine category CHECK onto it by mistake. The table is empty at this point,
-- so it is recreated rather than migrated.
DROP TABLE wine_pairing;

CREATE TABLE wine_pairing (
    id INTEGER PRIMARY KEY,
    wine_id INTEGER NOT NULL REFERENCES wine(id) ON DELETE CASCADE,
    category TEXT NOT NULL CHECK (category IN (
        'beef','lamb','veal','pork','game','poultry','cured_meat','pasta','mushrooms',
        'vegetarian','spicy','shellfish','lean_fish','rich_fish','hard_cheese','soft_cheese',
        'goat_cheese','blue_cheese','aperitif','sweet_desserts','fruity_desserts')),
    strength TEXT NOT NULL CHECK (strength IN ('great','good')),
    created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (wine_id, category)
);
