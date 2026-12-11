package commands

import (
	"fmt"
	"math/rand"
	"strings"
	"sync"
	"time"

)

type RouletteState struct {
	ChambersLeft int
	BulletPos    int
	LastAction   time.Time
}

var (
	rouletteMutex  sync.Mutex
	rouletteStates = make(map[string]*RouletteState)
	cassinoMutex   sync.Mutex
	lastCassino    = make(map[string]time.Time)

	stealMutex  sync.Mutex
	lastSteal   = make(map[string]time.Time)
	prisonUntil = make(map[string]time.Time)

	d20Mutex      sync.Mutex
	pendingD20    = make(map[string]pendingD20Roll)
	lastD20RollAt = make(map[string]time.Time)
)

type pendingD20Roll struct {
	Value     int
	ExpiresAt time.Time
}

// consumeOrRollD20 returns a user's locked /d20 roll if active, or rolls a fresh d20 on the spot
func consumeOrRollD20(userJID string) (int, bool) {
	d20Mutex.Lock()
	defer d20Mutex.Unlock()
	if p, ok := pendingD20[userJID]; ok {
		delete(pendingD20, userJID)
		if time.Now().Before(p.ExpiresAt) {
			return p.Value, true
		}
	}
	return rand.Intn(20) + 1, false
}

func formatD20Banner(val int, preRolled bool) string {
	src := "Rolagem na hora"
	if preRolled {
		src = "Do seu /d20"
	}
	switch {
	case val == 20:
		return fmt.Sprintf("🎲 *D20: 20 NATURAL — ACERTO CRÍTICO!* 🌟 (%s)\n\n", src)
	case val == 1:
		return fmt.Sprintf("🎲 *D20: 1 NATURAL — FALHA CRÍTICA!* 💀 (%s)\n\n", src)
	case val >= 15:
		return fmt.Sprintf("🎲 *D20: %d* (Sorte +15%% • %s)\n\n", val, src)
	case val <= 5:
		return fmt.Sprintf("🎲 *D20: %d* (Azar -15%% • %s)\n\n", val, src)
	default:
		return fmt.Sprintf("🎲 *D20: %d* (Neutro • %s)\n\n", val, src)
	}
}

func applyD20ChanceModifier(baseChance int, d20Val int, maxCap ...int) int {
	if d20Val >= 15 {
		baseChance += 15
	} else if d20Val <= 5 {
		baseChance -= 15
	}
	capVal := 65
	if len(maxCap) > 0 && maxCap[0] > 0 {
		capVal = maxCap[0]
	}
	if baseChance < 5 {
		baseChance = 5
	}
	if baseChance > capVal {
		baseChance = capVal
	}
	return baseChance
}

func isUserImprisoned(jid string) (bool, int) {
	stealMutex.Lock()
	defer stealMutex.Unlock()
	releaseTime, exists := prisonUntil[jid]
	if !exists {
		return false, 0
	}
	if time.Now().Before(releaseTime) {
		rem := int(time.Until(releaseTime).Minutes()) + 1
		return true, rem
	}
	delete(prisonUntil, jid)
	return false, 0
}

