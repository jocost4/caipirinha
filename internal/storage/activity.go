package storage

import (
	"database/sql"
	"time"
)

type MemberActivity struct {
	GroupJID      string
	UserJID       string
	MessageCount  int
	LastMessageAt time.Time
}

// RecordMemberActivity updates or inserts the member message count and timestamp
func (d *DB) RecordMemberActivity(groupJID, userJID string) error {
	if groupJID == "" || userJID == "" {
		return nil
	}
	query := `
		INSERT INTO group_member_activity (group_jid, user_jid, message_count, last_message_at)
		VALUES (?, ?, 1, CURRENT_TIMESTAMP)
		ON CONFLICT(group_jid, user_jid) DO UPDATE SET
			message_count = message_count + 1,
			last_message_at = CURRENT_TIMESTAMP;
	`
	_, err := d.sql.Exec(query, groupJID, userJID)
	return err
}

// GetGroupTopSenders returns the top message senders in a given group
func (d *DB) GetGroupTopSenders(groupJID string, limit int) ([]MemberActivity, error) {
	if limit <= 0 {
		limit = 10
	}
	query := `
		SELECT group_jid, user_jid, message_count, last_message_at
		FROM group_member_activity
		WHERE group_jid = ?
		ORDER BY message_count DESC
		LIMIT ?;
	`
	rows, err := d.sql.Query(query, groupJID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var list []MemberActivity
	for rows.Next() {
		var a MemberActivity
		var lastStr string
		if err := rows.Scan(&a.GroupJID, &a.UserJID, &a.MessageCount, &lastStr); err != nil {
			return nil, err
		}
		a.LastMessageAt, _ = time.Parse("2006-01-02 15:04:05", lastStr)
		list = append(list, a)
	}
	return list, nil
}

// GetUserActivity returns a single user activity and their ranking position in the group
func (d *DB) GetUserActivity(groupJID, userJID string) (*MemberActivity, int, error) {
	var a MemberActivity
	var lastStr string
	query := `
		SELECT group_jid, user_jid, message_count, last_message_at
		FROM group_member_activity
		WHERE group_jid = ? AND user_jid = ?;
	`
	err := d.sql.QueryRow(query, groupJID, userJID).Scan(&a.GroupJID, &a.UserJID, &a.MessageCount, &lastStr)
	if err == sql.ErrNoRows {
		return nil, 0, nil
	} else if err != nil {
		return nil, 0, err
	}
	a.LastMessageAt, _ = time.Parse("2006-01-02 15:04:05", lastStr)

	// Calculate rank
	var rank int
	rankQuery := `
		SELECT COUNT(*) + 1
		FROM group_member_activity
		WHERE group_jid = ? AND message_count > ?;
	`
	_ = d.sql.QueryRow(rankQuery, groupJID, a.MessageCount).Scan(&rank)
	return &a, rank, nil
}

// GetGroupActivities returns all recorded activities for a group mapped by user_jid
func (d *DB) GetGroupActivities(groupJID string) (map[string]*MemberActivity, error) {
	query := `
		SELECT group_jid, user_jid, message_count, last_message_at
		FROM group_member_activity
		WHERE group_jid = ?;
	`
	rows, err := d.sql.Query(query, groupJID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	res := make(map[string]*MemberActivity)
	for rows.Next() {
		var a MemberActivity
		var lastStr string
		if err := rows.Scan(&a.GroupJID, &a.UserJID, &a.MessageCount, &lastStr); err != nil {
			return nil, err
		}
		a.LastMessageAt, _ = time.Parse("2006-01-02 15:04:05", lastStr)
		res[a.UserJID] = &a
	}
	return res, nil
}
