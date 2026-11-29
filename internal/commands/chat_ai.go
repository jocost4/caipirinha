package commands

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

func generateTTS(text string, lang string) ([]byte, error) {
	if lang == "" {
		lang = "pt-BR"
	}

	apiURL := fmt.Sprintf("https://translate.google.com/translate_tts?ie=UTF-8&q=%s&tl=%s&client=tw-ob", url.QueryEscape(text), lang)

	req, err := http.NewRequest("GET", apiURL, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to build tts request: %w", err)
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64)")

	client := &http.Client{Timeout: 15 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to request tts: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("google tts returned status %d", resp.StatusCode)
	}

	mp3Bytes, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read tts audio: %w", err)
	}

	// Convert MP3 to WhatsApp Voice Opus OGG
	tmpDir := os.TempDir()
	randSuffix := fmt.Sprintf("%d", time.Now().UnixNano())
	inPath := filepath.Join(tmpDir, fmt.Sprintf("caipi_tts_%s.mp3", randSuffix))
	outPath := filepath.Join(tmpDir, fmt.Sprintf("caipi_tts_%s.ogg", randSuffix))

	if err := os.WriteFile(inPath, mp3Bytes, 0600); err != nil {
		return nil, err
	}
	defer os.Remove(inPath)
	defer os.Remove(outPath)

	ctxFF, cancelFF := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancelFF()
	cmd := exec.CommandContext(ctxFF, "ffmpeg", "-y", "-i", inPath, "-c:a", "libopus", "-b:a", "64k", "-vn", outPath)
	_, err = cmd.CombinedOutput()
	if err != nil {
		// If ffmpeg conversion fails, fallback to raw MP3
		return mp3Bytes, nil
	}

	oggBytes, err := os.ReadFile(outPath)
	if err != nil {
		return mp3Bytes, nil
	}

	return oggBytes, nil
}

func queryGemini(prompt string, systemPrompt string, useGoogleSearch bool, temperature float64) (string, error) {
	apiKey := strings.TrimSpace(os.Getenv("GEMINI_API_KEY"))
	if apiKey == "" {
		return "", fmt.Errorf("GEMINI_API_KEY not set")
	}

	model := strings.TrimSpace(os.Getenv("GEMINI_MODEL"))
	if model == "" {
		model = "gemini-3.5-flash-lite"
	}

	payload := map[string]any{
		"contents": []map[string]any{
			{
				"role":  "user",
				"parts": []map[string]string{{"text": prompt}},
			},
		},
		"generationConfig": map[string]any{
			"temperature":     temperature,
			"maxOutputTokens": 1024,
		},
	}
	if systemPrompt != "" {
		payload["system_instruction"] = map[string]any{
			"parts": []map[string]string{{"text": systemPrompt}},
		}
	}
	if useGoogleSearch {
		payload["tools"] = []map[string]any{
			{"google_search": map[string]any{}},
		}
	}

	reqBody, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}

	endpoint := fmt.Sprintf("https://generativelanguage.googleapis.com/v1beta/models/%s:generateContent", url.PathEscape(model))
	req, err := http.NewRequest("POST", endpoint, bytes.NewReader(reqBody))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-goog-api-key", apiKey)

	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	bodyBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}
	if resp.StatusCode != http.StatusOK {
		fmt.Printf("[GEMINI_ERR] HTTP %d: %s\n", resp.StatusCode, string(bodyBytes))
		return "", fmt.Errorf("Gemini API returned HTTP %d", resp.StatusCode)
	}

	var parsed struct {
		Candidates []struct {
			Content struct {
				Parts []struct {
					Text string `json:"text"`
				} `json:"parts"`
			} `json:"content"`
		} `json:"candidates"`
	}
	if err := json.Unmarshal(bodyBytes, &parsed); err != nil {
		return "", err
	}
	if len(parsed.Candidates) == 0 || len(parsed.Candidates[0].Content.Parts) == 0 {
		return "", fmt.Errorf("empty Gemini response")
	}

	var sb strings.Builder
	for _, p := range parsed.Candidates[0].Content.Parts {
		sb.WriteString(p.Text)
	}
	res := strings.TrimSpace(sb.String())
	if res == "" {
		return "", fmt.Errorf("empty Gemini text")
	}
	return res, nil
}

