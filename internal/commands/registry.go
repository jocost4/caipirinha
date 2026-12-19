package commands

import (
	"bytes"
	"context"
	"math/rand"
	"fmt"
	"regexp"
	"strings"
	"sync"
	"time"

	"caipirinha/internal/config"
	"caipirinha/internal/storage"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/proto/waCommon"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	"encoding/json"
	"os"
	"path/filepath"
	"math"
	"os/exec"
	"strconv"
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
	Prefix    string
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
	BotStartTime time.Time

	// Mock testing hooks
	MockReplies  []string
	MockReacts   []string
	MockStickers [][]byte
	MockImages   [][]byte
	MockVideos   [][]byte
	MockAudios   [][]byte
}


func (c *Context) GetPrefix() string {
	if c.Prefix != "" {
		return c.Prefix
	}
	if c.Config != nil && c.Config.Prefix != "" {
		return c.Config.Prefix
	}
	return "/"
}

var (
	reMention = regexp.MustCompile(`@(\d{7,16})`)
)

// extractMentionedJIDs extracts JIDs from @digits pattern, properly resolving LIDs and phone numbers
func (c *Context) extractMentionedJIDs(text string) []string {
	var mentionedJIDs []string
	matches := reMention.FindAllStringSubmatch(text, -1)
	seenMentions := make(map[string]bool)

	addJID := func(jidStr string) {
		if jidStr != "" && !seenMentions[jidStr] {
			mentionedJIDs = append(mentionedJIDs, jidStr)
			seenMentions[jidStr] = true
		}
	}

	var groupInfo *types.GroupInfo
	if c.IsGroup {
		groupInfo, _ = c.GetGroupInfo()
	}

	for _, m := range matches {
		if len(m) > 1 {
			target := m[1]

			// Check if target matches context Sender (LID or phone)
			if c.Sender.User == target {
				addJID(c.Sender.ToNonAD().String())
				if c.Event != nil && !c.Event.Info.SenderAlt.IsEmpty() {
					addJID(c.Event.Info.SenderAlt.ToNonAD().String())
				}
				continue
			}

			// Check if target matches SenderAlt
			if c.Event != nil && !c.Event.Info.SenderAlt.IsEmpty() && c.Event.Info.SenderAlt.User == target {
				addJID(c.Event.Info.SenderAlt.ToNonAD().String())
				addJID(c.Sender.ToNonAD().String())
				continue
			}

			// Check against group participants (mapping phone <-> LID bidirectional)
			matchedGroup := false
			if groupInfo != nil {
				for _, p := range groupInfo.Participants {
					if p.PhoneNumber.User == target || p.JID.User == target || (p.LID.User != "" && p.LID.User == target) {
						addJID(p.JID.ToNonAD().String())
						if p.LID.User != "" {
							addJID(p.LID.ToNonAD().String())
						}
						if p.PhoneNumber.User != "" {
							addJID(p.PhoneNumber.ToNonAD().String())
						}
						matchedGroup = true
						break
					}
				}
			}
			if matchedGroup {
				continue
			}

			// Check if original message mentioned this JID
			matchedOriginal := false
			if c.Event != nil && c.Event.Message != nil {
				for _, rawJID := range c.Event.Message.GetExtendedTextMessage().GetContextInfo().GetMentionedJID() {
					if parsed, err := types.ParseJID(rawJID); err == nil && parsed.User == target {
						addJID(parsed.ToNonAD().String())
						matchedOriginal = true
						break
					}
				}
			}

			if !matchedOriginal {
				addJID(fmt.Sprintf("%s@%s", target, types.DefaultUserServer))
			}
		}
	}
	return mentionedJIDs
}

// GetUserPhone returns a clean, human-readable phone number (e.g. 5565...) for a JID,
// resolving internal WhatsApp LIDs to the participant's actual phone number in groups.
// GetUserName returns a user display name (PushName, FullName, FirstName) if available,
// falling back to their full phone number (e.g. 5511999999999).
func (c *Context) GetUserName(jid types.JID) string {
	if jid.IsEmpty() {
		return ""
	}
	targetNonAD := jid.ToNonAD()
	if c.Event != nil && c.Sender.ToNonAD() == targetNonAD && c.Event.Info.PushName != "" {
		return c.Event.Info.PushName
	}
	phone := c.GetUserPhone(jid)
	if c.Client != nil && c.Client.Store != nil && c.Client.Store.Contacts != nil {
		contact, err := c.Client.Store.Contacts.GetContact(context.Background(), targetNonAD)
		if err == nil && contact.Found {
			if contact.PushName != "" {
				return contact.PushName
			}
			if contact.FullName != "" {
				return contact.FullName
			}
			if contact.FirstName != "" {
				return contact.FirstName
			}
			if contact.BusinessName != "" {
				return contact.BusinessName
			}
		}
		if jid.Server == "lid" && phone != "" {
			phoneJID := types.NewJID(phone, types.DefaultUserServer)
			contact, err := c.Client.Store.Contacts.GetContact(context.Background(), phoneJID)
		if err == nil && contact.Found {
				if contact.PushName != "" {
					return contact.PushName
				}
				if contact.FullName != "" {
					return contact.FullName
				}
				if contact.FirstName != "" {
					return contact.FirstName
				}
				if contact.BusinessName != "" {
					return contact.BusinessName
				}
			}
		}
	}
	if phone != "" {
		return phone
	}
	if jid.User != "" {
		return jid.User
	}
	return "Desconhecido"
}

