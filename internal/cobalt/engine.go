package cobalt

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"caipirinha/internal/storage"
)

const (
	MaxWhatsAppMediaBytes = 25 * 1024 * 1024 // 25MB limit for WhatsApp
	DefaultRequestTimeout = 15 * time.Second
)

type ClientInputError struct {
	StatusCode int
	Message    string
}

func (e *ClientInputError) Error() string {
	return fmt.Sprintf("instância retornou HTTP %d: %s", e.StatusCode, e.Message)
}

type Client struct {
	Storage    *storage.DB
	httpClient *http.Client
	defaultURL string
}

func NewClient(db *storage.DB) *Client {
	def := os.Getenv("COBALT_API_URL")
	return &Client{
		Storage: db,
		httpClient: &http.Client{
			Timeout: DefaultRequestTimeout,
		},
		defaultURL: strings.TrimRight(strings.TrimSpace(def), "/"),
	}
}

type RequestPayload struct {
	URL          string `json:"url"`
	DownloadMode string `json:"downloadMode,omitempty"` // "auto", "audio", "mute"
	VideoQuality string `json:"videoQuality,omitempty"` // "720", "1080", etc.
	AudioFormat  string `json:"audioFormat,omitempty"`  // "mp3", "best"
}

type CobaltResponse struct {
	Status   string `json:"status"` // "tunnel", "redirect", "stream", "picker", "error"
	URL      string `json:"url,omitempty"`
	Filename string `json:"filename,omitempty"`
	Picker   []struct {
		Type string `json:"type"`
		URL  string `json:"url"`
	} `json:"picker,omitempty"`
	Text  string `json:"text,omitempty"`
	Error any    `json:"error,omitempty"`
}

// stripTrackingParams removes tracking and telemetry parameters (e.g. srtk, igsh, utm, si) from media URLs
func stripTrackingParams(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil {
		return rawURL
	}
	host := strings.ToLower(u.Host)
	if strings.HasPrefix(host, "www.") {
		host = host[4:]
	}

	// For social platforms where query parameters on reels/posts/videos are purely tracking/referral
	if host == "instagram.com" || host == "threads.net" || host == "tiktok.com" ||
		host == "vt.tiktok.com" || host == "vm.tiktok.com" || host == "twitter.com" || host == "x.com" ||
		host == "fb.watch" {
		u.RawQuery = ""
		if host == "twitter.com" || host == "x.com" {
			for _, pfx := range []string{"/photo/", "/video/"} {
				if idx := strings.Index(strings.ToLower(u.Path), pfx); idx != -1 {
					u.Path = u.Path[:idx]
				}
			}
		}
		return u.String()
	}

	// For YouTube, preserve video ID ("v") and playlist ID ("list") but strip tracking parameters
	if host == "youtube.com" || host == "m.youtube.com" || host == "youtu.be" {
		if u.RawQuery != "" {
			q := u.Query()
			for _, k := range []string{"si", "feature", "pp", "utm_source", "utm_medium", "utm_campaign", "fbclid"} {
				q.Del(k)
			}
			u.RawQuery = q.Encode()
		}
		return u.String()
	}

	// Generic tracking parameters cleanup for any other link
	if u.RawQuery != "" {
		q := u.Query()
		trackingKeys := []string{
			"srtk", "igsh", "utm_source", "utm_medium", "utm_campaign", "utm_term",
			"utm_content", "si", "feature", "fbclid", "gclid", "_ga", "_gl",
		}
		for _, k := range trackingKeys {
			q.Del(k)
		}
		u.RawQuery = q.Encode()
	}

	return u.String()
}

