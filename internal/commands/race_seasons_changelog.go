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

// --- 1. CORRIDA DE CAVALOS PvP (/corrida) ---

type raceHorse struct {
	Number int
	Emoji  string
	Name   string
}

var raceHorses = []raceHorse{
	{Number: 1, Emoji: "🐎", Name: "Relâmpago"},
	{Number: 2, Emoji: "🦄", Name: "Trovão"},
	{Number: 3, Emoji: "🦓", Name: "Pé-de-Pano"},
	{Number: 4, Emoji: "🐪", Name: "Bala-de-Prata"},
}

type raceBet struct {
	UserEcoKey string
	UserPhone  string
	HorseNum   int
	Amount     int
}

type activeRaceSession struct {
	sync.Mutex
	GroupJID  string
	Starter   string
	EntryBet  int
	Bets      map[string]raceBet // userEcoKey -> bet
	StartedAt time.Time
	Timer     *time.Timer
	Finished  bool
	ReplyFn   func(string) error
	Storage   *storage.DB
}

var (
	raceMu      sync.Mutex
	activeRaces = make(map[string]*activeRaceSession) // groupJID -> session
)

func resolveRace(sess *activeRaceSession) {
	sess.Lock()
	if sess.Finished {
		sess.Unlock()
		return
	}
	sess.Finished = true
	if sess.Timer != nil {
		sess.Timer.Stop()
	}
	bets := make([]raceBet, 0, len(sess.Bets))
	totalPot := 0
	for _, b := range sess.Bets {
		bets = append(bets, b)
		totalPot += b.Amount
	}
	sess.Unlock()

	raceMu.Lock()
	if curr, ok := activeRaces[sess.GroupJID]; ok && curr == sess {
		delete(activeRaces, sess.GroupJID)
	}
	raceMu.Unlock()

	if len(bets) == 0 {
		return
	}

	// Precisa de pelo menos 2 apostadores para valer a corrida; se só 1 entrou, devolve a aposta
	if len(bets) < 2 {
		for _, b := range bets {
			_, _ = sess.Storage.AddBalance(b.UserEcoKey, b.Amount)
		}
		_ = sess.ReplyFn("🏇 *CORRIDA CANCELADA!*\nApenas 1 jogador entrou na pista. A aposta foi 100% reembolsada!")
		return
	}

	winnerIdx := rand.Intn(len(raceHorses))
	winner := raceHorses[winnerIdx]

	var winners []raceBet
	for _, b := range bets {
		if b.HorseNum == winner.Number {
			winners = append(winners, b)
		}
	}

	// Monta visual da linha de chegada
	var track strings.Builder
	track.WriteString("🏁 *RESULTADO DA CORRIDA!*\n──────────────────\n")
	for _, h := range raceHorses {
		if h.Number == winner.Number {
			track.WriteString(fmt.Sprintf("🏆 *#%d %s %s* ━━━━━━━🏁 *CAMPEÃO!*\n", h.Number, h.Emoji, h.Name))
		} else {
			pos := rand.Intn(3) + 2
			dashes := strings.Repeat("━", pos)
			track.WriteString(fmt.Sprintf("▫️ #%d %s %s %s\n", h.Number, h.Emoji, h.Name, dashes))
		}
	}
	track.WriteString(fmt.Sprintf("\n💰 *Pote total acumulado:* *%d moedas* (%d apostadores)\n", totalPot, len(bets)))

	if len(winners) == 0 {
		// Ninguém apostou no vencedor -> reembolsa todo mundo (sem inflação e sem sumir moeda)
		for _, b := range bets {
			_, _ = sess.Storage.AddBalance(b.UserEcoKey, b.Amount)
		}
		track.WriteString("\n😅 *Zebra total!* Ninguém apostou no campeão — todas as apostas foram *100% reembolsadas*!")
		_ = sess.ReplyFn(track.String())
		return
	}

	share := totalPot / len(winners)
	track.WriteString(fmt.Sprintf("\n🎉 *VENCEDORES (+%d moedas cada):*\n", share))
	for _, w := range winners {
		_, _ = sess.Storage.AddBalance(w.UserEcoKey, share)
		_, _, _, _ = sess.Storage.AddXP(w.UserEcoKey, 25)
		track.WriteString(fmt.Sprintf("• 🥇 @%s\n", w.UserPhone))
	}

	_ = sess.ReplyFn(track.String())
}

