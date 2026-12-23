package commands

import (
	"strings"
	"testing"
	"time"

	"caipirinha/internal/config"

	"go.mau.fi/whatsmeow/types"
)

func TestNormalizeBlitzText(t *testing.T) {
	if got := normalizeBlitzText("  Café   Gelado! "); got != "cafe gelado" {
		t.Fatalf("expected 'cafe gelado', got %q", got)
	}
	if got := normalizeBlitzText("NÃO SOU ROBÔ"); got != "nao sou robo" {
		t.Fatalf("expected 'nao sou robo', got %q", got)
	}
}

func TestBlitzStickerThenTextFlow(t *testing.T) {
	reg := NewRegistry()
	RegisterAntiFarmCommands(reg)
	blitzCmd := reg.Get("blitz")

	chat := types.NewJID("120363000000000001", types.GroupServer)
	sender := types.NewJID("556599990001", types.DefaultUserServer)
	ctx := &Context{
		Config:  &config.Config{Prefix: "/"},
		Chat:    chat,
		Sender:  sender,
		IsGroup: true,
	}
	ecoKey := ctx.EcoKey(sender)

	antiFarmMu.Lock()
	farmTrackers[ecoKey] = &farmActivity{
		UserPhone: sender.User,
		ActiveBlitz: &blitzChallenge{
			Question:     "quanto é *sete mais quatro*?",
			Phrase:       "cafe gelado",
			Answer:       11,
			ExpiresAt:    time.Now().Add(2 * time.Minute),
			PendingCoins: 500,
			PendingXP:    100,
		},
	}
	antiFarmMu.Unlock()
	defer func() {
		antiFarmMu.Lock()
		delete(farmTrackers, ecoKey)
		antiFarmMu.Unlock()
	}()

	// Step 1: user sends any sticker -> marks StickerSent=true and reacts ✅
	HandleBlitzSticker(ctx)
	antiFarmMu.Lock()
	if !farmTrackers[ecoKey].ActiveBlitz.StickerSent {
		antiFarmMu.Unlock()
		t.Fatal("expected StickerSent to be true")
	}
	antiFarmMu.Unlock()

	// Step 2: user sends /blitz Café Gelado 11 -> approves Blitz!
	ctx.Args = []string{"Café", "Gelado", "11"}
	if err := blitzCmd.Handler(ctx); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(ctx.MockReplies) == 0 || !strings.Contains(ctx.MockReplies[len(ctx.MockReplies)-1], "BLITZ APROVADA") {
		t.Fatalf("expected BLITZ APROVADA, got %v", ctx.MockReplies)
	}
}

func TestBlitzTextFirstThenStickerAndRejectNumberOnly(t *testing.T) {
	reg := NewRegistry()
	RegisterAntiFarmCommands(reg)
	blitzCmd := reg.Get("blitz")

	chat := types.NewJID("120363000000000002", types.GroupServer)
	sender := types.NewJID("556599990002", types.DefaultUserServer)
	ctx := &Context{
		Config:  &config.Config{Prefix: "/"},
		Chat:    chat,
		Sender:  sender,
		IsGroup: true,
	}
	ecoKey := ctx.EcoKey(sender)

	// 1) Sending only a number (old bot solver) must fail!
	antiFarmMu.Lock()
	farmTrackers[ecoKey] = &farmActivity{
		UserPhone: sender.User,
		ActiveBlitz: &blitzChallenge{
			Question:  "quanto é *cinco mais seis*?",
			Phrase:    "nao sou robo",
			Answer:    11,
			ExpiresAt: time.Now().Add(2 * time.Minute),
		},
	}
	antiFarmMu.Unlock()
	defer func() {
		antiFarmMu.Lock()
		delete(farmTrackers, ecoKey)
		antiFarmMu.Unlock()
	}()

	ctx.Args = []string{"11"}
	_ = blitzCmd.Handler(ctx)
	if len(ctx.MockReplies) == 0 || !strings.Contains(ctx.MockReplies[len(ctx.MockReplies)-1], "incorreto") {
		t.Fatalf("expected number-only answer to fail, got %v", ctx.MockReplies)
	}

	// 2) Text first, then sticker -> approves on sticker!
	antiFarmMu.Lock()
	farmTrackers[ecoKey].ActiveBlitz = &blitzChallenge{
		Question:  "quanto é *cinco mais seis*?",
		Phrase:    "nao sou robo",
		Answer:    11,
		ExpiresAt: time.Now().Add(2 * time.Minute),
	}
	antiFarmMu.Unlock()

	ctx.Args = []string{"nao", "sou", "robo", "11"}
	_ = blitzCmd.Handler(ctx)
	if !strings.Contains(ctx.MockReplies[len(ctx.MockReplies)-1], "qualquer figurinha") {
		t.Fatalf("expected prompt asking for sticker, got %v", ctx.MockReplies)
	}

	HandleBlitzSticker(ctx)
	if !strings.Contains(ctx.MockReplies[len(ctx.MockReplies)-1], "BLITZ APROVADA") {
		t.Fatalf("expected BLITZ APROVADA after sticker, got %v", ctx.MockReplies)
	}
}
