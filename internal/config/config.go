package config

import (
	"bufio"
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

// loadDotEnv reads KEY=VALUE pairs from a .env file into process environment
// without overwriting variables that are already set in the environment.
func loadDotEnv(path string) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()

	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		line = strings.TrimPrefix(line, "export ")
		eq := strings.IndexByte(line, '=')
		if eq <= 0 {
			continue
		}
		key := strings.TrimSpace(line[:eq])
		val := strings.TrimSpace(line[eq+1:])
		if len(val) >= 2 && ((val[0] == '"' && val[len(val)-1] == '"') || (val[0] == '\'' && val[len(val)-1] == '\'')) {
			val = val[1 : len(val)-1]
		}
		if key != "" && os.Getenv(key) == "" {
			_ = os.Setenv(key, val)
		}
	}
}

func Load() *Config {
	loadDotEnv(".env")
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
