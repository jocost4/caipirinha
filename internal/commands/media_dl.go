package commands

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

func getYTDLPCookiesArg() []string {
	if path := os.Getenv("YTDLP_COOKIES"); path != "" {
		if _, err := os.Stat(path); err == nil {
			return []string{"--cookies", path}
		}
	}
	if _, err := os.Stat("cookies.txt"); err == nil {
		return []string{"--cookies", "cookies.txt"}
	}
	return nil
}

func downloadAudioYTDLP(queryOrURL string) ([]byte, string, error) {
	tmpDir := os.TempDir()
	randSuffix := fmt.Sprintf("%d", time.Now().UnixNano())
	outTemplate := filepath.Join(tmpDir, fmt.Sprintf("caipi_audio_%s.%%(ext)s", randSuffix))

	searchArg := queryOrURL
	if !strings.HasPrefix(queryOrURL, "http://") && !strings.HasPrefix(queryOrURL, "https://") {
		searchArg = fmt.Sprintf("ytsearch1:%s", queryOrURL)
	}

	args := []string{
		"--extract-audio",
		"--audio-format", "mp3",
		"--audio-quality", "5",
		"--max-filesize", "25M",
		"--no-playlist",
	}
	if cArgs := getYTDLPCookiesArg(); len(cArgs) > 0 {
		args = append(args, cArgs...)
	}
	args = append(args, "-o", outTemplate, searchArg)

	cmd := exec.Command("yt-dlp", args...)

	out, err := cmd.CombinedOutput()
	if err != nil {
		return nil, "", fmt.Errorf("yt-dlp error: %v (%s)", err, string(out))
	}

	actualPath := filepath.Join(tmpDir, fmt.Sprintf("caipi_audio_%s.mp3", randSuffix))
	data, err := os.ReadFile(actualPath)
	if err != nil {
		return nil, "", fmt.Errorf("failed to read downloaded audio: %w", err)
	}
	defer os.Remove(actualPath)

	return data, "audio/mpeg", nil
}

func downloadVideoYTDLP(queryOrURL string) ([]byte, string, error) {
	tmpDir := os.TempDir()
	randSuffix := fmt.Sprintf("%d", time.Now().UnixNano())
	outTemplate := filepath.Join(tmpDir, fmt.Sprintf("caipi_video_%s.%%(ext)s", randSuffix))

	searchArg := queryOrURL
	if !strings.HasPrefix(queryOrURL, "http://") && !strings.HasPrefix(queryOrURL, "https://") {
		searchArg = fmt.Sprintf("ytsearch1:%s", queryOrURL)
	}

	args := []string{
		"-f", "bestvideo[height<=720][ext=mp4]+bestaudio[ext=m4a]/best[ext=mp4]/best",
		"--max-filesize", "35M",
		"--no-playlist",
	}
	if cArgs := getYTDLPCookiesArg(); len(cArgs) > 0 {
		args = append(args, cArgs...)
	}
	args = append(args, "-o", outTemplate, searchArg)

	cmd := exec.Command("yt-dlp", args...)

	out, err := cmd.CombinedOutput()
	if err != nil {
		return nil, "", fmt.Errorf("yt-dlp error: %v (%s)", err, string(out))
	}

	actualPath := filepath.Join(tmpDir, fmt.Sprintf("caipi_video_%s.mp4", randSuffix))
	data, err := os.ReadFile(actualPath)
	if err != nil {
		return nil, "", fmt.Errorf("failed to read downloaded video: %w", err)
	}
	defer os.Remove(actualPath)

	return data, "video/mp4", nil
}

func RegisterMediaDLCommands(r *Registry) {
	// Download de Áudio / Música (Play)
	r.Register(&Command{
		Name:        "play",
		Aliases:     []string{"ytmp3", "audio", "downaudio", "musica"},
		Description: "Baixa e envia áudio do YouTube por busca ou link direto",
		Category:    "Mídia",
		Handler: func(ctx *Context) error {
			if len(ctx.Args) == 0 && ctx.Body == "" {
				return ctx.ReplyQuoted(fmt.Sprintf("⚠️ Informe o nome da música ou link do YouTube.\nExemplo: `%splay Alok Hear Me Now`", ctx.Config.Prefix))
			}

			query := ctx.Body
			if query == "" {
				query = strings.Join(ctx.Args, " ")
			}

			_ = ctx.React("⏳")
			_ = ctx.ReplyQuoted(fmt.Sprintf("🎵 Buscando e baixando áudio para: *%s*...", query))

			audioBytes, mime, err := downloadAudioYTDLP(query)
			if err != nil {
				return ctx.ReplyQuoted(fmt.Sprintf("❌ Erro ao baixar áudio: %v", err))
			}

			err = ctx.SendAudio(audioBytes, mime, false)
			if err != nil {
				return ctx.ReplyQuoted(fmt.Sprintf("❌ Erro ao enviar áudio no WhatsApp: %v", err))
			}

			_ = ctx.React("🎧")
			return nil
		},
	})

	// Download de Vídeo
	r.Register(&Command{
		Name:        "video",
		Aliases:     []string{"ytmp4", "downvideo", "youtube"},
		Description: "Baixa e envia vídeo do YouTube / redes sociais por link ou busca",
		Category:    "Mídia",
		Handler: func(ctx *Context) error {
			if len(ctx.Args) == 0 && ctx.Body == "" {
				return ctx.ReplyQuoted(fmt.Sprintf("⚠️ Informe o nome do vídeo ou link.\nExemplo: `%svideo trailer gta 6`", ctx.Config.Prefix))
			}

			query := ctx.Body
			if query == "" {
				query = strings.Join(ctx.Args, " ")
			}

			_ = ctx.React("⏳")
			_ = ctx.ReplyQuoted(fmt.Sprintf("🎬 Buscando e baixando vídeo para: *%s*...", query))

			videoBytes, mime, err := downloadVideoYTDLP(query)
			if err != nil {
				return ctx.ReplyQuoted(fmt.Sprintf("❌ Erro ao baixar vídeo: %v", err))
			}

			err = ctx.SendVideo(videoBytes, mime, "", false)
			if err != nil {
				return ctx.ReplyQuoted(fmt.Sprintf("❌ Erro ao enviar vídeo no WhatsApp: %v", err))
			}

			_ = ctx.React("🍿")
			return nil
		},
	})
}
