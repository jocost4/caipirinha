package commands

import (
	"context"
	"fmt"
	"math/rand"
	"sort"
	"strings"
	"sync"
	"time"

	"caipirinha/internal/logger"

	"google.golang.org/protobuf/proto"
	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
)

type ADMSession struct {
	sync.Mutex
	Card        string
	Votes       map[string]string // voterJID -> targetJID
	TargetNames map[string]string // targetJID -> display name
	StartedAt   time.Time
	Timer       *time.Timer
}

var (
	admMutex   sync.Mutex
	activeADMs = make(map[string]*ADMSession) // groupJID -> session
)

var admCards = []string{
	"Quem do grupo seria preso primeiro numa investigação da polícia?",
	"Quem já fingiu ser seu amigo só para tirar vantagem?",
	"Quem provavelmente está no grupo só para não se sentir sozinho?",
	"Quem já fez um corpo mole para não ajudar ninguém?",
	"Quem seria demitido hoje mesmo se o chefe lesse as mensagens?",
	"Quem tem mais chances de ser flagrado traindo?",
	"Quem mais mente para se fazer de vítima?",
	"Quem já ficou bêbado e fez vergonha, mas nunca assumiu?",
	"Quem é a pessoa mais falsa do grupo?",
	"Quem é o melhor em fofoca?",
	"Quem você esconderia se a polícia aparecesse agora?",
	"Quem é o Judas do grupo?",
	"Quem você salvaria por último num apocalipse zumbi?",
	"Quem mais mente sobre a própria vida?",
	"Quem nunca pagou uma conta e fingiu que esqueceu?",
	"Quem provavelmente já fez algo ilegal e não contou?",
	"Quem do grupo tem o pior gosto musical?",
	"Quem você levaria para fugir do país?",
	"Quem mais exagera nas histórias para chamar atenção?",
	"Quem já fez o que prometeu que nunca faria?",
	"Quem é mais desleixado com a aparência?",
	"Quem você acha que não aguenta uma semana longe do celular?",
	"Quem é o rei das desculpas esfarrapadas?",
	"Quem provavelmente já deu bolo em todo mundo?",
	"Quem tem mais chances de ficar rico trapaceando?",
	"Quem não aguentaria 10 minutos num interrogatório da PF?",
	"Quem tem a vida amorosa mais caótica?",
	"Quem sumiria sem avisar ninguém e deixaria todo mundo preocupado?",
	"Quem passaria a perna no amigo por dinheiro?",
	"Quem do grupo é a pessoa mais preguiçosa?",
	"Quem sempre cria intriga do nada?",
	"Quem é o mais mão de vaca?",
	"Quem fala mal dos outros pelas costas e depois abraça?",
	"Quem não duraria um dia trabalhando na roça?",
	"Quem passa mais tempo stalkeando o perfil do ex?",
	"Quem é mais provável de cair num golpe do Pix?",
	"Quem você jamais deixaria cuidar do seu filho de estimação?",
	"Quem surtaria primeiro sem internet por 24 horas?",
	"Quem vive pagando de santo mas é o mais sem vergonha?",
	"Quem passaria pano pro amigo mesmo sabendo que ele está errado?",
	"Quem mais arruma confusão bêbado?",
	"Quem sempre inventa que não tem dinheiro pra não rachar a conta?",
	"Quem nunca devolve o que pega emprestado?",
	"Quem tem cara de que cometeria um crime passional?",
	"Quem seria o primeiro a delatar todo mundo pra se salvar?",
	"Quem é o mais iludido do grupo?",
	"Quem tem mais contatinhos escondidos?",
	"Quem é o pior para responder no WhatsApp?",
	"Quem fala alto demais quando não devia?",
	"Quem já mandou mensagem na conversa errada e passou vergonha?",
	"Quem tem a risada mais escandalosa e feia?",
	"Quem gasta dinheiro com futilidade e depois reclama que está liso?",
	"Quem tem o passado mais duvidoso?",
	"Quem seria cancelado na internet em menos de 24 horas?",
	"Quem nunca admite que errou nem com provas?",
	"Quem do grupo é mais provável de namorar por puro interesse?",
	"Quem tem o coração mais frio de gelo?",
	"Quem finge costume quando está num lugar chique?",
	"Quem é mais frouxo para falar as coisas na cara?",
	"Quem morreria primeiro num filme de terror?",
	"Quem mais dá conselho que nunca segue?",
	"Quem posta foto com indireta infantil?",
	"Quem mais vive em função de aparência na internet?",
	"Quem é mais provável de virar pastor de igreja para ganhar dinheiro?",
	"Quem é mais chato quando está de ressaca?",
	"Quem sempre chega atrasado em qualquer compromisso?",
	"Quem você não deixaria chegar perto do seu celular desbloqueado?",
	"Quem passaria vergonha em rede nacional se fosse pro Big Brother?",
	"Quem é a pessoa mais fofoqueira da família ou do grupo?",
	"Quem come a comida dos outros na geladeira sem pedir?",
	"Quem é o terror do garçom no restaurante?",
	"Quem inventa desculpa de doença pra faltar no rolê?",
	"Quem já beijou gente feia só por carência?",
	"Quem chora por qualquer bobagem?",
	"Quem sempre bebe além da conta e dá trabalho pros outros?",
	"Quem é o mais provável de ser barrado na porta da balada?",
	"Quem gasta mais de 3 horas se arrumando e ainda sai feio?",
	"Quem do grupo finge que entende de vinho mas só toma cerveja barata?",
	"Quem é mais provável de esquecer o aniversário do melhor amigo?",
	"Quem aqui venderia o grupo do WhatsApp por um pastel e um caldo de cana?",
}

