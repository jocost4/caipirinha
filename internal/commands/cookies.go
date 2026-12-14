package commands

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func RegisterCookiesCommand(r *Registry) {
	r.Register(&Command{
		Name:         "cookies",
		Aliases:      []string{"cookie", "setcookies"},
		Description:  "Gerencia e atualiza os cookies de autenticação do yt-dlp (YouTube, Instagram, X/Twitter)",
		Category:     "owner",
		RequireOwner: false,
		Handler:      handleCookiesCommand,
	})
}

func isAuthorizedCookieManager(ctx *Context) bool {
	if ctx.IsOwner {
		return true
	}
	raw := strings.TrimSpace(os.Getenv("COOKIE_MANAGERS"))
	if raw == "" {
		return false
	}
	candidates := []string{
		ctx.Sender.ToNonAD().User,
		ctx.GetUserPhone(ctx.Sender),
	}
	if ctx.Event != nil && !ctx.Event.Info.SenderAlt.IsEmpty() {
		candidates = append(candidates, ctx.Event.Info.SenderAlt.ToNonAD().User)
	}
	for _, entry := range strings.Split(raw, ",") {
		allowed := strings.TrimPrefix(strings.TrimSpace(entry), "+")
		if allowed == "" {
			continue
		}
		for _, cand := range candidates {
			c := strings.TrimPrefix(strings.TrimSpace(cand), "+")
			if c == "" {
				continue
			}
			if c == allowed || strings.Contains(c, allowed) || strings.Contains(allowed, c) {
				return true
			}
			if len(allowed) >= 8 && len(c) >= 8 && allowed[len(allowed)-8:] == c[len(c)-8:] {
				return true
			}
		}
	}
	return false
}

func getCookiesFilePath() string {
	if p := os.Getenv("YTDLP_COOKIES"); p != "" {
		return p
	}
	if _, err := os.Stat("cookies.txt"); err == nil {
		return "cookies.txt"
	}
	if _, err := os.Stat("caipirinha/cookies.txt"); err == nil {
		return "caipirinha/cookies.txt"
	}
	return "cookies.txt"
}

func handleCookiesCommand(ctx *Context) error {
	if !isAuthorizedCookieManager(ctx) {
		return ctx.ReplyQuoted("⛔ Comando restrito ao proprietário ou gerentes de cookies autorizados.")
	}
	cookiePath := getCookiesFilePath()

	forceReplace := false
	var filteredArgs []string
	for _, arg := range ctx.Args {
		low := strings.ToLower(arg)
		if low == "--replace" || low == "-r" || low == "substituir" || low == "reset" {
			forceReplace = true
		} else {
			filteredArgs = append(filteredArgs, arg)
		}
	}

	rawBody := strings.TrimSpace(ctx.Body)
	for _, flag := range []string{"--replace", "-r", "substituir", "reset"} {
		if strings.HasPrefix(strings.ToLower(rawBody), flag+" ") || strings.EqualFold(rawBody, flag) {
			rawBody = strings.TrimSpace(rawBody[len(flag):])
		}
	}

	rawText := rawBody
	if rawText == "" {
		rawText = strings.TrimSpace(strings.Join(filteredArgs, " "))
	}
	if strings.EqualFold(rawText, "status") || strings.EqualFold(rawText, "info") {
		return sendCookiesStatus(ctx, cookiePath)
	}

	if isCookieContent(rawText) {
		if !strings.Contains(rawText, "\t") && !strings.Contains(rawText, "\n") && (strings.Contains(rawText, "TRUE") || strings.Contains(rawText, "FALSE")) {
			fields := strings.Fields(rawText)
			if len(fields) >= 7 {
				rawText = strings.Join(fields[:6], "\t") + "\t" + strings.Join(fields[6:], " ")
			}
		}
		return saveCookiesData(ctx, cookiePath, []byte(rawText), forceReplace)
	}

	quoted := ctx.GetQuotedMessage()
	if quoted != nil {
		if text := quoted.GetConversation(); text != "" {
			if isCookieContent(text) {
				return saveCookiesData(ctx, cookiePath, []byte(text), forceReplace)
			}
		}
		if ext := quoted.GetExtendedTextMessage(); ext != nil && ext.GetText() != "" {
			if isCookieContent(ext.GetText()) {
				return saveCookiesData(ctx, cookiePath, []byte(ext.GetText()), forceReplace)
			}
		}

		if docMsg := quoted.GetDocumentMessage(); docMsg != nil {
			_ = ctx.React("⏳")
			downCtx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()

			data, err := ctx.Client.Download(downCtx, docMsg)
			if err != nil {
				_ = ctx.React("❌")
				return ctx.ReplyQuoted(fmt.Sprintf("❌ Falha ao baixar o arquivo anexado: %v", err))
			}
			return saveCookiesData(ctx, cookiePath, data, forceReplace)
		}
	}

	if ctx.Event != nil && ctx.Event.Message != nil {
		unwrapped := UnwrapMessage(ctx.Event.Message)
		if unwrapped != nil {
			if docMsg := unwrapped.GetDocumentMessage(); docMsg != nil {
				_ = ctx.React("⏳")
				downCtx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
				defer cancel()

				data, err := ctx.Client.Download(downCtx, docMsg)
				if err != nil {
					_ = ctx.React("❌")
					return ctx.ReplyQuoted(fmt.Sprintf("❌ Falha ao baixar o arquivo anexado: %v", err))
				}
				return saveCookiesData(ctx, cookiePath, data, forceReplace)
			}
		}
	}

	return sendCookiesStatus(ctx, cookiePath)
}

