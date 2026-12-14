package commands

import (
	"fmt"
	"math/rand"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	DailyWordGameRewardCap = 15 // Máximo de vitórias premiadas/dia somando /forca e /anagrama
)

type blitzChallenge struct {
	Question     string
	Answer       int
	ExpiresAt    time.Time
	PendingCoins int
	PendingXP    int
	SourceCmd    string
}

type farmActivity struct {
	UserPhone     string
	ChatMsgs      int
	TotalFarms    int
	StreakNoChat  int
	NightFarms    int
	MineTimes     []time.Time
	ClockworkHits int
	FailedBlitz   int
	ActiveBlitz   *blitzChallenge
	LastSuspicion string
	LastSeenAt    time.Time
}

var (
	antiFarmMu     sync.Mutex
	farmTrackers   = make(map[string]*farmActivity) // ecoKey -> activity
	dailyWordCount = make(map[string]int)           // "YYYY-MM-DD|ecoKey" -> wins
)

func getOrCreateTrackerLocked(ecoKey, phone string) *farmActivity {
	t, ok := farmTrackers[ecoKey]
	if !ok {
		t = &farmActivity{UserPhone: phone}
		farmTrackers[ecoKey] = t
	}
	if phone != "" {
		t.UserPhone = phone
	}
	t.LastSeenAt = time.Now()
	return t
}

// RecordNormalChatActivity is called from bot/handlers.go whenever a user sends a regular
// non-command message in a group, proving human conversation and resetting silent-farm streaks.
func RecordNormalChatActivity(ecoKey string) {
	if ecoKey == "" {
		return
	}
	antiFarmMu.Lock()
	defer antiFarmMu.Unlock()
	t, ok := farmTrackers[ecoKey]
	if !ok {
		t = &farmActivity{}
		farmTrackers[ecoKey] = t
	}
	t.ChatMsgs++
	t.StreakNoChat = 0
	if t.NightFarms > 0 {
		t.NightFarms = 0
	}
	t.LastSeenAt = time.Now()
}

// ConsumeDailyWordReward checks and increments the daily rewarded wins counter for /forca and /anagrama.
// Returns (allowed, currentCount, cap).
func ConsumeDailyWordReward(ecoKey string) (bool, int, int) {
	today := CuiabaNow().Format("2006-01-02")
	key := today + "|" + ecoKey

	antiFarmMu.Lock()
	defer antiFarmMu.Unlock()

	// Prune stale days occasionally
	if len(dailyWordCount) > 500 {
		for k := range dailyWordCount {
			if !strings.HasPrefix(k, today+"|") {
				delete(dailyWordCount, k)
			}
		}
	}

	cur := dailyWordCount[key]
	if cur >= DailyWordGameRewardCap {
		return false, cur, DailyWordGameRewardCap
	}
	dailyWordCount[key] = cur + 1
	return true, cur + 1, DailyWordGameRewardCap
}

func makeHumanChallenge() (string, int) {
	kind := rand.Intn(3)
	switch kind {
	case 0:
		a := rand.Intn(14) + 3
		b := rand.Intn(14) + 2
		templates := []string{
			fmt.Sprintf("quanto é *%d mais %d*?", a, b),
			fmt.Sprintf("some *%d* com *%d*", a, b),
			fmt.Sprintf("qual o resultado de *%d + %d*?", a, b),
		}
		return templates[rand.Intn(len(templates))], a + b
	case 1:
		a := rand.Intn(15) + 10
		b := rand.Intn(9) + 2
		templates := []string{
			fmt.Sprintf("quanto é *%d menos %d*?", a, b),
			fmt.Sprintf("subtraia *%d* de *%d*", b, a),
			fmt.Sprintf("qual o resultado de *%d - %d*?", a, b),
		}
		return templates[rand.Intn(len(templates))], a - b
	default:
		a := rand.Intn(7) + 2
		b := rand.Intn(6) + 2
		templates := []string{
			fmt.Sprintf("quanto dá *%d vezes %d*?", a, b),
			fmt.Sprintf("multiplique *%d* por *%d*", a, b),
		}
		return templates[rand.Intn(len(templates))], a * b
	}
}

