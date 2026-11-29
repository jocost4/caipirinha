package commands

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"caipirinha/internal/cobalt"
	"io"
	"net/http"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/proto/waE2E"
)

// mediaSemaphore limits concurrent ffmpeg/conversion processes to prevent CPU/RAM exhaustion on low-spec VPS (1 OCPU)
var mediaSemaphore = make(chan struct{}, 2)


// StickerMetadata defines WhatsApp sticker pack info and author
type StickerMetadata struct {
	Pack     string   `json:"sticker-pack-name"`
	Author   string   `json:"sticker-pack-publisher,omitempty"`
	ID       string   `json:"sticker-pack-id,omitempty"`
	Emojis   []string `json:"emojis,omitempty"`
}

// HasExif checks if a WebP image already contains an EXIF chunk
func HasExif(webpData []byte) bool {
	if len(webpData) < 12 || string(webpData[0:4]) != "RIFF" || string(webpData[8:12]) != "WEBP" {
		return false
	}
	idx := 12
	for idx < len(webpData) {
		if idx+8 > len(webpData) {
			break
		}
		chunkType := string(webpData[idx : idx+4])
		chunkSize := binary.LittleEndian.Uint32(webpData[idx+4 : idx+8])
		if chunkType == "EXIF" {
			return true
		}
		paddedSize := int(chunkSize) + int(chunkSize&1)
		idx += 8 + paddedSize
	}
	return false
}

// AddExifToWebP injects official WhatsApp sticker EXIF metadata into WebP files
func AddExifToWebP(webpData []byte, meta StickerMetadata) ([]byte, error) {
	if len(webpData) < 12 || string(webpData[0:4]) != "RIFF" || string(webpData[8:12]) != "WEBP" {
		return webpData, nil
	}

	if meta.Pack == "" {
		meta.Pack = "Caipirinha"
	}
	if meta.ID == "" {
		meta.ID = fmt.Sprintf("caipirinha-%d", time.Now().Unix())
	}

	jsonBytes, err := json.Marshal(meta)
	if err != nil {
		return webpData, nil
	}

	// Cabeçalho TIFF oficial de metadados de sticker do WhatsApp (Little Endian, Tag 0x5741)
	exifHeader := []byte{
		0x49, 0x49, 0x2A, 0x00, 0x08, 0x00, 0x00, 0x00, 0x01, 0x00,
		0x41, 0x57, 0x07, 0x00, 0x00, 0x00, 0x00, 0x00, 0x16, 0x00, 0x00, 0x00,
	}
	binary.LittleEndian.PutUint32(exifHeader[14:18], uint32(len(jsonBytes)))
	exifPayload := append(exifHeader, jsonBytes...)

	var chunks [][]byte
	idx := 12
	hasVP8X := false
	var vp8xChunk []byte

	for idx < len(webpData) {
		if idx+8 > len(webpData) {
			break
		}
		chunkType := string(webpData[idx : idx+4])
		chunkSize := binary.LittleEndian.Uint32(webpData[idx+4 : idx+8])
		paddedSize := int(chunkSize) + int(chunkSize&1)
		totalChunkLen := 8 + paddedSize
		if idx+totalChunkLen > len(webpData) {
			totalChunkLen = len(webpData) - idx
		}

		if chunkType == "VP8X" {
			hasVP8X = true
			vp8xChunk = make([]byte, totalChunkLen)
			copy(vp8xChunk, webpData[idx:idx+totalChunkLen])
		} else if chunkType == "EXIF" {
			// Substituir chunk EXIF antigo se existir
		} else {
			c := make([]byte, totalChunkLen)
			copy(c, webpData[idx:idx+totalChunkLen])
			chunks = append(chunks, c)
		}
		idx += totalChunkLen
	}

	if !hasVP8X {
		// Constrói chunk VP8X padrão (512x512) para imagens simples (lossy/lossless)
		vp8xChunk = make([]byte, 18)
		copy(vp8xChunk[0:4], []byte("VP8X"))
		binary.LittleEndian.PutUint32(vp8xChunk[4:8], 10)
		vp8xChunk[8] = 0x10 | 0x08 // Alpha + EXIF
		// 512 - 1 = 511 (0x01ff)
		vp8xChunk[12] = 0xff
		vp8xChunk[13] = 0x01
		vp8xChunk[14] = 0x00
		vp8xChunk[15] = 0xff
		vp8xChunk[16] = 0x01
		vp8xChunk[17] = 0x00
	} else if len(vp8xChunk) >= 9 {
		vp8xChunk[8] |= 0x08 // Ativa flag hasEXIF
	}

	exifChunkHeader := make([]byte, 8)
	copy(exifChunkHeader[0:4], []byte("EXIF"))
	binary.LittleEndian.PutUint32(exifChunkHeader[4:8], uint32(len(exifPayload)))

	var exifChunkBuf bytes.Buffer
	exifChunkBuf.Write(exifChunkHeader)
	exifChunkBuf.Write(exifPayload)
	if len(exifPayload)%2 != 0 {
		exifChunkBuf.WriteByte(0x00) // Padding de 1 byte para chunks com tamanho ímpar
	}

	var finalWebP bytes.Buffer
	finalWebP.Write([]byte("RIFF"))
	finalWebP.Write(make([]byte, 4)) // Espaço para tamanho do arquivo
	finalWebP.Write([]byte("WEBP"))
	finalWebP.Write(vp8xChunk)
	for _, c := range chunks {
		finalWebP.Write(c)
	}
	finalWebP.Write(exifChunkBuf.Bytes())

	res := finalWebP.Bytes()
	binary.LittleEndian.PutUint32(res[4:8], uint32(len(res)-8))
	return res, nil
}