func queryPollinations(prompt string, systemPrompt string) (string, error) {
	fullPrompt := prompt
	if systemPrompt != "" {
		fullPrompt = fmt.Sprintf("%s\n\nPergunta do usuário: %s", systemPrompt, prompt)
	}

	apiURL := fmt.Sprintf("https://text.pollinations.ai/%s?model=openai", url.PathEscape(fullPrompt))
	req, err := http.NewRequest("GET", apiURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "CaipirinhaBot/1.0")

	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("serviço de IA retornou HTTP %d", resp.StatusCode)
	}

	bodyBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}
	res := strings.TrimSpace(string(bodyBytes))
	if res == "" {
		return "", fmt.Errorf("resposta vazia da IA")
	}
	if strings.Contains(strings.ToLower(res), "free limit reached") || strings.Contains(strings.ToLower(res), "enter.pollinations.ai") {
		return "", fmt.Errorf("⚠️ Limite temporário da IA gratuita atingido. Aguarde alguns segundos e tente novamente!")
	}
	return res, nil
}

func queryAI(prompt string, systemPrompt string) (string, error) {
	return queryAIWithOptions(prompt, systemPrompt, true, 0.7)
}

func queryAIWithOptions(prompt string, systemPrompt string, useGoogleSearch bool, temperature float64) (string, error) {
	if strings.TrimSpace(os.Getenv("GEMINI_API_KEY")) != "" {
		if useGoogleSearch {
			if res, err := queryGemini(prompt, systemPrompt, true, temperature); err == nil && res != "" {
				return res, nil
			}
		}
		res, err := queryGemini(prompt, systemPrompt, false, temperature)
		if err == nil && res != "" {
			return res, nil
		}
		fmt.Printf("[AI_FALLBACK] Gemini failed (%v), falling back to Pollinations\n", err)
	}
	return queryPollinations(prompt, systemPrompt)
}

