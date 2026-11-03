package cobalt

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"caipirinha/internal/storage"
)

const (
	MaxWhatsAppMediaBytes = 25 * 1024 * 1024 // 25MB limit for WhatsApp
	DefaultRequestTimeout = 15 * time.Second
)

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
	Status string `json:"status"` // "tunnel", "redirect", "stream", "picker", "error"
	URL    string `json:"url,omitempty"`
	Picker []struct {
		Type string `json:"type"`
		URL  string `json:"url"`
	} `json:"picker,omitempty"`
	Text  string `json:"text,omitempty"`
	Error any    `json:"error,omitempty"`
}

// DownloadMedia downloads audio or video using the adaptive Cobalt instance pool
func (c *Client) DownloadMedia(ctx context.Context, mediaURL string, isAudioOnly bool) ([]byte, string, error) {
	candidates, err := c.Storage.GetBestCobaltInstances(4)
	if err != nil {
		candidates = nil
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
		attemptCtx, cancel := context.WithTimeout(ctx, 12*time.Second)
		data, mime, err := c.attemptDownload(attemptCtx, baseURL, payload)
		cancel()
		latency := time.Since(start).Milliseconds()

		if err == nil {
			_ = c.Storage.RecordCobaltResult(baseURL, true, latency)
			return data, mime, nil
		}

		_ = c.Storage.RecordCobaltResult(baseURL, false, latency)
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

	if len(buffer) > MaxWhatsAppMediaBytes {
		return nil, "", errors.New("⚠️ O arquivo excede o limite de 25MB suportado para envio no WhatsApp.")
	}

	mime := mediaResp.Header.Get("Content-Type")
	if mime == "" || mime == "application/octet-stream" {
		if payload.DownloadMode == "audio" {
			mime = "audio/mp4"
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
