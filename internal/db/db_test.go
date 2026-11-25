package db

import (
	"database/sql"
	"testing"
)

func open(t *testing.T) *sql.DB {
	t.Helper()
	d, err := Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	if err := Migrate(d); err != nil {
		t.Fatal(err)
	}
	return d
}

func TestMigrateFresh(t *testing.T) {
	d := open(t)
	var n int
	if err := d.QueryRow(`SELECT count(*) FROM size`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 8 {
		t.Fatalf("sizes = %d, want 8", n)
	}
}

func TestMigrateTwice(t *testing.T) {
	d := open(t)
	if err := Migrate(d); err != nil {
		t.Fatalf("second migrate: %v", err)
	}
}

func TestMigrateTakesOverGooseVersion(t *testing.T) {
	d, err := Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	// A database goose took to version 1: the init schema and its table.
	init, err := migrations.ReadFile("migrations/00001_init.sql")
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		string(init),
		`CREATE TABLE goose_db_version (id INTEGER PRIMARY KEY, version_id INTEGER, is_applied INTEGER, tstamp TIMESTAMP)`,
		`INSERT INTO goose_db_version (version_id, is_applied) VALUES (0, 1), (1, 1)`,
	} {
		if _, err := d.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	if err := Migrate(d); err != nil {
		t.Fatal(err)
	}
	var version, goose int
	_ = d.QueryRow(`PRAGMA user_version`).Scan(&version)
	_ = d.QueryRow(`SELECT count(*) FROM sqlite_master WHERE name = 'goose_db_version'`).Scan(&goose)
	if version < 5 || goose != 0 {
		t.Fatalf("user_version = %d, goose table left = %d", version, goose)
	}
	if _, err := d.Exec(`SELECT subtype FROM wine`); err != nil {
		t.Fatalf("later migrations not applied: %v", err)
	}
}

func TestForeignKeysOn(t *testing.T) {
	d := open(t)
	var on int
	if err := d.QueryRow(`PRAGMA foreign_keys`).Scan(&on); err != nil || on != 1 {
		t.Fatalf("foreign_keys = %d, err %v", on, err)
	}
}

func TestBottleSlotUnique(t *testing.T) {
	d := open(t)
	mustExec := func(q string, args ...any) {
		t.Helper()
		if _, err := d.Exec(q, args...); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	mustExec(`INSERT INTO rack (name, rows, columns) VALUES ('R', 4, 4)`)
	mustExec(`INSERT INTO wine (name, wine_type, category, country, size_id) VALUES ('W', 'RE', 'DR', 'FR', 4)`)
	mustExec(`INSERT INTO bottle (rack_id, row, col, wine_id) VALUES (1, 1, 1, 1)`)
	if _, err := d.Exec(`INSERT INTO bottle (rack_id, row, col, wine_id) VALUES (1, 1, 1, 1)`); err == nil {
		t.Fatal("second bottle in same slot should fail")
	}
}

func TestMigrationsAllowEmptyCategoryAndKeepTheSchemaIntact(t *testing.T) {
	d := open(t)
	if _, err := d.Exec(`INSERT INTO wine (name, wine_type, category, country, size_id) VALUES ('A','RE','','BG',1)`); err != nil {
		t.Fatalf("empty category: %v", err)
	}
	if _, err := d.Exec(`INSERT INTO wine (name, wine_type, category, country, size_id) VALUES ('B','RE','XX','BG',1)`); err == nil {
		t.Fatal("bogus category accepted")
	}
	var res string
	if err := d.QueryRow(`PRAGMA integrity_check`).Scan(&res); err != nil || res != "ok" {
		t.Fatalf("integrity_check = %q, %v", res, err)
	}
}
