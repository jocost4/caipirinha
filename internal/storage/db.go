package storage

import (
	"database/sql"
	"fmt"
	"math"
	"strings"
	"sync"
	"time"

	_ "github.com/mattn/go-sqlite3"
)

type DB struct {
	sql              *sql.DB
	groupPrefixCache sync.Map // map[string]string (jid -> prefix)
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
		prefix TEXT DEFAULT '',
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
		is_banned INTEGER DEFAULT 0,
		balance INTEGER DEFAULT 100,
		xp INTEGER DEFAULT 0,
		level INTEGER DEFAULT 1,
		last_daily TEXT DEFAULT ''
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

	CREATE TABLE IF NOT EXISTS group_notes (
		group_jid TEXT NOT NULL,
		note_key TEXT NOT NULL,
		content TEXT NOT NULL,
		created_by TEXT NOT NULL,
		updated_at DATETIME DEFAULT CURRENT_TIMESTAMP,
		PRIMARY KEY(group_jid, note_key)
	);
	`
	_, err := d.sql.Exec(query)
	if err != nil {
		return err
	}

	// Run migrations for existing databases
	_, _ = d.sql.Exec(`ALTER TABLE groups ADD COLUMN prefix TEXT DEFAULT '';`)
	_, _ = d.sql.Exec(`ALTER TABLE users ADD COLUMN balance INTEGER DEFAULT 100;`)
	_, _ = d.sql.Exec(`ALTER TABLE users ADD COLUMN xp INTEGER DEFAULT 0;`)
	_, _ = d.sql.Exec(`ALTER TABLE users ADD COLUMN level INTEGER DEFAULT 1;`)
	_, _ = d.sql.Exec(`ALTER TABLE users ADD COLUMN last_daily TEXT DEFAULT '';`)
	_, _ = d.sql.Exec(`ALTER TABLE users ADD COLUMN last_mine INTEGER DEFAULT 0;`)
	_, _ = d.sql.Exec(`ALTER TABLE users ADD COLUMN bank_balance INTEGER DEFAULT 0;`)
	_, _ = d.sql.Exec(`ALTER TABLE users ADD COLUMN shield_until INTEGER DEFAULT 0;`)
	_, _ = d.sql.Exec(`ALTER TABLE users ADD COLUMN aura INTEGER DEFAULT 0;`)
	_, _ = d.sql.Exec(`ALTER TABLE users ADD COLUMN custom_title TEXT DEFAULT '';`)
	_, _ = d.sql.Exec(`ALTER TABLE users ADD COLUMN crowbar_uses INTEGER DEFAULT 0;`)
	_, _ = d.sql.Exec(`ALTER TABLE users ADD COLUMN habeas_uses INTEGER DEFAULT 0;`)
	_, _ = d.sql.Exec(`ALTER TABLE users ADD COLUMN last_steal INTEGER DEFAULT 0;`)
	_, _ = d.sql.Exec(`ALTER TABLE users ADD COLUMN last_robbed INTEGER DEFAULT 0;`)
	_, _ = d.sql.Exec(`ALTER TABLE users ADD COLUMN last_bank_heist INTEGER DEFAULT 0;`)
	_, _ = d.sql.Exec(`ALTER TABLE users ADD COLUMN pickaxe_level INTEGER DEFAULT 1;`)
	_, _ = d.sql.Exec(`ALTER TABLE users ADD COLUMN rpg_class TEXT DEFAULT '';`)
	_, _ = d.sql.Exec(`ALTER TABLE users ADD COLUMN class_changed_at INTEGER DEFAULT 0;`)
	_, _ = d.sql.Exec(`ALTER TABLE users ADD COLUMN farm_banned_cmds TEXT DEFAULT '';`)
	_, _ = d.sql.Exec(`CREATE TABLE IF NOT EXISTS marriages (
		user1_jid TEXT NOT NULL,
		user2_jid TEXT NOT NULL,
		married_at INTEGER NOT NULL,
		PRIMARY KEY(user1_jid)
	);`)

	// B-Tree Indexes for O(log N + K) Top-K leaderboards and quick lookups
	_, _ = d.sql.Exec(`CREATE INDEX IF NOT EXISTS idx_users_balance ON users(balance DESC);`)
	_, _ = d.sql.Exec(`CREATE INDEX IF NOT EXISTS idx_users_xp ON users(xp DESC);`)
	_, _ = d.sql.Exec(`CREATE INDEX IF NOT EXISTS idx_users_aura ON users(aura DESC);`)
	_, _ = d.sql.Exec(`CREATE INDEX IF NOT EXISTS idx_group_notes_lookup ON group_notes(group_jid, note_key);`)
	_, _ = d.sql.Exec(`CREATE TABLE IF NOT EXISTS group_member_activity (
		group_jid TEXT NOT NULL,
		user_jid TEXT NOT NULL,
		message_count INTEGER DEFAULT 0,
		last_message_at DATETIME DEFAULT CURRENT_TIMESTAMP,
		PRIMARY KEY(group_jid, user_jid)
	);`)
	_, _ = d.sql.Exec(`CREATE INDEX IF NOT EXISTS idx_activity_group_count ON group_member_activity(group_jid, message_count DESC);`)
	_, _ = d.sql.Exec(`CREATE INDEX IF NOT EXISTS idx_activity_group_last ON group_member_activity(group_jid, last_message_at DESC);`)
	_, _ = d.sql.Exec(`CREATE TABLE IF NOT EXISTS group_disabled_features (
		group_jid TEXT NOT NULL,
		feature_key TEXT NOT NULL,
		PRIMARY KEY(group_jid, feature_key)
	);`)
	_, _ = d.sql.Exec(`CREATE TABLE IF NOT EXISTS word_game_decks (
		deck_key TEXT PRIMARY KEY,
		order_json TEXT NOT NULL,
		deck_index INTEGER NOT NULL DEFAULT 0,
		total_words INTEGER NOT NULL DEFAULT 0
	);`)
	_, _ = d.sql.Exec(`CREATE TABLE IF NOT EXISTS group_bounties (
		group_jid TEXT NOT NULL,
		target_jid TEXT NOT NULL,
		amount INTEGER NOT NULL DEFAULT 0,
		posted_by TEXT NOT NULL DEFAULT '',
		updated_at DATETIME DEFAULT CURRENT_TIMESTAMP,
		PRIMARY KEY(group_jid, target_jid)
	);`)
	_, _ = d.sql.Exec(`CREATE TABLE IF NOT EXISTS season_hall_of_fame (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		group_jid TEXT NOT NULL,
		season_label TEXT NOT NULL,
		rank_pos INTEGER NOT NULL,
		user_jid TEXT NOT NULL,
		wealth INTEGER NOT NULL DEFAULT 0,
		level INTEGER NOT NULL DEFAULT 1,
		aura INTEGER NOT NULL DEFAULT 0,
		created_at DATETIME DEFAULT CURRENT_TIMESTAMP
	);`)
	_, _ = d.sql.Exec(`CREATE INDEX IF NOT EXISTS idx_hall_group ON season_hall_of_fame(group_jid, id DESC);`)
	_, _ = d.sql.Exec(`CREATE TABLE IF NOT EXISTS season_meta (
		group_jid TEXT PRIMARY KEY,
		last_season TEXT NOT NULL DEFAULT ''
	);`)
	_, _ = d.sql.Exec(`CREATE TABLE IF NOT EXISTS bot_changelog (
		id INTEGER PRIMARY KEY CHECK (id = 1),
		content TEXT NOT NULL,
		updated_at DATETIME DEFAULT CURRENT_TIMESTAMP
	);`)
	_, _ = d.sql.Exec(`CREATE TABLE IF NOT EXISTS group_bank_vault (
		group_jid TEXT PRIMARY KEY,
		balance INTEGER NOT NULL DEFAULT 1000,
		last_tax_date TEXT NOT NULL DEFAULT ''
	);`)

	if err := d.InitCobaltSchema(); err != nil {
		return err
	}
	return nil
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

// User Economy & Leveling

type UserData struct {
	JID            string
	Balance        int
	BankBalance    int
	XP             int
	Level          int
	LastDaily      string
	LastMine       int64
	ShieldUntil    int64
	Aura           int
	CustomTitle    string
	CrowbarUses    int
	HabeasUses     int
	PickaxeLevel   int
	RPGClass       string
	ClassChangedAt int64
	FarmBannedCmds string
}

type MarriageInfo struct {
	PartnerJID string
	MarriedAt  time.Time
}

func (d *DB) GetUserEconomy(jid string) (*UserData, error) {
	var u UserData
	u.JID = jid
	err := d.sql.QueryRow(`
		SELECT balance, COALESCE(bank_balance, 0), xp, level, COALESCE(last_daily, ''), COALESCE(last_mine, 0), COALESCE(shield_until, 0),
		       COALESCE(aura, 0), COALESCE(custom_title, ''), COALESCE(crowbar_uses, 0), COALESCE(habeas_uses, 0), COALESCE(pickaxe_level, 1),
		       COALESCE(rpg_class, ''), COALESCE(class_changed_at, 0), COALESCE(farm_banned_cmds, '')
		FROM users WHERE jid = ?
	`, jid).Scan(&u.Balance, &u.BankBalance, &u.XP, &u.Level, &u.LastDaily, &u.LastMine, &u.ShieldUntil, &u.Aura, &u.CustomTitle, &u.CrowbarUses, &u.HabeasUses, &u.PickaxeLevel, &u.RPGClass, &u.ClassChangedAt, &u.FarmBannedCmds)
	if err == sql.ErrNoRows {
		_, _ = d.sql.Exec(`INSERT INTO users (jid, balance, bank_balance, xp, level, last_daily, last_mine, shield_until, aura, custom_title, crowbar_uses, habeas_uses, pickaxe_level, rpg_class, class_changed_at, farm_banned_cmds) VALUES (?, 100, 0, 0, 1, '', 0, 0, 0, '', 0, 0, 1, '', 0, '')`, jid)
		return &UserData{JID: jid, Balance: 100, BankBalance: 0, XP: 0, Level: 1, LastMine: 0, PickaxeLevel: 1}, nil
	}
	if err != nil {
		return nil, err
	}
	if u.PickaxeLevel < 1 {
		u.PickaxeLevel = 1
	}
	return &u, nil
}

// SetFarmBannedCmds sets comma-separated commands whose coin/XP rewards are zeroed for this user
func (d *DB) SetFarmBannedCmds(jid, cmds string) error {
	if _, err := d.GetUserEconomy(jid); err != nil {
		return err
	}
	_, err := d.sql.Exec(`UPDATE users SET farm_banned_cmds = ? WHERE jid = ?`, strings.ToLower(strings.TrimSpace(cmds)), jid)
	return err
}

// IsFarmBanned returns true if cmdName (e.g. "minerar", "forca") is zeroed for this user
func (d *DB) IsFarmBanned(jid, cmdName string) bool {
	if d == nil || d.sql == nil || jid == "" {
		return false
	}
	var raw string
	if err := d.sql.QueryRow(`SELECT COALESCE(farm_banned_cmds, '') FROM users WHERE jid = ?`, jid).Scan(&raw); err != nil || raw == "" {
		return false
	}
	target := strings.ToLower(strings.TrimSpace(cmdName))
	for _, p := range strings.Split(raw, ",") {
		p = strings.TrimSpace(strings.ToLower(p))
		if p == target || p == "all" || p == "tudo" {
			return true
		}
	}
	return false
}

// ConfiscateUserWealth fines a user (wallet first, then bank) and deposits the confiscated amount into group_bank_vault
func (d *DB) ConfiscateUserWealth(groupJID, jid string, amount int, all bool) (int, int, error) {
	if _, err := d.GetUserEconomy(jid); err != nil {
		return 0, 0, err
	}
	_ = d.GetBankVault(groupJID)
	tx, err := d.sql.Begin()
	if err != nil {
		return 0, 0, err
	}
	defer tx.Rollback()

	var wallet, bank int
	if err := tx.QueryRow(`SELECT balance, COALESCE(bank_balance, 0) FROM users WHERE jid = ?`, jid).Scan(&wallet, &bank); err != nil {
		return 0, 0, err
	}
	var fromWallet, fromBank int
	if all {
		fromWallet = wallet
		fromBank = bank
	} else {
		rem := amount
		if rem > wallet {
			fromWallet = wallet
			rem -= wallet
		} else {
			fromWallet = rem
			rem = 0
		}
		if rem > 0 {
			if rem > bank {
				fromBank = bank
			} else {
				fromBank = rem
			}
		}
	}
	total := fromWallet + fromBank
	if total > 0 {
		if _, err := tx.Exec(`UPDATE users SET balance = balance - ?, bank_balance = COALESCE(bank_balance, 0) - ? WHERE jid = ?`, fromWallet, fromBank, jid); err != nil {
			return 0, 0, err
		}
		if groupJID != "" {
			_, _ = tx.Exec(`UPDATE group_bank_vault SET balance = balance + ? WHERE group_jid = ?`, total, groupJID)
		}
	}
	if err := tx.Commit(); err != nil {
		return 0, 0, err
	}
	return fromWallet, fromBank, nil
}

// SetRPGClass sets the user's RPG class and records the change timestamp.
func (d *DB) SetRPGClass(jid, className string) error {
	if _, err := d.GetUserEconomy(jid); err != nil {
		return err
	}
	_, err := d.sql.Exec(`UPDATE users SET rpg_class = ?, class_changed_at = ? WHERE jid = ?`, className, time.Now().Unix(), jid)
	return err
}

// UpgradePickaxe atomically deducts cost from wallet and increments pickaxe_level up to maxLevel.
func (d *DB) UpgradePickaxe(jid string, cost int, maxLevel int) (int, int, error) {
	if _, err := d.GetUserEconomy(jid); err != nil {
		return 0, 0, err
	}
	tx, err := d.sql.Begin()
	if err != nil {
		return 0, 0, err
	}
	defer tx.Rollback()

	var bal, lvl int
	if err := tx.QueryRow(`SELECT balance, COALESCE(pickaxe_level, 1) FROM users WHERE jid = ?`, jid).Scan(&bal, &lvl); err != nil {
		return 0, 0, err
	}
	if lvl < 1 {
		lvl = 1
	}
	if lvl >= maxLevel {
		return lvl, bal, fmt.Errorf("picareta já está no nível máximo")
	}
	if bal < cost {
		return lvl, bal, fmt.Errorf("saldo insuficiente")
	}
	newLvl := lvl + 1
	newBal := bal - cost
	if _, err := tx.Exec(`UPDATE users SET balance = ?, pickaxe_level = ? WHERE jid = ?`, newBal, newLvl, jid); err != nil {
		return lvl, bal, err
	}
	if err := tx.Commit(); err != nil {
		return lvl, bal, err
	}
	return newLvl, newBal, nil
}

// AddAura adds (or subtracts) aura points for a user and returns the new aura total
func (d *DB) AddAura(jid string, delta int) (int, error) {
	u, err := d.GetUserEconomy(jid)
	if err != nil {
		return 0, err
	}
	newAura := u.Aura + delta
	_, err = d.sql.Exec(`UPDATE users SET aura = ? WHERE jid = ?`, newAura, jid)
	return newAura, err
}

// SetCustomTitle charges cost from wallet and sets a custom profile title
func (d *DB) SetCustomTitle(jid, title string, cost int) (int, error) {
	u, err := d.GetUserEconomy(jid)
	if err != nil {
		return 0, err
	}
	if u.Balance < cost {
		return u.Balance, fmt.Errorf("saldo insuficiente")
	}
	newBal := u.Balance - cost
	_, err = d.sql.Exec(`UPDATE users SET balance = ?, custom_title = ? WHERE jid = ?`, newBal, title, jid)
	return newBal, err
}

// BuyShopItem charges cost from wallet and increments an allowed inventory column ("crowbar_uses" or "habeas_uses")
func (d *DB) BuyShopItem(jid, col string, cost int) (newBalance int, newQty int, err error) {
	if col != "crowbar_uses" && col != "habeas_uses" {
		return 0, 0, fmt.Errorf("item inválido")
	}
	u, err := d.GetUserEconomy(jid)
	if err != nil {
		return 0, 0, err
	}
	if u.Balance < cost {
		return u.Balance, 0, fmt.Errorf("saldo insuficiente")
	}
	newBalance = u.Balance - cost
	if col == "crowbar_uses" {
		newQty = u.CrowbarUses + 1
	} else {
		newQty = u.HabeasUses + 1
	}
	_, err = d.sql.Exec(fmt.Sprintf(`UPDATE users SET balance = ?, %s = ? WHERE jid = ?`, col), newBalance, newQty, jid)
	return newBalance, newQty, err
}

// ConsumeShopItem decrements an inventory item if the user has at least 1
func (d *DB) ConsumeShopItem(jid, col string) (bool, error) {
	if col != "crowbar_uses" && col != "habeas_uses" {
		return false, fmt.Errorf("item inválido")
	}
	res, err := d.sql.Exec(fmt.Sprintf(`UPDATE users SET %s = %s - 1 WHERE jid = ? AND COALESCE(%s, 0) > 0`, col, col, col), jid)
	if err != nil {
		return false, err
	}
	aff, _ := res.RowsAffected()
	return aff > 0, nil
}

func isAllowedCooldownCol(col string) bool {
	return col == "last_steal" || col == "last_robbed" || col == "last_bank_heist"
}

// IsUnderCooldown checks whether a persistent SQLite timestamp column is still within cooldownSecs
func (d *DB) IsUnderCooldown(jid, col string, cooldownSecs int64) (bool, int64) {
	if !isAllowedCooldownCol(col) {
		return false, 0
	}
	var ts int64
	err := d.sql.QueryRow(fmt.Sprintf(`SELECT COALESCE(%s, 0) FROM users WHERE jid = ?`, col), jid).Scan(&ts)
	if err != nil || ts <= 0 {
		return false, 0
	}
	elapsed := time.Now().Unix() - ts
	if elapsed < cooldownSecs {
		return true, cooldownSecs - elapsed
	}
	return false, 0
}

// TouchCooldown records the current unix timestamp into a persistent SQLite cooldown column
func (d *DB) TouchCooldown(jid, col string) error {
	if !isAllowedCooldownCol(col) {
		return fmt.Errorf("coluna de cooldown inválida")
	}
	_, _ = d.GetUserEconomy(jid)
	_, err := d.sql.Exec(fmt.Sprintf(`UPDATE users SET %s = ? WHERE jid = ?`, col), time.Now().Unix(), jid)
	return err
}

// Per-group command / module disable toggles

func (d *DB) DisableGroupFeature(groupJID, key string) error {
	key = strings.ToLower(strings.TrimSpace(key))
	if groupJID == "" || key == "" {
		return nil
	}
	_, err := d.sql.Exec(`INSERT OR IGNORE INTO group_disabled_features (group_jid, feature_key) VALUES (?, ?)`, groupJID, key)
	return err
}

func (d *DB) EnableGroupFeature(groupJID, key string) error {
	key = strings.ToLower(strings.TrimSpace(key))
	if groupJID == "" || key == "" {
		return nil
	}
	_, err := d.sql.Exec(`DELETE FROM group_disabled_features WHERE group_jid = ? AND feature_key = ?`, groupJID, key)
	return err
}

func (d *DB) ListGroupDisabledFeatures(groupJID string) ([]string, error) {
	rows, err := d.sql.Query(`SELECT feature_key FROM group_disabled_features WHERE group_jid = ? ORDER BY feature_key ASC`, groupJID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []string
	for rows.Next() {
		var k string
		if err := rows.Scan(&k); err == nil {
			list = append(list, k)
		}
	}
	return list, nil
}

// DepositBank transfers money from wallet to bank cofre
func (d *DB) DepositBank(jid string, amount int) (newWallet, newBank int, err error) {
	if amount <= 0 {
		return 0, 0, fmt.Errorf("o valor do depósito deve ser maior que zero")
	}
	u, err := d.GetUserEconomy(jid)
	if err != nil {
		return 0, 0, err
	}
	if u.Balance < amount {
		return 0, 0, fmt.Errorf("saldo insuficiente na carteira (você possui %d moedas)", u.Balance)
	}

	tx, err := d.sql.Begin()
	if err != nil {
		return 0, 0, err
	}
	defer tx.Rollback()

	_, err = tx.Exec(`UPDATE users SET balance = balance - ?, bank_balance = COALESCE(bank_balance, 0) + ? WHERE jid = ?`, amount, amount, jid)
	if err != nil {
		return 0, 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, 0, err
	}

	uAfter, err := d.GetUserEconomy(jid)
	if err != nil {
		return 0, 0, err
	}
	return uAfter.Balance, uAfter.BankBalance, nil
}

// WithdrawBank transfers money from bank cofre back to wallet
func (d *DB) WithdrawBank(jid string, amount int) (newWallet, newBank int, err error) {
	if amount <= 0 {
		return 0, 0, fmt.Errorf("o valor do saque deve ser maior que zero")
	}
	u, err := d.GetUserEconomy(jid)
	if err != nil {
		return 0, 0, err
	}
	if u.BankBalance < amount {
		return 0, 0, fmt.Errorf("saldo insuficiente no cofre (você possui %d moedas guardadas)", u.BankBalance)
	}

	tx, err := d.sql.Begin()
	if err != nil {
		return 0, 0, err
	}
	defer tx.Rollback()

	_, err = tx.Exec(`UPDATE users SET balance = balance + ?, bank_balance = COALESCE(bank_balance, 0) - ? WHERE jid = ?`, amount, amount, jid)
	if err != nil {
		return 0, 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, 0, err
	}

	uAfter, err := d.GetUserEconomy(jid)
	if err != nil {
		return 0, 0, err
	}
	return uAfter.Balance, uAfter.BankBalance, nil
}

// BuyShield purchases or extends the user's shield protection
func (d *DB) BuyShield(jid string, duration time.Duration, cost int) (expiresAt time.Time, newBalance int, err error) {
	if cost < 0 {
		return time.Time{}, 0, fmt.Errorf("custo inválido")
	}

	u, err := d.GetUserEconomy(jid)
	if err != nil {
		return time.Time{}, 0, err
	}
	if u.Balance < cost {
		return time.Time{}, 0, fmt.Errorf("saldo insuficiente na carteira (você possui %d moedas)", u.Balance)
	}

	now := time.Now()
	var newUntil time.Time
	if u.ShieldUntil > now.Unix() {
		newUntil = time.Unix(u.ShieldUntil, 0).Add(duration)
	} else {
		newUntil = now.Add(duration)
	}

	tx, err := d.sql.Begin()
	if err != nil {
		return time.Time{}, 0, err
	}
	defer tx.Rollback()

	_, err = tx.Exec(`UPDATE users SET balance = balance - ?, shield_until = ? WHERE jid = ?`, cost, newUntil.Unix(), jid)
	if err != nil {
		return time.Time{}, 0, err
	}
	if err := tx.Commit(); err != nil {
		return time.Time{}, 0, err
	}

	uAfter, err := d.GetUserEconomy(jid)
	if err != nil {
		return newUntil, u.Balance - cost, nil
	}
	return newUntil, uAfter.Balance, nil
}

// GetMarriage returns the marriage info of a user if married
func (d *DB) GetMarriage(jid string) (*MarriageInfo, error) {
	var partnerJID string
	var marriedAtUnix int64
	err := d.sql.QueryRow(`SELECT user2_jid, married_at FROM marriages WHERE user1_jid = ?`, jid).Scan(&partnerJID, &marriedAtUnix)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &MarriageInfo{
		PartnerJID: partnerJID,
		MarriedAt:  time.Unix(marriedAtUnix, 0),
	}, nil
}

// SetMarriage registers a mutual marriage between two users
func (d *DB) SetMarriage(user1, user2 string) error {
	now := time.Now().Unix()
	tx, err := d.sql.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	_, err = tx.Exec(`INSERT INTO marriages (user1_jid, user2_jid, married_at) VALUES (?, ?, ?)
		ON CONFLICT(user1_jid) DO UPDATE SET user2_jid = excluded.user2_jid, married_at = excluded.married_at`, user1, user2, now)
	if err != nil {
		return err
	}
	_, err = tx.Exec(`INSERT INTO marriages (user1_jid, user2_jid, married_at) VALUES (?, ?, ?)
		ON CONFLICT(user1_jid) DO UPDATE SET user2_jid = excluded.user2_jid, married_at = excluded.married_at`, user2, user1, now)
	if err != nil {
		return err
	}

	return tx.Commit()
}

// DeleteMarriage removes the marriage for user1 and their partner
func (d *DB) DeleteMarriage(user1 string) (partnerJID string, err error) {
	m, err := d.GetMarriage(user1)
	if err != nil || m == nil {
		return "", err
	}
	partner := m.PartnerJID

	tx, err := d.sql.Begin()
	if err != nil {
		return "", err
	}
	defer tx.Rollback()

	_, _ = tx.Exec(`DELETE FROM marriages WHERE user1_jid = ?`, user1)
	_, _ = tx.Exec(`DELETE FROM marriages WHERE user1_jid = ?`, partner)

	if err := tx.Commit(); err != nil {
		return "", err
	}
	return partner, nil
}

// CanMine checks if user can mine (cooldown: 15 minutes, 900 seconds)
func (d *DB) AttemptMine(jid string, cooldownSeconds int64) (allowed bool, remainingSeconds int64, err error) {
	u, err := d.GetUserEconomy(jid)
	if err != nil {
		return false, 0, err
	}

	now := time.Now().Unix()
	if now-u.LastMine < cooldownSeconds {
		return false, cooldownSeconds - (now - u.LastMine), nil
	}

	_, err = d.sql.Exec(`
		INSERT INTO users (jid, last_mine) VALUES (?, ?)
		ON CONFLICT(jid) DO UPDATE SET last_mine = ?;
	`, jid, now, now)
	if err != nil {
		return false, 0, err
	}
	return true, 0, nil
}

func (d *DB) AddBalance(jid string, amount int) (int, error) {
	_, err := d.sql.Exec(`
		INSERT INTO users (jid, balance, xp, level, last_daily) VALUES (?, 100 + ?, 0, 1, '')
		ON CONFLICT(jid) DO UPDATE SET balance = balance + excluded.balance - 100;
	`, jid, amount)
	if err != nil {
		return 0, err
	}
	var newBal int
	_ = d.sql.QueryRow(`SELECT balance FROM users WHERE jid = ?`, jid).Scan(&newBal)
	return newBal, nil
}

func (d *DB) ClaimDaily(jid string, bonus int) (bool, int, error) {
	u, err := d.GetUserEconomy(jid)
	if err != nil {
		return false, 0, err
	}
	today := time.Now().Format("2006-01-02")
	if u.LastDaily == today {
		return false, u.Balance, nil
	}

	newBal := u.Balance + bonus
	_, err = d.sql.Exec(`
		INSERT INTO users (jid, balance, last_daily) VALUES (?, ?, ?)
		ON CONFLICT(jid) DO UPDATE SET balance = balance + ?, last_daily = ?;
	`, jid, newBal, today, bonus, today)
	if err != nil {
		return false, 0, err
	}
	return true, newBal, nil
}

func (d *DB) TransferBalance(fromJID, toJID string, amount int) (int, error) {
	tx, err := d.sql.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	var fromBal int
	err = tx.QueryRow(`SELECT balance FROM users WHERE jid = ?`, fromJID).Scan(&fromBal)
	if err == sql.ErrNoRows {
		fromBal = 100
		_, _ = tx.Exec(`INSERT INTO users (jid, balance, xp, level, last_daily, last_mine) VALUES (?, 100, 0, 1, '', 0)`, fromJID)
	} else if err != nil {
		return 0, err
	}

	if fromBal < amount {
		return fromBal, fmt.Errorf("saldo insuficiente (seu saldo é de %d moedas)", fromBal)
	}

	_, err = tx.Exec(`UPDATE users SET balance = balance - ? WHERE jid = ?`, amount, fromJID)
	if err != nil {
		return 0, err
	}

	_, err = tx.Exec(`
		INSERT INTO users (jid, balance) VALUES (?, 100 + ?)
		ON CONFLICT(jid) DO UPDATE SET balance = balance + ?;
	`, toJID, amount, amount)
	if err != nil {
		return 0, err
	}

	if err = tx.Commit(); err != nil {
		return 0, err
	}

	return fromBal - amount, nil
}

func (d *DB) AddXP(jid string, amount int) (newXP, newLevel int, leveledUp bool, err error) {
	u, err := d.GetUserEconomy(jid)
	if err != nil {
		return 0, 0, false, err
	}

	newXP = u.XP + amount
	calcLevel := int(math.Sqrt(float64(newXP)/50.0)) + 1
	if calcLevel < 1 {
		calcLevel = 1
	}
	if calcLevel > u.Level {
		leveledUp = true
		newLevel = calcLevel
	} else {
		newLevel = u.Level
	}

	_, err = d.sql.Exec(`
		INSERT INTO users (jid, xp, level) VALUES (?, ?, ?)
		ON CONFLICT(jid) DO UPDATE SET xp = excluded.xp, level = excluded.level;
	`, jid, newXP, newLevel)
	return newXP, newLevel, leveledUp, err
}

type UserRank struct {
	JID     string
	Balance int
	XP      int
	Level   int
	Aura    int
}

func (d *DB) GetTopBalance(limit int) ([]UserRank, error) {
	rows, err := d.sql.Query(`
		SELECT jid, (COALESCE(balance, 0) + COALESCE(bank_balance, 0)) AS total_wealth, xp, level, COALESCE(aura, 0)
		FROM users
		ORDER BY total_wealth DESC
		LIMIT ?
	`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var ranks []UserRank
	for rows.Next() {
		var r UserRank
		if err := rows.Scan(&r.JID, &r.Balance, &r.XP, &r.Level, &r.Aura); err == nil {
			ranks = append(ranks, r)
		}
	}
	return ranks, nil
}

func (d *DB) GetTopLevel(limit int) ([]UserRank, error) {
	rows, err := d.sql.Query(`
		SELECT jid, (COALESCE(balance, 0) + COALESCE(bank_balance, 0)), xp, level, COALESCE(aura, 0) FROM users ORDER BY xp DESC LIMIT ?
	`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var ranks []UserRank
	for rows.Next() {
		var r UserRank
		if err := rows.Scan(&r.JID, &r.Balance, &r.XP, &r.Level, &r.Aura); err == nil {
			ranks = append(ranks, r)
		}
	}
	return ranks, nil
}

func (d *DB) GetTopAura(limit int) ([]UserRank, error) {
	rows, err := d.sql.Query(`
		SELECT jid, (COALESCE(balance, 0) + COALESCE(bank_balance, 0)), xp, level, COALESCE(aura, 0) AS aura_pts
		FROM users ORDER BY aura_pts DESC LIMIT ?
	`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var ranks []UserRank
	for rows.Next() {
		var r UserRank
		if err := rows.Scan(&r.JID, &r.Balance, &r.XP, &r.Level, &r.Aura); err == nil {
			ranks = append(ranks, r)
		}
	}
	return ranks, nil
}

func (d *DB) getTopByJIDs(jids []string, orderCol string, limit int) ([]UserRank, error) {
	if len(jids) == 0 {
		return nil, nil
	}
	placeholders := make([]string, len(jids))
	args := make([]any, 0, len(jids)+1)
	for i, j := range jids {
		placeholders[i] = "?"
		args = append(args, j)
	}
	args = append(args, limit)

	query := fmt.Sprintf(
		`SELECT jid, (COALESCE(balance, 0) + COALESCE(bank_balance, 0)) AS total_wealth, xp, level, COALESCE(aura, 0) AS aura_pts FROM users WHERE jid IN (%s) ORDER BY %s DESC LIMIT ?`,
		strings.Join(placeholders, ","),
		orderCol,
	)
	rows, err := d.sql.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var ranks []UserRank
	for rows.Next() {
		var r UserRank
		if err := rows.Scan(&r.JID, &r.Balance, &r.XP, &r.Level, &r.Aura); err == nil {
			ranks = append(ranks, r)
		}
	}
	return ranks, nil
}

func (d *DB) GetTopBalanceByJIDs(jids []string, limit int) ([]UserRank, error) {
	return d.getTopByJIDs(jids, "total_wealth", limit)
}

func (d *DB) GetTopLevelByJIDs(jids []string, limit int) ([]UserRank, error) {
	return d.getTopByJIDs(jids, "xp", limit)
}

func (d *DB) GetTopAuraByJIDs(jids []string, limit int) ([]UserRank, error) {
	return d.getTopByJIDs(jids, "aura_pts", limit)
}

func (d *DB) getTopByGroupPrefix(groupJID, orderCol string, limit int) ([]UserRank, error) {
	if groupJID == "" {
		return nil, nil
	}
	prefix := groupJID + "|%"
	query := fmt.Sprintf(
		`SELECT jid, (COALESCE(balance, 0) + COALESCE(bank_balance, 0)) AS total_wealth, xp, level, COALESCE(aura, 0) AS aura_pts FROM users WHERE jid LIKE ? ORDER BY %s DESC LIMIT ?`,
		orderCol,
	)
	rows, err := d.sql.Query(query, prefix, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var ranks []UserRank
	for rows.Next() {
		var r UserRank
		if err := rows.Scan(&r.JID, &r.Balance, &r.XP, &r.Level, &r.Aura); err == nil {
			ranks = append(ranks, r)
		}
	}
	return ranks, nil
}

func (d *DB) GetTopBalanceByGroup(groupJID string, limit int) ([]UserRank, error) {
	return d.getTopByGroupPrefix(groupJID, "total_wealth", limit)
}

func (d *DB) GetTopLevelByGroup(groupJID string, limit int) ([]UserRank, error) {
	return d.getTopByGroupPrefix(groupJID, "xp", limit)
}

func (d *DB) GetTopAuraByGroup(groupJID string, limit int) ([]UserRank, error) {
	return d.getTopByGroupPrefix(groupJID, "aura_pts", limit)
}

// Group Prefix helpers
func (d *DB) GetGroupPrefix(groupJID string) string {
	if val, ok := d.groupPrefixCache.Load(groupJID); ok {
		return val.(string)
	}
	var p sql.NullString
	err := d.sql.QueryRow(`SELECT prefix FROM groups WHERE jid = ?`, groupJID).Scan(&p)
	if err != nil || !p.Valid {
		d.groupPrefixCache.Store(groupJID, "")
		return ""
	}
	res := strings.TrimSpace(p.String)
	d.groupPrefixCache.Store(groupJID, res)
	return res
}

func (d *DB) SetGroupPrefix(groupJID string, prefix string) error {
	prefix = strings.TrimSpace(prefix)
	_, err := d.sql.Exec(`
		INSERT INTO groups (jid, prefix) VALUES (?, ?)
		ON CONFLICT(jid) DO UPDATE SET prefix = excluded.prefix;
	`, groupJID, prefix)
	if err != nil {
		return err
	}
	d.groupPrefixCache.Store(groupJID, prefix)
	return nil
}


// StealBankBalance transfers stolen funds from victim bank_balance into thief wallet balance
func (d *DB) StealBankBalance(fromJID, toJID string, amount int) (int, error) {
	if amount <= 0 {
		return 0, nil
	}
	tx, err := d.sql.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	var fromBank int
	err = tx.QueryRow(`SELECT COALESCE(bank_balance, 0) FROM users WHERE jid = ?`, fromJID).Scan(&fromBank)
	if err != nil || fromBank <= 0 {
		return 0, fmt.Errorf("vítima não possui saldo no banco")
	}

	actualStolen := amount
	if actualStolen > fromBank {
		actualStolen = fromBank
	}

	_, err = tx.Exec(`UPDATE users SET bank_balance = bank_balance - ? WHERE jid = ?`, actualStolen, fromJID)
	if err != nil {
		return 0, err
	}

	_, err = tx.Exec(`
		INSERT INTO users (jid, balance, xp, level, last_daily, last_mine) VALUES (?, 100 + ?, 0, 1, '', 0)
		ON CONFLICT(jid) DO UPDATE SET balance = balance + ?;
	`, toJID, actualStolen, actualStolen)
	if err != nil {
		return 0, err
	}

	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return actualStolen, nil
}

// GetWordDeck loads a persisted shuffled word deck for a given key (e.g. groupJID|anagrama)
func (d *DB) GetWordDeck(deckKey string) (orderJSON string, idx int, total int, found bool) {
	if d == nil || d.sql == nil {
		return "", 0, 0, false
	}
	err := d.sql.QueryRow(`SELECT order_json, deck_index, total_words FROM word_game_decks WHERE deck_key = ?`, deckKey).Scan(&orderJSON, &idx, &total)
	if err != nil {
		return "", 0, 0, false
	}
	return orderJSON, idx, total, true
}

// SaveWordDeck persists a shuffled word deck state so words never repeat across restarts
func (d *DB) SaveWordDeck(deckKey, orderJSON string, idx, total int) error {
	if d == nil || d.sql == nil {
		return nil
	}
	_, err := d.sql.Exec(`
		INSERT INTO word_game_decks (deck_key, order_json, deck_index, total_words)
		VALUES (?, ?, ?, ?)
		ON CONFLICT(deck_key) DO UPDATE SET
			order_json = excluded.order_json,
			deck_index = excluded.deck_index,
			total_words = excluded.total_words;
	`, deckKey, orderJSON, idx, total)
	return err
}

// BountyEntry represents an active wanted bounty in a group
type BountyEntry struct {
	GroupJID  string
	TargetJID string
	Amount    int
	PostedBy  string
}

// AddBounty stacks a bounty on targetJID within groupJID and returns the new total bounty
func (d *DB) AddBounty(groupJID, targetJID, postedBy string, amount int) (int, error) {
	if amount <= 0 {
		return 0, fmt.Errorf("valor inválido")
	}
	_, err := d.sql.Exec(`
		INSERT INTO group_bounties (group_jid, target_jid, amount, posted_by, updated_at)
		VALUES (?, ?, ?, ?, CURRENT_TIMESTAMP)
		ON CONFLICT(group_jid, target_jid) DO UPDATE SET
			amount = amount + excluded.amount,
			posted_by = excluded.posted_by,
			updated_at = CURRENT_TIMESTAMP;
	`, groupJID, targetJID, amount, postedBy)
	if err != nil {
		return 0, err
	}
	var total int
	_ = d.sql.QueryRow(`SELECT amount FROM group_bounties WHERE group_jid = ? AND target_jid = ?`, groupJID, targetJID).Scan(&total)
	return total, nil
}

// GetBounties returns active wanted targets in a group sorted by highest reward
func (d *DB) GetBounties(groupJID string) ([]BountyEntry, error) {
	rows, err := d.sql.Query(`
		SELECT group_jid, target_jid, amount, posted_by
		FROM group_bounties
		WHERE group_jid = ? AND amount > 0
		ORDER BY amount DESC
		LIMIT 15
	`, groupJID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []BountyEntry
	for rows.Next() {
		var b BountyEntry
		if err := rows.Scan(&b.GroupJID, &b.TargetJID, &b.Amount, &b.PostedBy); err == nil {
			list = append(list, b)
		}
	}
	return list, nil
}

// ClaimBounty atomically removes and returns the bounty amount for targetJID in groupJID (0 if none)
func (d *DB) ClaimBounty(groupJID, targetJID string) (int, error) {
	tx, err := d.sql.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	var amount int
	err = tx.QueryRow(`SELECT amount FROM group_bounties WHERE group_jid = ? AND target_jid = ?`, groupJID, targetJID).Scan(&amount)
	if err == sql.ErrNoRows || amount <= 0 {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	if _, err := tx.Exec(`DELETE FROM group_bounties WHERE group_jid = ? AND target_jid = ?`, groupJID, targetJID); err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return amount, nil
}

// HallOfFameEntry represents a monthly season podium record
type HallOfFameEntry struct {
	GroupJID    string
	SeasonLabel string
	RankPos     int
	UserJID     string
	Wealth      int
	Level       int
	Aura        int
}

func (d *DB) GetLastSeason(groupJID string) string {
	var s string
	_ = d.sql.QueryRow(`SELECT last_season FROM season_meta WHERE group_jid = ?`, groupJID).Scan(&s)
	return s
}

func (d *DB) GetAllActiveRPGGroupJIDs() ([]string, error) {
	rows, err := d.sql.Query(`
		SELECT DISTINCT substr(jid, 1, instr(jid, '|') - 1) AS grp
		FROM users
		WHERE instr(jid, '|') > 1
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var groups []string
	for rows.Next() {
		var g string
		if err := rows.Scan(&g); err == nil && g != "" {
			groups = append(groups, g)
		}
	}
	return groups, nil
}

