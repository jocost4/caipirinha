package commands

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/types"
)

type pendingKickState struct {
	AdminJID   string
	Days       int
	Candidates []types.JID
	ExpiresAt  time.Time
}

var (
	kickMutex    sync.Mutex
	pendingKicks = make(map[string]*pendingKickState) // groupJID -> pendingKickState
)

func RegisterActivityCommands(r *Registry) {
	// Top Mensagens / Contador de Atividade no Grupo
	r.Register(&Command{
		Name:        "topmsgs",
		Aliases:     []string{"topmensagens", "contador", "rankingmsgs", "topmsg"},
		Description: "Exibe o ranking dos membros que mais enviaram mensagens no grupo",
		Category:    "Grupo",
		Handler: func(ctx *Context) error {
			if !ctx.IsGroup {
				return ctx.ReplyQuoted("⚠️ Este comando só pode ser utilizado em grupos!")
			}

			topSenders, err := ctx.Storage.GetGroupTopSenders(ctx.Chat.String(), 15)
			if err != nil {
				return ctx.ReplyQuoted("❌ Erro ao consultar ranking de mensagens.")
			}

			if len(topSenders) == 0 {
				return ctx.ReplyQuoted("📊 Ainda não há dados de mensagens suficientes registrados neste grupo. Comecem a conversar!")
			}

			medals := []string{"🥇", "🥈", "🥉"}
			var sb strings.Builder
			sb.WriteString("🏆 *RANKING DE MENSAGENS DO GRUPO* 📊\n")
			sb.WriteString("Os membros mais ativos e falantes da comunidade:\n\n")

			for i, s := range topSenders {
				prefix := fmt.Sprintf("%2dº", i+1)
				if i < len(medals) {
					prefix = medals[i]
				}
				phone := s.UserJID
				if idx := strings.Index(phone, "@"); idx != -1 {
					phone = phone[:idx]
				}
				sb.WriteString(fmt.Sprintf("%s *@%s* ➔ *%d* msgs\n", prefix, phone, s.MessageCount))
			}

			// Posição do usuário
			senderJID := ctx.Sender.ToNonAD().String()
			userAct, rank, _ := ctx.Storage.GetUserActivity(ctx.Chat.String(), senderJID)
			sb.WriteString("\n━━━━━━━━━━━━━━━━━━━━\n")
			if userAct != nil && userAct.MessageCount > 0 {
				sb.WriteString(fmt.Sprintf("👤 *Você:* %dº lugar com *%d* mensagens enviadas.", rank, userAct.MessageCount))
			} else {
				sb.WriteString("👤 *Você:* Ainda não acumulou mensagens registradas neste grupo.")
			}

			return ctx.ReplyQuoted(sb.String())
		},
	})

	// Listar Inativos
	r.Register(&Command{
		Name:        "inativos",
		Aliases:     []string{"listarinativos", "quemfalou"},
		Description: "Lista os membros que estão inativos há X dias no grupo (padrão: 7 dias)",
		Category:    "Grupo",
		Handler: func(ctx *Context) error {
			if !ctx.IsGroup {
				return ctx.ReplyQuoted("⚠️ Este comando só pode ser utilizado em grupos!")
			}

			days := 7
			if len(ctx.Args) > 0 {
				if d, err := strconv.Atoi(ctx.Args[0]); err == nil && d > 0 && d <= 365 {
					days = d
				}
			}

			if ctx.Client == nil {
				return ctx.ReplyQuoted("❌ Cliente WhatsApp indisponível.")
			}

			info, err := ctx.Client.GetGroupInfo(context.Background(), ctx.Chat)
			if err != nil {
				return ctx.ReplyQuoted(fmt.Sprintf("❌ Erro ao obter dados do grupo: %v", err))
			}

			activities, err := ctx.Storage.GetGroupActivities(ctx.Chat.String())
			if err != nil {
				return ctx.ReplyQuoted("❌ Erro ao consultar atividade dos membros.")
			}

			botJID := ""
			if ctx.Client.Store != nil && ctx.Client.Store.ID != nil {
				botJID = ctx.Client.Store.ID.ToNonAD().String()
			}

			var inactiveList []string
			cutoff := time.Now().Add(-time.Duration(days) * 24 * time.Hour)

			for _, p := range info.Participants {
				pJID := p.JID.ToNonAD().String()
				if pJID == botJID {
					continue
				}
				// Administradores nunca são marcados como inativos para remoção
				if p.IsAdmin || p.IsSuperAdmin {
					continue
				}

				act, exists := activities[pJID]
				phone := p.JID.User
				if p.PhoneNumber.User != "" {
					phone = p.PhoneNumber.User
				}

				if !exists || act.MessageCount == 0 {
					inactiveList = append(inactiveList, fmt.Sprintf("• @%s (Nunca falou)", phone))
				} else if act.LastMessageAt.Before(cutoff) {
					diffDays := int(time.Since(act.LastMessageAt).Hours() / 24)
					inactiveList = append(inactiveList, fmt.Sprintf("• @%s (Sem falar há %d dias, %d msgs)", phone, diffDays, act.MessageCount))
				}
			}

			if len(inactiveList) == 0 {
				_ = ctx.React("👏")
				return ctx.ReplyQuoted(fmt.Sprintf("🎉 *Parabéns!* Não foram encontrados membros comuns inativos há mais de *%d dias* neste grupo!", days))
			}

			var sb strings.Builder
			sb.WriteString(fmt.Sprintf("💤 *MEMBROS INATIVOS NO GRUPO (%d DIAS)* 💤\n", days))
			sb.WriteString(fmt.Sprintf("Total de inativos: *%d* (admins protegidos)\n\n", len(inactiveList)))

			limitShow := 25
			for i, item := range inactiveList {
				if i >= limitShow {
					sb.WriteString(fmt.Sprintf("\n... e mais *%d* membros inativos.", len(inactiveList)-limitShow))
					break
				}
				sb.WriteString(item + "\n")
			}

			sb.WriteString("\n━━━━━━━━━━━━━━━━━━━━\n")
			sb.WriteString(fmt.Sprintf("💡 *Aos Administradores:* Para remover todos os inativos deste período com segurança, digite:\n`%skickinativos %d`", ctx.Config.Prefix, days))

			return ctx.ReplyQuoted(sb.String())
		},
	})

	// Kick Inativos (Exclusivo Administradores com Confirmação e Rate-limit)
	r.Register(&Command{
		Name:        "kickinativos",
		Aliases:     []string{"baninativos", "removerinativos"},
		Description: "Remove membros inativos há X dias do grupo com proteção em 2 etapas (Admins)",
		Category:    "Admin",
		Handler: func(ctx *Context) error {
			if !ctx.IsGroup {
				return ctx.ReplyQuoted("⚠️ Este comando só pode ser utilizado em grupos!")
			}

			isAdmin, err := ctx.IsSenderAdmin()
			if err != nil || (!isAdmin && !ctx.IsOwner) {
				return ctx.ReplyQuoted("❌ *Acesso negado:* Apenas administradores do grupo podem expulsar membros inativos.")
			}

			isBotAdmin, err := ctx.IsBotAdmin()
			if err != nil || !isBotAdmin {
				return ctx.ReplyQuoted("❌ O bot precisa ser *Administrador* do grupo para remover membros inativos!")
			}

			groupKey := ctx.Chat.String()

			// Confirmação
			if len(ctx.Args) > 0 && strings.ToLower(ctx.Args[0]) == "confirmar" {
				kickMutex.Lock()
				pending, exists := pendingKicks[groupKey]
				if !exists || time.Now().After(pending.ExpiresAt) {
					delete(pendingKicks, groupKey)
					kickMutex.Unlock()
					return ctx.ReplyQuoted(fmt.Sprintf("⚠️ Não há nenhuma remoção de inativos pendente de confirmação ou o prazo de 60s expirou.\nExecute `%skickinativos [dias]` novamente.", ctx.Config.Prefix))
				}
				delete(pendingKicks, groupKey)
				kickMutex.Unlock()

				totalToKick := len(pending.Candidates)
				if totalToKick == 0 {
					return ctx.ReplyQuoted("⚠️ A lista de inativos está vazia.")
				}

				_ = ctx.React("🧹")
				_ = ctx.ReplyQuoted(fmt.Sprintf("🧹 *Iniciando faxina!* Removendo *%d membros inativos* com intervalo de segurança contra bloqueios...", totalToKick))

				// Executa a remoção assíncrona com intervalo de 1.5s entre cada kick para evitar detecção de flood
				go func(chat types.JID, candidates []types.JID) {
					removedCount := 0
					for _, c := range candidates {
						_, err := ctx.Client.UpdateGroupParticipants(context.Background(), chat, []types.JID{c}, whatsmeow.ParticipantChangeRemove)
						if err == nil {
							removedCount++
						}
						time.Sleep(1500 * time.Millisecond)
					}
					_ = ctx.Reply(fmt.Sprintf("✅ *Faxina concluída com sucesso!*\nForam removidos *%d* de *%d* membros inativos do grupo.", removedCount, totalToKick))
				}(ctx.Chat, pending.Candidates)

				return nil
			}

			// Análise e preparação do pedido de confirmação
			days := 7
			if len(ctx.Args) > 0 {
				if d, err := strconv.Atoi(ctx.Args[0]); err == nil && d > 0 && d <= 365 {
					days = d
				}
			}

			info, err := ctx.Client.GetGroupInfo(context.Background(), ctx.Chat)
			if err != nil {
				return ctx.ReplyQuoted(fmt.Sprintf("❌ Erro ao obter dados do grupo: %v", err))
			}

			activities, err := ctx.Storage.GetGroupActivities(ctx.Chat.String())
			if err != nil {
				return ctx.ReplyQuoted("❌ Erro ao consultar atividade dos membros.")
			}

			botJID := ""
			if ctx.Client.Store != nil && ctx.Client.Store.ID != nil {
				botJID = ctx.Client.Store.ID.ToNonAD().String()
			}

			var candidates []types.JID
			cutoff := time.Now().Add(-time.Duration(days) * 24 * time.Hour)

			for _, p := range info.Participants {
				pJID := p.JID.ToNonAD().String()
				if pJID == botJID {
					continue
				}
				if p.IsAdmin || p.IsSuperAdmin {
					continue
				}

				act, exists := activities[pJID]
				if !exists || act.MessageCount == 0 {
					candidates = append(candidates, p.JID)
				} else if act.LastMessageAt.Before(cutoff) {
					candidates = append(candidates, p.JID)
				}
			}

			if len(candidates) == 0 {
				return ctx.ReplyQuoted(fmt.Sprintf("👏 Nenhum membro comum inativo encontrado há mais de *%d dias*!", days))
			}

			kickMutex.Lock()
			pendingKicks[groupKey] = &pendingKickState{
				AdminJID:   ctx.Sender.ToNonAD().String(),
				Days:       days,
				Candidates: candidates,
				ExpiresAt:  time.Now().Add(60 * time.Second),
			}
			kickMutex.Unlock()

			_ = ctx.React("⚠️")
			return ctx.ReplyQuoted(fmt.Sprintf(
				"⚠️ *CONFIRMAÇÃO DE REMOÇÃO EM MASSA* ⚠️\n\n"+
					"Foram identificados *%d membros inativos* há mais de *%d dias* (admins e o bot estão protegidos).\n\n"+
					"🚨 *ATENÇÃO:* Para confirmar a expulsão desses membros em fila com intervalo seguro, digite:\n"+
					"`%skickinativos confirmar`\n\n"+
					"⏳ Esta solicitação expira em *60 segundos*.",
				len(candidates), days, ctx.Config.Prefix))
		},
	})
}
