package storage

import (
	"database/sql"
	"time"
)

type Note struct {
	ID        int
	GroupJID  string
	Key       string
	Content   string
	CreatedBy string
	CreatedAt time.Time
}

func (d *DB) SetNote(groupJID, key, content, createdBy string) error {
	query := `
	INSERT INTO group_notes (group_jid, note_key, content, created_by, updated_at)
	VALUES (?, ?, ?, ?, CURRENT_TIMESTAMP)
	ON CONFLICT(group_jid, note_key) DO UPDATE SET
		content = excluded.content,
		created_by = excluded.created_by,
		updated_at = CURRENT_TIMESTAMP;
	`
	_, err := d.sql.Exec(query, groupJID, key, content, createdBy)
	return err
}

func (d *DB) GetNote(groupJID, key string) (string, error) {
	var content string
	err := d.sql.QueryRow(`
		SELECT content FROM group_notes WHERE group_jid = ? AND note_key = ?
	`, groupJID, key).Scan(&content)
	if err == sql.ErrNoRows {
		return "", nil
	}
	return content, err
}

func (d *DB) DeleteNote(groupJID, key string) (bool, error) {
	res, err := d.sql.Exec(`
		DELETE FROM group_notes WHERE group_jid = ? AND note_key = ?
	`, groupJID, key)
	if err != nil {
		return false, err
	}
	rows, err := res.RowsAffected()
	return rows > 0, err
}

func (d *DB) ListNotes(groupJID string) ([]string, error) {
	rows, err := d.sql.Query(`
		SELECT note_key FROM group_notes WHERE group_jid = ? ORDER BY note_key ASC
	`, groupJID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var keys []string
	for rows.Next() {
		var k string
		if err := rows.Scan(&k); err != nil {
			return nil, err
		}
		keys = append(keys, k)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return keys, nil
}
