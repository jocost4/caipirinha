package commands

import (
	"fmt"
	"strings"
	"sync"
	"time"
)

var (
	auraVoteMutex sync.Mutex
	lastAuraVote  = make(map[string]time.Time)
)

// GetAuraRank returns an evocative rank title and emoji based on aura points
func GetAuraRank(aura int) string {
	switch {
	case aura <= -300:
		return "💀 Aura Devastada (Zicado)"
	case aura < 0:
		return "🤡 Aura Negativa"
	case aura < 100:
		return "🌫️ NPC Comum"
	case aura < 300:
		return "✨ Aura Brilhante"
	case aura < 750:
		return "🔥 Aura Braba"
	case aura < 1500:
		return "⚡ Aura Intocável"
	case aura < 3500:
		return "👑 Aura Divina"
	default:
		return "🌌 Aura Infinita"
	}
}

// getGroupParticipantJIDStrings returns all JID/LID/PhoneNumber strings for the current group's participants
func getGroupParticipantJIDStrings(ctx *Context) []string {
	if ctx == nil || !ctx.IsGroup || ctx.Client == nil {
		return nil
	}
	info, err := ctx.GetGroupInfo()
	if err != nil || info == nil || len(info.Participants) == 0 {
		return nil
	}
	seen := make(map[string]bool, len(info.Participants)*3)
	out := make([]string, 0, len(info.Participants)*2)
	add := func(s string) {
		if s != "" && !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	for _, p := range info.Participants {
		if !p.JID.IsEmpty() {
			add(p.JID.ToNonAD().String())
		}
		if !p.LID.IsEmpty() {
			add(p.LID.ToNonAD().String())
		}
		if !p.PhoneNumber.IsEmpty() {
			add(p.PhoneNumber.ToNonAD().String())
		}
	}
	return out
}

// isSameGroupUser checks whether a stored JID string matches a target user's canonical phone/JID in the current group
func isSameGroupUser(ctx *Context, storedJID, targetJID string) bool {
	if storedJID == "" || targetJID == "" {
		return false
	}
	if storedJID == targetJID {
		return true
	}
	if ctx != nil && ctx.Storage != nil {
		sUser := strings.Split(storedJID, "@")[0]
		tUser := strings.Split(targetJID, "@")[0]
		if sUser == tUser {
			return true
		}
		if strings.HasSuffix(storedJID, "@lid") {
			if pn, err := ctx.Storage.GetPNFromLID(sUser); err == nil && pn != "" && pn == tUser {
				return true
			}
		}
		if strings.HasSuffix(targetJID, "@lid") {
			if pn, err := ctx.Storage.GetPNFromLID(tUser); err == nil && pn != "" && pn == sUser {
				return true
			}
		}
	}
	return false
}

// isGroupTop1Rich returns true if targetEcoKey is currently #1 in total wealth (wallet+bank) in the current group
func isGroupTop1Rich(ctx *Context, targetEcoKey string) bool {
	if ctx == nil || !ctx.IsGroup || ctx.Storage == nil {
		return false
	}
	top, err := ctx.Storage.GetTopBalanceByGroup(ctx.Chat.ToNonAD().String(), 1)
	if err != nil || len(top) == 0 || top[0].Balance <= 0 {
		return false
	}
	return isSameGroupUser(ctx, ExtractUserJID(top[0].JID), ExtractUserJID(targetEcoKey))
}

// isGroupTop1Level returns true if targetEcoKey is currently #1 in XP/level in the current group
func isGroupTop1Level(ctx *Context, targetEcoKey string) bool {
	if ctx == nil || !ctx.IsGroup || ctx.Storage == nil {
		return false
	}
	top, err := ctx.Storage.GetTopLevelByGroup(ctx.Chat.ToNonAD().String(), 1)
	if err != nil || len(top) == 0 || top[0].XP <= 0 {
		return false
	}
	return isSameGroupUser(ctx, ExtractUserJID(top[0].JID), ExtractUserJID(targetEcoKey))
}

// getGroupTop1Badges returns the active Top 1 crown badges for a user in the current group
func getGroupTop1Badges(ctx *Context, targetJID string) []string {
	var badges []string
	if isGroupTop1Rich(ctx, targetJID) {
		badges = append(badges, "👑 Magnata do Grupo (#1 Moedas)")
	}
	if isGroupTop1Level(ctx, targetJID) {
		badges = append(badges, "👑 Lenda do Grupo (#1 Nível)")
	}
	return badges
}

func RegisterShopAuraCommands(r *Registry) {
	// Loja do Caipirinha
	r.Register(&Command{
		Name:         "loja",
		Aliases:      []string{"shop", "mercado", "comprar", "store"},
		Description:  "Loja de itens VIP, títulos personalizados, pé-de-cabra, habeas corpus e aura",
		Category:     "Economia & RPG",
		RequireGroup: true,
		Handler: func(ctx *Context) error {
			userJID := ctx.EcoKey(ctx.Sender)
			userEco, err := ctx.Storage.GetUserEconomy(userJID)
			if err != nil || userEco == nil {
				return ctx.ReplyQuoted("❌ Erro ao acessar sua conta na loja.")
			}

			const (
				costTitle   = 2000
				costCrowbar = 350
				costAura    = 500
			)
			costHabeas := 400
			if HasRPGClass(userEco, "advogado") {
				costHabeas = 200 // Classe Advogado: Habeas Corpus pela metade!
			}

			if len(ctx.Args) == 0 {
				_ = ctx.React("🛒")
				titleLine := "_Nenhum_"
				if userEco.CustomTitle != "" {
					titleLine = fmt.Sprintf("«%s»", userEco.CustomTitle)
				}
				return ctx.ReplyQuoted(fmt.Sprintf(
					"🛒 *LOJA DO CAIPIRINHA* 🛒\n"+
						"👛 *Sua Carteira:* %d moedas\n\n"+
						"1️⃣ *Título Personalizado* — `%d moedas`\n"+
						"   Exibe um cargo exclusivo no seu `/perfil` e `/banco`\n"+
						"   👉 `%sloja titulo <seu título>`\n\n"+
						"2️⃣ *Pé-de-Cabra / Kit Hacker* — `%d moedas`\n"+
						"   Consumível (1 uso): **+15%% de chance** automático no próximo `/assaltar` ou `/assaltarbanco`\n"+
						"   👉 `%sloja pedecabra`\n\n"+
						"3️⃣ *Habeas Corpus* — `%d moedas`\n"+
						"   Consumível (1 uso): saia da cadeia na hora usando `%shabeas` sem precisar de amigo!\n"+
						"   👉 `%sloja habeas`\n\n"+
						"4️⃣ *Flex de Aura (+100 Aura)* — `%d moedas`\n"+
						"   Converte ostentação em **+100 pontos de Aura**\n"+
						"   👉 `%sloja aura`\n\n"+
						"🎒 *SEU INVENTÁRIO*\n"+
						"├ 🏷️ Título: %s\n"+
						"├ 🪝 Pé-de-Cabra: *%d*\n"+
						"├ 📜 Habeas Corpus: *%d*\n"+
						"└ ✨ Aura: *%d* (%s)",
					userEco.Balance,
					costTitle, ctx.Config.Prefix,
					costCrowbar, ctx.Config.Prefix,
					costHabeas, ctx.Config.Prefix, ctx.Config.Prefix,
					costAura, ctx.Config.Prefix,
					titleLine, userEco.CrowbarUses, userEco.HabeasUses, userEco.Aura, GetAuraRank(userEco.Aura),
				))
			}

			item := strings.ToLower(ctx.Args[0])
			switch item {
			case "titulo", "título", "title", "cargo", "1":
				rawTitle := strings.TrimSpace(strings.Join(ctx.Args[1:], " "))
				if rawTitle == "" {
					return ctx.ReplyQuoted(fmt.Sprintf("⚠️ Informe o título desejado!\nExemplo: `%sloja titulo Chefão do Pix`", ctx.Config.Prefix))
				}
				rawTitle = strings.ReplaceAll(rawTitle, "\n", " ")
				if len([]rune(rawTitle)) > 30 {
					return ctx.ReplyQuoted("⚠️ Título muito longo! O limite é de *30 caracteres*.")
				}
				newBal, err := ctx.Storage.SetCustomTitle(userJID, rawTitle, costTitle)
				if err != nil {
					return ctx.ReplyQuoted(fmt.Sprintf("💸 Saldo insuficiente na carteira! Você precisa de *%d moedas* (saldo atual: *%d moedas*, saque do banco com `%ssacar`).", costTitle, userEco.Balance, ctx.Config.Prefix))
				}
				_, _ = ctx.Storage.AddAura(userJID, 50)
				_ = ctx.React("🏷️")
				return ctx.ReplyQuoted(fmt.Sprintf("🏷️✨ *TÍTULO PERSONALIZADO EQUIPADO!*\n\nSeu novo título é: *«%s»*\n💰 *Saldo restante:* %d moedas\n✨ *Bônus:* +50 de Aura!", rawTitle, newBal))

			case "pedecabra", "pédecabra", "crowbar", "kit", "hacker", "2":
				newBal, qty, err := ctx.Storage.BuyShopItem(userJID, "crowbar_uses", costCrowbar)
				if err != nil {
					return ctx.ReplyQuoted(fmt.Sprintf("💸 Saldo insuficiente na carteira! Custa *%d moedas* (saldo atual: *%d moedas*).", costCrowbar, userEco.Balance))
				}
				_ = ctx.React("🪝")
				return ctx.ReplyQuoted(fmt.Sprintf("🪝 *PÉ-DE-CABRA / KIT HACKER COMPRADO!*\n\nSerá usado automaticamente no seu próximo `%sassaltar` ou `%sassaltarbanco` garantindo **+15%% de chance**!\n🎒 *No inventário:* %d unidade(s)\n💰 *Saldo restante:* %d moedas", ctx.Config.Prefix, ctx.Config.Prefix, qty, newBal))

			case "habeas", "habeascorpus", "advogado", "soltura", "3":
				newBal, qty, err := ctx.Storage.BuyShopItem(userJID, "habeas_uses", costHabeas)
				if err != nil {
					return ctx.ReplyQuoted(fmt.Sprintf("💸 Saldo insuficiente na carteira! Custa *%d moedas* (saldo atual: *%d moedas*).", costHabeas, userEco.Balance))
				}
				_ = ctx.React("📜")
				return ctx.ReplyQuoted(fmt.Sprintf("📜⚖️ *HABEAS CORPUS ADQUIRIDO!*\n\nSe for preso, basta digitar `%shabeas` para sair da cadeia imediatamente!\n🎒 *No inventário:* %d unidade(s)\n💰 *Saldo restante:* %d moedas", ctx.Config.Prefix, qty, newBal))

			case "aura", "flex", "4":
				if userEco.Balance < costAura {
					return ctx.ReplyQuoted(fmt.Sprintf("💸 Saldo insuficiente na carteira! Custa *%d moedas* (saldo atual: *%d moedas*).", costAura, userEco.Balance))
				}
				newBal, err := ctx.Storage.AddBalance(userJID, -costAura)
				if err != nil {
					return ctx.ReplyQuoted("❌ Erro ao processar compra de aura.")
				}
				newAura, _ := ctx.Storage.AddAura(userJID, 100)
				_ = ctx.React("✨")
				return ctx.ReplyQuoted(fmt.Sprintf("✨🔥 *FLEX DE RIQUEZA! +100 AURA!*\n\nVocê investiu *%d moedas* na sua presença lendária!\n✨ *Nova Aura:* %d (%s)\n💰 *Saldo restante:* %d moedas", costAura, newAura, GetAuraRank(newAura), newBal))

			default:
				return ctx.ReplyQuoted(fmt.Sprintf("⚠️ Item não encontrado! Digite `%sloja` para ver os itens disponíveis (`titulo`, `pedecabra`, `habeas`, `aura`).", ctx.Config.Prefix))
			}
		},
	})

	// Usar Habeas Corpus para sair da cadeia sozinho
	r.Register(&Command{
		Name:         "habeas",
		Aliases:      []string{"advogado", "sairdacadeia", "habeascorpus"},
		Description:  "Usa um Habeas Corpus da /loja para sair da cadeia imediatamente",
		Category:     "Jogos",
		RequireGroup: true,
		Handler: func(ctx *Context) error {
			userJID := ctx.EcoKey(ctx.Sender)
			userPhone := ctx.GetUserPhone(ctx.Sender)

			imprisoned, _ := isUserImprisoned(userJID)
			if !imprisoned {
				return ctx.ReplyQuoted("🕊️ Você não está preso! Guarde seu Habeas Corpus para quando a polícia te pegar.")
			}

			consumed, err := ctx.Storage.ConsumeShopItem(userJID, "habeas_uses")
			if err != nil || !consumed {
				return ctx.ReplyQuoted(fmt.Sprintf("📜 Você não possui nenhum *Habeas Corpus* no inventário!\nCompre na `%sloja habeas` (400 moedas) antes do crime ou peça pra um amigo pagar sua `%sfianca @%s`!", ctx.Config.Prefix, ctx.Config.Prefix, userPhone))
			}

			releaseUserFromPrison(userJID)
			_, _ = ctx.Storage.AddAura(userJID, 30)
			_ = ctx.React("⚖️")
			return ctx.ReplyQuoted(fmt.Sprintf("⚖️📜 *HABEAS CORPUS CONCEDIDO!*\n\nO advogado de @%s chegou de terno importado, derrubou a prisão na liminar e abriu a cela na hora!\n🕊️ Você está *LIVRE* novamente! (+30 Aura ✨)", userPhone))
		},
	})

	// Consultar Aura
	r.Register(&Command{
		Name:        "aura",
		Aliases:     []string{"auras", "minhaaura"},
		Description: "Exibe sua pontuação e rank de Aura (ou de um membro mencionado)",
		Category:    "Social & Diversão",
		Handler: func(ctx *Context) error {
			target := ctx.Sender
			if targets := getTargetJIDs(ctx); len(targets) > 0 {
				target = targets[0]
			}
			targetJID := ctx.EcoKey(target)
			u, err := ctx.Storage.GetUserEconomy(targetJID)
			if err != nil || u == nil {
				return ctx.ReplyQuoted("❌ Erro ao consultar Aura.")
			}

			_ = ctx.React("✨")
			return ctx.ReplyQuoted(fmt.Sprintf(
				"✨ *MEDIDOR DE AURA* ✨\n\n"+
					"👤 *Membro:* @%s\n"+
					"⚡ *Pontos de Aura:* *%d*\n"+
					"🏅 *Nível de Presença:* %s\n\n"+
					"💡 *Como ganhar/perder Aura:*\n"+
					"• `%sdaraura @amigo` (+25) | `%stiraraura @amigo` (-25)\n"+
					"• Acertar roubos, tirar **20 Natural** no `/d20` ou derrubar o **Top 1** (+120 Aura!)\n"+
					"• Tirar **1 Natural** ou rodar no `/assaltarbanco` faz perder muita Aura 💀\n"+
					"• Veja o ranking do grupo com `%srank aura`",
				ctx.GetUserPhone(target), u.Aura, GetAuraRank(u.Aura),
				ctx.Config.Prefix, ctx.Config.Prefix, ctx.Config.Prefix,
			))
		},
	})

	// Dar Aura (+25)
	r.Register(&Command{
		Name:         "daraura",
		Aliases:      []string{"auramais", "aura+", "respeito", "farmaraura"},
		Description:  "Concede +25 pontos de Aura a um membro do grupo",
		Category:     "Social & Diversão",
		RequireGroup: true,
		Handler: func(ctx *Context) error {
			return handleAuraVote(ctx, 25)
		},
	})

	// Tirar Aura (-25)
	r.Register(&Command{
		Name:         "tiraraura",
		Aliases:      []string{"auramenos", "aura-", "perderaura", "mico"},
		Description:  "Retira -25 pontos de Aura de um membro que pagou mico no grupo",
		Category:     "Social & Diversão",
		RequireGroup: true,
		Handler: func(ctx *Context) error {
			return handleAuraVote(ctx, -25)
		},
	})
}

func handleAuraVote(ctx *Context, delta int) error {
	targets := getTargetJIDs(ctx)
	if len(targets) == 0 {
		return ctx.ReplyQuoted(fmt.Sprintf("⚠️ Mencione ou responda à mensagem de alguém!\nExemplo: `%s%s @usuario`", ctx.Config.Prefix, ctx.Command))
	}

	senderJID := ctx.EcoKey(ctx.Sender)
	targetJID := ctx.EcoKey(targets[0])
	if senderJID == targetJID {
		return ctx.ReplyQuoted("👀 Tá querendo farmar Aura em si mesmo? Só os outros podem julgar sua Aura!")
	}

	cooldown := 30 * time.Minute
	auraVoteMutex.Lock()
	if last, ok := lastAuraVote[senderJID]; ok && time.Since(last) < cooldown {
		remSec := int((cooldown - time.Since(last)).Seconds())
		auraVoteMutex.Unlock()
		_ = ctx.React("⏳")
		return ctx.ReplyQuoted(fmt.Sprintf("⏳ Aguarde *%dm%02ds* para dar ou tirar Aura novamente!", remSec/60, remSec%60))
	}
	lastAuraVote[senderJID] = time.Now()
	auraVoteMutex.Unlock()

	newAura, err := ctx.Storage.AddAura(targetJID, delta)
	if err != nil {
		return ctx.ReplyQuoted("❌ Erro ao atualizar Aura.")
	}

	senderPhone := ctx.GetUserPhone(ctx.Sender)
	targetPhone := ctx.GetUserPhone(targets[0])

	if delta > 0 {
		_ = ctx.React("✨")
		return ctx.ReplyQuoted(fmt.Sprintf("✨🔥 *+%d DE AURA!* 🔥✨\n\n@%s reconheceu a grandeza de @%s!\n⚡ *Aura atual:* %d (%s)", delta, senderPhone, targetPhone, newAura, GetAuraRank(newAura)))
	}

	_ = ctx.React("💀")
	return ctx.ReplyQuoted(fmt.Sprintf("💀📉 *%d DE AURA!* 📉💀\n\n@%s registrou oficialmente o mico de @%s!\n⚡ *Aura atual:* %d (%s)", delta, senderPhone, targetPhone, newAura, GetAuraRank(newAura)))
}
