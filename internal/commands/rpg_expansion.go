package commands

import (
	"fmt"
	"math/rand"
	"strconv"
	"strings"
	"sync"
	"time"

	"caipirinha/internal/storage"
)

// RPG Class definitions
type RPGClassInfo struct {
	Code  string
	Emoji string
	Name  string
	Perk  string
}

var rpgClasses = map[string]RPGClassInfo{
	"ladrao": {
		Code:  "ladrao",
		Emoji: "🥷",
		Name:  "Ladrão",
		Perk:  "+10% de chance em /assaltar, /assaltarbanco e /quadrilha",
	},
	"minerador": {
		Code:  "minerador",
		Emoji: "⛏️",
		Name:  "Minerador",
		Perk:  "+15% de moedas e XP extras em /minerar",
	},
	"advogado": {
		Code:  "advogado",
		Emoji: "⚖️",
		Name:  "Advogado",
		Perk:  "/fianca pela metade (250) e Habeas Corpus na /loja pela metade (200)",
	},
	"seguranca": {
		Code:  "seguranca",
		Emoji: "🛡️",
		Name:  "Segurança",
		Perk:  "/escudo dura 36h (em vez de 24h) e choque contra-ataque tira 120 moedas",
	},
}

func FormatRPGClass(code string) string {
	if info, ok := rpgClasses[strings.ToLower(strings.TrimSpace(code))]; ok {
		return fmt.Sprintf("%s %s", info.Emoji, info.Name)
	}
	return "Sem classe"
}

func HasRPGClass(eco *storage.UserData, code string) bool {
	if eco == nil {
		return false
	}
	return strings.EqualFold(strings.TrimSpace(eco.RPGClass), code)
}

// Pending 2-player Squad Heist (/quadrilha)
type pendingSquadHeist struct {
	GroupJID     string
	LeaderEcoKey string
	LeaderPhone  string
	PartnerKey   string
	PartnerPhone string
	ExpiresAt    time.Time
}

var (
	squadMutex   sync.Mutex
	pendingSquad = make(map[string]*pendingSquadHeist) // partnerEcoKey -> invite
)

