package commands

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

type viaCEPResponse struct {
	CEP         string `json:"cep"`
	Logradouro  string `json:"logradouro"`
	Complemento string `json:"complemento"`
	Bairro      string `json:"bairro"`
	Localidade  string `json:"localidade"`
	UF          string `json:"uf"`
	IBGE        string `json:"ibge"`
	DDD         string `json:"ddd"`
	Erro        any    `json:"erro"`
}

func RegisterBrazilUtilCommands(r *Registry) {
	client := &http.Client{Timeout: 10 * time.Second}

	// !cep <8 digitos>
	r.Register(&Command{
		Name:        "cep",
		Aliases:     []string{"buscarcep", "consultacep"},
		Description: "Consulta endereço completo pelo CEP (ViaCEP)",
		Category:    "Utilitários",
		Handler: func(ctx *Context) error {
			if len(ctx.Args) == 0 {
				return ctx.ReplyQuoted(fmt.Sprintf("📍 Uso correto: `%scep [número do CEP]`\nExemplo: `%scep 01001-000`", ctx.Config.Prefix, ctx.Config.Prefix))
			}

			cleanCEP := regexp.MustCompile(`\D`).ReplaceAllString(ctx.Args[0], "")
			if len(cleanCEP) != 8 {
				return ctx.ReplyQuoted("⚠️ CEP inválido! O CEP deve conter exatamente 8 dígitos numéricos.")
			}

			_ = ctx.React("🔍")
			reqURL := fmt.Sprintf("https://viacep.com.br/ws/%s/json/", cleanCEP)
			resp, err := client.Get(reqURL)
			if err != nil {
				return ctx.ReplyQuoted(fmt.Sprintf("❌ Erro ao consultar serviço de CEP: %v", err))
			}
			defer resp.Body.Close()

			body, err := io.ReadAll(resp.Body)
			if err != nil {
				return ctx.ReplyQuoted("❌ Falha ao ler resposta da consulta de CEP.")
			}

			var cepData viaCEPResponse
			if err := json.Unmarshal(body, &cepData); err != nil {
				return ctx.ReplyQuoted("❌ Erro ao decodificar dados do CEP.")
			}

			if cepData.Erro != nil && cepData.Erro != false {
				_ = ctx.React("❌")
				return ctx.ReplyQuoted(fmt.Sprintf("⚠️ CEP *%s* não foi encontrado na base de dados.", cleanCEP))
			}

			_ = ctx.React("📍")
			logradouro := cepData.Logradouro
			if logradouro == "" {
				logradouro = "Não informado"
			}
			bairro := cepData.Bairro
			if bairro == "" {
				bairro = "Não informado"
			}

			msg := fmt.Sprintf("📦 ─── *CONSULTA DE CEP (ViaCEP)* ─── 📦\n\n"+
				"📍 *CEP:* `%s`\n"+
				"🏙️ *Cidade:* %s - %s\n"+
				"🏘️ *Bairro:* %s\n"+
				"🛣️ *Logradouro:* %s\n"+
				"📞 *DDD:* (%s)\n"+
				"\n────────────────────────────\n"+
				"💡 _Pesquise outro digitando `%scep [número]`_",
				cepData.CEP, cepData.Localidade, cepData.UF, bairro, logradouro, cepData.DDD, ctx.Config.Prefix)

			return ctx.ReplyQuoted(msg)
		},
	})

	// !clima <cidade>
	r.Register(&Command{
		Name:        "clima",
		Aliases:     []string{"tempo", "previsao"},
		Description: "Consulta a previsão do tempo atual para uma cidade",
		Category:    "Utilitários",
		Handler: func(ctx *Context) error {
			if len(ctx.Args) == 0 {
				return ctx.ReplyQuoted(fmt.Sprintf("⛅ Uso correto: `%sclima [nome da cidade]`\nExemplo: `%sclima São Paulo`", ctx.Config.Prefix, ctx.Config.Prefix))
			}

			cidade := strings.TrimSpace(strings.Join(ctx.Args, " "))
			_ = ctx.React("⛅")

			encoded := url.QueryEscape(cidade)
			reqURL := fmt.Sprintf("https://wttr.in/%s?format=%%l:+%%C+%%t+(Sensacao+%%f)+|++%%w+%%h&lang=pt", encoded)

			req, err := http.NewRequest("GET", reqURL, nil)
			if err != nil {
				return ctx.ReplyQuoted(fmt.Sprintf("❌ Erro ao criar requisição: %v", err))
			}
			req.Header.Set("User-Agent", "curl/7.68.0")

			resp, err := client.Do(req)
			if err != nil {
				return ctx.ReplyQuoted(fmt.Sprintf("❌ Erro ao buscar previsão do tempo: %v", err))
			}
			defer resp.Body.Close()

			body, err := io.ReadAll(resp.Body)
			if err != nil || len(body) == 0 || strings.Contains(string(body), "Unknown location") {
				_ = ctx.React("❌")
				return ctx.ReplyQuoted(fmt.Sprintf("⚠️ Não foi possível encontrar a cidade *%s*.", cidade))
			}

			weatherStr := strings.TrimSpace(string(body))
			_ = ctx.React("☀️")
			msg := fmt.Sprintf("🌦️ *PREVISÃO DO TEMPO* 🌦️\n\n📍 Local: *%s*\n🌤️ Dados: %s", cidade, weatherStr)
			return ctx.ReplyQuoted(msg)
		},
	})
}