// isClockworkPattern checks if the last 4 /minerar intervals have <= 20s spread (classic Tasker/script timer)
func isClockworkPattern(times []time.Time) bool {
	if len(times) < 5 {
		return false
	}
	recent := times[len(times)-5:]
	minD := int64(1 << 60)
	maxD := int64(0)
	for i := 1; i < len(recent); i++ {
		d := int64(recent[i].Sub(recent[i-1]).Seconds())
		if d < 1180 || d > 2400 {
			return false
		}
		if d < minD {
			minD = d
		}
		if d > maxD {
			maxD = d
		}
	}
	return (maxD - minD) <= 20
}

// CheckAntiFarmBlitz records a farm action and determines whether to trigger a human Blitz check.
// If a Blitz is active/triggered, it returns (true, messageToSend) and holds the reward until /blitz <ans>.
// If the user failed/ignored 2 consecutive Blitzes, it auto-enables farm_banned_cmds in SQLite!
func CheckAntiFarmBlitz(ctx *Context, ecoKey, userPhone, cmdName string, coins, xp int) (bool, string) {
	if ctx.IsOwner {
		return false, ""
	}
	now := time.Now()
	cuiabaHour := CuiabaNow().Hour()

	antiFarmMu.Lock()
	t := getOrCreateTrackerLocked(ecoKey, userPhone)

	// 1. Check if a previous Blitz expired unanswered -> count as failure!
	if t.ActiveBlitz != nil {
		if now.Before(t.ActiveBlitz.ExpiresAt) {
			q := t.ActiveBlitz.Question
			rem := int(time.Until(t.ActiveBlitz.ExpiresAt).Seconds())
			antiFarmMu.Unlock()
			return true, fmt.Sprintf("🦁🚨 *BLITZ PENDENTE!* 🚨🦁\n\n@%s, você ainda precisa responder à verificação humana (%ds restantes):\n❓ %s\n👉 Digite `%sblitz <resposta>` para liberar seus ganhos!", userPhone, rem, q, ctx.Config.Prefix)
		}
		// Expired unanswered!
		t.ActiveBlitz = nil
		t.FailedBlitz++
		if t.FailedBlitz >= 2 {
			t.LastSuspicion = "Ignorou 2 Blitzes seguidas (Auto-Auditoria)"
			antiFarmMu.Unlock()
			_ = ctx.Storage.SetFarmBannedCmds(ecoKey, "forca,minerar,anagrama")
			return true, fmt.Sprintf("🦁🚫 *MALHA FINA AUTOMÁTICA ATIVADA!* 🚫🦁\n\n@%s ignorou *2 verificações humanas seguidas* — suspeita de script/automação!\n⚖️ Ganhos de `/minerar`, `/forca` e `/anagrama` foram **zerados automaticamente** até revisão do dono.", userPhone)
		}
	}

	t.TotalFarms++
	t.StreakNoChat++
	if cuiabaHour >= 2 && cuiabaHour < 6 {
		t.NightFarms++
	}

	reason := ""
	if cmdName == "minerar" {
		t.MineTimes = append(t.MineTimes, now)
		if len(t.MineTimes) > 6 {
			t.MineTimes = t.MineTimes[len(t.MineTimes)-6:]
		}
		if isClockworkPattern(t.MineTimes) {
			t.ClockworkHits++
			reason = "intervalos mecânicos idênticos (Relógio Suíço)"
		}
	}
	if reason == "" && t.NightFarms >= 4 {
		reason = "farm contínuo de madrugada (02h–06h) sem conversar"
	}
	if reason == "" && t.StreakNoChat >= 6 {
		reason = "muitos farms seguidos sem interação no chat"
	}

	if reason == "" {
		antiFarmMu.Unlock()
		return false, ""
	}

	q, ans := makeHumanChallenge()
	t.LastSuspicion = reason
	t.ActiveBlitz = &blitzChallenge{
		Question:     q,
		Answer:       ans,
		ExpiresAt:    now.Add(90 * time.Second),
		PendingCoins: coins,
		PendingXP:    xp,
		SourceCmd:    cmdName,
	}
	antiFarmMu.Unlock()

	_ = ctx.React("🦁")
	return true, fmt.Sprintf("🦁🚨 *BLITZ DA RECEITA FEDERAL!* 🚨🦁\n\n"+
		"@%s, a Malha Fina detectou atividade suspeita (%s)!\n\n"+
		"❓ *Prove que é humano:* %s\n"+
		"👉 Responda em até *90s* com: `%sblitz <número>`\n"+
		"🎁 Ao confirmar, você libera *+%d moedas* e *+%d XP* (+25 XP bônus)!\n"+
		"_(Ignorar/errar 2 vezes seguidas ativa auditoria automática.)_",
		userPhone, reason, q, ctx.Config.Prefix, coins, xp)
}