func getRandomCard() string {
	return admCards[rand.Intn(len(admCards))]
}

func sendPollSnapshotResult(ctx *Context, sess *ADMSession) {
	sess.Lock()
	defer sess.Unlock()

	totalVotes := len(sess.Votes)
	if totalVotes == 0 {
		_ = ctx.Reply("💩 *Amigos de Merda encerrado!* Nenhum voto foi registrado.")
		return
	}

	counts := make(map[string]int)
	for _, target := range sess.Votes {
		counts[target]++
	}

	type VotePair struct {
		Target string
		Name   string
		Count  int
	}
	var list []VotePair
	for target, count := range counts {
		displayName := sess.TargetNames[target]
		if displayName == "" {
			displayName = target
		}
		list = append(list, VotePair{
			Target: target,
			Name:   displayName,
			Count:  count,
		})
	}

	sort.Slice(list, func(i, j int) bool {
		if list[i].Count != list[j].Count {
			return list[i].Count > list[j].Count
		}
		return list[i].Name < list[j].Name
	})

	winner := list[0]

	medals := []string{"🥇", "🥈", "🥉"}
	var pollVotes []*waE2E.PollResultSnapshotMessage_PollVote
	for i, p := range list {
		prefix := "▫️"
		if i < len(medals) {
			prefix = medals[i]
		}
		optLabel := fmt.Sprintf("%s #%d @%s", prefix, i+1, p.Name)
		pollVotes = append(pollVotes, &waE2E.PollResultSnapshotMessage_PollVote{
			OptionName:      proto.String(optLabel),
			OptionVoteCount: proto.Int64(int64(p.Count)),
		})
	}

	// Título da enquete nativa formatado exatamente conforme solicitado:
	// 💩 AMIGOS DE MERDA
	//
	// 📜 "<pergunta>"
	//
	// 🏆 Vencedor(a): @<Nome> (<X> de <Y> votos)
	pollTitle := fmt.Sprintf("💩 AMIGOS DE MERDA\n\n📜 \"%s\"\n\n🏆 Vencedor(a): @%s (%d de %d votos)", sess.Card, winner.Name, winner.Count, totalVotes)

	pollSnapshotMsg := &waE2E.Message{
		PollResultSnapshotMessage: &waE2E.PollResultSnapshotMessage{
			Name:      proto.String(pollTitle),
			PollVotes: pollVotes,
			PollType:  waE2E.PollType_POLL.Enum(),
		},
	}

	if ctx.Client == nil {
		ctx.MockReplies = append(ctx.MockReplies, "pollResultSnapshotMessage")
		return
	}

	resp, err := ctx.Client.SendMessage(context.Background(), ctx.Chat, pollSnapshotMsg)
	if err != nil {
		logger.Error("Erro ao enviar Poll Snapshot: %v, enviando fallback em texto", err)
		var sb strings.Builder
		sb.WriteString("💩 *AMIGOS DE MERDA — RESULTADO DA RODADA*\n\n")
		sb.WriteString(fmt.Sprintf("📜 *Pergunta:* _\"%s\"_\n\n", sess.Card))
		sb.WriteString(fmt.Sprintf("🏆 *Vencedor(a):* @%s (%d de %d votos)\n\n", winner.Name, winner.Count, totalVotes))
		sb.WriteString("📊 *Placar Geral:*\n")
		for i, p := range list {
			prefix := "▫️"
			if i < len(medals) {
				prefix = medals[i]
			}
			sb.WriteString(fmt.Sprintf("%s *#%d* @%s — *%d voto(s)*\n", prefix, i+1, p.Name, p.Count))
		}
		sb.WriteString("\n_Parabéns ao amigo(a) de merda da rodada!_ 😂💩")
		_ = ctx.Reply(sb.String())
	} else {
		logger.Info("Poll Snapshot enviada com sucesso: ID %s", resp.ID)
	}
}

