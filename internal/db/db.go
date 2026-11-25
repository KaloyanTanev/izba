// Package db opens the SQLite database and applies migrations.
package db

import (
	"database/sql"
	"embed"
	"fmt"
	"io/fs"
	"net/url"
	"strconv"
	"strings"

	_ "modernc.org/sqlite"
)

//go:embed migrations/*.sql
var migrations embed.FS

// Open opens a SQLite database with foreign keys, WAL and a busy timeout on
// every connection. ":memory:" uses a single connection so all queries share
// one database.
func Open(path string) (*sql.DB, error) {
	v := url.Values{}
	v.Add("_pragma", "foreign_keys(1)")
	v.Add("_pragma", "journal_mode(WAL)")
	v.Add("_pragma", "busy_timeout(5000)")
	// Take the write lock at BEGIN: a deferred tx that reads then writes can
	// fail with SQLITE_BUSY_SNAPSHOT under WAL.
	v.Add("_txlock", "immediate")
	d, err := sql.Open("sqlite", "file:"+path+"?"+v.Encode())
	if err != nil {
		return nil, err
	}
	if path == ":memory:" {
		d.SetMaxOpenConns(1)
	}
	if err := d.Ping(); err != nil {
		d.Close()
		return nil, err
	}
	return d, nil
}

// Migrate applies the embedded migrations the database lacks. migrations/
// holds NNNNN_name.sql files; each runs in its own transaction, which also
// records its number in PRAGMA user_version.
func Migrate(d *sql.DB) error {
	var version int
	if err := d.QueryRow(`PRAGMA user_version`).Scan(&version); err != nil {
		return err
	}
	if version == 0 {
		v, err := gooseVersion(d)
		if err != nil {
			return err
		}
		version = v
	}
	files, err := fs.Glob(migrations, "migrations/*.sql")
	if err != nil {
		return err
	}
	for _, f := range files { // fs.Glob sorts, and the numbers are zero-padded
		name := strings.TrimPrefix(f, "migrations/")
		n, err := strconv.Atoi(name[:strings.IndexByte(name, '_')])
		if err != nil {
			return fmt.Errorf("migration %s: bad number", name)
		}
		if n <= version {
			continue
		}
		body, err := migrations.ReadFile(f)
		if err != nil {
			return err
		}
		if err := apply(d, n, string(body)); err != nil {
			return fmt.Errorf("migration %s: %w", name, err)
		}
	}
	return nil
}

func apply(d *sql.DB, n int, body string) error {
	tx, err := d.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(body); err != nil {
		return err
	}
	if _, err := tx.Exec(fmt.Sprintf(`PRAGMA user_version = %d`, n)); err != nil {
		return err
	}
	return tx.Commit()
}

// gooseVersion is the version of a database migrated by goose, which earlier
// builds used, or 0. The goose table is dropped; user_version takes over.
func gooseVersion(d *sql.DB) (int, error) {
	var n int
	err := d.QueryRow(`SELECT count(*) FROM sqlite_master WHERE type = 'table' AND name = 'goose_db_version'`).Scan(&n)
	if err != nil || n == 0 {
		return 0, err
	}
	var v int
	if err := d.QueryRow(`SELECT coalesce(max(version_id), 0) FROM goose_db_version WHERE is_applied`).Scan(&v); err != nil {
		return 0, err
	}
	if _, err := d.Exec(fmt.Sprintf(`PRAGMA user_version = %d; DROP TABLE goose_db_version`, v)); err != nil {
		return 0, err
	}
	return v, nil
}