// CloseSeasonForGroup snapshots the Top 3 richest players into season_hall_of_fame
// and performs a soft reset (balance=100, bank_balance=0, aura=0), preserving levels,
// pickaxes, classes, titles, marriages, and permanent Hall of Fame medals.
func (d *DB) CloseSeasonForGroup(groupJID, seasonLabel string) ([]HallOfFameEntry, error) {
	top, err := d.GetTopBalanceByGroup(groupJID, 3)
	if err != nil {
		return nil, err
	}
	tx, err := d.sql.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	var podium []HallOfFameEntry
	for idx, u := range top {
		wealth := u.Balance
		entry := HallOfFameEntry{
			GroupJID:    groupJID,
			SeasonLabel: seasonLabel,
			RankPos:     idx + 1,
			UserJID:     u.JID,
			Wealth:      wealth,
			Level:       u.Level,
			Aura:        u.Aura,
		}
		if _, err := tx.Exec(`
			INSERT INTO season_hall_of_fame (group_jid, season_label, rank_pos, user_jid, wealth, level, aura)
			VALUES (?, ?, ?, ?, ?, ?, ?)
		`, entry.GroupJID, entry.SeasonLabel, entry.RankPos, entry.UserJID, entry.Wealth, entry.Level, entry.Aura); err != nil {
			return nil, err
		}
		podium = append(podium, entry)
	}

	// Soft reset coins + aura + bounties for this group (keep level, xp, pickaxe, class, titles, marriages)
	if _, err := tx.Exec(`UPDATE users SET balance = 100, bank_balance = 0, aura = 0 WHERE jid LIKE ?`, groupJID+"|%"); err != nil {
		return nil, err
	}
	_, _ = tx.Exec(`DELETE FROM group_bounties WHERE group_jid = ?`, groupJID)
	if _, err := tx.Exec(`
		INSERT INTO season_meta (group_jid, last_season) VALUES (?, ?)
		ON CONFLICT(group_jid) DO UPDATE SET last_season = excluded.last_season
	`, groupJID, seasonLabel); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return podium, nil
}

