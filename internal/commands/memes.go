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

func applyImageFilter(inputData []byte, filter string, asSticker bool) ([]byte, error) {
	tmpDir := os.TempDir()
	randSuffix := fmt.Sprintf("%d", time.Now().UnixNano())
	inPath := filepath.Join(tmpDir, fmt.Sprintf("caipi_meme_in_%s.tmp", randSuffix))
	outExt := "jpg"
	if asSticker {
		outExt = "webp"
	}
	outPath := filepath.Join(tmpDir, fmt.Sprintf("caipi_meme_out_%s.%s", randSuffix, outExt))

	if err := os.WriteFile(inPath, inputData, 0600); err != nil {
		return nil, fmt.Errorf("failed to write input file: %w", err)
	}
	defer os.Remove(inPath)
	defer os.Remove(outPath)

	ctxFF, cancelFF := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancelFF()

	var cmd *exec.Cmd
	if asSticker {
		vf := fmt.Sprintf("%s,scale=512:512:force_original_aspect_ratio=decrease,fps=15,pad=512:512:(ow-iw)/2:(oh-ih)/2:color=0x00000000", filter)
		cmd = exec.CommandContext(ctxFF,
			"ffmpeg", "-y",
			"-i", inPath,
			"-vf", vf,
			"-c:v", "libwebp",
			"-lossless", "0",
			"-compression_level", "6",
			"-q:v", "70",
			"-loop", "0",
			"-an",
			"-vsync", "0",
			outPath,
		)
	} else {
		cmd = exec.CommandContext(ctxFF,
			"ffmpeg", "-y",
			"-i", inPath,
			"-vf", filter,
			"-q:v", "2",
			outPath,
		)
	}

	out, err := cmd.CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("ffmpeg error: %v (%s)", err, string(out))
	}

	return os.ReadFile(outPath)
}

func handleMediaFilter(ctx *Context, filterName, vf string) error {
	var mediaMsg whatsmeow.DownloadableMessage
	if ctx.Event != nil && ctx.Event.Message != nil {
		if ctx.Event.Message.GetImageMessage() != nil {
			mediaMsg = ctx.Event.Message.GetImageMessage()
		} else if ctx.Event.Message.GetStickerMessage() != nil {
			mediaMsg = ctx.Event.Message.GetStickerMessage()
		}
	}

	if mediaMsg == nil {
		quoted := ctx.GetQuotedMessage()
		if quoted != nil {
			if quoted.GetImageMessage() != nil {
				mediaMsg = quoted.GetImageMessage()
			} else if quoted.GetStickerMessage() != nil {
				mediaMsg = quoted.GetStickerMessage()
			}
		}
	}

	if mediaMsg == nil {
		return ctx.ReplyQuoted(fmt.Sprintf("⚠️ Envie uma imagem com a legenda `%s%s` ou responda a uma imagem/figurinha com `%s%s`.\nAdicione `-s` se desejar como figurinha.", ctx.Config.Prefix, filterName, ctx.Config.Prefix, filterName))
	}

	asSticker := false
	for _, arg := range ctx.Args {
		if arg == "-s" || arg == "-fig" || arg == "--sticker" {
			asSticker = true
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
		return ctx.ReplyQuoted(fmt.Sprintf("❌ Erro ao baixar imagem: %v", err))
	}

	resBytes, err := applyImageFilter(mediaBytes, vf, asSticker)
	if err != nil {
		return ctx.ReplyQuoted(fmt.Sprintf("❌ Erro ao aplicar filtro %s: %v", filterName, err))
	}

	if asSticker {
		err = ctx.SendSticker(resBytes)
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