// SendTestPollSnapshot envia uma poll snapshot de teste para verificar a renderização no WhatsApp Web e Celular
func SendTestPollSnapshot(cli *whatsmeow.Client, chat types.JID) (*whatsmeow.SendResponse, error) {
	if cli == nil {
		return nil, fmt.Errorf("client is nil")
	}

	pollVotes := []*waE2E.PollResultSnapshotMessage_PollVote{
		{
			OptionName:      proto.String("🥇 #1 Joanderson"),
			OptionVoteCount: proto.Int64(10),
		},
		{
			OptionName:      proto.String("🥈 #2 Ronaldo"),
			OptionVoteCount: proto.Int64(6),
		},
		{
			OptionName:      proto.String("🥉 #3 Vini"),
			OptionVoteCount: proto.Int64(3),
		},
	}

	pollTitle := "💩 AMIGOS DE MERDA\n\n📜 \"Quem do grupo seria preso primeiro numa investigação da polícia?\"\n\n🏆 Vencedor(a): @Joanderson (10 de 19 votos)"
	pollSnapshotMsg := &waE2E.Message{
		PollResultSnapshotMessage: &waE2E.PollResultSnapshotMessage{
			Name:      proto.String(pollTitle),
			PollVotes: pollVotes,
			PollType:  waE2E.PollType_POLL.Enum(),
		},
	}

	resp, err := cli.SendMessage(context.Background(), chat, pollSnapshotMsg)
	if err != nil {
		logger.Error("Erro ao enviar test poll snapshot para %s: %v", chat.String(), err)
		return nil, err
	}
	logger.Info("Test Poll Snapshot enviada com sucesso para %s! ID: %s", chat.String(), resp.ID)
	return &resp, nil
}

