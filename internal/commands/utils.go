package commands

import (
	"fmt"
	"runtime"
	"sort"
	"strings"
	"time"
)

func RegisterUtilCommands(r *Registry) {
	r.Register(&Command{
		Name:        "ping",
		Aliases:     []string{"p"},
		Description: "Verifica a latência e status do bot",
		Category:    "Utilidades",
		Handler: func(ctx *Context) error {
			start := time.Now()
			latency := time.Since(ctx.StartTime).Milliseconds()
			if latency < 0 {
				latency = time.Since(start).Milliseconds()
			}
			_ = ctx.React("⚡")
			return ctx.ReplyQuoted(fmt.Sprintf("🏓 *Pong!*\n⏱ Latência: `%dms`\n🤖 %s online", latency, ctx.Config.BotName))
		},
	})

	r.Register(&Command{
		Name:        "uptime",
		Aliases:     []string{"status", "info"},
		Description: "Mostra estatísticas de uso de memória e tempo de atividade",
		Category:    "Utilidades",
		Handler: func(ctx *Context) error {
			var m runtime.MemStats
			runtime.ReadMemStats(&m)
			uptimeRef := ctx.BotStartTime
			if uptimeRef.IsZero() {
				uptimeRef = ctx.StartTime
			}
			uptime := time.Since(uptimeRef).Round(time.Second)

			allocMB := float64(m.Alloc) / 1024 / 1024
			sysMB := float64(m.Sys) / 1024 / 1024
			numGoroutines := runtime.NumGoroutine()

			msg := fmt.Sprintf(
				"📊 *Status do %s*\n\n"+
					"⏱ *Tempo Ativo:* `%s`\n"+
					"💾 *RAM Alocada:* `%.2f MB` (Sys: `%.2f MB`)\n"+
					"🧵 *Goroutines:* `%d`\n"+
					"⚡ *Engine:* Whatsmeow (Go pure binary)",
				ctx.Config.BotName, uptime.String(), allocMB, sysMB, numGoroutines,
			)
			return ctx.ReplyQuoted(msg)
		},
	})

	r.Register(&Command{
		Name:        "help",
		Aliases:     []string{"menu", "ajuda", "comandos"},
		Description: "Abre o menu organizado de comandos",
		Category:    "Utilidades",
		Handler: func(ctx *Context) error {
			pfx := ctx.GetPrefix()

			type menuGroup struct {
				Key      string
				Icon     string
				Title    string
				Keywords []string
			}
			orderedGroups := []menuGroup{
				{Key: "rpg", Icon: "💰", Title: "Economia & RPG", Keywords: []string{"rpg", "economia", "banco", "aura"}},
				{Key: "jogos", Icon: "🎲", Title: "Jogos & Crimes", Keywords: []string{"jogos", "games", "crimes", "cassino"}},
				{Key: "admin", Icon: "🛡️", Title: "Administração", Keywords: []string{"admin", "administracao", "administração", "grupo"}},
				{Key: "midia", Icon: "🎬", Title: "Mídia & Downloads", Keywords: []string{"midia", "mídia", "download", "downloads", "video", "musica"}},
				{Key: "stickers", Icon: "🎨", Title: "Figurinhas & Memes", Keywords: []string{"figurinhas", "stickers", "sticker", "memes", "imagem"}},
				{Key: "social", Icon: "💘", Title: "Social & IA", Keywords: []string{"social", "ia", "ai", "chat", "casamento"}},
				{Key: "utils", Icon: "🛠️", Title: "Utilidades", Keywords: []string{"util", "utilidades", "utilitarios", "outros"}},
			}

			normalizeCat := func(raw string) string {
				low := strings.ToLower(strings.TrimSpace(raw))
				switch {
				case strings.Contains(low, "economia"):
					return "rpg"
				case strings.Contains(low, "jogo"):
					return "jogos"
				case strings.Contains(low, "admin"):
					return "admin"
				case strings.Contains(low, "mídia") || strings.Contains(low, "midia"):
					return "midia"
				case strings.Contains(low, "sticker") || strings.Contains(low, "figurinha") || strings.Contains(low, "meme"):
					return "stickers"
				case strings.Contains(low, "social") || strings.Contains(low, "ia"):
					return "social"
				default:
					return "utils"
				}
			}

			grouped := make(map[string][]*Command)
			totalPublic := 0
			for _, cmd := range ctx.Registry.All() {
				if cmd.RequireOwner || strings.ToLower(cmd.Category) == "owner" {
					continue
				}
				k := normalizeCat(cmd.Category)
				grouped[k] = append(grouped[k], cmd)
				totalPublic++
			}
			for k := range grouped {
				sort.Slice(grouped[k], func(i, j int) bool {
					return grouped[k][i].Name < grouped[k][j].Name
				})
			}

			// Submenu por número (1..7) ou palavra-chave
			if len(ctx.Args) > 0 {
				query := strings.ToLower(strings.TrimSpace(ctx.Args[0]))
				var selected *menuGroup

				var idx int
				if n, err := fmt.Sscanf(query, "%d", &idx); err == nil && n == 1 {
					if idx >= 1 && idx <= len(orderedGroups) {
						selected = &orderedGroups[idx-1]
					}
				}
				if selected == nil {
					for i := range orderedGroups {
						g := &orderedGroups[i]
						if strings.Contains(strings.ToLower(g.Title), query) {
							selected = g
							break
						}
						for _, kw := range g.Keywords {
							if kw == query || strings.Contains(kw, query) {
								selected = g
								break
							}
						}
						if selected != nil {
							break
						}
					}
				}

				if selected != nil {
					cmds := grouped[selected.Key]
					_ = ctx.React(selected.Icon)
					var sb strings.Builder
					sb.WriteString(fmt.Sprintf("%s *%s* (%d)\n", selected.Icon, strings.ToUpper(selected.Title), len(cmds)))
					sb.WriteString("──────────────────\n")
					for _, cmd := range cmds {
						sb.WriteString(fmt.Sprintf("• `%s%s` — %s\n", pfx, cmd.Name, cmd.Description))
					}
					sb.WriteString("──────────────────\n")
					sb.WriteString(fmt.Sprintf("🔙 Voltar: `%smenu`", pfx))
					return ctx.ReplyQuoted(sb.String())
				}
			}

			// Menu Principal compacto (cabe 100% sem quebrar no Android e PC)
			_ = ctx.React("🍹")
			numEmojis := []string{"1️⃣", "2️⃣", "3️⃣", "4️⃣", "5️⃣", "6️⃣", "7️⃣"}
			var sb strings.Builder
			sb.WriteString(fmt.Sprintf("🍹 *%s*\n", strings.ToUpper(ctx.Config.BotName)))
			sb.WriteString(fmt.Sprintf("Prefixo: `%s` • *%d* comandos\n", pfx, totalPublic))
			sb.WriteString("──────────────────\n")
			for i, g := range orderedGroups {
				n := len(grouped[g.Key])
				if n == 0 {
					continue
				}
				sb.WriteString(fmt.Sprintf("%s %s *%s* (%d)\n", numEmojis[i], g.Icon, g.Title, n))
			}
			sb.WriteString("──────────────────\n")
			sb.WriteString(fmt.Sprintf("👉 Abrir: `%smenu 1` até `7`\n", pfx))
			sb.WriteString(fmt.Sprintf("👉 Ou por tema: `%smenu rpg`\n", pfx))
			sb.WriteString(fmt.Sprintf("📋 Novidades: `%smudancas`", pfx))
			return ctx.ReplyQuoted(sb.String())
		},
	})
}
