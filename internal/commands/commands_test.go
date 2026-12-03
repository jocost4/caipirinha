package commands_test

import (
	"os"
	"strings"
	"testing"
	"time"

	"caipirinha/internal/commands"
	"caipirinha/internal/config"
	"caipirinha/internal/storage"

	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
)

func setupTestEnv(t *testing.T) (*commands.Registry, *storage.DB, *config.Config) {
	tmpDB := "test_caipirinha_" + t.Name() + ".db"
	db, err := storage.New(tmpDB)
	if err != nil {
		t.Fatalf("failed to open test db: %v", err)
	}
	t.Cleanup(func() {
		_ = db.Close()
		_ = os.Remove(tmpDB)
		_ = os.Remove(tmpDB + "-wal")
		_ = os.Remove(tmpDB + "-shm")
	})

	cfg := &config.Config{
		BotName:      "Caipirinha Test",
		Prefix:       "!",
		OwnerNumbers: []string{"5565999999999"},
	}

	reg := commands.NewRegistry()
	commands.RegisterUtilCommands(reg)
	commands.RegisterAdminCommands(reg)
	commands.RegisterStickerCommands(reg)
	commands.RegisterGameCommands(reg)
	commands.RegisterMediaDLCommands(reg)
	commands.RegisterExtraUtilCommands(reg)
	commands.RegisterChatCommands(reg)
	commands.RegisterMemeCommands(reg)
	commands.RegisterTicTacToeCommands(reg)
	commands.RegisterTTPCommands(reg)
	commands.RegisterEconomyCommands(reg)
	commands.RegisterSocialCommands(reg)
	commands.RegisterRPGGameCommands(reg)
	commands.RegisterOwnerCobaltCommands(reg)

	return reg, db, cfg
}

func TestPingCommand(t *testing.T) {
	reg, db, cfg := setupTestEnv(t)
	cmd := reg.Get("ping")
	if cmd == nil {
		t.Fatal("ping command not registered")
	}

	ctx := &commands.Context{
		Storage:   db,
		Config:    cfg,
		Registry:  reg,
		Command:   "ping",
		StartTime: time.Now(),
		Chat:      types.NewJID("12345", types.DefaultUserServer),
		Sender:    types.NewJID("12345", types.DefaultUserServer),
	}

	err := cmd.Handler(ctx)
	if err != nil {
		t.Fatalf("ping handler returned error: %v", err)
	}

	if len(ctx.MockReplies) == 0 {
		t.Fatal("expected a reply from ping, got none")
	}

	reply := ctx.MockReplies[0]
	if !strings.Contains(reply, "Pong!") {
		t.Errorf("expected 'Pong!' in reply, got: %s", reply)
	}
}

func TestMenuCommand(t *testing.T) {
	reg, db, cfg := setupTestEnv(t)
	cmd := reg.Get("menu")
	if cmd == nil {
		t.Fatal("menu command not registered")
	}

	ctx := &commands.Context{
		Storage:   db,
		Config:    cfg,
		Registry:  reg,
		Command:   "menu",
		StartTime: time.Now(),
		Chat:      types.NewJID("12345", types.DefaultUserServer),
		Sender:    types.NewJID("12345", types.DefaultUserServer),
	}

	err := cmd.Handler(ctx)
	if err != nil {
		t.Fatalf("menu handler returned error: %v", err)
	}

	if len(ctx.MockReplies) == 0 {
		t.Fatal("expected reply from menu")
	}

	reply := ctx.MockReplies[0]
	if !strings.Contains(reply, "CAIPIRINHA") || !strings.Contains(reply, "!menu") {
		t.Errorf("unexpected menu content: %s", reply)
	}
}

func TestAntiLinkConfig(t *testing.T) {
	reg, db, cfg := setupTestEnv(t)
	cmd := reg.Get("antilink")
	if cmd == nil {
		t.Fatal("antilink command not registered")
	}

	groupJID := types.NewJID("12345678-group", types.GroupServer)

	// Test enabling antilink
	ctx := &commands.Context{
		Storage:  db,
		Config:   cfg,
		Registry: reg,
		Command:  "antilink",
		Args:     []string{"on"},
		Chat:     groupJID,
		IsGroup:  true,
		IsOwner:  true,
	}

	err := cmd.Handler(ctx)
	if err != nil {
		t.Fatalf("antilink on failed: %v", err)
	}

	if !db.IsAntiLink(groupJID.String()) {
		t.Errorf("expected antilink to be true in db")
	}

	// Test disabling antilink
	ctx.Args = []string{"off"}
	err = cmd.Handler(ctx)
	if err != nil {
		t.Fatalf("antilink off failed: %v", err)
	}

	if db.IsAntiLink(groupJID.String()) {
		t.Errorf("expected antilink to be false in db")
	}
}

