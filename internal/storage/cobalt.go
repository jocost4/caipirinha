package storage

import (
	"database/sql"
	"strings"
	"time"
)

type CobaltInstance struct {
	ID               int64
	URL              string
	IsActive         bool
	LatencyMs        int64
	SuccessCount     int
	FailureCount     int
	ConsecutiveFails int
	LastUsedAt       *time.Time
	LastSuccessAt    *time.Time
	QuarantineUntil  *time.Time
}

// InitCobaltSchema initializes table and default seed instances
func (d *DB) InitCobaltSchema() error {
	query := `
	CREATE TABLE IF NOT EXISTS cobalt_instances (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		url TEXT UNIQUE NOT NULL,
		is_active INTEGER DEFAULT 1,
		latency_ms INTEGER DEFAULT 0,
		success_count INTEGER DEFAULT 0,
		failure_count INTEGER DEFAULT 0,
		consecutive_fails INTEGER DEFAULT 0,
		last_used_at DATETIME,
		last_success_at DATETIME,
		quarantine_until DATETIME
	);
	CREATE INDEX IF NOT EXISTS idx_cobalt_active_fails ON cobalt_instances(is_active, consecutive_fails, latency_ms);
	`
	if _, err := d.sql.Exec(query); err != nil {
		return err
	}

	// Seed defaults if empty
	var count int
	_ = d.sql.QueryRow("SELECT COUNT(*) FROM cobalt_instances").Scan(&count)
	if count == 0 {
		defaultInstances := []string{
			"https://rue-cobalt.xenon.zone",
			"https://cobaltapi.cjs.nz",
		}
		for _, inst := range defaultInstances {
			_, _ = d.sql.Exec(`INSERT OR IGNORE INTO cobalt_instances (url) VALUES (?)`, strings.TrimRight(inst, "/"))
		}
	}

	// Un-quarantine any expired or existing quarantines on boot
	_, _ = d.sql.Exec(`UPDATE cobalt_instances SET quarantine_until = NULL, consecutive_fails = 0 WHERE quarantine_until IS NOT NULL AND quarantine_until <= datetime('now')`)
	return nil
}

// ResetCobaltQuarantines clears quarantine and failure counts on all active instances
func (d *DB) ResetCobaltQuarantines() error {
	_, err := d.sql.Exec(`
		UPDATE cobalt_instances
		SET quarantine_until = NULL, consecutive_fails = 0
		WHERE is_active = 1
	`)
	return err
}

