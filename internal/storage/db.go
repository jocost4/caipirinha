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
	dsn := fmt.Sprintf("file:%s?_foreign_keys=on&_journal_mode=WAL&_busy_timeout=5000", path)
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

	CREATE TABLE IF NOT EXISTS group_warnings (
		group_jid TEXT,
		user_jid TEXT,
		warnings INTEGER DEFAULT 0,
		last_warn_date DATETIME DEFAULT CURRENT_TIMESTAMP,
		PRIMARY KEY(group_jid, user_jid)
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

// AddWarning increments a user's warnings in a group and returns the new count
func (d *DB) AddWarning(groupJID, userJID string) (int, error) {
	_, err := d.sql.Exec(`
		INSERT INTO group_warnings (group_jid, user_jid, warnings, last_warn_date)
		VALUES (?, ?, 1, CURRENT_TIMESTAMP)
		ON CONFLICT(group_jid, user_jid) DO UPDATE SET
			warnings = warnings + 1,
			last_warn_date = CURRENT_TIMESTAMP;
	`, groupJID, userJID)
	if err != nil {
		return 0, err
	}
	return d.GetWarnings(groupJID, userJID)
}

// RemoveWarning decrements a user's warnings in a group
func (d *DB) RemoveWarning(groupJID, userJID string) (int, error) {
	count, err := d.GetWarnings(groupJID, userJID)
	if err != nil {
		return 0, err
	}
	if count <= 0 {
		return 0, nil
	}
	count--
	_, err = d.sql.Exec(`
		UPDATE group_warnings SET warnings = ?, last_warn_date = CURRENT_TIMESTAMP
		WHERE group_jid = ? AND user_jid = ?;
	`, count, groupJID, userJID)
	if err != nil {
		return 0, err
	}
	return count, nil
}

// ResetWarnings resets a user's warnings in a group to 0
func (d *DB) ResetWarnings(groupJID, userJID string) error {
	_, err := d.sql.Exec(`
		DELETE FROM group_warnings WHERE group_jid = ? AND user_jid = ?;
	`, groupJID, userJID)
	return err
}

// GetWarnings returns current warning count
func (d *DB) GetWarnings(groupJID, userJID string) (int, error) {
	var warnings int
	err := d.sql.QueryRow(`
		SELECT warnings FROM group_warnings WHERE group_jid = ? AND user_jid = ?;
	`, groupJID, userJID).Scan(&warnings)
	if err != nil {
		return 0, nil
	}
	return warnings, nil
}
