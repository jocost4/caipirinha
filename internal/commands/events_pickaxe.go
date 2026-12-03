package commands

import (
	"fmt"
	"strings"
	"sync"
	"time"
)

// Cuiabá timezone (America/Cuiaba, UTC-4)
var cuiabaLoc = func() *time.Location {
	if loc, err := time.LoadLocation("America/Cuiaba"); err == nil {
		return loc
	}
	return time.FixedZone("America/Cuiaba", -4*3600)
}()

// CuiabaNow returns current time in America/Cuiaba (UTC-4).
func CuiabaNow() time.Time {
	return time.Now().In(cuiabaLoc)
}

// Weekend Farm Event state (auto on Saturday/Sunday Cuiabá time, with optional owner override)
var (
	weekendEventMu       sync.RWMutex
	weekendEventOverride = "auto" // "auto", "on", "off"
)

// IsWeekendFarmEventActive reports whether the 2x Weekend Farm Event is currently active.
func IsWeekendFarmEventActive() bool {
	weekendEventMu.RLock()
	mode := weekendEventOverride
	weekendEventMu.RUnlock()

	switch mode {
	case "on":
		return true
	case "off":
		return false
	default:
		wd := CuiabaNow().Weekday()
		return wd == time.Saturday || wd == time.Sunday
	}
}

// WeekendEventMultiplier returns 2.0 during the Weekend Farm Event and 1.0 otherwise.
func WeekendEventMultiplier() float64 {
	if IsWeekendFarmEventActive() {
		return 2.0
	}
	return 1.0
}

// ApplyWeekendBonus multiplies coins and xp by 2x if the Weekend Farm Event is active.
func ApplyWeekendBonus(coins, xp int) (int, int, bool) {
	if IsWeekendFarmEventActive() {
		return coins * 2, xp * 2, true
	}
	return coins, xp, false
}

// PickaxeTier defines a pickaxe upgrade level for /minerar.
type PickaxeTier struct {
	Level       int
	Emoji       string
	Name        string
	Multiplier  float64
	LuckBonus   int // shifts mining roll upward (+% towards rarer ores)
	UpgradeCost int // cost to upgrade FROM previous tier TO this tier
}

var pickaxeTiers = []PickaxeTier{
	{Level: 1, Emoji: "🪵", Name: "Picareta de Madeira", Multiplier: 1.00, LuckBonus: 0, UpgradeCost: 0},
	{Level: 2, Emoji: "🪨", Name: "Picareta de Pedra", Multiplier: 1.20, LuckBonus: 3, UpgradeCost: 400},
	{Level: 3, Emoji: "⛏️", Name: "Picareta de Ferro", Multiplier: 1.45, LuckBonus: 6, UpgradeCost: 1000},
	{Level: 4, Emoji: "🥇", Name: "Picareta de Ouro", Multiplier: 1.70, LuckBonus: 10, UpgradeCost: 2200},
	{Level: 5, Emoji: "💎", Name: "Picareta de Diamante", Multiplier: 2.00, LuckBonus: 14, UpgradeCost: 4500},
	{Level: 6, Emoji: "🔥", Name: "Picareta de Netherita", Multiplier: 2.35, LuckBonus: 18, UpgradeCost: 9000},
}

const MaxPickaxeLevel = 6

// GetPickaxeTier returns the PickaxeTier for the given level (clamped to 1..MaxPickaxeLevel).
func GetPickaxeTier(level int) PickaxeTier {
	if level < 1 {
		level = 1
	}
	if level > len(pickaxeTiers) {
		level = len(pickaxeTiers)
	}
	return pickaxeTiers[level-1]
}

func formatDurationPT(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	totalMins := int(d.Minutes())
	days := totalMins / (60 * 24)
	hours := (totalMins % (60 * 24)) / 60
	mins := totalMins % 60
	if days > 0 {
		return fmt.Sprintf("%dd %dh %02dm", days, hours, mins)
	}
	return fmt.Sprintf("%dh %02dm", hours, mins)
}