func RegisterGameCommands(r *Registry) {
	rand.Seed(time.Now().UnixNano())

	// Cassino / Caça-Níqueis
	r.Register(&Command{
		Name:         "cassino",
		Aliases:      []string{"roleta", "spin", "slot", "slots", "cacaniqueis"},
		Description:  "Jogue no caça-níqueis virtual",
		Category:     "Jogos",
		RequireGroup: true,
		Handler: func(ctx *Context) error {
			userJID := ctx.EcoKey(ctx.Sender)
			if imprisoned, rem := isUserImprisoned(userJID); imprisoned {
				_ = ctx.React("🚨")
				return ctx.ReplyQuoted(fmt.Sprintf("🚨 *VOCÊ ESTÁ PRESO!* 🔒⛓️\nVocê está na solitária por crime de roubo! Restam *%d minuto(s)* de pena para poder jogar.", rem))
			}

			cassinoMutex.Lock()
			lastTime, exists := lastCassino[ctx.Sender.String()]
			if exists && time.Since(lastTime) < 10*time.Second {
				remaining := int(10 - time.Since(lastTime).Seconds())
				if remaining <= 0 {
					remaining = 1
				}
				cassinoMutex.Unlock()
				return ctx.ReplyQuoted(fmt.Sprintf("⏳ *Aguarde %ds* para jogar no caça-níqueis novamente (proteção anti-spam).", remaining))
			}
			lastCassino[ctx.Sender.String()] = time.Now()
			cassinoMutex.Unlock()

			emojis := []string{"🍒", "🍋", "🍇", "⭐", "🔔", "💎", "7️⃣"}
			r1 := emojis[rand.Intn(len(emojis))]
			r2 := emojis[rand.Intn(len(emojis))]
			r3 := emojis[rand.Intn(len(emojis))]

			result := fmt.Sprintf("🎰 *CAÇA-NÍQUEIS CAIPIRINHA* 🎰\n\n[ %s | %s | %s ]\n\n", r1, r2, r3)
			if r1 == r2 && r2 == r3 {
				if r1 == "💎" || r1 == "7️⃣" {
					result += "🎉 *JACKPOT SUPREMO!* Você acertou três iguais raros! 🔥"
					_ = ctx.React("👑")
				} else {
					result += "🎉 *PARABÉNS!* Três iguais! Você venceu a rodada! 💰"
					_ = ctx.React("🎉")
				}
			} else if r1 == r2 || r2 == r3 || r1 == r3 {
				result += "🥈 *Quase lá!* Dois símbolos iguais! Tente novamente! 😉"
				_ = ctx.React("👏")
			} else {
				result += "💨 *Não foi dessa vez!* Tente novamente rodando `%scassino`!"
				result = fmt.Sprintf(result, ctx.Config.Prefix)
				_ = ctx.React("❌")
			}

			return ctx.ReplyQuoted(result)
		},
	})

	// Cara ou Coroa
	r.Register(&Command{
		Name:        "moeda",
		Aliases:     []string{"cara", "coroa", "coin"},
		Description: "Jogue uma moeda para cima (Cara ou Coroa)",
		Category:    "Jogos",
		Handler: func(ctx *Context) error {
			lados := []string{"Cara", "Coroa"}
			sorteado := lados[rand.Intn(2)]

			_ = ctx.React("🪙")
			rawChoice := ""
			if ctx.Command == "cara" || ctx.Command == "coroa" {
				rawChoice = ctx.Command
			} else if len(ctx.Args) > 0 {
				rawChoice = ctx.Args[0]
			}
			if rawChoice != "" {
				escolha := strings.Title(strings.ToLower(rawChoice))
				if escolha == "Cara" || escolha == "Coroa" {
					if escolha == sorteado {
						return ctx.ReplyQuoted(fmt.Sprintf("🪙 A moeda girou e caiu em: *%s*!\n\n🎉 *Você acertou!*", sorteado))
					}
					return ctx.ReplyQuoted(fmt.Sprintf("🪙 A moeda girou e caiu em: *%s*!\n\n❌ *Você errou!*", sorteado))
				}
			}

			return ctx.ReplyQuoted(fmt.Sprintf("🪙 A moeda girou no ar e caiu em: *%s*!", sorteado))
		},
	})

	// Dado
	r.Register(&Command{
		Name:        "dado",
		Aliases:     []string{"dice", "roll"},
		Description: "Rola um dado de 6 faces (ou de N lados se especificado)",
		Category:    "Jogos",
		Handler: func(ctx *Context) error {
			dadosEmojis := map[int]string{
				1: "⚀", 2: "⚁", 3: "⚂", 4: "⚃", 5: "⚄", 6: "⚅",
			}
			valor := rand.Intn(6) + 1
			_ = ctx.React("🎲")
			return ctx.ReplyQuoted(fmt.Sprintf("🎲 O dado rolou e caiu em: *%d* %s", valor, dadosEmojis[valor]))
		},
	})

	// D20 de RPG (influencia o próximo /assaltar ou /assaltarbanco)
	r.Register(&Command{
		Name:         "d20",
		Aliases:      []string{"dado20", "rolard20"},
		Description:  "Rola um dado D20 de RPG que influencia seu próximo /assaltar ou /assaltarbanco (20 = Crítico, 1 = Desastre!)",
		Category:     "Jogos",
		RequireGroup: true,
		Handler: func(ctx *Context) error {
			userJID := ctx.EcoKey(ctx.Sender)
			userPhone := ctx.GetUserPhone(ctx.Sender)
			now := time.Now()
			cooldown := 15 * time.Minute

			d20Mutex.Lock()
			if p, ok := pendingD20[userJID]; ok && now.Before(p.ExpiresAt) {
				remSec := int(time.Until(p.ExpiresAt).Seconds())
				d20Mutex.Unlock()
				return ctx.ReplyQuoted(fmt.Sprintf("🎲 @%s, você já tem um *D20 = %d* travado para o seu próximo crime!\n⏳ Expira em *%dm%02ds* — use `%sassaltar @alvo` ou `%sassaltarbanco` agora!", userPhone, p.Value, remSec/60, remSec%60, ctx.Config.Prefix, ctx.Config.Prefix))
			}
			if last, ok := lastD20RollAt[userJID]; ok && now.Sub(last) < cooldown {
				remSec := int((cooldown - now.Sub(last)).Seconds())
				d20Mutex.Unlock()
				_ = ctx.React("⏳")
				return ctx.ReplyQuoted(fmt.Sprintf("⏳ @%s, seus dados estão recarregando a sorte! Aguarde *%dm%02ds* para rolar outro `/d20`.", userPhone, remSec/60, remSec%60))
			}

			val := rand.Intn(20) + 1
			pendingD20[userJID] = pendingD20Roll{
				Value:     val,
				ExpiresAt: now.Add(5 * time.Minute),
			}
			lastD20RollAt[userJID] = now
			d20Mutex.Unlock()

			var effectMsg string
			switch {
			case val == 20:
				_ = ctx.React("🌟")
				effectMsg = "🌟 *20 NATURAL — ACERTO CRÍTICO!* 🌟\nO universo se alinhou! Seu próximo `/assaltar` ou `/assaltarbanco` vai **furar até escudo**, dar **+50% de saque** e **XP em dobro**!"
			case val == 1:
				_ = ctx.React("💀")
				effectMsg = "💀 *1 NATURAL — FALHA CRÍTICA!* 💀\nQue zica monumental! Seu próximo crime nos próximos 5 minutos vai dar **miseravelmente errado** (multa e cadeia dobradas)!"
			case val >= 15:
				_ = ctx.React("🔥")
				effectMsg = "🔥 *Sorte Alta!* Você ganhou **+15% de chance** no seu próximo `/assaltar` ou `/assaltarbanco`!"
			case val <= 5:
				_ = ctx.React("😬")
				effectMsg = "😬 *Azar Puro!* Você pegou **-15% de chance** no seu próximo `/assaltar` ou `/assaltarbanco`!"
			default:
				_ = ctx.React("🎲")
				effectMsg = "⚖️ *Rolagem Neutra!* Chance normal no seu próximo `/assaltar` ou `/assaltarbanco`."
			}

			return ctx.ReplyQuoted(fmt.Sprintf("🎲 *ROLAGEM DE D20* 🎲\n\n👤 @%s rolou o dado de 20 faces e tirou: *[ %d ]*\n\n%s\n\n⏳ _Válido por 5 minutos para 1 uso em `%sassaltar` ou `%sassaltarbanco`._",
				userPhone, val, effectMsg, ctx.Config.Prefix, ctx.Config.Prefix))
		},
	})

	// Pedra Papel Tesoura
	r.Register(&Command{
		Name:        "ppt",
		Aliases:     []string{"jokenpo", "pedra", "papel", "tesoura"},
		Description: "Jogue Pedra, Papel ou Tesoura contra o bot",
		Category:    "Jogos",
		Handler: func(ctx *Context) error {
			opcoes := []string{"pedra", "papel", "tesoura"}
			emojis := map[string]string{"pedra": "🪨", "papel": "📄", "tesoura": "✂️"}

			userPlay := ""
			if _, ok := emojis[ctx.Command]; ok {
				userPlay = ctx.Command
			} else if len(ctx.Args) > 0 {
				userPlay = strings.ToLower(ctx.Args[0])
			}
			if userPlay == "" {
				return ctx.ReplyQuoted(fmt.Sprintf("⚠️ Escolha sua jogada! Use `%sppt pedra`, `%sppt papel` ou `%sppt tesoura`.", ctx.Config.Prefix, ctx.Config.Prefix, ctx.Config.Prefix))
			}

			if _, ok := emojis[userPlay]; !ok {
				return ctx.ReplyQuoted("⚠️ Jogada inválida! Escolha entre *pedra*, *papel* ou *tesoura*.")
			}

			botPlay := opcoes[rand.Intn(3)]
			_ = ctx.React(emojis[botPlay])

			msg := fmt.Sprintf("Você: %s *%s* vs Bot: %s *%s*\n\n", emojis[userPlay], strings.Title(userPlay), emojis[botPlay], strings.Title(botPlay))
			if userPlay == botPlay {
				msg += "🤝 *Empate!*"
			} else if (userPlay == "pedra" && botPlay == "tesoura") ||
				(userPlay == "papel" && botPlay == "pedra") ||
				(userPlay == "tesoura" && botPlay == "papel") {
				msg += "🎉 *Você venceu!*"
			} else {
				msg += "🤖 *O Bot venceu!*"
			}

			return ctx.ReplyQuoted(msg)
		},
	})

	// Roleta Russa
	r.Register(&Command{
		Name:         "roletarussa",
		Aliases:      []string{"russianroulette", "roletaletal"},
		Description:  "Gira o tambor e puxa o gatilho na roleta russa do grupo",
		Category:     "Jogos",
		RequireGroup: true,
		Handler: func(ctx *Context) error {
			userJID := ctx.EcoKey(ctx.Sender)
			if imprisoned, rem := isUserImprisoned(userJID); imprisoned {
				_ = ctx.React("🚨")
				return ctx.ReplyQuoted(fmt.Sprintf("🚨 *VOCÊ ESTÁ PRESO!* 🔒⛓️\nDetentos não têm permissão para portar armas na cadeia! Restam *%d minuto(s)* de pena.", rem))
			}

			chatID := ctx.Chat.String()
			rouletteMutex.Lock()
			state, exists := rouletteStates[chatID]

			if !exists || state.ChambersLeft <= 0 || time.Since(state.LastAction) > 10*time.Minute {
				state = &RouletteState{
					ChambersLeft: 6,
					BulletPos:    rand.Intn(6),
					LastAction:   time.Now(),
				}
				rouletteStates[chatID] = state
			}
			state.LastAction = time.Now()

			currentChamber := 6 - state.ChambersLeft + 1
			isShot := (state.BulletPos == 0)

			if isShot {
				delete(rouletteStates, chatID)
				rouletteMutex.Unlock()
				_ = ctx.React("💥")
				return ctx.ReplyQuoted(fmt.Sprintf(`💥 *POW!* O revólver disparou na câmara *%d/6*!
Você tomou o tiro e não sobreviveu! ⚰️💀

🛡️ _(Aviso: A remoção de membros do grupo foi desativada por segurança para evitar banimento pelo WhatsApp)_

🔄 *O tambor foi recarregado com 6 novas câmaras.*`, currentChamber))
			}

			state.ChambersLeft--
			state.BulletPos--
			remaining := state.ChambersLeft
			nextChance := 100 / remaining
			rouletteMutex.Unlock()

			_ = ctx.React("😮")
			return ctx.ReplyQuoted(fmt.Sprintf("😮💨 *Click!* Câmara *%d/6* vazia. Você sobreviveu!\n\n🎯 *Restam %d câmara(s)* no tambor.\n⚡ *Risco do próximo tiro:* 1 em %d (~%d%%)!", currentChamber, remaining, remaining, nextChance))
		},
	})

	// Assaltar / Steal (Portado da Iris)
	r.Register(&Command{
		Name:         "assaltar",
		Aliases:      []string{"steal", "furto"},
		Description:  "Tenta roubar moedas de outro membro do grupo (risco de prisão e multa!)",
		Category:     "Jogos",
		RequireGroup: true,
		Handler: func(ctx *Context) error {
			thiefJID := ctx.EcoKey(ctx.Sender)

			// 1. Verifica se o ladrão está preso
			if imprisoned, rem := isUserImprisoned(thiefJID); imprisoned {
				_ = ctx.React("🚨")
				return ctx.ReplyQuoted(fmt.Sprintf("🚨 *VOCÊ ESTÁ PRESO!* 🔒⛓️\nVocê foi detido pela polícia e está na solitária!\nAinda restam *%d minuto(s)* de cadeia antes de poder cometer novos crimes.", rem))
			}

			// 2. Cooldown persistente de 25 minutos no SQLite entre tentativas de roubo
			const stealCooldownSecs int64 = 25 * 60
			if active, remSec := ctx.Storage.IsUnderCooldown(thiefJID, "last_steal", stealCooldownSecs); active {
				_ = ctx.React("⏳")
				return ctx.ReplyQuoted(fmt.Sprintf("⏳ *Acalme os ânimos!* Aguarde mais *%dm%02ds* para tentar outro roubo (a polícia ainda está rondando a área). 🚓", remSec/60, remSec%60))
			}

			// 3. Identifica a vítima
			targets := getTargetJIDs(ctx)
			if len(targets) == 0 {
				return ctx.ReplyQuoted(fmt.Sprintf("⚠️ Mencione o usuário ou responda à mensagem de quem você quer roubar!\nExemplo: `%sroubar @usuario`", ctx.Config.Prefix))
			}

			victimJID := ctx.EcoKey(targets[0])

			// Não pode roubar a si mesmo
			if victimJID == thiefJID {
				return ctx.ReplyQuoted("⚠️ Você tentou roubar a si mesmo e achou um recibo amassado e uma balinha mastigada no próprio bolso...")
			}

			// Não pode roubar o próprio bot
			if ctx.Client != nil && ctx.Client.Store != nil && ctx.Client.Store.ID != nil {
				if targets[0].ToNonAD().String() == ctx.Client.Store.ID.ToNonAD().String() {
					_ = ctx.React("⚡")
					return ctx.ReplyQuoted("⚡ *ZAAAP!* Você tentou meter a mão no cofre do Caipirinha e tomou um choque de 220V do alarme! Ficou com a mão chamuscada e sem nada.")
				}
			}

			// 3.1 Proteção de vítima (30 min de imunidade após ser assaltada)
			if protected, remSec := ctx.Storage.IsUnderCooldown(victimJID, "last_robbed", stealCooldownSecs); protected {
				_ = ctx.React("🛡️")
				return ctx.ReplyQuoted(fmt.Sprintf("🚔 @%s acabou de ser assaltado(a) e está sob escolta policial! Aguarde *%dm%02ds* antes de tentar roubar essa pessoa novamente.", ctx.GetUserPhone(targets[0]), remSec/60, remSec%60))
			}

			// 4. Consulta economia da vítima e do ladrão
			victimEco, err := ctx.Storage.GetUserEconomy(victimJID)
			if err != nil {
				return ctx.ReplyQuoted("❌ Erro ao consultar a vítima no banco de dados.")
			}

			victimPhone := ctx.GetUserPhone(targets[0])
			thiefPhone := ctx.GetUserPhone(ctx.Sender)

			isBankHack := false
			if victimEco.Balance < 50 {
				if victimEco.BankBalance >= 100 {
					isBankHack = true
				} else {
					return ctx.ReplyQuoted(fmt.Sprintf("💸 @%s está mais liso que sabonete molhado! Não tem nem 50 moedas na carteira nem 100 no banco para valer o risco do roubo.", victimPhone))
				}
			} else if victimEco.Balance < 150 && victimEco.BankBalance >= 300 {
				// Anti-isca: deixar 50-149 moedas na carteira não protege mais um cofre cheio no banco
				isBankHack = true
			}

			thiefEco, err := ctx.Storage.GetUserEconomy(thiefJID)
			if err != nil {
				return ctx.ReplyQuoted("❌ Erro ao consultar seus dados de economia.")
			}

			// Registra o timestamp persistente da tentativa no SQLite (e trava contra corrida concorrente)
			stealMutex.Lock()
			if active, remSec := ctx.Storage.IsUnderCooldown(thiefJID, "last_steal", stealCooldownSecs); active {
				stealMutex.Unlock()
				_ = ctx.React("⏳")
				return ctx.ReplyQuoted(fmt.Sprintf("⏳ *Acalme os ânimos!* Aguarde mais *%dm%02ds* para tentar outro roubo. 🚓", remSec/60, remSec%60))
			}
			_ = ctx.Storage.TouchCooldown(thiefJID, "last_steal")
			lastSteal[thiefJID] = time.Now()
			stealMutex.Unlock()

			// Rola ou consome o D20 de RPG
			d20Val, d20PreRolled := consumeOrRollD20(thiefJID)
			d20Banner := formatD20Banner(d20Val, d20PreRolled)

			// 20 NATURAL mira automaticamente no cofre do banco se o banco tiver bem mais que a carteira!
			if d20Val == 20 && !isBankHack && victimEco.BankBalance >= 300 && victimEco.BankBalance > victimEco.Balance*2 {
				isBankHack = true
			}

			// Verifica se o ladrão tem Pé-de-Cabra / Kit Hacker da /loja (+15% chance)
			usedCrowbar := false
			if thiefEco.CrowbarUses > 0 {
				if ok, _ := ctx.Storage.ConsumeShopItem(thiefJID, "crowbar_uses"); ok {
					usedCrowbar = true
					d20Banner += "🪝 *Pé-de-Cabra / Kit Hacker equipado:* +15% de chance!\n\n"
				}
			}

			// Verifica se a vítima é o Top 1 (Magnata do Grupo) -> Alvo de Cabeça a Prêmio!
			victimIsTop1 := isGroupTop1Rich(ctx, victimJID)

			// 1 NATURAL = FALHA CRÍTICA IMEDIATA!
			if d20Val == 1 {
				critFine := int(float64(thiefEco.Balance) * 0.50)
				if critFine < 100 {
					critFine = 100
				}
				if critFine > thiefEco.Balance {
					critFine = thiefEco.Balance
				}
				if critFine > 0 {
					_, _ = ctx.Storage.TransferBalance(thiefJID, victimJID, critFine)
				}
				prisonDuration := 30 * time.Minute
				stealMutex.Lock()
				prisonUntil[thiefJID] = time.Now().Add(prisonDuration)
				stealMutex.Unlock()
				_, _ = ctx.Storage.AddAura(thiefJID, -100)

				_ = ctx.React("💀")
				return ctx.ReplyQuoted(fmt.Sprintf("%s🤡🚔 *DESASTRE TOTAL NO ASSALTO!* 🚔🤡\n\n@%s tentou assaltar @%s, mas tropeçou no próprio cadarço, derrubou a carteira no pé da vítima e ainda deu de cara com a viatura!\n\n💸 *Multa crítica:* %d moedas pagas para @%s!\n🔒 *PENA DOBRADA:* 30 minutos na solitária!\n💀 *-100 de Aura*", d20Banner, thiefPhone, victimPhone, critFine, victimPhone))
			}

			// 4.1 Verifica se a vítima possui Escudo Tático ativo (20 NATURAL fura o escudo!)
			if d20Val != 20 && victimEco.ShieldUntil > time.Now().Unix() {
				shieldRoll := rand.Intn(100) + 1 // 1 a 100
				if shieldRoll <= 80 {
					_ = ctx.React("🛡️")
					shockFine := 50
					if HasRPGClass(victimEco, "seguranca") {
						shockFine = 120 // Classe Segurança: contra-ataque reforçado!
					}
					if thiefEco.Balance < shockFine {
						shockFine = thiefEco.Balance
					}
					if shockFine > 0 {
						_, _ = ctx.Storage.TransferBalance(thiefJID, victimJID, shockFine)
					}
					_, _ = ctx.Storage.AddAura(thiefJID, -20)

					remDuration := time.Until(time.Unix(victimEco.ShieldUntil, 0))
					hours := int(remDuration.Hours())
					mins := int(remDuration.Minutes()) % 60

					targetType := "carteira"
					if isBankHack {
						targetType = "conta bancária"
					}

					return ctx.ReplyQuoted(fmt.Sprintf("%s🛡️⚡ *DEFESA IMPENETRÁVEL! ESCUDO ATIVADO!* ⚡🛡️\n\n@%s tentou invadir a %s de @%s, mas colidiu de frente contra um *Escudo Tático / Firewall Blindado*!\n\n⚡ O escudo repeliu o ataque com uma descarga elétrica de 10.000 Volts!\n💸 @%s tomou um choque violento e deixou cair *%d moedas* para @%s!\n🔒 *Vítima:* Saldo 100%% protegido (escudo ativo por mais %dh %02dm)!\n💀 *-20 de Aura*\n💡 *Dica:* Digite `%sescudo` para ativar a sua proteção também!", d20Banner, thiefPhone, targetType, victimPhone, thiefPhone, shockFine, victimPhone, hours, mins, ctx.Config.Prefix))
				}
			}

			// CENÁRIO A: GOLPE DO PIX / INVASÃO DE CONTA BANCÁRIA (Quando a vítima guarda tudo no cofre do banco)
			if isBankHack {
				chance := 15 + (thiefEco.Level * 1)
				if chance > 30 {
					chance = 30
				}
				if HasRPGClass(thiefEco, "ladrao") {
					chance += 10
					d20Banner += "🥷 *Classe Ladrão:* +10% de chance!\n"
				}
				if usedCrowbar {
					chance += 15
				}
				chance = applyD20ChanceModifier(chance, d20Val, 55)
				roll := rand.Intn(100) + 1

				if d20Val == 20 || roll <= chance {
					var stealAmount int
					if d20Val == 20 {
						// 20 Natural no cofre: 18% a 28% do banco (mín. 180, teto 6.000)
						pct := 0.18 + (rand.Float64() * 0.10)
						stealAmount = int(float64(victimEco.BankBalance) * pct)
						if stealAmount < 180 {
							stealAmount = 180
						}
						if stealAmount > 6000 {
							stealAmount = 6000
						}
					} else {
						// Normal no cofre: 8% a 16% do banco (mín. 80, teto 4.000)
						pct := 0.08 + (rand.Float64() * 0.08)
						stealAmount = int(float64(victimEco.BankBalance) * pct)
						if stealAmount < 80 {
							stealAmount = 80
						}
						if stealAmount > 4000 {
							stealAmount = 4000
						}
					}
					if stealAmount > victimEco.BankBalance {
						stealAmount = victimEco.BankBalance
					}

					actualStolen, err := ctx.Storage.StealBankBalance(victimJID, thiefJID, stealAmount)
					if err != nil {
						return ctx.ReplyQuoted(fmt.Sprintf("❌ Erro ao processar invasão bancária: %v", err))
					}
					_ = ctx.Storage.TouchCooldown(victimJID, "last_robbed")

					xpGain := 35
					auraGain := 40
					if d20Val == 20 {
						xpGain = 70
						auraGain = 100
					}
					bountyNote := ""
					if victimIsTop1 {
						xpGain += 50
						auraGain += 120
						bountyNote = "\n🎯👑 *CABEÇA A PRÊMIO COLETADA! Você derrubou o Magnata #1 do grupo!* (+50 XP | +120 Aura)"
					}
					wantedReward := 0
					if ctx.IsGroup {
						if bAmt, _ := ctx.Storage.ClaimBounty(ctx.Chat.ToNonAD().String(), victimJID); bAmt > 0 {
							wantedReward = bAmt
							_, _ = ctx.Storage.AddBalance(thiefJID, bAmt)
							bountyNote += fmt.Sprintf("\n🤠🎯 *PROCURADO CAPTURADO!* Você resgatou *+%d moedas* do mural de Procurados!", bAmt)
						}
					}
					_, _, _, _ = ctx.Storage.AddXP(thiefJID, xpGain)
					_, _ = ctx.Storage.AddAura(thiefJID, auraGain)
					_ = ctx.React("💳")
					return ctx.ReplyQuoted(fmt.Sprintf("%s💳📱 *GOLPE DO PIX / CONTA BANCÁRIA INVADIDA!* 🕵️‍♂️💸\n\n@%s viu que @%s não tinha nada na carteira e aplicou um *Golpe Hacker / Clone de Chip* direto no cofre do banco!\n\n💸 *Valor drenado do cofre:* *%d moedas*!\n💰 *Seu novo saldo na carteira:* %d moedas\n⭐ *+%d XP* | ✨ *+%d Aura*%s", d20Banner, thiefPhone, victimPhone, actualStolen, thiefEco.Balance+actualStolen+wantedReward, xpGain, auraGain, bountyNote))
				}

				fine := 150
				if thiefEco.Balance < fine {
					fine = thiefEco.Balance
				}
				if fine > 0 {
					_, _ = ctx.Storage.TransferBalance(thiefJID, victimJID, fine)
				}

				prisonDuration := 15 * time.Minute
				stealMutex.Lock()
				prisonUntil[thiefJID] = time.Now().Add(prisonDuration)
				stealMutex.Unlock()
				_, _ = ctx.Storage.AddAura(thiefJID, -25)

				_ = ctx.React("🚨")
				return ctx.ReplyQuoted(fmt.Sprintf("%s🚨📱 *SISTEMA ANTIFRAUDE DO BANCO ACIONADO!* 🚓⛓️\n\n@%s tentou invadir o cofre bancário de @%s, mas o banco detectou a transação fraudulenta e bloqueou o acesso!\n\n🚓 A polícia cibernética rastreou o IP e mandou @%s direto pra tranca por *15 minutos*!\n💸 Multa por tentativa de fraude bancária: *%d moedas* debitadas e pagas para @%s!\n💀 *-25 de Aura*", d20Banner, thiefPhone, victimPhone, thiefPhone, fine, victimPhone))
			}

			// CENÁRIO B: ROUBO COMUM NA CARTEIRA
			chance := 25 + (thiefEco.Level * 1)
			if chance > 45 {
				chance = 45
			}
			if HasRPGClass(thiefEco, "ladrao") {
				chance += 10
				d20Banner += "🥷 *Classe Ladrão:* +10% de chance!\n"
			}
			if usedCrowbar {
				chance += 15
			}
			chance = applyD20ChanceModifier(chance, d20Val, 70)

			roll := rand.Intn(100) + 1 // 1 a 100

			// SUCESSO!
			if d20Val == 20 || roll <= chance {
				var stealAmount int
				isJackpot := (rand.Float64() <= 0.005) // 0.5% de chance raríssima de levar toda a carteira
				if isJackpot {
					stealAmount = victimEco.Balance
				} else if d20Val == 20 {
					// 20 Natural na carteira: 40% a 60% do saldo (mín. 100 moedas)
					minSteal := int(float64(victimEco.Balance) * 0.40)
					maxSteal := int(float64(victimEco.Balance) * 0.60)
					if minSteal < 100 {
						minSteal = 100
					}
					if maxSteal <= minSteal {
						stealAmount = minSteal
					} else {
						stealAmount = minSteal + rand.Intn(maxSteal-minSteal+1)
					}
				} else {
					// Normal na carteira: 18% a 35% do saldo (mín. 35 moedas)
					minSteal := int(float64(victimEco.Balance) * 0.18)
					maxSteal := int(float64(victimEco.Balance) * 0.35)
					if minSteal < 35 {
						minSteal = 35
					}
					if maxSteal <= minSteal {
						stealAmount = minSteal
					} else {
						stealAmount = minSteal + rand.Intn(maxSteal-minSteal+1)
					}
				}
				if stealAmount > victimEco.Balance {
					stealAmount = victimEco.Balance
				}

				_, err = ctx.Storage.TransferBalance(victimJID, thiefJID, stealAmount)
				if err != nil {
					return ctx.ReplyQuoted(fmt.Sprintf("❌ Erro ao transferir moedas do roubo: %v", err))
				}
				_ = ctx.Storage.TouchCooldown(victimJID, "last_robbed")

				xpGain := 25
				auraGain := 30
				if d20Val == 20 {
					xpGain = 50
					auraGain = 100
				}
				bountyNote := ""
				if victimIsTop1 {
					xpGain += 50
					auraGain += 120
					bountyNote = "\n🎯👑 *CABEÇA A PRÊMIO COLETADA! Você derrubou o Magnata #1 do grupo!* (+50 XP | +120 Aura)"
				}
				wantedReward := 0
				if ctx.IsGroup {
					if bAmt, _ := ctx.Storage.ClaimBounty(ctx.Chat.ToNonAD().String(), victimJID); bAmt > 0 {
						wantedReward = bAmt
						_, _ = ctx.Storage.AddBalance(thiefJID, bAmt)
						bountyNote += fmt.Sprintf("\n🤠🎯 *PROCURADO CAPTURADO!* Você resgatou *+%d moedas* do mural de Procurados!", bAmt)
					}
				}
				_, _, _, _ = ctx.Storage.AddXP(thiefJID, xpGain)
				_, _ = ctx.Storage.AddAura(thiefJID, auraGain)

				_ = ctx.React("💰")
				if isJackpot {
					return ctx.ReplyQuoted(fmt.Sprintf("%s🔥👑 *O GOLPE DO SÉCULO!* 👑🔥\n\n@%s aplicou um golpe de mestre e limpou TUDO de @%s!\n💸 *Saque total:* %d moedas!\n💰 *Seu novo saldo:* %d moedas\n⭐ *+%d XP* | ✨ *+%d Aura*%s", d20Banner, thiefPhone, victimPhone, stealAmount, thiefEco.Balance+stealAmount+wantedReward, xpGain, auraGain, bountyNote))
				}

				return ctx.ReplyQuoted(fmt.Sprintf("%s🥷 *ROUBO COM SUCESSO!* 💰\n\n@%s bateu a carteira de @%s sorrateiramente!\n💸 *Valor surrupiado:* %d moedas!\n💰 *Seu novo saldo:* %d moedas\n⭐ *+%d XP* | ✨ *+%d Aura*%s", d20Banner, thiefPhone, victimPhone, stealAmount, thiefEco.Balance+stealAmount+wantedReward, xpGain, auraGain, bountyNote))
			}

			// FRACASSO: POLÍCIA FLAGROU!
			fine := int(float64(thiefEco.Balance) * 0.25)
			if fine < 50 {
				fine = 50
			}
			if rand.Float64() <= 0.01 && thiefEco.Balance > 0 {
				fine = thiefEco.Balance
			}
			_, _ = ctx.Storage.AddAura(thiefJID, -20)

			// Se tiver saldo para pagar a fiança/indenização para a vítima
			if thiefEco.Balance >= fine {
				_, err = ctx.Storage.TransferBalance(thiefJID, victimJID, fine)
				if err != nil {
					return ctx.ReplyQuoted(fmt.Sprintf("❌ Erro ao pagar indenização: %v", err))
				}

				_ = ctx.React("🚨")
				return ctx.ReplyQuoted(fmt.Sprintf("%s🚨 *A POLÍCIA TE PEGOU NO FLAGRA!* 🚓\n\n@%s tentou assaltar @%s, mas a sirene tocou e a polícia cercou tudo!\n💸 Você foi obrigado a pagar *%d moedas* de indenização para a vítima!\n💰 *Saldo restante:* %d moedas\n💀 *-20 de Aura*", d20Banner, thiefPhone, victimPhone, fine, thiefEco.Balance-fine))
			}

			// Não tem moedas para pagar a fiança: vai para a CADEIA por 15 minutos!
			prisonDuration := 15 * time.Minute
			stealMutex.Lock()
			prisonUntil[thiefJID] = time.Now().Add(prisonDuration)
			stealMutex.Unlock()

			_ = ctx.React("⛓️")
			return ctx.ReplyQuoted(fmt.Sprintf("%s🚨 *PRESO EM FLAGRANTE!* 🚓⛓️\n\n@%s tentou roubar @%s, a polícia pegou e como você não tinha moedas para pagar a fiança (%d moedas), foi direto pro xilindró!\n\n🔒 *PENA:* 15 minutos na solitária sem poder jogar ou roubar!\n💀 *-20 de Aura*", d20Banner, thiefPhone, victimPhone, fine))
		},
	})
}
