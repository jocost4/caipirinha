package commands

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"go.mau.fi/whatsmeow"
)

// mediaSemaphore limits concurrent ffmpeg/conversion processes to prevent CPU/RAM exhaustion on low-spec VPS (1 OCPU)
var mediaSemaphore = make(chan struct{}, 2)

func ConvertToWebP(inputData []byte, isAnimated bool) ([]byte, error) {
	mediaSemaphore <- struct{}{}
	defer func() { <-mediaSemaphore }()

	tmpDir := os.TempDir()
	randSuffix := fmt.Sprintf("%d", time.Now().UnixNano())
	inPath := filepath.Join(tmpDir, fmt.Sprintf("caipi_in_%s.tmp", randSuffix))
	outPath := filepath.Join(tmpDir, fmt.Sprintf("caipi_out_%s.webp", randSuffix))

	if err := os.WriteFile(inPath, inputData, 0600); err != nil {
		return nil, fmt.Errorf("failed to write temp input: %w", err)
	}
	defer os.Remove(inPath)
	defer os.Remove(outPath)

	var cmd *exec.Cmd
	if isAnimated {
		// Convert up to 7 seconds of video/gif to animated WebP, 512x512 square padded
		cmd = exec.Command(
			"ffmpeg", "-y",
			"-t", "7",
			"-i", inPath,
			"-vf", "scale=512:512:force_original_aspect_ratio=decrease,fps=15,pad=512:512:(ow-iw)/2:(oh-ih)/2:color=0x00000000",
			"-c:v", "libwebp",
			"-lossless", "0",
			"-q:v", "40",
			"-loop", "0",
			"-an",
			"-vsync", "0",
			outPath,
		)
	} else {
		// Convert image to WebP sticker 512x512 square padded
		cmd = exec.Command(
			"ffmpeg", "-y",
			"-i", inPath,
			"-vf", "scale=512:512:force_original_aspect_ratio=decrease,fps=15,pad=512:512:(ow-iw)/2:(oh-ih)/2:color=0x00000000",
			"-c:v", "libwebp",
			"-lossless", "0",
			"-compression_level", "6",
			"-q:v", "70",
			"-loop", "0",
			"-an",
			"-vsync", "0",
			outPath,
		)
	}

	out, err := cmd.CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("ffmpeg error: %v (%s)", err, string(out))
	}

	webpBytes, err := os.ReadFile(outPath)
	if err != nil {
		return nil, fmt.Errorf("failed to read output webp: %w", err)
	}

	return webpBytes, nil
}

func convertWebPToPNG(inputData []byte) ([]byte, error) {
	tmpDir := os.TempDir()
	randSuffix := fmt.Sprintf("%d", time.Now().UnixNano())
	inPath := filepath.Join(tmpDir, fmt.Sprintf("caipi_in_%s.webp", randSuffix))
	outPath := filepath.Join(tmpDir, fmt.Sprintf("caipi_out_%s.png", randSuffix))

	if err := os.WriteFile(inPath, inputData, 0600); err != nil {
		return nil, fmt.Errorf("failed to write temp input: %w", err)
	}
	defer os.Remove(inPath)
	defer os.Remove(outPath)

	cmd := exec.Command("ffmpeg", "-y", "-i", inPath, "-vframes", "1", outPath)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("ffmpeg error: %v (%s)", err, string(out))
	}

	return os.ReadFile(outPath)
}

func convertWebPToMP4(inputData []byte) ([]byte, error) {
	mediaSemaphore <- struct{}{}
	defer func() { <-mediaSemaphore }()

	tmpDir := os.TempDir()
	randSuffix := fmt.Sprintf("%d", time.Now().UnixNano())
	inPath := filepath.Join(tmpDir, fmt.Sprintf("caipi_in_%s.webp", randSuffix))
	outPath := filepath.Join(tmpDir, fmt.Sprintf("caipi_out_%s.mp4", randSuffix))

	if err := os.WriteFile(inPath, inputData, 0600); err != nil {
		return nil, fmt.Errorf("failed to write temp input: %w", err)
	}
	defer os.Remove(inPath)
	defer os.Remove(outPath)

	cmd := exec.Command("ffmpeg", "-y", "-i", inPath, "-c:v", "libx264", "-pix_fmt", "yuv420p", "-vf", "scale=trunc(iw/2)*2:trunc(ih/2)*2", "-movflags", "+faststart", outPath)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("ffmpeg error: %v (%s)", err, string(out))
	}

	return os.ReadFile(outPath)
}