func (d *DB) GetHallOfFame(groupJID string, limit int) ([]HallOfFameEntry, error) {
	if limit <= 0 {
		limit = 18
	}
	rows, err := d.sql.Query(`
		SELECT group_jid, season_label, rank_pos, user_jid, wealth, level, aura
		FROM season_hall_of_fame
		WHERE group_jid = ?
		ORDER BY id DESC
		LIMIT ?
	`, groupJID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []HallOfFameEntry
	for rows.Next() {
		var e HallOfFameEntry
		if err := rows.Scan(&e.GroupJID, &e.SeasonLabel, &e.RankPos, &e.UserJID, &e.Wealth, &e.Level, &e.Aura); err == nil {
			list = append(list, e)
		}
	}
	return list, nil
}

func (d *DB) GetUserMedals(groupJID, userEcoKey string) (gold, silver, bronze int) {
	if d == nil || d.sql == nil {
		return 0, 0, 0
	}
	rows, err := d.sql.Query(`SELECT rank_pos FROM season_hall_of_fame WHERE group_jid = ? AND user_jid = ?`, groupJID, userEcoKey)
	if err != nil {
		return 0, 0, 0
	}
	defer rows.Close()
	for rows.Next() {
		var pos int
		if err := rows.Scan(&pos); err == nil {
			switch pos {
			case 1:
				gold++
			case 2:
				silver++
			case 3:
				bronze++
			}
		}
	}
	return gold, silver, bronze
}

// GetChangelog returns the stored changelog text and its last updated timestamp
func (d *DB) GetChangelog() (string, string) {
	if d == nil || d.sql == nil {
		return "", ""
	}
	var content, updatedAt string
	err := d.sql.QueryRow(`SELECT content, COALESCE(updated_at, '') FROM bot_changelog WHERE id = 1`).Scan(&content, &updatedAt)
	if err != nil {
		return "", ""
	}
	return content, updatedAt
}

// SetChangelog updates the bot's editable patch notes text
func (d *DB) SetChangelog(content string) error {
	if d == nil || d.sql == nil {
		return nil
	}
	_, err := d.sql.Exec(`
		INSERT INTO bot_changelog (id, content, updated_at)
		VALUES (1, ?, CURRENT_TIMESTAMP)
		ON CONFLICT(id) DO UPDATE SET content = excluded.content, updated_at = CURRENT_TIMESTAMP
	`, content)
	return err
}

// DepositorHit records how much was drained from a top bank depositor during a bank heist
type DepositorHit struct {
	UserEcoKey string
	Drained    int
	Remaining  int
}

// GetBankVault returns the current Central Bank vault balance for a group (starts at 1000)
func (d *DB) GetBankVault(groupJID string) int {
	if d == nil || d.sql == nil || groupJID == "" {
		return 1000
	}
	var bal int
	err := d.sql.QueryRow(`SELECT balance FROM group_bank_vault WHERE group_jid = ?`, groupJID).Scan(&bal)
	if err == sql.ErrNoRows {
		_, _ = d.sql.Exec(`INSERT OR IGNORE INTO group_bank_vault (group_jid, balance, last_tax_date) VALUES (?, 1000, '')`, groupJID)
		return 1000
	}
	if err != nil {
		return 1000
	}
	return bal
}

// AddToBankVault adds (or subtracts) coins from a group's Central Bank vault, floored at 0
func (d *DB) AddToBankVault(groupJID string, delta int) (int, error) {
	if d == nil || d.sql == nil || groupJID == "" {
		return 1000, nil
	}
	_ = d.GetBankVault(groupJID)
	_, err := d.sql.Exec(`
		UPDATE group_bank_vault
		SET balance = MAX(0, balance + ?)
		WHERE group_jid = ?
	`, delta, groupJID)
	if err != nil {
		return 0, err
	}
	return d.GetBankVault(groupJID), nil
}

// CollectDailyBankTaxForGroup collects a 2% daily wealth maintenance tax from bank accounts >= 1000
// in the given group (once per calendar day) and deposits the collected tax into group_bank_vault.
func (d *DB) CollectDailyBankTaxForGroup(groupJID, today string) (int, int, error) {
	if d == nil || d.sql == nil || groupJID == "" {
		return 0, 0, nil
	}
	_ = d.GetBankVault(groupJID)
	tx, err := d.sql.Begin()
	if err != nil {
		return 0, 0, err
	}
	defer tx.Rollback()

	var lastDate string
	_ = tx.QueryRow(`SELECT COALESCE(last_tax_date, '') FROM group_bank_vault WHERE group_jid = ?`, groupJID).Scan(&lastDate)
	if lastDate == today {
		return 0, 0, nil
	}

	rows, err := tx.Query(`SELECT jid, COALESCE(bank_balance, 0) FROM users WHERE jid LIKE ? AND COALESCE(bank_balance, 0) >= 1000`, groupJID+"|%")
	if err != nil {
		return 0, 0, err
	}
	type acct struct {
		jid string
		bal int
	}
	var accts []acct
	for rows.Next() {
		var a acct
		if err := rows.Scan(&a.jid, &a.bal); err == nil {
			accts = append(accts, a)
		}
	}
	rows.Close()

	totalTax := 0
	for _, a := range accts {
		tax := int(math.Round(float64(a.bal) * 0.02))
		if tax < 20 {
			tax = 20
		}
		if tax > a.bal {
			tax = a.bal
		}
		if _, err := tx.Exec(`UPDATE users SET bank_balance = bank_balance - ? WHERE jid = ?`, tax, a.jid); err != nil {
			return 0, 0, err
		}
		totalTax += tax
	}

	if _, err := tx.Exec(`UPDATE group_bank_vault SET balance = balance + ?, last_tax_date = ? WHERE group_jid = ?`, totalTax, today, groupJID); err != nil {
		return 0, 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, 0, err
	}
	return totalTax, len(accts), nil
}

// GetTopBankDepositors returns the richest bank accounts (>= minBank) in a group
func (d *DB) GetTopBankDepositors(groupJID string, minBank int, limit int, excludeJIDs ...string) ([]UserData, error) {
	if d == nil || d.sql == nil || groupJID == "" {
		return nil, nil
	}
	excl := make(map[string]bool, len(excludeJIDs))
	for _, e := range excludeJIDs {
		excl[e] = true
	}
	rows, err := d.sql.Query(`
		SELECT jid, balance, COALESCE(bank_balance, 0), level
		FROM users
		WHERE jid LIKE ? AND COALESCE(bank_balance, 0) >= ?
		ORDER BY bank_balance DESC
		LIMIT ?
	`, groupJID+"|%", minBank, limit+len(excludeJIDs)+2)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []UserData
	for rows.Next() {
		var u UserData
		if err := rows.Scan(&u.JID, &u.Balance, &u.BankBalance, &u.Level); err == nil {
			if excl[u.JID] {
				continue
			}
			list = append(list, u)
			if len(list) >= limit {
				break
			}
		}
	}
	return list, nil
}

// DrainTopDepositors atomically drains pct (capped at perVictimCap) from up to maxVictims top bank accounts (>= minBank)
func (d *DB) DrainTopDepositors(groupJID string, pct float64, perVictimCap int, minBank int, maxVictims int, excludeJIDs ...string) (int, []DepositorHit, error) {
	targets, err := d.GetTopBankDepositors(groupJID, minBank, maxVictims, excludeJIDs...)
	if err != nil || len(targets) == 0 {
		return 0, nil, err
	}
	tx, err := d.sql.Begin()
	if err != nil {
		return 0, nil, err
	}
	defer tx.Rollback()

	total := 0
	var hits []DepositorHit
	for _, t := range targets {
		var currBank int
		if err := tx.QueryRow(`SELECT COALESCE(bank_balance, 0) FROM users WHERE jid = ?`, t.JID).Scan(&currBank); err != nil || currBank < minBank {
			continue
		}
		amt := int(math.Round(float64(currBank) * pct))
		if amt < 50 {
			amt = 50
		}
		if perVictimCap > 0 && amt > perVictimCap {
			amt = perVictimCap
		}
		if amt > currBank {
			amt = currBank
		}
		if amt <= 0 {
			continue
		}
		if _, err := tx.Exec(`UPDATE users SET bank_balance = bank_balance - ? WHERE jid = ?`, amt, t.JID); err != nil {
			return 0, nil, err
		}
		total += amt
		hits = append(hits, DepositorHit{
			UserEcoKey: t.JID,
			Drained:    amt,
			Remaining:  currBank - amt,
		})
	}
	if err := tx.Commit(); err != nil {
		return 0, nil, err
	}
	return total, hits, nil
}
