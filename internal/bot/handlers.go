package bot

import (
	"context"
	"fmt"
	"log"
	"regexp"
	"strings"
	"sync"
	"time"

	"caipirinha/internal/commands"
	"caipirinha/internal/config"
	"caipirinha/internal/logger"
	"caipirinha/internal/storage"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
)

var (
	urlRegex     = regexp.MustCompile(`(?i)(https?:\/\/|chat\.whatsapp\.com\/|wa\.me\/)`)
	botStartTime = time.Now()
)

type userFloodState struct {
	lastCmdTime time.Time
	burstCount  int
	windowStart time.Time
	mutedUntil  time.Time
	warningSent bool
}

type Handler struct {
	client     *whatsmeow.Client
	registry   *commands.Registry
	storage    *storage.DB
	cfg        *config.Config
	floodMutex sync.Mutex
	floodMap   map[string]*userFloodState
}

func NewHandler(client *whatsmeow.Client, reg *commands.Registry, db *storage.DB, cfg *config.Config) *Handler {
	return &Handler{
		client:   client,
		registry: reg,
		storage:  db,
		cfg:      cfg,
		floodMap: make(map[string]*userFloodState),
	}
}

func (h *Handler) Register() {
	h.client.AddEventHandler(h.handleEvent)
}

func (h *Handler) handleEvent(evt interface{}) {
	switch v := evt.(type) {
	case *events.Message:
		h.handleMessage(v)
	case *events.GroupInfo:
		h.handleGroupInfo(v)
	}
}

func (h *Handler) handleGroupInfo(evt *events.GroupInfo) {
	if evt == nil {
		return
	}
	groupJID := evt.JID

	// 1. Group Join: AntiFake & Welcome
	if len(evt.Join) > 0 {
		isAntiFake := h.storage.IsAntiFake(groupJID.String())
		welcomeEnabled, welcomeMsg, _ := h.storage.GetWelcome(groupJID.String())
		if welcomeMsg == "" {
			welcomeMsg = "👋 Bem-vindo(a) ao grupo {group}, @{user}!"
		}

		for _, user := range evt.Join {
			userNonAD := user.ToNonAD()

			// AntiFake check on Join (do not kick automatically to prevent WhatsApp bans)
			if isAntiFake && userNonAD.Server != "lid" && !strings.HasPrefix(userNonAD.User, "55") {
				kickMsg := fmt.Sprintf("⚠️ *Anti-Fake:* @%s entrou no grupo com número estrangeiro/virtual. Por segurança, a remoção automática via bot foi desativada; administradores podem avaliar e remover manualmente se necessário.", userNonAD.User)
				_, _ = h.client.SendMessage(context.Background(), groupJID, &waE2E.Message{
					ExtendedTextMessage: &waE2E.ExtendedTextMessage{
						Text: &kickMsg,
						ContextInfo: &waE2E.ContextInfo{
							MentionedJID: []string{userNonAD.String()},
						},
					},
				})
				continue
			}

			// Welcome message
			if welcomeEnabled {
				groupName := "grupo"
				info, err := h.client.GetGroupInfo(context.Background(), groupJID)
				if err == nil && info != nil && info.GroupName.Name != "" {
					groupName = info.GroupName.Name
				}

				displayUser := h.resolveParticipantPhone(info, userNonAD)
				mentionJID := userNonAD.String()
				if displayUser != "" && displayUser != userNonAD.User {
					mentionJID = displayUser + "@" + types.DefaultUserServer
				}
				text := strings.ReplaceAll(welcomeMsg, "{group}", groupName)
				text = strings.ReplaceAll(text, "{user}", displayUser)
				_, _ = h.client.SendMessage(context.Background(), groupJID, &waE2E.Message{
					ExtendedTextMessage: &waE2E.ExtendedTextMessage{
						Text: &text,
						ContextInfo: &waE2E.ContextInfo{
							MentionedJID: []string{mentionJID},
						},
					},
				})
			}
		}
	}

	// 2. Group Leave: Goodbye
	if len(evt.Leave) > 0 {
		goodbyeEnabled, goodbyeMsg, _ := h.storage.GetGoodbye(groupJID.String())
		if goodbyeEnabled {
			if goodbyeMsg == "" {
				goodbyeMsg = "👋 Adeus @{user}, sentiremos sua falta!"
			}

			groupName := "grupo"
			info, err := h.client.GetGroupInfo(context.Background(), groupJID)
			if err == nil && info != nil && info.GroupName.Name != "" {
				groupName = info.GroupName.Name
			}

			for _, user := range evt.Leave {
				userNonAD := user.ToNonAD()
				displayUser := h.resolveParticipantPhone(info, userNonAD)
				mentionJID := userNonAD.String()
				if displayUser != "" && displayUser != userNonAD.User {
					mentionJID = displayUser + "@" + types.DefaultUserServer
				}
				text := strings.ReplaceAll(goodbyeMsg, "{group}", groupName)
				text = strings.ReplaceAll(text, "{user}", displayUser)
				_, _ = h.client.SendMessage(context.Background(), groupJID, &waE2E.Message{
					ExtendedTextMessage: &waE2E.ExtendedTextMessage{
						Text: &text,
						ContextInfo: &waE2E.ContextInfo{
							MentionedJID: []string{mentionJID},
						},
					},
				})
			}
		}
	}
}