// ConvertToWebP converts image/video data into a WebP sticker with clean alpha channel, balanced parameters & WhatsApp EXIF.
func ConvertToWebP(inputData []byte, isAnimated bool, cropMode ...bool) ([]byte, error) {
	isCrop := false
	if len(cropMode) > 0 && cropMode[0] {
		isCrop = true
	}
	return ConvertToWebPWithMeta(inputData, isAnimated, isCrop, StickerMetadata{
		Pack:   "Caipirinha",
		Author: "Caipirinha Bot",
		ID:     fmt.Sprintf("caipirinha-%d", time.Now().Unix()),
	})
}

// ConvertToWebPWithMeta converts image/video data into a WebP sticker with custom EXIF metadata
func ConvertToWebPWithMeta(inputData []byte, isAnimated bool, isCrop bool, meta StickerMetadata) ([]byte, error) {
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

	ctxFF, cancelFF := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancelFF()

	var cmd *exec.Cmd
	if isAnimated {
		var vf string
		if isCrop {
			// Crop mode: corta as sobras e preenche 512x512
			vf = "fps=12,scale=512:512:force_original_aspect_ratio=increase:flags=bilinear,crop=512:512,format=rgba,setsar=1"
		} else {
			// Full mode: preserva vídeo com proporção original, padding transparente perfeito
			vf = "fps=12,scale=512:512:force_original_aspect_ratio=decrease:flags=bilinear,pad=512:512:(ow-iw)/2:(oh-ih)/2:color=0x00000000,format=rgba,setsar=1"
		}

		cmd = exec.CommandContext(ctxFF,
			"ffmpeg", "-y",
			"-t", "10",
			"-i", inPath,
			"-fs", "490K",
			"-vf", vf,
			"-c:v", "libwebp",
			"-lossless", "0",
			"-preset", "default",
			"-compression_level", "1",
			"-qscale", "35",
			"-loop", "0",
			"-an",
			"-vsync", "0",
			outPath,
		)
	} else {
		var vf string
		if isCrop {
			vf = "scale=512:512:force_original_aspect_ratio=increase:flags=bilinear,crop=512:512,format=rgba,setsar=1"
		} else {
			vf = "scale=512:512:force_original_aspect_ratio=decrease:flags=bilinear,pad=512:512:(ow-iw)/2:(oh-ih)/2:color=0x00000000,format=rgba,setsar=1"
		}

		cmd = exec.CommandContext(ctxFF,
			"ffmpeg", "-y",
			"-i", inPath,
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

	out, err := cmd.CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("ffmpeg error: %v (%s)", err, string(out))
	}

	webpBytes, err := os.ReadFile(outPath)
	if err != nil {
		return nil, fmt.Errorf("failed to read output webp: %w", err)
	}

	// Injeta metadados EXIF oficiais do WhatsApp para compatibilidade de encaminhamento e favoritos
	if withExif, err := AddExifToWebP(webpBytes, meta); err == nil {
		return withExif, nil
	}

	return webpBytes, nil
}

func convertWebPToPNG(inputData []byte) ([]byte, error) {
	mediaSemaphore <- struct{}{}
	defer func() { <-mediaSemaphore }()

	tmpDir := os.TempDir()
	randSuffix := fmt.Sprintf("%d", time.Now().UnixNano())
	inPath := filepath.Join(tmpDir, fmt.Sprintf("caipi_in_%s.webp", randSuffix))
	outPath := filepath.Join(tmpDir, fmt.Sprintf("caipi_out_%s.png", randSuffix))

	if err := os.WriteFile(inPath, inputData, 0600); err != nil {
		return nil, fmt.Errorf("failed to write temp input: %w", err)
	}
	defer os.Remove(inPath)
	defer os.Remove(outPath)

	ctxConv, cancelConv := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancelConv()

	// ImageMagick convert handles both static and animated WebP (frame 0)
	cmd := exec.CommandContext(ctxConv, "convert", fmt.Sprintf("%s[0]", inPath), outPath)
	if out, err := cmd.CombinedOutput(); err != nil {
		// Fallback to ffmpeg
		cmdFf := exec.CommandContext(ctxConv, "ffmpeg", "-y", "-i", inPath, "-vframes", "1", outPath)
		if outFf, errFf := cmdFf.CombinedOutput(); errFf != nil {
			return nil, fmt.Errorf("convert error: %v (%s) | ffmpeg error: %v (%s)", err, string(out), errFf, string(outFf))
		}
	}

	return os.ReadFile(outPath)
}

func convertWebPToMP4(inputData []byte) ([]byte, error) {
	mediaSemaphore <- struct{}{}
	defer func() { <-mediaSemaphore }()

	tmpDir := os.TempDir()
	randSuffix := fmt.Sprintf("%d", time.Now().UnixNano())
	inPath := filepath.Join(tmpDir, fmt.Sprintf("caipi_in_%s.webp", randSuffix))
	gifPath := filepath.Join(tmpDir, fmt.Sprintf("caipi_mid_%s.gif", randSuffix))
	outPath := filepath.Join(tmpDir, fmt.Sprintf("caipi_out_%s.mp4", randSuffix))

	if err := os.WriteFile(inPath, inputData, 0600); err != nil {
		return nil, fmt.Errorf("failed to write temp input: %w", err)
	}
	defer os.Remove(inPath)
	defer os.Remove(gifPath)
	defer os.Remove(outPath)

	ctxConv, cancelConv := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancelConv()

	// FFmpeg native demuxer does not support animated WebP (ANIM/ANMF chunks).
	// Convert WebP to GIF first using ImageMagick convert (preserves frame durations),
	// then convert to MP4 with FFmpeg using libx264, yuv420p, even dimensions and faststart.
	cmdConv := exec.CommandContext(ctxConv, "convert", inPath, gifPath)
	if outConv, errConv := cmdConv.CombinedOutput(); errConv != nil {
		// Fallback to direct ffmpeg (works for static or if format differs)
		cmdDirect := exec.CommandContext(ctxConv, "ffmpeg", "-y", "-i", inPath, "-c:v", "libx264", "-pix_fmt", "yuv420p", "-vf", "scale=trunc(iw/2)*2:trunc(ih/2)*2", "-movflags", "+faststart", outPath)
		outDirect, errDirect := cmdDirect.CombinedOutput()
		if errDirect != nil {
			return nil, fmt.Errorf("convert error: %v (%s) | ffmpeg error: %v (%s)", errConv, string(outConv), errDirect, string(outDirect))
		}
		return os.ReadFile(outPath)
	}

	cmd := exec.CommandContext(ctxConv, "ffmpeg", "-y", "-i", gifPath, "-c:v", "libx264", "-pix_fmt", "yuv420p", "-vf", "scale=trunc(iw/2)*2:trunc(ih/2)*2", "-movflags", "+faststart", outPath)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("ffmpeg error: %v (%s)", err, string(out))
	}

	return os.ReadFile(outPath)
}