func RegisterEventsAndPickaxeCommands(r *Registry) {
	// /evento — Status do Evento de Farm de Fim de Semana (+ controle do dono)
	r.Register(&Command{
		Name:        "evento",
		Aliases:     []string{"eventos", "event", "fds"},
		Description: "Mostra o status do Evento de Farm de Fim de Semana (2x Moedas & XP no horário de Cuiabá)",
		Category:    "Economia & RPG",
		Handler: func(ctx *Context) error {
			if len(ctx.Args) > 0 && ctx.IsOwner {
				sub := strings.ToLower(strings.TrimSpace(ctx.Args[0]))
				switch sub {
				case "on", "ativar", "ligar":
					weekendEventMu.Lock()
					weekendEventOverride = "on"
					weekendEventMu.Unlock()
					_ = ctx.React("🔥")
					return ctx.ReplyQuoted("🔥 *EVENTO DE FARM ATIVADO MANUALMENTE!* 🎉\n\n*2x Moedas & 2x XP* ativos agora em `/minerar`, `/daily`, `/anagrama` e `/forca`!\nPara voltar ao automático (Sáb/Dom), use `" + ctx.Config.Prefix + "evento auto`.")
				case "off", "desativar", "desligar":
					weekendEventMu.Lock()
					weekendEventOverride = "off"
					weekendEventMu.Unlock()
					_ = ctx.React("❄️")
					return ctx.ReplyQuoted("❄️ *Evento de Farm pausado manualmente.* Para voltar ao automático (Sáb/Dom), use `" + ctx.Config.Prefix + "evento auto`.")
				case "auto", "automatico":
					weekendEventMu.Lock()
					weekendEventOverride = "auto"
					weekendEventMu.Unlock()
					_ = ctx.React("⏰")
					return ctx.ReplyQuoted("⏰ *Evento de Farm voltou para o modo automático* (Sábado 00:00 até Domingo 23:59 — horário de Cuiabá).")
				}
			}

			now := CuiabaNow()
			active := IsWeekendFarmEventActive()
			weekendEventMu.RLock()
			mode := weekendEventOverride
			weekendEventMu.RUnlock()

			var statusBlock string
			if active {
				// Next Monday 00:00 Cuiabá
				daysUntilMon := (int(time.Monday) - int(now.Weekday()) + 7) % 7
				if daysUntilMon == 0 {
					daysUntilMon = 7
				}
				endTime := time.Date(now.Year(), now.Month(), now.Day()+daysUntilMon, 0, 0, 0, 0, cuiabaLoc)
				rem := formatDurationPT(time.Until(endTime))
				extra := ""
				if mode == "on" {
					extra = " _(ativado manualmente pelo dono)_"
				}
				statusBlock = fmt.Sprintf("🟢 *STATUS:* ATIVO AGORA!%s\n⏳ *Tempo restante:* %s", extra, rem)
				_ = ctx.React("🔥")
			} else {
				// Next Saturday 00:00 Cuiabá
				daysUntilSat := (int(time.Saturday) - int(now.Weekday()) + 7) % 7
				if daysUntilSat == 0 {
					daysUntilSat = 7
				}
				startTime := time.Date(now.Year(), now.Month(), now.Day()+daysUntilSat, 0, 0, 0, 0, cuiabaLoc)
				rem := formatDurationPT(time.Until(startTime))
				extra := ""
				if mode == "off" {
					extra = " _(pausado manualmente pelo dono)_"
				}
				statusBlock = fmt.Sprintf("🔴 *STATUS:* INATIVO%s\n⏳ *Próximo evento começa em:* %s", extra, rem)
				_ = ctx.React("📅")
			}

			msg := fmt.Sprintf("🎉 *EVENTO DE FARM — FIM DE SEMANA* 🎉\n\n"+
				"%s\n"+
				"🕒 *Relógio (Cuiabá/MT):* %s\n\n"+
				"🎁 *Bônus aos Sábados e Domingos (00h às 23h59):*\n"+
				"• *2x Moedas* e *2x XP* em `/minerar`\n"+
				"• *2x Moedas* no `/daily`\n"+
				"• *2x Moedas* e *2x XP* em `/anagrama` e `/forca`\n\n"+
				"⛏️ Dica: evolua sua `%spicareta` para multiplicar ainda mais o farm no fim de semana!",
				statusBlock, now.Format("02/01/2006 15:04"), ctx.Config.Prefix)
			return ctx.ReplyQuoted(msg)
		},
	})

	// /picareta [up|evoluir] — Sistema de Leveling de Picaretas
	r.Register(&Command{
		Name:         "picareta",
		Aliases:      []string{"pickaxe", "picaretas", "uppicareta"},
		Description:  "Veja ou evolua sua picareta para multiplicar ganhos e sorte na mineração",
		Category:     "Economia & RPG",
		RequireGroup: true,
		Handler: func(ctx *Context) error {
			userJID := ctx.EcoKey(ctx.Sender)
			userPhone := ctx.GetUserPhone(ctx.Sender)

			eco, err := ctx.Storage.GetUserEconomy(userJID)
			if err != nil || eco == nil {
				return ctx.ReplyQuoted("❌ Erro ao consultar seu perfil.")
			}

			currTier := GetPickaxeTier(eco.PickaxeLevel)

			// Upgrade action
			if len(ctx.Args) > 0 {
				sub := strings.ToLower(strings.TrimSpace(ctx.Args[0]))
				if sub == "up" || sub == "evoluir" || sub == "melhorar" || sub == "comprar" || sub == "upgrade" {
					if currTier.Level >= MaxPickaxeLevel {
						_ = ctx.React("👑")
						return ctx.ReplyQuoted(fmt.Sprintf("👑 @%s, sua *%s %s* já está no *NÍVEL MÁXIMO (%d/%d)*!", userPhone, currTier.Emoji, currTier.Name, currTier.Level, MaxPickaxeLevel))
					}

					nextTier := GetPickaxeTier(currTier.Level + 1)
					newLvl, newBal, upErr := ctx.Storage.UpgradePickaxe(userJID, nextTier.UpgradeCost, MaxPickaxeLevel)
					if upErr != nil {
						if strings.Contains(upErr.Error(), "saldo insuficiente") {
							return ctx.ReplyQuoted(fmt.Sprintf("💸 *Saldo insuficiente na carteira!*\n\nPara forjar a *%s %s (Nv. %d)* você precisa de *%d moedas* na carteira.\n👛 Seu saldo atual: *%d moedas* _(use `%ssacar` se estiver no banco)_.", nextTier.Emoji, nextTier.Name, nextTier.Level, nextTier.UpgradeCost, eco.Balance, ctx.Config.Prefix))
						}
						return ctx.ReplyQuoted(fmt.Sprintf("❌ Não foi possível evoluir sua picareta: %v", upErr))
					}

					upgraded := GetPickaxeTier(newLvl)
					_ = ctx.React("⚒️")
					return ctx.ReplyQuoted(fmt.Sprintf("⚒️✨ *PICARETA EVOLUÍDA COM SUCESSO!* ✨⚒️\n\n"+
						"👤 Minerador: @%s\n"+
						"🆕 Nova ferramenta: *%s %s (Nv. %d/%d)*\n"+
						"📈 Multiplicador: *%.2fx* Moedas & XP\n"+
						"🍀 Sorte de minérios raros: *+%d%%*\n\n"+
						"💸 Custo: *%d moedas* | 👛 Saldo restante: *%d moedas*",
						userPhone, upgraded.Emoji, upgraded.Name, upgraded.Level, MaxPickaxeLevel,
						upgraded.Multiplier, upgraded.LuckBonus, nextTier.UpgradeCost, newBal))
				}
			}

			// Status & tiers table
			var sb strings.Builder
			sb.WriteString("⛏️ *FORJA DE PICARETAS*\n──────────────────\n")
			sb.WriteString(fmt.Sprintf("👤 *Minerador:* @%s\n", userPhone))
			sb.WriteString(fmt.Sprintf("🛠️ *Atual:* %s *%s* (Nv. %d/%d)\n", currTier.Emoji, currTier.Name, currTier.Level, MaxPickaxeLevel))
			sb.WriteString(fmt.Sprintf("📈 *Multiplicador:* %.2fx Moedas/XP | 🍀 *Sorte Rara:* +%d%%\n", currTier.Multiplier, currTier.LuckBonus))
			sb.WriteString(fmt.Sprintf("👛 *Carteira:* %d moedas\n\n", eco.Balance))

			sb.WriteString("📋 *NÍVEIS DISPONÍVEIS:*\n")
			for _, t := range pickaxeTiers {
				marker := "▫️"
				if t.Level < currTier.Level {
					marker = "✅"
				} else if t.Level == currTier.Level {
					marker = "👉"
				}
				costStr := "Inicial"
				if t.UpgradeCost > 0 {
					costStr = fmt.Sprintf("%d moedas", t.UpgradeCost)
				}
				sb.WriteString(fmt.Sprintf("%s *Nv.%d* %s %s — `%.2fx` | `+%d%%` sorte (%s)\n", marker, t.Level, t.Emoji, t.Name, t.Multiplier, t.LuckBonus, costStr))
			}

			if currTier.Level < MaxPickaxeLevel {
				next := GetPickaxeTier(currTier.Level + 1)
				sb.WriteString(fmt.Sprintf("\n🔨 *Próximo upgrade:* %s %s por *%d moedas*\n", next.Emoji, next.Name, next.UpgradeCost))
				sb.WriteString(fmt.Sprintf("👉 Digite `%spicareta up` para evoluir!", ctx.Config.Prefix))
			} else {
				sb.WriteString("\n👑 *Você atingiu o nível máximo de picareta!*")
			}

			_ = ctx.React("⛏️")
			return ctx.ReplyQuoted(sb.String())
		},
	})
}