func RegisterRPGExpansionCommands(r *Registry) {
	// 1. /classe [ladrao|minerador|advogado|seguranca]
	r.Register(&Command{
		Name:         "classe",
		Aliases:      []string{"profissao", "class", "classes"},
		Description:  "Escolha sua classe no RPG (pode trocar 1x por semana)",
		Category:     "Economia & RPG",
		RequireGroup: true,
		Handler: func(ctx *Context) error {
			userJID := ctx.EcoKey(ctx.Sender)
			userPhone := ctx.GetUserPhone(ctx.Sender)
			eco, err := ctx.Storage.GetUserEconomy(userJID)
			if err != nil || eco == nil {
				return ctx.ReplyQuoted("❌ Erro ao consultar seu perfil.")
			}

			if len(ctx.Args) == 0 {
				var sb strings.Builder
				sb.WriteString("🎭 *CLASSES & PROFISSÕES*\n──────────────────\n")
				sb.WriteString(fmt.Sprintf("👤 *Jogador:* @%s\n", userPhone))
				sb.WriteString(fmt.Sprintf("🏷️ *Classe atual:* *%s*\n\n", FormatRPGClass(eco.RPGClass)))
				sb.WriteString("📋 *CLASSES DISPONÍVEIS:*\n")
				order := []string{"ladrao", "minerador", "advogado", "seguranca"}
				for _, k := range order {
					c := rpgClasses[k]
					sb.WriteString(fmt.Sprintf("• %s *%s* (`%s`)\n  └ %s\n", c.Emoji, c.Name, c.Code, c.Perk))
				}
				sb.WriteString(fmt.Sprintf("\n⏳ *Troca:* 1 vez a cada 7 dias.\n👉 Para escolher: `%sclasse <ladrao|minerador|advogado|seguranca>`", ctx.Config.Prefix))
				_ = ctx.React("🎭")
				return ctx.ReplyQuoted(sb.String())
			}

			choice := normalizePTWord(ctx.Args[0])
			choice = strings.ToLower(choice)
			info, ok := rpgClasses[choice]
			if !ok {
				return ctx.ReplyQuoted(fmt.Sprintf("⚠️ Classe inválida! Escolha entre: `ladrao`, `minerador`, `advogado` ou `seguranca`.\nEx.: `%sclasse ladrao`", ctx.Config.Prefix))
			}

			if strings.EqualFold(eco.RPGClass, info.Code) {
				return ctx.ReplyQuoted(fmt.Sprintf("ℹ️ @%s, você já pertence à classe *%s %s*!", userPhone, info.Emoji, info.Name))
			}

			const classCooldownSecs int64 = 7 * 24 * 3600
			if eco.RPGClass != "" && eco.ClassChangedAt > 0 {
				elapsed := time.Now().Unix() - eco.ClassChangedAt
				if elapsed < classCooldownSecs {
					rem := time.Duration(classCooldownSecs-elapsed) * time.Second
					_ = ctx.React("⏳")
					return ctx.ReplyQuoted(fmt.Sprintf("⏳ @%s, você já trocou de classe recentemente!\nAguarde *%s* para trocar de profissão novamente.", userPhone, formatDurationPT(rem)))
				}
			}

			if err := ctx.Storage.SetRPGClass(userJID, info.Code); err != nil {
				return ctx.ReplyQuoted(fmt.Sprintf("❌ Erro ao definir classe: %v", err))
			}

			_ = ctx.React(info.Emoji)
			return ctx.ReplyQuoted(fmt.Sprintf("%s *NOVA CLASSE ESCOLHIDA!* %s\n\n👤 @%s agora é *%s*!\n✨ *Passiva ativa:* %s\n⏳ Próxima troca liberada em 7 dias.", info.Emoji, info.Emoji, userPhone, info.Name, info.Perk))
		},
	})

	// 2. /procurado [@alvo valor] — Sistema de Recompensa / Cabeça a Prêmio
	r.Register(&Command{
		Name:         "procurado",
		Aliases:      []string{"procurados", "bounty", "recompensa_alvo", "wanted"},
		Description:  "Coloca recompensa pela cabeça de alguém ou exibe o mural de Procurados do grupo",
		Category:     "Economia & RPG",
		RequireGroup: true,
		Handler: func(ctx *Context) error {
			groupJID := ctx.Chat.ToNonAD().String()

			// Sem argumentos ou comando /procurados -> exibe mural
			targets := getTargetJIDs(ctx)
			if len(ctx.Args) == 0 || len(targets) == 0 {
				bounties, err := ctx.Storage.GetBounties(groupJID)
				if err != nil {
					return ctx.ReplyQuoted("❌ Erro ao consultar o mural de procurados.")
				}
				if len(bounties) == 0 {
					return ctx.ReplyQuoted(fmt.Sprintf("🤠 *MURAL DE PROCURADOS* 🤠\n\nNenhum criminoso com recompensa ativa neste grupo!\n\n👉 Coloque a cabeça de alguém a prêmio:\n`%sprocurado @alvo <valor>` _(mínimo 100 moedas)_", ctx.Config.Prefix))
				}

				var sb strings.Builder
				sb.WriteString("🤠🔫 *MURAL DE PROCURADOS DO GRUPO* 🔫🤠\n\n")
				for i, b := range bounties {
					rawTarget := ExtractUserJID(b.TargetJID)
					phone := strings.Split(rawTarget, "@")[0]
					sb.WriteString(fmt.Sprintf("%d. 🎯 @%s — *%d moedas* 💰\n", i+1, phone, b.Amount))
				}
				sb.WriteString(fmt.Sprintf("\n💡 *Como resgatar:* o primeiro que conseguir `%sassaltar` um procurado leva o prêmio automaticamente!\n👉 Adicionar recompensa: `%sprocurado @alvo <valor>`", ctx.Config.Prefix, ctx.Config.Prefix))
				_ = ctx.React("🤠")
				return ctx.ReplyQuoted(sb.String())
			}

			posterKey := ctx.EcoKey(ctx.Sender)
			posterPhone := ctx.GetUserPhone(ctx.Sender)
			targetKey := ctx.EcoKey(targets[0])
			targetPhone := ctx.GetUserPhone(targets[0])

			if posterKey == targetKey {
				return ctx.ReplyQuoted("🤨 Você quer colocar recompensa pela própria cabeça? Não dá!")
			}
			if ctx.Client != nil && ctx.Client.Store != nil && ctx.Client.Store.ID != nil {
				if targets[0].ToNonAD().String() == ctx.Client.Store.ID.ToNonAD().String() {
					return ctx.ReplyQuoted("🤖 Ninguém coloca o Caipirinha no mural de procurados!")
				}
			}

			amount := 0
			for _, arg := range ctx.Args {
				if strings.HasPrefix(arg, "@") || arg == targets[0].User {
					continue
				}
				if v, err := strconv.Atoi(arg); err == nil && v > 0 {
					amount = v
					break
				}
			}
			if amount < 100 {
				return ctx.ReplyQuoted(fmt.Sprintf("⚠️ A recompensa mínima é de *100 moedas*!\nExemplo: `%sprocurado @alvo 300`", ctx.Config.Prefix))
			}

			posterEco, err := ctx.Storage.GetUserEconomy(posterKey)
			if err != nil || posterEco == nil || posterEco.Balance < amount {
				curr := 0
				if posterEco != nil {
					curr = posterEco.Balance
				}
				return ctx.ReplyQuoted(fmt.Sprintf("💸 Saldo insuficiente na carteira! Você precisa de *%d moedas* (saldo atual: *%d moedas*).", amount, curr))
			}

			_, _ = ctx.Storage.AddBalance(posterKey, -amount)
			totalBounty, err := ctx.Storage.AddBounty(groupJID, targetKey, posterKey, amount)
			if err != nil {
				// Reembolsa em caso de erro
				_, _ = ctx.Storage.AddBalance(posterKey, amount)
				return ctx.ReplyQuoted("❌ Erro ao registrar recompensa no mural.")
			}

			_ = ctx.React("🎯")
			return ctx.ReplyQuoted(fmt.Sprintf("🤠🎯 *PROCURADO VIVO OU LISO!* 🎯🤠\n\n"+
				"@%s colocou *+%d moedas* pela cabeça de @%s!\n"+
				"💰 *Recompensa total acumulada:* *%d moedas*\n\n"+
				"🥷 O primeiro que conseguir `%sassaltar @%s` leva toda essa bolada automaticamente!",
				posterPhone, amount, targetPhone, totalBounty, ctx.Config.Prefix, targetPhone))
		},
	})

	// 3. /quadrilha [@parceiro | aceitar | recusar] — Assalto em Dupla ao Banco Central
	r.Register(&Command{
		Name:         "quadrilha",
		Aliases:      []string{"dupla", "heistdupla", "gangue"},
		Description:  "Convida um parceiro para assaltar o Banco Central em dupla (50/50 de saque ou cadeia juntos!)",
		Category:     "Jogos",
		RequireGroup: true,
		Handler: func(ctx *Context) error {
			groupJID := ctx.Chat.ToNonAD().String()
			senderKey := ctx.EcoKey(ctx.Sender)
			senderPhone := ctx.GetUserPhone(ctx.Sender)
			const squadEntryCost = 200
			const heistCooldownSecs int64 = 45 * 60

			if len(ctx.Args) > 0 {
				sub := strings.ToLower(strings.TrimSpace(ctx.Args[0]))
				if sub == "recusar" || sub == "nao" || sub == "não" {
					squadMutex.Lock()
					inv, exists := pendingSquad[senderKey]
					if exists {
						delete(pendingSquad, senderKey)
					}
					squadMutex.Unlock()
					if !exists {
						return ctx.ReplyQuoted("⚠️ Você não tem nenhum convite de quadrilha pendente.")
					}
					_ = ctx.React("❌")
					return ctx.ReplyQuoted(fmt.Sprintf("🏃 @%s amarelou e recusou o assalto em dupla com @%s!", senderPhone, inv.LeaderPhone))
				}

				if sub == "aceitar" || sub == "sim" {
					squadMutex.Lock()
					inv, exists := pendingSquad[senderKey]
					if !exists || inv.GroupJID != groupJID || time.Now().After(inv.ExpiresAt) {
						if exists {
							delete(pendingSquad, senderKey)
						}
						squadMutex.Unlock()
						return ctx.ReplyQuoted("⚠️ Nenhum convite de quadrilha ativo (ou o convite expirou).")
					}
					delete(pendingSquad, senderKey)
					squadMutex.Unlock()

					// Valida prisão, cooldown e saldo de ambos
					if imp, rem := isUserImprisoned(inv.LeaderEcoKey); imp {
						return ctx.ReplyQuoted(fmt.Sprintf("🚨 @%s está preso (restam %dm)! Assalto cancelado.", inv.LeaderPhone, rem))
					}
					if imp, rem := isUserImprisoned(senderKey); imp {
						return ctx.ReplyQuoted(fmt.Sprintf("🚨 @%s, você está preso (restam %dm)! Assalto cancelado.", senderPhone, rem))
					}
					if active, remSec := ctx.Storage.IsUnderCooldown(inv.LeaderEcoKey, "last_bank_heist", heistCooldownSecs); active {
						return ctx.ReplyQuoted(fmt.Sprintf("⏳ @%s ainda está em cooldown de banco (*%dm%02ds*).", inv.LeaderPhone, remSec/60, remSec%60))
					}
					if active, remSec := ctx.Storage.IsUnderCooldown(senderKey, "last_bank_heist", heistCooldownSecs); active {
						return ctx.ReplyQuoted(fmt.Sprintf("⏳ @%s, você ainda está em cooldown de banco (*%dm%02ds*).", senderPhone, remSec/60, remSec%60))
					}

					lEco, err1 := ctx.Storage.GetUserEconomy(inv.LeaderEcoKey)
					pEco, err2 := ctx.Storage.GetUserEconomy(senderKey)
					if err1 != nil || err2 != nil || lEco == nil || pEco == nil {
						return ctx.ReplyQuoted("❌ Erro ao consultar economia da quadrilha.")
					}
					if lEco.Balance < squadEntryCost {
						return ctx.ReplyQuoted(fmt.Sprintf("💸 @%s não tem mais *%d moedas* na carteira para os explosivos! Assalto cancelado.", inv.LeaderPhone, squadEntryCost))
					}
					if pEco.Balance < squadEntryCost {
						return ctx.ReplyQuoted(fmt.Sprintf("💸 @%s, você precisa de *%d moedas* na carteira para os explosivos! (Saldo: %d)", senderPhone, squadEntryCost, pEco.Balance))
					}

					// Marca cooldown e debita custo de entrada de ambos (vai pro Cofre do Banco Central)
					_ = ctx.Storage.TouchCooldown(inv.LeaderEcoKey, "last_bank_heist")
					_ = ctx.Storage.TouchCooldown(senderKey, "last_bank_heist")
					lBalAfter, _ := ctx.Storage.AddBalance(inv.LeaderEcoKey, -squadEntryCost)
					pBalAfter, _ := ctx.Storage.AddBalance(senderKey, -squadEntryCost)
					_, _ = ctx.Storage.AddToBankVault(groupJID, squadEntryCost*2)

					// D20 do líder + bônus de classe + pé-de-cabra
					d20Val, d20Pre := consumeOrRollD20(inv.LeaderEcoKey)
					banner := formatD20Banner(d20Val, d20Pre)

					baseChance := 25
					if HasRPGClass(lEco, "ladrao") || HasRPGClass(pEco, "ladrao") {
						baseChance += 10
						banner += "🥷 *Bônus de Classe Ladrão na equipe:* +10% de chance!\n"
					}
					if lEco.CrowbarUses > 0 {
						if ok, _ := ctx.Storage.ConsumeShopItem(inv.LeaderEcoKey, "crowbar_uses"); ok {
							baseChance += 15
							banner += "🪝 *Pé-de-Cabra do líder equipado:* +15% de chance!\n"
						}
					} else if pEco.CrowbarUses > 0 {
						if ok, _ := ctx.Storage.ConsumeShopItem(senderKey, "crowbar_uses"); ok {
							baseChance += 15
							banner += "🪝 *Pé-de-Cabra do parceiro equipado:* +15% de chance!\n"
						}
					}

					// Falha crítica (1 Natural)
					if d20Val == 1 {
						if lBalAfter > 0 {
							_, _ = ctx.Storage.AddBalance(inv.LeaderEcoKey, -lBalAfter)
						}
						if pBalAfter > 0 {
							_, _ = ctx.Storage.AddBalance(senderKey, -pBalAfter)
						}
						sendUserToPrison(inv.LeaderEcoKey, 60*time.Minute)
						sendUserToPrison(senderKey, 60*time.Minute)
						_, _ = ctx.Storage.AddAura(inv.LeaderEcoKey, -200)
						_, _ = ctx.Storage.AddAura(senderKey, -200)

						_ = ctx.React("💀")
						return ctx.ReplyQuoted(fmt.Sprintf("%s\n🤡🚨 *DESASTRE DA QUADRILHA NO BANCO CENTRAL!* 🚨🤡\n\n"+
							"@%s e @%s confundiram o fio vermelho com o azul e explodiram a própria van de fuga!\n\n"+
							"💸 *PERDA TOTAL:* Carteiras zeradas!\n"+
							"🔒 *PENA DOBRADA:* Ambos pegaram *60 minutos* na solitária!\n"+
							"💀 *-200 de Aura cada*", banner, inv.LeaderPhone, senderPhone))
					}

					chance := applyD20ChanceModifier(baseChance, d20Val, 55)
					roll := rand.Intn(100) + 1

					if d20Val == 20 || roll <= chance {
						vaultBal := ctx.Storage.GetBankVault(groupJID)
						vaultPct := 0.55 + rand.Float64()*0.20 // 55% a 75% do cofre
						if d20Val == 20 {
							vaultPct = 0.80 + rand.Float64()*0.15
						}
						vaultCut := int(float64(vaultBal) * vaultPct)
						if vaultCut > vaultBal {
							vaultCut = vaultBal
						}
						if vaultCut > 0 {
							_, _ = ctx.Storage.AddToBankVault(groupJID, -vaultCut)
						}
						minReserve := 900 + rand.Intn(601)
						if d20Val == 20 {
							minReserve = int(float64(minReserve) * 1.5)
						}
						if vaultCut < minReserve {
							vaultCut = minReserve
						}

						depPct := 0.06 + rand.Float64()*0.04
						perCap := 1500
						if d20Val == 20 {
							depPct = 0.12
							perCap = 2500
						}
						drainedTotal, hits, _ := ctx.Storage.DrainTopDepositors(groupJID, depPct, perCap, 1000, 3, inv.LeaderEcoKey, senderKey)

						totalLoot := vaultCut + drainedTotal
						half := totalLoot / 2
						xpGain := 100
						auraGain := 140
						if d20Val == 20 {
							xpGain = 200
							auraGain = 280
						}
						_, _ = ctx.Storage.AddBalance(inv.LeaderEcoKey, half)
						_, _ = ctx.Storage.AddBalance(senderKey, half)
						_, _, _, _ = ctx.Storage.AddXP(inv.LeaderEcoKey, xpGain)
						_, _, _, _ = ctx.Storage.AddXP(senderKey, xpGain)
						_, _ = ctx.Storage.AddAura(inv.LeaderEcoKey, auraGain)
						_, _ = ctx.Storage.AddAura(senderKey, auraGain)

						victimsBlock := ""
						if len(hits) > 0 {
							var parts []string
							for _, h := range hits {
								p := strings.Split(ExtractUserJID(h.UserEcoKey), "@")[0]
								parts = append(parts, fmt.Sprintf("@%s (-%d)", p, h.Drained))
							}
							victimsBlock = fmt.Sprintf("\n💥 *Contas atingidas:* %s", strings.Join(parts, ", "))
						}

						_ = ctx.React("💰")
						return ctx.ReplyQuoted(fmt.Sprintf("%s\n🏦🔥 *GOLPE PERFEITO EM DUPLA!* 🔥🏦\n\n"+
							"@%s e @%s invadiram o Banco Central e limparam o cofre + contas dos ricaços!\n\n"+
							"🏛️ *Cofre Central:* +%d | 💎 *Ricaços:* +%d%s\n"+
							"💰 *Saque total:* *%d moedas*\n"+
							"🤝 *Divisão 50/50:* *+%d moedas* para cada!\n"+
							"⭐ *+%d XP* | ✨ *+%d Aura* para ambos!", banner, inv.LeaderPhone, senderPhone, vaultCut, drainedTotal, victimsBlock, totalLoot, half, xpGain, auraGain))
					}

					// Fracasso: ambos perdem a carteira e vão presos juntos por 30 min
					if lBalAfter > 0 {
						_, _ = ctx.Storage.AddBalance(inv.LeaderEcoKey, -lBalAfter)
					}
					if pBalAfter > 0 {
						_, _ = ctx.Storage.AddBalance(senderKey, -pBalAfter)
					}
					sendUserToPrison(inv.LeaderEcoKey, 30*time.Minute)
					sendUserToPrison(senderKey, 30*time.Minute)
					_, _ = ctx.Storage.AddAura(inv.LeaderEcoKey, -80)
					_, _ = ctx.Storage.AddAura(senderKey, -80)

					_ = ctx.React("🚨")
					return ctx.ReplyQuoted(fmt.Sprintf("%s\n🚨🚔 *A SWAT CERCOU A QUADRILHA!* 🚔🚨\n\n"+
						"@%s e @%s dispararam os sensores de movimento no cofre e foram algemados juntos!\n\n"+
						"💸 *Carteiras apreendidas:* @%s perdeu *%d* | @%s perdeu *%d*\n"+
						"🔒 *CADEIA EM DUPLA:* *30 minutos* dividindo a mesma cela!\n"+
						"💀 *-80 de Aura cada*", banner, inv.LeaderPhone, senderPhone, inv.LeaderPhone, lBalAfter, senderPhone, pBalAfter))
				}
			}

			// Criar convite de quadrilha
			if imp, rem := isUserImprisoned(senderKey); imp {
				return ctx.ReplyQuoted(fmt.Sprintf("🚨 Você está preso (restam %dm) e não pode montar quadrilha!", rem))
			}
			if active, remSec := ctx.Storage.IsUnderCooldown(senderKey, "last_bank_heist", heistCooldownSecs); active {
				return ctx.ReplyQuoted(fmt.Sprintf("⏳ Aguarde *%dm%02ds* para planejar outro assalto ao banco.", remSec/60, remSec%60))
			}

			targets := getTargetJIDs(ctx)
			if len(targets) == 0 {
				return ctx.ReplyQuoted(fmt.Sprintf("🥷 *ASSALTO EM DUPLA (QUADRILHA)*\n\nConvide um parceiro para invadir o Banco Central juntos!\n• Custo: *%d moedas* cada (em vez de 300 solo)\n• Chance base maior (*25%%* + bônus de Ladrão/D20/Pé-de-Cabra)\n• Saque dividido *50/50* — mas se der ruim, vão presos juntos!\n\n👉 Use: `%squadrilha @parceiro`", squadEntryCost, ctx.Config.Prefix))
			}

			partnerKey := ctx.EcoKey(targets[0])
			partnerPhone := ctx.GetUserPhone(targets[0])
			if partnerKey == senderKey {
				return ctx.ReplyQuoted("⚠️ Você não pode formar quadrilha consigo mesmo! Para ir solo use `/assaltarbanco`.")
			}

			lEco, _ := ctx.Storage.GetUserEconomy(senderKey)
			if lEco == nil || lEco.Balance < squadEntryCost {
				return ctx.ReplyQuoted(fmt.Sprintf("💸 Você precisa de pelo menos *%d moedas* na carteira para montar a quadrilha!", squadEntryCost))
			}

			squadMutex.Lock()
			pendingSquad[partnerKey] = &pendingSquadHeist{
				GroupJID:     groupJID,
				LeaderEcoKey: senderKey,
				LeaderPhone:  senderPhone,
				PartnerKey:   partnerKey,
				PartnerPhone: partnerPhone,
				ExpiresAt:    time.Now().Add(90 * time.Second),
			}
			squadMutex.Unlock()

			_ = ctx.React("🥷")
			return ctx.ReplyQuoted(fmt.Sprintf("🥷🏦 *CONVITE DE QUADRILHA!* 🏦🥷\n\n"+
				"@%s convidou @%s para um *Assalto em Dupla ao Banco Central*!\n\n"+
				"💣 Custo de equipamento: *%d moedas* cada\n"+
				"💰 Saque: *1.100 a 2.400 moedas* (dividido 50/50)\n"+
				"⚠️ Risco: se falhar, ambos perdem a carteira e pegam 30 min de cadeia!\n\n"+
				"👉 @%s, responda em até 90s:\n"+
				"• `%squadrilha aceitar`\n"+
				"• `%squadrilha recusar`",
				senderPhone, partnerPhone, squadEntryCost, partnerPhone, ctx.Config.Prefix, ctx.Config.Prefix))
		},
	})
}
