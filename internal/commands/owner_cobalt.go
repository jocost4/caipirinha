package commands

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"caipirinha/internal/cobalt"
)

func RegisterOwnerCobaltCommands(r *Registry) {
	r.Register(&Command{
		Name:         "painel",
		Aliases:      []string{"dono", "owner"},
		Description:  "Menu exclusivo de administração e infraestrutura do bot",
		Category:     "owner",
		RequireOwner: true,
		Handler: func(ctx *Context) error {
			p := ctx.Config.Prefix
			msg := fmt.Sprintf(
				"╭━━━〔 🛠️ *PAINEL DO DONO* 〕━━━╮\n" +
					"┃ Olá, Chefe! Comandos restritos de gestão:\n" +
					"┃\n" +
					"┃ 📥 *GESTÃO DO POOL COBALT:*\n" +
					"┃ • `%scobalt status` : Lista as instâncias e saúde\n" +
					"┃ • `%scobalt test`   : Testa ping de todas agora\n" +
					"┃ • `%scobalt reset`  : Reseta quarentena e falhas\n" +
					"┃ • `%scobalt add <url>` : Cadastra nova instância\n" +
					"┃ • `%scobalt del <id>`  : Remove uma instância\n" +
					"┃\n" +
					"┃ ⚙️ *SISTEMA:*\n" +
					"┃ • `%sstats` : Consumo de RAM e uptime\n" +
					"╰━━━━━━━━━━━━━━━━━━━━━━━━━━━━━╯",
				p, p, p, p, p, p,
			)
			return ctx.ReplyQuoted(msg)
		},
	})

	r.Register(&Command{
		Name:         "cobalt",
		Description:  "Gerencia o pool dinâmico de instâncias Cobalt",
		Category:     "owner",
		RequireOwner: true,
		Handler: func(ctx *Context) error {
			if len(ctx.Args) == 0 {
				return ctx.ReplyQuoted(fmt.Sprintf("ℹ️ Use: `%scobalt status`, `%scobalt test`, `%scobalt add <url>` `%scobalt reset` ou `%scobalt del <id>`", ctx.Config.Prefix, ctx.Config.Prefix, ctx.Config.Prefix, ctx.Config.Prefix, ctx.Config.Prefix))
			}

			sub := strings.ToLower(ctx.Args[0])

		switch sub {
		case "status", "list":
			instances, err := ctx.Storage.ListCobaltInstances()
			if err != nil {
				return ctx.ReplyQuoted(fmt.Sprintf("❌ Erro ao consultar banco: %v", err))
			}
			if len(instances) == 0 {
				return ctx.ReplyQuoted("⚠️ Nenhuma instância cadastrada no pool.")
			}

			var sb strings.Builder
			sb.WriteString("📊 *POOL DE INSTÂNCIAS COBALT:*\n\n")
			now := time.Now()
			for _, inst := range instances {
				statusEmoji := "🟢"
				if inst.QuarantineUntil != nil && inst.QuarantineUntil.After(now) {
					remain := time.Until(*inst.QuarantineUntil).Round(time.Minute)
					statusEmoji = fmt.Sprintf("🟡 (Quarentena por %v)", remain)
				} else if !inst.IsActive || inst.ConsecutiveFails >= 3 {
					statusEmoji = "🔴 (Inativa/Falhando)"
				}

				sb.WriteString(fmt.Sprintf(
					"*[%d]* `%s`\n└ Status: %s | Latência: *%dms*\n└ Sucessos: *%d* | Falhas seguidas: *%d*\n\n",
					inst.ID, inst.URL, statusEmoji, inst.LatencyMs, inst.SuccessCount, inst.ConsecutiveFails,
				))
			}
			return ctx.ReplyQuoted(sb.String())

		case "add":
			if len(ctx.Args) < 2 {
				return ctx.ReplyQuoted(fmt.Sprintf("⚠️ Informe a URL da instância: `%scobalt add https://exemplo.com`", ctx.Config.Prefix))
			}
			newURL := strings.TrimSpace(ctx.Args[1])
			if !strings.HasPrefix(newURL, "http://") && !strings.HasPrefix(newURL, "https://") {
				return ctx.ReplyQuoted("⚠️ A URL deve começar com http:// ou https://")
			}

			if err := ctx.Storage.AddCobaltInstance(newURL); err != nil {
				return ctx.ReplyQuoted(fmt.Sprintf("❌ Erro ao adicionar instância: %v", err))
			}
			return ctx.ReplyQuoted(fmt.Sprintf("✅ Instância `%s` cadastrada e ativada no pool!", newURL))

		case "del", "remove", "rm":
			if len(ctx.Args) < 2 {
				return ctx.ReplyQuoted(fmt.Sprintf("⚠️ Informe o ID ou URL: `%scobalt del <id>`", ctx.Config.Prefix))
			}
			target := strings.TrimSpace(ctx.Args[1])
			if err := ctx.Storage.DeleteCobaltInstance(target); err != nil {
				return ctx.ReplyQuoted(fmt.Sprintf("❌ Erro ao remover instância: %v", err))
			}
			return ctx.ReplyQuoted(fmt.Sprintf("🗑️ Instância `%s` removida do pool!", target))

		case "test", "ping":
			instances, err := ctx.Storage.ListCobaltInstances()
			if err != nil {
				return ctx.ReplyQuoted(fmt.Sprintf("❌ Erro ao listar instâncias: %v", err))
			}
			if len(instances) == 0 {
				return ctx.ReplyQuoted("⚠️ Nenhuma instância para testar.")
			}

			_ = ctx.React("⏳")
			client := cobalt.NewClient(ctx.Storage)
			var wg sync.WaitGroup
			results := make([]string, len(instances))

			for i, inst := range instances {
				wg.Add(1)
				go func(idx int, u string) {
					defer wg.Done()
					pCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
					defer cancel()

					latency, pingErr := client.PingInstance(pCtx, u)
					if pingErr == nil {
						_ = ctx.Storage.RecordCobaltResult(u, true, latency)
						results[idx] = fmt.Sprintf("🟢 `%s` — *%dms*", u, latency)
					} else {
						_ = ctx.Storage.RecordCobaltResult(u, false, latency)
						results[idx] = fmt.Sprintf("🔴 `%s` — Falhou (%v)", u, pingErr)
					}
				}(i, inst.URL)
			}
			wg.Wait()

			_ = ctx.React("✅")
			return ctx.ReplyQuoted("🧪 *RESULTADO DO TESTE DE LATÊNCIA:*\n\n" + strings.Join(results, "\n"))

		default:
			return ctx.ReplyQuoted(fmt.Sprintf("⚠️ Subcomando desconhecido. Use: `%scobalt status`, `%scobalt test`, `%scobalt reset`, `%scobalt add` ou `%scobalt del`", ctx.Config.Prefix, ctx.Config.Prefix, ctx.Config.Prefix, ctx.Config.Prefix, ctx.Config.Prefix))
		}
		},
	})
}
