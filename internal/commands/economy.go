package commands

import (
	"context"
	"fmt"
	"math/rand"
	"strconv"
	"strings"

	"go.mau.fi/whatsmeow/types"
)

func RegisterEconomyCommands(r *Registry) {
	// Saldo / Bank / Carteira
	r.Register(&Command{
		Name:        "saldo",
		Aliases:     []string{"bank", "banco", "carteira", "coins"},
		Description: "Consulta seu saldo de moedas e nível atual",
		Category:    "Economia & RPG",
		Handler: func(ctx *Context) error {
			targetJID := ctx.Sender.ToNonAD().String()
			targetName := ctx.Sender.User

			targets := getTargetJIDs(ctx)
			if len(targets) > 0 {
				targetJID = targets[0].ToNonAD().String()
				targetName = targets[0].User
			}

			data, err := ctx.Storage.GetUserEconomy(targetJID)
			if err != nil {
				return ctx.ReplyQuoted(fmt.Sprintf("❌ Erro ao consultar banco de dados: %v", err))
			}

			_ = ctx.React("💰")
			msg := fmt.Sprintf("🏦 *BANCO CAIPIRINHA* 🏦\n\n👤 Usuário: @%s\n💰 Saldo: *%d moedas*\n⭐ Nível: *%d* (%d XP)\n\nUse `%sdaily` para resgatar sua recompensa diária!",
				targetName, data.Balance, data.Level, data.XP, ctx.Config.Prefix)
			return ctx.ReplyQuoted(msg)
		},
	})

	// Daily / Diário
	r.Register(&Command{
		Name:        "daily",
		Aliases:     []string{"diario", "recompensa"},
		Description: "Resgata sua recompensa diária de 500 moedas",
		Category:    "Economia & RPG",
		Handler: func(ctx *Context) error {
			userJID := ctx.Sender.ToNonAD().String()
			bonus := 500
			success, newBal, err := ctx.Storage.ClaimDaily(userJID, bonus)
			if err != nil {
				return ctx.ReplyQuoted(fmt.Sprintf("❌ Erro ao resgatar recompensa diária: %v", err))
			}

			if !success {
				_ = ctx.React("⏳")
				return ctx.ReplyQuoted(fmt.Sprintf("⏳ @%s, você já resgatou sua recompensa de hoje! Volte amanhã para pegar mais moedas.\n💰 Saldo atual: *%d moedas*", ctx.Sender.User, newBal))
			}

			_ = ctx.React("🎁")
			return ctx.ReplyQuoted(fmt.Sprintf("🎁 *RECOMPENSA DIÁRIA RESGATADA!*\n\nVocê recebeu *+%d moedas*!\n💰 Novo saldo: *%d moedas*", bonus, newBal))
		},
	})

	// Pix / Pay / Pagar
	r.Register(&Command{
		Name:        "pix",
		Aliases:     []string{"pay", "pagar", "doar", "transferir"},
		Description: "Transfere moedas para outro membro do grupo",
		Category:    "Economia & RPG",
		RequireGroup: true,
		Handler: func(ctx *Context) error {
			targets := getTargetJIDs(ctx)
			if len(targets) == 0 {
				return ctx.ReplyQuoted(fmt.Sprintf("⚠️ Mencione o usuário ou responda à mensagem de quem deseja transferir moedas.\nExemplo: `%spix @usuario 100`", ctx.Config.Prefix))
			}

			amount := 0
			for _, arg := range ctx.Args {
				if val, err := strconv.Atoi(arg); err == nil && val > 0 {
					amount = val
					break
				}
			}

			if amount <= 0 {
				return ctx.ReplyQuoted(fmt.Sprintf("⚠️ Informe uma quantia válida de moedas para transferir! Exemplo: `%spix @usuario 50`", ctx.Config.Prefix))
			}

			fromJID := ctx.Sender.ToNonAD().String()
			toJID := targets[0].ToNonAD().String()

			if fromJID == toJID {
				return ctx.ReplyQuoted("⚠️ Você não pode fazer um Pix para si mesmo!")
			}

			remaining, err := ctx.Storage.TransferBalance(fromJID, toJID, amount)
			if err != nil {
				return ctx.ReplyQuoted(fmt.Sprintf("❌ Falha na transferência: %v", err))
			}

			_ = ctx.React("💸")
			return ctx.ReplyQuoted(fmt.Sprintf("💸 *PIX REALIZADO COM SUCESSO!*\n\nDe: @%s\nPara: @%s\nValor: *%d moedas*\n\nSeu novo saldo: *%d moedas*",
				ctx.Sender.User, targets[0].User, amount, remaining))
		},
	})

	// Level / Nível
	r.Register(&Command{
		Name:        "level",
		Aliases:     []string{"nivel", "xp", "rankcard"},
		Description: "Exibe seu nível de experiência e progresso",
		Category:    "Economia & RPG",
		Handler: func(ctx *Context) error {
			userJID := ctx.Sender.ToNonAD().String()
			u, err := ctx.Storage.GetUserEconomy(userJID)
			if err != nil {
				return ctx.ReplyQuoted(fmt.Sprintf("❌ Erro ao consultar perfil: %v", err))
			}

			_ = ctx.React("⭐")
			msg := fmt.Sprintf("🌟 *PERFIL RPG DO USUÁRIO* 🌟\n\n👤 @%s\n⭐ Nível: *%d*\n✨ Experiência (XP): *%d*\n💰 Carteira: *%d moedas*",
				ctx.Sender.User, u.Level, u.XP, u.Balance)
			return ctx.ReplyQuoted(msg)
		},
	})

	// Ranking / Top
	r.Register(&Command{
		Name:        "rank",
		Aliases:     []string{"ranking", "top", "placar"},
		Description: "Exibe os usuários mais ricos ou com maior nível",
		Category:    "Economia & RPG",
		Handler: func(ctx *Context) error {
			mode := "coins"
			if len(ctx.Args) > 0 && (ctx.Args[0] == "level" || ctx.Args[0] == "nivel" || ctx.Args[0] == "xp") {
				mode = "level"
			}

			_ = ctx.React("🏆")
			if mode == "level" {
				top, err := ctx.Storage.GetTopLevel(10)
				if err != nil {
					return ctx.ReplyQuoted(fmt.Sprintf("❌ Erro ao buscar ranking: %v", err))
				}
				var lines []string
				lines = append(lines, "🏆 *TOP 10 NÍVEIS DE EXPERIÊNCIA* 🏆\n")
				for i, r := range top {
					userNum := strings.Split(r.JID, "@")[0]
					lines = append(lines, fmt.Sprintf("%dº. @%s - Nível %d (%d XP)", i+1, userNum, r.Level, r.XP))
				}
				return ctx.ReplyQuoted(strings.Join(lines, "\n"))
			}

			top, err := ctx.Storage.GetTopBalance(10)
			if err != nil {
				return ctx.ReplyQuoted(fmt.Sprintf("❌ Erro ao buscar ranking: %v", err))
			}
			var lines []string
			lines = append(lines, "🏆 *TOP 10 MAIS RICOS DO BOT* 🏆\n")
			for i, r := range top {
				userNum := strings.Split(r.JID, "@")[0]
				lines = append(lines, fmt.Sprintf("%dº. @%s - %d moedas (Nível %d)", i+1, userNum, r.Balance, r.Level))
			}
			return ctx.ReplyQuoted(strings.Join(lines, "\n"))
		},
	})

	// Sorteio / Giveaway
	r.Register(&Command{
		Name:         "sorteio",
		Aliases:      []string{"giveaway", "rifa", "sortear"},
		Description:  "Sorteia um ou mais membros do grupo aleatoriamente",
		Category:     "Administração & Diversão",
		RequireGroup: true,
		Handler: func(ctx *Context) error {
			_ = ctx.React("🎲")
			if ctx.Client == nil {
				return ctx.ReplyQuoted("🎉 *Sorteio Concluído!* Vencedor: @mock_winner")
			}

			info, err := ctx.Client.GetGroupInfo(context.Background(), ctx.Chat)
			if err != nil || info == nil {
				return ctx.ReplyQuoted("❌ Não foi possível carregar os membros do grupo para o sorteio.")
			}

			// Filter valid participants (excluding bot)
			botJID := ""
			if ctx.Client.Store.ID != nil {
				botJID = ctx.Client.Store.ID.ToNonAD().String()
			}

			var pool []types.JID
			for _, p := range info.Participants {
				if p.JID.ToNonAD().String() != botJID {
					pool = append(pool, p.JID)
				}
			}

			if len(pool) == 0 {
				return ctx.ReplyQuoted("⚠️ Não há participantes suficientes para realizar um sorteio.")
			}

			winner := pool[rand.Intn(len(pool))]
			prize := ctx.Body
			if prize == "" && len(ctx.Args) > 0 {
				prize = strings.Join(ctx.Args, " ")
			}

			msg := fmt.Sprintf("🎉 *SORTEIO DO GRUPO %s* 🎉\n\n🏆 O membro sorteado foi: @%s!\nParabéns! 🥳",
				info.GroupName.Name, winner.User)
			if prize != "" {
				msg += fmt.Sprintf("\n🎁 Prêmio: *%s*", prize)
			}

			return ctx.ReplyQuoted(msg)
		},
	})
}
