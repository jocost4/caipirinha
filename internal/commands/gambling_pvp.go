package commands

import (
	"fmt"
	"math/rand"
	"strconv"
	"strings"
	"sync"
	"time"
)

type pendingPvPBet struct {
	ChallengerJID   string
	TargetJID       string
	ChallengerPhone string
	TargetPhone     string
	Amount          int
	ExpiresAt       time.Time
}

var (
	pvpMutex     sync.Mutex
	pendingBets  = make(map[string]*pendingPvPBet) // targetJID -> pendingPvPBet
)

func RegisterGamblingPvPCommands(r *Registry) {
	// Desafio PvP de Aposta
	r.Register(&Command{
		Name:        "apostar",
		Aliases:     []string{"aposta", "duelo", "desafio", "bet", "betpvp"},
		Description: "Desafia outro membro do grupo para um duelo de moedas (dados)",
		Category:    "Jogos",
		Handler: func(ctx *Context) error {
			if !ctx.IsGroup {
				return ctx.ReplyQuoted("⚠️ Este comando só pode ser utilizado em grupos!")
			}

			targets := getTargetJIDs(ctx)

			if len(targets) == 0 {
				return ctx.ReplyQuoted(fmt.Sprintf("⚠️ Mencione o membro ou responda à mensagem de quem você quer desafiar!\nExemplo: `%sapostar @usuario 100`", ctx.Config.Prefix))
			}

			challengerJID := ctx.Sender.ToNonAD().String()
			targetJID := targets[0].ToNonAD().String()

			if challengerJID == targetJID {
				return ctx.ReplyQuoted("⚠️ Você não pode apostar contra si mesmo! Chame um adversário à altura.")
			}

			// Não pode desafiar o bot
			if ctx.Client != nil && ctx.Client.Store != nil && ctx.Client.Store.ID != nil {
				if targetJID == ctx.Client.Store.ID.ToNonAD().String() {
					return ctx.ReplyQuoted("🤖 O Caipirinha só opera a banca, não joga contra clientes!")
				}
			}

			// Parse do valor (ignora menções e o número de telefone do alvo)
			amount := 50
			for _, arg := range ctx.Args {
				if strings.HasPrefix(arg, "@") || arg == targets[0].User {
					continue
				}
				if val, err := strconv.Atoi(arg); err == nil && val > 0 {
					amount = val
					break
				}
			}

			if amount < 50 {
				return ctx.ReplyQuoted("⚠️ O valor mínimo para apostar é de *50 moedas*!")
			}
			if amount > 50000 {
				return ctx.ReplyQuoted("⚠️ O valor máximo para um duelo de apostas é de *50.000 moedas*!")
			}

			// Verifica saldo de ambos
			cEco, err := ctx.Storage.GetUserEconomy(challengerJID)
			if err != nil || cEco == nil {
				return ctx.ReplyQuoted("❌ Erro ao consultar seu saldo de economia.")
			}
			if cEco.Balance < amount {
				return ctx.ReplyQuoted(fmt.Sprintf("💸 Você não possui moedas suficientes na *carteira* para este desafio!\nSeu saldo: *%d moedas* (saque do banco se necessário: `%ssacar %d`).", cEco.Balance, ctx.Config.Prefix, amount))
			}

			tEco, err := ctx.Storage.GetUserEconomy(targetJID)
			if err != nil || tEco == nil || tEco.Balance < amount {
				tPhone := ctx.GetUserPhone(targets[0])
				return ctx.ReplyQuoted(fmt.Sprintf("💸 @%s não possui *%d moedas* na carteira para cobrir essa aposta!\nPeça para ele sacar do banco antes do duelo.", tPhone, amount))
			}

			cPhone := ctx.GetUserPhone(ctx.Sender)
			tPhone := ctx.GetUserPhone(targets[0])

			pvpMutex.Lock()
			pendingBets[targetJID] = &pendingPvPBet{
				ChallengerJID:   challengerJID,
				TargetJID:       targetJID,
				ChallengerPhone: cPhone,
				TargetPhone:     tPhone,
				Amount:          amount,
				ExpiresAt:       time.Now().Add(60 * time.Second),
			}
			pvpMutex.Unlock()

			_ = ctx.React("🎲")
			return ctx.ReplyQuoted(fmt.Sprintf(
				"🎲⚔️ *DESAFIO DE APOSTA LANÇADO!* ⚔️🎲\n\n"+
					"@%s desafiou @%s para um *Duelo de Dados* valendo *%d moedas*!\n\n"+
					"💰 *Premiação:* O vencedor leva *%d moedas* (taxa da banca: 5%%)\n\n"+
					"👉 @%s, responda:\n"+
					"• `%saceitar` ➔ Para aceitar o duelo\n"+
					"• `%srecusar` ➔ Para rejeitar o desafio\n\n"+
					"⏳ O desafio expira em *60 segundos*.",
				cPhone, tPhone, amount, int(float64(amount*2)*0.95), tPhone, ctx.Config.Prefix, ctx.Config.Prefix))
		},
	})

	// Aceitar Aposta
	r.Register(&Command{
		Name:        "aceitar",
		Aliases:     []string{"aceitaraposta", "topar"},
		Description: "Aceita um desafio de aposta pendente contra você",
		Category:    "Jogos",
		Handler: func(ctx *Context) error {
			if !ctx.IsGroup {
				return ctx.ReplyQuoted("⚠️ Este comando só pode ser utilizado em grupos!")
			}

			senderJID := ctx.Sender.ToNonAD().String()

			pvpMutex.Lock()
			bet, exists := pendingBets[senderJID]
			if !exists || time.Now().After(bet.ExpiresAt) {
				delete(pendingBets, senderJID)
				pvpMutex.Unlock()
				return ctx.ReplyQuoted("⚠️ Você não possui nenhum desafio de aposta pendente (ou o prazo de 60s expirou)!")
			}
			delete(pendingBets, senderJID)
			pvpMutex.Unlock()

			// Re-valida saldos
			cEco, err := ctx.Storage.GetUserEconomy(bet.ChallengerJID)
			if err != nil || cEco.Balance < bet.Amount {
				return ctx.ReplyQuoted(fmt.Sprintf("❌ Duelo cancelado! @%s não tem mais as *%d moedas* necessárias na carteira.", bet.ChallengerPhone, bet.Amount))
			}

			tEco, err := ctx.Storage.GetUserEconomy(bet.TargetJID)
			if err != nil || tEco.Balance < bet.Amount {
				return ctx.ReplyQuoted(fmt.Sprintf("❌ Duelo cancelado! Você não tem as *%d moedas* necessárias na carteira.", bet.Amount))
			}

			_ = ctx.React("🎲")

			// Rola os dados para ambos
			diceEmojis := []string{"⚀", "⚁", "⚂", "⚃", "⚄", "⚅"}
			var d1, d2, d3, d4 int
			var scoreC, scoreT int

			for {
				d1 = rand.Intn(6) + 1
				d2 = rand.Intn(6) + 1
				d3 = rand.Intn(6) + 1
				d4 = rand.Intn(6) + 1
				scoreC = d1 + d2
				scoreT = d3 + d4
				if scoreC != scoreT {
					break // Sem empates, rola até desempatar
				}
			}

			winnerJID := bet.ChallengerJID
			winnerPhone := bet.ChallengerPhone
			loserJID := bet.TargetJID
			loserPhone := bet.TargetPhone
			winScore := scoreC
			loseScore := scoreT
			winnerDice := fmt.Sprintf("%s + %s (%d)", diceEmojis[d1-1], diceEmojis[d2-1], scoreC)
			loserDice := fmt.Sprintf("%s + %s (%d)", diceEmojis[d3-1], diceEmojis[d4-1], scoreT)

			if scoreT > scoreC {
				winnerJID = bet.TargetJID
				winnerPhone = bet.TargetPhone
				loserJID = bet.ChallengerJID
				loserPhone = bet.ChallengerPhone
				winScore = scoreT
				loseScore = scoreC
				winnerDice = fmt.Sprintf("%s + %s (%d)", diceEmojis[d3-1], diceEmojis[d4-1], scoreT)
				loserDice = fmt.Sprintf("%s + %s (%d)", diceEmojis[d1-1], diceEmojis[d2-1], scoreC)
			}

			// Transfere o valor do perdedor para o vencedor (com 5% de taxa da casa)
			pot := bet.Amount * 2
			tax := int(float64(pot) * 0.05)
			prize := pot - tax

			// Desconta bet.Amount do perdedor e credita prize - bet.Amount no ganhador
			_, _ = ctx.Storage.AddBalance(loserJID, -bet.Amount)
			_, _ = ctx.Storage.AddBalance(winnerJID, prize-bet.Amount)

			return ctx.ReplyQuoted(fmt.Sprintf(
				"🎲💥 *RESULTADO DO DUELO DE DADOS!* 💥🎲\n\n"+
					"🎲 @%s tirou: %s\n"+
					"🎲 @%s tirou: %s\n\n"+
					"🏆 *VENCEDOR:* @%s (%d pts vs %d pts)!\n"+
					"💰 *Lucro limpo:* +%d moedas (taxa da banca: %d moedas)\n"+
					"💸 @%s perdeu *%d moedas* nesta rodada!",
				winnerPhone, winnerDice,
				loserPhone, loserDice,
				winnerPhone, winScore, loseScore,
				prize-bet.Amount, tax,
				loserPhone, bet.Amount))
		},
	})

	// Recusar Aposta
	r.Register(&Command{
		Name:        "recusar",
		Aliases:     []string{"recusaraposta", "arregou"},
		Description: "Recusa um desafio de aposta pendente contra você",
		Category:    "Jogos",
		Handler: func(ctx *Context) error {
			if !ctx.IsGroup {
				return ctx.ReplyQuoted("⚠️ Este comando só pode ser utilizado em grupos!")
			}

			senderJID := ctx.Sender.ToNonAD().String()

			pvpMutex.Lock()
			bet, exists := pendingBets[senderJID]
			if !exists || time.Now().After(bet.ExpiresAt) {
				delete(pendingBets, senderJID)
				pvpMutex.Unlock()
				return ctx.ReplyQuoted("⚠️ Você não possui nenhum desafio de aposta pendente para recusar.")
			}
			delete(pendingBets, senderJID)
			pvpMutex.Unlock()

			_ = ctx.React("🐔")
			return ctx.ReplyQuoted(fmt.Sprintf("🐔 @%s arregou e recusou o duelo contra @%s!", bet.TargetPhone, bet.ChallengerPhone))
		},
	})
}
