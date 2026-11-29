package commands

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/proto/waE2E"
)

func applyImageFilter(inputData []byte, filter string, asSticker bool) ([]byte, bool, error) {
	mediaSemaphore <- struct{}{}
	defer func() { <-mediaSemaphore }()

	tmpDir := os.TempDir()
	randSuffix := fmt.Sprintf("%d", time.Now().UnixNano())
	isAnimWebP := len(inputData) >= 12 && string(inputData[0:4]) == "RIFF" && string(inputData[8:12]) == "WEBP" && bytes.Contains(inputData, []byte("ANIM"))

	inExt := "tmp"
	if isAnimWebP {
		inExt = "webp"
	}
	inPath := filepath.Join(tmpDir, fmt.Sprintf("caipi_meme_in_%s.%s", randSuffix, inExt))
	outExt := "jpg"
	if asSticker {
		outExt = "webp"
	}
	outPath := filepath.Join(tmpDir, fmt.Sprintf("caipi_meme_out_%s.%s", randSuffix, outExt))

	if err := os.WriteFile(inPath, inputData, 0600); err != nil {
		return nil, false, fmt.Errorf("failed to write input file: %w", err)
	}
	defer os.Remove(inPath)
	defer os.Remove(outPath)

	ctxFF, cancelFF := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancelFF()

	// FFmpeg native demuxer does not support animated WebP (ANIM/ANMF chunks).
	// Decode via ImageMagick convert first so all filters work on animated stickers.
	ffInput := inPath
	if isAnimWebP {
		if asSticker {
			midPath := filepath.Join(tmpDir, fmt.Sprintf("caipi_meme_mid_%s.gif", randSuffix))
			defer os.Remove(midPath)
			cmdConv := exec.CommandContext(ctxFF, "convert", inPath, midPath)
			if outConv, errConv := cmdConv.CombinedOutput(); errConv != nil {
				fmt.Printf("[MEME_FILTER] ImageMagick gif convert failed: %v (%s)\n", errConv, string(outConv))
				return nil, false, fmt.Errorf("falha ao decodificar figurinha animada")
			}
			ffInput = midPath
		} else {
			midPath := filepath.Join(tmpDir, fmt.Sprintf("caipi_meme_mid_%s.png", randSuffix))
			defer os.Remove(midPath)
			cmdConv := exec.CommandContext(ctxFF, "convert", fmt.Sprintf("%s[0]", inPath), midPath)
			if outConv, errConv := cmdConv.CombinedOutput(); errConv != nil {
				fmt.Printf("[MEME_FILTER] ImageMagick png convert failed: %v (%s)\n", errConv, string(outConv))
				return nil, false, fmt.Errorf("falha ao extrair frame da figurinha")
			}
			ffInput = midPath
		}
	}

	var cmd *exec.Cmd
	if asSticker {
		vf := fmt.Sprintf("%s,scale=512:512:force_original_aspect_ratio=decrease,pad=512:512:(ow-iw)/2:(oh-ih)/2:color=0x00000000,format=rgba,setsar=1", filter)
		if isAnimWebP {
			vf = fmt.Sprintf("fps=12,%s", vf)
			cmd = exec.CommandContext(ctxFF,
				"ffmpeg", "-y",
				"-t", "10",
				"-i", ffInput,
				"-fs", "490K",
				"-vf", vf,
				"-c:v", "libwebp",
				"-lossless", "0",
				"-compression_level", "1",
				"-qscale", "35",
				"-loop", "0",
				"-an",
				"-vsync", "0",
				outPath,
			)
		} else {
			cmd = exec.CommandContext(ctxFF,
				"ffmpeg", "-y",
				"-i", ffInput,
				"-vf", vf,
				"-c:v", "libwebp",
				"-lossless", "0",
				"-compression_level", "2",
				"-q:v", "75",
				"-loop", "0",
				"-an",
				"-vsync", "0",
				outPath,
			)
		}
	} else {
		cmd = exec.CommandContext(ctxFF,
			"ffmpeg", "-y",
			"-i", ffInput,
			"-vf", filter,
			"-vframes", "1",
			"-q:v", "2",
			outPath,
		)
	}

	out, err := cmd.CombinedOutput()
	if err != nil {
		fmt.Printf("[MEME_FILTER] ffmpeg error: %v (%s)\n", err, string(out))
		return nil, false, fmt.Errorf("não foi possível processar esta mídia com o filtro")
	}

	resBytes, err := os.ReadFile(outPath)
	if err != nil {
		return nil, false, fmt.Errorf("failed to read output file: %w", err)
	}
	return resBytes, isAnimWebP && asSticker, nil
}