func TestWarnAndUnwarnCommands(t *testing.T) {
	reg, db, cfg := setupTestEnv(t)
	warnCmd := reg.Get("warn")
	unwarnCmd := reg.Get("unwarn")
	if warnCmd == nil || unwarnCmd == nil {
		t.Fatal("warn or unwarn command not registered")
	}

	groupJID := types.NewJID("12345678-group", types.GroupServer)
	targetUser := "556511112222"

	ctx := &commands.Context{
		Storage:  db,
		Config:   cfg,
		Registry: reg,
		Command:  "warn",
		Args:     []string{targetUser},
		Chat:     groupJID,
		IsGroup:  true,
		IsOwner:  true,
	}

	// 1st warning
	err := warnCmd.Handler(ctx)
	if err != nil {
		t.Fatalf("warn 1 failed: %v", err)
	}
	warns, _ := db.GetWarnings(groupJID.String(), targetUser+"@s.whatsapp.net")
	if warns != 1 {
		t.Errorf("expected 1 warning, got %d", warns)
	}

	// 2nd warning
	ctx.MockReplies = nil
	_ = warnCmd.Handler(ctx)
	warns, _ = db.GetWarnings(groupJID.String(), targetUser+"@s.whatsapp.net")
	if warns != 2 {
		t.Errorf("expected 2 warnings, got %d", warns)
	}

	// Unwarn
	ctx.Command = "unwarn"
	ctx.MockReplies = nil
	err = unwarnCmd.Handler(ctx)
	if err != nil {
		t.Fatalf("unwarn failed: %v", err)
	}
	warns, _ = db.GetWarnings(groupJID.String(), targetUser+"@s.whatsapp.net")
	if warns != 1 {
		t.Errorf("expected 1 warning after unwarn, got %d", warns)
	}
}

func TestMediaConversionGuards(t *testing.T) {
	reg, db, cfg := setupTestEnv(t)
	toimg := reg.Get("toimg")
	tovideo := reg.Get("tovideo")
	if toimg == nil || tovideo == nil {
		t.Fatal("toimg or tovideo not registered")
	}

	ctx := &commands.Context{
		Storage:  db,
		Config:   cfg,
		Registry: reg,
		Command:  "toimg",
		Chat:     types.NewJID("123", types.DefaultUserServer),
	}

	// Should reject when not quoting a sticker
	_ = toimg.Handler(ctx)
	if len(ctx.MockReplies) == 0 || !strings.Contains(ctx.MockReplies[0], "Responda a uma figurinha") {
		t.Errorf("expected warning reply when not quoting sticker, got %v", ctx.MockReplies)
	}

	ctx.MockReplies = nil
	ctx.Command = "tovideo"
	_ = tovideo.Handler(ctx)
	if len(ctx.MockReplies) == 0 || !strings.Contains(ctx.MockReplies[0], "Responda a uma figurinha animada") {
		t.Errorf("expected warning reply when not quoting animated sticker, got %v", ctx.MockReplies)
	}
}

func TestGameCommands(t *testing.T) {
	reg, db, cfg := setupTestEnv(t)
	cassino := reg.Get("cassino")
	moeda := reg.Get("moeda")
	dado := reg.Get("dado")
	ppt := reg.Get("ppt")
	if cassino == nil || moeda == nil || dado == nil || ppt == nil {
		t.Fatal("games commands not registered")
	}

	ctx := &commands.Context{
		Storage:  db,
		Config:   cfg,
		Registry: reg,
		Chat:     types.NewJID("123", types.DefaultUserServer),
	}

	// Test cassino
	_ = cassino.Handler(ctx)
	if len(ctx.MockReplies) == 0 || !strings.Contains(ctx.MockReplies[0], "CAÇA-NÍQUEIS") {
		t.Errorf("expected cassino reply, got %v", ctx.MockReplies)
	}

	// Test moeda
	ctx.MockReplies = nil
	ctx.Args = []string{"cara"}
	_ = moeda.Handler(ctx)
	if len(ctx.MockReplies) == 0 || !strings.Contains(ctx.MockReplies[0], "moeda girou") {
		t.Errorf("expected moeda reply, got %v", ctx.MockReplies)
	}

	// Test dado
	ctx.MockReplies = nil
	_ = dado.Handler(ctx)
	if len(ctx.MockReplies) == 0 || !strings.Contains(ctx.MockReplies[0], "dado rolou") {
		t.Errorf("expected dado reply, got %v", ctx.MockReplies)
	}

	// Test ppt
	ctx.MockReplies = nil
	ctx.Args = []string{"pedra"}
	_ = ppt.Handler(ctx)
	if len(ctx.MockReplies) == 0 || !strings.Contains(ctx.MockReplies[0], "Você: 🪨") {
		t.Errorf("expected ppt reply, got %v", ctx.MockReplies)
	}
}

func TestMediaDLGuards(t *testing.T) {
	reg, db, cfg := setupTestEnv(t)
	play := reg.Get("play")
	video := reg.Get("video")
	if play == nil || video == nil {
		t.Fatal("play or video command not registered")
	}

	ctx := &commands.Context{
		Storage:  db,
		Config:   cfg,
		Registry: reg,
		Chat:     types.NewJID("123", types.DefaultUserServer),
	}

	// Should warn when no query/link is given
	_ = play.Handler(ctx)
	if len(ctx.MockReplies) == 0 || !strings.Contains(ctx.MockReplies[0], "Informe o nome da música") {
		t.Errorf("expected warning reply when play has no args, got %v", ctx.MockReplies)
	}

	ctx.MockReplies = nil
	_ = video.Handler(ctx)
	if len(ctx.MockReplies) == 0 || !strings.Contains(ctx.MockReplies[0], "Informe o nome do vídeo") {
		t.Errorf("expected warning reply when video has no args, got %v", ctx.MockReplies)
	}

	twitter := reg.Get("twitter")
	if twitter == nil || reg.Get("x") == nil {
		t.Fatal("twitter or x alias command not registered")
	}
	ctx.MockReplies = nil
	ctx.Command = "x"
	_ = twitter.Handler(ctx)
	if len(ctx.MockReplies) == 0 || !strings.Contains(ctx.MockReplies[0], "Twitter / X") {
		t.Errorf("expected warning reply when twitter has no args, got %v", ctx.MockReplies)
	}

	tiktok := reg.Get("tiktok")
	if tiktok == nil || reg.Get("tt") == nil {
		t.Fatal("tiktok or tt alias command not registered")
	}
	ctx.MockReplies = nil
	ctx.Command = "tiktok"
	_ = tiktok.Handler(ctx)
	if len(ctx.MockReplies) == 0 || !strings.Contains(ctx.MockReplies[0], "TikTok") {
		t.Errorf("expected warning reply when tiktok has no args, got %v", ctx.MockReplies)
	}

	instagram := reg.Get("instagram")
	if instagram == nil || reg.Get("ig") == nil {
		t.Fatal("instagram or ig alias command not registered")
	}
	ctx.MockReplies = nil
	ctx.Command = "instagram"
	_ = instagram.Handler(ctx)
	if len(ctx.MockReplies) == 0 || !strings.Contains(ctx.MockReplies[0], "Instagram") {
		t.Errorf("expected warning reply when instagram has no args, got %v", ctx.MockReplies)
	}

	if reg.Get("youtube") == nil || reg.Get("yt") == nil {
		t.Fatal("youtube or yt alias not registered")
	}
}

