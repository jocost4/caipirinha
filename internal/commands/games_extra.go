package commands

import (
	"fmt"
	"math/rand"
	"strings"
	"sync"
	"time"
)

var (
	bankHeistMutex    sync.Mutex
	lastBankHeist     = make(map[string]time.Time)
	raspadinhaMutex   sync.Mutex
	lastRaspadinhaMap = make(map[string]time.Time)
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
		Name:         "assaltarbanco",
		Aliases:      []string{"roubarbanco", "heist", "bancocentral"},
		Description:  "Tente invadir o cofre do Banco Central do Caipirinha valendo uma bolada (alto risco de cadeia)",
		Category:     "Jogos",
		RequireGroup: true,
		Handler: func(ctx *Context) error {
			thiefJID := ctx.EcoKey(ctx.Sender)
			thiefPhone := ctx.GetUserPhone(ctx.Sender)

			if imprisoned, rem := isUserImprisoned(thiefJID); imprisoned {
				_ = ctx.React("🚨")
				return ctx.ReplyQuoted(fmt.Sprintf("🚨 *VOCÊ ESTÁ NA CADEIA!* 🔒⛓️\nVocê está preso cumprindo pena de assalto! Restam *%d minuto(s)* para ser solto.", rem))
			}

			// Cooldown persistente de 45 minutos no SQLite
			const heistCooldownSecs int64 = 45 * 60
			if active, remSec := ctx.Storage.IsUnderCooldown(thiefJID, "last_bank_heist", heistCooldownSecs); active {
				_ = ctx.React("⏳")
				return ctx.ReplyQuoted(fmt.Sprintf("⏳ *O Banco Central está em alerta vermelho!* As viaturas ainda estão vigiando o perímetro. Aguarde mais *%dm%02ds* para tentar outro assalto.", remSec/60, remSec%60))
			}

			thiefEco, err := ctx.Storage.GetUserEconomy(thiefJID)
			if err != nil || thiefEco == nil {
				return ctx.ReplyQuoted("❌ Erro ao consultar seus dados de economia.")
			}

			// Exige e consome 300 moedas de equipamento/explosivos na entrada
			const heistEntryCost = 300
			if thiefEco.Balance < heistEntryCost {
				return ctx.ReplyQuoted(fmt.Sprintf("⚠️ Você precisa de pelo menos *%d moedas* na carteira para comprar explosivos C4 e equipamentos para invadir o Banco Central! (Seu saldo: *%d moedas*)", heistEntryCost, thiefEco.Balance))
			}

			bankHeistMutex.Lock()
			if active, remSec := ctx.Storage.IsUnderCooldown(thiefJID, "last_bank_heist", heistCooldownSecs); active {
				bankHeistMutex.Unlock()
				_ = ctx.React("⏳")
				return ctx.ReplyQuoted(fmt.Sprintf("⏳ *O Banco Central está em alerta vermelho!* Aguarde mais *%dm%02ds* para tentar outro assalto.", remSec/60, remSec%60))
			}
			_ = ctx.Storage.TouchCooldown(thiefJID, "last_bank_heist")
			lastBankHeist[thiefJID] = time.Now()
			bankHeistMutex.Unlock()

			// Debita o custo de equipamento (300 moedas) e alimenta o Cofre do Banco Central
			remainingAfterCost, _ := ctx.Storage.AddBalance(thiefJID, -heistEntryCost)
			thiefEco.Balance = remainingAfterCost
			groupJID := ctx.Chat.ToNonAD().String()
			_, _ = ctx.Storage.AddToBankVault(groupJID, heistEntryCost)

			// Rola ou consome o D20 de RPG
			d20Val, d20PreRolled := consumeOrRollD20(thiefJID)
			d20Banner := formatD20Banner(d20Val, d20PreRolled)

			// Verifica se tem Classe Ladrão (+10%) e Pé-de-Cabra / Kit Hacker da /loja (+15% chance)
			baseChance := 15
			if HasRPGClass(thiefEco, "ladrao") {
				baseChance += 10
				d20Banner += "🥷 *Classe Ladrão:* +10% de chance!\n"
			}
			if thiefEco.CrowbarUses > 0 {
				if ok, _ := ctx.Storage.ConsumeShopItem(thiefJID, "crowbar_uses"); ok {
					baseChance += 15
					d20Banner += "🪝 *Pé-de-Cabra / Kit Hacker equipado:* +15% de chance!\n\n"
				}
			}

			// 1 NATURAL = FALHA CRÍTICA NO ASSALTO AO BANCO!
			if d20Val == 1 {
				lostCoins := thiefEco.Balance
				if lostCoins > 0 {
					_, _ = ctx.Storage.AddBalance(thiefJID, -lostCoins)
				}
				sendUserToPrison(thiefJID, 60*time.Minute)
				_, _ = ctx.Storage.AddAura(thiefJID, -250)

				_ = ctx.React("💀")
				return ctx.ReplyQuoted(fmt.Sprintf("%s🤡🚨 *FALHA CRÍTICA NO BANCO CENTRAL!* 🚨🤡\n\n"+
					"@%s tentou explodir o cofre, mas colocou o C4 ao contrário, derrubou a parede da delegacia vizinha e caiu direto no colo do delegado!\n\n"+
					"💸 *PERDA TOTAL:* Todas as suas *%d moedas* da carteira foram APREENDIDAS!\n"+
					"🔒 *PENA DOBRADA:* 60 minutos na penitenciária de segurança máxima!\n"+
					"💀 *-250 de Aura*\n\n"+
					"💡 *Dica:* Use `%shabeas` (se tiver da `/loja`) ou peça `%sfianca @%s`!",
					d20Banner, thiefPhone, lostCoins, ctx.Config.Prefix, ctx.Config.Prefix, thiefPhone))
			}

			// Base 15% (+15% com pé-de-cabra), modificada pelo D20 (teto 40%; 20 Natural = sucesso garantido)
			chance := applyD20ChanceModifier(baseChance, d20Val, 40)
			roll := rand.Intn(100) + 1

			if d20Val == 20 || roll <= chance {
				// SUCESSO! Rouba do Cofre Real do Banco Central + drena os Top 3 maiores depositantes (>= 1000)
				vaultBal := ctx.Storage.GetBankVault(groupJID)
				vaultPct := 0.45 + rand.Float64()*0.20 // 45% a 65% do cofre
				if d20Val == 20 {
					vaultPct = 0.70 + rand.Float64()*0.15 // 70% a 85% do cofre no 20 Natural!
				}
				vaultCut := int(float64(vaultBal) * vaultPct)
				if vaultCut > vaultBal {
					vaultCut = vaultBal
				}
				if vaultCut > 0 {
					_, _ = ctx.Storage.AddToBankVault(groupJID, -vaultCut)
				}
				// Piso de Reserva Federal se o cofre estava vazio
				minReserve := 500 + rand.Intn(401)
				if d20Val == 20 {
					minReserve = int(float64(minReserve) * 1.5)
				}
				if vaultCut < minReserve {
					vaultCut = minReserve
				}

				// Drena 5% a 8% (10% a 12% no 20 Natural) dos Top 3 depositantes com >= 1000 no banco
				depPct := 0.05 + rand.Float64()*0.03
				perCap := 1200
				if d20Val == 20 {
					depPct = 0.10 + rand.Float64()*0.02
					perCap = 2000
				}
				drainedTotal, hits, _ := ctx.Storage.DrainTopDepositors(groupJID, depPct, perCap, 1000, 3, thiefJID)

				stolenAmount := vaultCut + drainedTotal
				xpGain := 90
				auraGain := 130
				if d20Val == 20 {
					xpGain = 180
					auraGain = 260
				}
				_, _ = ctx.Storage.AddBalance(thiefJID, stolenAmount)
				_, _, _, _ = ctx.Storage.AddXP(thiefJID, xpGain)
				_, _ = ctx.Storage.AddAura(thiefJID, auraGain)

				victimsBlock := ""
				if len(hits) > 0 {
					var parts []string
					for _, h := range hits {
						p := strings.Split(ExtractUserJID(h.UserEcoKey), "@")[0]
						parts = append(parts, fmt.Sprintf("@%s (-%d)", p, h.Drained))
					}
					victimsBlock = fmt.Sprintf("\n💥 *Contas atingidas no rombo:* %s", strings.Join(parts, ", "))
				}

				_ = ctx.React("💰")
				return ctx.ReplyQuoted(fmt.Sprintf("%s🏦💥 *O GRANDE GOLPE! BANCO CENTRAL ARROMBADO!* 💥🏦\n\n"+
					"@%s explodiu a porta blindada e limpou o cofre central + contas dos maiores depositantes!\n\n"+
					"🏛️ *Cofre Central:* +%d moedas\n"+
					"💎 *Contas dos Ricaços:* +%d moedas%s\n"+
					"💸 *SAQUE TOTAL:* *+%d moedas!*\n"+
					"💰 *Nova carteira:* %d moedas\n"+
					"⭐ *+%d XP* | ✨ *+%d Aura* 🥷🔥",
					d20Banner, thiefPhone, vaultCut, drainedTotal, victimsBlock, stolenAmount, thiefEco.Balance+stolenAmount, xpGain, auraGain))
			}

			// FRACASSO: O ALARME TOCOU, SWAT NO LOCAL!
			// PENA MÁXIMA: PERDE 100% DAS MOEDAS DA CARTEIRA E 30 MIN DE CADEIA!
			lostCoins := thiefEco.Balance
			if lostCoins > 0 {
				_, _ = ctx.Storage.AddBalance(thiefJID, -lostCoins)
			}
			sendUserToPrison(thiefJID, 30*time.Minute)
			_, _ = ctx.Storage.AddAura(thiefJID, -100)

			_ = ctx.React("🚨")
			return ctx.ReplyQuoted(fmt.Sprintf("%s🚨🚔 *SIRENE! A POLÍCIA CERCOU O BANCO CENTRAL!* 🚔🚨\n\n"+
				"@%s tentou arrombar o cofre, mas os sensores a laser dispararam o alarme geral!\n"+
				"A tropa de choque invadiu e você foi imobilizado no chão da tesouraria!\n\n"+
				"💸 *PERDA TOTAL:* Todas as suas *%d moedas* da carteira foram APREENDIDAS pela polícia! (Saldo zerado: 0 moedas)\n"+
				"🔒 *CHILINDRÓ:* 30 minutos na penitenciária cumprindo pena!\n"+
				"💀 *-100 de Aura*\n"+
				"🚫 Você está proibido de usar a economia ou jogar até cumprir a pena.\n\n"+
				"💡 *Dica:* Use `%shabeas` ou peça `%sfianca @%s`!",
				d20Banner, thiefPhone, lostCoins, ctx.Config.Prefix, ctx.Config.Prefix, thiefPhone))
		},
	})

	// Fiança / Liberdade Provisória
	r.Register(&Command{
		Name:         "fianca",
		Aliases:      []string{"soltar", "libertar", "bail", "pagarfianca"},
		Description:  "Pague a fiança de um amigo preso na cadeia para libertá-lo (Custa 500 moedas)",
		Category:     "Jogos",
		RequireGroup: true,
		Handler: func(ctx *Context) error {
			payerJID := ctx.EcoKey(ctx.Sender)
			payerPhone := ctx.GetUserPhone(ctx.Sender)

			if imprisoned, _ := isUserImprisoned(payerJID); imprisoned {
				return ctx.ReplyQuoted("🔒 Você também está preso! Presidiário não pode pagar fiança de ninguém.")
			}

			targets := getTargetJIDs(ctx)
			if len(targets) == 0 {
				return ctx.ReplyQuoted(fmt.Sprintf("⚠️ Mencione ou responda à mensagem do preso para pagar a fiança!\nExemplo: `%sfianca @preso`", ctx.Config.Prefix))
			}

			targetJID := ctx.EcoKey(targets[0])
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
			if HasRPGClass(payerEco, "advogado") {
				fiancaCost = 250 // Classe Advogado: fiança pela metade!
			}
			if err != nil || payerEco == nil || payerEco.Balance < fiancaCost {
				curr := 0
				if payerEco != nil {
					curr = payerEco.Balance
				}
				return ctx.ReplyQuoted(fmt.Sprintf("💸 *Saldo insuficiente!* A fiança do juiz custa *%d moedas*, mas você só tem *%d moedas* na carteira.", fiancaCost, curr))
			}

			_, _ = ctx.Storage.AddBalance(payerJID, -fiancaCost)
			if ctx.IsGroup {
				_, _ = ctx.Storage.AddToBankVault(ctx.Chat.ToNonAD().String(), fiancaCost)
			}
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
		Name:         "raspadinha",
		Aliases:      []string{"raspar", "bilhete", "scratch"},
		Description:  "Compre e raspe um bilhete da sorte (Bronze, Prata, Ouro, Platina)",
		Category:     "Jogos",
		RequireGroup: true,
		Handler: func(ctx *Context) error {
			userJID := ctx.EcoKey(ctx.Sender)
			userPhone := ctx.GetUserPhone(ctx.Sender)

			if imprisoned, rem := isUserImprisoned(userJID); imprisoned {
				_ = ctx.React("🚨")
				return ctx.ReplyQuoted(fmt.Sprintf("🚨 *VOCÊ ESTÁ PRESO!* 🔒⛓️\nVocê está na solitária cumprindo pena! Restam *%d minuto(s)* de prisão para poder jogar.", rem))
			}

			// Cooldown de 60s na raspadinha
			raspadinhaMutex.Lock()
			if last, ok := lastRaspadinhaMap[userJID]; ok && time.Since(last) < 60*time.Second {
				rem := int((60*time.Second - time.Since(last)).Seconds()) + 1
				raspadinhaMutex.Unlock()
				_ = ctx.React("⏳")
				return ctx.ReplyQuoted(fmt.Sprintf("⏳ Aguarde *%ds* para raspar outro bilhete!", rem))
			}
			raspadinhaMutex.Unlock()

			if len(ctx.Args) == 0 {
				return ctx.ReplyQuoted(fmt.Sprintf("🎫 *LOTERIA & RASPADINHA CAIPIRINHA* 🎫\n\n"+
					"Escolha o nível da sua raspadinha:\n"+
					"🥉 *Bronze:* Custa 50 moedas (Prêmio de até 150 moedas)\n"+
					"🥈 *Prata:* Custa 200 moedas (Prêmio de até 600 moedas)\n"+
					"🥇 *Ouro:* Custa 500 moedas (Prêmio de até 2.000 moedas)\n"+
					"💎 *Platina:* Custa 1.000 moedas (Prêmio de até 5.500 moedas!)\n\n"+
					"👉 Para comprar, digite: `%sraspadinha [categoria]`\n"+
					"Exemplo: `%sraspadinha ouro`", ctx.Config.Prefix, ctx.Config.Prefix))
			}

			tier := strings.ToLower(ctx.Args[0])
			var cost int
			var tierName string
			var jackpotSym string
			var symPool []string
			var maxJackpot int

			// Pools calibrados (9 símbolos: 2 jackpot, 1 ❌, 6 comuns -> RTP ~65%-70%)
			switch tier {
			case "bronze", "b":
				tierName = "BRONZE"
				cost = 50
				jackpotSym = "🥉"
				symPool = []string{"🥉", "🥉", "🥔", "🥔", "🪙", "🪙", "🌰", "🍀", "❌"}
				maxJackpot = 150
			case "prata", "p", "silver":
				tierName = "PRATA"
				cost = 200
				jackpotSym = "🥈"
				symPool = []string{"🥈", "🥈", "💍", "💍", "🪙", "🪙", "💎", "⭐", "❌"}
				maxJackpot = 600
			case "ouro", "o", "gold":
				tierName = "OURO"
				cost = 500
				jackpotSym = "🥇"
				symPool = []string{"🥇", "🥇", "👑", "👑", "💰", "💰", "💎", "🔥", "❌"}
				maxJackpot = 2000
			case "platina", "plat", "platinum", "vip":
				tierName = "PLATINA VIP"
				cost = 1000
				jackpotSym = "💎"
				symPool = []string{"💎", "💎", "👑", "👑", "🎰", "🎰", "🔥", "⚡", "❌"}
				maxJackpot = 5500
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

			raspadinhaMutex.Lock()
			lastRaspadinhaMap[userJID] = time.Now()
			raspadinhaMutex.Unlock()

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
				payout = int(float64(cost) * 2.5)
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

			cardText := fmt.Sprintf("🎫 *RASPADINHA CAIPIRINHA*\n"+
				"Categoria: *%s* (%d moedas)\n"+
				"Jogador: @%s\n"+
				"──────────────────\n"+
				"🎰  [  %s  |  %s  |  %s  ]\n"+
				"──────────────────\n"+
				"%s\n\n"+
				"💰 *Saldo atual:* %d moedas",
				tierName, cost, userPhone, s1, s2, s3, outcomeMsg, finalBal)

			return ctx.ReplyQuoted(cardText)
		},
	})
}
