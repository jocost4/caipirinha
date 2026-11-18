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
		Aliases:     []string{"menu", "ajuda"},
		Description: "Abre o menu interativo de comandos",
		Category:    "Utilidades",
		Handler: func(ctx *Context) error {
			pfx := ctx.GetPrefix()
			categories := make(map[string][]*Command)
			for _, cmd := range ctx.Registry.All() {
				if cmd.RequireOwner || strings.ToLower(cmd.Category) == "owner" {
					continue
				}
				cat := cmd.Category
				if cat == "" {
					cat = "Outros"
				}
				categories[cat] = append(categories[cat], cmd)
			}

			var catKeys []string
			for k := range categories {
				catKeys = append(catKeys, k)
			}
			sort.Strings(catKeys)

			// If a category or number was requested (e.g., !menu jogos, !help 1)
			if len(ctx.Args) > 0 {
				query := strings.ToLower(strings.TrimSpace(ctx.Args[0]))
				var targetCat string

				// Check if query is an index number 1..N
				var idx int
				if n, err := fmt.Sscanf(query, "%d", &idx); err == nil && n == 1 {
					if idx >= 1 && idx <= len(catKeys) {
						targetCat = catKeys[idx-1]
					}
				}

				if targetCat == "" {
					for _, c := range catKeys {
						if strings.Contains(strings.ToLower(c), query) {
							targetCat = c
							break
						}
					}
				}

				if targetCat != "" {
					_ = ctx.React("📂")
					sb := strings.Builder{}
					sb.WriteString(UICardHeader(fmt.Sprintf("📁 *CATEGORIA: %s*", strings.ToUpper(targetCat)), "Comandos disponíveis nesta seção"))
					for _, cmd := range categories[targetCat] {
						aliases := ""
						if len(cmd.Aliases) > 0 {
							aliases = fmt.Sprintf(" `[%s]`", strings.Join(cmd.Aliases, ", "))
						}
						sb.WriteString(fmt.Sprintf("⚡ `%s%s`%s\n└ _%s_\n\n", pfx, cmd.Name, aliases, cmd.Description))
					}
					sb.WriteString(UIDivider())
					sb.WriteString(fmt.Sprintf("🔙 _Voltar ao menu principal: digite `%smenu`_", pfx))
					return ctx.ReplyQuoted(sb.String())
				}
			}

			// Main Hub Menu (clean, compact & mobile-friendly)
			_ = ctx.React("🍹")
			sb := strings.Builder{}
			sb.WriteString(UICardHeader(fmt.Sprintf("🍹 *%s* 🍹", strings.ToUpper(ctx.Config.BotName)), "Menu Interativo - Escolha uma Categoria"))
			sb.WriteString(fmt.Sprintf("📌 Prefixo: `%s` • 📦 Comandos: *%d*\n\n", pfx, len(ctx.Registry.All())))
			sb.WriteString("Escolha uma categoria para explorar:\n\n")

			categoryIcons := map[string]string{
				"Administração":     "🛡️",
				"Economia & RPG":    "💰",
				"Jogos":             "🎲",
				"Jogos & RPG":       "🧩",
				"Mídia":             "🎬",
				"Memes & Imagens":   "🎭",
				"Memes & Filtros":   "🎭",
				"Social & Diversão": "💘",
				"Stickers":          "🎨",
				"Figurinhas & Texto": "🎨",
				"Utilitários":       "🛠️",
				"Utilidades":        "⚙️",
				"Utilidades & Grupo":"📋",
				"IA & Conversação":  "🤖",
			}

			for i, cat := range catKeys {
				icon := categoryIcons[cat]
				if icon == "" {
					icon = "📁"
				}
				cmdCount := len(categories[cat])
				sb.WriteString(fmt.Sprintf("%s *%d. %s* (%d)\n└ Digite: `%smenu %d` ou `%smenu %s`\n\n",
					icon, i+1, cat, cmdCount, pfx, i+1, pfx, strings.ToLower(strings.Fields(cat)[0])))
			}

			sb.WriteString(UIDivider())
			sb.WriteString(fmt.Sprintf("💡 _Dica: Envie uma imagem com a legenda `%ss` para figurinha instantânea!_", pfx))
			return ctx.ReplyQuoted(sb.String())
		},
	})
}
