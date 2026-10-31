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

func wrapTTPText(text string, maxCharsPerLine int) (string, int) {
	words := strings.Fields(text)
	if len(words) == 0 {
		return text, 1
	}
	var lines []string
	currentLine := words[0]
	for _, word := range words[1:] {
		if len([]rune(currentLine))+1+len([]rune(word)) <= maxCharsPerLine {
			currentLine += " " + word
		} else {
			lines = append(lines, currentLine)
			currentLine = word
		}
	}
	lines = append(lines, currentLine)
	return strings.Join(lines, "\n"), len(lines)
}

func generateTTP(text string, strokeColor, textColor, bgColor string) ([]byte, error) {
	fontFile := getSystemFont()
	if fontFile == "" {
		return nil, fmt.Errorf("no suitable system font found")
	}

	tmpDir := os.TempDir()
	randSuffix := fmt.Sprintf("%d", time.Now().UnixNano())
	txtPath := filepath.Join(tmpDir, fmt.Sprintf("caipi_ttp_%s.txt", randSuffix))
	outPath := filepath.Join(tmpDir, fmt.Sprintf("caipi_ttp_%s.webp", randSuffix))
	defer os.Remove(txtPath)
	defer os.Remove(outPath)

	wrappedText, lineCount := wrapTTPText(text, 20)
	if err := os.WriteFile(txtPath, []byte(wrappedText), 0644); err != nil {
		return nil, fmt.Errorf("failed to write ttp text: %w", err)
	}

	fontSize := 50
	if lineCount == 2 {
		fontSize = 44
	} else if lineCount == 3 {
		fontSize = 36
	} else if lineCount >= 4 {
		fontSize = 28
	}

	if strokeColor == "" {
		strokeColor = "black"
	}
	if textColor == "" {
		textColor = "white"
	}
	if bgColor == "" || strings.EqualFold(bgColor, "transparent") {
		bgColor = "black@0.0"
	}

	vf := fmt.Sprintf("drawtext=fontfile=%s:textfile='%s':bordercolor=%s:borderw=6:fontsize=%d:x=(w-text_w)/2:y=(h-text_h)/2:fontcolor=%s",
		fontFile, txtPath, strokeColor, fontSize, textColor)
	cmd := exec.Command(
		"ffmpeg", "-y",
		"-f", "lavfi",
		"-i", fmt.Sprintf("color=c=%s:s=512x512:d=1,format=rgba", bgColor),
		"-vf", vf,
		"-vframes", "1",
		"-c:v", "libwebp",
		"-lossless", "1",
		"-an",
		outPath,
	)

	out, err := cmd.CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("ffmpeg ttp error: %v (%s)", err, string(out))
	}

	return os.ReadFile(outPath)
}

func generateATTP(text string) ([]byte, error) {
	fontFile := getSystemFont()
	if fontFile == "" {
		return nil, fmt.Errorf("no suitable system font found")
	}

	tmpDir := os.TempDir()
	randSuffix := fmt.Sprintf("%d", time.Now().UnixNano())
	txtPath := filepath.Join(tmpDir, fmt.Sprintf("caipi_attp_%s.txt", randSuffix))
	outPath := filepath.Join(tmpDir, fmt.Sprintf("caipi_attp_%s.webp", randSuffix))
	defer os.Remove(txtPath)
	defer os.Remove(outPath)

	wrappedText, lineCount := wrapTTPText(text, 20)
	if err := os.WriteFile(txtPath, []byte(wrappedText), 0644); err != nil {
		return nil, fmt.Errorf("failed to write attp text: %w", err)
	}

	fontSize := 50
	if lineCount == 2 {
		fontSize = 44
	} else if lineCount == 3 {
		fontSize = 36
	} else if lineCount >= 4 {
		fontSize = 28
	}

	vf := fmt.Sprintf("drawtext=fontfile=%s:textfile='%s':bordercolor=black:borderw=6:fontsize=%d:x=(w-text_w)/2:y=(h-text_h)/2:fontcolor=red,hue=h='720*t':s=1",
		fontFile, txtPath, fontSize)
	cmd := exec.Command(
		"ffmpeg", "-y",
		"-f", "lavfi",
		"-i", "color=c=black@0.0:s=512x512:d=1.2:r=10,format=rgba",
		"-vf", vf,
		"-c:v", "libwebp",
		"-lossless", "0",
		"-q:v", "70",
		"-loop", "0",
		"-an",
		outPath,
	)

	out, err := cmd.CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("ffmpeg attp error: %v (%s)", err, string(out))
	}

	return os.ReadFile(outPath)
}

func RegisterTTPCommands(r *Registry) {
	// TTP - Static Text to Sticker (compatível com parâmetros estilo Iris: texto | cor_borda | cor_texto | cor_fundo)
	r.Register(&Command{
		Name:        "ttp",
		Aliases:     []string{"texto", "txtfig"},
		Description: "Converte texto em figurinha (suporta: texto | borda | texto_cor | fundo)",
		Category:    "Figurinhas & Texto",
		Handler: func(ctx *Context) error {
			text := ctx.Body
			if text == "" && len(ctx.Args) > 0 {
				text = strings.Join(ctx.Args, " ")
			}
			if text == "" {
				return ctx.ReplyQuoted(fmt.Sprintf("⚠️ Digite o texto para criar a figurinha.\nExemplo: `%sttp Olá Grupo!` ou `%sttp Olá | red | yellow`", ctx.Config.Prefix, ctx.Config.Prefix))
			}
			if len(text) > 100 {
				return ctx.ReplyQuoted("⚠️ Texto muito longo! Limite de até 100 caracteres.")
			}

			_ = ctx.React("🎨")
			if ctx.Client == nil {
				return ctx.SendSticker([]byte("mock_ttp_sticker"))
			}

			parts := strings.Split(text, "|")
			rawText := strings.TrimSpace(parts[0])
			if rawText == "" {
				rawText = text
			}
			strokeColor := "black"
			textColor := "white"
			bgColor := "transparent"
			if len(parts) > 1 && strings.TrimSpace(parts[1]) != "" {
				strokeColor = strings.TrimSpace(parts[1])
			}
			if len(parts) > 2 && strings.TrimSpace(parts[2]) != "" {
				textColor = strings.TrimSpace(parts[2])
			}
			if len(parts) > 3 && strings.TrimSpace(parts[3]) != "" {
				bgColor = strings.TrimSpace(parts[3])
			}

			stickerBytes, err := generateTTP(rawText, strokeColor, textColor, bgColor)
			if err != nil {
				return ctx.ReplyQuoted(fmt.Sprintf("❌ Erro ao criar figurinha de texto: %v", err))
			}

			err = ctx.SendSticker(stickerBytes, false)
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
		Aliases:     []string{"atexto", "atxtfig", "ttg", "tta", "text2gif"},
		Description: "Converte texto em uma figurinha animada colorida (arco-íris piscante)",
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
				return ctx.SendSticker([]byte("mock_attp_sticker"), true)
			}

			stickerBytes, err := generateATTP(text)
			if err != nil {
				return ctx.ReplyQuoted(fmt.Sprintf("❌ Erro ao criar figurinha animada: %v", err))
			}

			err = ctx.SendSticker(stickerBytes, true)
			if err != nil {
				return ctx.ReplyQuoted(fmt.Sprintf("❌ Erro ao enviar figurinha animada: %v", err))
			}
			_ = ctx.React("✨")
			return nil
		},
	})
}
