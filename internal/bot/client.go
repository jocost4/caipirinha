package bot

import (
	"context"
	"fmt"
	"os"
	"strings"

	"caipirinha/internal/config"
	"caipirinha/internal/storage"

	"github.com/mdp/qrterminal/v3"
	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/proto/waCompanionReg"
	"go.mau.fi/whatsmeow/store"
	"go.mau.fi/whatsmeow/store/sqlstore"
	waLog "go.mau.fi/whatsmeow/util/log"
	_ "github.com/mattn/go-sqlite3"
)

type Bot struct {
	Client   *whatsmeow.Client
	Handler  *Handler
	Storage  *storage.DB
	Config   *config.Config
}

func InitClient(cfg *config.Config, db *storage.DB) (*whatsmeow.Client, error) {
	// Spoof oficial: Google Chrome no Linux em vez de 'whatsmeow' desconhecido
	store.SetOSInfo("Linux", [3]uint32{6, 5, 0})
	store.DeviceProps.PlatformType = waCompanionReg.DeviceProps_CHROME.Enum()

	dbLog := waLog.Stdout("Database", "WARN", true)
	dsn := fmt.Sprintf("file:%s?_foreign_keys=on&_journal_mode=WAL&_busy_timeout=5000", cfg.DBPath)
	container, err := sqlstore.New(context.Background(), "sqlite3", dsn, dbLog)
	if err != nil {
		return nil, fmt.Errorf("failed to open session store: %w", err)
	}

	deviceStore, err := container.GetFirstDevice(context.Background())
	if err != nil {
		return nil, fmt.Errorf("failed to get device store: %w", err)
	}

	clientLog := waLog.Stdout("Client", "INFO", true)
	client := whatsmeow.NewClient(deviceStore, clientLog)

	return client, nil
}

func Start(client *whatsmeow.Client, pairPhone string) error {
	if client.Store.ID == nil {
		qrChan, err := client.GetQRChannel(context.Background())
		if err != nil {
			return fmt.Errorf("failed to get QR channel: %w", err)
		}

		err = client.Connect()
		if err != nil {
			return fmt.Errorf("failed to connect: %w", err)
		}

		codeRequested := false

		for evt := range qrChan {
			if evt.Event == "code" {
				if pairPhone != "" {
					if !codeRequested {
						codeRequested = true
						cleanPhone := strings.Map(func(r rune) rune {
							if r >= '0' && r <= '9' {
								return r
							}
							return -1
						}, pairPhone)

						fmt.Printf("\n⏳ Solicitando código de pareamento para o número +%s...\n", cleanPhone)
						code, err := client.PairPhone(context.Background(), cleanPhone, true, whatsmeow.PairClientChrome, "Chrome (Linux)")
						if err != nil {
							fmt.Printf("❌ Erro ao solicitar código de pareamento: %v\n", err)
							fmt.Println("👉 Fallback: escaneie o QR Code abaixo no WhatsApp:")
							qrterminal.GenerateHalfBlock(evt.Code, qrterminal.L, os.Stdout)
						} else {
							fmt.Println("\n================ CÓDIGO DE PAREAMENTO WHATSAPP ================")
							fmt.Printf("📲 DIGITE ESTE CÓDIGO NO SEU WHATSAPP: %s\n", code)
							fmt.Println("👉 No celular: Aparelhos conectados > Conectar um aparelho > Conectar com número de telefone")
							fmt.Println("===============================================================")
						}
					}
				} else {
					fmt.Println("\n================ ESCANEIE O QR CODE NO WHATSAPP ================")
					qrterminal.GenerateHalfBlock(evt.Code, qrterminal.L, os.Stdout)
					fmt.Println("=================================================================")
				}
			} else if evt.Event == "success" {
				fmt.Println("\n✅ Sessão pareada e autenticada com sucesso!")
			} else {
				fmt.Printf("Evento de pareamento: %s\n", evt.Event)
			}
		}
	} else {
		err := client.Connect()
		if err != nil {
			return fmt.Errorf("failed to connect: %w", err)
		}
		fmt.Printf("🚀 Sessão existente restaurada! Conectado como: %s\n", client.Store.ID.String())
	}

	return nil
}
