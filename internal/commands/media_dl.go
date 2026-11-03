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
		"--match-filter", "duration <= 900",
		"--no-playlist",
	}
	if cArgs := getYTDLPCookiesArg(); len(cArgs) > 0 {
		args = append(args, cArgs...)
	}
	args = append(args, "-o", outTemplate, searchArg)

	cmd := exec.Command("yt-dlp", args...)

	out, err := cmd.CombinedOutput()
	outStr := string(out)
	lowerOut := strings.ToLower(outStr)

	if strings.Contains(lowerOut, "does not pass filter duration") || strings.Contains(lowerOut, "duration <= 900") {
		return nil, "", fmt.Errorf("⚠️ O áudio ultrapassa o limite de 15 minutos de duração.")
	}

	if strings.Contains(lowerOut, "does not pass filter duration") || strings.Contains(lowerOut, "duration <= 900") {
		return nil, "", fmt.Errorf("⚠️ O vídeo ultrapassa o limite de 15 minutos de duração.")
	}

	if strings.Contains(lowerOut, "sign in to confirm you") ||
		strings.Contains(lowerOut, "confirm you’re not a bot") ||
		strings.Contains(lowerOut, "use --cookies-from-browser or --cookies") {
		return nil, "", fmt.Errorf("⚠️ O YouTube bloqueou temporariamente o download por proteção anti-bot na VPS. É necessário atualizar os cookies de autenticação do YouTube no servidor.")
	}

	if strings.Contains(lowerOut, "private video") || strings.Contains(lowerOut, "this video is private") {
		return nil, "", fmt.Errorf("⚠️ Este vídeo é privado ou requer login e não pode ser acessado.")
	}

	if strings.Contains(lowerOut, "no video could be found") ||
		strings.Contains(lowerOut, "there's no video") ||
		strings.Contains(lowerOut, "no media found") ||
		strings.Contains(lowerOut, "downloading 0 items") {
		return nil, "", fmt.Errorf("⚠️ Nenhum áudio ou vídeo foi encontrado para este link/termo.")
	}

	if err != nil {
		return nil, "", fmt.Errorf("%v (%s)", err, outStr)
	}

	actualPath := filepath.Join(tmpDir, fmt.Sprintf("caipi_audio_%s.mp3", randSuffix))
	if _, statErr := os.Stat(actualPath); os.IsNotExist(statErr) {
		matches, _ := filepath.Glob(filepath.Join(tmpDir, fmt.Sprintf("caipi_audio_%s.*", randSuffix)))
		if len(matches) > 0 {
			actualPath = matches[0]
		} else {
			return nil, "", fmt.Errorf("⚠️ Nenhum áudio foi gerado para este link.")
		}
	}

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
		"--merge-output-format", "mp4",
		"--max-filesize", "35M",
		"--match-filter", "duration <= 900",
		"--no-playlist",
	}
	if cArgs := getYTDLPCookiesArg(); len(cArgs) > 0 {
		args = append(args, cArgs...)
	}
	args = append(args, "-o", outTemplate, searchArg)

	cmd := exec.Command("yt-dlp", args...)

	out, err := cmd.CombinedOutput()
	outStr := string(out)
	lowerOut := strings.ToLower(outStr)

	if strings.Contains(lowerOut, "sign in to confirm you") ||
		strings.Contains(lowerOut, "confirm you’re not a bot") ||
		strings.Contains(lowerOut, "use --cookies-from-browser or --cookies") {
		return nil, "", fmt.Errorf("⚠️ O YouTube bloqueou temporariamente o download por proteção anti-bot na VPS. É necessário atualizar os cookies de autenticação do YouTube no servidor.")
	}

	if strings.Contains(lowerOut, "private video") || strings.Contains(lowerOut, "this video is private") {
		return nil, "", fmt.Errorf("⚠️ Este vídeo é privado ou requer login e não pode ser acessado.")
	}

	if strings.Contains(lowerOut, "no video could be found") ||
		strings.Contains(lowerOut, "there's no video in this") ||
		strings.Contains(lowerOut, "no video found") ||
		strings.Contains(lowerOut, "no media found") ||
		strings.Contains(lowerOut, "downloading 0 items") {
		return nil, "", fmt.Errorf("⚠️ Nenhum vídeo foi encontrado neste link. Verifique se a publicação realmente possui um vídeo.")
	}

	if err != nil {
		return nil, "", fmt.Errorf("%v (%s)", err, outStr)
	}

	actualPath := filepath.Join(tmpDir, fmt.Sprintf("caipi_video_%s.mp4", randSuffix))
	if _, statErr := os.Stat(actualPath); os.IsNotExist(statErr) {
		matches, _ := filepath.Glob(filepath.Join(tmpDir, fmt.Sprintf("caipi_video_%s.*", randSuffix)))
		if len(matches) > 0 {
			actualPath = matches[0]
		} else {
			return nil, "", fmt.Errorf("⚠️ Nenhum vídeo foi encontrado neste link. Verifique se a publicação realmente possui um vídeo.")
		}
	}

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

			audioBytes, mime, err := downloadAudioYTDLP(query)
			if err != nil {
				if strings.HasPrefix(err.Error(), "⚠️") {
					_ = ctx.React("⚠️")
					return ctx.ReplyQuoted(err.Error())
				}
				_ = ctx.React("❌")
				return ctx.ReplyQuoted(fmt.Sprintf("❌ Erro ao baixar áudio: %v", err))
			}

			err = ctx.SendAudioQuoted(audioBytes, mime, false)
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

			videoBytes, mime, err := downloadVideoYTDLP(query)
			if err != nil {
				if strings.HasPrefix(err.Error(), "⚠️") {
					_ = ctx.React("⚠️")
					return ctx.ReplyQuoted(err.Error())
				}
				_ = ctx.React("❌")
				return ctx.ReplyQuoted(fmt.Sprintf("❌ Erro ao baixar vídeo: %v", err))
			}

			err = ctx.SendVideoQuoted(videoBytes, mime, "", false)
			if err != nil {
				return ctx.ReplyQuoted(fmt.Sprintf("❌ Erro ao enviar vídeo no WhatsApp: %v", err))
			}

			_ = ctx.React("🍿")
			return nil
		},
	})
}
