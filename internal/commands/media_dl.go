package commands

import (
	"context"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode"

	"caipirinha/internal/cobalt"

	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"google.golang.org/protobuf/proto"
)

var (
	reOGTitle = regexp.MustCompile(`(?i)<meta[^>]+property=["']og:title["'][^>]+content=["']([^"']+)["']`)
	reOGDesc  = regexp.MustCompile(`(?i)<meta[^>]+property=["']og:description["'][^>]+content=["']([^"']+)["']`)
)

func isSpotifyURL(raw string) bool {
	low := strings.ToLower(raw)
	return strings.Contains(low, "open.spotify.com/") || strings.Contains(low, "spotify.link/") || strings.Contains(low, "spotify.com/")
}

func isYouTubeURL(raw string) bool {
	low := strings.ToLower(raw)
	return strings.Contains(low, "youtube.com/") ||
		strings.Contains(low, "youtu.be/") ||
		strings.Contains(low, "music.youtube.com/")
}

func isTikTokURL(raw string) bool {
	low := strings.ToLower(raw)
	return strings.Contains(low, "tiktok.com/") ||
		strings.Contains(low, "vm.tiktok.com/") ||
		strings.Contains(low, "vt.tiktok.com/")
}

func isYouTubeTarget(queryOrURL string) bool {
	if !strings.HasPrefix(queryOrURL, "http://") && !strings.HasPrefix(queryOrURL, "https://") {
		return true // ytsearch1: query
	}
	return isYouTubeURL(queryOrURL)
}

func shouldRetryYTDLPWithoutCookies(lowerOut string) bool {
	triggers := []string{
		"sign in to confirm you",
		"confirm you’re not a bot",
		"confirm you're not a bot",
		"http error 429",
		"http error 403",
		"too many requests",
		"rate limit",
		"use --cookies-from-browser or --cookies",
		"login_required",
		"requested format is not available",
		"no video formats",
		"no suitable formats",
		"only images are available",
		"failed to extract any player response",
	}
	for _, t := range triggers {
		if strings.Contains(lowerOut, t) {
			return true
		}
	}
	return false
}

func isCookieAuthFailure(lowerOut string) bool {
	triggers := []string{
		"empty media response",
		"sign in to confirm you",
		"confirm you’re not a bot",
		"confirm you're not a bot",
		"use --cookies-from-browser or --cookies",
		"login_required",
		"http error 429",
	}
	for _, t := range triggers {
		if strings.Contains(lowerOut, t) {
			return true
		}
	}
	return false
}

var (
	cookieAlertMu       sync.Mutex
	cookieAlertLastSent = make(map[string]time.Time)
	cookieAlertCooldown = 6 * time.Hour
)

func collectCookieAlertRecipients(ctx *Context) []string {
	seen := make(map[string]bool)
	var recipients []string
	addPhone := func(raw string) {
		var digits strings.Builder
		for _, r := range raw {
			if r >= '0' && r <= '9' {
				digits.WriteRune(r)
			}
		}
		d := digits.String()
		if len(d) < 10 || seen[d] {
			return
		}
		seen[d] = true
		recipients = append(recipients, d)
	}
	if ctx != nil && ctx.Config != nil {
		for _, o := range ctx.Config.OwnerNumbers {
			addPhone(o)
		}
	}
	if raw := strings.TrimSpace(os.Getenv("COOKIE_MANAGERS")); raw != "" {
		for _, m := range strings.Split(raw, ",") {
			addPhone(m)
		}
	}
	return recipients
}

// notifyExpiredCookie sends a rate-limited (1x per 6h per platform) DM alert to owners and
// delegated cookie managers when a platform actually rejects cookies/session.
func notifyExpiredCookie(ctx *Context, platform, detail string) {
	if ctx == nil || ctx.Client == nil {
		return
	}
	key := strings.ToLower(strings.TrimSpace(platform))
	if key == "" {
		key = "youtube"
	}

	cookieAlertMu.Lock()
	if last, ok := cookieAlertLastSent[key]; ok && time.Since(last) < cookieAlertCooldown {
		cookieAlertMu.Unlock()
		return
	}
	cookieAlertLastSent[key] = time.Now()
	cookieAlertMu.Unlock()

	recipients := collectCookieAlertRecipients(ctx)
	if len(recipients) == 0 {
		return
	}

	prefix := "."
	if ctx.Config != nil && ctx.Config.Prefix != "" {
		prefix = ctx.Config.Prefix
	}
	msg := fmt.Sprintf(
		"🍪⚠️ *ALERTA DE COOKIES (%s)*\n\n"+
			"O download falhou por sessão expirada ou bloqueio anti-bot mesmo após o fallback automático.\n"+
			"📌 *Motivo:* %s\n\n"+
			"👉 Atualize enviando `%scookies` respondendo ao novo arquivo `cookies.txt`.\n"+
			"_(Próximo alerta desta plataforma em no mínimo 6h)_",
		platform, detail, prefix,
	)

	go func() {
		for _, phone := range recipients {
			sendCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			jid := types.NewJID(phone, types.DefaultUserServer)
			_, err := ctx.Client.SendMessage(sendCtx, jid, &waE2E.Message{
				Conversation: proto.String(msg),
			})
			cancel()
			if err != nil {
				fmt.Printf("[COOKIE_ALERT_ERR] phone=%s err=%v\n", phone, err)
			}
		}
	}()
}

func parseSpotifyOGMetadata(htmlBody string) (title, artist string) {
	if m := reOGTitle.FindStringSubmatch(htmlBody); len(m) >= 2 {
		title = strings.TrimSpace(html.UnescapeString(m[1]))
	}
	if m := reOGDesc.FindStringSubmatch(htmlBody); len(m) >= 2 {
		desc := strings.TrimSpace(html.UnescapeString(m[1]))
		// Format is typically "Artist · Album · Song · Year" or "Artist · Song · Year"
		if parts := strings.Split(desc, "·"); len(parts) > 0 {
			cand := strings.TrimSpace(parts[0])
			if cand != "" && !strings.EqualFold(cand, "Listen to") && !strings.HasPrefix(strings.ToLower(cand), "listen to ") {
				artist = cand
			}
		}
	}
	return title, artist
}

