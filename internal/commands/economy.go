package commands

import (
	"context"
	"fmt"
	"math/rand"
	"strconv"
	"strings"
	"time"

	"caipirinha/internal/storage"

	"go.mau.fi/whatsmeow/types"
)

// GetMilitaryRank returns the military rank title and insignia based on level (Aleatory 3.5 inspired)
func GetMilitaryRank(level int) string {
	switch {
	case level < 1:
		return "🥉 Aspirante"
	case level == 1:
		return "🔰 Recruta"
	case level == 2:
		return "🪖 Soldado"
	case level == 3:
		return "🎗️ Cabo"
	case level == 4:
		return "🎖️ 3º Sargento"
	case level == 5:
		return "🎖️ 2º Sargento"
	case level == 6:
		return "🎖️ 1º Sargento"
	case level == 7:
		return "⭐ Subtenente"
	case level == 8:
		return "🌟 2º Tenente"
	case level == 9:
		return "🌟 1º Tenente"
	case level == 10:
		return "⚔️ Capitão"
	case level <= 12:
		return "🛡️ Major"
	case level <= 14:
		return "🦅 Tenente-Coronel"
	case level <= 16:
		return "👑 Coronel"
	case level <= 18:
		return "⚡ General de Brigada"
	case level <= 20:
		return "🌟 General de Exército"
	default:
		return "⚜️ Marechal"
	}
}

