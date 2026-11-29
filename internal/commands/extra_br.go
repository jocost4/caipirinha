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

type currencyQuote struct {
	Code       string `json:"code"`
	Codein     string `json:"codein"`
	Name       string `json:"name"`
	High       string `json:"high"`
	Low        string `json:"low"`
	VarBid     string `json:"varBid"`
	PctChange  string `json:"pctChange"`
	Bid        string `json:"bid"`
	Ask        string `json:"ask"`
	CreateDate string `json:"create_date"`
}

type awesomeQuoteResponse struct {
	USDBRL currencyQuote `json:"USDBRL"`
	EURBRL currencyQuote `json:"EURBRL"`
	BTCBRL currencyQuote `json:"BTCBRL"`
}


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

			if resp.StatusCode != http.StatusOK {
				_ = ctx.React("❌")
				return ctx.ReplyQuoted(fmt.Sprintf("⚠️ Serviço externo indisponível no momento (HTTP %d).", resp.StatusCode))
			}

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

			if resp.StatusCode != http.StatusOK {
				_ = ctx.React("❌")
				return ctx.ReplyQuoted(fmt.Sprintf("⚠️ Serviço externo indisponível no momento (HTTP %d).", resp.StatusCode))
			}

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
	// !cotacao / !dolar / !moedas
	r.Register(&Command{
		Name:        "cotacao",
		Aliases:     []string{"dolar", "moedas", "cambio", "euro", "btc"},
		Description: "Consulta a cotação em tempo real de Dólar, Euro e Bitcoin",
		Category:    "Utilitários",
		Handler: func(ctx *Context) error {
			_ = ctx.React("📈")
			resp, err := client.Get("https://economia.awesomeapi.com.br/last/USD-BRL,EUR-BRL,BTC-BRL")
			if err != nil {
				return ctx.ReplyQuoted(fmt.Sprintf("❌ Erro ao consultar cotações: %v", err))
			}
			defer resp.Body.Close()

			if resp.StatusCode != http.StatusOK {
				_ = ctx.React("❌")
				return ctx.ReplyQuoted(fmt.Sprintf("⚠️ Serviço externo indisponível no momento (HTTP %d).", resp.StatusCode))
			}

			body, err := io.ReadAll(resp.Body)
			if err != nil {
				return ctx.ReplyQuoted("❌ Falha ao ler dados da cotação.")
			}

			var quotes awesomeQuoteResponse
			if err := json.Unmarshal(body, &quotes); err != nil {
				return ctx.ReplyQuoted("❌ Erro ao processar dados de cotação.")
			}

			formatMoney := func(valStr string) string {
				var f float64
				fmt.Sscanf(valStr, "%f", &f)
				return fmt.Sprintf("%.2f", f)
			}

			msg := fmt.Sprintf("📈 *MERCADO FINANCEIRO*\n\n"+
				"💵 *Dólar Comercial (USD)*\n"+
				"├ 💰 Valor: *R$ %s*\n"+
				"├ 📊 Variação: *%s%%*\n"+
				"└ 📈 Máx: R$ %s | 📉 Mín: R$ %s\n\n"+
				"💶 *Euro (EUR)*\n"+
				"├ 💰 Valor: *R$ %s*\n"+
				"├ 📊 Variação: *%s%%*\n"+
				"└ 📈 Máx: R$ %s | 📉 Mín: R$ %s\n\n"+
				"🪙 *Bitcoin (BTC)*\n"+
				"├ 💰 Valor: *R$ %s*\n"+
				"├ 📊 Variação: *%s%%*\n"+
				"└ 📈 Máx: R$ %s | 📉 Mín: R$ %s\n\n"+
				"🕒 *Atualizado:* %s",
				formatMoney(quotes.USDBRL.Bid), quotes.USDBRL.PctChange, formatMoney(quotes.USDBRL.High), formatMoney(quotes.USDBRL.Low),
				formatMoney(quotes.EURBRL.Bid), quotes.EURBRL.PctChange, formatMoney(quotes.EURBRL.High), formatMoney(quotes.EURBRL.Low),
				formatMoney(quotes.BTCBRL.Bid), quotes.BTCBRL.PctChange, formatMoney(quotes.BTCBRL.High), formatMoney(quotes.BTCBRL.Low),
				quotes.USDBRL.CreateDate)

			return ctx.ReplyQuoted(msg)
		},
	})
}