func TestExtraUtilCommands(t *testing.T) {
	reg, db, cfg := setupTestEnv(t)
	qr := reg.Get("qr")
	wame := reg.Get("wame")
	if qr == nil || wame == nil {
		t.Fatal("qr or wame command not registered")
	}

	ctx := &commands.Context{
		Storage:  db,
		Config:   cfg,
		Registry: reg,
		Chat:     types.NewJID("123", types.DefaultUserServer),
		Sender:   types.NewJID("556599999999", types.DefaultUserServer),
	}

	// Test QR code generation
	ctx.Body = "https://google.com"
	err := qr.Handler(ctx)
	if err != nil {
		t.Fatalf("qr failed: %v", err)
	}
	if len(ctx.MockImages) == 0 {
		t.Fatal("expected generated QR image")
	}

	// Test wame link
	ctx.MockReplies = nil
	ctx.Args = []string{"556588887777"}
	err = wame.Handler(ctx)
	if err != nil {
		t.Fatalf("wame failed: %v", err)
	}
	if len(ctx.MockReplies) == 0 || !strings.Contains(ctx.MockReplies[0], "wa.me/556588887777") {
		t.Errorf("expected wame link in reply, got %v", ctx.MockReplies)
	}
}

func TestTTSGuards(t *testing.T) {
	reg, db, cfg := setupTestEnv(t)
	tts := reg.Get("tts")
	if tts == nil {
		t.Fatal("tts command not registered")
	}

	ctx := &commands.Context{
		Storage:  db,
		Config:   cfg,
		Registry: reg,
		Chat:     types.NewJID("123", types.DefaultUserServer),
	}

	// Empty text should warn
	_ = tts.Handler(ctx)
	if len(ctx.MockReplies) == 0 || !strings.Contains(ctx.MockReplies[0], "Digite o texto") {
		t.Errorf("expected warning reply when tts has no text, got %v", ctx.MockReplies)
	}

	// Too long text should warn
	ctx.MockReplies = nil
	ctx.Body = strings.Repeat("a", 350)
	_ = tts.Handler(ctx)
	if len(ctx.MockReplies) == 0 || !strings.Contains(ctx.MockReplies[0], "muito longo") {
		t.Errorf("expected warning reply when tts text is too long, got %v", ctx.MockReplies)
	}

	// Test GPT command guards
	gptCmd := reg.Get("gpt")
	if gptCmd == nil {
		t.Fatal("gpt command not registered")
	}
	ctx.MockReplies = nil
	ctx.Body = ""
	ctx.Args = nil
	_ = gptCmd.Handler(ctx)
	if len(ctx.MockReplies) == 0 || !strings.Contains(ctx.MockReplies[0], "Faça uma pergunta") {
		t.Errorf("expected prompt warning for empty gpt, got %v", ctx.MockReplies)
	}

	ctx.MockReplies = nil
	ctx.Body = "Qual a capital da França?"
	_ = gptCmd.Handler(ctx)
	if len(ctx.MockReplies) == 0 || !strings.Contains(ctx.MockReplies[0], "[Mock AI]") {
		t.Errorf("expected mock AI reply, got %v", ctx.MockReplies)
	}

	// Test Simi command guards
	simiCmd := reg.Get("simi")
	if simiCmd == nil {
		t.Fatal("simi command not registered")
	}
	ctx.MockReplies = nil
	ctx.Body = ""
	ctx.Args = nil
	_ = simiCmd.Handler(ctx)
	if len(ctx.MockReplies) == 0 || !strings.Contains(ctx.MockReplies[0], "Diga algo para o SimSimi") {
		t.Errorf("expected prompt warning for empty simi, got %v", ctx.MockReplies)
	}

	ctx.MockReplies = nil
	ctx.Body = "oi"
	_ = simiCmd.Handler(ctx)
	if len(ctx.MockReplies) == 0 || !strings.Contains(ctx.MockReplies[0], "[Mock Simi]") {
		t.Errorf("expected mock Simi reply, got %v", ctx.MockReplies)
	}
}

