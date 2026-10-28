package config

import (
	"os"
	"strings"
)

type Config struct {
	BotName      string
	Prefix       string
	DBPath       string
	OwnerNumbers []string
	PairPhone    string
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
	if ownerRaw != "" {
		for _, o := range strings.Split(ownerRaw, ",") {
			o = strings.TrimSpace(o)
			if o != "" {
				owners = append(owners, o)
			}
		}
	}

	return &Config{
		BotName:      botName,
		Prefix:       prefix,
		DBPath:       dbPath,
		OwnerNumbers: owners,
		PairPhone:    pairPhone,
	}
}
