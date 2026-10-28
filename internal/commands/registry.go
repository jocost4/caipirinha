package commands

import (
	"context"
	"fmt"
	"strings"
	"time"

	"caipirinha/internal/config"
	"caipirinha/internal/storage"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/proto/waCommon"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	"google.golang.org/protobuf/proto"
)

type CommandHandler func(ctx *Context) error

type Command struct {
	Name            string
	Aliases         []string
	Description     string
	Category        string
	RequireGroup    bool
	RequireAdmin    bool
	RequireBotAdmin bool
	RequireOwner    bool
	Handler         CommandHandler
}

type Context struct {
	Client    *whatsmeow.Client
	Event     *events.Message
	Storage   *storage.DB
	Config    *config.Config
	Registry  *Registry
	Command   string
	Args      []string
	Body      string
	Sender    types.JID
	Chat      types.JID
	IsGroup   bool
	IsOwner   bool
	StartTime time.Time
}

// Reply sends a plain text message to the chat
func (c *Context) Reply(text string) error {
	msg := &waE2E.Message{
		Conversation: proto.String(text),
	}
	_, err := c.Client.SendMessage(context.Background(), c.Chat, msg)
	return err
}

// ReplyQuoted sends a text message quoting the original message
func (c *Context) ReplyQuoted(text string) error {
	participant := c.Sender.ToNonAD().String()
	contextInfo := &waE2E.ContextInfo{
		StanzaID:      proto.String(c.Event.Info.ID),
		Participant:   proto.String(participant),
		QuotedMessage: c.Event.Message,
	}

	msg := &waE2E.Message{
		ExtendedTextMessage: &waE2E.ExtendedTextMessage{
			Text:        proto.String(text),
			ContextInfo: contextInfo,
		},
	}
	_, err := c.Client.SendMessage(context.Background(), c.Chat, msg)
	return err
}

// React adds an emoji reaction to the triggering message
func (c *Context) React(emoji string) error {
	key := &waCommon.MessageKey{
		RemoteJID: proto.String(c.Chat.String()),
		FromMe:    proto.Bool(c.Event.Info.IsFromMe),
		ID:        proto.String(c.Event.Info.ID),
	}
	if c.IsGroup {
		p := c.Sender.ToNonAD().String()
		key.Participant = proto.String(p)
	}

	reactMsg := &waE2E.ReactionMessage{
		Key:               key,
		Text:              proto.String(emoji),
		SenderTimestampMS: proto.Int64(time.Now().UnixMilli()),
	}

	_, err := c.Client.SendMessage(context.Background(), c.Chat, &waE2E.Message{
		ReactionMessage: reactMsg,
	})
	return err
}

// SendSticker uploads and sends a WebP sticker
func (c *Context) SendSticker(data []byte) error {
	resp, err := c.Client.Upload(context.Background(), data, whatsmeow.MediaImage)
	if err != nil {
		return fmt.Errorf("failed to upload sticker: %w", err)
	}

	msg := &waE2E.Message{
		StickerMessage: &waE2E.StickerMessage{
			URL:           proto.String(resp.URL),
			DirectPath:    proto.String(resp.DirectPath),
			MediaKey:      resp.MediaKey,
			Mimetype:      proto.String("image/webp"),
			FileEncSHA256: resp.FileEncSHA256,
			FileSHA256:    resp.FileSHA256,
			FileLength:    proto.Uint64(resp.FileLength),
		},
	}
	_, err = c.Client.SendMessage(context.Background(), c.Chat, msg)
	return err
}

// SendImage uploads and sends an image with optional caption
func (c *Context) SendImage(data []byte, mimeType string, caption string) error {
	resp, err := c.Client.Upload(context.Background(), data, whatsmeow.MediaImage)
	if err != nil {
		return fmt.Errorf("failed to upload image: %w", err)
	}

	msg := &waE2E.Message{
		ImageMessage: &waE2E.ImageMessage{
			URL:           proto.String(resp.URL),
			DirectPath:    proto.String(resp.DirectPath),
			MediaKey:      resp.MediaKey,
			Mimetype:      proto.String(mimeType),
			FileEncSHA256: resp.FileEncSHA256,
			FileSHA256:    resp.FileSHA256,
			FileLength:    proto.Uint64(resp.FileLength),
			Caption:       proto.String(caption),
		},
	}
	_, err = c.Client.SendMessage(context.Background(), c.Chat, msg)
	return err
}

