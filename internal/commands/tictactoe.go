package commands

import (
	"fmt"
	"math/rand"
	"strconv"
	"strings"
	"sync"
	"time"
)

type TTTGame struct {
	ChatID      string
	Player1     string
	Player1Name string
	Player2     string
	Player2Name string
	Board       [9]string
	Turn        string
	IsBot       bool
	BetAmount   int
	UpdatedAt   time.Time
}

var (
	tttGames   = make(map[string]*TTTGame)
	tttGamesMu sync.RWMutex
)

func renderBoard(board [9]string) string {
	numEmojis := []string{"1️⃣", "2️⃣", "3️⃣", "4️⃣", "5️⃣", "6️⃣", "7️⃣", "8️⃣", "9️⃣"}
	b := [9]string{}
	for i := 0; i < 9; i++ {
		if board[i] == "X" {
			b[i] = "❌"
		} else if board[i] == "O" {
			b[i] = "⭕"
		} else {
			b[i] = numEmojis[i]
		}
	}
	return fmt.Sprintf(" %s ┃ %s ┃ %s\n━━━╋━━━╋━━━\n %s ┃ %s ┃ %s\n━━━╋━━━╋━━━\n %s ┃ %s ┃ %s",
		b[0], b[1], b[2], b[3], b[4], b[5], b[6], b[7], b[8])
}

func checkWinner(b [9]string) string {
	lines := [][3]int{
		{0, 1, 2}, {3, 4, 5}, {6, 7, 8},
		{0, 3, 6}, {1, 4, 7}, {2, 5, 8},
		{0, 4, 8}, {2, 4, 6},
	}
	for _, l := range lines {
		if b[l[0]] != "" && b[l[0]] == b[l[1]] && b[l[1]] == b[l[2]] {
			return b[l[0]]
		}
	}
	for i := 0; i < 9; i++ {
		if b[i] == "" {
			return ""
		}
	}
	return "DRAW"
}

func botBestMove(b [9]string) int {
	for i := 0; i < 9; i++ {
		if b[i] == "" {
			bCopy := b
			bCopy[i] = "O"
			if checkWinner(bCopy) == "O" {
				return i
			}
		}
	}
	for i := 0; i < 9; i++ {
		if b[i] == "" {
			bCopy := b
			bCopy[i] = "X"
			if checkWinner(bCopy) == "X" {
				return i
			}
		}
	}
	if b[4] == "" {
		return 4
	}
	corners := []int{0, 2, 6, 8}
	rand.Shuffle(len(corners), func(i, j int) {
		corners[i], corners[j] = corners[j], corners[i]
	})
	for _, c := range corners {
		if b[c] == "" {
			return c
		}
	}
	for i := 0; i < 9; i++ {
		if b[i] == "" {
			return i
		}
	}
	return -1
}

