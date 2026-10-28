package storage

import (
	"database/sql"
	"fmt"

	_ "github.com/mattn/go-sqlite3"
)

type DB struct {
	sql *sql.DB
}

func New(path string) (*DB, error) {
	dsn := fmt.Sprintf("file:%s?_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)", path)
	db, err := sql.Open("sqlite3", dsn)
	if err != nil {
		return nil, fmt.Errorf("failed to open db: %w", err)
	}

	if err := db.Ping(); err != nil {
		return nil, fmt.Errorf("failed to ping db: %w", err)
	}

	s := &DB{sql: db}
	if err := s.initSchema(); err != nil {
		return nil, fmt.Errorf("failed to init schema: %w", err)
	}

	return s, nil
}

func (d *DB) Close() error {
	return d.sql.Close()
}

func (d *DB) initSchema() error {
	query := `
	CREATE TABLE IF NOT EXISTS groups (
		jid TEXT PRIMARY KEY,
		name TEXT,
		antilink INTEGER DEFAULT 0,
		muted INTEGER DEFAULT 0,
		welcome_msg TEXT
	);

	CREATE TABLE IF NOT EXISTS users (
		jid TEXT PRIMARY KEY,
		warnings INTEGER DEFAULT 0,
		is_banned INTEGER DEFAULT 0
	);

	CREATE TABLE IF NOT EXISTS bot_stats (
		key TEXT PRIMARY KEY,
		value INTEGER DEFAULT 0
	);
	`
	_, err := d.sql.Exec(query)
	return err
}

// Group settings helpers
func (d *DB) SetAntiLink(groupJID string, enabled bool) error {
	val := 0
	if enabled {
		val = 1
	}
	_, err := d.sql.Exec(`
		INSERT INTO groups (jid, antilink) VALUES (?, ?)
		ON CONFLICT(jid) DO UPDATE SET antilink = excluded.antilink;
	`, groupJID, val)
	return err
}

func (d *DB) IsAntiLink(groupJID string) bool {
	var antilink int
	err := d.sql.QueryRow(`SELECT antilink FROM groups WHERE jid = ?`, groupJID).Scan(&antilink)
	if err != nil {
		return false
	}
	return antilink == 1
}

func (d *DB) IncrementCommandCount(name string) {
	_, _ = d.sql.Exec(`
		INSERT INTO bot_stats (key, value) VALUES (?, 1)
		ON CONFLICT(key) DO UPDATE SET value = value + 1;
	`, "cmd:"+name)
}