// --- 2. TEMPORADAS MENSAIS & HALL DA FAMA ---

var ptMonths = map[time.Month]string{
	time.January:   "Janeiro",
	time.February:  "Fevereiro",
	time.March:     "Março",
	time.April:     "Abril",
	time.May:       "Maio",
	time.June:      "Junho",
	time.July:      "Julho",
	time.August:    "Agosto",
	time.September: "Setembro",
	time.October:   "Outubro",
	time.November:  "Novembro",
	time.December:  "Dezembro",
}

func currentSeasonLabel(t time.Time) string {
	return fmt.Sprintf("%s/%d", ptMonths[t.Month()], t.Year())
}

func prevSeasonLabel(t time.Time) string {
	prev := time.Date(t.Year(), t.Month()-1, 1, 0, 0, 0, 0, cuiabaLoc)
	return fmt.Sprintf("%s/%d", ptMonths[prev.Month()], prev.Year())
}

// FormatUserMedals returns permanent Hall of Fame medals string for a user in a group
func FormatUserMedals(db *storage.DB, groupJID, ecoKey string) string {
	if db == nil || groupJID == "" {
		return ""
	}
	g, s, b := db.GetUserMedals(groupJID, ecoKey)
	if g == 0 && s == 0 && b == 0 {
		return ""
	}
	var parts []string
	if g > 0 {
		parts = append(parts, fmt.Sprintf("🥇x%d", g))
	}
	if s > 0 {
		parts = append(parts, fmt.Sprintf("🥈x%d", s))
	}
	if b > 0 {
		parts = append(parts, fmt.Sprintf("🥉x%d", b))
	}
	return strings.Join(parts, " ")
}

// StartBankTaxLoop collects the daily 2% maintenance tax on bank accounts >= 1000
// (Cuiabá calendar day) and deposits it into each group's Central Bank vault.
func StartBankTaxLoop(db *storage.DB) {
	if db == nil {
		return
	}
	runOnce := func() {
		today := CuiabaNow().Format("2006-01-02")
		groups, err := db.GetAllActiveRPGGroupJIDs()
		if err != nil {
			return
		}
		for _, g := range groups {
			_, _, _ = db.CollectDailyBankTaxForGroup(g, today)
		}
	}
	go func() {
		runOnce()
		ticker := time.NewTicker(30 * time.Minute)
		defer ticker.Stop()
		for range ticker.C {
			runOnce()
		}
	}()
}

// StartSeasonRolloverLoop checks hourly whether it is the 1st of a new month (Cuiabá time)
// and automatically archives the previous month's Top 3 into the Hall of Fame + soft-resets coins/aura.
func StartSeasonRolloverLoop(db *storage.DB) {
	if db == nil {
		return
	}
	go func() {
		ticker := time.NewTicker(1 * time.Hour)
		defer ticker.Stop()
		for range ticker.C {
			now := CuiabaNow()
			if now.Day() != 1 {
				continue
			}
			label := prevSeasonLabel(now)
			groups, err := db.GetAllActiveRPGGroupJIDs()
			if err != nil {
				continue
			}
			for _, g := range groups {
				if db.GetLastSeason(g) == label {
					continue
				}
				_, _ = db.CloseSeasonForGroup(g, label)
			}
		}
	}()
}

// --- 3. CHANGELOG PADRÃO (/mudancas, /changelog) ---

