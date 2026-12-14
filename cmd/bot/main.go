package main

import (
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"


	"caipirinha/internal/bot"
	"caipirinha/internal/commands"
	"caipirinha/internal/config"
	"caipirinha/internal/logger"
	"caipirinha/internal/storage"
)

const banner = `
  ____      _       _       _       _           
 / ___|__ _(_)_ __ (_)_ __ (_)_ __ | |__   __ _ 
| |   / _` + "`" + ` | | '_ \| | '_ \| | '_ \| '_ \ / _` + "`" + ` |
| |__| (_| | | |_) | | | | | | | | | | | | (_| |
 \____\__,_|_| .__/|_|_| |_|_|_| |_|_| |_|\__,_|
             |_|                                
   🍹 Caipirinha Bot Core (Go + Whatsmeow)
`

func main() {
	// Synchronize process timezone with Cuiabá/MT (America/Cuiaba, UTC-4)
	if loc, err := time.LoadLocation("America/Cuiaba"); err == nil {
		time.Local = loc
	} else {
		time.Local = time.FixedZone("America/Cuiaba", -4*3600)
	}

	phoneFlag := flag.String("phone", "", "Número de telefone com DDI e DDD para autenticação por código (ex: 5511999999999)")
	flag.Parse()

	fmt.Print(banner)
	_ = logger.Init("logs")

	cfg := config.Load()
	if *phoneFlag != "" {
		cfg.PairPhone = *phoneFlag
	}

	logger.Info("Inicializando %s (Prefixo: '%s', DB: '%s')...", cfg.BotName, cfg.Prefix, cfg.DBPath)

	db, err := storage.New(cfg.DBPath)
	if err != nil {
		log.Fatalf("[FATAL] Erro ao conectar ao banco SQLite: %v", err)
	}
	defer db.Close()

	// Register commands
	registry := commands.NewRegistry()
	commands.RegisterUtilCommands(registry)
	commands.RegisterAdminCommands(registry)
	commands.RegisterStickerCommands(registry)
	commands.RegisterGameCommands(registry)
	commands.RegisterExtraGameCommands(registry)
	commands.RegisterADMCommand(registry)
	commands.RegisterMediaDLCommands(registry)
	commands.RegisterExtraUtilCommands(registry)
	commands.RegisterChatCommands(registry)
	commands.RegisterMemeCommands(registry)
	commands.RegisterTicTacToeCommands(registry)
	commands.RegisterTTPCommands(registry)
	commands.RegisterEconomyCommands(registry)
	commands.RegisterSocialCommands(registry)
	commands.RegisterSocialActionCommands(registry)
	commands.RegisterRPGGameCommands(registry)
	commands.RegisterBrazilUtilCommands(registry)
	commands.RegisterOwnerCobaltCommands(registry)
	commands.RegisterCookiesCommand(registry)
	commands.RegisterActivityCommands(registry)
	commands.RegisterGamblingPvPCommands(registry)
	commands.RegisterShopAuraCommands(registry)
	commands.RegisterEventsAndPickaxeCommands(registry)
	commands.RegisterRPGExpansionCommands(registry)
	commands.RegisterRaceSeasonChangelogCommands(registry)
	commands.RegisterAntiFarmCommands(registry)
	commands.StartSeasonRolloverLoop(db)
	commands.StartBankTaxLoop(db)
	log.Printf("[INFO] %d comandos registrados com sucesso.", len(registry.All()))

	// Initialize WhatsApp client
	client, err := bot.InitClient(cfg, db)
	if err != nil {
		log.Fatalf("[FATAL] Erro ao instanciar cliente Whatsmeow: %v", err)
	}

	// Register Event Dispatcher
	handler := bot.NewHandler(client, registry, db, cfg)
	handler.Register()

	// Connect and handle QR code / Pair Code

	err = bot.Start(client, cfg.PairPhone)
	if err != nil {
		log.Fatalf("[FATAL] Erro ao iniciar cliente: %v", err)
	}



	// Wait for graceful shutdown
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, os.Interrupt, syscall.SIGTERM)
	<-sigChan

	log.Println("[INFO] Encerrando Caipirinha Bot graciosamente...")
	client.Disconnect()
	log.Println("[INFO] Desconectado. Até logo!")
}