func isCookieContent(content string) bool {
	return strings.Contains(content, "Netscape") ||
		strings.Contains(content, ".youtube.com") ||
		strings.Contains(content, ".instagram.com") ||
		strings.Contains(content, ".google.com") ||
		strings.Contains(content, "#HttpOnly_") ||
		strings.Contains(content, "\tTRUE\t") ||
		strings.Contains(content, "\tFALSE\t")
}

func sendCookiesStatus(ctx *Context, cookiePath string) error {
	p := ctx.Config.Prefix

	info, err := os.Stat(cookiePath)
	if os.IsNotExist(err) {
		msg := "🍪 *STATUS DOS COOKIES:*\n\n" +
			"❌ *Nenhum arquivo `cookies.txt` ativo no momento.*\n\n" +
			"💡 *COMO ATUALIZAR:*\n" +
			"• Envie `" + p + "cookies` respondendo ao arquivo `cookies.txt`\n" +
			"• Ou cole o texto Netscape diretamente após o comando:\n" +
			"`" + p + "cookies # Netscape HTTP Cookie File...`"
		return ctx.ReplyQuoted(msg)
	}

	file, err := os.Open(cookiePath)
	if err != nil {
		return ctx.ReplyQuoted(fmt.Sprintf("❌ Erro ao ler `%s`: %v", cookiePath, err))
	}
	defer file.Close()

	hasYouTube := false
	hasInstagram := false
	hasInstagramSession := false
	hasTwitter := false
	hasGoogle := false
	countLines := 0

	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := scanner.Text()
		countLines++
		low := strings.ToLower(line)
		if strings.Contains(low, "youtube.com") {
			hasYouTube = true
		}
		if strings.Contains(low, "instagram.com") {
			hasInstagram = true
			if strings.Contains(low, "sessionid") {
				hasInstagramSession = true
			}
		}
		if strings.Contains(low, "twitter.com") || strings.Contains(low, "x.com") {
			hasTwitter = true
		}
		if strings.Contains(low, "google.com") {
			hasGoogle = true
		}
	}

	statusYT := "❌ Não presente"
	if hasYouTube {
		statusYT = "🟢 Autenticado"
	}
	statusIG := "⚪ Opcional / Não presente"
	if hasInstagram {
		if hasInstagramSession {
			statusIG = "🟢 Autenticado (sessão ativa)"
		} else {
			statusIG = "🟡 Presente (sem login / falta sessionid)"
		}
	}
	statusTW := "⚪ Opcional / Não presente"
	if hasTwitter {
		statusTW = "🟢 Presente"
	}
	statusGoogle := "⚪ Ausente"
	if hasGoogle {
		statusGoogle = "🟢 Presente"
	}

	modTime := info.ModTime().Format("02/01/2006 15:04:05")
	sizeKB := float64(info.Size()) / 1024.0

	msg := fmt.Sprintf(
		"🍪 *STATUS DOS COOKIES (`%s`):*\n\n"+
			"📁 *Arquivo:* `%s`\n"+
			"⚖️ *Tamanho:* `%.2f KB` (%d linhas)\n"+
			"🕒 *Modificado:* `%s`\n\n"+
			"🌐 *DOMÍNIOS DETECTADOS:*\n"+
			"• *YouTube:* %s\n"+
			"• *Google:* %s\n"+
			"• *Instagram:* %s\n"+
			"• *X / Twitter:* %s\n\n"+
			"💡 *COMO ATUALIZAR:*\n"+
			"• Envie `%scookies` respondendo ao arquivo `cookies.txt` anexado.\n"+
			"• O bot mescla novos cookies automaticamente (não apaga os do YouTube ao adicionar Instagram).\n"+
			"• Use `%scookies --replace` para sobrescrever tudo do zero se desejar.",
		filepath.Base(cookiePath), filepath.Base(cookiePath), sizeKB, countLines, modTime,
		statusYT, statusGoogle, statusIG, statusTW, p, p,
	)

	return ctx.ReplyQuoted(msg)
}