const defaultChangelogText = "📋 *PATCH 03/12 — BALANCEAMENTO & NOVIDADES DO RPG* 📋\n\n" +
	"⚖️ *Economia & Crimes Rebalanceados:*\n" +
	"• Assaltos estavam muito lentos: reduzimos o cooldown de `/assaltar` (25m), `/assaltarbanco` (45m) e `/d20` (15m) para incentivar a treta!\n" +
	"• Diminuímos o ganho de moedas nos jogos (`/daily`, `/anagrama`, `/forca`, `/minerar` e `/raspadinha`) e o teto de ganhos altos nos crimes pros espertinhos que ficavam farmando de madrugada.\n\n" +
	"🆕 *Sistemas Novos no Ar:*\n" +
	"• ⛏️ *Picaretas (`/picareta`):* evolua da Madeira até Netherita para multiplicar ganhos e sorte na mineração!\n" +
	"• 🔥 *Evento Fim de Semana (`/evento`):* 2x Moedas & 2x XP todo Sábado e Domingo (horário de Cuiabá/MT).\n" +
	"• 🎭 *Classes (`/classe`):* escolha entre Ladrão, Minerador, Advogado ou Segurança (1x por semana).\n" +
	"• 🤠 *Procurados (`/procurado @alvo valor`):* coloque prêmio pela cabeça de quem te roubou!\n" +
	"• 🥷 *Quadrilha (`/quadrilha @parceiro`):* assalte o Banco Central em dupla (50/50 ou cadeia juntos!).\n" +
	"• 🏇 *Corrida de Cavalos (`/corrida`):* apostas coletivas PvP no grupo!\n" +
	"• 🏆 *Temporadas & Hall da Fama (`/hall` / `/temporada`):* pódio mensal permanente com medalhas no perfil."

