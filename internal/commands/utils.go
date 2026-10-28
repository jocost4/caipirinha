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
			uptime := time.Since(ctx.StartTime).Round(time.Second)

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
		Description: "Lista todos os comandos disponíveis",
		Category:    "Utilidades",
		Handler: func(ctx *Context) error {
			categories := make(map[string][]*Command)
			for _, cmd := range ctx.Registry.All() {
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

			sb := strings.Builder{}
			sb.WriteString(fmt.Sprintf("🍹 *Menu de Comandos - %s* 🍹\n", ctx.Config.BotName))
			sb.WriteString(fmt.Sprintf("Prefixo: `%s`\n\n", ctx.Config.Prefix))

			for _, cat := range catKeys {
				sb.WriteString(fmt.Sprintf("📁 *%s*\n", cat))
				for _, cmd := range categories[cat] {
					aliases := ""
					if len(cmd.Aliases) > 0 {
						aliases = fmt.Sprintf(" (ou `%s`) ", strings.Join(cmd.Aliases, "`, `"))
					}
					sb.WriteString(fmt.Sprintf("  • `%s%s`%s: %s\n", ctx.Config.Prefix, cmd.Name, aliases, cmd.Description))
				}
				sb.WriteString("\n")
			}

			sb.WriteString("💡 _Dica: Envie uma imagem com a legenda !s para criar figurinhas!_")
			return ctx.ReplyQuoted(sb.String())
		},
	})
}
