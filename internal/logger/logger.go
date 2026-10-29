package logger

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

// ANSI Color Codes
const (
	Reset       = "\033[0m"
	Bold        = "\033[1m"
	Dim         = "\033[2m"
	Red         = "\033[31m"
	Green       = "\033[32m"
	Yellow      = "\033[33m"
	Blue        = "\033[34m"
	Magenta     = "\033[35m"
	Cyan        = "\033[36m"
	White       = "\033[37m"
	BrightCyan  = "\033[96m"
	BrightGreen = "\033[92m"
	BrightYellow= "\033[93m"
	BrightRed   = "\033[91m"
	BrightBlue  = "\033[94m"
)

var (
	logFile    *os.File
	logMu      sync.Mutex
	logDir     = "logs"
	stripRegex = regexp.MustCompile(`\x1b\[[0-9;]*[a-zA-Z]`)
)

func Init(dir string) error {
	logMu.Lock()
	defer logMu.Unlock()

	if dir != "" {
		logDir = dir
	}
	if err := os.MkdirAll(logDir, 0755); err != nil {
		return err
	}

	dateStr := time.Now().Format("2006-01-02")
	filePath := filepath.Join(logDir, fmt.Sprintf("caipirinha-%s.log", dateStr))
	f, err := os.OpenFile(filePath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0644)
	if err != nil {
		return err
	}
	logFile = f
	return nil
}

func writeOutput(colorText string) {
	logMu.Lock()
	defer logMu.Unlock()

	fmt.Println(colorText)

	if logFile != nil {
		plain := stripRegex.ReplaceAllString(colorText, "")
		_, _ = logFile.WriteString(plain + "\n")
	}
}

type MessageLogInfo struct {
	IsCmd        bool
	Command      string
	TextPreview  string
	SenderName   string
	SenderNumber string
	ChatName     string
	ChatID       string
	IsGroup      bool
	IsAdmin      bool
	IsOwner      bool
	HasMedia     bool
	MediaType    string
	Level        int
	XP           int
	ProcDuration time.Duration
}

func LogMessage(info MessageLogInfo) {
	timeStr := time.Now().Format("02/01/2006 15:04:05")

	titleType := "MENSAGEM"
	boxColor := Cyan
	titleColor := BrightCyan
	if info.IsCmd {
		titleType = fmt.Sprintf("COMANDO ~ !%s", strings.ToUpper(info.Command))
		boxColor = BrightGreen
		titleColor = Green
	} else if info.HasMedia {
		titleType = fmt.Sprintf("MÍDIA ~ %s", strings.ToUpper(info.MediaType))
		boxColor = BrightYellow
		titleColor = Yellow
	}

	var flags []string
	if info.IsCmd {
		flags = append(flags, "isCmd")
	}
	if info.IsGroup {
		flags = append(flags, "isGroup")
	}
	if info.IsAdmin {
		flags = append(flags, "isAdmin")
	}
	if info.IsOwner {
		flags = append(flags, "isOwner")
	}
	if info.HasMedia {
		flags = append(flags, fmt.Sprintf("media:%s", info.MediaType))
	}

	flagStr := strings.Join(flags, ", ")
	if flagStr == "" {
		flagStr = "none"
	}

	preview := info.TextPreview
	if len(preview) > 50 {
		preview = preview[:47] + "..."
	}
	if preview == "" && info.HasMedia {
		preview = fmt.Sprintf("[%s]", info.MediaType)
	}

	chatLabel := info.ChatName
	if chatLabel == "" {
		if info.IsGroup {
			chatLabel = "Grupo"
		} else {
			chatLabel = "Privado"
		}
	}

	durStr := ""
	if info.ProcDuration > 0 {
		durStr = fmt.Sprintf(" (%v)", info.ProcDuration.Round(time.Millisecond))
	}

	// Iris-style terminal border box
	border := "────────────────────────────────────────────────────────"
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("%s│%s%s\n", boxColor, border, Reset))
	sb.WriteString(fmt.Sprintf("%s│> %s%s: %s%s%s\n", boxColor, titleColor, titleType, Bold, preview, Reset))
	sb.WriteString(fmt.Sprintf("%s│> DATA%s: %s%s%s\n", boxColor, Reset, Dim, timeStr+durStr, Reset))
	if info.SenderName != "" {
		sb.WriteString(fmt.Sprintf("%s│> USUÁRIO%s: %s%s%s (%s)\n", boxColor, Reset, BrightYellow, info.SenderName, Reset, info.SenderNumber))
	} else {
		sb.WriteString(fmt.Sprintf("%s│> USUÁRIO%s: %s%s%s\n", boxColor, Reset, BrightYellow, info.SenderNumber, Reset))
	}
	sb.WriteString(fmt.Sprintf("%s│> LOCAL%s: %s%s%s (%s)\n", boxColor, Reset, Magenta, chatLabel, Reset, info.ChatID))
	if info.Level > 0 || info.XP > 0 {
		sb.WriteString(fmt.Sprintf("%s│> RPG%s: Nível %s%d%s (XP: %d)\n", boxColor, Reset, BrightGreen, info.Level, Reset, info.XP))
	}
	sb.WriteString(fmt.Sprintf("%s│> FLAGS%s: %s%s%s\n", boxColor, Reset, White, flagStr, Reset))
	sb.WriteString(fmt.Sprintf("%s│%s%s", boxColor, border, Reset))

	writeOutput(sb.String())
}

func Info(format string, a ...interface{}) {
	msg := fmt.Sprintf(format, a...)
	timeStr := time.Now().Format("15:04:05")
	writeOutput(fmt.Sprintf("%s[%s]%s %s[INFO]%s %s", Dim, timeStr, Reset, BrightCyan, Reset, msg))
}

func Success(format string, a ...interface{}) {
	msg := fmt.Sprintf(format, a...)
	timeStr := time.Now().Format("15:04:05")
	writeOutput(fmt.Sprintf("%s[%s]%s %s[SUCCESS]%s %s", Dim, timeStr, Reset, BrightGreen, Reset, msg))
}

func Warn(format string, a ...interface{}) {
	msg := fmt.Sprintf(format, a...)
	timeStr := time.Now().Format("15:04:05")
	writeOutput(fmt.Sprintf("%s[%s]%s %s[WARN]%s %s", Dim, timeStr, Reset, BrightYellow, Reset, msg))
}

func Error(format string, a ...interface{}) {
	msg := fmt.Sprintf(format, a...)
	timeStr := time.Now().Format("15:04:05")
	writeOutput(fmt.Sprintf("%s[%s]%s %s[ERROR]%s %s", Dim, timeStr, Reset, BrightRed, Reset, msg))
}