// CleanMediaURL extracts and normalizes user input into a valid media URL
func CleanMediaURL(input string) string {
	s := strings.TrimSpace(input)
	cleanRune := func(r rune) bool {
		return r == 39 || r == 96 || r == 34 || r == 60 || r == 62 || r == 91 || r == 93 || r == 40 || r == 41
	}
	s = strings.TrimFunc(s, cleanRune)

	// Remove common tag prefixes like @url:, url:, @link:, link:, @video:, video:
	lower := strings.ToLower(s)
	prefixes := []string{
		"@url:", "url:",
		"@link:", "link:",
		"@video:", "video:",
		"@midia:", "midia:",
		"@media:", "media:",
	}
	for _, pfx := range prefixes {
		if strings.HasPrefix(lower, pfx) {
			s = strings.TrimSpace(s[len(pfx):])
			s = strings.TrimFunc(s, cleanRune)
			lower = strings.ToLower(s)
			break
		}
	}

	// Extract URL if explicitly present with http:// or https:// (case-insensitive)
	lowerS := strings.ToLower(s)
	for _, scheme := range []string{"https://", "http://"} {
		if idx := strings.Index(lowerS, scheme); idx != -1 {
			parts := strings.Fields(s[idx:])
			if len(parts) > 0 {
				res := strings.TrimFunc(parts[0], func(r rune) bool {
					return cleanRune(r) || r == 44 || r == 59 || r == 46
				})
				res = scheme + res[len(scheme):]
				return stripTrackingParams(res)
			}
		}
	}

	// If user passed a link without scheme (e.g. www.instagram.com, instagram.com, youtu.be, tiktok.com, etc.)
	domainPrefixes := []string{
		"www.",
		"youtube.com/", "m.youtube.com/", "youtu.be/",
		"instagram.com/", "www.instagram.com/",
		"tiktok.com/", "vt.tiktok.com/", "vm.tiktok.com/",
		"twitter.com/", "x.com/",
		"reddit.com/", "pin.it/", "pinterest.com/",
		"fb.watch/", "facebook.com/", "threads.net/", "soundcloud.com/",
		"open.spotify.com/", "spotify.link/", "spotify.com/",
	}

	lower = strings.ToLower(s)
	for _, p := range domainPrefixes {
		if strings.HasPrefix(lower, p) {
			fields := strings.Fields(s)
			if len(fields) > 0 {
				cleanURL := strings.TrimFunc(fields[0], func(r rune) bool {
					return cleanRune(r) || r == 44 || r == 59
				})
				return stripTrackingParams("https://" + cleanURL)
			}
		}
	}

	return s
}

// DownloadMedia downloads audio or video using the adaptive Cobalt instance pool
func (c *Client) DownloadMedia(ctx context.Context, mediaURL string, isAudioOnly bool) ([]byte, string, error) {
	mediaURL = CleanMediaURL(mediaURL)
	if !strings.HasPrefix(mediaURL, "http://") && !strings.HasPrefix(mediaURL, "https://") {
		return nil, "", fmt.Errorf("URL inválida: informe um link com protocolo http:// ou https:// (recebido: %s)", mediaURL)
	}

	var candidates []storage.CobaltInstance
	if c.Storage != nil {
		var err error
		candidates, err = c.Storage.GetBestCobaltInstances(4)
		if err != nil {
			candidates = nil
		}
	}

	var instanceURLs []string
	if c.defaultURL != "" {
		instanceURLs = append(instanceURLs, c.defaultURL)
	}
	for _, cand := range candidates {
		if cand.URL != c.defaultURL {
			instanceURLs = append(instanceURLs, cand.URL)
		}
	}

	if len(instanceURLs) == 0 {
		instanceURLs = []string{
			"https://cobaltapi.cjs.nz",
			"https://rue-cobalt.xenon.zone",
		}
	}

	payload := RequestPayload{
		URL:          mediaURL,
		DownloadMode: "auto",
		VideoQuality: "720",
		AudioFormat:  "mp3",
	}
	if isAudioOnly {
		payload.DownloadMode = "audio"
	}

	var lastErr error
	for _, baseURL := range instanceURLs {
		start := time.Now()
		attemptCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
		data, mime, err := c.attemptDownload(attemptCtx, baseURL, payload)
		cancel()
		latency := time.Since(start).Milliseconds()

		if err == nil {
			if c.Storage != nil {
				_ = c.Storage.RecordCobaltResult(baseURL, true, latency)
			}
			return data, mime, nil
		}

		var clientErr *ClientInputError
		if errors.As(err, &clientErr) {
			// Only penalize instance on server/auth/rate-limit errors, not user-input or platform-specific errors
			msgLow := strings.ToLower(clientErr.Message)
			isNonInstanceErr := strings.Contains(msgLow, "link.invalid") ||
				strings.Contains(msgLow, "link.unsupported") ||
				strings.Contains(msgLow, "content.video.unavailable") ||
				strings.Contains(msgLow, "content.video.age") ||
				strings.Contains(msgLow, "content.post.unavailable") ||
				strings.Contains(msgLow, "content.post.private") ||
				strings.Contains(msgLow, "content.too_long") ||
				strings.Contains(msgLow, "youtube.login") ||
				strings.Contains(msgLow, "fetch.empty")
			if !isNonInstanceErr && strings.Contains(msgLow, "error.api.") && c.Storage != nil {
				_ = c.Storage.RecordCobaltResult(baseURL, false, latency)
			}
			lastErr = err
			continue
		}

		if c.Storage != nil {
			_ = c.Storage.RecordCobaltResult(baseURL, false, latency)
		}
		lastErr = err
	}

	if lastErr != nil {
		return nil, "", lastErr
	}
	return nil, "", errors.New("todas as instâncias do pool Cobalt falharam")
}