func RegisterRaceSeasonChangelogCommands(r *Registry) {
	// 1. /corrida [valor | 1..4 | iniciar]
	r.Register(&Command{
		Name:         "corrida",
		Aliases:      []string{"cavalos", "corridadecavalos", "race"},
		Description:  "Corrida de cavalos PvP coletiva no grupo (sem inflação — pote dividido entre vencedores)",
		Category:     "Jogos",
		RequireGroup: true,
		Handler: func(ctx *Context) error {
			groupJID := ctx.Chat.ToNonAD().String()
			userKey := ctx.EcoKey(ctx.Sender)
			userPhone := ctx.GetUserPhone(ctx.Sender)

			if imp, rem := isUserImprisoned(userKey); imp {
				return ctx.ReplyQuoted(fmt.Sprintf("🚨 Você está preso (restam %dm) e não pode apostar na corrida!", rem))
			}

			raceMu.Lock()
			sess, exists := activeRaces[groupJID]
			raceMu.Unlock()

			// Se já existe corrida aberta
			if exists {
				if len(ctx.Args) == 0 {
					sess.Lock()
					count := len(sess.Bets)
					entry := sess.EntryBet
					sess.Unlock()
					var sb strings.Builder
					sb.WriteString(fmt.Sprintf("🏇 *CORRIDA ABERTA!* (Aposta: *%d moedas* | %d apostadores)\n\n", entry, count))
					for _, h := range raceHorses {
						sb.WriteString(fmt.Sprintf("*%d* — %s %s\n", h.Number, h.Emoji, h.Name))
					}
					sb.WriteString(fmt.Sprintf("\n👉 Escolha seu cavalo: `%scorrida <1|2|3|4>`", ctx.Config.Prefix))
					return ctx.ReplyQuoted(sb.String())
				}

				arg := strings.ToLower(strings.TrimSpace(ctx.Args[0]))
				if arg == "iniciar" || arg == "start" || arg == "comecar" || arg == "começar" {
					if sess.Starter != userKey && !ctx.IsOwner {
						return ctx.ReplyQuoted("⚠️ Apenas quem abriu a corrida (ou o dono) pode largar antes do tempo!")
					}
					go resolveRace(sess)
					return nil
				}

				horseNum, err := strconv.Atoi(arg)
				if err != nil || horseNum < 1 || horseNum > len(raceHorses) {
					return ctx.ReplyQuoted(fmt.Sprintf("⚠️ Escolha um cavalo de *1 a 4*!\nEx.: `%scorrida 2`", ctx.Config.Prefix))
				}

				sess.Lock()
				if sess.Finished {
					sess.Unlock()
					return ctx.ReplyQuoted("🏁 Essa corrida já foi encerrada!")
				}
				if _, already := sess.Bets[userKey]; already {
					sess.Unlock()
					return ctx.ReplyQuoted("⚠️ Você já apostou nessa corrida! Aguarde a largada.")
				}
				entry := sess.EntryBet
				sess.Unlock()

				eco, _ := ctx.Storage.GetUserEconomy(userKey)
				if eco == nil || eco.Balance < entry {
					curr := 0
					if eco != nil {
						curr = eco.Balance
					}
					return ctx.ReplyQuoted(fmt.Sprintf("💸 Saldo insuficiente na carteira! A entrada desta corrida é *%d moedas* (seu saldo: *%d moedas*).", entry, curr))
				}

				_, _ = ctx.Storage.AddBalance(userKey, -entry)
				sess.Lock()
				if sess.Finished {
					sess.Unlock()
					_, _ = ctx.Storage.AddBalance(userKey, entry)
					return ctx.ReplyQuoted("🏁 A corrida acabou de largar! Sua aposta foi devolvida.")
				}
				sess.Bets[userKey] = raceBet{
					UserEcoKey: userKey,
					UserPhone:  userPhone,
					HorseNum:   horseNum,
					Amount:     entry,
				}
				totalBets := len(sess.Bets)
				sess.Unlock()

				h := raceHorses[horseNum-1]
				_ = ctx.React(h.Emoji)
				return ctx.ReplyQuoted(fmt.Sprintf("🎟️ @%s apostou *%d moedas* no *#%d %s %s*! _(Total na pista: %d jogadores | Pote: %d moedas)_", userPhone, entry, h.Number, h.Emoji, h.Name, totalBets, totalBets*entry))
			}

			// Abrir nova corrida
			entryBet := 100
			if len(ctx.Args) > 0 {
				if v, err := strconv.Atoi(ctx.Args[0]); err == nil && v > 0 {
					entryBet = v
				}
			}
			if entryBet < 50 || entryBet > 2000 {
				return ctx.ReplyQuoted("⚠️ O valor da aposta da corrida deve ser entre *50* e *2.000 moedas*!\nEx.: `" + ctx.Config.Prefix + "corrida 150`")
			}

			newSess := &activeRaceSession{
				GroupJID:  groupJID,
				Starter:   userKey,
				EntryBet:  entryBet,
				Bets:      make(map[string]raceBet),
				StartedAt: time.Now(),
				ReplyFn:   ctx.Reply,
				Storage:   ctx.Storage,
			}
			newSess.Timer = time.AfterFunc(45*time.Second, func() {
				resolveRace(newSess)
			})

			raceMu.Lock()
			activeRaces[groupJID] = newSess
			raceMu.Unlock()

			var sb strings.Builder
			sb.WriteString("🏇🔥 *CORRIDA DE CAVALOS ABERTA!* 🔥🏇\n\n")
			sb.WriteString(fmt.Sprintf("💵 *Valor da aposta:* *%d moedas*\n", entryBet))
			sb.WriteString("⏳ *Largada automática em:* *45 segundos*\n\n")
			for _, h := range raceHorses {
				sb.WriteString(fmt.Sprintf("*%d* — %s *%s*\n", h.Number, h.Emoji, h.Name))
			}
			sb.WriteString(fmt.Sprintf("\n👉 Entre apostando no seu cavalo: `%scorrida <1|2|3|4>`\n⚡ O criador pode adiantar com `%scorrida iniciar`.", ctx.Config.Prefix, ctx.Config.Prefix))
			_ = ctx.React("🏇")
			return ctx.ReplyQuoted(sb.String())
		},
	})

	// 2. /hall — Hall da Fama das Temporadas Mensais
	r.Register(&Command{
		Name:         "hall",
		Aliases:      []string{"halldafama", "fama", "medalhas"},
		Description:  "Mostra o Hall da Fama com os campeões das temporadas mensais do grupo",
		Category:     "Economia & RPG",
		RequireGroup: true,
		Handler: func(ctx *Context) error {
			groupJID := ctx.Chat.ToNonAD().String()
			entries, err := ctx.Storage.GetHallOfFame(groupJID, 15)
			if err != nil {
				return ctx.ReplyQuoted("❌ Erro ao consultar o Hall da Fama.")
			}
			if len(entries) == 0 {
				now := CuiabaNow()
				return ctx.ReplyQuoted(fmt.Sprintf("🏆 *HALL DA FAMA — TEMPORADAS* 🏆\n\nAinda não há temporadas encerradas neste grupo!\n📅 *Temporada atual:* *%s*\n\nNo dia *1º de cada mês* (horário de Cuiabá), o Top 3 de patrimônio é eternizado aqui com medalhas permanentes no perfil!", currentSeasonLabel(now)))
			}

			var sb strings.Builder
			sb.WriteString("🏆✨ *HALL DA FAMA DO GRUPO* ✨🏆\n\n")
			lastLabel := ""
			medals := []string{"🥇", "🥈", "🥉"}
			for _, e := range entries {
				if e.SeasonLabel != lastLabel {
					if lastLabel != "" {
						sb.WriteString("\n")
					}
					sb.WriteString(fmt.Sprintf("📅 *Temporada %s:*\n", e.SeasonLabel))
					lastLabel = e.SeasonLabel
				}
				m := "🏅"
				if e.RankPos >= 1 && e.RankPos <= 3 {
					m = medals[e.RankPos-1]
				}
				phone := strings.Split(ExtractUserJID(e.UserJID), "@")[0]
				sb.WriteString(fmt.Sprintf("  %s @%s — 💎 *%d moedas* (Nv.%d | ✨%d)\n", m, phone, e.Wealth, e.Level, e.Aura))
			}
			_ = ctx.React("🏆")
			return ctx.ReplyQuoted(sb.String())
		},
	})

	// 3. /temporada [fechar] — Info da temporada atual (+ encerramento manual pelo dono)
	r.Register(&Command{
		Name:         "temporada",
		Aliases:      []string{"season", "seasons"},
		Description:  "Mostra a temporada mensal atual e quanto falta para o fechamento do pódio",
		Category:     "Economia & RPG",
		RequireGroup: true,
		Handler: func(ctx *Context) error {
			groupJID := ctx.Chat.ToNonAD().String()
			now := CuiabaNow()
			seasonName := currentSeasonLabel(now)

			if len(ctx.Args) > 0 && strings.EqualFold(ctx.Args[0], "fechar") && ctx.IsOwner {
				podium, err := ctx.Storage.CloseSeasonForGroup(groupJID, seasonName)
				if err != nil {
					return ctx.ReplyQuoted(fmt.Sprintf("❌ Erro ao fechar temporada: %v", err))
				}
				var sb strings.Builder
				sb.WriteString(fmt.Sprintf("🏆🎉 *TEMPORADA %s ENCERRADA!* 🎉🏆\n\n", strings.ToUpper(seasonName)))
				medals := []string{"🥇", "🥈", "🥉"}
				for i, p := range podium {
					phone := strings.Split(ExtractUserJID(p.UserJID), "@")[0]
					sb.WriteString(fmt.Sprintf("%s @%s — *%d moedas* (Nv.%d)\n", medals[i], phone, p.Wealth, p.Level))
				}
				sb.WriteString("\n✨ Pódio eternizado no `/hall`! Moedas e Aura foram resetadas para a nova disputa (Níveis, Picaretas, Classes, Títulos e Medalhas preservados!).")
				_ = ctx.React("🏆")
				return ctx.ReplyQuoted(sb.String())
			}

			nextMonth := time.Date(now.Year(), now.Month()+1, 1, 0, 0, 0, 0, cuiabaLoc)
			rem := formatDurationPT(time.Until(nextMonth))
			_ = ctx.React("📅")
			return ctx.ReplyQuoted(fmt.Sprintf("📅 *TEMPORADA ATUAL: %s* 📅\n\n"+
				"⏳ *Encerra em:* *%s* (dia 01 às 00h — Cuiabá/MT)\n\n"+
				"🏆 *O que acontece na virada do mês:*\n"+
				"• O *Top 3* de patrimônio entra para o `/hall` com medalhas permanentes (`🥇🥈🥉`) no perfil!\n"+
				"• *Reset suave:* Moedas e Aura reiniciam para nova corrida pelo Top 1.\n"+
				"• *Preservados:* Nível/XP, Picareta, Classe, Títulos VIP, Casamentos e Medalhas!",
				seasonName, rem))
		},
	})

	// 4. /mudancas / /changelog [set|editar <texto>] — Patch Notes editáveis pelo dono
	r.Register(&Command{
		Name:        "changelog",
		Aliases:     []string{"mudancas", "mudanças", "patch", "novidades", "updates"},
		Description: "Mostra as últimas mudanças e atualizações do bot (dono pode editar com /changelog set <texto>)",
		Category:    "Utilidades",
		Handler: func(ctx *Context) error {
			if len(ctx.Args) > 0 {
				sub := strings.ToLower(strings.TrimSpace(ctx.Args[0]))
				if sub == "set" || sub == "editar" || sub == "atualizar" {
					if !ctx.IsOwner {
						return ctx.ReplyQuoted("🔒 Apenas o dono do bot pode atualizar o changelog.")
					}
					// Extrai texto preservando quebras de linha após o subcomando
					bodyLower := strings.ToLower(ctx.Body)
					cmdToken := strings.ToLower(ctx.Command)
					searchFrom := 0
					if cIdx := strings.Index(bodyLower, cmdToken); cIdx >= 0 {
						searchFrom = cIdx + len(cmdToken)
					}
					newText := ""
					if sIdx := strings.Index(bodyLower[searchFrom:], sub); sIdx >= 0 {
						newText = strings.TrimSpace(ctx.Body[searchFrom+sIdx+len(sub):])
					} else if len(ctx.Args) > 1 {
						newText = strings.TrimSpace(strings.Join(ctx.Args[1:], " "))
					}
					if newText == "" {
						return ctx.ReplyQuoted(fmt.Sprintf("⚠️ Envie o texto das mudanças!\nExemplo:\n`%schangelog set Patch 04/12\\n- Novidade 1\\n- Novidade 2`", ctx.Config.Prefix))
					}
					if err := ctx.Storage.SetChangelog(newText); err != nil {
						return ctx.ReplyQuoted(fmt.Sprintf("❌ Erro ao salvar changelog: %v", err))
					}
					_ = ctx.React("✅")
					return ctx.ReplyQuoted("✅ *Changelog atualizado com sucesso!* Todos já podem consultar com `" + ctx.Config.Prefix + "mudancas` ou `" + ctx.Config.Prefix + "changelog`.")
				}
			}

			content, _ := ctx.Storage.GetChangelog()
			if strings.TrimSpace(content) == "" {
				content = defaultChangelogText
			}
			_ = ctx.React("📋")
			return ctx.ReplyQuoted(content)
		},
	})
}
