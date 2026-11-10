package commands

import (
	"fmt"
	"math/rand"
	"strconv"
	"strings"
	"sync"
	"time"
)

var (
	bankHeistMutex sync.Mutex
	lastBankHeist  = make(map[string]time.Time)
)

func sendUserToPrison(jid string, duration time.Duration) {
	stealMutex.Lock()
	defer stealMutex.Unlock()
	prisonUntil[jid] = time.Now().Add(duration)
}

func releaseUserFromPrison(jid string) bool {
	stealMutex.Lock()
	defer stealMutex.Unlock()
	if _, exists := prisonUntil[jid]; exists {
		delete(prisonUntil, jid)
		return true
	}
	return false
}

func RegisterExtraGameCommands(r *Registry) {
	// Assalto ao Banco Central / Cofre Coletivo (Alto risco e perda total se falhar)
	r.Register(&Command{
		Name:        "assaltarbanco",
		Aliases:     []string{"roubarbanco", "heist", "bancocentral"},
		Description: "Tente invadir o cofre do Banco Central do Caipirinha valendo uma bolada (alto risco de cadeia)",
		Category:    "Jogos",
		Handler: func(ctx *Context) error {
			thiefJID := ctx.Sender.ToNonAD().String()
			thiefPhone := ctx.GetUserPhone(ctx.Sender)

			if imprisoned, rem := isUserImprisoned(thiefJID); imprisoned {
				_ = ctx.React("🚨")
				return ctx.ReplyQuoted(fmt.Sprintf("🚨 *VOCÊ ESTÁ NA CADEIA!* 🔒⛓️\nVocê está preso cumprindo pena de assalto! Restam *%d minuto(s)* para ser solto.", rem))
			}

			// Cooldown de 20 minutos
			bankHeistMutex.Lock()
			lastTime, exists := lastBankHeist[thiefJID]
			cooldown := 20 * time.Minute
			if exists && time.Since(lastTime) < cooldown {
				remSec := int((cooldown - time.Since(lastTime)).Seconds())
				bankHeistMutex.Unlock()
				_ = ctx.React("⏳")
				return ctx.ReplyQuoted(fmt.Sprintf("⏳ *O Banco Central está em alerta vermelho!* As viaturas ainda estão vigiando o perímetro. Aguarde mais *%dm%02ds* para tentar outro assalto.", remSec/60, remSec%60))
			}
			lastBankHeist[thiefJID] = time.Now()
			bankHeistMutex.Unlock()

			thiefEco, err := ctx.Storage.GetUserEconomy(thiefJID)
			if err != nil {
				return ctx.ReplyQuoted("❌ Erro ao consultar seus dados de economia.")
			}

			// Exige mínimo de 100 moedas
			if thiefEco.Balance < 100 {
				return ctx.ReplyQuoted(fmt.Sprintf("⚠️ Você precisa de pelo menos *100 moedas* na carteira para comprar explosivos, pés-de-cabra e ferramentas para planejar o assalto ao banco! (Seu saldo: *%d moedas*)", thiefEco.Balance))
			}

			// 35% de chance de sucesso, 65% de fracasso
			roll := rand.Intn(100) + 1

			if roll <= 35 {
				// SUCESSO!
				stolenAmount := 1000 + rand.Intn(2000)
				_, _ = ctx.Storage.AddBalance(thiefJID, stolenAmount)
				_, _, _, _ = ctx.Storage.AddXP(thiefJID, 100)

				_ = ctx.React("💰")
				return ctx.ReplyQuoted(fmt.Sprintf("🏦💥 *O GRANDE GOLPE! ASSALTO AO BANCO CONCLUÍDO!* 💥🏦\n\n"+
					"@%s desativou as câmeras, explodiu a porta blindada com C4 e limpou o cofre principal!\n\n"+
					"💸 *Saque milionário:* +%d moedas!\n"+
					"💰 *Novo saldo da carteira:* %d moedas\n"+
					"⭐ *+100 XP de Crime Organizado* 🥷🔥",
					thiefPhone, stolenAmount, thiefEco.Balance+stolenAmount))
			}

			// FRACASSO: O ALARME TOCOU, SWAT NO LOCAL!
			// PENA MÁXIMA: PERDE 100% DAS MOEDAS DA CARTEIRA E 30 MIN DE CADEIA!
			lostCoins := thiefEco.Balance
			if lostCoins > 0 {
				_, _ = ctx.Storage.AddBalance(thiefJID, -lostCoins)
			}
			sendUserToPrison(thiefJID, 30*time.Minute)

			_ = ctx.React("🚨")
			return ctx.ReplyQuoted(fmt.Sprintf("🚨🚔 *SIRENE! A POLÍCIA CERCOU O BANCO CENTRAL!* 🚔🚨\n\n"+
				"@%s tentou arrombar o cofre, mas os sensores a laser dispararam o alarme geral!\n"+
				"A tropa de choque invadiu e você foi imobilizado no chão da tesouraria!\n\n"+
				"💸 *PERDA TOTAL:* Todas as suas *%d moedas* da carteira foram APREENDIDAS pela polícia! (Saldo zerado: 0 moedas)\n"+
				"🔒 *CHILINDRÓ:* 30 minutos na penitenciária cumprindo pena!\n"+
				"🚫 Você está proibido de usar a economia ou jogar até cumprir a pena.\n\n"+
				"💡 *Dica:* Peça para um amigo leal pagar a sua fiança com `%sfianca @%s`!",
				thiefPhone, lostCoins, ctx.Config.Prefix, thiefPhone))
		},
	})

	// Fiança / Liberdade Provisória
	r.Register(&Command{
		Name:        "fianca",
		Aliases:     []string{"soltar", "libertar", "bail", "pagarfianca"},
		Description: "Pague a fiança de um amigo preso na cadeia para libertá-lo (Custa 500 moedas)",
		Category:    "Jogos",
		Handler: func(ctx *Context) error {
			payerJID := ctx.Sender.ToNonAD().String()
			payerPhone := ctx.GetUserPhone(ctx.Sender)

			if imprisoned, _ := isUserImprisoned(payerJID); imprisoned {
				return ctx.ReplyQuoted("🔒 Você também está preso! Presidiário não pode pagar fiança de ninguém.")
			}

			targets := getTargetJIDs(ctx)
			if len(targets) == 0 {
				return ctx.ReplyQuoted(fmt.Sprintf("⚠️ Mencione ou responda à mensagem do preso para pagar a fiança!\nExemplo: `%sfianca @preso`", ctx.Config.Prefix))
			}

			targetJID := targets[0].ToNonAD().String()
			targetPhone := ctx.GetUserPhone(targets[0])

			if targetJID == payerJID {
				return ctx.ReplyQuoted("⚠️ Você não pode pagar fiança para si mesmo estando livre.")
			}

			isImprisoned, remMins := isUserImprisoned(targetJID)
			if !isImprisoned {
				return ctx.ReplyQuoted(fmt.Sprintf("⚖️ O usuário @%s não está preso! É um cidadão livre.", targetPhone))
			}

			fiancaCost := 500
			payerEco, err := ctx.Storage.GetUserEconomy(payerJID)
			if err != nil || payerEco.Balance < fiancaCost {
				curr := 0
				if payerEco != nil {
					curr = payerEco.Balance
				}
				return ctx.ReplyQuoted(fmt.Sprintf("💸 *Saldo insuficiente!* A fiança do juiz custa *%d moedas*, mas você só tem *%d moedas* na carteira.", fiancaCost, curr))
			}

			_, _ = ctx.Storage.AddBalance(payerJID, -fiancaCost)
			releaseUserFromPrison(targetJID)

			_ = ctx.React("🔓")
			return ctx.ReplyQuoted(fmt.Sprintf("🔓🤝 *A LIBERDADE CANTOU!* ⛓️💥\n\n"+
				"@%s pagou a fiança judicial de *%d moedas* e tirou @%s da cadeia!\n"+
				"Restauração total: a pena de %d minutos foi revogada!\n"+
				"Aproveite a liberdade e tome juízo! 🕊️",
				payerPhone, fiancaCost, targetPhone, remMins))
		},
	})

	// Raspadinha / Bilhete da Sorte (Bronze, Prata, Ouro, Platina)
	r.Register(&Command{
		Name:        "raspadinha",
		Aliases:     []string{"raspar", "bilhete", "scratch"},
		Description: "Compre e raspe um bilhete da sorte (Bronze, Prata, Ouro, Platina)",
		Category:    "Jogos",
		Handler: func(ctx *Context) error {
			userJID := ctx.Sender.ToNonAD().String()
			userPhone := ctx.GetUserPhone(ctx.Sender)

			if imprisoned, rem := isUserImprisoned(userJID); imprisoned {
				_ = ctx.React("🚨")
				return ctx.ReplyQuoted(fmt.Sprintf("🚨 *VOCÊ ESTÁ PRESO!* 🔒⛓️\nVocê está na solitária cumprindo pena! Restam *%d minuto(s)* de prisão para poder jogar.", rem))
			}

			if len(ctx.Args) == 0 {
				return ctx.ReplyQuoted(fmt.Sprintf("🎫 *LOTERIA & RASPARDINHA CAIPIRINHA* 🎫\n\n"+
					"Escolha o nível da sua raspadinha:\n"+
					"🥉 *Bronze:* Custa 50 moedas (Prêmio de até 250 moedas)\n"+
					"🥈 *Prata:* Custa 200 moedas (Prêmio de até 1.000 moedas)\n"+
					"🥇 *Ouro:* Custa 500 moedas (Prêmio de até 3.500 moedas)\n"+
					"💎 *Platina:* Custa 1.000 moedas (Prêmio de até 10.000 moedas!)\n\n"+
					"👉 Para comprar, digite: `%sraspadinha [categoria]`\n"+
					"Exemplo: `%sraspadinha ouro`", ctx.Config.Prefix, ctx.Config.Prefix))
			}

			tier := strings.ToLower(ctx.Args[0])
			var cost int
			var tierName string
			var jackpotSym string
			var symPool []string
			var maxJackpot int

			switch tier {
			case "bronze", "b":
				tierName = "BRONZE"
				cost = 50
				jackpotSym = "🥉"
				symPool = []string{"🥉", "🥉", "🥔", "🪙", "❌", "🌰", "🥉"}
				maxJackpot = 250
			case "prata", "p", "silver":
				tierName = "PRATA"
				cost = 200
				jackpotSym = "🥈"
				symPool = []string{"🥈", "🥈", "💍", "🪙", "❌", "💎", "🥈"}
				maxJackpot = 1000
			case "ouro", "o", "gold":
				tierName = "OURO"
				cost = 500
				jackpotSym = "🥇"
				symPool = []string{"🥇", "🥇", "👑", "💰", "❌", "💎", "🥇"}
				maxJackpot = 3500
			case "platina", "plat", "platinum", "vip":
				tierName = "PLATINA VIP"
				cost = 1000
				jackpotSym = "💎"
				symPool = []string{"💎", "💎", "👑", "🎰", "❌", "🔥", "💎"}
				maxJackpot = 10000
			default:
				return ctx.ReplyQuoted(fmt.Sprintf("⚠️ Categoria de raspadinha inválida! Escolha entre: `bronze`, `prata`, `ouro` ou `platina`.\nExemplo: `%sraspadinha ouro`", ctx.Config.Prefix))
			}

			eco, err := ctx.Storage.GetUserEconomy(userJID)
			if err != nil || eco.Balance < cost {
				curr := 0
				if eco != nil {
					curr = eco.Balance
				}
				return ctx.ReplyQuoted(fmt.Sprintf("💸 *Saldo insuficiente!* Você precisa de *%d moedas* para comprar a raspadinha de %s (seu saldo atual: *%d moedas*).", cost, tierName, curr))
			}

			_, _ = ctx.Storage.AddBalance(userJID, -cost)

			s1 := symPool[rand.Intn(len(symPool))]
			s2 := symPool[rand.Intn(len(symPool))]
			s3 := symPool[rand.Intn(len(symPool))]

			_ = ctx.React("🎫")

			var payout int
			var outcomeMsg string

			if s1 == jackpotSym && s2 == jackpotSym && s3 == jackpotSym {
				payout = maxJackpot
				outcomeMsg = fmt.Sprintf("🎉🔥 *JACKPOT MÁXIMO! TRINCA PREMIADA!* 🔥🎉\nIncrível! Você acertou a combinação máxima e faturou a bolada de *+%d moedas*! 💰🏆", payout)
			} else if s1 == s2 && s2 == s3 && s1 != "❌" {
				payout = int(float64(cost) * 3.5)
				outcomeMsg = fmt.Sprintf("🎉 *TRIPLICOU! TRINCA COMPLETA!* 🎉\nTrês símbolos iguais! Você ganhou *+%d moedas*! 💰", payout)
			} else if (s1 == s2 || s2 == s3 || s1 == s3) && (s1 != "❌" && s2 != "❌" && s3 != "❌") {
				payout = int(float64(cost) * 1.5)
				outcomeMsg = fmt.Sprintf("✨ *PAR PREMIADO!* ✨\nVocê acertou dois símbolos e faturou *+%d moedas* de prêmio! 🪙", payout)
			} else {
				payout = 0
				outcomeMsg = "😢 *Não foi dessa vez!* Seu bilhete não foi premiado. Mais sorte na próxima raspadinha!"
			}

			if payout > 0 {
				_, _ = ctx.Storage.AddBalance(userJID, payout)
				_, _, _, _ = ctx.Storage.AddXP(userJID, 20)
			}

			finalEco, _ := ctx.Storage.GetUserEconomy(userJID)
			finalBal := 0
			if finalEco != nil {
				finalBal = finalEco.Balance
			}

			cardText := fmt.Sprintf("🎫 ─── *RASPADINHA CAIPIRINHA* ─── 🎫\n"+
				"Categoria: *%s* (Custo: %d moedas)\n"+
				"Jogador: @%s\n\n"+
				"┌───────────────────────┐\n"+
				"│   [  %s   |   %s   |   %s  ]   │\n"+
				"└───────────────────────┘\n\n"+
				"%s\n\n"+
				"💰 *Seu saldo atual:* %d moedas",
				tierName, cost, userPhone, s1, s2, s3, outcomeMsg, finalBal)

			return ctx.ReplyQuoted(cardText)
		},
	})

	// Aposta Direta / Duelo de Moedas
	r.Register(&Command{
		Name:         "apostar",
		Aliases:      []string{"aposta", "duelo", "bet"},
		Description:  "Aposte moedas contra outro membro do grupo num duelo de sorte",
		Category:     "Jogos",
		RequireGroup: true,
		Handler: func(ctx *Context) error {
			senderJID := ctx.Sender.ToNonAD().String()
			senderPhone := ctx.GetUserPhone(ctx.Sender)

			if imprisoned, rem := isUserImprisoned(senderJID); imprisoned {
				return ctx.ReplyQuoted(fmt.Sprintf("🚨 Você está preso cumprindo pena! Restam *%d minuto(s)* para poder apostar.", rem))
			}

			targets := getTargetJIDs(ctx)
			if len(targets) == 0 {
				return ctx.ReplyQuoted(fmt.Sprintf("⚠️ Mencione quem você quer desafiar e o valor da aposta!\nExemplo: `%sapostar @usuario 200`", ctx.Config.Prefix))
			}

			targetJID := targets[0].ToNonAD().String()
			targetPhone := ctx.GetUserPhone(targets[0])

			if targetJID == senderJID {
				return ctx.ReplyQuoted("⚠️ Você não pode apostar contra você mesmo!")
			}

			betAmount := 0
			for _, arg := range ctx.Args {
				if v, err := strconv.Atoi(arg); err == nil && v > 0 {
					betAmount = v
					break
				}
			}

			if betAmount <= 0 {
				return ctx.ReplyQuoted(fmt.Sprintf("⚠️ Informe um valor válido para a aposta!\nExemplo: `%sapostar @%s 100`", ctx.Config.Prefix, targetPhone))
			}

			senderEco, err := ctx.Storage.GetUserEconomy(senderJID)
			if err != nil || senderEco.Balance < betAmount {
				curr := 0
				if senderEco != nil {
					curr = senderEco.Balance
				}
				return ctx.ReplyQuoted(fmt.Sprintf("💸 Você não tem moedas suficientes! Você tem *%d moedas*, mas tentou apostar *%d*.", curr, betAmount))
			}

			targetEco, err := ctx.Storage.GetUserEconomy(targetJID)
			if err != nil || targetEco.Balance < betAmount {
				curr := 0
				if targetEco != nil {
					curr = targetEco.Balance
				}
				return ctx.ReplyQuoted(fmt.Sprintf("💸 O desafiado @%s não tem saldo suficiente para cobrir essa aposta de *%d moedas* (saldo dele: *%d*).", targetPhone, betAmount, curr))
			}

			_, _ = ctx.Storage.AddBalance(senderJID, -betAmount)
			_, _ = ctx.Storage.AddBalance(targetJID, -betAmount)

			_ = ctx.React("🎲")

			d1 := rand.Intn(6) + 1
			d2 := rand.Intn(6) + 1

			for d1 == d2 {
				d1 = rand.Intn(6) + 1
				d2 = rand.Intn(6) + 1
			}

			pot := betAmount * 2
			var winnerJID, winnerPhone, loserPhone string
			var winDie, loseDie int

			if d1 > d2 {
				winnerJID = senderJID
				winnerPhone = senderPhone
				loserPhone = targetPhone
				winDie = d1
				loseDie = d2
			} else {
				winnerJID = targetJID
				winnerPhone = targetPhone
				loserPhone = senderPhone
				winDie = d2
				loseDie = d1
			}

			_, _ = ctx.Storage.AddBalance(winnerJID, pot)
			_, _, _, _ = ctx.Storage.AddXP(winnerJID, 20)

			return ctx.ReplyQuoted(fmt.Sprintf("🎲 ─── *DUELO DE APOSTA VALENDO MOEDAS* ─── 🎲\n\n"+
				"💰 *Pote em Jogo:* %d moedas (%d de cada)\n"+
				"⚔️ @%s vs @%s\n\n"+
				"🎲 @%s tirou: *[%d]*\n"+
				"🎲 @%s tirou: *[%d]*\n\n"+
				"🏆👑 *VITÓRIA DE @%s!* 👑🏆\n"+
				"Parabéns! Você venceu o duelo e faturou a bolada de *+%d moedas* (+20 XP)! 💰🔥",
				pot, betAmount, senderPhone, targetPhone,
				winnerPhone, winDie, loserPhone, loseDie,
				winnerPhone, pot))
		},
	})
}
