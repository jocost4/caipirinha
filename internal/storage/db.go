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
		antifake INTEGER DEFAULT 0,
		autosticker INTEGER DEFAULT 0,
		welcome_enabled INTEGER DEFAULT 0,
		welcome_msg TEXT,
		goodbye_enabled INTEGER DEFAULT 0,
		goodbye_msg TEXT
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

// AntiFake helpers
func (d *DB) SetAntiFake(groupJID string, enabled bool) error {
	val := 0
	if enabled {
		val = 1
	}
	_, err := d.sql.Exec(`
		INSERT INTO groups (jid, antifake) VALUES (?, ?)
		ON CONFLICT(jid) DO UPDATE SET antifake = excluded.antifake;
	`, groupJID, val)
	return err
}

func (d *DB) IsAntiFake(groupJID string) bool {
	var antifake int
	err := d.sql.QueryRow(`SELECT antifake FROM groups WHERE jid = ?`, groupJID).Scan(&antifake)
	if err != nil {
		return false
	}
	return antifake == 1
}

// AutoSticker helpers
func (d *DB) SetAutoSticker(groupJID string, enabled bool) error {
	val := 0
	if enabled {
		val = 1
	}
	_, err := d.sql.Exec(`
		INSERT INTO groups (jid, autosticker) VALUES (?, ?)
		ON CONFLICT(jid) DO UPDATE SET autosticker = excluded.autosticker;
	`, groupJID, val)
	return err
}

func (d *DB) IsAutoSticker(groupJID string) bool {
	var autosticker int
	err := d.sql.QueryRow(`SELECT autosticker FROM groups WHERE jid = ?`, groupJID).Scan(&autosticker)
	if err != nil {
		return false
	}
	return autosticker == 1
}

// Welcome helpers
func (d *DB) SetWelcome(groupJID string, enabled bool, customMsg string) error {
	val := 0
	if enabled {
		val = 1
	}
	_, err := d.sql.Exec(`
		INSERT INTO groups (jid, welcome_enabled, welcome_msg) VALUES (?, ?, ?)
		ON CONFLICT(jid) DO UPDATE SET welcome_enabled = excluded.welcome_enabled, welcome_msg = excluded.welcome_msg;
	`, groupJID, val, customMsg)
	return err
}

func (d *DB) GetWelcome(groupJID string) (bool, string, error) {
	var enabled int
	var msg sql.NullString
	err := d.sql.QueryRow(`SELECT welcome_enabled, welcome_msg FROM groups WHERE jid = ?`, groupJID).Scan(&enabled, &msg)
	if err != nil {
		return false, "", nil
	}
	return enabled == 1, msg.String, nil
}

// Goodbye helpers
func (d *DB) SetGoodbye(groupJID string, enabled bool, customMsg string) error {
	val := 0
	if enabled {
		val = 1
	}
	_, err := d.sql.Exec(`
		INSERT INTO groups (jid, goodbye_enabled, goodbye_msg) VALUES (?, ?, ?)
		ON CONFLICT(jid) DO UPDATE SET goodbye_enabled = excluded.goodbye_enabled, goodbye_msg = excluded.goodbye_msg;
	`, groupJID, val, customMsg)
	return err
}

func (d *DB) GetGoodbye(groupJID string) (bool, string, error) {
	var enabled int
	var msg sql.NullString
	err := d.sql.QueryRow(`SELECT goodbye_enabled, goodbye_msg FROM groups WHERE jid = ?`, groupJID).Scan(&enabled, &msg)
	if err != nil {
		return false, "", nil
	}
	return enabled == 1, msg.String, nil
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