func RegisterADMCommand(r *Registry) {
	r.Register(&Command{
		Name:         "amigosdemerda",
		Aliases:      []string{"adm", "amigodemerda", "jogoadm", "votar", "amigo"},
		Description:  "Inicia ou vota no jogo Amigos de Merda do grupo com apuração em Poll Nativa",
		Category:     "Jogos",
		RequireGroup: true,
		Handler: func(ctx *Context) error {
			groupJID := ctx.Chat.ToNonAD().String()
			senderJID := ctx.Sender.ToNonAD().String()

			admMutex.Lock()
			sess, exists := activeADMs[groupJID]
			// Auto expire safety check
			if exists && time.Since(sess.StartedAt) > 9*time.Minute {
				if sess.Timer != nil {
					sess.Timer.Stop()
				}
				delete(activeADMs, groupJID)
				exists = false
				sess = nil
			}
			admMutex.Unlock()

			// Subcommand: resultado / apurar / encerrar / cancelar
			if exists && len(ctx.Args) > 0 {
				arg := strings.ToLower(ctx.Args[0])
				if arg == "cancelar" || arg == "reset" || arg == "parar" {
					admMutex.Lock()
					delete(activeADMs, groupJID)
					admMutex.Unlock()

					if sess.Timer != nil {
						sess.Timer.Stop()
					}
					_ = ctx.React("🛑")
					return ctx.ReplyQuoted("🛑 *Partida de Amigos de Merda cancelada com sucesso neste grupo!*")
				}
				if arg == "resultado" || arg == "apurar" || arg == "fim" || arg == "encerrar" {
					admMutex.Lock()
					delete(activeADMs, groupJID)
					admMutex.Unlock()

					if sess.Timer != nil {
						sess.Timer.Stop()
					}

					_ = ctx.React("💩")
					sendPollSnapshotResult(ctx, sess)
					return nil
				}
			}

			// Case: Active voting session
			if exists {
				targets := getTargetJIDs(ctx)
				if len(targets) > 0 {
					targetJID := targets[0].ToNonAD().String()
					targetName := ctx.GetUserName(targets[0])
					senderPhone := ctx.GetUserPhone(ctx.Sender)
					targetPhone := ctx.GetUserPhone(targets[0])

					sess.Lock()
					sess.Votes[senderJID] = targetJID
					sess.TargetNames[targetJID] = targetName
					totalVotes := len(sess.Votes)
					sess.Unlock()

					_ = ctx.React("🗳️")
					return ctx.ReplyQuoted(fmt.Sprintf("🗳️ @%s registrou o voto em @%s! (Total de votos: %d)\nDigite `%sadm resultado` para apurar e encerrar a votação!",
						senderPhone, targetPhone, totalVotes, ctx.Config.Prefix))
				}

				remDuration := 8*time.Minute - time.Since(sess.StartedAt)
				remSec := int(remDuration.Seconds())
				if remSec < 0 {
					remSec = 0
				}

				sess.Lock()
				voteCount := len(sess.Votes)
				sess.Unlock()

				return ctx.ReplyQuoted(fmt.Sprintf("💩 *JOGO AMIGOS DE MERDA EM ANDAMENTO!*\n\n"+
					"📜 Pergunta: *\"%s\"*\n\n"+
					"🗳️ *Como votar:* Digite `%sadm @alvo`, `%svotar @alvo` ou responda à mensagem da pessoa!\n"+
					"Votos computados: %d\n"+
					"⏳ Tempo restante: *%dm%02ds* (encerra automaticamente aos 8 min)\n"+
					"Para apurar agora: `%sadm resultado`",
					sess.Card, ctx.Config.Prefix, ctx.Config.Prefix, voteCount, remSec/60, remSec%60, ctx.Config.Prefix))
			}

			// If no session is active and user used /votar or /amigo
			cmdLower := strings.ToLower(ctx.Command)
			if cmdLower == "votar" || cmdLower == "amigo" {
				_ = ctx.React("⚠️")
				return ctx.ReplyQuoted(fmt.Sprintf("⚠️ *Nenhuma rodada de Amigos de Merda está aberta no momento!*\nDigite `%sadm` para sortear uma carta e iniciar a votação no grupo.", ctx.Config.Prefix))
			}

			// Case: Start new voting session
			card := getRandomCard()
			newSess := &ADMSession{
				Card:        card,
				Votes:       make(map[string]string),
				TargetNames: make(map[string]string),
				StartedAt:   time.Now(),
			}

			ctxCopy := *ctx
			newSess.Timer = time.AfterFunc(8*time.Minute, func() {
				admMutex.Lock()
				curr, stillActive := activeADMs[groupJID]
				if !stillActive || curr != newSess {
					admMutex.Unlock()
					return
				}
				delete(activeADMs, groupJID)
				admMutex.Unlock()

				sendPollSnapshotResult(&ctxCopy, newSess)
			})

			admMutex.Lock()
			activeADMs[groupJID] = newSess
			admMutex.Unlock()

			_ = ctx.React("💩")
			msg := fmt.Sprintf("💩 *JOGO: AMIGOS DE MERDA* 💩\n\n"+
				"📜 *Pergunta:* _\"%s\"_\n\n"+
				"🗳️ *Como votar:*\n"+
				"👉 Digite `%sadm @alvo`, `%svotar @alvo`, `%samigo @alvo` ou responda à mensagem de quem você quer votar!\n\n"+
				"⏳ A votação dura *8 minutos* (ou digite `%sadm resultado` para apurar agora).",
				card, ctx.Config.Prefix, ctx.Config.Prefix, ctx.Config.Prefix, ctx.Config.Prefix)

			return ctx.Reply(msg)
		},
	})
	r.Register(&Command{
		Name:        "testpoll",
		Aliases:     []string{"pollteste", "testadm"},
		Description: "Envia uma poll snapshot de teste",
		Category:    "Jogos",
		Handler: func(ctx *Context) error {
			_, err := SendTestPollSnapshot(ctx.Client, ctx.Chat)
			if err != nil {
				return ctx.Reply(fmt.Sprintf("❌ Erro ao enviar poll snapshot: %v", err))
			}
			return nil
		},
	})
}