// GetQuotedMessage returns the quoted message if any
func (c *Context) GetQuotedMessage() *waE2E.Message {
	if c.Event.Message == nil {
		return nil
	}

	extMsg := c.Event.Message.GetExtendedTextMessage()
	if extMsg != nil && extMsg.GetContextInfo() != nil {
		return extMsg.GetContextInfo().GetQuotedMessage()
	}

	imgMsg := c.Event.Message.GetImageMessage()
	if imgMsg != nil && imgMsg.GetContextInfo() != nil {
		return imgMsg.GetContextInfo().GetQuotedMessage()
	}

	vidMsg := c.Event.Message.GetVideoMessage()
	if vidMsg != nil && vidMsg.GetContextInfo() != nil {
		return vidMsg.GetContextInfo().GetQuotedMessage()
	}

	return nil
}

// GetGroupInfo retrieves group details
func (c *Context) GetGroupInfo() (*types.GroupInfo, error) {
	if !c.IsGroup {
		return nil, fmt.Errorf("not in a group")
	}
	return c.Client.GetGroupInfo(context.Background(), c.Chat)
}

// IsSenderAdmin verifies if the sender is an admin of the group
func (c *Context) IsSenderAdmin() (bool, error) {
	if !c.IsGroup {
		return false, nil
	}
	info, err := c.GetGroupInfo()
	if err != nil {
		return false, err
	}

	senderNonAD := c.Sender.ToNonAD().String()
	for _, p := range info.Participants {
		pJID := p.JID.ToNonAD().String()
		pPhone := p.PhoneNumber.ToNonAD().String()
		pLID := p.LID.ToNonAD().String()
		if pJID == senderNonAD || (pPhone != "" && pPhone == senderNonAD) || (pLID != "" && pLID == senderNonAD) {
			return p.IsAdmin || p.IsSuperAdmin, nil
		}
	}
	return false, nil
}

// IsBotAdmin verifies if the bot itself is an admin in the group
func (c *Context) IsBotAdmin() (bool, error) {
	if !c.IsGroup || c.Client.Store.ID == nil {
		return false, nil
	}
	info, err := c.GetGroupInfo()
	if err != nil {
		return false, err
	}

	botJID := c.Client.Store.ID.ToNonAD().String()
	botLID := ""
	if c.Client.Store.LID.User != "" {
		botLID = c.Client.Store.LID.ToNonAD().String()
	}

	for _, p := range info.Participants {
		pJID := p.JID.ToNonAD().String()
		pPhone := p.PhoneNumber.ToNonAD().String()
		pLID := p.LID.ToNonAD().String()
		if pJID == botJID || (pPhone != "" && pPhone == botJID) || (botLID != "" && (pJID == botLID || pLID == botLID)) {
			return p.IsAdmin || p.IsSuperAdmin, nil
		}
	}
	return false, nil
}

// Registry manages command lookup
type Registry struct {
	commands map[string]*Command
	aliases  map[string]*Command
	list     []*Command
}

func NewRegistry() *Registry {
	return &Registry{
		commands: make(map[string]*Command),
		aliases:  make(map[string]*Command),
		list:     make([]*Command, 0),
	}
}

func (r *Registry) Register(cmd *Command) {
	name := strings.ToLower(cmd.Name)
	r.commands[name] = cmd
	r.list = append(r.list, cmd)
	for _, alias := range cmd.Aliases {
		r.aliases[strings.ToLower(alias)] = cmd
	}
}

func (r *Registry) Get(name string) *Command {
	name = strings.ToLower(name)
	if cmd, ok := r.commands[name]; ok {
		return cmd
	}
	if cmd, ok := r.aliases[name]; ok {
		return cmd
	}
	return nil
}

func (r *Registry) All() []*Command {
	return r.list
}
