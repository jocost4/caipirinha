package commands

import (
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

func generateTTS(text string, lang string) ([]byte, error) {
	if lang == "" {
		lang = "pt-BR"
	}

	apiURL := fmt.Sprintf("https://translate.google.com/translate_tts?ie=UTF-8&q=%s&tl=%s&client=tw-ob", url.QueryEscape(text), lang)

	req, err := http.NewRequest("GET", apiURL, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to build tts request: %w", err)
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64)")

	client := &http.Client{Timeout: 15 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to request tts: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("google tts returned status %d", resp.StatusCode)
	}

	mp3Bytes, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read tts audio: %w", err)
	}

	// Convert MP3 to WhatsApp Voice Opus OGG
	tmpDir := os.TempDir()
	randSuffix := fmt.Sprintf("%d", time.Now().UnixNano())
	inPath := filepath.Join(tmpDir, fmt.Sprintf("caipi_tts_%s.mp3", randSuffix))
	outPath := filepath.Join(tmpDir, fmt.Sprintf("caipi_tts_%s.ogg", randSuffix))

	if err := os.WriteFile(inPath, mp3Bytes, 0600); err != nil {
		return nil, err
	}
	defer os.Remove(inPath)
	defer os.Remove(outPath)

	cmd := exec.Command("ffmpeg", "-y", "-i", inPath, "-c:a", "libopus", "-b:a", "64k", "-vn", outPath)
	_, err = cmd.CombinedOutput()
	if err != nil {
		// If ffmpeg conversion fails, fallback to raw MP3
		return mp3Bytes, nil
	}

	oggBytes, err := os.ReadFile(outPath)
	if err != nil {
		return mp3Bytes, nil
	}

	return oggBytes, nil
}

func RegisterChatCommands(r *Registry) {
	// TTS - Text to Speech / Falar
	r.Register(&Command{
		Name:        "tts",
		Aliases:     []string{"falar", "speak", "voz"},
		Description: "Converte texto em áudio de voz do WhatsApp",
		Category:    "Chat & Voz",
		Handler: func(ctx *Context) error {
			text := ctx.Body
			if text == "" && len(ctx.Args) > 0 {
				text = strings.Join(ctx.Args, " ")
			}
			if text == "" {
				return ctx.ReplyQuoted(fmt.Sprintf("⚠️ Digite o texto que você deseja que o bot fale.\nExemplo: `%stts Olá, bem-vindo ao grupo!`", ctx.Config.Prefix))
			}

			if len(text) > 300 {
				return ctx.ReplyQuoted("⚠️ Texto muito longo! O limite máximo para voz é de 300 caracteres.")
			}

			_ = ctx.React("🗣️")

			audioBytes, err := generateTTS(text, "pt-BR")
			if err != nil {
				return ctx.ReplyQuoted(fmt.Sprintf("❌ Erro ao sintetizar voz: %v", err))
			}

			err = ctx.SendAudio(audioBytes, "audio/ogg; codecs=opus", true)
			if err != nil {
				return ctx.ReplyQuoted(fmt.Sprintf("❌ Erro ao enviar mensagem de voz: %v", err))
			}

			_ = ctx.React("🎙️")
			return nil
		},
	})
}