func (c *Context) GetUserPhone(jid types.JID) string {
	if jid.IsEmpty() {
		return ""
	}
	if !c.IsGroup {
		if jid.Server != "lid" {
			return jid.User
		}
		if c.Event != nil && !c.Event.Info.SenderAlt.IsEmpty() && c.Event.Info.SenderAlt.Server != "lid" {
			return c.Event.Info.SenderAlt.User
		}
		if c.Storage != nil {
			if pn, err := c.Storage.GetPNFromLID(jid.User); err == nil && pn != "" {
				return pn
			}
		}
		return jid.User
	}

	info, err := c.GetGroupInfo()
	if err == nil && info != nil {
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

	if jid.Server == "lid" && c.Event != nil {
		if c.Sender.User == jid.User && !c.Event.Info.SenderAlt.IsEmpty() && c.Event.Info.SenderAlt.Server != "lid" {
			return c.Event.Info.SenderAlt.User
		}
	}

	if (jid.Server == "lid" || len(jid.User) >= 14) && c.Storage != nil {
		if pn, err := c.Storage.GetPNFromLID(jid.User); err == nil && pn != "" {
			return pn
		}
	}

	return jid.User
}

// EcoKey returns a per-group scoped economy/RPG key ("groupJID|userJID") when in a group,
// isolating profiles, balances, XP, aura, shop items, and marriages per group.
// Outside groups (DM / unit tests), it returns the normalized userJID.
func (c *Context) EcoKey(jid types.JID) string {
	userKey := jid.ToNonAD().String()
	if c != nil && jid.Server == "lid" {
		if pn := c.GetUserPhone(jid); pn != "" && pn != jid.User {
			userKey = pn + "@" + types.DefaultUserServer
		}
	}
	if c != nil && c.IsGroup && !c.Chat.IsEmpty() {
		return c.Chat.ToNonAD().String() + "|" + userKey
	}
	return userKey
}

// ExtractUserJID strips any "groupJID|" prefix from a scoped EcoKey
func ExtractUserJID(ecoKey string) string {
	if idx := strings.Index(ecoKey, "|"); idx != -1 {
		return ecoKey[idx+1:]
	}
	return ecoKey
}

// ResolveParticipant resolves any LID or JID to the proper Phone JID (@s.whatsapp.net) and checks admin status
func (c *Context) ResolveParticipant(jid types.JID) (phoneJID types.JID, isAdmin bool, isSuperAdmin bool) {
	if jid.IsEmpty() {
		return jid, false, false
	}
	targetNonAD := jid.ToNonAD()

	info, err := c.GetGroupInfo()
	if err == nil && info != nil {
		for _, p := range info.Participants {
			isMatch := p.JID.ToNonAD() == targetNonAD ||
				(p.LID.User != "" && p.LID.ToNonAD() == targetNonAD) ||
				(p.PhoneNumber.User != "" && p.PhoneNumber.ToNonAD() == targetNonAD) ||
				p.JID.User == jid.User ||
				p.LID.User == jid.User ||
				p.PhoneNumber.User == jid.User

			if isMatch {
				isAdmin = p.IsAdmin || p.IsSuperAdmin
				isSuperAdmin = p.IsSuperAdmin

				if !p.PhoneNumber.IsEmpty() {
					return p.PhoneNumber.ToNonAD(), isAdmin, isSuperAdmin
				}
				if !p.JID.IsEmpty() && p.JID.Server == types.DefaultUserServer {
					return p.JID.ToNonAD(), isAdmin, isSuperAdmin
				}
				if p.JID.User != "" {
					return types.NewJID(p.JID.User, types.DefaultUserServer), isAdmin, isSuperAdmin
				}
			}
		}
	}

	if jid.Server == "lid" && c.Event != nil && !c.Event.Info.SenderAlt.IsEmpty() && c.Event.Info.SenderAlt.Server != "lid" {
		return c.Event.Info.SenderAlt.ToNonAD(), false, false
	}
	if jid.Server == types.DefaultUserServer {
		return jid.ToNonAD(), false, false
	}
	return types.NewJID(jid.User, types.DefaultUserServer), false, false
}

// FormatCaption returns an empty string or basic title without any metadata/credits footer
func (c *Context) FormatCaption(title ...string) string {
	return ""
}

// SimulateHumanTyping sends the official composing presence and sleeps for a realistic human typing interval
func (c *Context) SimulateHumanTyping(text string) {
	if c.Client == nil || c.Chat.IsEmpty() {
		return
	}
	// 1. Send composing presence to the chat
	_ = c.Client.SendChatPresence(context.Background(), c.Chat, types.ChatPresenceComposing, types.ChatPresenceMediaText)

	// 2. Realistic human delay:
	// Base reaction/read time ~600ms + ~12ms per char + jitter 0-250ms
	// Clamped between 750ms and 2200ms
	charDelay := len(text) * 12
	delayMs := 600 + charDelay + rand.Intn(250)
	if delayMs < 750 {
		delayMs = 750
	} else if delayMs > 2200 {
		delayMs = 2200
	}

	time.Sleep(time.Duration(delayMs) * time.Millisecond)

	// 3. Pause presence
	_ = c.Client.SendChatPresence(context.Background(), c.Chat, types.ChatPresencePaused, types.ChatPresenceMediaText)
}

// Reply sends a plain text message to the chat
func (c *Context) Reply(text string) error {
	if c.Client == nil {
		c.MockReplies = append(c.MockReplies, text)
		return nil
	}

	c.SimulateHumanTyping(text)

	mentionedJIDs := c.extractMentionedJIDs(text)

	var msg *waE2E.Message
	if len(mentionedJIDs) > 0 {
		msg = &waE2E.Message{
			ExtendedTextMessage: &waE2E.ExtendedTextMessage{
				Text: proto.String(text),
				ContextInfo: &waE2E.ContextInfo{
					MentionedJID: mentionedJIDs,
				},
			},
		}
	} else {
		msg = &waE2E.Message{
			Conversation: proto.String(text),
		}
	}

	_, err := c.Client.SendMessage(context.Background(), c.Chat, msg)
	return err
}

// buildQuotedContextInfo creates a ContextInfo quoting the message that triggered this context
func (c *Context) buildQuotedContextInfo(textOrCaption string) *waE2E.ContextInfo {
	participant := c.Sender.ToNonAD().String()
	var stanzaID string
	var quotedMsg *waE2E.Message
	if c.Event != nil {
		stanzaID = c.Event.Info.ID
		quotedMsg = c.Event.Message
	}

	var mentionedJIDs []string
	if textOrCaption != "" {
		mentionedJIDs = c.extractMentionedJIDs(textOrCaption)
	}

	return &waE2E.ContextInfo{
		StanzaID:      proto.String(stanzaID),
		Participant:   proto.String(participant),
		QuotedMessage: quotedMsg,
		MentionedJID:  mentionedJIDs,
	}
}

// ReplyQuoted sends a text message quoting the original message
func (c *Context) ReplyQuoted(text string) error {
	if c.Client == nil {
		c.MockReplies = append(c.MockReplies, text)
		return nil
	}

	c.SimulateHumanTyping(text)

	contextInfo := c.buildQuotedContextInfo(text)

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
	if c.Client == nil {
		c.MockReacts = append(c.MockReacts, emoji)
		return nil
	}
	if c.Config == nil || c.Config.DisableReactions {
		return nil
	}
	if c.Event == nil {
		return nil
	}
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
func (c *Context) SendSticker(data []byte, isAnimated ...bool) error {
	if c.Client == nil {
		c.MockStickers = append(c.MockStickers, data)
		return nil
	}

	if !HasExif(data) {
		botName := "Caipirinha Bot"
		if c.Config != nil && c.Config.BotName != "" {
			botName = c.Config.BotName
		}
		if withExif, err := AddExifToWebP(data, StickerMetadata{
			Pack:   "Caipirinha",
			Author: botName,
			ID:     fmt.Sprintf("caipirinha-%d", time.Now().Unix()),
		}); err == nil {
			data = withExif
		}
	}

	resp, err := c.Client.Upload(context.Background(), data, whatsmeow.MediaImage)
	if err != nil {
		return fmt.Errorf("failed to upload sticker: %w", err)
	}

	animated := false
	if len(isAnimated) > 0 {
		animated = isAnimated[0]
	} else if bytes.Contains(data, []byte("ANIM")) {
		animated = true
	}

	now := time.Now().Unix()
	msg := &waE2E.Message{
		StickerMessage: &waE2E.StickerMessage{
			URL:               proto.String(resp.URL),
			DirectPath:        proto.String(resp.DirectPath),
			MediaKey:          resp.MediaKey,
			Mimetype:          proto.String("image/webp"),
			FileEncSHA256:     resp.FileEncSHA256,
			FileSHA256:        resp.FileSHA256,
			FileLength:        proto.Uint64(resp.FileLength),
			MediaKeyTimestamp: proto.Int64(now),
			IsAnimated:        proto.Bool(animated),
		},
	}
	sendResp, err := c.Client.SendMessage(context.Background(), c.Chat, msg)
	if err == nil && sendResp.ID != "" {
		CacheMedia(sendResp.ID, msg.StickerMessage)
	}
	return err
}



// extractAudioFromMedia extracts audio from video/audio bytes and converts to WhatsApp Opus (OGG)
// downloadAudioFromAudioMessage downloads an AudioMessage directly using its encryption details
func (c *Context) downloadAudioFromAudioMessage(aud *waE2E.AudioMessage) ([]byte, error) {
	if c.Client == nil || aud == nil || len(aud.GetDirectPath()) == 0 {
		return nil, fmt.Errorf("invalid audio message or client")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	encSHA256 := aud.GetFileEncSHA256()
	mediaKey := aud.GetMediaKey()
	fileSHA256 := aud.GetFileSHA256()

	return c.Client.DownloadMediaWithPath(
		ctx,
		aud.GetDirectPath(),
		encSHA256,
		fileSHA256,
		mediaKey,
		whatsmeow.MediaAudio,
		"",
		false,
	)
}

func extractAudioFromMedia(mediaBytes []byte, maxSeconds ...int) ([]byte, uint32, error) {
	if len(mediaBytes) == 0 {
		return nil, 0, fmt.Errorf("empty media bytes")
	}

	ctxAudio, cancelAudio := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancelAudio()

	randSuffix := time.Now().UnixNano()
	tmpIn := filepath.Join(os.TempDir(), fmt.Sprintf("caipi_aud_in_%d.tmp", randSuffix))
	tmpAudio := filepath.Join(os.TempDir(), fmt.Sprintf("caipi_aud_%d.ogg", randSuffix))
	defer os.Remove(tmpIn)
	defer os.Remove(tmpAudio)
	if err := os.WriteFile(tmpIn, mediaBytes, 0644); err != nil {
		return nil, 0, fmt.Errorf("failed to write temp audio input: %w", err)
	}

	maxSec := 10
	if len(maxSeconds) > 0 && maxSeconds[0] > 0 {
		maxSec = maxSeconds[0]
	}
	trimDur := fmt.Sprintf("%d", maxSec)

	cmd := exec.CommandContext(ctxAudio, "ffmpeg", "-y", "-i", tmpIn,
		"-t", trimDur, "-vn", "-map_metadata", "-1",
		"-af", "aresample=48000:first_pts=0",
		"-c:a", "libopus", "-b:a", "48k", "-vbr", "on", "-compression_level", "10",
		"-ac", "1", "-f", "ogg", tmpAudio)
	if out, err := cmd.CombinedOutput(); err != nil {
		return nil, 0, fmt.Errorf("ffmpeg audio extraction failed: %w (%d bytes)", err, len(out))
	}
	audioBytes, err := os.ReadFile(tmpAudio)
	if err != nil || len(audioBytes) == 0 {
		return nil, 0, fmt.Errorf("ffmpeg audio read failed: %w", err)
	}

	ctxProbe, cancelProbe := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancelProbe()
	cmdProbe := exec.CommandContext(ctxProbe, "ffprobe", "-v", "error", "-select_streams", "a:0",
		"-show_entries", "stream=duration", "-show_entries", "format=duration", "-of", "json", tmpAudio)
	probeOut, _ := cmdProbe.Output()

	var seconds uint32
	if len(probeOut) > 0 {
		var probeData struct {
			Streams []struct {
				Duration string `json:"duration"`
			} `json:"streams"`
			Format struct {
				Duration string `json:"duration"`
			} `json:"format"`
		}
		if err := json.Unmarshal(probeOut, &probeData); err == nil {
			var dStr string
			if len(probeData.Streams) > 0 && probeData.Streams[0].Duration != "" {
				dStr = probeData.Streams[0].Duration
			} else if probeData.Format.Duration != "" {
				dStr = probeData.Format.Duration
			}
			if dStr != "" {
				var secFloat float64
				if _, err := fmt.Sscanf(dStr, "%f", &secFloat); err == nil && secFloat > 0 {
					seconds = uint32(secFloat + 0.5)
				}
			}
		}
	}
	if seconds == 0 {
		seconds = 3
	}
	if seconds > uint32(maxSec) {
		seconds = uint32(maxSec)
	}

	return audioBytes, seconds, nil
}

// SendAudioSticker uploads and sends a WebP sticker with embedded audio (Sound Sticker)
func (c *Context) SendAudioSticker(stickerData []byte, audioData []byte, seconds uint32, isAnimated ...bool) error {
	if c.Client == nil {
		c.MockStickers = append(c.MockStickers, stickerData)
		return nil
	}

	if !HasExif(stickerData) {
		botName := "Caipirinha Bot"
		if c.Config != nil && c.Config.BotName != "" {
			botName = c.Config.BotName
		}
		if withExif, err := AddExifToWebP(stickerData, StickerMetadata{
			Pack:   "Caipirinha",
			Author: botName,
			ID:     fmt.Sprintf("caipirinha-%d", time.Now().Unix()),
		}); err == nil {
			stickerData = withExif
		}
	}

	respSticker, err := c.Client.Upload(context.Background(), stickerData, whatsmeow.MediaImage)
	if err != nil {
		return fmt.Errorf("failed to upload sticker: %w", err)
	}

	animated := false
	if len(isAnimated) > 0 {
		animated = isAnimated[0]
	} else if bytes.Contains(stickerData, []byte("ANIM")) {
		animated = true
	}

	now := time.Now().Unix()
	nowMs := time.Now().UnixMilli()
	stickerMsg := &waE2E.StickerMessage{
		URL:               proto.String(respSticker.URL),
		DirectPath:        proto.String(respSticker.DirectPath),
		MediaKey:          respSticker.MediaKey,
		Mimetype:          proto.String("image/webp"),
		Height:            proto.Uint32(512),
		Width:             proto.Uint32(512),
		FileEncSHA256:     respSticker.FileEncSHA256,
		FileSHA256:        respSticker.FileSHA256,
		FileLength:        proto.Uint64(respSticker.FileLength),
		MediaKeyTimestamp: proto.Int64(now),
		IsAnimated:        proto.Bool(animated),
		StickerSentTS:     proto.Int64(nowMs),
		IsAvatar:          proto.Bool(false),
		IsAiSticker:       proto.Bool(false),
		IsLottie:          proto.Bool(false),
	}

	hasAudio := false
	if len(audioData) > 0 {
		respAudio, err := c.Client.Upload(context.Background(), audioData, whatsmeow.MediaAudio)
		if err != nil {
			fmt.Printf("[SEND_AUDIO_STICKER] Upload MediaAudio failed: %v\n", err)
		} else {
			hasAudio = true
			stickerMsg.Audio = &waE2E.StickerMessage_AudioMessage{
				AudioMessage: &waE2E.AudioMessage{
					URL:               proto.String(respAudio.URL),
					DirectPath:        proto.String(respAudio.DirectPath),
					MediaKey:          respAudio.MediaKey,
					Mimetype:          proto.String("audio/ogg; codecs=opus"),
					FileEncSHA256:     respAudio.FileEncSHA256,
					FileSHA256:        respAudio.FileSHA256,
					FileLength:        proto.Uint64(respAudio.FileLength),
					Seconds:           proto.Uint32(seconds),
					MediaKeyTimestamp: proto.Int64(now),
					PTT:               proto.Bool(false),
				},
			}
		}
	}

	var msg *waE2E.Message
	if hasAudio {
		// Wrap in official FutureProofMessage tag 134 (AudioStickerMessage) so iOS and Desktop
		// preserve the embedded audio track when users save the sticker to favorites and resend it.
		msg = &waE2E.Message{
			AudioStickerMessage: &waE2E.FutureProofMessage{
				Message: &waE2E.Message{
					StickerMessage: stickerMsg,
				},
			},
		}
	} else {
		msg = &waE2E.Message{
			StickerMessage: stickerMsg,
		}
	}

	sendResp, err := c.Client.SendMessage(context.Background(), c.Chat, msg)
	if err == nil && sendResp.ID != "" {
		CacheMedia(sendResp.ID, stickerMsg)
	}
	return err
}

// extractVideoThumbnailAndMeta extracts a low-res JPEG thumbnail, duration, width and height
func extractVideoThumbnailAndMeta(videoBytes []byte) ([]byte, uint32, uint32, uint32) {
	if len(videoBytes) == 0 {
		return nil, 0, 0, 0
	}
	tmpVid := filepath.Join(os.TempDir(), fmt.Sprintf("caipi_vid_meta_%d.mp4", time.Now().UnixNano()))
	if err := os.WriteFile(tmpVid, videoBytes, 0600); err != nil {
		return nil, 0, 0, 0
	}
	defer os.Remove(tmpVid)

	ctxThumb, cancelThumb := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancelThumb()
	cmdThumb := exec.CommandContext(ctxThumb, "ffmpeg", "-y", "-i", tmpVid, "-vframes", "1",
		"-vf", "scale='min(320,iw)':-2", "-q:v", "3", "-f", "image2", "pipe:1")
	thumbBytes, _ := cmdThumb.Output()

	ctxProbe, cancelProbe := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancelProbe()
	cmdProbe := exec.CommandContext(ctxProbe, "ffprobe", "-v", "error", "-select_streams", "v:0",
		"-show_entries", "stream=width,height,duration", "-show_entries", "format=duration", "-of", "json", tmpVid)
	probeOut, _ := cmdProbe.Output()

	var seconds, width, height uint32
	if len(probeOut) > 0 {
		var probeData struct {
			Streams []struct {
				Width    uint32 `json:"width"`
				Height   uint32 `json:"height"`
				Duration string `json:"duration"`
			} `json:"streams"`
			Format struct {
				Duration string `json:"duration"`
			} `json:"format"`
		}
		if err := json.Unmarshal(probeOut, &probeData); err == nil {
			if len(probeData.Streams) > 0 {
				width = probeData.Streams[0].Width
				height = probeData.Streams[0].Height
				durStr := probeData.Streams[0].Duration
				if durStr == "" {
					durStr = probeData.Format.Duration
				}
				if durFloat, err := strconv.ParseFloat(durStr, 64); err == nil && durFloat > 0 {
					seconds = uint32(math.Round(durFloat))
				}
			}
		}
	}
	return thumbBytes, seconds, width, height
}

// extractImageThumbnailAndMeta extracts a low-res JPEG thumbnail and dimensions
func extractImageThumbnailAndMeta(imageBytes []byte) ([]byte, uint32, uint32) {
	if len(imageBytes) == 0 {
		return nil, 0, 0
	}
	ctxThumb, cancelThumb := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancelThumb()
	cmdThumb := exec.CommandContext(ctxThumb, "ffmpeg", "-y", "-i", "pipe:0", "-vframes", "1",
		"-vf", "scale='min(320,iw)':-2", "-q:v", "3", "-f", "image2", "pipe:1")
	cmdThumb.Stdin = bytes.NewReader(imageBytes)
	thumbBytes, _ := cmdThumb.Output()

	ctxProbe, cancelProbe := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancelProbe()
	cmdProbe := exec.CommandContext(ctxProbe, "ffprobe", "-v", "error", "-select_streams", "v:0",
		"-show_entries", "stream=width,height", "-of", "json", "pipe:0")
	cmdProbe.Stdin = bytes.NewReader(imageBytes)
	probeOut, _ := cmdProbe.Output()

	var width, height uint32
	if len(probeOut) > 0 {
		var probeData struct {
			Streams []struct {
				Width  uint32 `json:"width"`
				Height uint32 `json:"height"`
			} `json:"streams"`
		}
		if err := json.Unmarshal(probeOut, &probeData); err == nil && len(probeData.Streams) > 0 {
			width = probeData.Streams[0].Width
			height = probeData.Streams[0].Height
		}
	}
	return thumbBytes, width, height
}

// SendImage uploads and sends an image with optional caption
func (c *Context) SendImage(data []byte, mimeType string, caption string) error {
	if c.Client == nil {
		c.MockImages = append(c.MockImages, data)
		return nil
	}
	resp, err := c.Client.Upload(context.Background(), data, whatsmeow.MediaImage)
	if err != nil {
		return fmt.Errorf("failed to upload image: %w", err)
	}

	var ctxInfo *waE2E.ContextInfo
	if mentions := c.extractMentionedJIDs(caption); len(mentions) > 0 {
		ctxInfo = &waE2E.ContextInfo{
			MentionedJID: mentions,
		}
	}

	var captionPtr *string
	if strings.TrimSpace(caption) != "" {
		captionPtr = proto.String(caption)
	}
	thumb, w, h := extractImageThumbnailAndMeta(data)

	imgMsg := &waE2E.ImageMessage{
		URL:           proto.String(resp.URL),
		DirectPath:    proto.String(resp.DirectPath),
		MediaKey:      resp.MediaKey,
		Mimetype:      proto.String(mimeType),
		FileEncSHA256: resp.FileEncSHA256,
		FileSHA256:    resp.FileSHA256,
		FileLength:    proto.Uint64(resp.FileLength),
		Caption:       captionPtr,
		ContextInfo:   ctxInfo,
		JPEGThumbnail: thumb,
	}
	if w > 0 {
		imgMsg.Width = proto.Uint32(w)
	}
	if h > 0 {
		imgMsg.Height = proto.Uint32(h)
	}

	msg := &waE2E.Message{ImageMessage: imgMsg}
	_, err = c.Client.SendMessage(context.Background(), c.Chat, msg)
	return err
}

// SendImageQuoted uploads and sends an image quoting the triggering message
func (c *Context) SendImageQuoted(data []byte, mimeType string, caption string) error {
	if c.Client == nil {
		c.MockImages = append(c.MockImages, data)
		return nil
	}
	resp, err := c.Client.Upload(context.Background(), data, whatsmeow.MediaImage)
	if err != nil {
		return fmt.Errorf("failed to upload image: %w", err)
	}

	ctxInfo := c.buildQuotedContextInfo(caption)
	var captionPtr *string
	if strings.TrimSpace(caption) != "" {
		captionPtr = proto.String(caption)
	}
	thumb, w, h := extractImageThumbnailAndMeta(data)

	imgMsg := &waE2E.ImageMessage{
		URL:           proto.String(resp.URL),
		DirectPath:    proto.String(resp.DirectPath),
		MediaKey:      resp.MediaKey,
		Mimetype:      proto.String(mimeType),
		FileEncSHA256: resp.FileEncSHA256,
		FileSHA256:    resp.FileSHA256,
		FileLength:    proto.Uint64(resp.FileLength),
		Caption:       captionPtr,
		ContextInfo:   ctxInfo,
		JPEGThumbnail: thumb,
	}
	if w > 0 {
		imgMsg.Width = proto.Uint32(w)
	}
	if h > 0 {
		imgMsg.Height = proto.Uint32(h)
	}

	msg := &waE2E.Message{ImageMessage: imgMsg}
	_, err = c.Client.SendMessage(context.Background(), c.Chat, msg)
	return err
}

// SendVideo uploads and sends an MP4 video or GIF
func (c *Context) SendVideo(data []byte, mimeType string, caption string, isGifPlayback bool) error {
	if c.Client == nil {
		c.MockVideos = append(c.MockVideos, data)
		return nil
	}
	resp, err := c.Client.Upload(context.Background(), data, whatsmeow.MediaVideo)
	if err != nil {
		return fmt.Errorf("failed to upload video: %w", err)
	}

	var ctxInfo *waE2E.ContextInfo
	if mentions := c.extractMentionedJIDs(caption); len(mentions) > 0 {
		ctxInfo = &waE2E.ContextInfo{
			MentionedJID: mentions,
		}
	}

	var captionPtr *string
	if strings.TrimSpace(caption) != "" {
		captionPtr = proto.String(caption)
	}
	thumb, sec, w, h := extractVideoThumbnailAndMeta(data)

	vidMsg := &waE2E.VideoMessage{
		URL:           proto.String(resp.URL),
		DirectPath:    proto.String(resp.DirectPath),
		MediaKey:      resp.MediaKey,
		Mimetype:      proto.String(mimeType),
		FileEncSHA256: resp.FileEncSHA256,
		FileSHA256:    resp.FileSHA256,
		FileLength:    proto.Uint64(resp.FileLength),
		Caption:       captionPtr,
		GifPlayback:   proto.Bool(isGifPlayback),
		ContextInfo:   ctxInfo,
		JPEGThumbnail: thumb,
	}
	if sec > 0 {
		vidMsg.Seconds = proto.Uint32(sec)
	}
	if w > 0 {
		vidMsg.Width = proto.Uint32(w)
	}
	if h > 0 {
		vidMsg.Height = proto.Uint32(h)
	}

	msg := &waE2E.Message{VideoMessage: vidMsg}
	_, err = c.Client.SendMessage(context.Background(), c.Chat, msg)
	return err
}

// SendVideoQuoted uploads and sends an MP4 video or GIF quoting the triggering message
func (c *Context) SendVideoQuoted(data []byte, mimeType string, caption string, isGifPlayback bool) error {
	if c.Client == nil {
		c.MockVideos = append(c.MockVideos, data)
		return nil
	}
	resp, err := c.Client.Upload(context.Background(), data, whatsmeow.MediaVideo)
	if err != nil {
		return fmt.Errorf("failed to upload video: %w", err)
	}

	ctxInfo := c.buildQuotedContextInfo(caption)
	var captionPtr *string
	if strings.TrimSpace(caption) != "" {
		captionPtr = proto.String(caption)
	}
	thumb, sec, w, h := extractVideoThumbnailAndMeta(data)

	vidMsg := &waE2E.VideoMessage{
		URL:           proto.String(resp.URL),
		DirectPath:    proto.String(resp.DirectPath),
		MediaKey:      resp.MediaKey,
		Mimetype:      proto.String(mimeType),
		FileEncSHA256: resp.FileEncSHA256,
		FileSHA256:    resp.FileSHA256,
		FileLength:    proto.Uint64(resp.FileLength),
		Caption:       captionPtr,
		GifPlayback:   proto.Bool(isGifPlayback),
		ContextInfo:   ctxInfo,
		JPEGThumbnail: thumb,
	}
	if sec > 0 {
		vidMsg.Seconds = proto.Uint32(sec)
	}
	if w > 0 {
		vidMsg.Width = proto.Uint32(w)
	}
	if h > 0 {
		vidMsg.Height = proto.Uint32(h)
	}

	msg := &waE2E.Message{VideoMessage: vidMsg}
	_, err = c.Client.SendMessage(context.Background(), c.Chat, msg)
	return err
}

// SendAudio uploads and sends an audio file or voice note (PTT)
func (c *Context) SendAudio(data []byte, mimeType string, isPTT bool) error {
	if c.Client == nil {
		c.MockAudios = append(c.MockAudios, data)
		return nil
	}
	resp, err := c.Client.Upload(context.Background(), data, whatsmeow.MediaAudio)
	if err != nil {
		return fmt.Errorf("failed to upload audio: %w", err)
	}

	now := time.Now().Unix()
	audMsg := &waE2E.AudioMessage{
		URL:               proto.String(resp.URL),
		DirectPath:        proto.String(resp.DirectPath),
		MediaKey:          resp.MediaKey,
		Mimetype:          proto.String(mimeType),
		FileEncSHA256:     resp.FileEncSHA256,
		FileSHA256:        resp.FileSHA256,
		FileLength:        proto.Uint64(resp.FileLength),
		MediaKeyTimestamp: proto.Int64(now),
		PTT:               proto.Bool(isPTT),
	}
	if sec := probeAudioDurationSeconds(data); sec > 0 {
		audMsg.Seconds = proto.Uint32(sec)
	}
	msg := &waE2E.Message{AudioMessage: audMsg}
	sendResp, err := c.Client.SendMessage(context.Background(), c.Chat, msg)
	if err == nil && sendResp.ID != "" {
		CacheMedia(sendResp.ID, msg.AudioMessage)
	}
	return err
}

// probeAudioDurationSeconds returns the audio duration in whole seconds via ffprobe
func probeAudioDurationSeconds(data []byte) uint32 {
	if len(data) == 0 {
		return 0
	}
	tmpPath := filepath.Join(os.TempDir(), fmt.Sprintf("caipi_aud_probe_%d.tmp", time.Now().UnixNano()))
	if err := os.WriteFile(tmpPath, data, 0600); err != nil {
		return 0
	}
	defer os.Remove(tmpPath)

	ctxProbe, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctxProbe, "ffprobe", "-v", "error",
		"-show_entries", "format=duration", "-of", "default=noprint_wrappers=1:nokey=1", tmpPath).Output()
	if err != nil {
		return 0
	}
	if dur, err := strconv.ParseFloat(strings.TrimSpace(string(out)), 64); err == nil && dur > 0 {
		return uint32(math.Round(dur))
	}
	return 0
}

// SendAudioQuoted uploads and sends an audio file or voice note (PTT) quoting the triggering message
func (c *Context) SendAudioQuoted(data []byte, mimeType string, isPTT bool) error {
	if c.Client == nil {
		c.MockAudios = append(c.MockAudios, data)
		return nil
	}
	resp, err := c.Client.Upload(context.Background(), data, whatsmeow.MediaAudio)
	if err != nil {
		return fmt.Errorf("failed to upload audio: %w", err)
	}

	ctxInfo := c.buildQuotedContextInfo("")
	now := time.Now().Unix()

	audMsg := &waE2E.AudioMessage{
		URL:               proto.String(resp.URL),
		DirectPath:        proto.String(resp.DirectPath),
		MediaKey:          resp.MediaKey,
		Mimetype:          proto.String(mimeType),
		FileEncSHA256:     resp.FileEncSHA256,
		FileSHA256:        resp.FileSHA256,
		FileLength:        proto.Uint64(resp.FileLength),
		MediaKeyTimestamp: proto.Int64(now),
		PTT:               proto.Bool(isPTT),
		ContextInfo:       ctxInfo,
	}
	if sec := probeAudioDurationSeconds(data); sec > 0 {
		audMsg.Seconds = proto.Uint32(sec)
	}
	msg := &waE2E.Message{AudioMessage: audMsg}
	sendResp, err := c.Client.SendMessage(context.Background(), c.Chat, msg)
	if err == nil && sendResp.ID != "" {
		CacheMedia(sendResp.ID, msg.AudioMessage)
	}
	return err
}

// GetContextInfo returns the ContextInfo from the event message if present
func (c *Context) GetContextInfo() *waE2E.ContextInfo {
	if c.Event == nil || c.Event.Message == nil {
		return nil
	}
	msg := UnwrapMessage(c.Event.Message)
	if msg == nil {
		return nil
	}
	if ext := msg.GetExtendedTextMessage(); ext != nil && ext.GetContextInfo() != nil {
		return ext.GetContextInfo()
	}
	if img := msg.GetImageMessage(); img != nil && img.GetContextInfo() != nil {
		return img.GetContextInfo()
	}
	if vid := msg.GetVideoMessage(); vid != nil && vid.GetContextInfo() != nil {
		return vid.GetContextInfo()
	}
	if aud := msg.GetAudioMessage(); aud != nil && aud.GetContextInfo() != nil {
		return aud.GetContextInfo()
	}
	if doc := msg.GetDocumentMessage(); doc != nil && doc.GetContextInfo() != nil {
		return doc.GetContextInfo()
	}
	if stk := msg.GetStickerMessage(); stk != nil && stk.GetContextInfo() != nil {
		return stk.GetContextInfo()
	}
	return nil
}

// GetQuotedMessage returns the quoted message if any (unwrapped)
func (c *Context) GetQuotedMessage() *waE2E.Message {
	if ci := c.GetContextInfo(); ci != nil {
		return UnwrapMessage(ci.GetQuotedMessage())
	}
	return nil
}

// GetQuotedStanzaID returns the stanza/message ID of the quoted message if any
func (c *Context) GetQuotedStanzaID() string {
	if ci := c.GetContextInfo(); ci != nil && ci.StanzaID != nil {
		return *ci.StanzaID
	}
	return ""
}

// GetGroupInfo retrieves group details
func (c *Context) GetGroupInfo() (*types.GroupInfo, error) {
	if !c.IsGroup {
		return nil, fmt.Errorf("not in a group")
	}
	return c.Client.GetGroupInfo(context.Background(), c.Chat)
}

type cachedAdmins struct {
	adminSet  map[string]bool
	expiresAt time.Time
}

var (
	adminCacheMutex sync.RWMutex
	groupAdminCache = make(map[string]cachedAdmins)
)

func (c *Context) getCachedAdminSet() (map[string]bool, error) {
	groupKey := c.Chat.String()
	adminCacheMutex.RLock()
	cached, exists := groupAdminCache[groupKey]
	if exists && time.Now().Before(cached.expiresAt) {
		adminCacheMutex.RUnlock()
		return cached.adminSet, nil
	}
	adminCacheMutex.RUnlock()

	info, err := c.GetGroupInfo()
	if err != nil {
		return nil, err
	}

	set := make(map[string]bool, len(info.Participants)*3)
	for _, p := range info.Participants {
		if p.IsAdmin || p.IsSuperAdmin {
			pJID := p.JID.ToNonAD()
			set[pJID.String()] = true
			set[pJID.User] = true
			if p.LID.User != "" {
				pLID := p.LID.ToNonAD()
				set[pLID.String()] = true
				set[pLID.User] = true
			}
			if p.PhoneNumber.User != "" {
				pPhone := p.PhoneNumber.ToNonAD()
				set[pPhone.String()] = true
				set[pPhone.User] = true
			}
		}
	}

	adminCacheMutex.Lock()
	groupAdminCache[groupKey] = cachedAdmins{
		adminSet:  set,
		expiresAt: time.Now().Add(45 * time.Second),
	}
	adminCacheMutex.Unlock()

	return set, nil
}

// IsSenderAdmin verifies if the sender is an admin of the group
func (c *Context) IsSenderAdmin() (bool, error) {
	if !c.IsGroup {
		return false, nil
	}
	adminSet, err := c.getCachedAdminSet()
	if err != nil {
		return false, err
	}
	senderNonAD := c.Sender.ToNonAD()
	return adminSet[senderNonAD.String()] || adminSet[senderNonAD.User], nil
}

// IsBotAdmin verifies if the bot itself is an admin in the group
func (c *Context) IsBotAdmin() (bool, error) {
	if !c.IsGroup || c.Client.Store.ID == nil {
		return false, nil
	}
	adminSet, err := c.getCachedAdminSet()
	if err != nil {
		return false, err
	}
	botJID := c.Client.Store.ID.ToNonAD()
	if adminSet[botJID.String()] || adminSet[botJID.User] {
		return true, nil
	}
	if c.Client.Store.LID.User != "" {
		botLID := c.Client.Store.LID.ToNonAD()
		if adminSet[botLID.String()] || adminSet[botLID.User] {
			return true, nil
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

// UnwrapMessage extracts the underlying message from Ephemeral, ViewOnce, DocumentWithCaption, etc.
func UnwrapMessage(msg *waE2E.Message) *waE2E.Message {
	if msg == nil {
		return nil
	}
	for {
		if msg.EphemeralMessage != nil && msg.EphemeralMessage.Message != nil {
			msg = msg.EphemeralMessage.Message
			continue
		}
		if msg.ViewOnceMessage != nil && msg.ViewOnceMessage.Message != nil {
			msg = msg.ViewOnceMessage.Message
			continue
		}
		if msg.ViewOnceMessageV2 != nil && msg.ViewOnceMessageV2.Message != nil {
			msg = msg.ViewOnceMessageV2.Message
			continue
		}
		if msg.ViewOnceMessageV2Extension != nil && msg.ViewOnceMessageV2Extension.Message != nil {
			msg = msg.ViewOnceMessageV2Extension.Message
			continue
		}
		if msg.DocumentWithCaptionMessage != nil && msg.DocumentWithCaptionMessage.Message != nil {
			msg = msg.DocumentWithCaptionMessage.Message
			continue
		}
		if msg.AudioStickerMessage != nil && msg.AudioStickerMessage.Message != nil {
			msg = msg.AudioStickerMessage.Message
			continue
		}
		break
	}
	return msg
}