func (c *Client) attemptDownload(ctx context.Context, baseURL string, payload RequestPayload) ([]byte, string, error) {
	jsonBytes, err := json.Marshal(payload)
	if err != nil {
		return nil, "", err
	}

	// Try POST / (v10+), fallback to POST /api/json (v7) if 404
	endpoints := []string{baseURL, baseURL + "/api/json"}
	var resp *http.Response
	var reqErr error

	for _, ep := range endpoints {
		req, err := http.NewRequestWithContext(ctx, "POST", ep, bytes.NewReader(jsonBytes))
		if err != nil {
			continue
		}
		req.Header.Set("Accept", "application/json")
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("User-Agent", "CaipirinhaBot/1.0")

		r, err := c.httpClient.Do(req)
		if err != nil {
			reqErr = err
			continue
		}
		if r.StatusCode == http.StatusNotFound && ep == baseURL {
			_ = r.Body.Close()
			continue
		}
		resp = r
		break
	}

	if resp == nil {
		return nil, "", fmt.Errorf("falha ao conectar na instância %s: %v", baseURL, reqErr)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		respBody, _ := io.ReadAll(io.LimitReader(resp.Body, 1024))
		if resp.StatusCode >= 400 && resp.StatusCode < 500 {
			return nil, "", &ClientInputError{StatusCode: resp.StatusCode, Message: string(respBody)}
		}
		return nil, "", fmt.Errorf("instância retornou HTTP %d: %s", resp.StatusCode, string(respBody))
	}

	var cobResp CobaltResponse
	if err := json.NewDecoder(resp.Body).Decode(&cobResp); err != nil {
		return nil, "", fmt.Errorf("falha ao decodificar JSON do Cobalt: %w", err)
	}

	if cobResp.Status == "error" {
		return nil, "", fmt.Errorf("erro retornado pelo Cobalt: %v %s", cobResp.Error, cobResp.Text)
	}

	dlURL := cobResp.URL
	if dlURL == "" && len(cobResp.Picker) > 0 {
		dlURL = cobResp.Picker[0].URL
	}
	if dlURL == "" {
		return nil, "", fmt.Errorf("Cobalt não retornou URL de mídia (status: %s)", cobResp.Status)
	}

	// Stream media binary with size enforcement
	getReq, err := http.NewRequestWithContext(ctx, "GET", dlURL, nil)
	if err != nil {
		return nil, "", err
	}
	getReq.Header.Set("User-Agent", "CaipirinhaBot/1.0")

	mediaResp, err := c.httpClient.Do(getReq)
	if err != nil {
		return nil, "", fmt.Errorf("falha ao baixar arquivo de mídia da URL túnel: %w", err)
	}
	defer mediaResp.Body.Close()

	if mediaResp.StatusCode != http.StatusOK {
		return nil, "", fmt.Errorf("download de mídia retornou HTTP %d", mediaResp.StatusCode)
	}

	// Enforce WhatsApp 25MB ceiling
	limitReader := io.LimitReader(mediaResp.Body, MaxWhatsAppMediaBytes+1)
	buffer, err := io.ReadAll(limitReader)
	if err != nil {
		return nil, "", fmt.Errorf("erro ao ler stream de mídia: %w", err)
	}

	if len(buffer) == 0 {
		return nil, "", errors.New("instância retornou stream de mídia vazio (0 bytes)")
	}

	if len(buffer) > MaxWhatsAppMediaBytes {
		return nil, "", errors.New("⚠️ O arquivo excede o limite de 25MB suportado para envio no WhatsApp.")
	}

	mime := mediaResp.Header.Get("Content-Type")
	fn := strings.ToLower(cobResp.Filename)
	if strings.HasSuffix(fn, ".mp3") {
		mime = "audio/mpeg"
	} else if strings.HasSuffix(fn, ".jpg") || strings.HasSuffix(fn, ".jpeg") {
		mime = "image/jpeg"
	} else if strings.HasSuffix(fn, ".png") {
		mime = "image/png"
	} else if strings.HasSuffix(fn, ".mp4") {
		mime = "video/mp4"
	} else if mime == "" || mime == "application/octet-stream" {
		if payload.DownloadMode == "audio" {
			mime = "audio/mpeg"
		} else {
			mime = "video/mp4"
		}
	}

	return buffer, mime, nil
}

// PingInstance checks status and latency of a single instance
func (c *Client) PingInstance(ctx context.Context, instanceURL string) (int64, error) {
	start := time.Now()
	req, err := http.NewRequestWithContext(ctx, "GET", instanceURL, nil)
	if err != nil {
		return 0, err
	}
	req.Header.Set("Accept", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()

	latency := time.Since(start).Milliseconds()
	if resp.StatusCode >= 200 && resp.StatusCode < 400 {
		return latency, nil
	}
	return latency, fmt.Errorf("HTTP %d", resp.StatusCode)
}
