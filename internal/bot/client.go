package bot

import (
	"context"
	"fmt"
	"os"

	"caipirinha/internal/config"
	"caipirinha/internal/storage"

	"github.com/mdp/qrterminal/v3"
	"go.mau.fi/whatsmeow"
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
	dbLog := waLog.Stdout("Database", "WARN", true)
	dsn := fmt.Sprintf("file:%s?_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)", cfg.DBPath)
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

func Start(client *whatsmeow.Client) error {
	if client.Store.ID == nil {
		qrChan, err := client.GetQRChannel(context.Background())
		if err != nil {
			return fmt.Errorf("failed to get QR channel: %w", err)
		}

		err = client.Connect()
		if err != nil {
			return fmt.Errorf("failed to connect: %w", err)
		}

		for evt := range qrChan {
			if evt.Event == "code" {
				fmt.Println("\n================ ESCANEIE O QR CODE NO WHATSAPP ================")
				qrterminal.GenerateHalfBlock(evt.Code, qrterminal.L, os.Stdout)
				fmt.Println("=================================================================")
			} else if evt.Event == "success" {
				fmt.Println("✅ Sessão pareada e autenticada com sucesso!")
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
