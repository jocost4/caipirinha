package commands

import (
	"fmt"
	"io"
	"math/rand"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"
)

var SocialActionMedia = map[string][]string{
	"beijar": {
		"https://media.tenor.com/4KLQYilRM0IAAAAC/anime-val-ally.gif",
	},
	"abracar": {
		"https://media.tenor.com/gi328aQrRowAAAAC/ally-val-hug.gif",
	},
	"tapa": {
		"https://media.tenor.com/ou5y-c8sONMAAAAC/wilhelm-van-astrea-slap-wilhelm-van-astrea-slapped.gif",
	},
	"bater": {
		"https://media.tenor.com/H89MlB-aeAgAAAAC/rezero-re-zero.gif",
	},
	"matar": {
		"https://media.tenor.com/E1APv4x0tS0AAAAC/ram-rezero-ram-re-zero.gif",
	},
	"chutar": {
		"https://media.tenor.com/SUYW8ATvIRwAAAAC/rezero-ram.gif",
	},
	"cafune": {
		"https://media.tenor.com/INYaHqLnN8UAAAAC/pet-head-cute.gif",
	},
	"dancar": {
		"https://media.tenor.com/n3tjSbZQKl0AAAAC/rezero-re.gif",
	},
}

var (
	actionMediaCacheMu sync.RWMutex
	actionMediaCache   = make(map[string][]byte)
)

// getActionMedia loads the media with local file priority, falling back to remote URL
func getActionMedia(actionKey string) ([]byte, error) {
	actionMediaCacheMu.RLock()
	if b, ok := actionMediaCache[actionKey]; ok && len(b) > 0 {
		actionMediaCacheMu.RUnlock()
		return b, nil
	}
	actionMediaCacheMu.RUnlock()

	// 1. Try local file path first (zero network latency, 100% offline reliable)
	localPaths := []string{
		filepath.Join("/home/ubuntu/caipirinha/data", "gifs", fmt.Sprintf("%s.mp4", actionKey)),
		filepath.Join("data", "gifs", fmt.Sprintf("%s.mp4", actionKey)),
		filepath.Join("/home/ubuntu/caipirinha/data", "gifs", fmt.Sprintf("%s.gif", actionKey)),
		filepath.Join("data", "gifs", fmt.Sprintf("%s.gif", actionKey)),
	}

	for _, p := range localPaths {
		if data, err := os.ReadFile(p); err == nil && len(data) > 0 {
			actionMediaCacheMu.Lock()
			actionMediaCache[actionKey] = data
			actionMediaCacheMu.Unlock()
			return data, nil
		}
	}

	// 2. Fallback to remote URL if local file is missing
	urls := SocialActionMedia[actionKey]
	if len(urls) == 0 {
		return nil, fmt.Errorf("no media configured for action %s", actionKey)
	}

	pickURL := urls[rand.Intn(len(urls))]
	client := &http.Client{Timeout: 8 * time.Second}
	req, err := http.NewRequest("GET", pickURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64)")

	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("status %d", resp.StatusCode)
	}

	data, err := io.ReadAll(io.LimitReader(resp.Body, 20*1024*1024))
	if err != nil {
		return nil, err
	}

	actionMediaCacheMu.Lock()
	actionMediaCache[actionKey] = data
	actionMediaCacheMu.Unlock()

	return data, nil
}

func handleSocialAction(ctx *Context, actionKey string, emoji string, verbText string) error {
	targets := getTargetJIDs(ctx)
	if len(targets) == 0 {
		return ctx.ReplyQuoted(fmt.Sprintf("%s Mencione ou cite a mensagem de quem você deseja interagir!\nExemplo: `%s%s @usuario`", emoji, ctx.Config.Prefix, actionKey))
	}

	senderPhone := ctx.GetUserPhone(ctx.Sender)
	targetPhone := ctx.GetUserPhone(targets[0])
	caption := fmt.Sprintf("%s %s", emoji, fmt.Sprintf(verbText, senderPhone, targetPhone))

	_ = ctx.React(emoji)

	// Fetch media (local disk first, cache in RAM)
	if data, err := getActionMedia(actionKey); err == nil && len(data) > 0 {
		if err := ctx.SendVideoQuoted(data, "video/mp4", caption, true); err == nil {
			return nil
		}
	}

	return ctx.ReplyQuoted(caption)
}