// GetBestCobaltInstances retrieves top healthy instances ordered by health and latency
func (d *DB) GetBestCobaltInstances(limit int) ([]CobaltInstance, error) {
	if limit <= 0 {
		limit = 3
	}
	query := `
	SELECT id, url, is_active, latency_ms, success_count, failure_count, consecutive_fails, 
	       last_used_at, last_success_at, quarantine_until
	FROM cobalt_instances
	WHERE is_active = 1
	  AND (quarantine_until IS NULL OR quarantine_until < datetime('now'))
	ORDER BY consecutive_fails ASC, 
	         (CASE WHEN success_count > 0 THEN 0 ELSE 1 END) ASC,
	         (CASE WHEN latency_ms <= 0 THEN 999999 ELSE latency_ms END) ASC, 
	         last_success_at DESC
	LIMIT ?;
	`
	rows, err := d.sql.Query(query, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var list []CobaltInstance
	for rows.Next() {
		var inst CobaltInstance
		var activeInt int
		var lastUsed, lastSuccess, quarantine sql.NullTime

		err := rows.Scan(
			&inst.ID, &inst.URL, &activeInt, &inst.LatencyMs, &inst.SuccessCount,
			&inst.FailureCount, &inst.ConsecutiveFails, &lastUsed, &lastSuccess, &quarantine,
		)
		if err != nil {
			continue
		}
		inst.IsActive = (activeInt == 1)
		if lastUsed.Valid {
			inst.LastUsedAt = &lastUsed.Time
		}
		if lastSuccess.Valid {
			inst.LastSuccessAt = &lastSuccess.Time
		}
		if quarantine.Valid {
			inst.QuarantineUntil = &quarantine.Time
		}
		list = append(list, inst)
	}
	return list, nil
}

// RecordCobaltResult records whether an attempt to use this instance succeeded or failed
func (d *DB) RecordCobaltResult(url string, success bool, latencyMs int64) error {
	url = strings.TrimRight(url, "/")
	if success {
		_, err := d.sql.Exec(`
			UPDATE cobalt_instances
			SET success_count = success_count + 1,
			    consecutive_fails = 0,
			    latency_ms = ?,
			    last_used_at = CURRENT_TIMESTAMP,
			    last_success_at = CURRENT_TIMESTAMP,
			    quarantine_until = NULL
			WHERE url = ?
		`, latencyMs, url)
		return err
	}

	// On failure: increment failure counters, and quarantine for 30m if consecutive_fails >= 3
	var fails int
	_ = d.sql.QueryRow(`SELECT consecutive_fails FROM cobalt_instances WHERE url = ?`, url).Scan(&fails)
	fails++

	if fails >= 3 {
		_, err := d.sql.Exec(`
			UPDATE cobalt_instances
			SET failure_count = failure_count + 1,
			    consecutive_fails = ?,
			    latency_ms = ?,
			    last_used_at = CURRENT_TIMESTAMP,
			    quarantine_until = datetime('now', '+30 minutes')
			WHERE url = ?
		`, fails, latencyMs, url)
		return err
	}

	_, err := d.sql.Exec(`
		UPDATE cobalt_instances
		SET failure_count = failure_count + 1,
		    consecutive_fails = ?,
		    latency_ms = ?,
		    last_used_at = CURRENT_TIMESTAMP
		WHERE url = ?
	`, fails, latencyMs, url)
	return err
}

// AddCobaltInstance registers a new Cobalt instance URL
func (d *DB) AddCobaltInstance(url string) error {
	url = strings.TrimRight(strings.TrimSpace(url), "/")
	if url == "" {
		return sql.ErrNoRows
	}
	_, err := d.sql.Exec(`
		INSERT INTO cobalt_instances (url, is_active)
		VALUES (?, 1)
		ON CONFLICT(url) DO UPDATE SET is_active = 1, consecutive_fails = 0, quarantine_until = NULL
	`, url)
	return err
}

// DeleteCobaltInstance removes an instance by ID or URL
func (d *DB) DeleteCobaltInstance(idOrURL string) error {
	idOrURL = strings.TrimRight(strings.TrimSpace(idOrURL), "/")
	_, err := d.sql.Exec(`DELETE FROM cobalt_instances WHERE url = ? OR id = ?`, idOrURL, idOrURL)
	return err
}

// ListCobaltInstances returns all instances for owner inspection
func (d *DB) ListCobaltInstances() ([]CobaltInstance, error) {
	query := `
	SELECT id, url, is_active, latency_ms, success_count, failure_count, consecutive_fails, 
	       last_used_at, last_success_at, quarantine_until
	FROM cobalt_instances
	ORDER BY is_active DESC, consecutive_fails ASC, latency_ms ASC
	`
	rows, err := d.sql.Query(query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var list []CobaltInstance
	for rows.Next() {
		var inst CobaltInstance
		var activeInt int
		var lastUsed, lastSuccess, quarantine sql.NullTime

		err := rows.Scan(
			&inst.ID, &inst.URL, &activeInt, &inst.LatencyMs, &inst.SuccessCount,
			&inst.FailureCount, &inst.ConsecutiveFails, &lastUsed, &lastSuccess, &quarantine,
		)
		if err != nil {
			continue
		}
		inst.IsActive = (activeInt == 1)
		if lastUsed.Valid {
			inst.LastUsedAt = &lastUsed.Time
		}
		if lastSuccess.Valid {
			inst.LastSuccessAt = &lastSuccess.Time
		}
		if quarantine.Valid {
			inst.QuarantineUntil = &quarantine.Time
		}
		list = append(list, inst)
	}
	return list, nil
}