func TestGroupHandlersConfig(t *testing.T) {
	reg, db, cfg := setupTestEnv(t)
	antifake := reg.Get("antifake")
	autosticker := reg.Get("autosticker")
	welcome := reg.Get("welcome")
	goodbye := reg.Get("goodbye")
	if antifake == nil || autosticker == nil || welcome == nil || goodbye == nil {
		t.Fatal("handler commands not registered")
	}

	groupJID := types.NewJID("12345678-group", types.GroupServer)
	ctx := &commands.Context{
		Storage:  db,
		Config:   cfg,
		Registry: reg,
		Chat:     groupJID,
		IsGroup:  true,
		IsOwner:  true,
	}

	// Test AntiFake
	ctx.Args = []string{"on"}
	_ = antifake.Handler(ctx)
	if !db.IsAntiFake(groupJID.String()) {
		t.Errorf("expected antifake to be true in db")
	}

	// Test AutoSticker
	ctx.Args = []string{"on"}
	_ = autosticker.Handler(ctx)
	if !db.IsAutoSticker(groupJID.String()) {
		t.Errorf("expected autosticker to be true in db")
	}

	// Test Welcome
	ctx.Args = []string{"on"}
	_ = welcome.Handler(ctx)
	enabled, _, _ := db.GetWelcome(groupJID.String())
	if !enabled {
		t.Errorf("expected welcome to be enabled in db")
	}

	// Test Goodbye
	ctx.Args = []string{"on"}
	_ = goodbye.Handler(ctx)
	goodbyeEnabled, _, _ := db.GetGoodbye(groupJID.String())
	if !goodbyeEnabled {
		t.Errorf("expected goodbye to be enabled in db")
	}
}

func TestMemeCommands(t *testing.T) {
	reg, db, cfg := setupTestEnv(t)
	invert := reg.Get("invert")
	blur := reg.Get("blur")
	sepia := reg.Get("sepia")
	if invert == nil || blur == nil || sepia == nil {
		t.Fatal("meme filter commands not registered")
	}

	ctx := &commands.Context{
		Storage:  db,
		Config:   cfg,
		Registry: reg,
		Chat:     types.NewJID("123", types.DefaultUserServer),
	}

	// Should warn when no image is provided
	_ = invert.Handler(ctx)
	if len(ctx.MockReplies) == 0 || !strings.Contains(ctx.MockReplies[0], "Envie uma imagem") {
		t.Errorf("expected warning reply when invert has no media, got %v", ctx.MockReplies)
	}
}

func TestTicTacToeCommand(t *testing.T) {
	reg, db, cfg := setupTestEnv(t)
	ttt := reg.Get("tictactoe")
	if ttt == nil {
		t.Fatal("tictactoe command not registered")
	}

	chatJID := types.NewJID("123-game", types.GroupServer)
	userJID := types.NewJID("556599990001", types.DefaultUserServer)

	ctx := &commands.Context{
		Storage:  db,
		Config:   cfg,
		Registry: reg,
		Chat:     chatJID,
		Sender:   userJID,
	}

	// 1. Instructions when no args
	_ = ttt.Handler(ctx)
	if len(ctx.MockReplies) == 0 || !strings.Contains(ctx.MockReplies[0], "Como jogar") {
		t.Errorf("expected instructions, got %v", ctx.MockReplies)
	}
	ctx.MockReplies = nil

	// 2. Start game vs bot
	ctx.Args = []string{"bot"}
	_ = ttt.Handler(ctx)
	if len(ctx.MockReplies) == 0 || !strings.Contains(ctx.MockReplies[0], "iniciado contra") {
		t.Errorf("expected game start reply, got %v", ctx.MockReplies)
	}
	ctx.MockReplies = nil

	// 3. Make move 5 (center)
	ctx.Args = []string{"5"}
	_ = ttt.Handler(ctx)
	if len(ctx.MockReplies) == 0 || !strings.Contains(ctx.MockReplies[0], "❌") {
		t.Errorf("expected board with X, got %v", ctx.MockReplies)
	}
	ctx.MockReplies = nil

	// 4. Cancel/Reset game
	ctx.Args = []string{"reset"}
	_ = ttt.Handler(ctx)
	if len(ctx.MockReplies) == 0 || !strings.Contains(ctx.MockReplies[0], "encerrada") {
		t.Errorf("expected game cancel reply, got %v", ctx.MockReplies)
	}
}

func TestTTPCommands(t *testing.T) {
	reg, db, cfg := setupTestEnv(t)
	ttp := reg.Get("ttp")
	attp := reg.Get("attp")
	if ttp == nil || attp == nil {
		t.Fatal("ttp/attp commands not registered")
	}

	ctx := &commands.Context{
		Storage:  db,
		Config:   cfg,
		Registry: reg,
		Chat:     types.NewJID("123", types.DefaultUserServer),
	}

	// Empty text should warn
	_ = ttp.Handler(ctx)
	if len(ctx.MockReplies) == 0 || !strings.Contains(ctx.MockReplies[0], "Digite o texto") {
		t.Errorf("expected warning reply when ttp has no text, got %v", ctx.MockReplies)
	}

	// With text, should create sticker
	ctx.MockReplies = nil
	ctx.Body = "Olá Mundo"
	_ = ttp.Handler(ctx)
	if len(ctx.MockStickers) == 0 {
		t.Errorf("expected sticker in mock stickers, got %v", ctx.MockStickers)
	}

	// Test ATTP
	ctx.MockReplies = nil
	ctx.MockStickers = nil
	ctx.Body = "Bom Dia"
	_ = attp.Handler(ctx)
	if len(ctx.MockStickers) == 0 {
		t.Errorf("expected animated sticker in mock stickers, got %v", ctx.MockStickers)
	}
}

