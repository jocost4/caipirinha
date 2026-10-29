package commands

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

func getSystemFont() string {
	candidates := []string{
		"/usr/share/fonts/truetype/dejavu/DejaVuSans-Bold.ttf",
		"/usr/share/fonts/truetype/liberation/LiberationSans-Bold.ttf",
		"/usr/share/fonts/truetype/freefont/FreeSansBold.ttf",
		"/usr/share/fonts/truetype/ubuntu/Ubuntu-B.ttf",
	}
	for _, f := range candidates {
		if _, err := os.Stat(f); err == nil {
			return f
		}
	}
	return ""
}

func escapeDrawText(text string) string {
	t := strings.ReplaceAll(text, "\\", "\\\\")
	t = strings.ReplaceAll(t, ":", "\\:")
	t = strings.ReplaceAll(t, "'", "\\'")
	t = strings.ReplaceAll(t, "%", "\\%")
	return t
}

func generateTTP(text string, isAnimated bool) ([]byte, error) {
	fontFile := getSystemFont()
	if fontFile == "" {
		return nil, fmt.Errorf("no suitable system font found")
	}

	tmpDir := os.TempDir()
	randSuffix := fmt.Sprintf("%d", time.Now().UnixNano())
	outPath := filepath.Join(tmpDir, fmt.Sprintf("caipi_ttp_%s.webp", randSuffix))
	defer os.Remove(outPath)

	escapedText := escapeDrawText(text)
	fontSize := 50
	if len(text) > 15 {
		fontSize = 36
	}
	if len(text) > 30 {
		fontSize = 28
	}
	if len(text) > 60 {
		fontSize = 22
	}

	var cmd *exec.Cmd
	if isAnimated {
		vf := fmt.Sprintf("drawtext=fontfile=%s:text='%s':bordercolor=black:borderw=5:fontsize=%d:x=(w-text_w)/2:y=(h-text_h)/2:fontcolor=white,hue=h='360*t'",
			fontFile, escapedText, fontSize)
		cmd = exec.Command(
			"ffmpeg", "-y",
			"-f", "lavfi",
			"-i", "color=c=0x00000000:s=512x512:d=1",
			"-r", "8",
			"-vf", vf,
			"-c:v", "libwebp",
			"-loop", "0",
			"-an",
			outPath,
		)
	} else {
		vf := fmt.Sprintf("drawtext=fontfile=%s:text='%s':bordercolor=black:borderw=5:fontsize=%d:x=(w-text_w)/2:y=(h-text_h)/2:fontcolor=white",
			fontFile, escapedText, fontSize)
		cmd = exec.Command(
			"ffmpeg", "-y",
			"-f", "lavfi",
			"-i", "color=c=0x00000000:s=512x512:d=1",
			"-vf", vf,
			"-vframes", "1",
			"-c:v", "libwebp",
			"-lossless", "1",
			"-an",
			outPath,
		)
	}

	out, err := cmd.CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("ffmpeg ttp error: %v (%s)", err, string(out))
	}

	return os.ReadFile(outPath)
}

func RegisterTTPCommands(r *Registry) {
	// TTP - Static Text to Sticker
	r.Register(&Command{
		Name:        "ttp",
		Aliases:     []string{"texto", "txtfig"},
		Description: "Converte texto em uma figurinha de WhatsApp",
		Category:    "Figurinhas & Texto",
		Handler: func(ctx *Context) error {
			text := ctx.Body
			if text == "" && len(ctx.Args) > 0 {
				text = strings.Join(ctx.Args, " ")
			}
			if text == "" {
				return ctx.ReplyQuoted(fmt.Sprintf("⚠️ Digite o texto para criar a figurinha.\nExemplo: `%sttp Olá Grupo!`", ctx.Config.Prefix))
			}
			if len(text) > 100 {
				return ctx.ReplyQuoted("⚠️ Texto muito longo! Limite de até 100 caracteres.")
			}

			_ = ctx.React("🎨")
			if ctx.Client == nil {
				return ctx.SendSticker([]byte("mock_ttp_sticker"))
			}

			stickerBytes, err := generateTTP(text, false)
			if err != nil {
				return ctx.ReplyQuoted(fmt.Sprintf("❌ Erro ao criar figurinha de texto: %v", err))
			}

			err = ctx.SendSticker(stickerBytes)
			if err != nil {
				return ctx.ReplyQuoted(fmt.Sprintf("❌ Erro ao enviar figurinha: %v", err))
			}
			_ = ctx.React("✨")
			return nil
		},
	})

	// ATTP - Animated Rainbow Text to Sticker
	r.Register(&Command{
		Name:        "attp",
		Aliases:     []string{"attp1", "animadotexto"},
		Description: "Converte texto em figurinha animada com efeito arco-íris",
		Category:    "Figurinhas & Texto",
		Handler: func(ctx *Context) error {
			text := ctx.Body
			if text == "" && len(ctx.Args) > 0 {
				text = strings.Join(ctx.Args, " ")
			}
			if text == "" {
				return ctx.ReplyQuoted(fmt.Sprintf("⚠️ Digite o texto para criar a figurinha animada.\nExemplo: `%sattp Bom Dia!`", ctx.Config.Prefix))
			}
			if len(text) > 100 {
				return ctx.ReplyQuoted("⚠️ Texto muito longo! Limite de até 100 caracteres.")
			}

			_ = ctx.React("🌈")
			if ctx.Client == nil {
				return ctx.SendSticker([]byte("mock_attp_sticker"))
			}

			stickerBytes, err := generateTTP(text, true)
			if err != nil {
				return ctx.ReplyQuoted(fmt.Sprintf("❌ Erro ao criar figurinha animada: %v", err))
			}

			err = ctx.SendSticker(stickerBytes)
			if err != nil {
				return ctx.ReplyQuoted(fmt.Sprintf("❌ Erro ao enviar figurinha animada: %v", err))
			}
			_ = ctx.React("✨")
			return nil
		},
	})
}