func mergeCookies(existing, incoming string) string {
	incomingDomains := make(map[string]bool)
	for _, line := range strings.Split(incoming, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || (strings.HasPrefix(trimmed, "#") && !strings.HasPrefix(trimmed, "#HttpOnly_")) {
			continue
		}
		parts := strings.Split(trimmed, "\t")
		if len(parts) >= 1 {
			dom := strings.ToLower(strings.TrimPrefix(strings.TrimPrefix(strings.TrimSpace(parts[0]), "#HttpOnly_"), "."))
			if dom != "" {
				incomingDomains[dom] = true
			}
		}
	}

	var keptLines []string
	for _, line := range strings.Split(existing, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || (strings.HasPrefix(trimmed, "#") && !strings.HasPrefix(trimmed, "#HttpOnly_")) {
			continue
		}
		parts := strings.Split(trimmed, "\t")
		if len(parts) >= 1 {
			dom := strings.ToLower(strings.TrimPrefix(strings.TrimPrefix(strings.TrimSpace(parts[0]), "#HttpOnly_"), "."))
			replaced := false
			for inDom := range incomingDomains {
				if dom == inDom || strings.HasSuffix(dom, "."+inDom) || strings.HasSuffix(inDom, "."+dom) {
					replaced = true
					break
				}
			}
			if !replaced {
				keptLines = append(keptLines, line)
			}
		}
	}

	var sb strings.Builder
	sb.WriteString("# Netscape HTTP Cookie File\n# Generated & Merged by Caipirinha Bot\n\n")
	if len(keptLines) > 0 {
		sb.WriteString("# --- Preserved cookies from other platforms ---\n")
		sb.WriteString(strings.Join(keptLines, "\n"))
		sb.WriteString("\n\n")
	}
	sb.WriteString("# --- New / updated cookies ---\n")
	for _, line := range strings.Split(incoming, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || (strings.HasPrefix(trimmed, "#") && !strings.HasPrefix(trimmed, "#HttpOnly_")) {
			continue
		}
		sb.WriteString(line)
		sb.WriteString("\n")
	}
	return sb.String()
}

func saveCookiesData(ctx *Context, targetPath string, data []byte, forceReplace bool) error {
	_ = ctx.React("⏳")

	content := strings.TrimSpace(string(data))
	if len(content) == 0 {
		_ = ctx.React("❌")
		return ctx.ReplyQuoted("❌ O conteúdo dos cookies está vazio!")
	}

	if !isCookieContent(content) {
		_ = ctx.React("⚠️")
		return ctx.ReplyQuoted("⚠️ O texto fornecido não parece ser um arquivo Netscape HTTP Cookie válido. Exporte usando a extensão Cookie-Editor em formato Netscape.")
	}

	if !forceReplace {
		if existingBytes, err := os.ReadFile(targetPath); err == nil && len(existingBytes) > 0 {
			content = mergeCookies(string(existingBytes), content)
		}
	}

	if !strings.HasPrefix(content, "# Netscape HTTP Cookie File") {
		content = "# Netscape HTTP Cookie File\n# This file was generated by Caipirinha Bot\n" + content
	}

	err := os.WriteFile(targetPath, []byte(content), 0600)
	if err != nil {
		_ = ctx.React("❌")
		return ctx.ReplyQuoted(fmt.Sprintf("❌ Erro ao salvar arquivo `%s`: %v", targetPath, err))
	}

	hasYT := strings.Contains(strings.ToLower(content), "youtube.com")
	hasYTSession := hasYT && (strings.Contains(content, "LOGIN_INFO") || strings.Contains(content, "SAPISID") || strings.Contains(content, "\tSID\t"))
	hasIG := strings.Contains(strings.ToLower(content), "instagram.com")
	hasIGSession := hasIG && strings.Contains(strings.ToLower(content), "sessionid")
	hasTW := strings.Contains(strings.ToLower(content), "twitter.com") || strings.Contains(strings.ToLower(content), "x.com")
	hasGoogle := strings.Contains(strings.ToLower(content), "google.com")

	statYT := "⚪ Não presente"
	if hasYT {
		if hasYTSession {
			statYT = "🟢 Autenticado (sessão ativa)"
		} else {
			statYT = "🟡 Presente (sem login / falta LOGIN_INFO)"
		}
	}
	statIG := "⚪ Não presente"
	if hasIG {
		if hasIGSession {
			statIG = "🟢 Autenticado (sessão ativa)"
		} else {
			statIG = "🟡 Presente (sem login / falta sessionid)"
		}
	}
	statTW := "⚪ Não presente"
	if hasTW {
		statTW = "🟢 Ativo"
	}
	statGoogle := "⚪ Não presente"
	if hasGoogle {
		statGoogle = "🟢 Ativo"
	}

	_ = ctx.React("✅")
	actionText := "MESCLADOS COM SUCESSO"
	if forceReplace {
		actionText = "SUBSTITUÍDOS INTEGRALMENTE (--replace)"
	}

	return ctx.ReplyQuoted(fmt.Sprintf(
		"✅ *COOKIES %s!*\n\n"+
			"📁 *Arquivo:* `%s`\n"+
			"⚖️ *Tamanho:* `%.2f KB`\n"+
			"🕒 *Aplicado em:* `%s`\n\n"+
			"🌐 *DOMÍNIOS ATIVOS AGORA:*\n"+
			"• *YouTube:* %s\n"+
			"• *Instagram:* %s\n"+
			"• *X / Twitter:* %s\n"+
			"• *Google:* %s\n\n"+
			"💡 *Segurança:* Os cookies anteriores de outras plataformas foram preservados com sucesso!",
		actionText, filepath.Base(targetPath), float64(len(content))/1024.0, time.Now().Format("02/01/2006 15:04:05"),
		statYT, statIG, statTW, statGoogle,
	))
}