func TestEconomyCommands(t *testing.T) {
	reg, db, cfg := setupTestEnv(t)
	saldo := reg.Get("saldo")
	daily := reg.Get("daily")
	level := reg.Get("level")
	rank := reg.Get("rank")
	sorteio := reg.Get("sorteio")
	if saldo == nil || daily == nil || level == nil || rank == nil || sorteio == nil {
		t.Fatal("economy commands not registered")
	}

	userJID := types.NewJID("556599991234", types.DefaultUserServer)
	ctx := &commands.Context{
		Storage:  db,
		Config:   cfg,
		Registry: reg,
		Sender:   userJID,
		Chat:     userJID,
	}

	// 1. Initial Saldo (default 100)
	_ = saldo.Handler(ctx)
	if len(ctx.MockReplies) == 0 || !strings.Contains(ctx.MockReplies[0], "100 moedas") {
		t.Errorf("expected default 100 coins in saldo, got %v", ctx.MockReplies)
	}
	ctx.MockReplies = nil

	// 2. Claim Daily (+250 -> 350 weekday, or +500 -> 600 on 2x weekend event)
	_ = daily.Handler(ctx)
	expectedBal := "350 moedas"
	if commands.IsWeekendFarmEventActive() {
		expectedBal = "600 moedas"
	}
	if len(ctx.MockReplies) == 0 || !strings.Contains(ctx.MockReplies[0], expectedBal) {
		t.Errorf("expected %s after daily, got %v", expectedBal, ctx.MockReplies)
	}
	ctx.MockReplies = nil

	// 3. Second daily today should be blocked
	_ = daily.Handler(ctx)
	if len(ctx.MockReplies) == 0 || !strings.Contains(ctx.MockReplies[0], "já resgatou") {
		t.Errorf("expected daily cooldown notice, got %v", ctx.MockReplies)
	}
	ctx.MockReplies = nil

	// 4. Level command
	_ = level.Handler(ctx)
	if len(ctx.MockReplies) == 0 || !strings.Contains(ctx.MockReplies[0], "Nível: *1*") {
		t.Errorf("expected level 1 profile, got %v", ctx.MockReplies)
	}
	ctx.MockReplies = nil

	// 5. Ranking command
	_ = rank.Handler(ctx)
	if len(ctx.MockReplies) == 0 || !strings.Contains(ctx.MockReplies[0], "TOP 10") {
		t.Errorf("expected ranking reply, got %v", ctx.MockReplies)
	}
	ctx.MockReplies = nil

	// 6. Sorteio mock
	_ = sorteio.Handler(ctx)
	if len(ctx.MockReplies) == 0 || !strings.Contains(ctx.MockReplies[0], "Sorteio Concluído") {
		t.Errorf("expected sorteio mock reply, got %v", ctx.MockReplies)
	}
}