func handleMediaFilter(ctx *Context, filterName, vf string) error {
	var mediaMsg whatsmeow.DownloadableMessage
	var isInputSticker bool
	if ctx.Event != nil && ctx.Event.Message != nil {
		direct := UnwrapMessage(ctx.Event.Message)
		if direct != nil {
			if direct.GetImageMessage() != nil {
				mediaMsg = direct.GetImageMessage()
			} else if direct.GetStickerMessage() != nil {
				mediaMsg = direct.GetStickerMessage()
				isInputSticker = true
			}
		}
	}

	if mediaMsg == nil {
		quoted := ctx.GetQuotedMessage()
		if quoted != nil {
			if quoted.GetImageMessage() != nil {
				mediaMsg = quoted.GetImageMessage()
			} else if quoted.GetStickerMessage() != nil {
				mediaMsg = quoted.GetStickerMessage()
				isInputSticker = true
			}
		}
	}

	if mediaMsg == nil || len(mediaMsg.GetDirectPath()) == 0 {
		if qID := ctx.GetQuotedStanzaID(); qID != "" {
			if cached, ok := GetCachedMedia(qID); ok {
				switch m := cached.(type) {
				case *waE2E.ImageMessage:
					mediaMsg = m
				case *waE2E.StickerMessage:
					mediaMsg = m
					isInputSticker = true
				}
			}
		}
	}

	if mediaMsg == nil {
		return ctx.ReplyQuoted(fmt.Sprintf("⚠️ Envie uma imagem com a legenda `%s%s` ou responda a uma imagem/figurinha com `%s%s`.\nAdicione `-s` se desejar como figurinha.", ctx.Config.Prefix, filterName, ctx.Config.Prefix, filterName))
	}

	asSticker := isInputSticker
	for _, arg := range ctx.Args {
		if arg == "-s" || arg == "-fig" || arg == "--sticker" {
			asSticker = true
			break
		}
		if arg == "-img" || arg == "-foto" {
			asSticker = false
			break
		}
	}

	_ = ctx.React("⏳")

	if ctx.Client == nil {
		if asSticker {
			return ctx.SendSticker([]byte("mock_filtered_sticker"))
		}
		return ctx.SendImage([]byte("mock_filtered_image"), "image/jpeg", ctx.FormatCaption(fmt.Sprintf("✨ Filtro *%s* aplicado com sucesso!", filterName)))
	}

	mediaBytes, err := ctx.Client.Download(context.Background(), mediaMsg)
	if err != nil {
		return ctx.ReplyQuoted(fmt.Sprintf("❌ Erro ao baixar mídia: %v", err))
	}

	resBytes, isAnimOut, err := applyImageFilter(mediaBytes, vf, asSticker)
	if err != nil {
		return ctx.ReplyQuoted(fmt.Sprintf("❌ Erro ao aplicar filtro *%s*: %v", filterName, err))
	}

	if asSticker {
		err = ctx.SendSticker(resBytes, isAnimOut)
	} else {
		err = ctx.SendImageQuoted(resBytes, "image/jpeg", ctx.FormatCaption(fmt.Sprintf("✨ Filtro *%s* aplicado com sucesso!", filterName)))
	}
	if err != nil {
		return ctx.ReplyQuoted(fmt.Sprintf("❌ Erro ao enviar resultado: %v", err))
	}
	_ = ctx.React("✨")
	return nil
}

func RegisterMemeCommands(r *Registry) {
	filters := []struct {
		Name        string
		Aliases     []string
		Description string
		VF          string
	}{
		{
			Name:        "invert",
			Aliases:     []string{"inverter", "negativo"},
			Description: "Inverte as cores da imagem",
			VF:          "negate",
		},
		{
			Name:        "grayscale",
			Aliases:     []string{"cinza", "pb", "grey"},
			Description: "Transforma a imagem em preto e branco / escala de cinza",
			VF:          "hue=s=0",
		},
		{
			Name:        "blur",
			Aliases:     []string{"desfocar", "borrar"},
			Description: "Aplica efeito de desfoque na imagem",
			VF:          "boxblur=10:5",
		},
		{
			Name:        "sepia",
			Aliases:     []string{"envelhecer"},
			Description: "Aplica filtro vintage de tom sépia na imagem",
			VF:          "colorchannelmixer=.393:.769:.189:0:.349:.686:.168:0:.272:.534:.131",
		},
		{
			Name:        "flip",
			Aliases:     []string{"espelhar", "mirror"},
			Description: "Inverte a imagem horizontalmente no espelho",
			VF:          "hflip",
		},
		{
			Name:        "vflip",
			Aliases:     []string{"girar180", "pontacabeca"},
			Description: "Inverte a imagem de ponta-cabeça",
			VF:          "vflip",
		},
		{
			Name:        "pixelate",
			Aliases:     []string{"pixel", "8bit"},
			Description: "Transforma a imagem em estilo pixel art / retrô 8-bit",
			VF:          "scale=iw/12:ih/12,scale=iw*12:ih*12:flags=neighbor",
		},
		{
			Name:        "edge",
			Aliases:     []string{"bordas", "esboco", "sketch"},
			Description: "Destaca o contorno e bordas da imagem em estilo esboço",
			VF:          "edgedetect=low=0.1:high=0.4",
		},
	}

	for _, f := range filters {
		curFilter := f
		r.Register(&Command{
			Name:        curFilter.Name,
			Aliases:     curFilter.Aliases,
			Description: curFilter.Description,
			Category:    "Memes & Imagens",
			Handler: func(ctx *Context) error {
				return handleMediaFilter(ctx, curFilter.Name, curFilter.VF)
			},
		})
	}
}
