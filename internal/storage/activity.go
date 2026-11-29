package storage

import (
	"database/sql"
	"sort"
	"strings"
	"time"
)

func parseSQLiteTime(s string) time.Time {
	for _, layout := range []string{
		time.RFC3339Nano,
		time.RFC3339,
		"2006-01-02 15:04:05.999999999-07:00",
		"2006-01-02 15:04:05-07:00",
		"2006-01-02 15:04:05",
	} {
		if t, err := time.Parse(layout, s); err == nil {
			return t
		}
	}
	return time.Time{}
}

type MemberActivity struct {
	GroupJID      string
	UserJID       string
	MessageCount  int
	LastMessageAt time.Time
}

// GetPNFromLID returns the phone number for a given LID from whatsmeow_lid_map
func (d *DB) GetPNFromLID(lid string) (string, error) {
	lid = strings.TrimSuffix(lid, "@lid")
	var pn string
	err := d.sql.QueryRow("SELECT pn FROM whatsmeow_lid_map WHERE lid = ?", lid).Scan(&pn)
	return pn, err
}

// GetLIDFromPN returns the LID for a given phone number from whatsmeow_lid_map
func (d *DB) GetLIDFromPN(pn string) (string, error) {
	pn = strings.TrimSuffix(pn, "@s.whatsapp.net")
	var lid string
	err := d.sql.QueryRow("SELECT lid FROM whatsmeow_lid_map WHERE pn = ?", pn).Scan(&lid)
	return lid, err
}

// RecordMemberActivity updates or inserts the member message count and timestamp
func (d *DB) RecordMemberActivity(groupJID, userJID string) error {
	if groupJID == "" || userJID == "" {
		return nil
	}

	canonicalJID := userJID
	// Automatically normalize LID to phone JID if mapping exists
	if strings.HasSuffix(userJID, "@lid") {
		lid := strings.TrimSuffix(userJID, "@lid")
		var pn string
		_ = d.sql.QueryRow("SELECT pn FROM whatsmeow_lid_map WHERE lid = ?", lid).Scan(&pn)
		if pn != "" {
			canonicalJID = pn + "@s.whatsapp.net"
		}
	}

	query := `
		INSERT INTO group_member_activity (group_jid, user_jid, message_count, last_message_at)
		VALUES (?, ?, 1, CURRENT_TIMESTAMP)
		ON CONFLICT(group_jid, user_jid) DO UPDATE SET
			message_count = message_count + 1,
			last_message_at = CURRENT_TIMESTAMP;
	`
	_, err := d.sql.Exec(query, groupJID, canonicalJID)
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

	var rawList []MemberActivity
	for rows.Next() {
		var a MemberActivity
		var lastStr string
		if err := rows.Scan(&a.GroupJID, &a.UserJID, &a.MessageCount, &lastStr); err != nil {
			return nil, err
		}
		a.LastMessageAt = parseSQLiteTime(lastStr)
		rawList = append(rawList, a)
	}
	rows.Close()

	// Resolve LIDs after closing rows cursor and merge duplicate LID/PN entries
	merged := make(map[string]*MemberActivity)
	for _, a := range rawList {
		if strings.HasSuffix(a.UserJID, "@lid") {
			lid := strings.TrimSuffix(a.UserJID, "@lid")
			var pn string
			_ = d.sql.QueryRow("SELECT pn FROM whatsmeow_lid_map WHERE lid = ?", lid).Scan(&pn)
			if pn != "" {
				a.UserJID = pn + "@s.whatsapp.net"
			}
		}
		if existing, ok := merged[a.UserJID]; ok {
			existing.MessageCount += a.MessageCount
			if a.LastMessageAt.After(existing.LastMessageAt) {
				existing.LastMessageAt = a.LastMessageAt
			}
		} else {
			cp := a
			merged[a.UserJID] = &cp
		}
	}

	list := make([]MemberActivity, 0, len(merged))
	for _, m := range merged {
		list = append(list, *m)
	}
	sort.Slice(list, func(i, j int) bool {
		return list[i].MessageCount > list[j].MessageCount
	})
	if len(list) > limit {
		list = list[:limit]
	}
	return list, nil
}

// GetUserActivity returns a single user activity and their ranking position in the group
func (d *DB) GetUserActivity(groupJID, userJID string) (*MemberActivity, int, error) {
	var a MemberActivity
	var lastStr string

	altJID := userJID
	if strings.HasSuffix(userJID, "@lid") {
		lid := strings.TrimSuffix(userJID, "@lid")
		var pn string
		_ = d.sql.QueryRow("SELECT pn FROM whatsmeow_lid_map WHERE lid = ?", lid).Scan(&pn)
		if pn != "" {
			altJID = pn + "@s.whatsapp.net"
		}
	} else if strings.HasSuffix(userJID, "@s.whatsapp.net") {
		pn := strings.TrimSuffix(userJID, "@s.whatsapp.net")
		var lid string
		_ = d.sql.QueryRow("SELECT lid FROM whatsmeow_lid_map WHERE pn = ?", pn).Scan(&lid)
		if lid != "" {
			altJID = lid + "@lid"
		}
	}

	query := `
		SELECT group_jid, user_jid, message_count, last_message_at
		FROM group_member_activity
		WHERE group_jid = ? AND (user_jid = ? OR user_jid = ?)
		ORDER BY message_count DESC
		LIMIT 1;
	`
	err := d.sql.QueryRow(query, groupJID, userJID, altJID).Scan(&a.GroupJID, &a.UserJID, &a.MessageCount, &lastStr)
	if err == sql.ErrNoRows {
		return nil, 0, nil
	} else if err != nil {
		return nil, 0, err
	}
	a.LastMessageAt = parseSQLiteTime(lastStr)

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

// GetGroupActivities returns all recorded activities for a group mapped by user_jid and aliases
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
		a.LastMessageAt = parseSQLiteTime(lastStr)
		res[a.UserJID] = &a

		// Also index by user part (e.g. 556599... or lid number)
		user := a.UserJID
		if idx := strings.Index(user, "@"); idx != -1 {
			user = user[:idx]
		}
		res[user] = &a
	}
	return res, nil
}