func TestAleatoryPortedCommands(t *testing.T) {
	reg, db, cfg := setupTestEnv(t)

	sender := types.NewJID("5511999999999", types.DefaultUserServer)
	chat := types.NewJID("12036302@g.us", types.GroupServer)

	// 1. Test !patente
	ctxPatente := &commands.Context{
		Command: "patente",
		Sender:  sender,
		Chat:    chat,
		IsGroup: true,
		Storage: db,
		Config:  cfg,
	}
	cmdPatente := reg.Get("patente")
	if cmdPatente == nil {
		t.Fatal("Command patente not registered")
	}
	if err := cmdPatente.Handler(ctxPatente); err != nil {
		t.Fatalf("patente failed: %v", err)
	}
	if len(ctxPatente.MockReplies) == 0 || !strings.Contains(ctxPatente.MockReplies[0], "BANCO CAIPIRINHA") {
		t.Fatalf("Expected hierarchy reply, got: %v", ctxPatente.MockReplies)
	}

	// 2. Test !minerar
	ctxMinerar := &commands.Context{
		Command: "minerar",
		Sender:  sender,
		Chat:    chat,
		IsGroup: true,
		Storage: db,
		Config:  cfg,
	}
	cmdMinerar := reg.Get("minerar")
	if cmdMinerar == nil {
		t.Fatal("Command minerar not registered")
	}
	if err := cmdMinerar.Handler(ctxMinerar); err != nil {
		t.Fatalf("minerar failed: %v", err)
	}
	if len(ctxMinerar.MockReplies) == 0 || !strings.Contains(ctxMinerar.MockReplies[0], "MINERAÇÃO CAIPIRINHA") {
		t.Fatalf("Expected mining reply, got: %v", ctxMinerar.MockReplies)
	}

	// 3. Test !ship
	ctxShip := &commands.Context{
		Command: "ship",
		Sender:  sender,
		Chat:    chat,
		Args:    []string{"Alice", "Bob"},
		IsGroup: true,
		Storage: db,
		Config:  cfg,
	}
	cmdShip := reg.Get("ship")
	if err := cmdShip.Handler(ctxShip); err != nil {
		t.Fatalf("ship failed: %v", err)
	}
	if len(ctxShip.MockReplies) == 0 || !strings.Contains(ctxShip.MockReplies[0], "MEDIDOR DE AMOR") {
		t.Fatalf("Expected ship reply, got: %v", ctxShip.MockReplies)
	}

	// 4. Test !gado
	ctxGado := &commands.Context{
		Command: "gado",
		Sender:  sender,
		Chat:    chat,
		IsGroup: true,
		Storage: db,
		Config:  cfg,
	}
	cmdGado := reg.Get("gado")
	if err := cmdGado.Handler(ctxGado); err != nil {
		t.Fatalf("gado failed: %v", err)
	}
	if len(ctxGado.MockReplies) == 0 || !strings.Contains(ctxGado.MockReplies[0], "GADÔMETRO") {
		t.Fatalf("Expected gadometro reply, got: %v", ctxGado.MockReplies)
	}

	// 5. Test !conselho
	ctxConselho := &commands.Context{
		Command: "conselho",
		Sender:  sender,
		Chat:    chat,
		Storage: db,
		Config:  cfg,
	}
	cmdConselho := reg.Get("conselho")
	if err := cmdConselho.Handler(ctxConselho); err != nil {
		t.Fatalf("conselho failed: %v", err)
	}
	if len(ctxConselho.MockReplies) == 0 || !strings.Contains(ctxConselho.MockReplies[0], "CONSELHO DA CAIPIRINHA") {
		t.Fatalf("Expected conselho reply, got: %v", ctxConselho.MockReplies)
	}

	// 6. Test Group Notes: !anotar, !nota
	ctxAnotar := &commands.Context{
		Command: "anotar",
		Sender:  sender,
		Chat:    chat,
		Args:    []string{"regras", "1.", "Respeitar", "todos"},
		IsGroup: true,
		Storage: db,
		Config:  cfg,
	}
	if err := reg.Get("anotar").Handler(ctxAnotar); err != nil {
		t.Fatalf("anotar failed: %v", err)
	}

	ctxNota := &commands.Context{
		Command: "nota",
		Sender:  sender,
		Chat:    chat,
		Args:    []string{"regras"},
		IsGroup: true,
		Storage: db,
		Config:  cfg,
	}
	if err := reg.Get("nota").Handler(ctxNota); err != nil {
		t.Fatalf("nota failed: %v", err)
	}
	if len(ctxNota.MockReplies) == 0 || !strings.Contains(ctxNota.MockReplies[0], "Respeitar todos") {
		t.Fatalf("Expected note content, got: %v", ctxNota.MockReplies)
	}

	// 7. Test !anagrama
	ctxAnagrama := &commands.Context{
		Command: "anagrama",
		Sender:  sender,
		Chat:    chat,
		IsGroup: true,
		Storage: db,
		Config:  cfg,
	}
	if err := reg.Get("anagrama").Handler(ctxAnagrama); err != nil {
		t.Fatalf("anagrama failed: %v", err)
	}
	if len(ctxAnagrama.MockReplies) == 0 || !strings.Contains(ctxAnagrama.MockReplies[0], "DESAFIO: ANAGRAMA") {
		t.Fatalf("Expected anagram start, got: %v", ctxAnagrama.MockReplies)
	}

	// 8. Test !forca
	ctxForca := &commands.Context{
		Command: "forca",
		Sender:  sender,
		Chat:    chat,
		IsGroup: true,
		Storage: db,
		Config:  cfg,
	}
	if err := reg.Get("forca").Handler(ctxForca); err != nil {
		t.Fatalf("forca failed: %v", err)
	}
	if len(ctxForca.MockReplies) == 0 || !strings.Contains(ctxForca.MockReplies[0], "JOGO DA FORCA") {
		t.Fatalf("Expected forca start, got: %v", ctxForca.MockReplies)
	}
}









func TestTotagCommand(t *testing.T) {
	reg, _, _ := setupTestEnv(t)
	cmd := reg.Get("totag")
	if cmd == nil {
		t.Fatal("totag command not registered")
	}
	if !cmd.RequireGroup || !cmd.RequireAdmin {
		t.Fatal("totag should require group and admin")
	}
	for _, alias := range []string{"hidetag", "marcarinvisivel", "taginvisivel", "everyone", "mentionall"} {
		if reg.Get(alias) == nil {
		t.Fatalf("alias %s not registered for totag", alias)
		}
	}
}

func TestGetUserPhoneFallback(t *testing.T) {
	ctx := &commands.Context{
		IsGroup: false,
	}
	phoneJID := types.NewJID("556599998888", types.DefaultUserServer)
	if phone := ctx.GetUserPhone(phoneJID); phone != "556599998888" {
		t.Errorf("expected 556599998888, got %s", phone)
	}
}

func TestStickerExifInjection(t *testing.T) {
	minimalWebP := []byte{
		'R', 'I', 'F', 'F',
		16, 0, 0, 0,
		'W', 'E', 'B', 'P',
		'V', 'P', '8', ' ',
		4, 0, 0, 0,
		0, 0, 0, 0,
	}

	if commands.HasExif(minimalWebP) {
		t.Errorf("minimal webp should not have exif initially")
	}

	meta := commands.StickerMetadata{
		Pack:   "Teste Pack",
		Author: "Teste Bot",
	}
	withExif, err := commands.AddExifToWebP(minimalWebP, meta)
	if err != nil {
		t.Fatalf("failed to add exif: %v", err)
	}

	if !commands.HasExif(withExif) {
		t.Errorf("expected webp with exif to return true for HasExif")
	}

	reExif, err := commands.AddExifToWebP(withExif, meta)
	if err != nil {
		t.Fatalf("re-adding exif failed: %v", err)
	}
	if !commands.HasExif(reExif) {
		t.Errorf("expected reExif to still have exif")
	}
}


