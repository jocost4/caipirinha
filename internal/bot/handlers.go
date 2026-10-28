package bot

import (
	"fmt"
	"log"
	"regexp"
	"strings"
	"time"

	"caipirinha/internal/commands"
	"caipirinha/internal/config"
	"caipirinha/internal/storage"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types/events"
)

var urlRegex = regexp.MustCompile(`(?i)(https?:\/\/|chat\.whatsapp\.com\/|wa\.me\/)`)

type Handler struct {
	client   *whatsmeow.Client
	registry *commands.Registry
	storage  *storage.DB
	cfg      *config.Config
}

func NewHandler(client *whatsmeow.Client, reg *commands.Registry, db *storage.DB, cfg *config.Config) *Handler {
	return &Handler{
		client:   client,
		registry: reg,
		storage:  db,
		cfg:      cfg,
	}
}

func (h *Handler) Register() {
	h.client.AddEventHandler(h.handleEvent)
}

func (h *Handler) handleEvent(evt interface{}) {
	switch v := evt.(type) {
	case *events.Message:
		h.handleMessage(v)
	}
}

func extractMessageText(msg *waE2E.Message) string {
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
	// Ignore status broadcast
	if evt.Info.Chat.String() == "status@broadcast" {
		return
	}

	rawText := extractMessageText(evt.Message)
	if rawText == "" {
		return
	}

	isGroup := evt.Info.IsGroup
	sender := evt.Info.Sender
	chat := evt.Info.Chat
	if evt.Info.IsFromMe && sender.IsEmpty() && h.client.Store.ID != nil {
		sender = *h.client.Store.ID
	}

	// 1. Anti-link Check in Groups (ignore bot's own messages)
	if !evt.Info.IsFromMe && isGroup && urlRegex.MatchString(rawText) {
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

	// 2. Command Dispatcher
	trimmed := strings.TrimSpace(rawText)
	if !strings.HasPrefix(trimmed, h.cfg.Prefix) {
		return
	}

	content := strings.TrimPrefix(trimmed, h.cfg.Prefix)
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

	// Check if sender is owner (messages from own phone are always owner)
	isOwner := evt.Info.IsFromMe
	if !isOwner {
		senderNonAD := sender.ToNonAD().String()
		for _, owner := range h.cfg.OwnerNumbers {
			if owner != "" && strings.Contains(senderNonAD, owner) {
				isOwner = true
				break
			}
		}
	}

	ctx := &commands.Context{
		Client:    h.client,
		Event:     evt,
		Storage:   h.storage,
		Config:    h.cfg,
		Registry:  h.registry,
		Command:   cmdName,
		Args:      args,
		Body:      body,
		Sender:    sender,
		Chat:      chat,
		IsGroup:   isGroup,
		IsOwner:   isOwner,
		StartTime: time.Now(),
	}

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

		h.storage.IncrementCommandCount(cmd.Name)
		err := cmd.Handler(ctx)
		if err != nil {
			log.Printf("[WARN] Command %s failed: %v", cmdName, err)
		}
	}()
}
