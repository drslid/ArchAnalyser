// Package store keeps users, spaces, projects, connections, scans and settings in SQLite.
package store

import (
	"database/sql"
	_ "embed"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "modernc.org/sqlite"

	"archanalyser/internal/secret"
)

//go:embed schema.sql
var schema string

// ErrNotFound is returned when a row does not exist.
var ErrNotFound = errors.New("not found")

// Store wraps the database.
type Store struct {
	DB  *sql.DB
	Dir string
}

// Open opens (and migrates) <dir>/archanalyser.db.
func Open(dir string) (*Store, error) {
	if err := os.MkdirAll(filepath.Join(dir, "scans"), 0o750); err != nil {
		return nil, err
	}
	journal := os.Getenv("ARCHANALYSER_SQLITE_JOURNAL") // DELETE on network file systems (EFS)
	if journal == "" {
		journal = "WAL"
	}
	dsn := fmt.Sprintf("file:%s?_pragma=busy_timeout(10000)&_pragma=foreign_keys(1)&_pragma=journal_mode(%s)&_pragma=synchronous(NORMAL)",
		filepath.Join(dir, "archanalyser.db"), journal)
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1) // SQLite: one writer; requests are short
	s := &Store{DB: db, Dir: dir}
	if err := s.migrate(); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

func (s *Store) migrate() error {
	if _, err := s.DB.Exec(`CREATE TABLE IF NOT EXISTS schema_migrations (version INTEGER PRIMARY KEY, applied_at TEXT NOT NULL)`); err != nil {
		return err
	}
	parts := strings.Split(schema, "-- migration ")
	for _, p := range parts[1:] {
		var version int
		if _, err := fmt.Sscanf(p, "%d", &version); err != nil {
			return fmt.Errorf("bad migration header: %w", err)
		}
		var n int
		if err := s.DB.QueryRow(`SELECT COUNT(*) FROM schema_migrations WHERE version = ?`, version).Scan(&n); err != nil {
			return err
		}
		if n > 0 {
			continue
		}
		tx, err := s.DB.Begin()
		if err != nil {
			return err
		}
		body := p[strings.Index(p, "\n")+1:]
		if _, err := tx.Exec(body); err != nil {
			tx.Rollback()
			return fmt.Errorf("migration %d: %w", version, err)
		}
		if _, err := tx.Exec(`INSERT INTO schema_migrations (version, applied_at) VALUES (?, ?)`, version, Now()); err != nil {
			tx.Rollback()
			return err
		}
		if err := tx.Commit(); err != nil {
			return err
		}
	}
	return nil
}

// Close closes the database.
func (s *Store) Close() error { return s.DB.Close() }

// Now is the timestamp format used everywhere (UTC, RFC 3339).
func Now() string { return time.Now().UTC().Format(time.RFC3339) }

// NewID returns a short random identifier.
func NewID() string { return secret.Token(9) }

func notFound(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	return err
}