func extractMessageText(msg *waE2E.Message) string {
	msg = commands.UnwrapMessage(msg)
	if msg == nil {
		return ""
	}
	if msg.Conversation != nil && *msg.Conversation != "" {
		return *msg.Conversation
	}
	if msg.ExtendedTextMessage != nil && msg.ExtendedTextMessage.Text != nil {
		return *msg.ExtendedTextMessage.Text
	}
	if msg.ImageMessage != nil && msg.ImageMessage.Caption != nil {
		return *msg.ImageMessage.Caption
	}
	if msg.VideoMessage != nil && msg.VideoMessage.Caption != nil {
		return *msg.VideoMessage.Caption
	}
	if msg.DocumentMessage != nil && msg.DocumentMessage.Caption != nil {
		return *msg.DocumentMessage.Caption
	}
	return ""
}

func (h *Handler) handleMessage(evt *events.Message) {
	if evt == nil {
		return
	}
	// Ignore status broadcast
	if evt.Info.Chat.String() == "status@broadcast" {
		return
	}

	// 0. Anti-Backlog (KillovSky Íris pattern): Ignore messages older than 45s to avoid reply storms on reconnect
	if !evt.Info.Timestamp.IsZero() && time.Since(evt.Info.Timestamp) > 45*time.Second {
		return
	}

	isGroup := evt.Info.IsGroup
	sender := evt.Info.Sender
	chat := evt.Info.Chat
	if evt.Info.IsFromMe && sender.IsEmpty() && h.client.Store.ID != nil {
		sender = *h.client.Store.ID
	}

	// Cache incoming media for subsequent quoted commands (especially View-Once quotes)
	if evt.Message != nil {
		unwrapped := commands.UnwrapMessage(evt.Message)
		if unwrapped != nil {
			var dlMsg whatsmeow.DownloadableMessage
			if img := unwrapped.GetImageMessage(); img != nil && len(img.GetDirectPath()) > 0 {
				dlMsg = img
			} else if vid := unwrapped.GetVideoMessage(); vid != nil && len(vid.GetDirectPath()) > 0 {
				dlMsg = vid
			} else if doc := unwrapped.GetDocumentMessage(); doc != nil && len(doc.GetDirectPath()) > 0 {
				dlMsg = doc
			} else if stk := unwrapped.GetStickerMessage(); stk != nil && len(stk.GetDirectPath()) > 0 {
				dlMsg = stk
			} else if aud := unwrapped.GetAudioMessage(); aud != nil && len(aud.GetDirectPath()) > 0 {
				dlMsg = aud
			}
			if dlMsg != nil {
				if evt.Info.ID != "" {
					commands.CacheMedia(evt.Info.ID, dlMsg)
			}
				if evt.UnavailableRequestID != "" {
					commands.CacheMedia(string(evt.UnavailableRequestID), dlMsg)
				}
			}
		}
	}

	// 1. AntiFake check on message sender in groups
	if !evt.Info.IsFromMe && isGroup && h.storage.IsAntiFake(chat.String()) {
		isFake := false
		if sender.Server != "lid" {
			if !strings.HasPrefix(sender.User, "55") {
				isFake = true
			}
		} else if !evt.Info.SenderAlt.IsEmpty() {
			if !strings.HasPrefix(evt.Info.SenderAlt.User, "55") {
				isFake = true
			}
		}

		if isFake {
			go func() {
				ctx := &commands.Context{
					Client:  h.client,
					Event:   evt,
					Sender:  sender,
					Chat:    chat,
					IsGroup: true,
				}
				isAdmin, _ := ctx.IsSenderAdmin()
				if !isAdmin {
					_ = ctx.Reply(fmt.Sprintf("⚠️ *Anti-Fake:* @%s não possui DDI +55 (número estrangeiro/virtual). A remoção automática via bot foi desativada para proteção contra ban; administradores podem remover se necessário.", ctx.GetUserPhone(sender)))
				}
			}()
			return
		}
	}



	rawText := extractMessageText(evt.Message)

	// 2. Anti-link Check in Groups (ignore bot's own messages)
	if !evt.Info.IsFromMe && isGroup && rawText != "" && urlRegex.MatchString(rawText) {
		if h.storage.IsAntiLink(chat.String()) {
			go func() {
				ctx := &commands.Context{
					Client:  h.client,
					Event:   evt,
					Sender:  sender,
					Chat:    chat,
					IsGroup: true,
				}
				isAdmin, _ := ctx.IsSenderAdmin()
				if !isAdmin {
					_ = ctx.ReplyQuoted("🚫 *Atenção:* Links não são permitidos neste grupo!")
				}
			}()
		}
	}

	// Determine effective prefix (locked per group or global default)
	effectivePrefix := h.cfg.Prefix
	if isGroup && h.storage != nil {
		if gp := h.storage.GetGroupPrefix(chat.String()); gp != "" {
			effectivePrefix = gp
		}
	}

	// 3. Auto-Sticker in Groups (when an image is received without a command prefix)
	if !evt.Info.IsFromMe && isGroup && h.storage.IsAutoSticker(chat.String()) {
		trimmed := strings.TrimSpace(rawText)
		directMsg := commands.UnwrapMessage(evt.Message)
		if !strings.HasPrefix(trimmed, effectivePrefix) && directMsg != nil && directMsg.GetImageMessage() != nil {
			go func() {
				ctx := &commands.Context{
					Client:  h.client,
					Event:   evt,
					Sender:  sender,
					Chat:    chat,
					IsGroup: true,
					Prefix:  effectivePrefix,
				}
				mediaBytes, err := h.client.Download(context.Background(), directMsg.GetImageMessage())
				if err == nil {
					webpBytes, err := commands.ConvertToWebP(mediaBytes, false)
					if err == nil {
						_ = ctx.SendSticker(webpBytes, false)
					}
				}
			}()
		}
	}

	// 3. Member Activity Tracking in Groups
	if !evt.Info.IsFromMe && isGroup && chat.String() != "" && sender.User != "" {
		isContentMsg := evt.Message != nil && evt.Message.ReactionMessage == nil && evt.Message.ProtocolMessage == nil
		if isContentMsg {
			targetJID := sender.ToNonAD().String()
			if sender.Server == "lid" && !evt.Info.SenderAlt.IsEmpty() && evt.Info.SenderAlt.Server != "lid" {
				targetJID = evt.Info.SenderAlt.ToNonAD().String()
			}
			go func(gJID, uJID string) {
				_ = h.storage.RecordMemberActivity(gJID, uJID)
			}(chat.String(), targetJID)
		}
	}

	// 3b. Anti-Farm Blitz sticker verification (any sticker sent in group counts for step 1)
	if !evt.Info.IsFromMe && isGroup && evt.Message != nil {
		unwrapped := commands.UnwrapMessage(evt.Message)
		if unwrapped != nil && unwrapped.GetStickerMessage() != nil {
			stkCtx := &commands.Context{
				Client:  h.client,
				Event:   evt,
				Storage: h.storage,
				Config:  h.cfg,
				Sender:  sender,
				Chat:    chat,
				IsGroup: true,
				Prefix:  effectivePrefix,
			}
			commands.HandleBlitzSticker(stkCtx)
		}
	}

	if rawText == "" {
		return
	}

	// 4. Command Dispatcher
	trimmed := strings.TrimSpace(rawText)
	var matchedPrefix string
	prefixes := []string{effectivePrefix, "/", "!", "."}
	for _, p := range prefixes {
		if p != "" && strings.HasPrefix(trimmed, p) {
			matchedPrefix = p
			break
		}
	}

	if matchedPrefix == "" {
		if isGroup {
			tmpCtx := &commands.Context{Client: h.client, Storage: h.storage, Chat: chat, IsGroup: true}
			commands.RecordNormalChatActivity(tmpCtx.EcoKey(sender))
		}
		hasMedia := evt.Message != nil && (evt.Message.ImageMessage != nil || evt.Message.VideoMessage != nil || evt.Message.StickerMessage != nil || evt.Message.AudioMessage != nil || evt.Message.AudioStickerMessage != nil)
		mediaType := ""
		if evt.Message != nil {
			if evt.Message.ImageMessage != nil {
				mediaType = "imagem"
			} else if evt.Message.VideoMessage != nil {
				mediaType = "vídeo"
			} else if evt.Message.StickerMessage != nil || evt.Message.AudioStickerMessage != nil {
				mediaType = "figurinha"
			} else if evt.Message.AudioMessage != nil {
				mediaType = "áudio"
			}
		}

		logger.LogMessage(logger.MessageLogInfo{
			IsCmd:        false,
			TextPreview:  rawText,
			SenderName:   evt.Info.PushName,
			SenderNumber: sender.User,
			ChatID:       chat.String(),
			IsGroup:      isGroup,
			HasMedia:     hasMedia,
			MediaType:    mediaType,
		})
		return
	}

	content := strings.TrimSpace(strings.TrimPrefix(trimmed, matchedPrefix))
	parts := strings.Fields(content)
	if len(parts) == 0 {
		return
	}

	cmdName := strings.ToLower(parts[0])
	args := parts[1:]
	body := strings.TrimSpace(strings.TrimPrefix(content, parts[0]))

	cmd := h.registry.Get(cmdName)
	if cmd == nil {
		return
	}

	callPrefix := matchedPrefix
	if callPrefix == "" {
		callPrefix = effectivePrefix
	}

	ctx := &commands.Context{
		Client:       h.client,
		Event:        evt,
		Storage:      h.storage,
		Config:       h.cfg,
		Registry:     h.registry,
		Command:      cmdName,
		Args:         args,
		Body:         body,
		Sender:       sender,
		Chat:         chat,
		IsGroup:      isGroup,
		StartTime:    time.Now(),
		BotStartTime: botStartTime,
		Prefix:       callPrefix,
	}

	// Check if sender is owner (messages from own phone are always owner)
	isOwner := evt.Info.IsFromMe
	if !isOwner {
		senderPhone := ctx.GetUserPhone(sender)
		candidates := []string{
			sender.ToNonAD().User,
			sender.ToNonAD().String(),
			evt.Info.SenderAlt.ToNonAD().User,
			evt.Info.SenderAlt.ToNonAD().String(),
			senderPhone,
		}
		for _, cand := range candidates {
			if cand == "" {
				continue
			}
			if h.cfg.OwnerSet[cand] {
				isOwner = true
				break
			}
			for _, owner := range h.cfg.OwnerNumbers {
				if owner == "" {
					continue
				}
				if strings.Contains(cand, owner) || strings.Contains(owner, cand) {
					isOwner = true
					break
				}
				cleanOwner := strings.TrimPrefix(owner, "+")
				cleanCand := strings.TrimPrefix(cand, "+")
				if len(cleanOwner) >= 8 && len(cleanCand) >= 8 {
					if cleanOwner[len(cleanOwner)-8:] == cleanCand[len(cleanCand)-8:] {
						isOwner = true
						break
					}
				}
			}
			if isOwner {
				break
			}
		}
	}
	ctx.IsOwner = isOwner

	// Execute command in dedicated goroutine with panic protection
	go func() {
		defer func() {
			if r := recover(); r != nil {
				log.Printf("[ERROR] Panic handling command %s: %v", cmdName, r)
				_ = ctx.ReplyQuoted(fmt.Sprintf("🚨 Ocorreu um erro interno ao executar `%s`.", cmdName))
			}
		}()

		// Permission validation
		if cmd.RequireGroup && !isGroup {
			_ = ctx.ReplyQuoted("⚠️ Este comando só pode ser utilizado em grupos.")
			return
		}

		if cmd.RequireOwner && !isOwner {
			_ = ctx.ReplyQuoted("⛔ Comando exclusivo para o proprietário do bot.")
			return
		}

		if cmd.RequireAdmin && isGroup {
			isAdmin, err := ctx.IsSenderAdmin()
			if err != nil || (!isAdmin && !isOwner) {
				_ = ctx.ReplyQuoted("⛔ Apenas administradores do grupo podem usar este comando.")
				return
		}
		}

		if cmd.RequireBotAdmin && isGroup {
			isBotAdmin, err := ctx.IsBotAdmin()
			if err != nil || !isBotAdmin {
				_ = ctx.ReplyQuoted("⚠️ O bot precisa ser promovido a *Administrador* do grupo para realizar esta ação.")
				return
			}
		}

		// Per-group disabled command/module check (ignore silently to avoid group spam)
		if isGroup && h.storage != nil {
			if disabled, _ := commands.IsCommandDisabledInGroup(h.storage, chat.String(), cmd); disabled {
				return
			}
		}

		// Anti-Flood & Spam Gatekeeper (max 3 cmds/12s, 2.4s min delay, 120s cooldown)
		if !isOwner {
			userKey := sender.ToNonAD().String()
			now := time.Now()

			h.floodMutex.Lock()
			if h.floodMap == nil {
				h.floodMap = make(map[string]*userFloodState)
			}
			state, exists := h.floodMap[userKey]
			if !exists {
				state = &userFloodState{
					windowStart: now,
				}
				h.floodMap[userKey] = state
			}

			// If user is currently muted for spamming
			if now.Before(state.mutedUntil) {
				h.floodMutex.Unlock()
				return // Silently drop command
			}

			// Reset window if older than 12 seconds
			if now.Sub(state.windowStart) > 12*time.Second {
				state.windowStart = now
				state.burstCount = 0
				state.warningSent = false
			}

			// Enforce minimum 2.4s delay between consecutive commands
			if state.burstCount > 0 && now.Sub(state.lastCmdTime) < 2400*time.Millisecond {
				h.floodMutex.Unlock()
				return
			}

			state.burstCount++
			state.lastCmdTime = now

			if state.burstCount > 3 {
				state.mutedUntil = now.Add(120 * time.Second)
				shouldWarn := !state.warningSent
				state.warningSent = true
				h.floodMutex.Unlock()

				if shouldWarn {
					_ = ctx.ReplyQuoted(fmt.Sprintf("🛑 @%s *Calma aí!* Você está enviando comandos rápido demais. Aguarde 2 minutos para não colocar o bot em risco de banimento.", ctx.GetUserPhone(sender)))
				}
				return
			}
			h.floodMutex.Unlock()
		}

		h.storage.IncrementCommandCount(cmd.Name)
		ecoKey := ctx.EcoKey(sender)
		userEco, _ := h.storage.GetUserEconomy(ecoKey)
		var newXP, newLevel int
		var leveledUp bool
		if isGroup {
			newXP, newLevel, leveledUp, _ = h.storage.AddXP(ecoKey, 10)
		} else if userEco != nil {
			newXP = userEco.XP
			newLevel = userEco.Level
		}

		startTime := time.Now()
		err := cmd.Handler(ctx)
		duration := time.Since(startTime)

		levelVal := newLevel
		xpVal := newXP
		if userEco != nil && !leveledUp {
			levelVal = userEco.Level
		}

		isAdmin, _ := ctx.IsSenderAdmin()

		logger.LogMessage(logger.MessageLogInfo{
			IsCmd:        true,
			Command:      cmdName,
			TextPreview:  rawText,
			SenderName:   evt.Info.PushName,
			SenderNumber: sender.User,
			ChatID:       chat.String(),
			IsGroup:      isGroup,
			IsAdmin:      isAdmin,
			IsOwner:      isOwner,
			Level:        levelVal,
			XP:           xpVal,
			ProcDuration: duration,
		})

		if err != nil {
			logger.Warn("Command %s failed: %v", cmdName, err)
		}
	}()
}

func (h *Handler) resolveParticipantPhone(info *types.GroupInfo, jid types.JID) string {
	if jid.IsEmpty() {
		return ""
	}
	if info != nil {
		targetNonAD := jid.ToNonAD()
		for _, p := range info.Participants {
			isMatch := p.JID.ToNonAD() == targetNonAD ||
				(p.LID.User != "" && p.LID.ToNonAD() == targetNonAD) ||
				(p.PhoneNumber.User != "" && p.PhoneNumber.ToNonAD() == targetNonAD) ||
				p.JID.User == jid.User ||
				p.LID.User == jid.User ||
				p.PhoneNumber.User == jid.User

			if isMatch {
				if p.PhoneNumber.User != "" {
					return p.PhoneNumber.User
				}
				if p.JID.Server != "lid" && p.JID.User != "" {
					return p.JID.User
				}
			}
		}
	}
	if (jid.Server == "lid" || len(jid.User) >= 14) && h.storage != nil {
		if pn, err := h.storage.GetPNFromLID(jid.User); err == nil && pn != "" {
			return pn
		}
	}
	return jid.User
}
