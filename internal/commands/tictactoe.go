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
	// 1. Can bot win in one move?
	for i := 0; i < 9; i++ {
		if b[i] == "" {
			bCopy := b
			bCopy[i] = "O"
			if checkWinner(bCopy) == "O" {
				return i
			}
		}
	}
	// 2. Can player win in one move? Block!
	for i := 0; i < 9; i++ {
		if b[i] == "" {
			bCopy := b
			bCopy[i] = "X"
			if checkWinner(bCopy) == "X" {
				return i
			}
		}
	}
	// 3. Center
	if b[4] == "" {
		return 4
	}
	// 4. Any open corner
	corners := []int{0, 2, 6, 8}
	rand.Shuffle(len(corners), func(i, j int) {
		corners[i], corners[j] = corners[j], corners[i]
	})
	for _, c := range corners {
		if b[c] == "" {
			return c
		}
	}
	// 5. Any open cell
	for i := 0; i < 9; i++ {
		if b[i] == "" {
			return i
		}
	}
	return -1
}

func RegisterTicTacToeCommands(r *Registry) {
	r.Register(&Command{
		Name:        "tictactoe",
		Aliases:     []string{"ttt", "jogodavelha", "velha"},
		Description: "Jogue Jogo da Velha contra um amigo ou contra o bot",
		Category:    "Jogos",
		Handler: func(ctx *Context) error {
			chatID := ctx.Chat.String()
			senderJID := ctx.Sender.ToNonAD().String()
			senderUser := ctx.GetUserPhone(ctx.Sender)

			tttGamesMu.Lock()
			defer tttGamesMu.Unlock()

			game, hasGame := tttGames[chatID]

			// If game active and timeout > 5 minutes, cancel it
			if hasGame && time.Since(game.UpdatedAt) > 5*time.Minute {
				delete(tttGames, chatID)
				hasGame = false
			}

			// Subcommand: reset / desistir / parar
			if len(ctx.Args) > 0 {
				cmdArg := strings.ToLower(ctx.Args[0])
				if cmdArg == "reset" || cmdArg == "desistir" || cmdArg == "parar" || cmdArg == "cancelar" {
					if !hasGame {
						return ctx.ReplyQuoted("⚠️ Não há nenhuma partida de Jogo da Velha em andamento neste chat.")
					}
					delete(tttGames, chatID)
					return ctx.ReplyQuoted("🛑 Partida de Jogo da Velha encerrada/cancelada com sucesso!")
				}
			}

			// Case 1: Active Game -> Process Move
			if hasGame {
				if len(ctx.Args) == 0 {
					boardStr := renderBoard(game.Board)
					turnName := game.Player1Name
					if game.Turn == game.Player2 {
						turnName = game.Player2Name
					}
					return ctx.ReplyQuoted(fmt.Sprintf("🎮 *Jogo da Velha em Andamento:*\n\n%s\n\n❌ Jogador 1: @%s\n⭕ Jogador 2: @%s\n\nVez de: *%s*\nPara jogar, digite `%sttt [1-9]`",
						boardStr, game.Player1Name, game.Player2Name, turnName, ctx.Config.Prefix))
				}

				pos, err := strconv.Atoi(ctx.Args[0])
				if err != nil || pos < 1 || pos > 9 {
					return ctx.ReplyQuoted(fmt.Sprintf("⚠️ Escolha uma casa de 1 a 9! Exemplo: `%sttt 5`", ctx.Config.Prefix))
				}
				idx := pos - 1

				// Verify turn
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

				// Check win/draw after Player move
				winner := checkWinner(game.Board)
				if winner != "" {
					delete(tttGames, chatID)
					boardStr := renderBoard(game.Board)
					if winner == "DRAW" {
						return ctx.ReplyQuoted(fmt.Sprintf("🤝 *Empate!* Ninguém venceu esta partida de Jogo da Velha.\n\n%s", boardStr))
					}
					winnerName := game.Player1Name
					if winner == "O" {
						winnerName = game.Player2Name
					}
					return ctx.ReplyQuoted(fmt.Sprintf("🎉 *Vitória de @%s!*\nParabéns!\n\n%s", winnerName, boardStr))
				}

				// If against Bot, Bot plays immediately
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
								return ctx.ReplyQuoted(fmt.Sprintf("🤝 *Empate!* Ninguém venceu.\n\n%s", boardStr))
							}
							return ctx.ReplyQuoted(fmt.Sprintf("🤖 *Vitória do %s!* Mais sorte na próxima vez.\n\n%s", ctx.Config.BotName, boardStr))
						}
					}
					// Turn remains Player 1
					game.Turn = game.Player1
				} else {
					// Switch turn to other player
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

			// Case 2: No active game -> Start new game
			if len(ctx.Args) == 0 {
				return ctx.ReplyQuoted(fmt.Sprintf("🎮 *Jogo da Velha:*\n\nComo jogar:\n- `%sttt bot` (jogar contra o bot)\n- `%sttt @usuario` (desafiar um amigo)\n- `%sttt [1-9]` (marcar posição)\n- `%sttt reset` (cancelar partida)", ctx.Config.Prefix, ctx.Config.Prefix, ctx.Config.Prefix, ctx.Config.Prefix))
			}

			targetArg := strings.ToLower(ctx.Args[0])
			if targetArg == "bot" || targetArg == "ia" || targetArg == "solo" {
				newGame := &TTTGame{
					ChatID:      chatID,
					Player1:     senderJID,
					Player1Name: senderUser,
					Player2:     "bot",
					Player2Name: ctx.Config.BotName,
					Turn:        senderJID,
					IsBot:       true,
					UpdatedAt:   time.Now(),
				}
				tttGames[chatID] = newGame
				boardStr := renderBoard(newGame.Board)
				return ctx.ReplyQuoted(fmt.Sprintf("🎮 *Jogo da Velha iniciado contra %s!*\n\n%s\n\n❌ Você joga primeiro! Use `%sttt [1-9]` para escolher a posição.", ctx.Config.BotName, boardStr, ctx.Config.Prefix))
			}

			// Challenge another user
			targets := getTargetJIDs(ctx)
			if len(targets) == 0 {
				return ctx.ReplyQuoted(fmt.Sprintf("⚠️ Mencione quem deseja desafiar ou digite `%sttt bot` para jogar contra o bot.", ctx.Config.Prefix))
			}
			targetUser := targets[0].ToNonAD().String()
			if targetUser == senderJID {
				return ctx.ReplyQuoted("⚠️ Você não pode jogar contra você mesmo! Jogue contra um amigo ou contra o bot usando `!ttt bot`.")
			}

			newGame := &TTTGame{
				ChatID:      chatID,
				Player1:     senderJID,
				Player1Name: senderUser,
				Player2:     targetUser,
				Player2Name: ctx.GetUserPhone(targets[0]),
				Turn:        senderJID,
				IsBot:       false,
				UpdatedAt:   time.Now(),
			}
			tttGames[chatID] = newGame
			boardStr := renderBoard(newGame.Board)
			return ctx.ReplyQuoted(fmt.Sprintf("⚔️ *Desafio de Jogo da Velha iniciado!*\n❌ @%s vs ⭕ @%s\n\n%s\n\n@%s joga primeiro! Use `%sttt [1-9]` para jogar.", senderUser, ctx.GetUserPhone(targets[0]), boardStr, senderUser, ctx.Config.Prefix))
		},
	})
}
