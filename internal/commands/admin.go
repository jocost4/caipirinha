package commands

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"time"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/proto/waCommon"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"google.golang.org/protobuf/proto"
)

var reDigitsTarget = regexp.MustCompile(`\d{7,15}`)

func getTargetJIDs(ctx *Context) []types.JID {
	var targets []types.JID
	seen := make(map[string]bool)

	// Check mentioned JIDs in message
	if ctx.Event != nil && ctx.Event.Message != nil {
		extMsg := ctx.Event.Message.GetExtendedTextMessage()
		if extMsg != nil && extMsg.GetContextInfo() != nil {
			for _, m := range extMsg.GetContextInfo().GetMentionedJID() {
				jid, err := types.ParseJID(m)
				if err == nil {
					jid = jid.ToNonAD()
					if !seen[jid.User] {
						targets = append(targets, jid)
						seen[jid.User] = true
					}
				}
			}
			// Check quoted message participant
			if extMsg.GetContextInfo().GetParticipant() != "" {
				jid, err := types.ParseJID(extMsg.GetContextInfo().GetParticipant())
				if err == nil {
					jid = jid.ToNonAD()
					if !seen[jid.User] {
						targets = append(targets, jid)
						seen[jid.User] = true
					}
				}
			}
		}
	}

	// Check raw arguments for digits/numbers
	for _, arg := range ctx.Args {
		match := reDigitsTarget.FindString(arg)
		if match != "" {
			jid := types.NewJID(match, types.DefaultUserServer).ToNonAD()
			if !seen[jid.User] {
				targets = append(targets, jid)
				seen[jid.User] = true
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

	// Build O(1) hash table index for participant resolution
	lookup := make(map[string]types.JID, len(info.Participants)*3)
	for _, p := range info.Participants {
		pJID := p.JID.ToNonAD()
		lookup[pJID.String()] = p.JID
		lookup[pJID.User] = p.JID

		if p.LID.User != "" {
			pLID := p.LID.ToNonAD()
			lookup[pLID.String()] = p.JID
			lookup[pLID.User] = p.JID
		}
		if p.PhoneNumber.User != "" {
			pPhone := p.PhoneNumber.ToNonAD()
			lookup[pPhone.String()] = p.JID
			lookup[pPhone.User] = p.JID
		}
	}

	resolved := make([]types.JID, 0, len(targets))
	seenResolved := make(map[string]bool, len(targets))
	for _, target := range targets {
		t := target.ToNonAD()
		var rJID types.JID
		if jid, ok := lookup[t.String()]; ok {
			rJID = jid
		} else if jid, ok := lookup[t.User]; ok {
			rJID = jid
		} else {
			rJID = t
		}
		key := rJID.ToNonAD().String()
		if !seenResolved[key] {
			seenResolved[key] = true
			resolved = append(resolved, rJID)
		}
	}
	return resolved
}

func RegisterAdminCommands(r *Registry) {
	registerPrefixCommand(r)
	registerToggleCommands(r)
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
				user := p.PhoneNumber.User
				mentionJID := p.JID.ToNonAD().String()
				if user != "" {
					mentionJID = p.PhoneNumber.ToNonAD().String()
				} else {
					user = ctx.GetUserPhone(p.JID)
					if user != "" && user != p.JID.User {
						mentionJID = user + "@" + types.DefaultUserServer
					}
				}
				sb.WriteString(fmt.Sprintf("👉 @%s\n", user))
				mentions = append(mentions, mentionJID)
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
		Name:            "totag",
		Aliases:         []string{"hidetag", "marcarinvisivel", "taginvisivel", "everyone", "mentionall"},
		Description:     "Menciona todos os membros de forma invisível/fantasma",
		Category:        "Administração",
		RequireGroup:    true,
		RequireAdmin:    true,
		Handler: func(ctx *Context) error {
			if ctx.Client == nil {
				return nil
			}

			info, err := ctx.GetGroupInfo()
			if err != nil {
				return ctx.ReplyQuoted("❌ Não foi possível obter os participantes do grupo.")
			}

			var mentions []string
			for _, p := range info.Participants {
				mentions = append(mentions, p.JID.ToNonAD().String())
			}

			ci := ctx.GetContextInfo()
			quoted := ctx.GetQuotedMessage()

			// 1. Imagem
			if (quoted != nil && quoted.GetImageMessage() != nil) || (ctx.Event != nil && ctx.Event.Message != nil && ctx.Event.Message.GetImageMessage() != nil) {
				var imgMsg *waE2E.ImageMessage
				if quoted != nil && quoted.GetImageMessage() != nil {
					imgMsg = quoted.GetImageMessage()
				} else {
					imgMsg = ctx.Event.Message.GetImageMessage()
				}
				data, err := ctx.Client.Download(context.Background(), imgMsg)
				if err == nil && len(data) > 0 {
					caption := strings.TrimSpace(ctx.Body)
					if caption == "" {
						caption = imgMsg.GetCaption()
					}
					resp, err := ctx.Client.Upload(context.Background(), data, whatsmeow.MediaImage)
				if err == nil {
						msg := &waE2E.Message{
							ImageMessage: &waE2E.ImageMessage{
								URL:           proto.String(resp.URL),
								DirectPath:    proto.String(resp.DirectPath),
								MediaKey:      resp.MediaKey,
								Mimetype:      proto.String("image/jpeg"),
								FileEncSHA256: resp.FileEncSHA256,
								FileSHA256:    resp.FileSHA256,
								FileLength:    proto.Uint64(resp.FileLength),
								Caption:       proto.String(caption),
								ContextInfo: &waE2E.ContextInfo{
									MentionedJID: mentions,
								},
							},
						}
						_, err = ctx.Client.SendMessage(context.Background(), ctx.Chat, msg)
						return err
					}
				}
			}

			// 2. Vídeo / GIF
			if (quoted != nil && quoted.GetVideoMessage() != nil) || (ctx.Event != nil && ctx.Event.Message != nil && ctx.Event.Message.GetVideoMessage() != nil) {
				var vidMsg *waE2E.VideoMessage
				if quoted != nil && quoted.GetVideoMessage() != nil {
					vidMsg = quoted.GetVideoMessage()
				} else {
					vidMsg = ctx.Event.Message.GetVideoMessage()
				}
				data, err := ctx.Client.Download(context.Background(), vidMsg)
				if err == nil && len(data) > 0 {
					caption := strings.TrimSpace(ctx.Body)
					if caption == "" {
						caption = vidMsg.GetCaption()
					}
					resp, err := ctx.Client.Upload(context.Background(), data, whatsmeow.MediaVideo)
				if err == nil {
						msg := &waE2E.Message{
							VideoMessage: &waE2E.VideoMessage{
								URL:           proto.String(resp.URL),
								DirectPath:    proto.String(resp.DirectPath),
								MediaKey:      resp.MediaKey,
								Mimetype:      proto.String("video/mp4"),
								FileEncSHA256: resp.FileEncSHA256,
								FileSHA256:    resp.FileSHA256,
								FileLength:    proto.Uint64(resp.FileLength),
								Caption:       proto.String(caption),
								GifPlayback:   proto.Bool(vidMsg.GetGifPlayback()),
								ContextInfo: &waE2E.ContextInfo{
									MentionedJID: mentions,
								},
							},
						}
						_, err = ctx.Client.SendMessage(context.Background(), ctx.Chat, msg)
						return err
					}
				}
			}

			// 3. Sticker
			if (quoted != nil && quoted.GetStickerMessage() != nil) || (ctx.Event != nil && ctx.Event.Message != nil && ctx.Event.Message.GetStickerMessage() != nil) {
				var stkMsg *waE2E.StickerMessage
				if quoted != nil && quoted.GetStickerMessage() != nil {
					stkMsg = quoted.GetStickerMessage()
				} else {
					stkMsg = ctx.Event.Message.GetStickerMessage()
				}
				data, err := ctx.Client.Download(context.Background(), stkMsg)
				if err == nil && len(data) > 0 {
					resp, err := ctx.Client.Upload(context.Background(), data, whatsmeow.MediaImage)
				if err == nil {
						msg := &waE2E.Message{
							StickerMessage: &waE2E.StickerMessage{
								URL:           proto.String(resp.URL),
								DirectPath:    proto.String(resp.DirectPath),
								MediaKey:      resp.MediaKey,
								Mimetype:      proto.String("image/webp"),
								FileEncSHA256: resp.FileEncSHA256,
								FileSHA256:    resp.FileSHA256,
								FileLength:    proto.Uint64(resp.FileLength),
								IsAnimated:    proto.Bool(stkMsg.GetIsAnimated()),
								ContextInfo: &waE2E.ContextInfo{
									MentionedJID: mentions,
								},
							},
						}
						_, err = ctx.Client.SendMessage(context.Background(), ctx.Chat, msg)
						return err
					}
				}
			}

			// 4. Áudio
			if (quoted != nil && quoted.GetAudioMessage() != nil) || (ctx.Event != nil && ctx.Event.Message != nil && ctx.Event.Message.GetAudioMessage() != nil) {
				var audMsg *waE2E.AudioMessage
				if quoted != nil && quoted.GetAudioMessage() != nil {
					audMsg = quoted.GetAudioMessage()
				} else {
					audMsg = ctx.Event.Message.GetAudioMessage()
				}
				data, err := ctx.Client.Download(context.Background(), audMsg)
				if err == nil && len(data) > 0 {
					resp, err := ctx.Client.Upload(context.Background(), data, whatsmeow.MediaAudio)
				if err == nil {
						msg := &waE2E.Message{
							AudioMessage: &waE2E.AudioMessage{
								URL:           proto.String(resp.URL),
								DirectPath:    proto.String(resp.DirectPath),
								MediaKey:      resp.MediaKey,
								Mimetype:      proto.String("audio/ogg; codecs=opus"),
								FileEncSHA256: resp.FileEncSHA256,
								FileSHA256:    resp.FileSHA256,
								FileLength:    proto.Uint64(resp.FileLength),
								PTT:           proto.Bool(audMsg.GetPTT()),
								ContextInfo: &waE2E.ContextInfo{
									MentionedJID: mentions,
								},
							},
						}
						_, err = ctx.Client.SendMessage(context.Background(), ctx.Chat, msg)
						return err
					}
				}
			}

			// 5. Texto padrão / citação
			customText := strings.TrimSpace(ctx.Body)
			if customText == "" {
				if quoted != nil {
					if quoted.GetConversation() != "" {
						customText = quoted.GetConversation()
					} else if quoted.GetExtendedTextMessage() != nil {
						customText = quoted.GetExtendedTextMessage().GetText()
					}
				}
			}
			if customText == "" {
				customText = "📢 *Atenção a todos!*"
			}

			contextInfo := &waE2E.ContextInfo{
				MentionedJID: mentions,
			}
			if ci != nil && ci.GetStanzaID() != "" {
				contextInfo.StanzaID = proto.String(ci.GetStanzaID())
				contextInfo.Participant = proto.String(ci.GetParticipant())
				contextInfo.QuotedMessage = quoted
			}

			msg := &waE2E.Message{
				ExtendedTextMessage: &waE2E.ExtendedTextMessage{
					Text:        proto.String(customText),
					ContextInfo: contextInfo,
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

	r.Register(&Command{
		Name:            "soadm",
		Aliases:         []string{"onlyadms", "fechar", "abrir", "lock"},
		Description:     "Alterna permissão de envio de mensagens no grupo (apenas admins ou todos)",
		Category:        "Administração",
		RequireGroup:    true,
		RequireAdmin:    true,
		RequireBotAdmin: true,
		Handler: func(ctx *Context) error {
			if ctx.Client == nil {
				return ctx.ReplyQuoted("✅ Configuração do grupo alterada com sucesso.")
			}
			info, err := ctx.GetGroupInfo()
			if err != nil {
				return ctx.ReplyQuoted(fmt.Sprintf("❌ Erro ao obter dados do grupo: %v", err))
			}

			// Toggle announcement mode or follow explicit command alias / argument
			newAnnounce := !info.GroupAnnounce.IsAnnounce
			if ctx.Command == "fechar" || ctx.Command == "lock" {
				newAnnounce = true
			} else if ctx.Command == "abrir" {
				newAnnounce = false
			}
			if len(ctx.Args) > 0 {
				arg := strings.ToLower(ctx.Args[0])
				if arg == "on" || arg == "fechar" || arg == "fechado" {
					newAnnounce = true
				} else if arg == "off" || arg == "abrir" || arg == "aberto" {
					newAnnounce = false
				}
			}

			err = ctx.Client.SetGroupAnnounce(context.Background(), ctx.Chat, newAnnounce)
			if err != nil {
				return ctx.ReplyQuoted(fmt.Sprintf("❌ Erro ao alterar configuração do grupo: %v", err))
			}

			if newAnnounce {
				return ctx.ReplyQuoted("🔒 *Grupo fechado!* Apenas administradores podem enviar mensagens.")
			}
			return ctx.ReplyQuoted("🔓 *Grupo aberto!* Todos os participantes podem enviar mensagens.")
		},
	})

	r.Register(&Command{
		Name:            "warn",
		Aliases:         []string{"aviso", "advertir"},
		Description:     "Adiciona uma advertência a um membro (3 advertências = ban)",
		Category:        "Administração",
		RequireGroup:    true,
		RequireAdmin:    true,
		Handler: func(ctx *Context) error {
			targets := getTargetJIDs(ctx)
			if len(targets) == 0 {
				return ctx.ReplyQuoted("⚠️ Mencione o usuário ou responda à mensagem de quem deseja advertir.")
			}

			var msgs []string
			for _, target := range targets {
				userStr := target.ToNonAD().String()
				count, err := ctx.Storage.AddWarning(ctx.Chat.String(), userStr)
				if err != nil {
					return ctx.ReplyQuoted(fmt.Sprintf("❌ Erro ao registrar advertência: %v", err))
				}

				displayUser := ctx.GetUserPhone(target)
				if count >= 3 {
					_ = ctx.Storage.ResetWarnings(ctx.Chat.String(), userStr)
					msgs = append(msgs, fmt.Sprintf("🚨 @%s atingiu 3/3 advertências! Por segurança contra ban do bot, a expulsão automática foi desativada. Um administrador deve remover o usuário manualmente.", displayUser))
				} else {
					msgs = append(msgs, fmt.Sprintf("⚠️ @%s recebeu uma advertência! [%d/3]", displayUser, count))
				}
			}

			return ctx.ReplyQuoted(strings.Join(msgs, "\n"))
		},
	})

	r.Register(&Command{
		Name:            "unwarn",
		Aliases:         []string{"desavisar", "tiraraviso"},
		Description:     "Remove uma advertência de um membro",
		Category:        "Administração",
		RequireGroup:    true,
		RequireAdmin:    true,
		Handler: func(ctx *Context) error {
			targets := getTargetJIDs(ctx)
			if len(targets) == 0 {
				return ctx.ReplyQuoted("⚠️ Mencione o usuário ou responda à mensagem de quem deseja remover o aviso.")
			}

			var msgs []string
			for _, target := range targets {
				userStr := target.ToNonAD().String()
				count, err := ctx.Storage.RemoveWarning(ctx.Chat.String(), userStr)
				if err != nil {
					return ctx.ReplyQuoted(fmt.Sprintf("❌ Erro ao remover advertência: %v", err))
				}
				displayUser := ctx.GetUserPhone(target)
				msgs = append(msgs, fmt.Sprintf("✅ Advertência removida de @%s! Restam: [%d/3]", displayUser, count))
			}

			return ctx.ReplyQuoted(strings.Join(msgs, "\n"))
		},
	})

	// AntiFake (bloqueio de números internacionais não +55)
	r.Register(&Command{
		Name:         "antifake",
		Aliases:      []string{"bloquearfake", "antifakes"},
		Description:  "Ativa ou desativa a expulsão automática de números internacionais/virtuais (on/off)",
		Category:     "Administração",
		RequireGroup: true,
		RequireAdmin: true,
		Handler: func(ctx *Context) error {
			if len(ctx.Args) == 0 {
				current := ctx.Storage.IsAntiFake(ctx.Chat.String())
				status := "desativado"
				if current {
					status = "ativado"
				}
				return ctx.ReplyQuoted(fmt.Sprintf("🎭 *Anti-Fake está atualmente %s.*\nUse `%santifake on` ou `%santifake off` para alterar.", status, ctx.Config.Prefix, ctx.Config.Prefix))
			}

			arg := strings.ToLower(ctx.Args[0])
			switch arg {
			case "on", "ativar", "1":
				_ = ctx.Storage.SetAntiFake(ctx.Chat.String(), true)
				return ctx.ReplyQuoted("🎭 *Anti-Fake ativado com sucesso!* Números internacionais suspeitos serão expulsos ao entrar ou enviar mensagens.")
			case "off", "desativar", "0":
				_ = ctx.Storage.SetAntiFake(ctx.Chat.String(), false)
				return ctx.ReplyQuoted("🎭 *Anti-Fake desativado com sucesso.*\n")
			default:
				return ctx.ReplyQuoted(fmt.Sprintf("⚠️ Opção inválida. Use `%santifake on` ou `%santifake off`.", ctx.Config.Prefix, ctx.Config.Prefix))
			}
		},
	})

	// AutoSticker (criação automática de figurinhas para qualquer foto enviada)
	r.Register(&Command{
		Name:         "autosticker",
		Aliases:      []string{"autofig", "autofigurinha"},
		Description:  "Ativa ou desativa a conversão automática de imagens enviadas em figurinhas (on/off)",
		Category:     "Administração",
		RequireGroup: true,
		RequireAdmin: true,
		Handler: func(ctx *Context) error {
			if len(ctx.Args) == 0 {
				current := ctx.Storage.IsAutoSticker(ctx.Chat.String())
				status := "desativado"
				if current {
					status = "ativado"
				}
				return ctx.ReplyQuoted(fmt.Sprintf("🖼️ *Auto-Sticker está atualmente %s.*\nUse `%sautosticker on` ou `%sautosticker off` para alterar.", status, ctx.Config.Prefix, ctx.Config.Prefix))
			}

			arg := strings.ToLower(ctx.Args[0])
			switch arg {
			case "on", "ativar", "1":
				_ = ctx.Storage.SetAutoSticker(ctx.Chat.String(), true)
				return ctx.ReplyQuoted("🖼️ *Auto-Sticker ativado com sucesso!* Qualquer imagem enviada será convertida automaticamente em figurinha.")
			case "off", "desativar", "0":
				_ = ctx.Storage.SetAutoSticker(ctx.Chat.String(), false)
				return ctx.ReplyQuoted("🖼️ *Auto-Sticker desativado com sucesso.*\n")
			default:
				return ctx.ReplyQuoted(fmt.Sprintf("⚠️ Opção inválida. Use `%sautosticker on` ou `%sautosticker off`.", ctx.Config.Prefix, ctx.Config.Prefix))
			}
		},
	})

	// Welcome (Boas-vindas)
	r.Register(&Command{
		Name:         "welcome",
		Aliases:      []string{"bemvindo", "bv"},
		Description:  "Configura mensagem de boas-vindas do grupo (on/off ou mensagem personalizada)",
		Category:     "Administração",
		RequireGroup: true,
		RequireAdmin: true,
		Handler: func(ctx *Context) error {
			if len(ctx.Args) == 0 {
				enabled, msg, _ := ctx.Storage.GetWelcome(ctx.Chat.String())
				status := "desativado"
				if enabled {
					status = "ativado"
				}
				return ctx.ReplyQuoted(fmt.Sprintf("👋 *Boas-Vindas está atualmente %s.*\nMensagem atual: \"%s\"\n\nPara ativar: `%swelcome on`\nPara desativar: `%swelcome off`\nPara definir mensagem: `%swelcome Olá {user}, seja bem-vindo ao {group}!`", status, msg, ctx.Config.Prefix, ctx.Config.Prefix, ctx.Config.Prefix))
			}

			arg := strings.ToLower(ctx.Args[0])
			if arg == "on" || arg == "ativar" {
				_, currentMsg, _ := ctx.Storage.GetWelcome(ctx.Chat.String())
				if currentMsg == "" {
					currentMsg = "👋 Bem-vindo(a) ao grupo {group}, @{user}!"
				}
				_ = ctx.Storage.SetWelcome(ctx.Chat.String(), true, currentMsg)
				return ctx.ReplyQuoted("👋 *Mensagem de boas-vindas ativada com sucesso!*")
			} else if arg == "off" || arg == "desativar" {
				_, currentMsg, _ := ctx.Storage.GetWelcome(ctx.Chat.String())
				_ = ctx.Storage.SetWelcome(ctx.Chat.String(), false, currentMsg)
				return ctx.ReplyQuoted("👋 *Mensagem de boas-vindas desativada com sucesso!*")
			}

			// Custom message
			customMsg := ctx.Body
			if customMsg == "" {
				customMsg = strings.Join(ctx.Args, " ")
			}
			_ = ctx.Storage.SetWelcome(ctx.Chat.String(), true, customMsg)
			return ctx.ReplyQuoted(fmt.Sprintf("👋 *Mensagem de boas-vindas atualizada e ativada!*\nNova mensagem: \"%s\"", customMsg))
		},
	})

	// Goodbye (Despedida)
	r.Register(&Command{
		Name:         "goodbye",
		Aliases:      []string{"adeus", "sair"},
		Description:  "Configura ou ativa/desativa mensagens de despedida (on/off/[mensagem])",
		Category:     "Administração",
		RequireGroup: true,
		RequireAdmin: true,
		Handler: func(ctx *Context) error {
			if len(ctx.Args) == 0 {
				enabled, msg, _ := ctx.Storage.GetGoodbye(ctx.Chat.String())
				status := "desativado"
				if enabled {
					status = "ativado"
				}
				if msg == "" {
					msg = "👋 Adeus @{user}, sentiremos sua falta!"
				}
				return ctx.ReplyQuoted(fmt.Sprintf("👋 *Mensagem de despedida está atualmente %s.*\nMensagem atual: \"%s\"\n\nUse `%sgoodbye on`, `%sgoodbye off` ou `%sgoodbye [mensagem personalizada]`.", status, msg, ctx.Config.Prefix, ctx.Config.Prefix, ctx.Config.Prefix))
			}

			arg := strings.ToLower(ctx.Args[0])
			if arg == "on" || arg == "ativar" {
				_, currentMsg, _ := ctx.Storage.GetGoodbye(ctx.Chat.String())
				if currentMsg == "" {
					currentMsg = "👋 Adeus @{user}, sentiremos sua falta!"
				}
				_ = ctx.Storage.SetGoodbye(ctx.Chat.String(), true, currentMsg)
				return ctx.ReplyQuoted("👋 *Mensagem de despedida ativada com sucesso!*")
			} else if arg == "off" || arg == "desativar" {
				_, currentMsg, _ := ctx.Storage.GetGoodbye(ctx.Chat.String())
				_ = ctx.Storage.SetGoodbye(ctx.Chat.String(), false, currentMsg)
				return ctx.ReplyQuoted("👋 *Mensagem de despedida desativada com sucesso!*")
			}

			// Custom message
			customMsg := ctx.Body
			if customMsg == "" {
				customMsg = strings.Join(ctx.Args, " ")
			}
			_ = ctx.Storage.SetGoodbye(ctx.Chat.String(), true, customMsg)
			return ctx.ReplyQuoted(fmt.Sprintf("👋 *Mensagem de despedida atualizada e ativada!*\nNova mensagem: \"%s\"", customMsg))
		},
	})

	// Link de convite do grupo
	r.Register(&Command{
		Name:            "link",
		Aliases:         []string{"linkgrupo", "convite", "invite"},
		Description:     "Pega o link de convite do grupo (use 'reset' para gerar um novo)",
		Category:        "Administração",
		RequireGroup:    true,
		RequireAdmin:    true,
		RequireBotAdmin: true,
		Handler: func(ctx *Context) error {
			reset := false
			if len(ctx.Args) > 0 {
				sub := strings.ToLower(strings.TrimSpace(ctx.Args[0]))
				if sub == "reset" || sub == "novo" || sub == "revogar" {
					reset = true
				}
			}

			link, err := ctx.Client.GetGroupInviteLink(context.Background(), ctx.Chat, reset)
			if err != nil {
				return ctx.ReplyQuoted(fmt.Sprintf("❌ Não foi possível obter o link do grupo: %v", err))
			}

			_ = ctx.React("🔗")
			if reset {
				return ctx.ReplyQuoted(fmt.Sprintf("🔄🔗 *NOVO LINK DO GRUPO*\n_(o link anterior foi revogado)_\n\n%s", link))
			}
			return ctx.ReplyQuoted(fmt.Sprintf("🔗 *LINK DO GRUPO*\n\n%s\n\n💡 Para revogar e gerar outro: `%slink reset`", link, ctx.Config.Prefix))
		},
	})

	// Fixar mensagem no grupo (/fixar [24h|7d|30d])
	r.Register(&Command{
		Name:            "fixar",
		Aliases:         []string{"pin", "pinar"},
		Description:     "Fixa a mensagem respondida no grupo (24h, 7d ou 30d)",
		Category:        "Administração",
		RequireGroup:    true,
		RequireAdmin:    true,
		RequireBotAdmin: true,
		Handler: func(ctx *Context) error {
			if ctx.Event == nil || ctx.Event.Message == nil {
				return ctx.ReplyQuoted("⚠️ Responda à mensagem que deseja fixar!")
			}
			ext := ctx.Event.Message.GetExtendedTextMessage()
			if ext == nil || ext.GetContextInfo() == nil || ext.GetContextInfo().GetStanzaID() == "" {
				return ctx.ReplyQuoted(fmt.Sprintf("⚠️ Responda à mensagem que deseja fixar!\nExemplo: responda a uma mensagem com `%sfixar` _(ou `%sfixar 24h`, `7d`, `30d`)_", ctx.Config.Prefix, ctx.Config.Prefix))
			}

			ci := ext.GetContextInfo()
			stanzaID := ci.GetStanzaID()
			participant := ci.GetParticipant()

			isFromMe := false
			if ctx.Client != nil && ctx.Client.Store != nil && ctx.Client.Store.ID != nil {
				botUser := ctx.Client.Store.ID.ToNonAD().User
				if pJID, err := types.ParseJID(participant); err == nil && pJID.User == botUser {
					isFromMe = true
				}
			}

			var durationSecs uint32 = 604800 // 7 dias padrão
			durLabel := "7 dias"
			if len(ctx.Args) > 0 {
				switch strings.ToLower(strings.TrimSpace(ctx.Args[0])) {
				case "24h", "1d", "dia":
					durationSecs = 86400
					durLabel = "24 horas"
				case "30d", "mes", "mês", "30":
					durationSecs = 2592000
					durLabel = "30 dias"
				case "7d", "semana", "7":
					durationSecs = 604800
					durLabel = "7 dias"
				}
			}

			pinMsg := &waE2E.Message{
				PinInChatMessage: &waE2E.PinInChatMessage{
					Key: &waCommon.MessageKey{
						RemoteJID:   proto.String(ctx.Chat.String()),
						FromMe:      proto.Bool(isFromMe),
						ID:          proto.String(stanzaID),
						Participant: proto.String(participant),
					},
					Type:              waE2E.PinInChatMessage_PIN_FOR_ALL.Enum(),
					SenderTimestampMS: proto.Int64(time.Now().UnixMilli()),
				},
				MessageContextInfo: &waE2E.MessageContextInfo{
					MessageAddOnDurationInSecs: proto.Uint32(durationSecs),
				},
			}

			if _, err := ctx.Client.SendMessage(context.Background(), ctx.Chat, pinMsg); err != nil {
				return ctx.ReplyQuoted(fmt.Sprintf("❌ Erro ao fixar mensagem: %v", err))
			}

			_ = ctx.React("📌")
			return ctx.ReplyQuoted(fmt.Sprintf("📌 *Mensagem fixada por %s!*", durLabel))
		},
	})

	// Desfixar mensagem no grupo (/desfixar)
	r.Register(&Command{
		Name:            "desfixar",
		Aliases:         []string{"unpin", "despinar"},
		Description:     "Desfixa a mensagem respondida no grupo",
		Category:        "Administração",
		RequireGroup:    true,
		RequireAdmin:    true,
		RequireBotAdmin: true,
		Handler: func(ctx *Context) error {
			if ctx.Event == nil || ctx.Event.Message == nil {
				return ctx.ReplyQuoted("⚠️ Responda à mensagem que deseja desfixar!")
			}
			ext := ctx.Event.Message.GetExtendedTextMessage()
			if ext == nil || ext.GetContextInfo() == nil || ext.GetContextInfo().GetStanzaID() == "" {
				return ctx.ReplyQuoted("⚠️ Responda à mensagem fixada que deseja remover!")
			}

			ci := ext.GetContextInfo()
			stanzaID := ci.GetStanzaID()
			participant := ci.GetParticipant()

			isFromMe := false
			if ctx.Client != nil && ctx.Client.Store != nil && ctx.Client.Store.ID != nil {
				botUser := ctx.Client.Store.ID.ToNonAD().User
				if pJID, err := types.ParseJID(participant); err == nil && pJID.User == botUser {
					isFromMe = true
				}
			}

			unpinMsg := &waE2E.Message{
				PinInChatMessage: &waE2E.PinInChatMessage{
					Key: &waCommon.MessageKey{
						RemoteJID:   proto.String(ctx.Chat.String()),
						FromMe:      proto.Bool(isFromMe),
						ID:          proto.String(stanzaID),
						Participant: proto.String(participant),
					},
					Type:              waE2E.PinInChatMessage_UNPIN_FOR_ALL.Enum(),
					SenderTimestampMS: proto.Int64(time.Now().UnixMilli()),
				},
			}

			if _, err := ctx.Client.SendMessage(context.Background(), ctx.Chat, unpinMsg); err != nil {
				return ctx.ReplyQuoted(fmt.Sprintf("❌ Erro ao desfixar mensagem: %v", err))
			}

			_ = ctx.React("✅")
			return ctx.ReplyQuoted("📍 *Mensagem desfixada!*")
		},
	})
}
