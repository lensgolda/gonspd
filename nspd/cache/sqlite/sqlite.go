// Package sqlite provides a SQLite-backed cache storage for the nspd client.
//
// It uses the pure-Go modernc.org/sqlite driver, so no cgo is required.
package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/lensgolda/gonspd/nspd"
	_ "modernc.org/sqlite" // register the "sqlite" database/sql driver
)

const schema = `CREATE TABLE IF NOT EXISTS nspd_cache (
	key     TEXT PRIMARY KEY,
	expires INTEGER NOT NULL,
	value   BLOB NOT NULL
)`

// Storage implements nspd.Storage on top of a SQLite database.
type Storage struct {
	db  *sql.DB
	ttl time.Duration
}

var _ nspd.Storage = (*Storage)(nil)

// New opens dsn and prepares the cache table. ttl <= 0 means no expiry.
func New(dsn string, ttl time.Duration) (*Storage, error) {
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("nspd/sqlite: open: %w", err)
	}
	if _, err := db.ExecContext(context.Background(), schema); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("nspd/sqlite: create schema: %w", err)
	}
	return &Storage{db: db, ttl: ttl}, nil
}

// MustNew is like New but panics on error.
func MustNew(dsn string, ttl time.Duration) *Storage {
	storage, err := New(dsn, ttl)
	if err != nil {
		panic(err)
	}
	return storage
}

// Get returns a cached value if it exists and has not expired.
func (s *Storage) Get(ctx context.Context, key string) ([]byte, bool, error) {
	var (
		expires int64
		value   []byte
	)
	err := s.db.QueryRowContext(ctx,
		`SELECT expires, value FROM nspd_cache WHERE key = ?`, key,
	).Scan(&expires, &value)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	if expires > 0 && time.Now().UnixNano() > expires {
		_, _ = s.db.ExecContext(ctx, `DELETE FROM nspd_cache WHERE key = ?`, key)
		return nil, false, nil
	}
	return value, true, nil
}

// Set stores a value, replacing an existing one.
func (s *Storage) Set(ctx context.Context, key string, value []byte) error {
	expires := int64(0)
	if s.ttl > 0 {
		expires = time.Now().Add(s.ttl).UnixNano()
	}
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO nspd_cache (key, expires, value) VALUES (?, ?, ?)
		 ON CONFLICT(key) DO UPDATE SET expires = excluded.expires, value = excluded.value`,
		key, expires, value,
	)
	return err
}

// Delete removes a value.
func (s *Storage) Delete(ctx context.Context, key string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM nspd_cache WHERE key = ?`, key)
	return err
}

// Close closes the underlying database.
func (s *Storage) Close() error { return s.db.Close() }
