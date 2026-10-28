package commands

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"google.golang.org/protobuf/proto"
)

func getTargetJIDs(ctx *Context) []types.JID {
	var targets []types.JID
	seen := make(map[string]bool)

	// Check mentioned JIDs in message
	extMsg := ctx.Event.Message.GetExtendedTextMessage()
	if extMsg != nil && extMsg.GetContextInfo() != nil {
		for _, m := range extMsg.GetContextInfo().GetMentionedJID() {
			jid, err := types.ParseJID(m)
			if err == nil {
				jid = jid.ToNonAD()
				if !seen[jid.String()] {
					targets = append(targets, jid)
					seen[jid.String()] = true
				}
			}
		}
		// Check quoted message participant
		if extMsg.GetContextInfo().GetParticipant() != "" {
			jid, err := types.ParseJID(extMsg.GetContextInfo().GetParticipant())
			if err == nil {
				jid = jid.ToNonAD()
				if !seen[jid.String()] {
					targets = append(targets, jid)
					seen[jid.String()] = true
				}
			}
		}
	}

	// Check raw arguments for digits/numbers
	re := regexp.MustCompile(`\d{7,15}`)
	for _, arg := range ctx.Args {
		match := re.FindString(arg)
		if match != "" {
			jid := types.NewJID(match, types.DefaultUserServer).ToNonAD()
			if !seen[jid.String()] {
				targets = append(targets, jid)
				seen[jid.String()] = true
			}
		}
	}

	return resolveGroupParticipantJIDs(ctx, targets)
}

func resolveGroupParticipantJIDs(ctx *Context, targets []types.JID) []types.JID {
	if !ctx.IsGroup || len(targets) == 0 {
		return targets
	}
	info, err := ctx.GetGroupInfo()
	if err != nil {
		return targets
	}

	resolved := make([]types.JID, 0, len(targets))
	for _, target := range targets {
		matched := false
		targetNonAD := target.ToNonAD()
		for _, p := range info.Participants {
			pJID := p.JID.ToNonAD()
			pLID := p.LID.ToNonAD()
			pPhone := p.PhoneNumber.ToNonAD()

			if pJID == targetNonAD || (pLID.User != "" && pLID == targetNonAD) || (pPhone.User != "" && pPhone == targetNonAD) ||
				pJID.User == targetNonAD.User || (pLID.User != "" && pLID.User == targetNonAD.User) || (pPhone.User != "" && pPhone.User == targetNonAD.User) {
				resolved = append(resolved, p.JID)
				matched = true
				break
			}
		}
		if !matched {
			resolved = append(resolved, targetNonAD)
		}
	}
	return resolved
}