func RegisterSocialActionCommands(r *Registry) {
	// !beijar
	r.Register(&Command{
		Name:         "beijar",
		Aliases:      []string{"kiss", "beijo"},
		Description:  "Envia um beijo carinhoso com GIF para outro membro do grupo",
		Category:     "Social & Diversão",
		RequireGroup: true,
		Handler: func(ctx *Context) error {
			return handleSocialAction(ctx, "beijar", "💋", "@%s deu um beijo carinhoso em @%s! Que fofos! 💕")
		},
	})

	// !abracar
	r.Register(&Command{
		Name:         "abracar",
		Aliases:      []string{"abraço", "abraco", "hug"},
		Description:  "Envia um abraço quentinho com GIF para outro membro",
		Category:     "Social & Diversão",
		RequireGroup: true,
		Handler: func(ctx *Context) error {
			return handleSocialAction(ctx, "abracar", "🤗", "@%s deu um abraço bem apertado e quentinho em @%s! ✨")
		},
	})

	// !tapa
	r.Register(&Command{
		Name:         "tapa",
		Aliases:      []string{"slap", "bofete", "tapaço"},
		Description:  "Dá um tapa estalado com GIF em outro membro",
		Category:     "Social & Diversão",
		RequireGroup: true,
		Handler: func(ctx *Context) error {
			return handleSocialAction(ctx, "tapa", "👋💥", "*POW!* @%s deu um tapa estalado com luva de pelica em @%s!")
		},
	})

	// !bater
	r.Register(&Command{
		Name:         "bater",
		Aliases:      []string{"soco", "espancar", "bofetada", "porrada"},
		Description:  "Enche outro membro de socos e porrada com GIF",
		Category:     "Social & Diversão",
		RequireGroup: true,
		Handler: func(ctx *Context) error {
			return handleSocialAction(ctx, "bater", "👊💥", "*POW! POW!* @%s desferiu uma sequência de golpes em @%s!")
		},
	})

	// !matar
	r.Register(&Command{
		Name:         "matar",
		Aliases:      []string{"kill", "assassinar", "eliminar", "enforcar"},
		Description:  "Elimina com GIF outro membro do grupo",
		Category:     "Social & Diversão",
		RequireGroup: true,
		Handler: func(ctx *Context) error {
			return handleSocialAction(ctx, "matar", "💀⚰️", "*FATALITY!* @%s eliminou impiedosamente @%s do mapa!")
		},
	})

	// !chutar
	r.Register(&Command{
		Name:         "chutar",
		Aliases:      []string{"kick", "chute", "voadora"},
		Description:  "Dá uma voadora ou chute com GIF em outro membro",
		Category:     "Social & Diversão",
		RequireGroup: true,
		Handler: func(ctx *Context) error {
			return handleSocialAction(ctx, "chutar", "🥋💨", "*VOADORA!* @%s acertou um chute em cheio em @%s!")
		},
	})

	// !cafune
	r.Register(&Command{
		Name:         "cafune",
		Aliases:      []string{"pat", "carinho", "afago", "cafuné"},
		Description:  "Faz um cafuné carinhoso com GIF na cabeça de outro membro",
		Category:     "Social & Diversão",
		RequireGroup: true,
		Handler: func(ctx *Context) error {
			return handleSocialAction(ctx, "cafune", "💆‍♂️🌸", "@%s fez um cafuné bem gostoso na cabeça de @%s! 🥺")
		},
	})

	// !dancar
	r.Register(&Command{
		Name:         "dancar",
		Aliases:      []string{"dance", "danca", "baile", "dançar"},
		Description:  "Chama outro membro para dançar com GIF na pista",
		Category:     "Social & Diversão",
		RequireGroup: true,
		Handler: func(ctx *Context) error {
			return handleSocialAction(ctx, "dancar", "💃🕺", "@%s tirou @%s para dançar no meio do rolê! 🎶🔥")
		},
	})
}