func isSocialMediaURL(rawURL string) bool {
	lower := strings.ToLower(rawURL)
	socialDomains := []string{
		"youtube.com", "youtu.be",
		"instagram.com", "threads.net",
		"tiktok.com",
		"twitter.com", "x.com",
		"facebook.com", "fb.watch",
		"reddit.com",
		"pinterest.com", "pin.it",
		"twitch.tv", "soundcloud.com",
	}
	for _, domain := range socialDomains {
		if strings.Contains(lower, domain) {
			return true
		}
	}
	return false
}

func downloadMediaForSticker(ctx *Context, targetURL string) ([]byte, bool, error) {
	if isSocialMediaURL(targetURL) {
		data, mime, _, err := downloadVideoAdaptive(ctx, targetURL)
		if err != nil {
			return nil, false, err
		}
		isAnimated := true
		if strings.HasPrefix(mime, "image/") && !strings.Contains(mime, "gif") {
			isAnimated = false
		}
		return data, isAnimated, nil
	}

	client := &http.Client{Timeout: 20 * time.Second}
	req, err := http.NewRequestWithContext(context.Background(), "GET", targetURL, nil)
	if err == nil {
		req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36")
		resp, err := client.Do(req)
		if err == nil {
			defer resp.Body.Close()
			if resp.StatusCode >= 200 && resp.StatusCode < 300 {
				cType := strings.ToLower(resp.Header.Get("Content-Type"))
				if strings.HasPrefix(cType, "image/") || strings.HasPrefix(cType, "video/") {
					data, err := io.ReadAll(io.LimitReader(resp.Body, 25*1024*1024))
					if err == nil && len(data) > 0 {
						isAnimated := strings.HasPrefix(cType, "video/") || strings.Contains(cType, "gif")
						return data, isAnimated, nil
					}
				}
			}
		}
	}

	data, mime, _, err := downloadVideoAdaptive(ctx, targetURL)
	if err != nil {
		return nil, false, err
	}
	isAnimated := true
	if strings.HasPrefix(mime, "image/") && !strings.Contains(mime, "gif") {
		isAnimated = false
	}
	return data, isAnimated, nil
}