func TestSetPrefixCommand(t *testing.T) {
	db, err := storage.New(":memory:")
	if err != nil {
		t.Fatalf("failed to open test db: %v", err)
	}
	defer db.Close()

	reg := commands.NewRegistry()
	commands.RegisterAdminCommands(reg)

	groupJID, _ := types.ParseJID("120363025555555555@g.us")
	userJID, _ := types.ParseJID("5511999999999@s.whatsapp.net")

	cfg := &config.Config{
		Prefix: "/",
	}

	cmd := reg.Get("setprefix")
	if cmd == nil {
		t.Fatal("Command setprefix not registered")
	}

	// 1. Initial check (no prefix configured yet)
	ctxShow := &commands.Context{
		Command: "setprefix",
		Chat:    groupJID,
		Sender:  userJID,
		IsGroup: true,
		Storage: db,
		Config:  cfg,
	}
	if err := cmd.Handler(ctxShow); err != nil {
		t.Fatalf("setprefix show failed: %v", err)
	}
	if len(ctxShow.MockReplies) == 0 || !strings.Contains(ctxShow.MockReplies[0], "CONFIGURAÇÃO DE PREFIXO") {
		t.Fatalf("Expected prefix config info, got: %v", ctxShow.MockReplies)
	}

	// 2. Set new prefix to "!"
	ctxSet := &commands.Context{
		Command: "setprefix",
		Args:    []string{"!"},
		Chat:    groupJID,
		Sender:  userJID,
		IsGroup: true,
		Storage: db,
		Config:  cfg,
	}
	if err := cmd.Handler(ctxSet); err != nil {
		t.Fatalf("setprefix set failed: %v", err)
	}
	if len(ctxSet.MockReplies) == 0 || !strings.Contains(ctxSet.MockReplies[0], "travado com sucesso") {
		t.Fatalf("Expected locked prefix reply, got: %v", ctxSet.MockReplies)
	}

	// Check DB
	savedPrefix := db.GetGroupPrefix(groupJID.String())
	if savedPrefix != "!" {
		t.Fatalf("Expected group prefix '!', got '%s'", savedPrefix)
	}

	// 3. Test ctx.GetPrefix()
	ctxGroup := &commands.Context{
		Chat:    groupJID,
		Storage: db,
		Config:  cfg,
		Prefix:  savedPrefix,
	}
	if ctxGroup.GetPrefix() != "!" {
		t.Fatalf("Expected ctx.GetPrefix() to return '!', got '%s'", ctxGroup.GetPrefix())
	}

	// 4. Reset prefix
	ctxReset := &commands.Context{
		Command: "setprefix",
		Args:    []string{"reset"},
		Chat:    groupJID,
		Sender:  userJID,
		IsGroup: true,
		Storage: db,
		Config:  cfg,
	}
	if err := cmd.Handler(ctxReset); err != nil {
		t.Fatalf("setprefix reset failed: %v", err)
	}
	if len(ctxReset.MockReplies) == 0 || !strings.Contains(ctxReset.MockReplies[0], "restaurado com sucesso") {
		t.Fatalf("Expected reset reply, got: %v", ctxReset.MockReplies)
	}

	// Check DB after reset
	savedPrefixAfter := db.GetGroupPrefix(groupJID.String())
	if savedPrefixAfter != "" {
		t.Fatalf("Expected empty group prefix after reset, got '%s'", savedPrefixAfter)
	}
}

func TestOwnerPainelAndCobaltCommands(t *testing.T) {
	reg, db, cfg := setupTestEnv(t)

	// Test Menu hides owner commands
	menuCmd := reg.Get("menu")
	if menuCmd == nil {
		t.Fatal("menu command not found")
	}
	ctxMenu := &commands.Context{
		Registry: reg,
		Storage:  db,
		Config:   cfg,
	}
	if err := menuCmd.Handler(ctxMenu); err != nil {
		t.Fatalf("menu handler failed: %v", err)
	}
	if len(ctxMenu.MockReplies) == 0 {
		t.Fatal("expected menu reply")
	}
	menuText := ctxMenu.MockReplies[0]
	if strings.Contains(strings.ToLower(menuText), "cobalt") || strings.Contains(strings.ToLower(menuText), "painel") {
		t.Errorf("public menu must NOT show owner commands, got: %s", menuText)
	}

	// Test /painel command
	painelCmd := reg.Get("painel")
	if painelCmd == nil {
		t.Fatal("painel command not found")
	}
	if !painelCmd.RequireOwner {
		t.Errorf("painel command must have RequireOwner = true")
	}
	ctxPainel := &commands.Context{
		Registry: reg,
		Storage:  db,
		Config:   cfg,
		IsOwner:  true,
	}
	if err := painelCmd.Handler(ctxPainel); err != nil {
		t.Fatalf("painel handler failed: %v", err)
	}
	if len(ctxPainel.MockReplies) == 0 || !strings.Contains(ctxPainel.MockReplies[0], "PAINEL DO DONO") {
		t.Errorf("unexpected painel reply: %v", ctxPainel.MockReplies)
	}

	// Test /cobalt status command
	cobaltCmd := reg.Get("cobalt")
	if cobaltCmd == nil {
		t.Fatal("cobalt command not found")
	}
	if !cobaltCmd.RequireOwner {
		t.Errorf("cobalt command must have RequireOwner = true")
	}
	ctxCobalt := &commands.Context{
		Registry: reg,
		Storage:  db,
		Config:   cfg,
		IsOwner:  true,
		Args:     []string{"status"},
	}
	if err := cobaltCmd.Handler(ctxCobalt); err != nil {
		t.Fatalf("cobalt status handler failed: %v", err)
	}
	if len(ctxCobalt.MockReplies) == 0 || !strings.Contains(ctxCobalt.MockReplies[0], "POOL DE INSTÂNCIAS COBALT") {
		t.Errorf("unexpected cobalt reply: %v", ctxCobalt.MockReplies)
	}
}


