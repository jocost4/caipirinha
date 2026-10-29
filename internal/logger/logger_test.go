package logger_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"caipirinha/internal/logger"
)

func TestLogger(t *testing.T) {
	tmpDir := filepath.Join(os.TempDir(), "caipirinha_test_logs")
	_ = os.RemoveAll(tmpDir)
	defer os.RemoveAll(tmpDir)

	err := logger.Init(tmpDir)
	if err != nil {
		t.Fatalf("failed to init logger: %v", err)
	}

	logger.Info("Teste de inicialização do logger: %s", "OK")
	logger.Success("Operação concluída com sucesso")
	logger.Warn("Alerta de teste")
	logger.Error("Erro de teste")

	logger.LogMessage(logger.MessageLogInfo{
		IsCmd:        true,
		Command:      "menu",
		TextPreview:  "!menu",
		SenderName:   "Joanderson",
		SenderNumber: "556599999999",
		ChatName:     "Dev Group",
		ChatID:       "123456@g.us",
		IsGroup:      true,
		IsAdmin:      true,
		IsOwner:      true,
		Level:        5,
		XP:           250,
		ProcDuration: 15 * time.Millisecond,
	})

	dateStr := time.Now().Format("2006-01-02")
	logFile := filepath.Join(tmpDir, "caipirinha-"+dateStr+".log")
	content, err := os.ReadFile(logFile)
	if err != nil {
		t.Fatalf("expected log file created at %s, got error: %v", logFile, err)
	}

	if len(content) == 0 {
		t.Errorf("log file is empty")
	}
}
