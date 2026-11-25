-- Subtypes now say how a wine was made, for sparkling, still rosé and dessert
-- only (vocab.TypeSubtypes). Old codes map to their nearest new one, or none.
-- The CHECK is edited in place, as in 00003.
UPDATE wine SET subtype = CASE subtype
    WHEN 'noble_rot' THEN 'late_harvest'
    WHEN 'frizzante' THEN 'tank'
    WHEN 'vin_gris' THEN 'classic'
    WHEN 'blush' THEN 'classic'
    ELSE subtype END;
UPDATE wine SET subtype = '' WHERE subtype IN ('port','sherry','madeira','marsala','vdn');
PRAGMA writable_schema = ON;
UPDATE sqlite_master
   SET sql = replace(sql,
       'CHECK (subtype IN ('''',''petnat'',''traditional'',''tank'',''frizzante'',''vin_gris'',''clairet'',''blush'',''late_harvest'',''noble_rot'',''ice_wine'',''dried_grape'',''port'',''sherry'',''madeira'',''marsala'',''vdn''))',
       'CHECK (subtype IN ('''',''traditional'',''tank'',''petnat'',''classic'',''clairet'',''late_harvest'',''ice_wine'',''dried_grape''))')
 WHERE type = 'table' AND name = 'wine';
PRAGMA writable_schema = RESET;
CREATE TABLE schema_bump (x);
DROP TABLE schema_bump;
