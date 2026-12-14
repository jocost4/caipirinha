package commands

import (
	"fmt"
	"math/rand"
	"strings"
	"sync"
	"time"
)

// Anagram Game Session
type AnagramSession struct {
	sync.Mutex
	Original  string
	Scrambled string
	Clue      string
	StartedAt time.Time
}

// Hangman Game Session
type HangmanSession struct {
	sync.Mutex
	Word           string
	Clue           string
	GuessedLetters map[rune]bool
	WrongGuesses   int
	MaxWrong       int
	StartedAt      time.Time
}

var (
	anagramMutex sync.Mutex
	activeAnagrams = make(map[string]*AnagramSession) // groupJID -> session

	hangmanMutex sync.Mutex
	activeHangmans = make(map[string]*HangmanSession) // groupJID -> session
)

type WordItem struct {
	Original string
	Clue string
}


var ptAccentReplacer = strings.NewReplacer(
	"Á", "A", "À", "A", "Â", "A", "Ã", "A", "Ä", "A",
	"É", "E", "È", "E", "Ê", "E", "Ë", "E",
	"Í", "I", "Ì", "I", "Î", "I", "Ï", "I",
	"Ó", "O", "Ò", "O", "Ô", "O", "Õ", "O", "Ö", "O",
	"Ú", "U", "Ù", "U", "Û", "U", "Ü", "U",
	"Ç", "C",
)

func normalizePTWord(s string) string {
	return ptAccentReplacer.Replace(strings.ToUpper(strings.TrimSpace(s)))
}

func scrambleWord(s string) string {
	runes := []rune(s)
	for i := range runes {
		j := rand.Intn(len(runes))
		runes[i], runes[j] = runes[j], runes[i]
	}
	res := string(runes)
	if res == s && len(runes) > 1 {
		// Swap first two if happened to be identical
		runes[0], runes[1] = runes[1], runes[0]
		res = string(runes)
	}
	return res
}

var hangmanStages = []string{
	`
  +---+
  |   |
      |
      |
      |
      |
=========`,
	`
  +---+
  |   |
  O   |
      |
      |
      |
=========`,
	`
  +---+
  |   |
  O   |
  |   |
      |
      |
=========`,
	`
  +---+
  |   |
  O   |
 /|   |
      |
      |
=========`,
	`
  +---+
  |   |
  O   |
 /|\  |
      |
      |
=========`,
	`
  +---+
  |   |
  O   |
 /|\  |
 /    |
      |
=========`,
	`
  +---+
  |   |
  O   |
 /|\  |
 / \  |
      |
=========`,
}

