package config

import (
	"os"
	"strings"
)

type Config struct {
	BotName          string
	Prefix           string
	DBPath           string
	OwnerNumbers     []string
	OwnerSet         map[string]bool
	PairPhone        string
	DisableReactions bool
}

func Load() *Config {
	prefix := os.Getenv("BOT_PREFIX")
	if prefix == "" {
		prefix = "!"
	}

	botName := os.Getenv("BOT_NAME")
	if botName == "" {
		botName = "Caipirinha Bot"
	}

	dbPath := os.Getenv("BOT_DB_PATH")
	if dbPath == "" {
		dbPath = "caipirinha.db"
	}

	pairPhone := os.Getenv("BOT_PAIR_PHONE")

	ownerRaw := os.Getenv("BOT_OWNERS")
	var owners []string
	ownerSet := make(map[string]bool)
	if ownerRaw != "" {
		for _, o := range strings.Split(ownerRaw, ",") {
			o = strings.TrimSpace(o)
			if o != "" {
				owners = append(owners, o)
				ownerSet[o] = true
				clean := strings.TrimPrefix(o, "+")
				if clean != o {
					owners = append(owners, clean)
					ownerSet[clean] = true
				}
			}
		}
	}

	disableReactions := true
	if val := os.Getenv("BOT_DISABLE_REACTIONS"); strings.EqualFold(val, "false") || val == "0" {
		disableReactions = false
	}

	return &Config{
		BotName:          botName,
		Prefix:           prefix,
		DBPath:           dbPath,
		OwnerNumbers:     owners,
		OwnerSet:         ownerSet,
		PairPhone:        pairPhone,
		DisableReactions: disableReactions,
	}
}
