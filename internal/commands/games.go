package commands

import (
	"context"
	"fmt"
	"math/rand"
	"strings"
	"sync"
	"time"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/types"
)

type RouletteState struct {
	ChambersLeft int
	BulletPos    int
	LastAction   time.Time
}

var (
	rouletteMutex  sync.Mutex
	rouletteStates = make(map[string]*RouletteState)
)

func RegisterGameCommands(r *Registry) {
	rand.Seed(time.Now().UnixNano())

	// Cassino / Caça-Níqueis
	r.Register(&Command{
		Name:        "cassino",
		Aliases:     []string{"spin", "slot", "slots"},
		Description: "Jogue no caça-níqueis virtual",
		Category:    "Jogos",
		Handler: func(ctx *Context) error {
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
			if len(ctx.Args) > 0 {
				escolha := strings.Title(strings.ToLower(ctx.Args[0]))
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

	// Pedra Papel Tesoura
	r.Register(&Command{
		Name:        "ppt",
		Aliases:     []string{"jokenpo", "pedra", "papel", "tesoura"},
		Description: "Jogue Pedra, Papel ou Tesoura contra o bot",
		Category:    "Jogos",
		Handler: func(ctx *Context) error {
			if len(ctx.Args) == 0 {
				return ctx.ReplyQuoted(fmt.Sprintf("⚠️ Escolha sua jogada! Use `%sppt pedra`, `%sppt papel` ou `%sppt tesoura`.", ctx.Config.Prefix, ctx.Config.Prefix, ctx.Config.Prefix))
			}

			opcoes := []string{"pedra", "papel", "tesoura"}
			emojis := map[string]string{"pedra": "🪨", "papel": "📄", "tesoura": "✂️"}

			userPlay := strings.ToLower(ctx.Args[0])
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
				msg += "🎉 *Você venceu! Parabéns!* 🏆"
			} else {
				msg += "🤖 *O bot venceu! Mais sorte na próxima.*"
			}

			return ctx.ReplyQuoted(msg)
		},
	})

	// Roleta Russa Sequencial por Grupo
	r.Register(&Command{
		Name:         "roleta",
		Aliases:      []string{"roletarussa"},
		Description:  "Gire o tambor e aperte o gatilho na roleta russa sequencial",
		Category:     "Jogos",
		RequireGroup: true,
		Handler: func(ctx *Context) error {
			_ = ctx.React("🔫")

			chatID := ctx.Chat.String()
			rouletteMutex.Lock()
			state, exists := rouletteStates[chatID]
			if !exists || state.ChambersLeft <= 0 || time.Since(state.LastAction) > 30*time.Minute {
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
				if ctx.Client != nil {
					isBotAdmin, _ := ctx.IsBotAdmin()
					if isBotAdmin {
						targetJID, isAdmin, isSuperAdmin := ctx.ResolveParticipant(ctx.Sender)
						if isSuperAdmin {
							return ctx.ReplyQuoted(fmt.Sprintf("💥 *POW!* O revólver disparou na câmara *%d/6*!\nVocê sobreviveu apenas porque é o Dono do grupo e o WhatsApp não permite te remover! 👑💀\n\n🔄 *O tambor foi recarregado com 6 novas câmaras.*", currentChamber))
						}
						if isAdmin {
							_, _ = ctx.Client.UpdateGroupParticipants(context.Background(), ctx.Chat, []types.JID{targetJID}, whatsmeow.ParticipantChangeDemote)
						}
						_, err := ctx.Client.UpdateGroupParticipants(context.Background(), ctx.Chat, []types.JID{targetJID}, whatsmeow.ParticipantChangeRemove)
						if err != nil && targetJID != ctx.Sender {
							_, _ = ctx.Client.UpdateGroupParticipants(context.Background(), ctx.Chat, []types.JID{ctx.Sender.ToNonAD()}, whatsmeow.ParticipantChangeRemove)
						}
						return ctx.ReplyQuoted(fmt.Sprintf("💥 *POW!* O revólver disparou na câmara *%d/6*!\nVocê não resistiu e foi removido do grupo! ⚰️\n\n🔄 *O tambor foi recarregado com 6 novas câmaras.*", currentChamber))
					}
				}
				return ctx.ReplyQuoted(fmt.Sprintf("💥 *POW!* O revólver disparou na câmara *%d/6*!\nVocê não sobreviveu! ⚰️ (O bot precisa ser admin para te remover)\n\n🔄 *O tambor foi recarregado com 6 novas câmaras.*", currentChamber))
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
}
