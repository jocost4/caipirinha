package commands

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"go.mau.fi/whatsmeow"
)

// mediaSemaphore limits concurrent ffmpeg/conversion processes to prevent CPU/RAM exhaustion on low-spec VPS (1 OCPU)
var mediaSemaphore = make(chan struct{}, 2)

// ConvertToWebP converts image/video data into a WebP sticker with clean alpha channel & balanced parameters.
func ConvertToWebP(inputData []byte, isAnimated bool, cropMode ...bool) ([]byte, error) {
	mediaSemaphore <- struct{}{}
	defer func() { <-mediaSemaphore }()

	isCrop := false
	if len(cropMode) > 0 && cropMode[0] {
		isCrop = true
	}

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
		var vf string
		if isCrop {
			// Crop mode: corta as sobras e preenche 512x512
			vf = "fps=20,hqdn3d=1.2:1.2:4:4,scale=512:512:force_original_aspect_ratio=increase:flags=lanczos,crop=512:512,format=rgba,setsar=1"
		} else {
			// Full mode: preserva vídeo com proporção original, padding transparente perfeito sem artefatos
			vf = "fps=20,hqdn3d=1.2:1.2:4:4,scale=512:512:force_original_aspect_ratio=decrease:flags=lanczos,pad=512:512:(ow-iw)/2:(oh-ih)/2:color=0x00000000,format=rgba,setsar=1"
		}

		cmd = exec.Command(
			"ffmpeg", "-y",
			"-t", "10",
			"-i", inPath,
			"-fs", "950K",
			"-vf", vf,
			"-c:v", "libwebp",
			"-lossless", "0",
			"-compression_level", "4",
			"-q:v", "50",
			"-alpha_q", "100",
			"-loop", "0",
			"-an",
			"-vsync", "0",
			outPath,
		)
	} else {
		var vf string
		if isCrop {
			vf = "scale=512:512:force_original_aspect_ratio=increase:flags=lanczos,crop=512:512,format=rgba,setsar=1"
		} else {
			vf = "scale=512:512:force_original_aspect_ratio=decrease:flags=lanczos,pad=512:512:(ow-iw)/2:(oh-ih)/2:color=0x00000000,format=rgba,setsar=1"
		}

		cmd = exec.Command(
			"ffmpeg", "-y",
			"-i", inPath,
			"-vf", vf,
			"-c:v", "libwebp",
			"-lossless", "0",
			"-compression_level", "6",
			"-q:v", "75",
			"-alpha_q", "100",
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
		Description: "Converte imagem ou vídeo em figurinha (use -crop para preencher 512x512)",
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
			} else if ctx.Event.Message.GetDocumentMessage() != nil {
				mime := ctx.Event.Message.GetDocumentMessage().GetMimetype()
				if strings.HasPrefix(mime, "image/") {
					mediaMsg = ctx.Event.Message.GetDocumentMessage()
				} else if strings.HasPrefix(mime, "video/") {
					mediaMsg = ctx.Event.Message.GetDocumentMessage()
					isAnimated = true
				}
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
					} else if quoted.GetDocumentMessage() != nil {
						mime := quoted.GetDocumentMessage().GetMimetype()
						if strings.HasPrefix(mime, "image/") {
							mediaMsg = quoted.GetDocumentMessage()
						} else if strings.HasPrefix(mime, "video/") {
							mediaMsg = quoted.GetDocumentMessage()
							isAnimated = true
						}
					}
				}
			}

			if mediaMsg == nil {
				prefix := "!"
				if ctx.Config != nil && ctx.Config.Prefix != "" {
					prefix = ctx.Config.Prefix
				}
				return ctx.ReplyQuoted(fmt.Sprintf("⚠️ Envie uma imagem/vídeo com a legenda `%s%s` ou responda a uma mídia usando `%s%s`.\n💡 *Dica:* use `%s%s -crop` para preencher 512x512.", prefix, ctx.Command, prefix, ctx.Command, prefix, ctx.Command))
			}

			isCrop := false
			for _, arg := range ctx.Args {
				low := strings.ToLower(strings.TrimPrefix(arg, "-"))
				if low == "crop" || low == "c" || low == "cortar" {
					isCrop = true
					break
				}
			}

			_ = ctx.React("⏳")

			mediaBytes, err := ctx.Client.Download(context.Background(), mediaMsg)
			if err != nil {
				return ctx.ReplyQuoted(fmt.Sprintf("❌ Erro ao baixar mídia: %v", err))
			}

			webpBytes, err := ConvertToWebP(mediaBytes, isAnimated, isCrop)
			if err != nil {
				return ctx.ReplyQuoted(fmt.Sprintf("❌ Erro ao processar figurinha com ffmpeg: %v", err))
			}

			err = ctx.SendSticker(webpBytes, isAnimated)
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
				prefix := "!"
				if ctx.Config != nil && ctx.Config.Prefix != "" {
					prefix = ctx.Config.Prefix
				}
				return ctx.ReplyQuoted(fmt.Sprintf("⚠️ Responda a uma figurinha usando `%stoimg` para convertê-la em imagem.", prefix))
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

			err = ctx.SendImage(pngBytes, "image/png", ctx.FormatCaption("🖼️ Imagem extraída da figurinha"))
			if err != nil {
				return ctx.ReplyQuoted(fmt.Sprintf("❌ Erro ao enviar imagem: %v", err))
			}

			_ = ctx.React("✨")
			return nil
		},
	})

	r.Register(&Command{
		Name:        "tovideo",
		Aliases:     []string{"tovid", "mp4"},
		Description: "Converte uma figurinha animada em vídeo MP4",
		Category:    "Mídia",
		Handler: func(ctx *Context) error {
			quoted := ctx.GetQuotedMessage()
			if quoted == nil || quoted.GetStickerMessage() == nil {
				prefix := "!"
				if ctx.Config != nil && ctx.Config.Prefix != "" {
					prefix = ctx.Config.Prefix
				}
				return ctx.ReplyQuoted(fmt.Sprintf("⚠️ Responda a uma figurinha animada usando `%stovideo` para convertê-la em vídeo.", prefix))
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

			err = ctx.SendVideo(mp4Bytes, "video/mp4", ctx.FormatCaption("🎬 Vídeo extraído da figurinha animada"), true)
			if err != nil {
				return ctx.ReplyQuoted(fmt.Sprintf("❌ Erro ao enviar vídeo: %v", err))
			}

			_ = ctx.React("✨")
			return nil
		},
	})
}