func RegisterRPGGameCommands(r *Registry) {
	// !anagrama [resposta opcional]
	r.Register(&Command{
		Name:         "anagrama",
		Aliases:      []string{"palavra", "ana"},
		Description:  "Inicia ou responde a um jogo de anagrama no grupo",
		Category:     "Jogos & RPG",
		RequireGroup: true,
		Handler: func(ctx *Context) error {
			groupJID := ctx.Chat.ToNonAD().String()

			anagramMutex.Lock()
			sess, exists := activeAnagrams[groupJID]
			if exists && time.Since(sess.StartedAt) > 10*time.Minute {
				delete(activeAnagrams, groupJID)
				exists = false
				sess = nil
			}
			anagramMutex.Unlock()

			// Case 1: Answering an ongoing anagram
			if len(ctx.Args) > 0 {
				if !exists {
					return ctx.ReplyQuoted(fmt.Sprintf("⚠️ Não há nenhum anagrama ativo no momento! Comece um com `%sanagrama`.", ctx.Config.Prefix))
				}

				guess := normalizePTWord(ctx.Args[0])
				if guess == sess.Original {
					anagramMutex.Lock()
					// Double check under lock to avoid TOCTOU double payout
					curr, stillActive := activeAnagrams[groupJID]
					if !stillActive || curr != sess {
						anagramMutex.Unlock()
						return ctx.ReplyQuoted("⚡ Outro membro acabou de responder esse anagrama!")
					}
					delete(activeAnagrams, groupJID)
					anagramMutex.Unlock()

					rewardCoins, rewardXP, isWeekend := ApplyWeekendBonus(60, 35)
					userJID := ctx.EcoKey(ctx.Sender)
					extraNote := ""
					if ctx.Storage.IsFarmBanned(userJID, "anagrama") {
						rewardCoins = 0
						rewardXP = 0
						extraNote = "\n⚖️ *Conta sob auditoria da Receita Federal:* ganhos zerados!"
					} else if okDay, _, capDay := ConsumeDailyWordReward(userJID); !okDay {
						rewardCoins = 0
						rewardXP = 10
						extraNote = fmt.Sprintf("\n📊 *Limite diário (%d/%d) de jogos de palavras atingido* (+10 XP simbólico).", capDay, capDay)
					} else if held, blitzMsg := CheckAntiFarmBlitz(ctx, userJID, ctx.GetUserPhone(ctx.Sender), "anagrama", rewardCoins, rewardXP); held {
						return ctx.ReplyQuoted(blitzMsg)
					}
					if rewardCoins > 0 {
						_, _ = ctx.Storage.AddBalance(userJID, rewardCoins)
					}
					var newLevel int
					var leveledUp bool
					if rewardXP > 0 {
						_, newLevel, leveledUp, _ = ctx.Storage.AddXP(userJID, rewardXP)
					}

					_ = ctx.React("🎉")
					eventTag := ""
					if isWeekend && extraNote == "" {
						eventTag = "\n🔥 *Evento Fim de Semana (2x) ativo!*"
					}
					msg := fmt.Sprintf("🎊 *PARABÉNS @%s!* 🎊\n\nVocê decifrou o anagrama!\n🔤 Palavra: *%s*\n\n🎁 Recompensas: +%d Moedas 💰 | +%d XP ⭐%s%s",
						ctx.GetUserPhone(ctx.Sender), sess.Original, rewardCoins, rewardXP, eventTag, extraNote)
					if leveledUp {
						msg += fmt.Sprintf("\n🎖️ *SUBIU DE NÍVEL!* Você agora é Nível *%d* (%s)!", newLevel, GetMilitaryRank(newLevel))
					}
					return ctx.ReplyQuoted(msg)
				}

				_ = ctx.React("❌")
				return ctx.ReplyQuoted(fmt.Sprintf("❌ Resposta incorreta, @%s! Tente novamente decifrar: *%s*", ctx.GetUserPhone(ctx.Sender), sess.Scrambled))
			}

			// Case 2: Starting a new anagram or showing active one
			if exists {
				return ctx.ReplyQuoted(fmt.Sprintf("⏳ Já existe um anagrama rolando neste grupo!\n\n🔤 Embaralhada: *%s*\n💡 Dica: *%s*\n\nResponda com `%sanagrama [palavra]`!", sess.Scrambled, sess.Clue, ctx.Config.Prefix))
			}

			// Pick a random word from this group's non-repeating persisted deck
			item, pos, total := getRandomWordNoRepeatForDeck(ctx.Storage, groupJID+"|anagrama")
			scrambled := scrambleWord(item.Original)

			newSess := &AnagramSession{
				Original:  item.Original,
				Scrambled: scrambled,
				Clue:      item.Clue,
				StartedAt: time.Now(),
			}

			anagramMutex.Lock()
			activeAnagrams[groupJID] = newSess
			anagramMutex.Unlock()

			_ = ctx.React("🔤")
			previewCoins, previewXP, isWeekend := ApplyWeekendBonus(60, 35)
			eventTag := ""
			if isWeekend {
				eventTag = " _(🔥 2x Fim de Semana!)_"
			}
			msg := fmt.Sprintf("🧩 *DESAFIO: ANAGRAMA*\n"+
				"──────────────────\n"+
				"🔤 Letras: 👉 *%s* 👈\n"+
				"💡 Dica: _%s_\n"+
				"📚 Rodada: *#%d/%d*\n"+
				"🎁 Prêmio: *+%d* 💰 | *+%d XP* ⭐%s\n"+
				"──────────────────\n"+
				"⏳ Responder: `%sanagrama [palavra]`",
				scrambled, item.Clue, pos, total, previewCoins, previewXP, eventTag, ctx.Config.Prefix)
			return ctx.ReplyQuoted(msg)
		},
	})

	// !forca [letra / palavra / reiniciar]
	r.Register(&Command{
		Name:         "forca",
		Aliases:      []string{"hangman", "jogodaforca"},
		Description:  "Joga o clássico Jogo da Forca com os membros do grupo",
		Category:     "Jogos & RPG",
		RequireGroup: true,
		Handler: func(ctx *Context) error {
			groupJID := ctx.Chat.ToNonAD().String()

			hangmanMutex.Lock()
			sess, exists := activeHangmans[groupJID]
			if exists && time.Since(sess.StartedAt) > 15*time.Minute {
				delete(activeHangmans, groupJID)
				exists = false
				sess = nil
			}
			hangmanMutex.Unlock()

			// If no session exists or user typed !forca novo / !forca reset
			if !exists || (len(ctx.Args) > 0 && (ctx.Args[0] == "novo" || ctx.Args[0] == "reset")) {
				item, _, _ := getRandomWordNoRepeatForDeck(ctx.Storage, groupJID+"|forca")
				newSess := &HangmanSession{
					Word:           item.Original,
					Clue:           item.Clue,
					GuessedLetters: make(map[rune]bool),
					WrongGuesses:   0,
					MaxWrong:       6,
					StartedAt:      time.Now(),
				}

				hangmanMutex.Lock()
				activeHangmans[groupJID] = newSess
				hangmanMutex.Unlock()

				_ = ctx.React("🪢")
				display := renderWord(newSess.Word, newSess.GuessedLetters)
				msg := fmt.Sprintf("🪢 *JOGO DA FORCA INICIADO!* 🪢\n```%s```\n\n"+
					"Palavra: *%s* (%d letras)\n"+
					"💡 Dica: *%s*\n\n"+
					"Palpite uma letra com: `%sforca [letra]`",
					hangmanStages[0], display, len([]rune(newSess.Word)), newSess.Clue, ctx.Config.Prefix)
				return ctx.ReplyQuoted(msg)
			}

			sess.Lock()
			defer sess.Unlock()

			// If no letter provided, display current state
			if len(ctx.Args) == 0 {
				display := renderWord(sess.Word, sess.GuessedLetters)
				stage := hangmanStages[sess.WrongGuesses]
				msg := fmt.Sprintf("🪢 *JOGO DA FORCA EM ANDAMENTO* 🪢\n```%s```\n\n"+
					"Palavra: *%s*\n"+
					"💡 Dica: *%s*\n"+
					"Erros: *%d / %d*\n\n"+
					"Palpite uma letra com: `%sforca [letra]`",
					stage, display, sess.Clue, sess.WrongGuesses, sess.MaxWrong, ctx.Config.Prefix)
				return ctx.ReplyQuoted(msg)
			}

			input := strings.ToUpper(strings.TrimSpace(ctx.Args[0]))
			inputRunes := []rune(input)

			// Case: Direct full word guess
			if len(inputRunes) > 1 {
				if input == sess.Word {
					hangmanMutex.Lock()
					curr, stillActive := activeHangmans[groupJID]
					if !stillActive || curr != sess {
						hangmanMutex.Unlock()
						return ctx.ReplyQuoted("⚡ Outro membro acabou de finalizar o jogo da forca!")
					}
					delete(activeHangmans, groupJID)
					hangmanMutex.Unlock()

					rewardCoins, rewardXP, isWeekend := ApplyWeekendBonus(80, 45)
					userJID := ctx.EcoKey(ctx.Sender)
					auditNote := ""
					if ctx.Storage.IsFarmBanned(userJID, "forca") {
						rewardCoins = 0
						rewardXP = 0
						auditNote = "\n⚖️ *Conta sob auditoria da Receita Federal:* ganhos zerados!"
					} else if okDay, _, capDay := ConsumeDailyWordReward(userJID); !okDay {
						rewardCoins = 0
						rewardXP = 10
						auditNote = fmt.Sprintf("\n📊 *Limite diário (%d/%d) de jogos de palavras atingido* (+10 XP simbólico).", capDay, capDay)
					} else if held, blitzMsg := CheckAntiFarmBlitz(ctx, userJID, ctx.GetUserPhone(ctx.Sender), "forca", rewardCoins, rewardXP); held {
						return ctx.ReplyQuoted(blitzMsg)
					}
					if rewardCoins > 0 {
						_, _ = ctx.Storage.AddBalance(userJID, rewardCoins)
					}
					if rewardXP > 0 {
						_, _, _, _ = ctx.Storage.AddXP(userJID, rewardXP)
					}

					_ = ctx.React("👑")
					eventTag := ""
					if isWeekend && auditNote == "" {
						eventTag = " _(🔥 2x Fim de Semana!)_"
					}
					return ctx.ReplyQuoted(fmt.Sprintf("🎉 *GENIAL!* @%s acertou a palavra secreta na lata!\nPalavra: *%s*\n\n🎁 Recompensa: +%d Moedas | +%d XP%s%s", ctx.GetUserPhone(ctx.Sender), sess.Word, rewardCoins, rewardXP, eventTag, auditNote))
				}
				sess.WrongGuesses++
			} else {
				// Single letter guess
				letter := inputRunes[0]
				if sess.GuessedLetters[letter] {
					return ctx.ReplyQuoted(fmt.Sprintf("⚠️ A letra '%c' já foi tentada anteriormente!", letter))
				}
				sess.GuessedLetters[letter] = true

				if !strings.ContainsRune(sess.Word, letter) {
					sess.WrongGuesses++
				}
			}

			// Check win
			hasWon := true
			for _, r := range sess.Word {
				if !sess.GuessedLetters[r] {
					hasWon = false
					break
				}
			}

			if hasWon {
				hangmanMutex.Lock()
				curr, stillActive := activeHangmans[groupJID]
				if !stillActive || curr != sess {
					hangmanMutex.Unlock()
					return ctx.ReplyQuoted("⚡ Outro membro acabou de finalizar o jogo da forca!")
				}
				delete(activeHangmans, groupJID)
				hangmanMutex.Unlock()

				rewardCoins, rewardXP, isWeekend := ApplyWeekendBonus(70, 40)
				userJID := ctx.EcoKey(ctx.Sender)
				auditNote := ""
				if ctx.Storage.IsFarmBanned(userJID, "forca") {
					rewardCoins = 0
					rewardXP = 0
					auditNote = "\n⚖️ *Conta sob auditoria da Receita Federal:* ganhos zerados!"
				} else if okDay, _, capDay := ConsumeDailyWordReward(userJID); !okDay {
					rewardCoins = 0
					rewardXP = 10
					auditNote = fmt.Sprintf("\n📊 *Limite diário (%d/%d) de jogos de palavras atingido* (+10 XP simbólico).", capDay, capDay)
				} else if held, blitzMsg := CheckAntiFarmBlitz(ctx, userJID, ctx.GetUserPhone(ctx.Sender), "forca", rewardCoins, rewardXP); held {
					return ctx.ReplyQuoted(blitzMsg)
				}
				if rewardCoins > 0 {
					_, _ = ctx.Storage.AddBalance(userJID, rewardCoins)
				}
				if rewardXP > 0 {
					_, _, _, _ = ctx.Storage.AddXP(userJID, rewardXP)
				}

				_ = ctx.React("🏆")
				eventTag := ""
				if isWeekend && auditNote == "" {
					eventTag = " _(🔥 2x Fim de Semana!)_"
				}
				return ctx.ReplyQuoted(fmt.Sprintf("🎉 *VITÓRIA!* Todas as letras foram descobertas!\nPalavra: *%s*\n\n🎁 @%s e o grupo salvaram o enforcado! (+%d Moedas e +%d XP)%s%s", sess.Word, ctx.GetUserPhone(ctx.Sender), rewardCoins, rewardXP, eventTag, auditNote))
			}

			// Check game over
			if sess.WrongGuesses >= sess.MaxWrong {
				hangmanMutex.Lock()
				curr, stillActive := activeHangmans[groupJID]
				if !stillActive || curr != sess {
					hangmanMutex.Unlock()
					return nil
				}
				delete(activeHangmans, groupJID)
				hangmanMutex.Unlock()

				_ = ctx.React("⚰️")
				stage := hangmanStages[sess.MaxWrong]
				return ctx.ReplyQuoted(fmt.Sprintf("⚰️ *ENFORCADO! GAME OVER!* ⚰️\n```%s```\n\nA palavra secreta era: *%s*!\nComece um novo jogo com `%sforca novo`.", stage, sess.Word, ctx.Config.Prefix))
			}

			// Continue game
			display := renderWord(sess.Word, sess.GuessedLetters)
			stage := hangmanStages[sess.WrongGuesses]
			return ctx.ReplyQuoted(fmt.Sprintf("🪢 *FORCA* 🪢\n```%s```\n\n"+
				"Palavra: *%s*\n"+
				"Dica: *%s* | Erros: *%d / %d*\n"+
				"Envie `%sforca [letra]` para o próximo palpite!",
				stage, display, sess.Clue, sess.WrongGuesses, sess.MaxWrong, ctx.Config.Prefix))
		},
	})
}

func renderWord(word string, guessed map[rune]bool) string {
	var b strings.Builder
	for _, r := range word {
		if guessed[r] {
			b.WriteRune(r)
			b.WriteByte(' ')
		} else {
			b.WriteString("_ ")
		}
	}
	return strings.TrimSpace(b.String())
}