func RegisterAdminCommands(r *Registry) {
	r.Register(&Command{
		Name:            "tagall",
		Aliases:         []string{"marcar", "todos"},
		Description:     "Menciona todos os membros do grupo",
		Category:        "Administração",
		RequireGroup:    true,
		RequireAdmin:    true,
		Handler: func(ctx *Context) error {
			info, err := ctx.GetGroupInfo()
			if err != nil {
				return ctx.ReplyQuoted("❌ Não foi possível obter os participantes do grupo.")
			}

			customText := strings.TrimSpace(ctx.Body)
			if customText == "" {
				customText = "Atenção a todos!"
			}

			sb := strings.Builder{}
			sb.WriteString(fmt.Sprintf("📢 *%s*\n\n", customText))

			var mentions []string
			for _, p := range info.Participants {
				user := p.JID.User
				if p.PhoneNumber.User != "" {
					user = p.PhoneNumber.User
				}
				sb.WriteString(fmt.Sprintf("👉 @%s\n", user))
				mentions = append(mentions, p.JID.ToNonAD().String())
			}

			msg := &waE2E.Message{
				ExtendedTextMessage: &waE2E.ExtendedTextMessage{
					Text: proto.String(sb.String()),
					ContextInfo: &waE2E.ContextInfo{
						MentionedJID: mentions,
					},
				},
			}
			_, err = ctx.Client.SendMessage(context.Background(), ctx.Chat, msg)
			return err
		},
	})

	r.Register(&Command{
		Name:            "kick",
		Aliases:         []string{"ban", "expulsar"},
		Description:     "Remove membro(s) do grupo",
		Category:        "Administração",
		RequireGroup:    true,
		RequireAdmin:    true,
		RequireBotAdmin: true,
		Handler: func(ctx *Context) error {
			targets := getTargetJIDs(ctx)
			if len(targets) == 0 {
				return ctx.ReplyQuoted("⚠️ Mencione o usuário ou responda à mensagem de quem deseja remover.")
			}

			_, err := ctx.Client.UpdateGroupParticipants(context.Background(), ctx.Chat, targets, whatsmeow.ParticipantChangeRemove)
			if err != nil {
				return ctx.ReplyQuoted(fmt.Sprintf("❌ Erro ao remover usuário(s): %v", err))
			}

			_ = ctx.React("👋")
			return ctx.ReplyQuoted("✅ Membro(s) removido(s) com sucesso.")
		},
	})

	r.Register(&Command{
		Name:            "promote",
		Aliases:         []string{"promover"},
		Description:     "Promove membro(s) a administrador",
		Category:        "Administração",
		RequireGroup:    true,
		RequireAdmin:    true,
		RequireBotAdmin: true,
		Handler: func(ctx *Context) error {
			targets := getTargetJIDs(ctx)
			if len(targets) == 0 {
				return ctx.ReplyQuoted("⚠️ Mencione o usuário ou responda à mensagem de quem deseja promover.")
			}

			_, err := ctx.Client.UpdateGroupParticipants(context.Background(), ctx.Chat, targets, whatsmeow.ParticipantChangePromote)
			if err != nil {
				return ctx.ReplyQuoted(fmt.Sprintf("❌ Erro ao promover usuário(s): %v", err))
			}

			_ = ctx.React("👑")
			return ctx.ReplyQuoted("✅ Membro(s) promovido(s) a administrador com sucesso.")
		},
	})

	r.Register(&Command{
		Name:            "demote",
		Aliases:         []string{"rebaixar"},
		Description:     "Rebaixa administrador(es) para membro comum",
		Category:        "Administração",
		RequireGroup:    true,
		RequireAdmin:    true,
		RequireBotAdmin: true,
		Handler: func(ctx *Context) error {
			targets := getTargetJIDs(ctx)
			if len(targets) == 0 {
				return ctx.ReplyQuoted("⚠️ Mencione o usuário ou responda à mensagem de quem deseja rebaixar.")
			}

			_, err := ctx.Client.UpdateGroupParticipants(context.Background(), ctx.Chat, targets, whatsmeow.ParticipantChangeDemote)
			if err != nil {
				return ctx.ReplyQuoted(fmt.Sprintf("❌ Erro ao rebaixar usuário(s): %v", err))
			}

			return ctx.ReplyQuoted("✅ Administrador(es) rebaixado(s) com sucesso.")
		},
	})

	r.Register(&Command{
		Name:         "antilink",
		Description:  "Ativa ou desativa a proteção contra links no grupo (on/off)",
		Category:     "Administração",
		RequireGroup: true,
		RequireAdmin: true,
		Handler: func(ctx *Context) error {
			if len(ctx.Args) == 0 {
				current := ctx.Storage.IsAntiLink(ctx.Chat.String())
				status := "desativado"
				if current {
					status = "ativado"
				}
				return ctx.ReplyQuoted(fmt.Sprintf("🛡 *Anti-link está atualmente %s.*\nUse `%santilink on` ou `%santilink off` para alterar.", status, ctx.Config.Prefix, ctx.Config.Prefix))
			}

			arg := strings.ToLower(ctx.Args[0])
			switch arg {
			case "on", "ativar", "1":
				err := ctx.Storage.SetAntiLink(ctx.Chat.String(), true)
				if err != nil {
					return ctx.ReplyQuoted("❌ Erro ao salvar configuração de anti-link.")
				}
				return ctx.ReplyQuoted("🛡 *Anti-link ativado com sucesso!* Mensagens contendo links externos serão filtradas.")
			case "off", "desativar", "0":
				err := ctx.Storage.SetAntiLink(ctx.Chat.String(), false)
				if err != nil {
					return ctx.ReplyQuoted("❌ Erro ao salvar configuração de anti-link.")
				}
				return ctx.ReplyQuoted("🛡 *Anti-link desativado com sucesso.*")
			default:
				return ctx.ReplyQuoted(fmt.Sprintf("⚠️ Opção inválida. Use `%santilink on` ou `%santilink off`.", ctx.Config.Prefix, ctx.Config.Prefix))
			}
		},
	})
}