func TestRoubarCommand(t *testing.T) {
	reg, db, cfg := setupTestEnv(t)
	roubarCmd := reg.Get("roubar")
	if roubarCmd == nil {
		t.Fatal("roubar command not registered")
	}

	for _, alias := range []string{"take", "rename", "renomear"} {
		if reg.Get(alias) == nil {
			t.Errorf("alias %s not registered", alias)
		}
	}

	// 1. Without quoted sticker -> should reply with warning
	ctxNoQuoted := &commands.Context{
		Registry: reg,
		Storage:  db,
		Config:   cfg,
		Chat:     types.NewJID("12345", types.DefaultUserServer),
		Sender:   types.NewJID("12345", types.DefaultUserServer),
	}
	if err := roubarCmd.Handler(ctxNoQuoted); err != nil {
		t.Fatalf("handler failed: %v", err)
	}
	if len(ctxNoQuoted.MockReplies) == 0 || !strings.Contains(ctxNoQuoted.MockReplies[0], "Responda a uma figurinha") {
		t.Errorf("expected warning reply, got: %v", ctxNoQuoted.MockReplies)
	}

	// 2. With quoted sticker and custom pack|author
	ctxWithQuoted := &commands.Context{
		Registry: reg,
		Storage:  db,
		Config:   cfg,
		Chat:     types.NewJID("12345", types.DefaultUserServer),
		Sender:   types.NewJID("12345", types.DefaultUserServer),
		Args:     []string{"Meu", "Pack", "|", "Meu", "Autor"},
		Event: &events.Message{
			Info: types.MessageInfo{
				PushName: "TestUser",
			},
			Message: &waE2E.Message{
				ExtendedTextMessage: &waE2E.ExtendedTextMessage{
					ContextInfo: &waE2E.ContextInfo{
						QuotedMessage: &waE2E.Message{
							StickerMessage: &waE2E.StickerMessage{},
						},
					},
				},
			},
		},
	}
	if err := roubarCmd.Handler(ctxWithQuoted); err != nil {
		t.Fatalf("handler with quoted failed: %v", err)
	}
	if len(ctxWithQuoted.MockStickers) == 0 {
		t.Fatalf("expected sticker to be sent")
	}
	resBytes := ctxWithQuoted.MockStickers[0]
	if !commands.HasExif(resBytes) {
		t.Errorf("expected resulting sticker to have EXIF")
	}
	if !strings.Contains(string(resBytes), "Meu Pack") || !strings.Contains(string(resBytes), "Meu Autor") {
		t.Errorf("expected EXIF to contain Meu Pack and Meu Autor")
	}

	// 3. Test alias take without args -> default pack and PushName as author
	takeCmd := reg.Get("take")
	ctxTake := &commands.Context{
		Registry: reg,
		Storage:  db,
		Config:   cfg,
		Chat:     types.NewJID("12345", types.DefaultUserServer),
		Sender:   types.NewJID("12345", types.DefaultUserServer),
		Event: &events.Message{
			Info: types.MessageInfo{
				PushName: "Jojo",
			},
			Message: &waE2E.Message{
				ExtendedTextMessage: &waE2E.ExtendedTextMessage{
					ContextInfo: &waE2E.ContextInfo{
						QuotedMessage: &waE2E.Message{
							StickerMessage: &waE2E.StickerMessage{},
						},
					},
				},
			},
		},
	}
	if err := takeCmd.Handler(ctxTake); err != nil {
		t.Fatalf("take handler failed: %v", err)
	}
	if len(ctxTake.MockStickers) == 0 {
		t.Fatalf("expected sticker to be sent for take")
	}
	takeBytes := ctxTake.MockStickers[0]
	if !strings.Contains(string(takeBytes), "Caipirinha") || strings.Contains(string(takeBytes), "Jojo") {
		t.Errorf("author should NOT be in EXIF when not specified, got: %s", string(takeBytes))
	}
}

func TestADMAndRoletaAndUI(t *testing.T) {
	r := commands.NewRegistry()
	commands.RegisterADMCommand(r)
	commands.RegisterGameCommands(r)

	// 1. Check ADM aliases
	admCmd := r.Get("amigosdemerda")
	if admCmd == nil {
		t.Fatalf("expected amigosdemerda to be registered")
	}
	if r.Get("votar") == nil || r.Get("amigo") == nil || r.Get("adm") == nil {
		t.Errorf("expected aliases 'votar', 'amigo', and 'adm' to be registered for amigosdemerda")
	}

	// 2. Check roleta mapping to cassino and roletarussa to Russian Roulette
	roletaCmd := r.Get("roleta")
	if roletaCmd == nil || roletaCmd.Name != "cassino" {
		t.Fatalf("expected 'roleta' to map to cassino command, got: %v", roletaCmd)
	}

	roletarussaCmd := r.Get("roletarussa")
	if roletarussaCmd == nil || roletarussaCmd.Name != "roletarussa" {
		t.Fatalf("expected 'roletarussa' to map to roletarussa command, got: %v", roletarussaCmd)
	}

	// 3. Check UICardHeader has no box borders
	header := commands.UICardHeader("TEST TITLE", "Sub")
	if strings.Contains(header, "╭──") || strings.Contains(header, "╰──") {
		t.Errorf("expected UICardHeader to not contain box borders, got: %s", header)
	}
}