func RegisterAntiFarmCommands(r *Registry) {
	// /blitz <resposta> — Responder à verificação humana da Malha Fina
	r.Register(&Command{
		Name:         "blitz",
		Aliases:      []string{"verificar", "humano", "captcha"},
		Description:  "Responde à verificação humana da Blitz da Receita Federal para liberar ganhos retidos",
		Category:     "Economia & RPG",
		RequireGroup: true,
		Handler: func(ctx *Context) error {
			ecoKey := ctx.EcoKey(ctx.Sender)
			userPhone := ctx.GetUserPhone(ctx.Sender)

			if len(ctx.Args) == 0 {
				return ctx.ReplyQuoted(fmt.Sprintf("🦁 Informe o resultado da conta! Exemplo: `%sblitz 14`", ctx.Config.Prefix))
			}

			ans, err := strconv.Atoi(strings.TrimSpace(ctx.Args[0]))
			if err != nil {
				return ctx.ReplyQuoted("⚠️ Digite apenas o número da resposta!")
			}

			antiFarmMu.Lock()
			t, ok := farmTrackers[ecoKey]
			if !ok || t.ActiveBlitz == nil {
				antiFarmMu.Unlock()
				return ctx.ReplyQuoted("✅ Você não tem nenhuma Blitz pendente no momento!")
			}
			ch := t.ActiveBlitz
			if time.Now().After(ch.ExpiresAt) {
				t.ActiveBlitz = nil
				t.FailedBlitz++
				autoBan := t.FailedBlitz >= 2
				antiFarmMu.Unlock()
				if autoBan {
					_ = ctx.Storage.SetFarmBannedCmds(ecoKey, "forca,minerar,anagrama")
					return ctx.ReplyQuoted(fmt.Sprintf("⏰🚫 Tempo esgotado pela 2ª vez! @%s entrou automaticamente em *Auditoria Fiscal*.", userPhone))
				}
				return ctx.ReplyQuoted("⏰ Tempo da Blitz esgotado! Da próxima vez responda em até 90 segundos.")
			}

			if ans != ch.Answer {
				t.ActiveBlitz = nil
				t.FailedBlitz++
				autoBan := t.FailedBlitz >= 2
				antiFarmMu.Unlock()
				if autoBan {
					_ = ctx.Storage.SetFarmBannedCmds(ecoKey, "forca,minerar,anagrama")
					_ = ctx.React("🚫")
					return ctx.ReplyQuoted(fmt.Sprintf("❌🚫 Resposta errada pela 2ª vez! @%s entrou automaticamente em *Auditoria Fiscal* (`forca,minerar,anagrama` zerados).", userPhone))
				}
				_ = ctx.React("❌")
				return ctx.ReplyQuoted(fmt.Sprintf("❌ Resposta incorreta, @%s! A premiação retida foi perdida (1ª falha — na 2ª a conta entra em auditoria).", userPhone))
			}

			// Acertou! Libera prêmio + bônus de +25 XP
			coins := ch.PendingCoins
			xp := ch.PendingXP + 25
			t.ActiveBlitz = nil
			t.FailedBlitz = 0
			t.StreakNoChat = 0
			t.NightFarms = 0
			antiFarmMu.Unlock()

			if coins > 0 {
				_, _ = ctx.Storage.AddBalance(ecoKey, coins)
			}
			_, _, _, _ = ctx.Storage.AddXP(ecoKey, xp)

			_ = ctx.React("✅")
			return ctx.ReplyQuoted(fmt.Sprintf("✅🦁 *BLITZ APROVADA, CIDADÃO HONESTO!*\n\n@%s provou que não é robô!\n🎁 Liberado: *+%d moedas* 💰 | *+%d XP* ⭐ _(inclui +25 XP bônus)_", userPhone, coins, xp))
		},
	})

	// /suspeitos — Painel da Malha Fina (Exclusivo do Dono)
	r.Register(&Command{
		Name:         "suspeitos",
		Aliases:      []string{"malhafina", "antibot"},
		Description:  "Mostra jogadores do grupo com sinais de automação/script no RPG (Dono)",
		Category:     "Owner",
		RequireGroup: true,
		RequireOwner: true,
		Handler: func(ctx *Context) error {
			groupPrefix := ctx.Chat.ToNonAD().String() + "|"

			type suspectRow struct {
				phone     string
				score     int
				farms     int
				chats     int
				night     int
				clockwork int
				fails     int
				banned    bool
				reason    string
			}

			antiFarmMu.Lock()
			var list []suspectRow
			for key, t := range farmTrackers {
				if !strings.HasPrefix(key, groupPrefix) {
					continue
				}
				score := t.ClockworkHits*50 + t.FailedBlitz*40 + t.NightFarms*10 + t.StreakNoChat*5
				if t.TotalFarms >= 5 && t.ChatMsgs == 0 {
					score += 25
				}
				banned := ctx.Storage.IsFarmBanned(key, "minerar") || ctx.Storage.IsFarmBanned(key, "forca")
				if score > 0 || banned {
					phone := t.UserPhone
					if phone == "" {
						phone = strings.Split(ExtractUserJID(key), "@")[0]
					}
					list = append(list, suspectRow{
						phone:     phone,
						score:     score,
						farms:     t.TotalFarms,
						chats:     t.ChatMsgs,
						night:     t.NightFarms,
						clockwork: t.ClockworkHits,
						fails:     t.FailedBlitz,
						banned:    banned,
						reason:    t.LastSuspicion,
					})
				}
			}
			antiFarmMu.Unlock()

			if len(list) == 0 {
				return ctx.ReplyQuoted("🦁 *MALHA FINA DO GRUPO*\n\nNenhum comportamento suspeito detectado desde o último reinício do bot!")
			}

			sort.Slice(list, func(i, j int) bool {
				return list[i].score > list[j].score
			})
			if len(list) > 10 {
				list = list[:10]
			}

			var sb strings.Builder
			sb.WriteString("🦁 *MALHA FINA — SUSPEITOS*\n")
			sb.WriteString("──────────────────\n")
			for i, s := range list {
				tag := "⚠️"
				if s.banned {
					tag = "🚫 [AUDITADO]"
				}
				sb.WriteString(fmt.Sprintf("%d. %s @%s (Score %d)\n", i+1, tag, s.phone, s.score))
				sb.WriteString(fmt.Sprintf("   └ Farms: %d | Chat: %d | Madrug.: %d | Relógio: %d | Falhas: %d\n",
					s.farms, s.chats, s.night, s.clockwork, s.fails))
			}
			sb.WriteString("──────────────────\n")
			sb.WriteString(fmt.Sprintf("⚖️ Multar: `%smultar @alvo valor motivo`\n🚫 Zerar farm: `%sbloquearfarm @alvo forca,minerar`", ctx.Config.Prefix, ctx.Config.Prefix))
			_ = ctx.React("🦁")
			return ctx.ReplyQuoted(sb.String())
		},
	})
}