func RegisterStickerCommands(r *Registry) {
	r.Register(&Command{
		Name:        "sticker",
		Aliases:     []string{"s", "fig"},
		Description: "Converte imagem ou vídeo (até 7s) em figurinha",
		Category:    "Mídia",
		Handler: func(ctx *Context) error {
			var mediaMsg whatsmeow.DownloadableMessage
			isAnimated := false

			// 1. Direct attachment
			if ctx.Event.Message.GetImageMessage() != nil {
				mediaMsg = ctx.Event.Message.GetImageMessage()
			} else if ctx.Event.Message.GetVideoMessage() != nil {
				mediaMsg = ctx.Event.Message.GetVideoMessage()
				isAnimated = true
			}

			// 2. Quoted attachment
			if mediaMsg == nil {
				quoted := ctx.GetQuotedMessage()
				if quoted != nil {
					if quoted.GetImageMessage() != nil {
						mediaMsg = quoted.GetImageMessage()
					} else if quoted.GetVideoMessage() != nil {
						mediaMsg = quoted.GetVideoMessage()
						isAnimated = true
					}
				}
			}

			if mediaMsg == nil {
				return ctx.ReplyQuoted("⚠️ Envie uma imagem/vídeo com a legenda `!s` ou responda a uma mídia usando `!s`.")
			}

			_ = ctx.React("⏳")

			mediaBytes, err := ctx.Client.Download(context.Background(), mediaMsg)
			if err != nil {
				return ctx.ReplyQuoted(fmt.Sprintf("❌ Erro ao baixar mídia: %v", err))
			}

			webpBytes, err := ConvertToWebP(mediaBytes, isAnimated)
			if err != nil {
				return ctx.ReplyQuoted(fmt.Sprintf("❌ Erro ao processar figurinha com ffmpeg: %v", err))
			}

			err = ctx.SendSticker(webpBytes)
			if err != nil {
				return ctx.ReplyQuoted(fmt.Sprintf("❌ Erro ao enviar figurinha: %v", err))
			}

			_ = ctx.React("✨")
			return nil
		},
	})

	r.Register(&Command{
		Name:        "toimg",
		Aliases:     []string{"toimage", "foto"},
		Description: "Converte uma figurinha em imagem",
		Category:    "Mídia",
		Handler: func(ctx *Context) error {
			quoted := ctx.GetQuotedMessage()
			if quoted == nil || quoted.GetStickerMessage() == nil {
				return ctx.ReplyQuoted("⚠️ Responda a uma figurinha usando `!toimg` para convertê-la em imagem.")
			}

			_ = ctx.React("⏳")

			mediaBytes, err := ctx.Client.Download(context.Background(), quoted.GetStickerMessage())
			if err != nil {
				return ctx.ReplyQuoted(fmt.Sprintf("❌ Erro ao baixar figurinha: %v", err))
			}

			pngBytes, err := convertWebPToPNG(mediaBytes)
			if err != nil {
				return ctx.ReplyQuoted(fmt.Sprintf("❌ Erro ao converter figurinha com ffmpeg: %v", err))
			}

			err = ctx.SendImage(pngBytes, "image/png", "🖼️ Imagem extraída da figurinha")
			if err != nil {
				return ctx.ReplyQuoted(fmt.Sprintf("❌ Erro ao enviar imagem: %v", err))
			}

			_ = ctx.React("✨")
			return nil
		},
	})

	r.Register(&Command{
		Name:        "tovideo",
		Aliases:     []string{"tomp4", "togif"},
		Description: "Converte uma figurinha animada em vídeo MP4 / GIF",
		Category:    "Mídia",
		Handler: func(ctx *Context) error {
			quoted := ctx.GetQuotedMessage()
			if quoted == nil || quoted.GetStickerMessage() == nil {
				return ctx.ReplyQuoted("⚠️ Responda a uma figurinha animada usando `!tovideo` para convertê-la em vídeo.")
			}

			_ = ctx.React("⏳")

			mediaBytes, err := ctx.Client.Download(context.Background(), quoted.GetStickerMessage())
			if err != nil {
				return ctx.ReplyQuoted(fmt.Sprintf("❌ Erro ao baixar figurinha: %v", err))
			}

			mp4Bytes, err := convertWebPToMP4(mediaBytes)
			if err != nil {
				return ctx.ReplyQuoted(fmt.Sprintf("❌ Erro ao converter figurinha para vídeo com ffmpeg: %v", err))
			}

			err = ctx.SendVideo(mp4Bytes, "video/mp4", "🎬 Vídeo extraído da figurinha animada", true)
			if err != nil {
				return ctx.ReplyQuoted(fmt.Sprintf("❌ Erro ao enviar vídeo: %v", err))
			}

			_ = ctx.React("✨")
			return nil
		},
	})
}