func RegisterChatCommands(r *Registry) {
	// TTS - Text to Speech / Falar
	r.Register(&Command{
		Name:        "tts",
		Aliases:     []string{"falar", "speak", "voz"},
		Description: "Converte texto em áudio de voz do WhatsApp",
		Category:    "Chat & Voz",
		Handler: func(ctx *Context) error {
			text := ctx.Body
			if text == "" && len(ctx.Args) > 0 {
				text = strings.Join(ctx.Args, " ")
			}
			if text == "" {
				return ctx.ReplyQuoted(fmt.Sprintf("⚠️ Digite o texto que você deseja que o bot fale.\nExemplo: `%stts Olá, bem-vindo ao grupo!`", ctx.Config.Prefix))
			}

			if len(text) > 300 {
				return ctx.ReplyQuoted("⚠️ Texto muito longo! O limite máximo para voz é de 300 caracteres.")
			}

			_ = ctx.React("🗣️")

			audioBytes, err := generateTTS(text, "pt-BR")
			if err != nil {
				return ctx.ReplyQuoted(fmt.Sprintf("❌ Erro ao sintetizar voz: %v", err))
			}

			err = ctx.SendAudio(audioBytes, "audio/ogg; codecs=opus", true)
			if err != nil {
				return ctx.ReplyQuoted(fmt.Sprintf("❌ Erro ao enviar mensagem de voz: %v", err))
			}

			_ = ctx.React("🎙️")
			return nil
		},
	})

	// GPT / IA / Chat
	r.Register(&Command{
		Name:        "gpt",
		Aliases:     []string{"ia", "chat", "ai", "iris"},
		Description: "Conversa com inteligência artificial (ChatGPT)",
		Category:    "Chat & IA",
		Handler: func(ctx *Context) error {
			prompt := ctx.Body
			if prompt == "" && len(ctx.Args) > 0 {
				prompt = strings.Join(ctx.Args, " ")
			}
			if prompt == "" {
				quoted := ctx.GetQuotedMessage()
				if quoted != nil && quoted.Conversation != nil {
					prompt = *quoted.Conversation
				} else if quoted != nil && quoted.ExtendedTextMessage != nil && quoted.ExtendedTextMessage.Text != nil {
					prompt = *quoted.ExtendedTextMessage.Text
				}
			}
			if prompt == "" {
				return ctx.ReplyQuoted(fmt.Sprintf("⚠️ Faça uma pergunta ou envie uma mensagem para a IA.\nExemplo: `%sgpt Explique a teoria da relatividade em poucas palavras`", ctx.Config.Prefix))
			}

			asAudio := false
			cleanPrompt := prompt
			for _, flag := range []string{"-audio", "-voz", "-tts"} {
				if strings.Contains(cleanPrompt, flag) {
					asAudio = true
					cleanPrompt = strings.TrimSpace(strings.ReplaceAll(cleanPrompt, flag, ""))
				}
			}

			_ = ctx.React("🤖")

			if ctx.Client == nil {
				return ctx.ReplyQuoted("🤖 [Mock AI] Resposta gerada com sucesso pela inteligência artificial.")
			}

			aiRes, err := queryAI(cleanPrompt, fmt.Sprintf("Você é o assistente virtual do bot %s. Responda em português brasileiro de forma prestativa, clara, objetiva e natural para leitura no WhatsApp.", ctx.Config.BotName))
			if err != nil {
				if strings.HasPrefix(err.Error(), "⚠️") {
					return ctx.ReplyQuoted(err.Error())
				}
				return ctx.ReplyQuoted(fmt.Sprintf("❌ Erro ao consultar IA: %v", err))
			}

			if asAudio {
				summary := aiRes
				if runes := []rune(summary); len(runes) > 280 {
					summary = string(runes[:280])
				}
				audioBytes, err := generateTTS(summary, "pt-BR")
				if err == nil {
					_ = ctx.SendAudio(audioBytes, "audio/ogg; codecs=opus", true)
				}
			}

			return ctx.ReplyQuoted(fmt.Sprintf("🤖 *%s Responde:*\n\n%s", ctx.Config.BotName, aiRes))
		},
	})

	// SimSimi
	r.Register(&Command{
		Name:        "simi",
		Aliases:     []string{"simsimi"},
		Description: "Conversa com o chatterbot SimSimi",
		Category:    "Chat & IA",
		Handler: func(ctx *Context) error {
			prompt := ctx.Body
			if prompt == "" && len(ctx.Args) > 0 {
				prompt = strings.Join(ctx.Args, " ")
			}
			if prompt == "" {
				return ctx.ReplyQuoted(fmt.Sprintf("⚠️ Diga algo para o SimSimi responder! Exemplo: `%ssimi oi sumido`", ctx.Config.Prefix))
			}

			_ = ctx.React("🐥")

			if ctx.Client == nil {
				return ctx.ReplyQuoted("🐥 [Mock Simi] Oi! Eu sou o SimSimi.")
			}

			simiPrompt := "Você é o SimSimi clássico dos anos 2010: responde em português brasileiro informal, bem curto (1 frase, no máximo 2), espontâneo, irônico, zueiro e com cara de papo de WhatsApp — nunca fale como assistente de IA nem dê palestrinha. EXCEÇÃO IMPORTANTE: se a mensagem descrever uma emergência real de saúde, violência, maus-tratos ou risco de vida (humano ou animal), saia imediatamente da zueira e responda com seriedade orientando a buscar ajuda profissional/emergência."
			simiRes, err := queryAIWithOptions(prompt, simiPrompt, false, 1.1)
			if err != nil {
				if strings.HasPrefix(err.Error(), "⚠️") {
					return ctx.ReplyQuoted(err.Error())
				}
				return ctx.ReplyQuoted(fmt.Sprintf("❌ Erro ao falar com SimSimi: %v", err))
			}

			return ctx.ReplyQuoted(fmt.Sprintf("🐥 *SimSimi:* %s", simiRes))
		},
	})
}
