-- Sweetness is optional: an empty category is allowed.
-- SQLite cannot alter a CHECK, and rebuilding wine would cascade-delete its
-- bottles while foreign keys are on, so the table definition is edited in place,
-- as SQLite documents for relaxing constraints. The scratch table bumps the
-- schema cookie so open connections reload the new definition.
PRAGMA writable_schema = ON;
UPDATE sqlite_master
   SET sql = replace(sql,
       'category TEXT NOT NULL CHECK (category IN (''DR'',''SD'',''MS'',''SW'',''FH'')),',
       'category TEXT NOT NULL DEFAULT '''' CHECK (category IN ('''',''DR'',''SD'',''MS'',''SW'',''FH'')),')
 WHERE type = 'table' AND name = 'wine';
PRAGMA writable_schema = RESET;
CREATE TABLE schema_bump (x);
DROP TABLE schema_bump;