func RegisterStickerCommands(r *Registry) {
	stickerHandler := func(ctx *Context, forceNoAudio bool) error {
		var mediaMsg whatsmeow.DownloadableMessage
		isAnimated := false

			// 1. Direct attachment (unwrapped for View-Once, Ephemeral, etc.)
			directMsg := UnwrapMessage(ctx.Event.Message)
			if directMsg != nil {
				if directMsg.GetImageMessage() != nil {
					mediaMsg = directMsg.GetImageMessage()
				} else if directMsg.GetVideoMessage() != nil {
					mediaMsg = directMsg.GetVideoMessage()
					isAnimated = true
				} else if directMsg.GetDocumentMessage() != nil {
					mime := directMsg.GetDocumentMessage().GetMimetype()
					if strings.HasPrefix(mime, "image/") {
						mediaMsg = directMsg.GetDocumentMessage()
					} else if strings.HasPrefix(mime, "video/") {
						mediaMsg = directMsg.GetDocumentMessage()
						isAnimated = true
					}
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

			// 3. Fallback to cached media if DirectPath is missing (e.g. quoted view-once message)
			if mediaMsg == nil || len(mediaMsg.GetDirectPath()) == 0 {
				if qID := ctx.GetQuotedStanzaID(); qID != "" {
					if cached, ok := GetCachedMedia(qID); ok {
						switch m := cached.(type) {
						case *waE2E.ImageMessage:
							mediaMsg = m
							isAnimated = false
						case *waE2E.VideoMessage:
							mediaMsg = m
							isAnimated = true
						case *waE2E.DocumentMessage:
							mime := m.GetMimetype()
							if strings.HasPrefix(mime, "image/") {
								mediaMsg = m
								isAnimated = strings.Contains(mime, "gif")
							} else if strings.HasPrefix(mime, "video/") {
								mediaMsg = m
								isAnimated = true
							}
						}
					}
				}
			}

			isCrop := ctx.Command == "crop" || ctx.Command == "cortar"
			if !isCrop {
				for _, arg := range ctx.Args {
					low := strings.ToLower(strings.TrimPrefix(arg, "-"))
					if low == "crop" || low == "c" || low == "cortar" {
						isCrop = true
						break
					}
				}
			}

			var mediaBytes []byte
			var err error

			if mediaMsg != nil {
				if len(mediaMsg.GetDirectPath()) == 0 {
					return ctx.ReplyQuoted("⚠️ *Mídia de visualização única:* O WhatsApp não permite baixar mídias de visualização única ao *responder/citar*.\n\n💡 *Como criar a figurinha:*\nEnvie a foto de visualização única com a legenda `.s` diretamente nela (sem responder), ou envie como foto normal!")
				}

				_ = ctx.React("⏳")
				mediaBytes, err = ctx.Client.Download(context.Background(), mediaMsg)
				if err != nil {
					if errors.Is(err, whatsmeow.ErrNoURLPresent) || strings.Contains(err.Error(), "no url present") {
						return ctx.ReplyQuoted("⚠️ *Mídia indisponível:* Não foi possível baixar essa mídia (visualização única ou link expirado).\n\n💡 *Dica:* Envie a imagem com a legenda `.s` diretamente nela!")
					}
					return ctx.ReplyQuoted(fmt.Sprintf("❌ Erro ao baixar mídia: %v", err))
				}
			} else {
				var targetURL string
				for _, arg := range ctx.Args {
					cleaned := cobalt.CleanMediaURL(arg)
					if strings.HasPrefix(cleaned, "http://") || strings.HasPrefix(cleaned, "https://") {
						targetURL = cleaned
						break
					}
				}

				if targetURL == "" {
					quoted := ctx.GetQuotedMessage()
					if quoted != nil {
						var qText string
						if quoted.Conversation != nil {
							qText = *quoted.Conversation
						} else if quoted.ExtendedTextMessage != nil && quoted.ExtendedTextMessage.Text != nil {
							qText = *quoted.ExtendedTextMessage.Text
						}
						if qText != "" {
							for _, word := range strings.Fields(qText) {
								cleaned := cobalt.CleanMediaURL(word)
								if strings.HasPrefix(cleaned, "http://") || strings.HasPrefix(cleaned, "https://") {
									targetURL = cleaned
									break
								}
							}
						}
					}
				}

				if targetURL == "" {
					prefix := ctx.Prefix
					if prefix == "" && ctx.Config != nil && ctx.Config.Prefix != "" {
						prefix = ctx.Config.Prefix
					}
					if prefix == "" {
						prefix = "!"
					}
				return ctx.ReplyQuoted(fmt.Sprintf("⚠️ Envie uma imagem/vídeo com a legenda `%s%s`, responda a uma mídia ou envie um link (`%s%s <link>`).\n💡 *Dica:* use `%s%s -crop` para preencher 512x512.", prefix, ctx.Command, prefix, ctx.Command, prefix, ctx.Command))
			}

			_ = ctx.React("⏳")

			mediaBytes, isAnimated, err = downloadMediaForSticker(ctx, targetURL)
			if err != nil {
				return ctx.ReplyQuoted(fmt.Sprintf("❌ Erro ao baixar mídia do link: %v", err))
			}
		}

			meta := StickerMetadata{
				Pack:   "Caipirinha",
				Author: "Caipirinha Bot",
				ID:     fmt.Sprintf("caipirinha-%d", time.Now().Unix()),
			}
			if ctx.Config != nil && ctx.Config.BotName != "" {
				meta.Author = ctx.Config.BotName
			}
			customNamed := false
			for i, arg := range ctx.Args {
				low := strings.ToLower(strings.TrimPrefix(arg, "-"))
				if (low == "custom" || low == "cst") && i+1 < len(ctx.Args) {
					customNamed = true
					parts := strings.Split(ctx.Args[i+1], "|")
					if len(parts) >= 2 {
						meta.Author = strings.TrimSpace(parts[0])
						meta.Pack = strings.TrimSpace(parts[1])
					} else if len(parts) == 1 {
						meta.Author = strings.TrimSpace(parts[0])
					}
				}
			}

			// If not using -custom, accept non-flag arguments as sticker/pack name (e.g. .s NomeDaFigurinha ou .s Pacote | Autor)
			if !customNamed {
				var remaining []string
				for _, arg := range ctx.Args {
					low := strings.ToLower(strings.TrimPrefix(arg, "-"))
					if low == "crop" || low == "c" || low == "cortar" {
						continue
					}
					if cobalt.CleanMediaURL(arg) != "" {
						continue
					}
					remaining = append(remaining, arg)
				}
				if len(remaining) > 0 {
					customText := strings.Join(remaining, " ")
					parts := strings.Split(customText, "|")
					if len(parts) >= 2 {
						meta.Pack = strings.TrimSpace(parts[0])
						meta.Author = strings.TrimSpace(parts[1])
					} else {
						meta.Pack = strings.TrimSpace(parts[0])
					}
				}
			}

			webpBytes, err := ConvertToWebPWithMeta(mediaBytes, isAnimated, isCrop, meta)
			if err != nil {
				return ctx.ReplyQuoted(fmt.Sprintf("❌ Erro ao processar figurinha com ffmpeg: %v", err))
			}

			var audioBytes []byte
			var audioSec uint32

			if !forceNoAudio {
				quoted := ctx.GetQuotedMessage()
				maxAudioSec := 10
				// 1. Quoted Audio
				if quoted != nil && quoted.GetAudioMessage() != nil {
					if audData, errAud := ctx.downloadAudioFromAudioMessage(quoted.GetAudioMessage()); errAud == nil && len(audData) > 0 {
						if convertedAud, sec, errConv := extractAudioFromMedia(audData, maxAudioSec); errConv == nil && len(convertedAud) > 0 {
							audioBytes = convertedAud
							audioSec = sec
						}
					}
				} else if quoted != nil && quoted.GetStickerMessage() != nil && quoted.GetStickerMessage().GetAudioMessage() != nil {
					// 2. Quoted Sound Sticker
					audMsg := quoted.GetStickerMessage().GetAudioMessage()
					if audData, errAud := ctx.downloadAudioFromAudioMessage(audMsg); errAud == nil && len(audData) > 0 {
						audioBytes = audData
						audioSec = audMsg.GetSeconds()
					}
				} else if isAnimated && len(mediaBytes) > 0 {
					// 3. Extract audio from video/GIF (skip static images to avoid wasted ffmpeg spawns)
					if convertedAud, sec, errConv := extractAudioFromMedia(mediaBytes, maxAudioSec); errConv == nil && len(convertedAud) > 0 {
						audioBytes = convertedAud
						audioSec = sec
					}
				}
			}

			if len(audioBytes) > 0 {
				err = ctx.SendAudioSticker(webpBytes, audioBytes, audioSec, isAnimated)
			} else {
				err = ctx.SendSticker(webpBytes, isAnimated)
			}
			if err != nil {
				return ctx.ReplyQuoted(fmt.Sprintf("❌ Erro ao enviar figurinha: %v", err))
			}

			_ = ctx.React("✨")
			return nil
	}

	r.Register(&Command{
		Name:        "sticker",
		Aliases:     []string{"s", "fig", "crop", "cortar"},
		Description: "Converte imagem ou vídeo em figurinha com áudio por padrão (use -crop para preencher)",
		Category:    "Figurinhas & Texto",
		Handler: func(ctx *Context) error {
			return stickerHandler(ctx, false)
		},
	})

	r.Register(&Command{
		Name:        "sa",
		Aliases:     []string{"s-sem-audio", "snoaudio", "snoaud"},
		Description: "Converte imagem ou vídeo em figurinha sem áudio",
		Category:    "Figurinhas & Texto",
		Handler: func(ctx *Context) error {
			return stickerHandler(ctx, true)
		},
	})

	r.Register(&Command{
		Name:        "toimg",
		Aliases:     []string{"toimage", "foto"},
		Description: "Converte uma figurinha em imagem",
		Category:    "Figurinhas & Texto",
		Handler: func(ctx *Context) error {
			quoted := ctx.GetQuotedMessage()
			if quoted == nil || quoted.GetStickerMessage() == nil {
				prefix := ctx.Prefix
				if prefix == "" && ctx.Config != nil && ctx.Config.Prefix != "" {
					prefix = ctx.Config.Prefix
				}
				if prefix == "" {
					prefix = "!"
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

			err = ctx.SendImageQuoted(pngBytes, "image/png", "")
			if err != nil {
				return ctx.ReplyQuoted(fmt.Sprintf("❌ Erro ao enviar imagem: %v", err))
			}

			_ = ctx.React("✨")
			return nil
		},
	})

	r.Register(&Command{
		Name:        "tovideo",
		Aliases:     []string{"tovid", "mp4", "sgif", "togif", "gif"},
		Description: "Converte uma figurinha animada em vídeo MP4",
		Category:    "Figurinhas & Texto",
		Handler: func(ctx *Context) error {
			quoted := ctx.GetQuotedMessage()
			if quoted == nil || quoted.GetStickerMessage() == nil {
				prefix := ctx.Prefix
				if prefix == "" && ctx.Config != nil && ctx.Config.Prefix != "" {
					prefix = ctx.Config.Prefix
				}
				if prefix == "" {
					prefix = "!"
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

			err = ctx.SendVideoQuoted(mp4Bytes, "video/mp4", "", true)
			if err != nil {
				return ctx.ReplyQuoted(fmt.Sprintf("❌ Erro ao enviar vídeo: %v", err))
			}

			_ = ctx.React("✨")
			return nil
		},
	})

	r.Register(&Command{
		Name:        "roubar",
		Aliases:     []string{"take", "rename", "renomear"},
		Description: "Altera o pacote e autor de uma figurinha (renomear/roubar figurinha)",
		Category:    "Figurinhas & Texto",
		Handler: func(ctx *Context) error {
			var stickerMsg whatsmeow.DownloadableMessage
			var rawSticker *waE2E.StickerMessage
			var isAnimated bool

			quoted := ctx.GetQuotedMessage()
			if quoted != nil && quoted.GetStickerMessage() != nil {
				rawSticker = quoted.GetStickerMessage()
				stickerMsg = rawSticker
				isAnimated = rawSticker.GetIsAnimated()
			} else if ctx.Event != nil && ctx.Event.Message != nil && ctx.Event.Message.GetStickerMessage() != nil {
				rawSticker = ctx.Event.Message.GetStickerMessage()
				stickerMsg = rawSticker
				isAnimated = rawSticker.GetIsAnimated()
			}

			// Fallback para cache de mídia caso DirectPath ou Audio estejam ausentes no quoted (WhatsApp remove Audio em QuotedMessage)
			if rawSticker == nil || len(rawSticker.GetDirectPath()) == 0 || rawSticker.GetAudioMessage() == nil {
				if qID := ctx.GetQuotedStanzaID(); qID != "" {
					if cached, ok := GetCachedMedia(qID); ok {
						if stkMsg, ok := cached.(*waE2E.StickerMessage); ok {
							if rawSticker == nil || len(rawSticker.GetDirectPath()) == 0 {
								rawSticker = stkMsg
								stickerMsg = stkMsg
								isAnimated = stkMsg.GetIsAnimated()
							} else if stkMsg.GetAudioMessage() != nil {
								rawSticker = stkMsg
							}
						}
					}
				}
			}

			if stickerMsg == nil {
				ci := ctx.GetContextInfo()
				hasMention := ci != nil && len(ci.GetMentionedJID()) > 0
				// Apenas encaminha para assaltar se o comando digitado for explicitamente "roubar"
				if ctx.Command == "roubar" && ctx.IsGroup && (hasMention || (quoted != nil && quoted.GetStickerMessage() == nil)) {
					if cmd := ctx.Registry.Get("assaltar"); cmd != nil {
						return cmd.Handler(ctx)
					}
				}
				prefix := ctx.Prefix
				if prefix == "" && ctx.Config != nil && ctx.Config.Prefix != "" {
					prefix = ctx.Config.Prefix
				}
				if prefix == "" {
					prefix = "!"
				}
				return ctx.ReplyQuoted(fmt.Sprintf("⚠️ Responda a uma figurinha usando `%s%s [pacote] | [autor]` para renomeá-la.", prefix, ctx.Command))
			}

			_ = ctx.React("⏳")

			var mediaBytes []byte
			if ctx.Client != nil {
				var err error
				mediaBytes, err = ctx.Client.Download(context.Background(), stickerMsg)
				if err != nil {
					return ctx.ReplyQuoted(fmt.Sprintf("❌ Erro ao baixar figurinha: %v", err))
				}
			} else {
				// Mock fallback para testes com minimal WebP
				mediaBytes = []byte{
					'R', 'I', 'F', 'F',
					16, 0, 0, 0,
					'W', 'E', 'B', 'P',
					'V', 'P', '8', ' ',
					4, 0, 0, 0,
					0, 0, 0, 0,
				}
			}

			pack := "Caipirinha"
			author := ""

			rawArgs := strings.TrimSpace(strings.Join(ctx.Args, " "))
			if rawArgs != "" {
				if strings.Contains(rawArgs, "|") {
					parts := strings.SplitN(rawArgs, "|", 2)
					p := strings.TrimSpace(parts[0])
					a := strings.TrimSpace(parts[1])
					if p != "" {
						pack = p
					}
					author = a
				} else {
					pack = rawArgs
					author = ""
				}
			}

			meta := StickerMetadata{
				Pack:   pack,
				Author: author,
				ID:     fmt.Sprintf("caipirinha-%d", time.Now().Unix()),
			}

			webpWithMeta, err := AddExifToWebP(mediaBytes, meta)
			if err != nil {
				return ctx.ReplyQuoted(fmt.Sprintf("❌ Erro ao alterar metadados da figurinha: %v", err))
			}

			if !isAnimated && bytes.Contains(mediaBytes, []byte("ANIM")) {
				isAnimated = true
			}

			var audioBytes []byte
			var audioSec uint32
			if rawSticker != nil && rawSticker.GetAudioMessage() != nil {
				audMsg := rawSticker.GetAudioMessage()
				if audData, errAud := ctx.downloadAudioFromAudioMessage(audMsg); errAud == nil && len(audData) > 0 {
					audioBytes = audData
					audioSec = audMsg.GetSeconds()
				}
			}

			if len(audioBytes) > 0 {
				err = ctx.SendAudioSticker(webpWithMeta, audioBytes, audioSec, isAnimated)
			} else {
				err = ctx.SendSticker(webpWithMeta, isAnimated)
			}
			if err != nil {
				return ctx.ReplyQuoted(fmt.Sprintf("❌ Erro ao enviar figurinha: %v", err))
			}

			_ = ctx.React("✨")
			return nil
		},
	})

	r.Register(&Command{
		Name:         "debugsticker",
		Description:  "Inspeciona metadados protobuf de uma figurinha (owner)",
		Category:     "Sistema",
		RequireOwner: true,
		Handler: func(ctx *Context) error {
			var rawQuoted *waE2E.Message
			if ctx.Event != nil && ctx.Event.Message != nil {
				m := UnwrapMessage(ctx.Event.Message)
				if ext := m.GetExtendedTextMessage(); ext != nil && ext.GetContextInfo() != nil {
					rawQuoted = ext.GetContextInfo().GetQuotedMessage()
				}
			}
			if rawQuoted == nil {
				return ctx.ReplyQuoted("❌ Responda a uma figurinha com /debugsticker")
			}
			hasAudioWrapper := rawQuoted.GetAudioStickerMessage() != nil
			hasTopSticker := rawQuoted.GetStickerMessage() != nil
			unwrapped := UnwrapMessage(rawQuoted)
			stk := unwrapped.GetStickerMessage()
			if stk == nil {
				return ctx.ReplyQuoted(fmt.Sprintf("❌ Não é figurinha (hasAudioWrapper=%v)", hasAudioWrapper))
			}
			var sb strings.Builder
			sb.WriteString("🔍 *Debug Sticker*\n")
			sb.WriteString(fmt.Sprintf("• TopSticker=%v | AudioStickerWrapper=%v\n", hasTopSticker, hasAudioWrapper))
			sb.WriteString(fmt.Sprintf("• Sticker: mime=%q len=%d anim=%v %dx%d ts=%d sentTS=%d ffLen=%d\n",
				stk.GetMimetype(), stk.GetFileLength(), stk.GetIsAnimated(),
				stk.GetWidth(), stk.GetHeight(), stk.GetMediaKeyTimestamp(), stk.GetStickerSentTS(), stk.GetFirstFrameLength()))
			if aud := stk.GetAudioMessage(); aud != nil {
				pttStr := "nil"
				if aud.PTT != nil {
					pttStr = fmt.Sprintf("%v", *aud.PTT)
				}
				sb.WriteString(fmt.Sprintf("• Audio: mime=%q len=%d sec=%d ptt=%s ts=%d wave=%d\n",
					aud.GetMimetype(), aud.GetFileLength(), aud.GetSeconds(), pttStr, aud.GetMediaKeyTimestamp(), len(aud.GetWaveform())))
				if audBytes, err := ctx.downloadAudioFromAudioMessage(aud); err == nil && len(audBytes) > 0 {
					tmpPath := filepath.Join(os.TempDir(), fmt.Sprintf("dbg_aud_%d.bin", time.Now().UnixNano()))
					_ = os.WriteFile(tmpPath, audBytes, 0644)
					defer os.Remove(tmpPath)
					out, _ := exec.Command("ffprobe", "-v", "error", "-show_entries", "stream=codec_name,sample_rate,channels,duration:format=format_name,duration,bit_rate", "-of", "compact=p=0:nk=0", tmpPath).CombinedOutput()
					sb.WriteString(fmt.Sprintf("• Download: %d bytes\n• ffprobe: %s", len(audBytes), strings.TrimSpace(string(out))))
				} else {
					sb.WriteString(fmt.Sprintf("• Download err: %v", err))
				}
			} else {
				sb.WriteString("• Audio: nil")
			}
			report := sb.String()
			fmt.Printf("[DEBUG_STICKER]\n%s\n", report)
			return ctx.ReplyQuoted(report)
		},
	})
}