func RegisterEconomyCommands(r *Registry) {
	// Patentes militares
	r.Register(&Command{
		Name:        "patente",
		Aliases:     []string{"patentes", "hierarquia", "posto"},
		Description: "Mostra sua patente militar atual e o quadro geral do exército",
		Category:    "Economia & RPG",
		Handler: func(ctx *Context) error {
			targetJID := ctx.EcoKey(ctx.Sender)
			targetName := ctx.GetUserPhone(ctx.Sender)

			targets := getTargetJIDs(ctx)
			if len(targets) > 0 {
				targetJID = ctx.EcoKey(targets[0])
				targetName = ctx.GetUserPhone(targets[0])
			}

			data, err := ctx.Storage.GetUserEconomy(targetJID)
			if err != nil {
				return ctx.ReplyQuoted(fmt.Sprintf("❌ Erro ao consultar patente: %v", err))
			}

			_ = ctx.React("🎖️")
			totalWealth := data.Balance + data.BankBalance
			rank := GetMilitaryRank(data.Level)

			shieldDesc := fmt.Sprintf("⚠️ _(vulnerável a /assaltar - use %sescudo)_", ctx.Config.Prefix)
			if data.ShieldUntil > time.Now().Unix() {
				remDuration := time.Until(time.Unix(data.ShieldUntil, 0))
				shieldDesc = fmt.Sprintf("🛡️ _(Protegido por Escudo por %dh%02dm)_", int(remDuration.Hours()), int(remDuration.Minutes())%60)
			}

			msg := fmt.Sprintf("💳 *BANCO CAIPIRINHA*\n" +
				"👤 *Titular:* @%s\n" +
				"🎖️ *Patente:* %s (Nível %d)\n\n" +
				"💵 *SALDO DISPONÍVEL*\n" +
				"├ 👛 Carteira: *%d moedas* %s\n" +
				"├ 🏦 Cofre do Banco: *%d moedas* 🛡️ _(100%% seguro)_\n" +
				"├ 💎 Patrimônio Total: *%d moedas*\n" +
				"└ ⭐ Experiência: *%d XP*\n" +
				"\n──────────────────\n" +
				"🎯 *AÇÕES FINANCEIRAS:*\n" +
				"• Proteger carteira: `%sescudo`\n" +
				"• Guardar no cofre: `%sguardar [quantia|tudo]`\n" +
				"• Sacar moedas: `%ssacar [quantia|tudo]`\n" +
				"• Fazer transferência: `%spix @usuario quantia`\n" +
				"• Garimpar riquezas: `%sminerar`",
				targetName, rank, data.Level, data.Balance, shieldDesc, data.BankBalance, totalWealth, data.XP,
				ctx.Config.Prefix, ctx.Config.Prefix, ctx.Config.Prefix, ctx.Config.Prefix, ctx.Config.Prefix)
			return ctx.ReplyQuoted(msg)
		},
	})

	// Minerar (Mineração com gemas raras e XP)
	r.Register(&Command{
		Name:         "minerar",
		Aliases:      []string{"mine", "mineracao", "garimpar"},
		Description:  "Minera recursos, minérios raros, moedas e ganha XP",
		Category:     "Economia & RPG",
		RequireGroup: true,
		Handler: func(ctx *Context) error {
			userJID := ctx.EcoKey(ctx.Sender)
			cooldownSecs := int64(1200) // 20 minutos de recarga

			allowed, rem, err := ctx.Storage.AttemptMine(userJID, cooldownSecs)
			if err != nil {
				return ctx.ReplyQuoted(fmt.Sprintf("❌ Erro ao acessar mina: %v", err))
			}

			if !allowed {
				_ = ctx.React("⏳")
				mins := rem / 60
				secs := rem % 60
				return ctx.ReplyQuoted(fmt.Sprintf("⛏️ @%s, seus braços e picareta estão exaustos!\nDescanse e tente minerar novamente em *%dm %ds*.", ctx.GetUserPhone(ctx.Sender), mins, secs))
			}

			_ = ctx.React("⛏️")

			eco, _ := ctx.Storage.GetUserEconomy(userJID)
			pickaxeLvl := 1
			if eco != nil && eco.PickaxeLevel > 0 {
				pickaxeLvl = eco.PickaxeLevel
			}
			pickaxe := GetPickaxeTier(pickaxeLvl)

			roll := rand.Intn(100) + pickaxe.LuckBonus
			if roll > 99 {
				roll = 99
			}
			var rewardCoins int
			var rewardXP int
			var resultMsg string

			switch {
			case roll < 15: // azar (reduz com sorte da picareta)
				rewardXP = 5
				resultMsg = "💥 Sua picareta bateu numa pedra vulcânica dura e entortou! Você encontrou apenas um pouco de cascalho."
			case roll < 55: // comum
				rewardCoins = rand.Intn(26) + 10 // 10..35
				rewardXP = 10
				resultMsg = "🪨 Você escavou e encontrou carvão e ferro bruto!"
			case roll < 85: // bom
				rewardCoins = rand.Intn(51) + 35 // 35..85
				rewardXP = 25
				resultMsg = "✨ Brilhou forte! Você encontrou uma pepita de *OURO* puro!"
			case roll < 97: // raro
				rewardCoins = rand.Intn(101) + 80 // 80..180
				rewardXP = 55
				resultMsg = "💎 *DEPÓSITO DE DIAMANTE!* Você encontrou um diamante bruto reluzente!"
			default: // lendário
				rewardCoins = rand.Intn(241) + 180 // 180..420
				rewardXP = 120
				resultMsg = "🔮 *ARTEFATO ANCESTRAL LENDÁRIO!* Você desenterrou uma relíquia mística banhada em platina!"
			}

			// Aplica multiplicador da picareta + bônus de classe Minerador (+15%)
			totalMult := pickaxe.Multiplier
			minerBonusTag := ""
			if HasRPGClass(eco, "minerador") {
				totalMult *= 1.15
				minerBonusTag = " + ⛏️ Classe Minerador (+15%)"
			}
			if rewardCoins > 0 {
				rewardCoins = int(float64(rewardCoins) * totalMult)
			}
			rewardXP = int(float64(rewardXP) * totalMult)

			// Aplica Evento de Fim de Semana (2x)
			rewardCoins, rewardXP, isWeekend := ApplyWeekendBonus(rewardCoins, rewardXP)

			auditNote := ""
			if ctx.Storage.IsFarmBanned(userJID, "minerar") {
				rewardCoins = 0
				rewardXP = 0
				auditNote = "\n⚖️ *Conta sob auditoria da Receita Federal (uso de bot/automação):* ganhos zerados!"
			} else if rewardCoins > 0 || rewardXP > 0 {
				if held, blitzMsg := CheckAntiFarmBlitz(ctx, userJID, ctx.GetUserPhone(ctx.Sender), "minerar", rewardCoins, rewardXP); held {
					return ctx.ReplyQuoted(blitzMsg)
				}
			}

			if rewardCoins > 0 {
				_, _ = ctx.Storage.AddBalance(userJID, rewardCoins)
			}
			newXP, newLevel, leveledUp, _ := ctx.Storage.AddXP(userJID, rewardXP)

			eventTag := ""
			if isWeekend && auditNote == "" {
				eventTag = "\n🔥 *Evento Fim de Semana (2x Moedas & XP) ativo!*"
			}

			msg := fmt.Sprintf("⛏️ *MINERAÇÃO CAIPIRINHA* ⛏️\n\n👤 Minerador: @%s\n🛠️ Ferramenta: %s *%s* (Nv.%d • %.2fx%s)\n%s%s%s\n\n⭐ Ganho: +%d XP",
				ctx.GetUserPhone(ctx.Sender), pickaxe.Emoji, pickaxe.Name, pickaxe.Level, pickaxe.Multiplier, minerBonusTag, resultMsg, eventTag, auditNote, rewardXP)

			if rewardCoins > 0 {
				msg += fmt.Sprintf(" | +%d Moedas 💰", rewardCoins)
			}

			if leveledUp {
				newRank := GetMilitaryRank(newLevel)
				msg += fmt.Sprintf("\n\n🎉 *UPGRADE DE NÍVEL!* Você atingiu o Nível *%d* (%d XP) e foi promovido a *%s*! 🪖", newLevel, newXP, newRank)
			}

			return ctx.ReplyQuoted(msg)
		},
	})

	// Saldo / Bank / Carteira
	r.Register(&Command{
		Name:        "saldo",
		Aliases:     []string{"bank", "banco", "carteira", "coins"},
		Description: "Consulta seu saldo de moedas e nível atual",
		Category:    "Economia & RPG",
		Handler: func(ctx *Context) error {
			targetJID := ctx.EcoKey(ctx.Sender)
			targetName := ctx.GetUserPhone(ctx.Sender)

			targets := getTargetJIDs(ctx)
			if len(targets) > 0 {
				targetJID = ctx.EcoKey(targets[0])
				targetName = ctx.GetUserPhone(targets[0])
			}

			data, err := ctx.Storage.GetUserEconomy(targetJID)
			if err != nil {
				return ctx.ReplyQuoted(fmt.Sprintf("❌ Erro ao consultar banco de dados: %v", err))
			}

			_ = ctx.React("💰")
			rank := GetMilitaryRank(data.Level)
			pickaxe := GetPickaxeTier(data.PickaxeLevel)
			totalWealth := data.Balance + data.BankBalance
			extraHeader := ""
			if data.CustomTitle != "" {
				extraHeader += fmt.Sprintf("🏷️ *Título:* «%s»\n", data.CustomTitle)
			}
			for _, b := range getGroupTop1Badges(ctx, targetJID) {
				extraHeader += fmt.Sprintf("%s\n", b)
			}
			if ctx.IsGroup {
				if medals := FormatUserMedals(ctx.Storage, ctx.Chat.ToNonAD().String(), targetJID); medals != "" {
					extraHeader += fmt.Sprintf("🏆 *Medalhas (Hall):* %s\n", medals)
				}
			}
			msg := fmt.Sprintf("💳 *BANCO CAIPIRINHA*\n"+
				"👤 *Titular:* @%s\n"+
				"%s"+
				"🎖️ *Patente:* %s (Nível %d)\n"+
				"🎭 *Classe:* %s\n"+
				"✨ *Aura:* %d (%s)\n"+
				"⛏️ *Picareta:* %s %s (Nv.%d • %.2fx)\n\n"+
				"💵 *SALDO ATUAL*\n"+
				"├ 👛 Carteira: *%d moedas*\n"+
				"├ 🏦 Cofre do Banco: *%d moedas*\n"+
				"├ 💎 Patrimônio Total: *%d moedas*\n"+
				"└ ⭐ Experiência: *%d XP*\n"+
				"\n──────────────────\n"+
				"🎯 *ATALHOS:*\n"+
				"• `%sguardar` / `%ssacar`\n"+
				"• `%sdaily` • `%spicareta`\n"+
				"• `%sclasse` • `%sloja`\n"+
				"• `%sevento` • `%shall`",
				targetName, extraHeader, rank, data.Level, FormatRPGClass(data.RPGClass), data.Aura, GetAuraRank(data.Aura),
				pickaxe.Emoji, pickaxe.Name, pickaxe.Level, pickaxe.Multiplier,
				data.Balance, data.BankBalance, totalWealth, data.XP,
				ctx.Config.Prefix, ctx.Config.Prefix, ctx.Config.Prefix, ctx.Config.Prefix, ctx.Config.Prefix, ctx.Config.Prefix, ctx.Config.Prefix, ctx.Config.Prefix)
			return ctx.ReplyQuoted(msg)
		},
	})

	// Daily / Diário
	r.Register(&Command{
		Name:         "daily",
		Aliases:      []string{"diario", "recompensa"},
		Description:  "Resgata sua recompensa diária de 250 moedas (2x nos fins de semana)",
		Category:     "Economia & RPG",
		RequireGroup: true,
		Handler: func(ctx *Context) error {
			userJID := ctx.EcoKey(ctx.Sender)
			bonus := 250
			isTop1 := isGroupTop1Rich(ctx, userJID)
			if isTop1 {
				bonus += 125
			}
			bonus, _, isWeekend := ApplyWeekendBonus(bonus, 0)
			success, newBal, err := ctx.Storage.ClaimDaily(userJID, bonus)
			if err != nil {
				return ctx.ReplyQuoted(fmt.Sprintf("❌ Erro ao resgatar recompensa diária: %v", err))
			}

			if !success {
				_ = ctx.React("⏳")
				return ctx.ReplyQuoted(fmt.Sprintf("⏳ @%s, você já resgatou sua recompensa de hoje! Volte amanhã (após 00h horário de Cuiabá) para pegar mais moedas.\n💰 Saldo atual: *%d moedas*", ctx.GetUserPhone(ctx.Sender), newBal))
			}

			_ = ctx.React("🎁")
			extraNote := ""
			if isTop1 {
				extraNote += "\n👑 *Dividendos de Magnata (#1 do Grupo):* +125 moedas base inclusas!"
			}
			if isWeekend {
				extraNote += "\n🔥 *Evento Fim de Semana (2x):* Recompensa dobrada!"
			}
			return ctx.ReplyQuoted(fmt.Sprintf("🎁 *RECOMPENSA DIÁRIA RESGATADA!*\n\nVocê recebeu *+%d moedas*!%s\n💰 Novo saldo: *%d moedas*", bonus, extraNote, newBal))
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
				if strings.HasPrefix(arg, "@") {
					continue
				}
				if len(targets) > 0 && (arg == targets[0].User || strings.Contains(arg, targets[0].User)) {
					continue
				}
				if val, err := strconv.Atoi(arg); err == nil && val > 0 {
					amount = val
					break
				}
			}

			if amount <= 0 {
				return ctx.ReplyQuoted(fmt.Sprintf("⚠️ Informe uma quantia válida de moedas para transferir! Exemplo: `%spix @usuario 50`", ctx.Config.Prefix))
			}

			fromJID := ctx.EcoKey(ctx.Sender)
			toJID := ctx.EcoKey(targets[0])

			if fromJID == toJID {
				return ctx.ReplyQuoted("⚠️ Você não pode fazer um Pix para si mesmo!")
			}

			remaining, err := ctx.Storage.TransferBalance(fromJID, toJID, amount)
			if err != nil {
				return ctx.ReplyQuoted(fmt.Sprintf("❌ Falha na transferência: %v", err))
			}

			_ = ctx.React("💸")
			return ctx.ReplyQuoted(fmt.Sprintf("💸 *PIX REALIZADO COM SUCESSO!*\n\nDe: @%s\nPara: @%s\nValor: *%d moedas*\n\nSeu novo saldo: *%d moedas*",
				ctx.GetUserPhone(ctx.Sender), ctx.GetUserPhone(targets[0]), amount, remaining))
		},
	})

	// Level / Nível / Elo
	r.Register(&Command{
		Name:        "level",
		Aliases:     []string{"nivel", "xp", "rankcard", "elo", "patente"},
		Description: "Exibe o nível de experiência e patente (seu ou de um membro mencionado)",
		Category:    "Economia & RPG",
		Handler: func(ctx *Context) error {
			target := ctx.Sender
			if targets := getTargetJIDs(ctx); len(targets) > 0 {
				target = targets[0]
			}
			userJID := ctx.EcoKey(target)
			u, err := ctx.Storage.GetUserEconomy(userJID)
			if err != nil {
				return ctx.ReplyQuoted(fmt.Sprintf("❌ Erro ao consultar perfil: %v", err))
			}

			_ = ctx.React("⭐")
			rank := GetMilitaryRank(u.Level)
			extraHeader := ""
			if u.CustomTitle != "" {
				extraHeader += fmt.Sprintf("🏷️ Título: *«%s»*\n", u.CustomTitle)
			}
			for _, b := range getGroupTop1Badges(ctx, userJID) {
				extraHeader += fmt.Sprintf("%s\n", b)
			}
			msg := fmt.Sprintf("🌟 *PERFIL MILITAR RPG* 🌟\n\n"+
				"👤 Soldado: @%s\n"+
				"%s"+
				"🎖️ Patente: *%s*\n"+
				"⭐ Nível: *%d*\n"+
				"✨ Experiência (XP): *%d*\n"+
				"⚡ Aura: *%d* (%s)\n"+
				"💰 Patrimônio: *%d moedas* (Carteira: %d | Cofre: %d)\n\n"+
				"_Use `%sminerar`, `%sd20` e `%sloja` para subir de patente e aura!_",
				ctx.GetUserPhone(target), extraHeader, rank, u.Level, u.XP, u.Aura, GetAuraRank(u.Aura),
				u.Balance+u.BankBalance, u.Balance, u.BankBalance, ctx.Config.Prefix, ctx.Config.Prefix, ctx.Config.Prefix)
			return ctx.ReplyQuoted(msg)
		},
	})

	// Ranking / Top
	r.Register(&Command{
		Name:        "rank",
		Aliases:     []string{"ranking", "top", "placar"},
		Description: "Exibe os usuários mais ricos ou com maior nível do grupo",
		Category:    "Economia & RPG",
		Handler: func(ctx *Context) error {
			mode := "coins"
			isGlobal := false
			for _, arg := range ctx.Args {
				low := strings.ToLower(arg)
				if low == "level" || low == "nivel" || low == "xp" || low == "elo" {
					mode = "level"
				} else if low == "aura" || low == "auras" {
					mode = "aura"
				} else if (low == "global" || low == "geral") && ctx.IsOwner {
					isGlobal = true
				}
			}

			if !ctx.IsGroup && !ctx.IsOwner && ctx.Client != nil {
				return ctx.ReplyQuoted("⚠️ Use `/rank` dentro de um grupo para ver o ranking dos membros daquele grupo.")
			}

			// When invoked inside a group, scope ranking strictly to this group's isolated EcoKey prefix
			groupKey := ctx.Chat.ToNonAD().String()
			scopedToGroup := ctx.IsGroup && !isGlobal && groupKey != ""

			formatRankUser := func(rawEcoKey string) (display string, canonicalKey string) {
				rawJID := ExtractUserJID(rawEcoKey)
				parsed, _ := types.ParseJID(rawJID)
				num := ctx.GetUserPhone(parsed)
				if num == "" {
					num = strings.Split(rawJID, "@")[0]
				}
				if parsed.Server == "lid" && num == parsed.User {
					if len(num) > 5 {
						return fmt.Sprintf("Jogador #%s", num[len(num)-5:]), num
					}
					return fmt.Sprintf("Jogador #%s", num), num
				}
				return "@" + num, num
			}

			scopeLabel := "DO BOT"
			if scopedToGroup {
				scopeLabel = "DO GRUPO"
			}

			_ = ctx.React("🏆")
			if mode == "aura" {
				var top []storage.UserRank
				var err error
				if scopedToGroup {
					top, err = ctx.Storage.GetTopAuraByGroup(groupKey, 25)
				} else {
					top, err = ctx.Storage.GetTopAura(20)
				}
				if err != nil {
					return ctx.ReplyQuoted(fmt.Sprintf("❌ Erro ao buscar ranking de Aura: %v", err))
				}
				var lines []string
				lines = append(lines, fmt.Sprintf("✨ *TOP 10 AURA %s* ✨\n", scopeLabel))
				seenUser := make(map[string]bool)
				pos := 0
				for _, r := range top {
					disp, key := formatRankUser(r.JID)
					if seenUser[key] {
						continue
					}
					seenUser[key] = true
					pos++
					lines = append(lines, fmt.Sprintf("%dº. %s — *%d Aura* (%s)", pos, disp, r.Aura, GetAuraRank(r.Aura)))
					if pos >= 10 {
						break
					}
				}
				if pos == 0 {
					return ctx.ReplyQuoted("📊 Ainda não há jogadores registrados no ranking de Aura deste grupo!")
				}
				return ctx.ReplyQuoted(strings.Join(lines, "\n"))
			}
			if mode == "level" {
				var top []storage.UserRank
				var err error
				if scopedToGroup {
					top, err = ctx.Storage.GetTopLevelByGroup(groupKey, 25)
				} else {
					top, err = ctx.Storage.GetTopLevel(20)
				}
				if err != nil {
					return ctx.ReplyQuoted(fmt.Sprintf("❌ Erro ao buscar ranking: %v", err))
				}
				var lines []string
				lines = append(lines, fmt.Sprintf("🏆 *TOP 10 NÍVEIS %s* 🏆\n", scopeLabel))
				seenUser := make(map[string]bool)
				pos := 0
				for _, r := range top {
					disp, key := formatRankUser(r.JID)
					if seenUser[key] {
						continue
					}
					seenUser[key] = true
					pos++
					lines = append(lines, fmt.Sprintf("%dº. %s - Nível %d (%d XP) • %s", pos, disp, r.Level, r.XP, GetMilitaryRank(r.Level)))
					if pos >= 10 {
						break
					}
				}
				if pos == 0 {
					return ctx.ReplyQuoted("📊 Ainda não há jogadores registrados no ranking deste grupo!")
				}
				return ctx.ReplyQuoted(strings.Join(lines, "\n"))
			}

			var top []storage.UserRank
			var err error
			if scopedToGroup {
				top, err = ctx.Storage.GetTopBalanceByGroup(groupKey, 25)
			} else {
				top, err = ctx.Storage.GetTopBalance(20)
			}
			if err != nil {
				return ctx.ReplyQuoted(fmt.Sprintf("❌ Erro ao buscar ranking: %v", err))
			}
			var lines []string
			lines = append(lines, fmt.Sprintf("🏆 *TOP 10 MAIS RICOS %s* 🏆\n", scopeLabel))
			seenUser := make(map[string]bool)
			pos := 0
			for _, r := range top {
				disp, key := formatRankUser(r.JID)
				if seenUser[key] {
					continue
				}
				seenUser[key] = true
				pos++
				lines = append(lines, fmt.Sprintf("%dº. %s - %d moedas (Nível %d)", pos, disp, r.Balance, r.Level))
				if pos >= 10 {
					break
				}
			}
			if pos == 0 {
				return ctx.ReplyQuoted("📊 Ainda não há jogadores registrados no ranking deste grupo!")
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
				info.GroupName.Name, ctx.GetUserPhone(winner))
			if prize != "" {
				msg += fmt.Sprintf("\n🎁 Prêmio: *%s*", prize)
			}

			return ctx.ReplyQuoted(msg)
		},
	})
	// Guardar / Depositar no Banco
	r.Register(&Command{
		Name:         "guardar",
		Aliases:      []string{"depositar", "deposito", "save"},
		Description:  "Guarda moedas da carteira no cofre do banco (imunes ao comando /assaltar)",
		Category:     "Economia & RPG",
		RequireGroup: true,
		Handler: func(ctx *Context) error {
			if len(ctx.Args) == 0 {
				return ctx.ReplyQuoted(fmt.Sprintf("🏦 Uso correto: `%sguardar [quantia|tudo]`\nExemplo: `%sguardar 500` ou `%sguardar tudo`", ctx.Config.Prefix, ctx.Config.Prefix, ctx.Config.Prefix))
			}

			userJID := ctx.EcoKey(ctx.Sender)
			userEco, err := ctx.Storage.GetUserEconomy(userJID)
			if err != nil {
				return ctx.ReplyQuoted(fmt.Sprintf("❌ Erro ao acessar sua conta: %v", err))
			}

			arg := strings.ToLower(ctx.Args[0])
			amount := 0
			if arg == "tudo" || arg == "all" || arg == "total" {
				amount = userEco.Balance
			} else {
				parsed, err := strconv.Atoi(arg)
				if err != nil || parsed <= 0 {
					return ctx.ReplyQuoted("⚠️ Informe uma quantia válida e positiva para depositar.")
				}
				amount = parsed
			}

			if amount <= 0 {
				return ctx.ReplyQuoted("⚠️ Você não possui moedas na carteira para guardar!")
			}
			if userEco.Balance < amount {
				return ctx.ReplyQuoted(fmt.Sprintf("💸 Saldo insuficiente na carteira! Você tem *%d moedas*.", userEco.Balance))
			}

			// Taxa bancária de 3% (IOF) para o Cofre do Banco Central do grupo
			tax := 0
			if amount >= 50 {
				tax = int(float64(amount) * 0.03)
				if tax < 1 {
					tax = 1
				}
			}
			netDeposit := amount - tax

			newWallet, newBank, err := ctx.Storage.DepositBank(userJID, netDeposit)
			if err != nil {
				return ctx.ReplyQuoted(fmt.Sprintf("❌ Falha no depósito: %v", err))
			}
			if tax > 0 {
				newWallet, _ = ctx.Storage.AddBalance(userJID, -tax)
				if ctx.IsGroup {
					_, _ = ctx.Storage.AddToBankVault(ctx.Chat.ToNonAD().String(), tax)
				}
			}

			_ = ctx.React("🏦")
			taxNote := ""
			if tax > 0 {
				taxNote = fmt.Sprintf("🏛️ Taxa bancária (3%% → Banco Central): *-%d moedas*\n", tax)
			}
			return ctx.ReplyQuoted(fmt.Sprintf("🏦 *DEPÓSITO REALIZADO!*\n\n"+
				"Você guardou *%d moedas* líquidas no banco!\n"+
				"%s\n"+
				"├ 👛 Carteira: *%d moedas*\n"+
				"└ 🏦 Cofre Pessoal: *%d moedas*\n"+
				"_(Contas ≥ 1.000 pagam 2%%/dia de manutenção pro `/cofre`)_",
				netDeposit, taxNote, newWallet, newBank))
		},
	})

	// Sacar do Banco
	r.Register(&Command{
		Name:         "sacar",
		Aliases:      []string{"retirar", "saque"},
		Description:  "Retira moedas do cofre do banco de volta para a carteira",
		Category:     "Economia & RPG",
		RequireGroup: true,
		Handler: func(ctx *Context) error {
			if len(ctx.Args) == 0 {
				return ctx.ReplyQuoted(fmt.Sprintf("💸 Uso correto: `%ssacar [quantia|tudo]`\nExemplo: `%ssacar 300` ou `%ssacar tudo`", ctx.Config.Prefix, ctx.Config.Prefix, ctx.Config.Prefix))
			}

			userJID := ctx.EcoKey(ctx.Sender)
			userEco, err := ctx.Storage.GetUserEconomy(userJID)
			if err != nil {
				return ctx.ReplyQuoted(fmt.Sprintf("❌ Erro ao acessar sua conta: %v", err))
			}

			arg := strings.ToLower(ctx.Args[0])
			amount := 0
			if arg == "tudo" || arg == "all" || arg == "total" {
				amount = userEco.BankBalance
			} else {
				parsed, err := strconv.Atoi(arg)
				if err != nil || parsed <= 0 {
					return ctx.ReplyQuoted("⚠️ Informe uma quantia válida e positiva para sacar.")
				}
				amount = parsed
			}

			if amount <= 0 {
				return ctx.ReplyQuoted("⚠️ Você não possui moedas guardadas no banco para sacar!")
			}

			newWallet, newBank, err := ctx.Storage.WithdrawBank(userJID, amount)
			if err != nil {
				return ctx.ReplyQuoted(fmt.Sprintf("❌ Falha no saque: %v", err))
			}

			// Taxa bancária de 3% (IOF) para o Cofre do Banco Central do grupo
			tax := 0
			if amount >= 50 {
				tax = int(float64(amount) * 0.03)
				if tax < 1 {
					tax = 1
				}
			}
			netWithdraw := amount - tax
			if tax > 0 {
				newWallet, _ = ctx.Storage.AddBalance(userJID, -tax)
				if ctx.IsGroup {
					_, _ = ctx.Storage.AddToBankVault(ctx.Chat.ToNonAD().String(), tax)
				}
			}

			_ = ctx.React("💸")
			taxNote := ""
			if tax > 0 {
				taxNote = fmt.Sprintf("🏛️ Taxa bancária (3%% → Banco Central): *-%d moedas*\n", tax)
			}
			return ctx.ReplyQuoted(fmt.Sprintf("💸 *SAQUE REALIZADO!*\n\n"+
				"Você sacou *%d moedas* líquidas para sua carteira.\n"+
				"%s\n"+
				"├ 👛 Carteira: *%d moedas*\n"+
				"└ 🏦 Cofre Pessoal: *%d moedas*",
				netWithdraw, taxNote, newWallet, newBank))
		},
	})

	// Cofre do Banco Central & Sistema Tributário do Grupo
	r.Register(&Command{
		Name:         "cofre",
		Aliases:      []string{"bancocentral", "tesouro", "imposto", "impostos"},
		Description:  "Mostra o Cofre do Banco Central do grupo, regras tributárias e os Top 3 depositantes na mira",
		Category:     "Economia & RPG",
		RequireGroup: true,
		Handler: func(ctx *Context) error {
			groupJID := ctx.Chat.ToNonAD().String()
			vault := ctx.Storage.GetBankVault(groupJID)
			top, _ := ctx.Storage.GetTopBankDepositors(groupJID, 1000, 3)

			var sb strings.Builder
			sb.WriteString("🏛️ *BANCO CENTRAL DO GRUPO*\n")
			sb.WriteString("──────────────────\n")
			sb.WriteString(fmt.Sprintf("💰 *Cofre Acumulado:* *%d moedas*\n\n", vault))
			sb.WriteString("📊 *SISTEMA TRIBUTÁRIO:*\n")
			sb.WriteString("• *3%% IOF* em `/depositar` e `/sacar`\n")
			sb.WriteString("• *2%%/dia* manutenção em contas ≥ 1.000\n")
			sb.WriteString("• Fianças e C4 também vão pro cofre!\n\n")
			sb.WriteString("🎯 *TOP 3 DEPOSITANTES NA MIRA:*\n")
			if len(top) == 0 {
				sb.WriteString("└ _Nenhuma conta com ≥ 1.000 moedas_\n")
			} else {
				medals := []string{"🥇", "🥈", "🥉"}
				for i, u := range top {
					phone := strings.Split(ExtractUserJID(u.JID), "@")[0]
					sb.WriteString(fmt.Sprintf("%s @%s — 🏦 *%d moedas*\n", medals[i], phone, u.BankBalance))
				}
			}
			sb.WriteString("──────────────────\n")
			sb.WriteString(fmt.Sprintf("💥 `%sassaltarbanco` ou `%squadrilha` rouba o cofre + drena os Top 3!", ctx.Config.Prefix, ctx.Config.Prefix))
			_ = ctx.React("🏛️")
			return ctx.ReplyQuoted(sb.String())
		},
	})

	// Multar / Confiscar saldo de infrator (Exclusivo do Dono — valor vai pro Cofre do Banco Central)
	r.Register(&Command{
		Name:         "multar",
		Aliases:      []string{"multa", "receita", "confiscar"},
		Description:  "Aplica multa/confisco da Receita Federal a um membro e envia o valor ao Cofre do Banco Central (Dono)",
		Category:     "Owner",
		RequireGroup: true,
		RequireOwner: true,
		Handler: func(ctx *Context) error {
			targets := getTargetJIDs(ctx)
			if len(targets) == 0 || len(ctx.Args) < 2 {
				return ctx.ReplyQuoted(fmt.Sprintf("⚖️ Uso: `%smultar @usuario <valor|tudo> [motivo]`\nEx.: `%smultar @usuario 5000 Uso de bot/automação`", ctx.Config.Prefix, ctx.Config.Prefix))
			}

			targetKey := ctx.EcoKey(targets[0])
			targetPhone := ctx.GetUserPhone(targets[0])
			groupJID := ctx.Chat.ToNonAD().String()

			all := false
			amount := 0
			motivoStart := 2
			for i, a := range ctx.Args {
				if strings.HasPrefix(a, "@") || a == targets[0].User {
					continue
				}
				low := strings.ToLower(a)
				if low == "tudo" || low == "all" {
					all = true
					motivoStart = i + 1
					break
				}
				if v, err := strconv.Atoi(a); err == nil && v > 0 {
					amount = v
					motivoStart = i + 1
					break
				}
			}
			if !all && amount <= 0 {
				return ctx.ReplyQuoted("⚠️ Informe um valor válido ou `tudo` para confiscar!")
			}

			motivo := "Irregularidade fiscal / uso de automação"
			if motivoStart < len(ctx.Args) {
				if m := strings.TrimSpace(strings.Join(ctx.Args[motivoStart:], " ")); m != "" {
					motivo = m
				}
			}

			fromW, fromB, err := ctx.Storage.ConfiscateUserWealth(groupJID, targetKey, amount, all)
			if err != nil {
				return ctx.ReplyQuoted(fmt.Sprintf("❌ Erro ao aplicar multa: %v", err))
			}
			total := fromW + fromB
			_, _ = ctx.Storage.AddAura(targetKey, -150)

			_ = ctx.React("⚖️")
			return ctx.ReplyQuoted(fmt.Sprintf("🦁⚖️ *AUTO DE INFRAÇÃO — RECEITA FEDERAL!* ⚖️🦁\n\n"+
				"👤 *Autuado:* @%s\n"+
				"📋 *Motivo:* %s\n"+
				"💸 *Confiscado:* *%d moedas* _(Carteira: -%d | Banco: -%d)_\n"+
				"💀 *-150 de Aura*\n"+
				"🏛️ Todo o valor confiscado foi depositado no `/cofre` do Banco Central!",
				targetPhone, motivo, total, fromW, fromB))
		},
	})

	// Bloquear/zerar farm de comandos específicos para um usuário (Exclusivo do Dono)
	r.Register(&Command{
		Name:         "bloquearfarm",
		Aliases:      []string{"banfarm", "zerarfarm"},
		Description:  "Zera ganhos de comandos específicos (ex.: forca,minerar) para um infrator ou libera com 'off' (Dono)",
		Category:     "Owner",
		RequireGroup: true,
		RequireOwner: true,
		Handler: func(ctx *Context) error {
			targets := getTargetJIDs(ctx)
			if len(targets) == 0 {
				return ctx.ReplyQuoted(fmt.Sprintf("⚖️ Uso: `%sbloquearfarm @usuario forca,minerar` (ou `off` para liberar)", ctx.Config.Prefix))
			}
			targetKey := ctx.EcoKey(targets[0])
			targetPhone := ctx.GetUserPhone(targets[0])

			cmds := "forca,minerar"
			for _, a := range ctx.Args {
				if strings.HasPrefix(a, "@") || a == targets[0].User {
					continue
				}
				cmds = strings.ToLower(strings.TrimSpace(a))
				break
			}
			if cmds == "off" || cmds == "liberar" || cmds == "limpar" || cmds == "none" {
				_ = ctx.Storage.SetFarmBannedCmds(targetKey, "")
				_ = ctx.React("✅")
				return ctx.ReplyQuoted(fmt.Sprintf("✅ Auditoria fiscal removida de @%s — ganhos liberados novamente.", targetPhone))
			}

			if err := ctx.Storage.SetFarmBannedCmds(targetKey, cmds); err != nil {
				return ctx.ReplyQuoted(fmt.Sprintf("❌ Erro ao atualizar bloqueio: %v", err))
			}
			_ = ctx.React("🚫")
			return ctx.ReplyQuoted(fmt.Sprintf("🚫⚖️ *AUDITORIA FISCAL ATIVADA!*\n\n@%s agora recebe *0 moedas e 0 XP* em: `%s`.", targetPhone, cmds))
		},
	})

	// Escudo Tático (Proteção contra /assaltar)
	r.Register(&Command{
		Name:         "escudo",
		Aliases:      []string{"shield", "protecao", "proteger", "defesa", "colete"},
		Description:  "Ativa ou consulta o escudo de proteção da carteira contra assaltos (/assaltar)",
		Category:     "Economia & RPG",
		RequireGroup: true,
		Handler: func(ctx *Context) error {
			userJID := ctx.EcoKey(ctx.Sender)
			userEco, err := ctx.Storage.GetUserEconomy(userJID)
			if err != nil {
				return ctx.ReplyQuoted(fmt.Sprintf("❌ Erro ao acessar sua conta: %v", err))
			}

			now := time.Now().Unix()
			isActive := userEco.ShieldUntil > now
			cost := 200
			if isGroupTop1Rich(ctx, userJID) {
				cost = 150 // 25% desconto VIP para o Magnata #1 do grupo
			}
			duration := 24 * time.Hour
			if HasRPGClass(userEco, "seguranca") {
				duration = 36 * time.Hour // Classe Segurança: escudo dura 36h!
			}

			// Comprar / Ativar
			if len(ctx.Args) > 0 {
				arg := strings.ToLower(ctx.Args[0])
				if arg == "comprar" || arg == "ativar" || arg == "buy" || arg == "sim" {
					if userEco.Balance < cost {
						_ = ctx.React("❌")
						return ctx.ReplyQuoted(fmt.Sprintf("⚠️ Você precisa de *%d moedas* na carteira para ativar o escudo por 24 horas!\nSeu saldo atual: *%d moedas*.", cost, userEco.Balance))
					}

					expiresAt, newBal, err := ctx.Storage.BuyShield(userJID, duration, cost)
					if err != nil {
						return ctx.ReplyQuoted(fmt.Sprintf("❌ Erro ao ativar escudo: %v", err))
					}

					_ = ctx.React("🛡️")
					return ctx.ReplyQuoted(fmt.Sprintf(
						"🛡️⚡ *ESCUDO TÁTICO ATIVADO!* ⚡🛡️\n\n"+
							"Parabéns! Sua carteira está protegida por um campo de força contra o comando `%sassaltar`!\n\n"+
							"💰 *Valor investido:* %d moedas\n"+
							"👛 *Saldo restante:* %d moedas\n"+
							"🎲 *Chance de Bloqueio:* 80%%\n"+
							"⚡ *Contra-ataque:* Se o assaltante tentar te roubar, ele toma choque e você ganha moedas!\n"+
							"⏳ *Válido até:* %s",
						ctx.Config.Prefix, cost, newBal, expiresAt.Format("02/01/2006 às 15:04")))
				}
			}

			// Se já está ativo, exibe o painel de status
			if isActive {
				remDuration := time.Until(time.Unix(userEco.ShieldUntil, 0))
				hours := int(remDuration.Hours())
				mins := int(remDuration.Minutes()) % 60
				_ = ctx.React("🛡️")
				return ctx.ReplyQuoted(fmt.Sprintf(
					"🛡️ *STATUS DO ESCUDO*\n"+
						"👤 *Usuário:* @%s\n"+
						"🛡️ *Status:* ATIVO ✅\n"+
						"⏳ *Tempo Restante:* %dh %02dm\n"+
						"🎲 *Chance de Defesa:* 80%%\n"+
						"⚡ *Contra-ataque:* Eletrocuta o ladrão\n\n"+
						"💡 Para acumular mais +24 horas (200 moedas), digite:\n"+
						"`%sescudo comprar`",
					ctx.GetUserPhone(ctx.Sender), hours, mins, ctx.Config.Prefix))
			}

			// Se inativo, exibe apresentação e instrução de compra
			_ = ctx.React("🛡️")
			return ctx.ReplyQuoted(fmt.Sprintf(
				"🛡️ *ESCUDO DE PROTEÇÃO*\n"+
					"_Proteja suas moedas na carteira contra /assaltar!_\n\n"+
					"🛡️ *Status Atual:* INATIVO ❌\n"+
					"💰 *Custo:* %d moedas\n"+
					"⏳ *Duração:* 24 horas de proteção\n"+
					"🎲 *Eficácia:* 80%% de chance de repelir assaltos\n"+
					"⚡ *Choque Tático:* O ladrão toma choque e te paga moedas!\n\n"+
					"👉 Para ativar o escudo agora, digite:\n"+
					"`%sescudo comprar`",
				cost, ctx.Config.Prefix))
		},
	})
}
