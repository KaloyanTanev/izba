-- A rosé that isn't a clairet is a classic one (vocab.DefaultSubtype).
UPDATE wine SET subtype = 'classic' WHERE wine_type = 'RO' AND subtype = '';