// resolveSpotifyTrackQuery resolves a Spotify track/episode URL (including spotify.link short URLs)
// into a clean "Artist - Title" search query suitable for YouTube lookup.
func resolveSpotifyTrackQuery(rawURL string) (string, error) {
	client := &http.Client{Timeout: 10 * time.Second}

	req, err := http.NewRequest("GET", rawURL, nil)
	if err != nil {
		return "", fmt.Errorf("⚠️ Link do Spotify inválido.")
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36")
	req.Header.Set("Accept-Language", "en-US,en;q=0.9")

	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("⚠️ Não foi possível acessar o link do Spotify no momento.")
	}
	defer resp.Body.Close()

	finalURL := rawURL
	if resp.Request != nil && resp.Request.URL != nil {
		finalURL = resp.Request.URL.String()
	}
	lowFinal := strings.ToLower(finalURL)
	if strings.Contains(lowFinal, "/playlist/") || strings.Contains(lowFinal, "/album/") || strings.Contains(lowFinal, "/artist/") {
		return "", fmt.Errorf("⚠️ Para Spotify, envie o link de uma *música* específica (track), não de uma playlist, álbum ou artista.")
	}

	bodyBytes, _ := io.ReadAll(io.LimitReader(resp.Body, 512*1024))
	title, artist := parseSpotifyOGMetadata(string(bodyBytes))
	if title != "" {
		if artist != "" && !strings.Contains(strings.ToLower(title), strings.ToLower(artist)) {
			return fmt.Sprintf("%s - %s", artist, title), nil
		}
		return title, nil
	}

	// Fallback: official Spotify oEmbed endpoint
	oembedURL := "https://open.spotify.com/oembed?url=" + url.QueryEscape(finalURL)
	oeResp, oeErr := client.Get(oembedURL)
	if oeErr == nil {
		defer oeResp.Body.Close()
		var oe struct {
			Title string `json:"title"`
		}
		if json.NewDecoder(oeResp.Body).Decode(&oe) == nil && strings.TrimSpace(oe.Title) != "" {
			return strings.TrimSpace(oe.Title), nil
		}
	}

	return "", fmt.Errorf("⚠️ Não foi possível identificar a música nesse link do Spotify.")
}

func detectPlatformName(queryOrURL string) string {
	lower := strings.ToLower(queryOrURL)
	if strings.Contains(lower, "instagram.com") {
		return "O Instagram"
	} else if strings.Contains(lower, "tiktok.com") {
		return "O TikTok"
	} else if strings.Contains(lower, "twitter.com") || strings.Contains(lower, "x.com") {
		return "O Twitter/X"
	} else if strings.Contains(lower, "facebook.com") || strings.Contains(lower, "fb.watch") {
		return "O Facebook"
	}
	return "O YouTube"
}

func findCookiesFilePath() string {
	if path := os.Getenv("YTDLP_COOKIES"); path != "" {
		if _, err := os.Stat(path); err == nil {
			return path
		}
	}
	if _, err := os.Stat("cookies.txt"); err == nil {
		return "cookies.txt"
	}
	if _, err := os.Stat("caipirinha/cookies.txt"); err == nil {
		return "caipirinha/cookies.txt"
	}
	return ""
}

// prepareTempCookiesArg copies cookies.txt to an isolated temp file so yt-dlp
// never overwrites, corrupts, or races on the master cookies.txt file.
func prepareTempCookiesArg() (args []string, cleanup func()) {
	src := findCookiesFilePath()
	if src == "" {
		return nil, func() {}
	}
	data, err := os.ReadFile(src)
	if err != nil || len(data) == 0 {
		return nil, func() {}
	}
	tmpPath := filepath.Join(os.TempDir(), fmt.Sprintf("caipi_cookies_%d.txt", time.Now().UnixNano()))
	if err := os.WriteFile(tmpPath, data, 0600); err != nil {
		return []string{"--cookies", src}, func() {}
	}
	return []string{"--cookies", tmpPath}, func() { _ = os.Remove(tmpPath) }
}

func getYTDLPCookiesArg() []string {
	if p := findCookiesFilePath(); p != "" {
		return []string{"--cookies", p}
	}
	return nil
}

func cleanupTempGlob(pattern string) {
	if matches, err := filepath.Glob(pattern); err == nil {
		for _, m := range matches {
			_ = os.Remove(m)
		}
	}
}