func RegisterTicTacToeCommands(r *Registry) {
	r.Register(&Command{
		Name:         "tictactoe",
		Aliases:      []string{"ttt", "jogodavelha", "velha"},
		Description:  "Jogue Jogo da Velha contra um amigo ou bot (com ou sem aposta de moedas)",
		Category:     "Jogos",
		RequireGroup: true,
		Handler: func(ctx *Context) error {
			chatID := ctx.Chat.String()
			senderJID := ctx.Sender.ToNonAD().String()
			senderUser := ctx.GetUserPhone(ctx.Sender)

			if imprisoned, rem := isUserImprisoned(senderJID); imprisoned {
				_ = ctx.React("🚨")
				return ctx.ReplyQuoted(fmt.Sprintf("🚨 *VOCÊ ESTÁ PRESO!* 🔒⛓️\nVocê está na solitária cumprindo pena! Restam *%d minuto(s)* de prisão para poder jogar.", rem))
			}

			tttGamesMu.Lock()
			defer tttGamesMu.Unlock()

			game, hasGame := tttGames[chatID]

			if hasGame && time.Since(game.UpdatedAt) > 5*time.Minute {
				if game.BetAmount > 0 && ctx.Storage != nil {
					_, _ = ctx.Storage.AddBalance(game.Player1, game.BetAmount)
					if !game.IsBot && game.Player2 != "" {
						_, _ = ctx.Storage.AddBalance(game.Player2, game.BetAmount)
					}
				}
				delete(tttGames, chatID)
				hasGame = false
			}

			if len(ctx.Args) > 0 {
				cmdArg := strings.ToLower(ctx.Args[0])
				if cmdArg == "reset" || cmdArg == "desistir" || cmdArg == "parar" || cmdArg == "cancelar" {
					if !hasGame {
						return ctx.ReplyQuoted("⚠️ Não há nenhuma partida de Jogo da Velha em andamento neste chat.")
					}
					if senderJID != game.Player1 && senderJID != game.Player2 && !ctx.IsOwner {
						isAdmin, _ := ctx.IsSenderAdmin()
						if !isAdmin {
							return ctx.ReplyQuoted("⛔ Apenas os jogadores da partida ou um administrador do grupo podem cancelar o jogo!")
						}
					}
					refundMsg := ""
					if game.BetAmount > 0 && ctx.Storage != nil {
						_, _ = ctx.Storage.AddBalance(game.Player1, game.BetAmount)
						if !game.IsBot && game.Player2 != "" {
							_, _ = ctx.Storage.AddBalance(game.Player2, game.BetAmount)
						}
						refundMsg = fmt.Sprintf("\n💰 *Apostas devolvidas:* %d moedas reembolsadas aos participantes.", game.BetAmount)
					}
					delete(tttGames, chatID)
					return ctx.ReplyQuoted("🛑 Partida de Jogo da Velha encerrada/cancelada com sucesso!" + refundMsg)
				}
			}

			if hasGame {
				if len(ctx.Args) == 0 {
					boardStr := renderBoard(game.Board)
					turnName := game.Player1Name
					if game.Turn == game.Player2 {
						turnName = game.Player2Name
					}
					betStr := ""
					if game.BetAmount > 0 {
						betStr = fmt.Sprintf("\n💰 *Aposta:* %d moedas (Pote total: %d moedas)", game.BetAmount, game.BetAmount*2)
					}
					return ctx.ReplyQuoted(fmt.Sprintf("🎮 *Jogo da Velha em Andamento:*%s\n\n%s\n\n❌ Jogador 1: @%s\n⭕ Jogador 2: @%s\n\nVez de: *%s*\nPara jogar, digite `%sttt [1-9]`",
						betStr, boardStr, game.Player1Name, game.Player2Name, turnName, ctx.Config.Prefix))
				}

				pos, err := strconv.Atoi(ctx.Args[0])
				if err != nil || pos < 1 || pos > 9 {
					return ctx.ReplyQuoted(fmt.Sprintf("⚠️ Escolha uma casa de 1 a 9! Exemplo: `%sttt 5`", ctx.Config.Prefix))
				}
				idx := pos - 1

				if game.Turn != senderJID && game.Turn != senderUser {
					return ctx.ReplyQuoted("⏳ Não é a sua vez de jogar!")
				}

				if game.Board[idx] != "" {
					return ctx.ReplyQuoted("⚠️ Essa posição já foi preenchida! Escolha outra casa.")
				}

				mark := "X"
				if game.Turn == game.Player2 {
					mark = "O"
				}
				game.Board[idx] = mark
				game.UpdatedAt = time.Now()

				winner := checkWinner(game.Board)
				if winner != "" {
					delete(tttGames, chatID)
					boardStr := renderBoard(game.Board)
					if winner == "DRAW" {
						if game.BetAmount > 0 && ctx.Storage != nil {
							_, _ = ctx.Storage.AddBalance(game.Player1, game.BetAmount)
							if !game.IsBot && game.Player2 != "" {
								_, _ = ctx.Storage.AddBalance(game.Player2, game.BetAmount)
							}
						}
						refundNote := ""
						if game.BetAmount > 0 {
							refundNote = fmt.Sprintf("\n💰 As apostas de %d moedas foram devolvidas aos jogadores!", game.BetAmount)
						}
						return ctx.ReplyQuoted(fmt.Sprintf("🤝 *Empate!* Ninguém venceu esta partida de Jogo da Velha.%s\n\n%s", refundNote, boardStr))
					}

					winnerName := game.Player1Name
					winnerJID := game.Player1
					if winner == "O" {
						winnerName = game.Player2Name
						winnerJID = game.Player2
					}

					payoutMsg := ""
					if game.BetAmount > 0 && ctx.Storage != nil {
						pot := game.BetAmount * 2
						_, _ = ctx.Storage.AddBalance(winnerJID, pot)
						_, _, _, _ = ctx.Storage.AddXP(winnerJID, 30)
						payoutMsg = fmt.Sprintf("\n💰 *Prêmio de Aposta:* @%s faturou o pote de *%d moedas*! (+30 XP) 🏆", winnerName, pot)
					}
					return ctx.ReplyQuoted(fmt.Sprintf("🎉 *Vitória de @%s!*%s\nParabéns!\n\n%s", winnerName, payoutMsg, boardStr))
				}

				if game.IsBot {
					botIdx := botBestMove(game.Board)
					if botIdx != -1 {
						game.Board[botIdx] = "O"
						game.UpdatedAt = time.Now()
						botWinner := checkWinner(game.Board)
						if botWinner != "" {
							delete(tttGames, chatID)
							boardStr := renderBoard(game.Board)
							if botWinner == "DRAW" {
								if game.BetAmount > 0 && ctx.Storage != nil {
									_, _ = ctx.Storage.AddBalance(game.Player1, game.BetAmount)
								}
								refundNote := ""
								if game.BetAmount > 0 {
									refundNote = fmt.Sprintf("\n💰 Sua aposta de %d moedas foi devolvida!", game.BetAmount)
								}
								return ctx.ReplyQuoted(fmt.Sprintf("🤝 *Empate!* Ninguém venceu.%s\n\n%s", refundNote, boardStr))
							}
							lossMsg := ""
							if game.BetAmount > 0 {
								lossMsg = fmt.Sprintf("\n💸 Você perdeu sua aposta de *%d moedas* para o bot!", game.BetAmount)
							}
							return ctx.ReplyQuoted(fmt.Sprintf("🤖 *Vitória do %s!*%s Mais sorte na próxima vez.\n\n%s", ctx.Config.BotName, lossMsg, boardStr))
						}
					}
					game.Turn = game.Player1
				} else {
					if game.Turn == game.Player1 {
						game.Turn = game.Player2
					} else {
						game.Turn = game.Player1
					}
				}

				boardStr := renderBoard(game.Board)
				turnName := game.Player1Name
				if game.Turn == game.Player2 {
					turnName = game.Player2Name
				}
				return ctx.ReplyQuoted(fmt.Sprintf("🎮 *Jogo da Velha:*\n\n%s\n\nVez de: *%s* (Digite `%sttt [1-9]`)!", boardStr, turnName, ctx.Config.Prefix))
			}

			if len(ctx.Args) == 0 {
				return ctx.ReplyQuoted(fmt.Sprintf("🎮 *Jogo da Velha:*\n\nComo jogar:\n- `%sttt bot [aposta]` (jogar contra o bot)\n- `%sttt @usuario [aposta]` (desafiar amigo)\n- `%sttt [1-9]` (marcar posição)\n- `%sttt reset` (cancelar partida)\n\n*Exemplos de Aposta:*\n`%sttt bot 100`\n`%sttt @amigo 500`", ctx.Config.Prefix, ctx.Config.Prefix, ctx.Config.Prefix, ctx.Config.Prefix, ctx.Config.Prefix, ctx.Config.Prefix))
			}

			targetsPreview := getTargetJIDs(ctx)
			targetUserNum := ""
			if len(targetsPreview) > 0 {
				targetUserNum = targetsPreview[0].User
			}

			betAmount := 0
			for _, arg := range ctx.Args {
				if strings.HasPrefix(arg, "@") || (targetUserNum != "" && arg == targetUserNum) {
					continue
				}
				if v, err := strconv.Atoi(arg); err == nil && v > 0 {
					betAmount = v
					break
				}
			}

			if betAmount > 0 && ctx.Storage != nil {
				senderEco, err := ctx.Storage.GetUserEconomy(senderJID)
				if err != nil || senderEco.Balance < betAmount {
					curr := 0
					if senderEco != nil {
						curr = senderEco.Balance
					}
					return ctx.ReplyQuoted(fmt.Sprintf("⚠️ Saldo insuficiente! Você precisa de *%d moedas* para apostar (seu saldo atual: *%d moedas*).", betAmount, curr))
				}
			}

			targetArg := strings.ToLower(ctx.Args[0])
			if targetArg == "bot" || targetArg == "ia" || targetArg == "solo" {
				if betAmount > 0 && ctx.Storage != nil {
					_, _ = ctx.Storage.AddBalance(senderJID, -betAmount)
				}
				newGame := &TTTGame{
					ChatID:      chatID,
					Player1:     senderJID,
					Player1Name: senderUser,
					Player2:     "bot",
					Player2Name: ctx.Config.BotName,
					Turn:        senderJID,
					IsBot:       true,
					BetAmount:   betAmount,
					UpdatedAt:   time.Now(),
				}
				tttGames[chatID] = newGame
				boardStr := renderBoard(newGame.Board)
				betNote := ""
				if betAmount > 0 {
					betNote = fmt.Sprintf("\n💰 *Aposta:* %d moedas (Pote em jogo: %d moedas)", betAmount, betAmount*2)
				}
				return ctx.ReplyQuoted(fmt.Sprintf("🎮 *Jogo da Velha iniciado contra %s!*%s\n\n%s\n\n❌ Você joga primeiro! Use `%sttt [1-9]` para escolher a posição.", ctx.Config.BotName, betNote, boardStr, ctx.Config.Prefix))
			}

			targets := getTargetJIDs(ctx)
			if len(targets) == 0 {
				return ctx.ReplyQuoted(fmt.Sprintf("⚠️ Mencione quem deseja desafiar ou digite `%sttt bot` para jogar contra o bot.", ctx.Config.Prefix))
			}
			targetUser := targets[0].ToNonAD().String()
			if targetUser == senderJID {
				return ctx.ReplyQuoted("⚠️ Você não pode jogar contra você mesmo! Jogue contra um amigo ou contra o bot usando `!ttt bot`.")
			}

			if betAmount > 0 && ctx.Storage != nil {
				targetEco, err := ctx.Storage.GetUserEconomy(targetUser)
				if err != nil || targetEco.Balance < betAmount {
					curr := 0
					if targetEco != nil {
						curr = targetEco.Balance
					}
					return ctx.ReplyQuoted(fmt.Sprintf("⚠️ O desafiado @%s não possui moedas suficientes para essa aposta de *%d moedas* (saldo dele: *%d*).", ctx.GetUserPhone(targets[0]), betAmount, curr))
				}
				_, _ = ctx.Storage.AddBalance(senderJID, -betAmount)
				_, _ = ctx.Storage.AddBalance(targetUser, -betAmount)
			}

			newGame := &TTTGame{
				ChatID:      chatID,
				Player1:     senderJID,
				Player1Name: senderUser,
				Player2:     targetUser,
				Player2Name: ctx.GetUserPhone(targets[0]),
				Turn:        senderJID,
				IsBot:       false,
				BetAmount:   betAmount,
				UpdatedAt:   time.Now(),
			}
			tttGames[chatID] = newGame
			boardStr := renderBoard(newGame.Board)
			betNote := ""
			if betAmount > 0 {
				betNote = fmt.Sprintf("\n💰 *Aposta por jogador:* %d moedas | *Pote do Vencedor:* %d moedas! 🏆", betAmount, betAmount*2)
			}
			return ctx.ReplyQuoted(fmt.Sprintf("⚔️ *Desafio de Jogo da Velha iniciado!*%s\n❌ @%s vs ⭕ @%s\n\n%s\n\n@%s joga primeiro! Use `%sttt [1-9]` para jogar.", betNote, senderUser, ctx.GetUserPhone(targets[0]), boardStr, senderUser, ctx.Config.Prefix))
		},
	})
}
