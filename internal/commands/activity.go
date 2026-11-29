package commands

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"caipirinha/internal/storage"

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

// getParticipantActivity resolves and merges member activity across LID, Phone JID, and user IDs
func getParticipantActivity(p types.GroupParticipant, activities map[string]*storage.MemberActivity, db *storage.DB) *storage.MemberActivity {
	var merged *storage.MemberActivity
	seen := make(map[string]bool)
	seenAct := make(map[*storage.MemberActivity]bool)

	checkKey := func(k string) {
		if k == "" || seen[k] {
			return
		}
		seen[k] = true
		if act, ok := activities[k]; ok && act != nil {
			if seenAct[act] {
				return
			}
			seenAct[act] = true
			if merged == nil {
				c := *act
				merged = &c
			} else {
				merged.MessageCount += act.MessageCount
				if act.LastMessageAt.After(merged.LastMessageAt) {
					merged.LastMessageAt = act.LastMessageAt
				}
			}
		}
	}

	if !p.JID.IsEmpty() {
		checkKey(p.JID.ToNonAD().String())
		checkKey(p.JID.User)
	}
	if !p.LID.IsEmpty() {
		checkKey(p.LID.ToNonAD().String())
		checkKey(p.LID.User)
	}
	if !p.PhoneNumber.IsEmpty() {
		checkKey(p.PhoneNumber.ToNonAD().String())
		checkKey(p.PhoneNumber.User)
	}

	// Also perform database LID <-> PN reverse lookup if not found yet
	if merged == nil && db != nil {
		if p.LID.User != "" {
			if pn, err := db.GetPNFromLID(p.LID.User); err == nil && pn != "" {
				checkKey(pn + "@s.whatsapp.net")
				checkKey(pn)
			}
		}
		if p.PhoneNumber.User != "" {
			if lid, err := db.GetLIDFromPN(p.PhoneNumber.User); err == nil && lid != "" {
				checkKey(lid + "@lid")
				checkKey(lid)
			}
		}
		if p.JID.User != "" {
			if p.JID.Server != "lid" {
				if lid, err := db.GetLIDFromPN(p.JID.User); err == nil && lid != "" {
					checkKey(lid + "@lid")
					checkKey(lid)
				}
			} else {
				if pn, err := db.GetPNFromLID(p.JID.User); err == nil && pn != "" {
					checkKey(pn + "@s.whatsapp.net")
					checkKey(pn)
				}
			}
		}
	}

	return merged
}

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
				// If phone is LID (e.g. 14-15 digits), resolve to real phone number
				resolved := ctx.GetUserPhone(types.NewJID(phone, "lid"))
				if resolved != "" && resolved != phone {
					phone = resolved
				}
				if len(phone) >= 14 && ctx.Storage != nil {
					if pn, err := ctx.Storage.GetPNFromLID(phone); err == nil && pn != "" {
						phone = pn
					}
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
			botPhone := ""
			if ctx.Client.Store != nil && ctx.Client.Store.ID != nil {
				botJID = ctx.Client.Store.ID.ToNonAD().String()
				botPhone = ctx.Client.Store.ID.User
			}

			type inactiveItem struct {
				Phone         string
				LastMessageAt time.Time
				MessageCount  int
				NeverSpoke    bool
			}

			var inactiveList []inactiveItem
			adminsProtected := 0
			cutoff := time.Now().Add(-time.Duration(days) * 24 * time.Hour)

			for _, p := range info.Participants {
				pJID := p.JID.ToNonAD().String()
				if pJID == botJID || (botPhone != "" && (p.PhoneNumber.User == botPhone || p.JID.User == botPhone)) {
					continue
				}
				// Administradores nunca são marcados como inativos para remoção
				if p.IsAdmin || p.IsSuperAdmin {
					adminsProtected++
					continue
				}

				act := getParticipantActivity(p, activities, ctx.Storage)
				phone := ctx.GetUserPhone(p.JID)
				if phone == "" || (len(phone) >= 14 && p.PhoneNumber.User != "") {
					if p.PhoneNumber.User != "" {
						phone = p.PhoneNumber.User
					} else if p.JID.Server != "lid" && p.JID.User != "" {
						phone = p.JID.User
					}
				}

				if act == nil || act.MessageCount == 0 {
					inactiveList = append(inactiveList, inactiveItem{
						Phone:        phone,
						MessageCount: 0,
						NeverSpoke:   true,
					})
				} else if act.LastMessageAt.Before(cutoff) {
					inactiveList = append(inactiveList, inactiveItem{
						Phone:         phone,
						LastMessageAt: act.LastMessageAt,
						MessageCount:  act.MessageCount,
						NeverSpoke:    false,
					})
				}
			}

			if len(inactiveList) == 0 {
				_ = ctx.React("👏")
				return ctx.ReplyQuoted(fmt.Sprintf("🎉 *Parabéns!* Não foram encontrados membros comuns inativos há mais de *%d dias* neste grupo! (%d admins protegidos)", days, adminsProtected))
			}

			// Ordenação inteligente: primeiro quem nunca falou no grupo, depois quem falou há mais tempo
			sort.Slice(inactiveList, func(i, j int) bool {
				if inactiveList[i].NeverSpoke && !inactiveList[j].NeverSpoke {
					return true
				}
				if !inactiveList[i].NeverSpoke && inactiveList[j].NeverSpoke {
					return false
				}
				if !inactiveList[i].NeverSpoke && !inactiveList[j].NeverSpoke {
					return inactiveList[i].LastMessageAt.Before(inactiveList[j].LastMessageAt)
				}
				return inactiveList[i].Phone < inactiveList[j].Phone
			})

			var sb strings.Builder
			sb.WriteString(fmt.Sprintf("💤 *MEMBROS INATIVOS NO GRUPO (%d DIAS)* 💤\n", days))
			sb.WriteString(fmt.Sprintf("Total de inativos: *%d* membros comuns\n", len(inactiveList)))
			if adminsProtected > 0 {
				sb.WriteString(fmt.Sprintf("🛡️ *Admins protegidos:* %d (não inclusos para remoção)\n", adminsProtected))
			}
			sb.WriteString("\n")

			limitShow := 25
			for i, item := range inactiveList {
				if i >= limitShow {
					sb.WriteString(fmt.Sprintf("\n... e mais *%d* membros inativos.", len(inactiveList)-limitShow))
					break
				}
				if item.NeverSpoke {
					sb.WriteString(fmt.Sprintf("• @%s (Nunca falou no grupo)\n", item.Phone))
				} else {
					diffDays := int(time.Since(item.LastMessageAt).Hours() / 24)
					if diffDays < days {
						diffDays = days
					}
					sb.WriteString(fmt.Sprintf("• @%s (Sem falar há %d dias, %d msgs acumuladas)\n", item.Phone, diffDays, item.MessageCount))
				}
			}

			sb.WriteString("\n━━━━━━━━━━━━━━━━━━━━\n")
			sb.WriteString(fmt.Sprintf("💡 *Aos Administradores:* Para remover todos os %d inativos deste período com segurança, digite:\n`%skickinativos %d`", len(inactiveList), ctx.Config.Prefix, days))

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
			botPhone := ""
			if ctx.Client.Store != nil && ctx.Client.Store.ID != nil {
				botJID = ctx.Client.Store.ID.ToNonAD().String()
				botPhone = ctx.Client.Store.ID.User
			}

			var candidates []types.JID
			cutoff := time.Now().Add(-time.Duration(days) * 24 * time.Hour)

			for _, p := range info.Participants {
				pJID := p.JID.ToNonAD().String()
				if pJID == botJID || (botPhone != "" && (p.PhoneNumber.User == botPhone || p.JID.User == botPhone)) {
					continue
				}
				if p.IsAdmin || p.IsSuperAdmin {
					continue
				}

				act := getParticipantActivity(p, activities, ctx.Storage)
				if act == nil || act.MessageCount == 0 {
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