func downloadAudioYTDLP(ctx *Context, queryOrURL string) ([]byte, string, error) {
	tmpDir := os.TempDir()
	randSuffix := fmt.Sprintf("%d", time.Now().UnixNano())
	outTemplate := filepath.Join(tmpDir, fmt.Sprintf("caipi_audio_%s.%%(ext)s", randSuffix))
	tmpGlob := filepath.Join(tmpDir, fmt.Sprintf("caipi_audio_%s.*", randSuffix))
	defer cleanupTempGlob(tmpGlob)

	searchArg := queryOrURL
	if !strings.HasPrefix(queryOrURL, "http://") && !strings.HasPrefix(queryOrURL, "https://") {
		searchArg = fmt.Sprintf("ytsearch1:%s", queryOrURL)
	}

	baseArgs := []string{
		"--extract-audio",
		"--audio-format", "mp3",
		"--audio-quality", "5",
		"--max-filesize", "25M",
		"--match-filter", "duration <=? 900",
		"--no-playlist",
	}

	runAttempt := func(useCookies bool, extraArgs ...string) (string, error) {
		args := append([]string{}, baseArgs...)
		if useCookies {
			cArgs, cleanupCookies := prepareTempCookiesArg()
			defer cleanupCookies()
			if len(cArgs) > 0 {
				args = append(args, cArgs...)
			}
		}
		if len(extraArgs) > 0 {
			args = append(args, extraArgs...)
		}
		args = append(args, "-o", outTemplate, searchArg)

		ctxDL, cancelDL := context.WithTimeout(context.Background(), 90*time.Second)
		defer cancelDL()
		cmd := exec.CommandContext(ctxDL, "yt-dlp", args...)
		out, err := cmd.CombinedOutput()
		return string(out), err
	}

	outStr, err := runAttempt(true)
	lowerOut := strings.ToLower(outStr)

	// Smart fallback: for YouTube targets, if cookies triggered bot-check / 403 / format error,
	// retry without cookies using alternative player clients (powered by local PO Token server).
	if err != nil && isYouTubeTarget(queryOrURL) && shouldRetryYTDLPWithoutCookies(lowerOut) {
		fmt.Printf("[YTDLP_AUDIO_FALLBACK] retrying without cookies (android_vr,tv_downgraded,web_safari) for %s\n", queryOrURL)
		cleanupTempGlob(tmpGlob)
		fbOut, fbErr := runAttempt(false, "--extractor-args", "youtube:player_client=android_vr,tv_downgraded,web_safari")
		if fbErr == nil {
			outStr = fbOut
			lowerOut = strings.ToLower(fbOut)
			err = nil
		} else {
			outStr = fbOut
			lowerOut = strings.ToLower(fbOut)
			err = fbErr
		}
	}

	if err != nil {
		if strings.Contains(lowerOut, "does not pass filter") ||
			strings.Contains(lowerOut, "duration <=? 900") ||
			strings.Contains(lowerOut, "duration <= 900") {
			return nil, "", fmt.Errorf("⚠️ O áudio ultrapassa o limite de 15 minutos de duração.")
		}

		if strings.Contains(lowerOut, "larger than max-filesize") || strings.Contains(lowerOut, "max-filesize") {
			return nil, "", fmt.Errorf("⚠️ O áudio excede o limite máximo de tamanho (25MB).")
		}

		if strings.Contains(lowerOut, "sign in to confirm your age") ||
			strings.Contains(lowerOut, "confirm your age") ||
			strings.Contains(lowerOut, "inappropriate for some users") ||
			strings.Contains(lowerOut, "login_required") {
			if strings.Contains(lowerOut, "login_required") {
				notifyExpiredCookie(ctx, strings.TrimPrefix(detectPlatformName(queryOrURL), "O "), "login_required")
			}
			return nil, "", fmt.Errorf("⚠️ Este vídeo requer login ou verificação de idade (18+) no YouTube e não pode ser baixado publicamente.")
		}

		if strings.Contains(lowerOut, "empty media response") {
			notifyExpiredCookie(ctx, strings.TrimPrefix(detectPlatformName(queryOrURL), "O "), "empty media response (sessão expirada)")
			return nil, "", fmt.Errorf("⚠️ O %s exige conta conectada para liberar este vídeo/Reel. Os cookies atuais no bot estão sem a sessão ativa (falta o cookie 'sessionid' do Instagram).", detectPlatformName(queryOrURL))
		}

		if strings.Contains(lowerOut, "sign in to confirm you") ||
			strings.Contains(lowerOut, "confirm you’re not a bot") ||
			strings.Contains(lowerOut, "confirm you're not a bot") ||
			strings.Contains(lowerOut, "http error 429") ||
			strings.Contains(lowerOut, "too many requests") ||
			strings.Contains(lowerOut, "rate limit") ||
			strings.Contains(lowerOut, "use --cookies-from-browser or --cookies") {
			notifyExpiredCookie(ctx, strings.TrimPrefix(detectPlatformName(queryOrURL), "O "), "bloqueio anti-bot / HTTP 429")
			return nil, "", fmt.Errorf("⚠️ %s bloqueou temporariamente o download por proteção anti-bot ou limite de requisições na VPS (HTTP 429). É necessário atualizar os cookies de autenticação no servidor.", detectPlatformName(queryOrURL))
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

		fmt.Printf("[YTDLP_AUDIO_ERR] %v | out=%s\n", err, outStr)
		return nil, "", fmt.Errorf("⚠️ Não foi possível baixar o áudio deste link/termo no momento.")
	}

	actualPath := filepath.Join(tmpDir, fmt.Sprintf("caipi_audio_%s.mp3", randSuffix))
	if _, statErr := os.Stat(actualPath); os.IsNotExist(statErr) {
		matches, _ := filepath.Glob(filepath.Join(tmpDir, fmt.Sprintf("caipi_audio_%s.*", randSuffix)))
		if len(matches) > 0 {
			actualPath = matches[0]
		} else {
			if strings.Contains(lowerOut, "does not pass filter") || strings.Contains(lowerOut, "duration <=? 900") {
				return nil, "", fmt.Errorf("⚠️ O áudio ultrapassa o limite de 15 minutos de duração.")
			}
			if strings.Contains(lowerOut, "larger than max-filesize") {
				return nil, "", fmt.Errorf("⚠️ O áudio excede o limite máximo de tamanho (25MB).")
			}
			return nil, "", fmt.Errorf("⚠️ Nenhum áudio foi gerado para este link.")
		}
	}

	data, err := os.ReadFile(actualPath)
	if err != nil {
		return nil, "", fmt.Errorf("failed to read downloaded audio: %w", err)
	}

	return data, "audio/mpeg", nil
}

func downloadVideoYTDLP(ctx *Context, queryOrURL string) ([]byte, string, error) {
	tmpDir := os.TempDir()
	randSuffix := fmt.Sprintf("%d", time.Now().UnixNano())
	outTemplate := filepath.Join(tmpDir, fmt.Sprintf("caipi_video_%s.%%(ext)s", randSuffix))
	tmpGlob := filepath.Join(tmpDir, fmt.Sprintf("caipi_video_%s.*", randSuffix))
	defer cleanupTempGlob(tmpGlob)

	searchArg := queryOrURL
	if !strings.HasPrefix(queryOrURL, "http://") && !strings.HasPrefix(queryOrURL, "https://") {
		searchArg = fmt.Sprintf("ytsearch1:%s", queryOrURL)
	}

	baseArgs := []string{
		"-f", "bestvideo[height<=720][vcodec^=avc1][ext=mp4]+bestaudio[ext=m4a]/best[vcodec^=avc1][ext=mp4]/best[ext=mp4]/best",
		"--merge-output-format", "mp4",
		"--max-filesize", "25M",
		"--match-filter", "duration <=? 900",
		"--no-playlist",
	}

	runAttempt := func(useCookies bool, extraArgs ...string) (string, error) {
		args := append([]string{}, baseArgs...)
		if useCookies {
			cArgs, cleanupCookies := prepareTempCookiesArg()
			defer cleanupCookies()
			if len(cArgs) > 0 {
				args = append(args, cArgs...)
			}
		}
		if len(extraArgs) > 0 {
			args = append(args, extraArgs...)
		}
		args = append(args, "-o", outTemplate, searchArg)

		ctxDL, cancelDL := context.WithTimeout(context.Background(), 90*time.Second)
		defer cancelDL()
		cmd := exec.CommandContext(ctxDL, "yt-dlp", args...)
		out, err := cmd.CombinedOutput()
		return string(out), err
	}

	outStr, err := runAttempt(true)
	lowerOut := strings.ToLower(outStr)

	if err != nil && isYouTubeTarget(queryOrURL) && shouldRetryYTDLPWithoutCookies(lowerOut) {
		fmt.Printf("[YTDLP_VIDEO_FALLBACK] retrying without cookies (android_vr,tv_downgraded,web_safari) for %s\n", queryOrURL)
		cleanupTempGlob(tmpGlob)
		fbOut, fbErr := runAttempt(false, "--extractor-args", "youtube:player_client=android_vr,tv_downgraded,web_safari")
		if fbErr == nil {
			outStr = fbOut
			lowerOut = strings.ToLower(fbOut)
			err = nil
		} else {
			outStr = fbOut
			lowerOut = strings.ToLower(fbOut)
			err = fbErr
		}
	}

	if err != nil {
		if strings.Contains(lowerOut, "does not pass filter") ||
			strings.Contains(lowerOut, "duration <=? 900") ||
			strings.Contains(lowerOut, "duration <= 900") {
			return nil, "", fmt.Errorf("⚠️ O vídeo ultrapassa o limite de 15 minutos de duração.")
		}

		if strings.Contains(lowerOut, "larger than max-filesize") || strings.Contains(lowerOut, "max-filesize") {
			return nil, "", fmt.Errorf("⚠️ O vídeo excede o tamanho máximo permitido (25MB).")
		}

		if strings.Contains(lowerOut, "sign in to confirm your age") ||
			strings.Contains(lowerOut, "confirm your age") ||
			strings.Contains(lowerOut, "inappropriate for some users") ||
			strings.Contains(lowerOut, "login_required") {
			if strings.Contains(lowerOut, "login_required") {
				notifyExpiredCookie(ctx, strings.TrimPrefix(detectPlatformName(queryOrURL), "O "), "login_required")
			}
			return nil, "", fmt.Errorf("⚠️ Este vídeo requer login ou verificação de idade (18+) no YouTube e não pode ser baixado publicamente.")
		}

		if strings.Contains(lowerOut, "empty media response") {
			notifyExpiredCookie(ctx, strings.TrimPrefix(detectPlatformName(queryOrURL), "O "), "empty media response (sessão expirada)")
			return nil, "", fmt.Errorf("⚠️ O %s exige conta conectada para liberar este vídeo/Reel. Os cookies atuais no bot estão sem a sessão ativa (falta o cookie 'sessionid' do Instagram).", detectPlatformName(queryOrURL))
		}

		if strings.Contains(lowerOut, "sign in to confirm you") ||
			strings.Contains(lowerOut, "confirm you’re not a bot") ||
			strings.Contains(lowerOut, "confirm you're not a bot") ||
			strings.Contains(lowerOut, "http error 429") ||
			strings.Contains(lowerOut, "too many requests") ||
			strings.Contains(lowerOut, "rate limit") ||
			strings.Contains(lowerOut, "use --cookies-from-browser or --cookies") {
			notifyExpiredCookie(ctx, strings.TrimPrefix(detectPlatformName(queryOrURL), "O "), "bloqueio anti-bot / HTTP 429")
			return nil, "", fmt.Errorf("⚠️ %s bloqueou temporariamente o download por proteção anti-bot ou limite de requisições na VPS (HTTP 429). É necessário atualizar os cookies de autenticação no servidor.", detectPlatformName(queryOrURL))
		}

		if strings.Contains(lowerOut, "private video") || strings.Contains(lowerOut, "this video is private") {
			return nil, "", fmt.Errorf("⚠️ Este vídeo é privado ou requer login e não pode ser acessado.")
		}

		if strings.Contains(lowerOut, "no video could be found") ||
			strings.Contains(lowerOut, "there's no video in this") ||
			strings.Contains(lowerOut, "no video found") ||
			strings.Contains(lowerOut, "no video formats") ||
			strings.Contains(lowerOut, "no suitable formats") ||
			strings.Contains(lowerOut, "no media found") ||
			strings.Contains(lowerOut, "downloading 0 items") {
			return nil, "", fmt.Errorf("⚠️ Nenhum vídeo foi encontrado neste link. Verifique se a publicação realmente possui um vídeo.")
		}

		fmt.Printf("[YTDLP_VIDEO_ERR] %v | out=%s\n", err, outStr)
		return nil, "", fmt.Errorf("⚠️ Não foi possível baixar o vídeo deste link/termo no momento.")
	}

	actualPath := filepath.Join(tmpDir, fmt.Sprintf("caipi_video_%s.mp4", randSuffix))
	if _, statErr := os.Stat(actualPath); os.IsNotExist(statErr) {
		matches, _ := filepath.Glob(filepath.Join(tmpDir, fmt.Sprintf("caipi_video_%s.*", randSuffix)))
		if len(matches) > 0 {
			actualPath = matches[0]
		} else {
			if strings.Contains(lowerOut, "does not pass filter") || strings.Contains(lowerOut, "duration <=? 900") {
				return nil, "", fmt.Errorf("⚠️ O vídeo ultrapassa o limite de 15 minutos de duração.")
			}
			if strings.Contains(lowerOut, "larger than max-filesize") {
				return nil, "", fmt.Errorf("⚠️ O vídeo excede o tamanho máximo permitido (25MB).")
			}
			return nil, "", fmt.Errorf("⚠️ Nenhum vídeo foi encontrado neste link. Verifique se a publicação realmente possui um vídeo.")
		}
	}

	data, err := os.ReadFile(actualPath)
	if err != nil {
		return nil, "", fmt.Errorf("failed to read downloaded video: %w", err)
	}

	return data, "video/mp4", nil
}

func resolveYouTubeSearch(query string) string {
	ctxTimeout, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()

	cmd := exec.CommandContext(ctxTimeout, "yt-dlp", "--no-warnings", "--flat-playlist", "--print", "id", fmt.Sprintf("ytsearch1:%s", query))
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	id := strings.TrimSpace(string(out))
	if len(id) == 11 && strings.IndexFunc(id, unicode.IsSpace) == -1 {
		return fmt.Sprintf("https://www.youtube.com/watch?v=%s", id)
	}
	return ""
}

// extractQueryOrURL extracts a clean search query or URL for /play and /video.
// Unlike extractMediaURL, it does not overwrite an explicit search query with a quoted link,
// and strips surrounding quotes like /play "nome da musica".
func extractQueryOrURL(ctx *Context) string {
	raw := strings.TrimSpace(ctx.Body)
	if raw == "" && len(ctx.Args) > 0 {
		raw = strings.TrimSpace(strings.Join(ctx.Args, " "))
	}

	if raw == "" {
		if q := ctx.GetQuotedMessage(); q != nil {
			if q.Conversation != nil {
				raw = *q.Conversation
			} else if q.ExtendedTextMessage != nil && q.ExtendedTextMessage.Text != nil {
				raw = *q.ExtendedTextMessage.Text
			} else if q.ImageMessage != nil && q.ImageMessage.Caption != nil {
				raw = *q.ImageMessage.Caption
			} else if q.VideoMessage != nil && q.VideoMessage.Caption != nil {
				raw = *q.VideoMessage.Caption
			}
			raw = strings.TrimSpace(raw)
		}
	}

	if raw == "" {
		return ""
	}

	// If it looks like a URL (or contains a URL), normalize with CleanMediaURL
	cleaned := cobalt.CleanMediaURL(raw)
	if strings.HasPrefix(cleaned, "http://") || strings.HasPrefix(cleaned, "https://") {
		return cleaned
	}

	// Otherwise treat as a search query and strip wrapping quotes (e.g. /play "Alok Hear Me Now")
	raw = strings.Trim(raw, "\"'“”` ")
	return strings.TrimSpace(raw)
}

// extractMediaURL extracts and normalizes a media URL from arguments, body, or quoted message
func extractMediaURL(ctx *Context) string {
	raw := strings.TrimSpace(ctx.Body)
	if raw == "" && len(ctx.Args) > 0 {
		raw = strings.Join(ctx.Args, " ")
	}

	// If no URL found directly in body or args, inspect quoted message
	if raw == "" || (!strings.Contains(raw, "http://") && !strings.Contains(raw, "https://")) {
		if q := ctx.GetQuotedMessage(); q != nil {
			var quotedText string
			if q.Conversation != nil {
				quotedText = *q.Conversation
			} else if q.ExtendedTextMessage != nil && q.ExtendedTextMessage.Text != nil {
				quotedText = *q.ExtendedTextMessage.Text
			} else if q.ImageMessage != nil && q.ImageMessage.Caption != nil {
				quotedText = *q.ImageMessage.Caption
			} else if q.VideoMessage != nil && q.VideoMessage.Caption != nil {
				quotedText = *q.VideoMessage.Caption
			}
			if quotedText != "" {
				if strings.Contains(quotedText, "http://") || strings.Contains(quotedText, "https://") || raw == "" {
					raw = quotedText
				}
			}
		}
	}

	return cobalt.CleanMediaURL(raw)
}

// convertGIFToMP4 converts an animated GIF buffer into an MP4 video compatible with WhatsApp GIF playback
func convertGIFToMP4(gifBytes []byte) ([]byte, error) {
	tmpDir := os.TempDir()
	randSuffix := fmt.Sprintf("%d", time.Now().UnixNano())
	inPath := filepath.Join(tmpDir, fmt.Sprintf("caipi_gif_%s.gif", randSuffix))
	outPath := filepath.Join(tmpDir, fmt.Sprintf("caipi_gif_%s.mp4", randSuffix))
	defer os.Remove(inPath)
	defer os.Remove(outPath)

	if err := os.WriteFile(inPath, gifBytes, 0644); err != nil {
		return nil, err
	}

	ctxFF, cancelFF := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancelFF()
	cmd := exec.CommandContext(ctxFF, "ffmpeg", "-y", "-i", inPath,
		"-c:v", "libx264", "-preset", "ultrafast", "-pix_fmt", "yuv420p",
		"-vf", "scale=trunc(iw/2)*2:trunc(ih/2)*2", "-movflags", "+faststart", outPath)
	if out, err := cmd.CombinedOutput(); err != nil {
		return nil, fmt.Errorf("ffmpeg gif conversion error: %w (%s)", err, string(out))
	}

	return os.ReadFile(outPath)
}

// downloadInstagramMedia fetches media (photo or video) from Instagram using the fallback scraper
func downloadInstagramMedia(targetURL string) ([]byte, string, bool, error) {
	ctxTimeout, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	scriptPath := "scripts/ig_fetch.py"
	if _, err := os.Stat(scriptPath); os.IsNotExist(err) {
		scriptPath = "caipirinha/scripts/ig_fetch.py"
	}

	cmd := exec.CommandContext(ctxTimeout, "python3", scriptPath, targetURL)
	out, err := cmd.Output()
	if err != nil {
		return nil, "", false, fmt.Errorf("falha ao consultar post do Instagram: %w", err)
	}

	var res struct {
		IsVideo bool   `json:"is_video"`
		URL     string `json:"url"`
	}
	if err := json.Unmarshal(out, &res); err != nil {
		return nil, "", false, fmt.Errorf("erro ao decodificar resposta do Instagram: %w", err)
	}
	if res.URL == "" {
		return nil, "", false, fmt.Errorf("nenhuma mídia encontrada para este post do Instagram")
	}

	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Get(res.URL)
	if err != nil {
		return nil, "", false, fmt.Errorf("falha ao baixar mídia do Instagram: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, "", false, fmt.Errorf("servidor do Instagram retornou status %d", resp.StatusCode)
	}

	buf, err := io.ReadAll(io.LimitReader(resp.Body, cobalt.MaxWhatsAppMediaBytes+1))
	if err != nil {
		return nil, "", false, err
	}
	if len(buf) > cobalt.MaxWhatsAppMediaBytes {
		return nil, "", false, fmt.Errorf("⚠️ A mídia do Instagram excede o tamanho máximo de 25MB.")
	}

	mimeType := "image/jpeg"
	if res.IsVideo {
		mimeType = "video/mp4"
	} else if ct := resp.Header.Get("Content-Type"); ct != "" && !strings.Contains(ct, "octet-stream") {
		mimeType = ct
		if mimeType == "image/webp" {
			if pngBytes, convErr := convertWebPToPNG(buf); convErr == nil && len(pngBytes) > 0 {
				buf = pngBytes
				mimeType = "image/png"
			}
		}
	}

	return buf, mimeType, false, nil
}

// downloadTwitterFixTweet fetches media from Twitter/X using the public FixTweet API as a robust fallback
func downloadTwitterFixTweet(targetURL string) ([]byte, string, bool, error) {
	u, err := url.Parse(targetURL)
	if err != nil {
		return nil, "", false, err
	}
	host := strings.ToLower(u.Host)
	if !strings.Contains(host, "twitter.com") && !strings.Contains(host, "x.com") {
		return nil, "", false, fmt.Errorf("não é uma URL do Twitter/X")
	}

	for _, pfx := range []string{"/photo/", "/video/"} {
		if idx := strings.Index(strings.ToLower(u.Path), pfx); idx != -1 {
			u.Path = u.Path[:idx]
		}
	}

	u.Host = "api.fxtwitter.com"
	u.Scheme = "https"
	u.RawQuery = ""

	client := &http.Client{Timeout: 20 * time.Second}
	req, err := http.NewRequest("GET", u.String(), nil)
	if err != nil {
		return nil, "", false, err
	}
	req.Header.Set("User-Agent", "CaipirinhaBot/1.0")

	resp, err := client.Do(req)
	if err != nil {
		return nil, "", false, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, "", false, fmt.Errorf("fxtwitter retornou status %d", resp.StatusCode)
	}

	type fxMediaBlock struct {
		Videos []struct {
			URL    string `json:"url"`
			Format string `json:"format"`
			Type   string `json:"type"`
		} `json:"videos"`
		Photos []struct {
			URL string `json:"url"`
		} `json:"photos"`
		All []struct {
			URL    string `json:"url"`
			Type   string `json:"type"`
			Format string `json:"format"`
		} `json:"all"`
	}
	var data struct {
		Code  int `json:"code"`
		Tweet struct {
			Media fxMediaBlock `json:"media"`
			Quote *struct {
				Media fxMediaBlock `json:"media"`
			} `json:"quote"`
		} `json:"tweet"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&data); err != nil {
		return nil, "", false, err
	}

	extractMedia := func(m fxMediaBlock) (string, string, bool) {
		if len(m.Videos) > 0 {
			u := m.Videos[0].URL
			return u, "video/mp4", m.Videos[0].Type == "gif" || strings.Contains(u, "tweet_video")
		}
		if len(m.Photos) > 0 {
			return m.Photos[0].URL, "image/jpeg", false
		}
		if len(m.All) > 0 {
			u := m.All[0].URL
			if m.All[0].Type == "photo" {
				return u, "image/jpeg", false
			}
			return u, "video/mp4", m.All[0].Type == "gif" || strings.Contains(u, "tweet_video")
		}
		return "", "", false
	}

	mediaURL, mimeType, isGif := extractMedia(data.Tweet.Media)
	if mediaURL == "" && data.Tweet.Quote != nil {
		mediaURL, mimeType, isGif = extractMedia(data.Tweet.Quote.Media)
	}

	if mediaURL == "" {
		return nil, "", false, fmt.Errorf("nenhuma mídia encontrada na publicação do Twitter")
	}

	mResp, err := client.Get(mediaURL)
	if err != nil {
		return nil, "", false, err
	}
	defer mResp.Body.Close()

	if mResp.StatusCode != http.StatusOK {
		return nil, "", false, fmt.Errorf("download da mídia retornou status %d", mResp.StatusCode)
	}

	buf, err := io.ReadAll(io.LimitReader(mResp.Body, cobalt.MaxWhatsAppMediaBytes+1))
	if err != nil {
		return nil, "", false, err
	}
	if len(buf) > cobalt.MaxWhatsAppMediaBytes {
		return nil, "", false, fmt.Errorf("⚠️ A mídia do Twitter excede o tamanho máximo de 25MB.")
	}

	if ct := mResp.Header.Get("Content-Type"); ct != "" && !strings.Contains(ct, "octet-stream") {
		mimeType = ct
	}

	if mimeType == "image/gif" {
		if mp4Buf, err := convertGIFToMP4(buf); err == nil && len(mp4Buf) > 0 {
			return mp4Buf, "video/mp4", true, nil
		}
	}

	return buf, mimeType, isGif, nil
}

// normalizeMediaURL prepends https:// when a user pastes a known media URL without scheme (e.g. www.instagram.com/...)
func normalizeMediaURL(raw string) string {
	s := strings.TrimSpace(raw)
	if strings.HasPrefix(s, "http://") || strings.HasPrefix(s, "https://") {
		return s
	}
	low := strings.ToLower(s)
	knownHosts := []string{
		"www.instagram.com/", "instagram.com/", "instagr.am/",
		"www.tiktok.com/", "tiktok.com/", "vm.tiktok.com/", "vt.tiktok.com/",
		"www.youtube.com/", "youtube.com/", "m.youtube.com/", "youtu.be/",
		"x.com/", "www.x.com/", "twitter.com/", "www.twitter.com/", "mobile.twitter.com/",
		"open.spotify.com/", "spotify.link/",
		"www.facebook.com/", "facebook.com/", "fb.watch/",
	}
	for _, prefix := range knownHosts {
		if strings.HasPrefix(low, prefix) {
			return "https://" + s
		}
	}
	return s
}

// ensureWhatsAppCompatibleMP4 checks the video codec with ffprobe; if it is not H.264 (e.g. VP9/AV1/HEVC
// from Instagram DASH or YouTube), transcodes to H.264 + AAC + yuv420p + faststart so WhatsApp mobile
// can always download and play it cleanly.
func ensureWhatsAppCompatibleMP4(videoBytes []byte) []byte {
	if len(videoBytes) == 0 {
		return videoBytes
	}
	tmpDir := os.TempDir()
	id := fmt.Sprintf("%d", time.Now().UnixNano())
	inPath := filepath.Join(tmpDir, fmt.Sprintf("caipi_chk_%s.mp4", id))
	outPath := filepath.Join(tmpDir, fmt.Sprintf("caipi_h264_%s.mp4", id))
	if err := os.WriteFile(inPath, videoBytes, 0600); err != nil {
		return videoBytes
	}
	defer os.Remove(inPath)
	defer os.Remove(outPath)

	probeCtx, cancelProbe := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancelProbe()
	probeOut, err := exec.CommandContext(probeCtx, "ffprobe", "-v", "error", "-select_streams", "v:0",
		"-show_entries", "stream=codec_name,pix_fmt", "-of", "csv=p=0", inPath).Output()
	if err == nil {
		line := strings.ToLower(strings.TrimSpace(string(probeOut)))
		if strings.HasPrefix(line, "h264") && (strings.Contains(line, "yuv420p") || !strings.Contains(line, "10le")) {
			return videoBytes
		}
	}

	// Non-H.264 (e.g. vp9, av1, hevc) -> transcode to WhatsApp-safe H.264/AAC MP4
	ffCtx, cancelFF := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancelFF()
	cmd := exec.CommandContext(ffCtx, "ffmpeg", "-y", "-i", inPath,
		"-c:v", "libx264", "-preset", "veryfast", "-crf", "24", "-pix_fmt", "yuv420p",
		"-vf", "scale=trunc(iw/2)*2:trunc(ih/2)*2",
		"-c:a", "aac", "-b:a", "128k",
		"-movflags", "+faststart", outPath)
	if err := cmd.Run(); err != nil {
		return videoBytes
	}
	if converted, err := os.ReadFile(outPath); err == nil && len(converted) > 0 && len(converted) <= cobalt.MaxWhatsAppMediaBytes {
		return converted
	}
	return videoBytes
}

// downloadTikTokTikWM fetches a watermark-free TikTok MP4 via the public TikWM API as a fast-path.
func downloadTikTokTikWM(targetURL string) ([]byte, string, error) {
	apiURL := "https://www.tikwm.com/api/?url=" + url.QueryEscape(targetURL)
	client := &http.Client{Timeout: 15 * time.Second}
	req, err := http.NewRequest("GET", apiURL, nil)
	if err != nil {
		return nil, "", err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0.0.0 Safari/537.36")
	req.Header.Set("Accept", "application/json")

	resp, err := client.Do(req)
	if err != nil {
		return nil, "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, "", fmt.Errorf("tikwm retornou status %d", resp.StatusCode)
	}

	var parsed struct {
		Code int `json:"code"`
		Data struct {
			Play   string `json:"play"`
			HDPlay string `json:"hdplay"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&parsed); err != nil {
		return nil, "", err
	}
	if parsed.Code != 0 {
		return nil, "", fmt.Errorf("tikwm code=%d", parsed.Code)
	}

	videoURL := strings.TrimSpace(parsed.Data.Play)
	if videoURL == "" {
		videoURL = strings.TrimSpace(parsed.Data.HDPlay)
	}
	if videoURL == "" {
		return nil, "", fmt.Errorf("tikwm não retornou URL de vídeo")
	}
	if strings.HasPrefix(videoURL, "/") {
		videoURL = "https://www.tikwm.com" + videoURL
	}

	mReq, err := http.NewRequest("GET", videoURL, nil)
	if err != nil {
		return nil, "", err
	}
	mReq.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0.0.0 Safari/537.36")
	mResp, err := client.Do(mReq)
	if err != nil {
		return nil, "", err
	}
	defer mResp.Body.Close()

	if mResp.StatusCode != http.StatusOK {
		return nil, "", fmt.Errorf("tikwm mídia retornou status %d", mResp.StatusCode)
	}
	ct := strings.ToLower(mResp.Header.Get("Content-Type"))
	if strings.Contains(ct, "text/html") || strings.Contains(ct, "application/json") {
		return nil, "", fmt.Errorf("tikwm retornou conteúdo inválido (%s)", ct)
	}

	buf, err := io.ReadAll(io.LimitReader(mResp.Body, cobalt.MaxWhatsAppMediaBytes+1))
	if err != nil {
		return nil, "", err
	}
	if len(buf) == 0 {
		return nil, "", fmt.Errorf("tikwm retornou arquivo vazio")
	}
	if len(buf) > cobalt.MaxWhatsAppMediaBytes {
		return nil, "", fmt.Errorf("⚠️ O vídeo do TikTok excede o tamanho máximo de 25MB.")
	}
	return buf, "video/mp4", nil
}

func downloadAudioAdaptive(ctx *Context, queryOrURL string) ([]byte, string, error) {
	queryOrURL = normalizeMediaURL(queryOrURL)
	targetURL := cobalt.CleanMediaURL(queryOrURL)
	if isSpotifyURL(targetURL) {
		spQuery, err := resolveSpotifyTrackQuery(targetURL)
		if err != nil {
			return nil, "", err
		}
		queryOrURL = spQuery
		targetURL = spQuery
	}

	if !strings.HasPrefix(targetURL, "http://") && !strings.HasPrefix(targetURL, "https://") {
		resolved := resolveYouTubeSearch(queryOrURL)
		if resolved != "" {
			targetURL = resolved
		}
	}

	// Skip public Cobalt instances for YouTube (they consistently fail with youtube.login and waste ~2-3s)
	if (strings.HasPrefix(targetURL, "http://") || strings.HasPrefix(targetURL, "https://")) && !isYouTubeURL(targetURL) {
		if ctx != nil && ctx.Storage != nil {
			cClient := cobalt.NewClient(ctx.Storage)
			ctxTimeout, cancel := context.WithTimeout(context.Background(), 25*time.Second)
			data, mime, err := cClient.DownloadMedia(ctxTimeout, targetURL, true)
			cancel()
			if err == nil && len(data) > 0 {
				return data, mime, nil
			}
		}
	}
	return downloadAudioYTDLP(ctx, targetURL)
}

func downloadVideoAdaptive(ctx *Context, queryOrURL string) ([]byte, string, bool, error) {
	queryOrURL = normalizeMediaURL(queryOrURL)
	targetURL := cobalt.CleanMediaURL(queryOrURL)
	if isSpotifyURL(targetURL) {
		spQuery, err := resolveSpotifyTrackQuery(targetURL)
		if err != nil {
			return nil, "", false, err
		}
		queryOrURL = spQuery
		targetURL = spQuery
	}

	if !strings.HasPrefix(targetURL, "http://") && !strings.HasPrefix(targetURL, "https://") {
		resolved := resolveYouTubeSearch(queryOrURL)
		if resolved != "" {
			targetURL = resolved
		}
	}

	triedYTDLP := false
	triedIG := false
	if strings.HasPrefix(targetURL, "http://") || strings.HasPrefix(targetURL, "https://") {
		lower := strings.ToLower(targetURL)
		isTwitter := strings.Contains(lower, "twitter.com") || strings.Contains(lower, "x.com")
		isInstagram := strings.Contains(lower, "instagram.com") || strings.Contains(lower, "instagr.am")
		isTikTok := isTikTokURL(targetURL)
		isYouTube := isYouTubeURL(targetURL)

		// 1. Para Twitter / X: FixTweet tem prioridade absoluta por ser instantâneo (<1s),
		// não sofrer re-encode/upscale pesado e preservar os metadados de GIF vs Vídeo
		if isTwitter {
			if fxData, fxMime, fxIsGif, fxErr := downloadTwitterFixTweet(targetURL); fxErr == nil && len(fxData) > 0 {
				return fxData, fxMime, fxIsGif, nil
			}
			// Se FixTweet falhou para Twitter, tenta yt-dlp diretamente antes do Cobalt pool
			triedYTDLP = true
			if yData, yMime, yErr := downloadVideoYTDLP(ctx, targetURL); yErr == nil && len(yData) > 0 {
				if yMime == "image/gif" {
					if mp4, convErr := convertGIFToMP4(yData); convErr == nil && len(mp4) > 0 {
						return mp4, "video/mp4", true, nil
					}
				}
				isGif := strings.Contains(targetURL, "tweet_video")
				return yData, yMime, isGif, nil
			}
		}

		// 1b. Para TikTok: fast-path via TikWM (sem marca d'água, instantâneo) antes do Cobalt/yt-dlp
		if isTikTok {
			if ttData, ttMime, ttErr := downloadTikTokTikWM(targetURL); ttErr == nil && len(ttData) > 0 {
				ttData = ensureWhatsAppCompatibleMP4(ttData)
				return ttData, ttMime, false, nil
			}
		}

		// 2. Try Cobalt Pool (skip YouTube, where public Cobalt returns youtube.login)
		if !isYouTube && ctx != nil && ctx.Storage != nil {
			cClient := cobalt.NewClient(ctx.Storage)
			ctxTimeout, cancel := context.WithTimeout(context.Background(), 25*time.Second)
			data, mime, err := cClient.DownloadMedia(ctxTimeout, targetURL, false)
			cancel()
			if err == nil && len(data) > 0 {
				if mime == "image/gif" {
					if mp4, convErr := convertGIFToMP4(data); convErr == nil && len(mp4) > 0 {
						return mp4, "video/mp4", true, nil
					}
				}
				isGif := strings.Contains(targetURL, "tweet_video")
				return data, mime, isGif, nil
			}
		}

		if isInstagram {
			triedIG = true
			if igData, igMime, igIsGif, igErr := downloadInstagramMedia(targetURL); igErr == nil && len(igData) > 0 {
				if strings.HasPrefix(igMime, "video/") {
					igData = ensureWhatsAppCompatibleMP4(igData)
				}
				return igData, igMime, igIsGif, nil
			}
		}
	}

	// 3. Fallback to yt-dlp (skip if already tried for Twitter)
	if triedYTDLP {
		return nil, "", false, fmt.Errorf("⚠️ Não foi possível baixar a mídia deste link do Twitter/X.")
	}
	data, mime, err := downloadVideoYTDLP(ctx, targetURL)
	if err != nil {
		if !triedIG && (strings.Contains(strings.ToLower(targetURL), "instagram.com") || strings.Contains(strings.ToLower(targetURL), "instagr.am")) {
			if igData, igMime, igIsGif, igErr := downloadInstagramMedia(targetURL); igErr == nil && len(igData) > 0 {
				if strings.HasPrefix(igMime, "video/") {
					igData = ensureWhatsAppCompatibleMP4(igData)
				}
				return igData, igMime, igIsGif, nil
			}
		}
		return nil, "", false, err
	}
	if mime == "image/gif" {
		if mp4, convErr := convertGIFToMP4(data); convErr == nil && len(mp4) > 0 {
			return mp4, "video/mp4", true, nil
		}
	}
	if strings.HasPrefix(mime, "video/") {
		data = ensureWhatsAppCompatibleMP4(data)
	}
	isGif := strings.Contains(targetURL, "tweet_video")
	return data, mime, isGif, nil
}

func downloadAndSendSocialMedia(ctx *Context, platformName, exampleURL string) error {
	link := extractMediaURL(ctx)
	if link == "" || (!strings.HasPrefix(link, "http://") && !strings.HasPrefix(link, "https://")) {
		return ctx.ReplyQuoted(fmt.Sprintf("⚠️ Envie ou responda a um link do %s:\nExemplo: `%s%s %s`", platformName, ctx.Config.Prefix, ctx.Command, exampleURL))
	}

	_ = ctx.React("⏳")

	mediaBytes, mime, isGif, err := downloadVideoAdaptive(ctx, link)
	if err != nil {
		if strings.HasPrefix(err.Error(), "⚠️") {
			_ = ctx.React("⚠️")
			return ctx.ReplyQuoted(err.Error())
		}
		_ = ctx.React("❌")
		return ctx.ReplyQuoted(fmt.Sprintf("❌ Falha ao baixar %s: %v", platformName, err))
	}

	if isGif {
		err = ctx.SendVideoQuoted(mediaBytes, "video/mp4", "", true)
	} else if strings.HasPrefix(mime, "image/") {
		err = ctx.SendImageQuoted(mediaBytes, mime, "")
	} else {
		err = ctx.SendVideoQuoted(mediaBytes, mime, "", false)
	}

	if err != nil {
		return ctx.ReplyQuoted(fmt.Sprintf("❌ Erro ao enviar mídia no WhatsApp: %v", err))
	}

	_ = ctx.React("🍿")
	return nil
}

func RegisterMediaDLCommands(r *Registry) {
	// Download de Áudio / Música (Play - YouTube & Spotify)
	r.Register(&Command{
		Name:        "play",
		Aliases:     []string{"ytmp3", "audio", "downaudio", "musica", "tocar", "spotify", "sp"},
		Description: "Baixa e envia áudio por busca, link do YouTube ou link do Spotify",
		Category:    "Mídia",
		Handler: func(ctx *Context) error {
			query := extractQueryOrURL(ctx)
			if query == "" {
				return ctx.ReplyQuoted(fmt.Sprintf("⚠️ Informe o nome da música, link do YouTube ou link do Spotify.\nExemplo: `%splay Alok Hear Me Now` ou `%splay https://open.spotify.com/track/...`", ctx.Config.Prefix, ctx.Config.Prefix))
			}

			_ = ctx.React("⏳")

			audioBytes, mime, err := downloadAudioAdaptive(ctx, query)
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

	// Download de Vídeo / YouTube / Redes Sociais
	r.Register(&Command{
		Name:        "video",
		Aliases:     []string{"ytmp4", "downvideo", "youtube", "yt", "download", "dl", "baixar"},
		Description: "Baixa e envia vídeo do YouTube / redes sociais por link ou busca",
		Category:    "Mídia",
		Handler: func(ctx *Context) error {
			query := extractQueryOrURL(ctx)
			if query == "" {
				return ctx.ReplyQuoted(fmt.Sprintf("⚠️ Informe o nome do vídeo ou link.\nExemplo: `%svideo trailer gta 6` ou `%sdownload <link>`", ctx.Config.Prefix, ctx.Config.Prefix))
			}

			_ = ctx.React("⏳")

			videoBytes, mime, isGif, err := downloadVideoAdaptive(ctx, query)
			if err != nil {
				if strings.HasPrefix(err.Error(), "⚠️") {
					_ = ctx.React("⚠️")
					return ctx.ReplyQuoted(err.Error())
				}
				_ = ctx.React("❌")
				return ctx.ReplyQuoted(fmt.Sprintf("❌ Erro ao baixar vídeo: %v", err))
			}

			if isGif {
				err = ctx.SendVideoQuoted(videoBytes, "video/mp4", "", true)
			} else if strings.HasPrefix(mime, "image/") {
				err = ctx.SendImageQuoted(videoBytes, mime, "")
			} else {
				err = ctx.SendVideoQuoted(videoBytes, mime, "", false)
			}
			if err != nil {
				return ctx.ReplyQuoted(fmt.Sprintf("❌ Erro ao enviar mídia no WhatsApp: %v", err))
			}

			_ = ctx.React("🍿")
			return nil
		},
	})

	// Download Direto TikTok
	r.Register(&Command{
		Name:        "tiktok",
		Aliases:     []string{"tt", "tik", "tk"},
		Description: "Baixa vídeo do TikTok sem marca d'água via Cobalt Pool",
		Category:    "Mídia",
		Handler: func(ctx *Context) error {
			return downloadAndSendSocialMedia(ctx, "TikTok", "https://vt.tiktok.com/ZSj12345/")
		},
	})

	// Download Direto Instagram Reels / Vídeo / Foto
	r.Register(&Command{
		Name:        "instagram",
		Aliases:     []string{"ig", "reels", "insta"},
		Description: "Baixa Reels, vídeo ou foto do Instagram via Cobalt Pool",
		Category:    "Mídia",
		Handler: func(ctx *Context) error {
			return downloadAndSendSocialMedia(ctx, "Instagram", "https://instagram.com/reel/...")
		},
	})

	// Download Direto Twitter / X
	r.Register(&Command{
		Name:        "twitter",
		Aliases:     []string{"x", "tw", "twt"},
		Description: "Baixa vídeo ou imagem do Twitter / X via Cobalt Pool",
		Category:    "Mídia",
		Handler: func(ctx *Context) error {
			return downloadAndSendSocialMedia(ctx, "Twitter / X", "https://x.com/user/status/123456789")
		},
	})
}
