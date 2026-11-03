package commands

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/skip2/go-qrcode"
)

func RegisterExtraUtilCommands(r *Registry) {
	// QR Code Generator
	r.Register(&Command{
		Name:        "qr",
		Aliases:     []string{"qrcode", "gerarqrc"},
		Description: "Gera um QR Code em imagem a partir de um texto ou link",
		Category:    "Utilitários",
		Handler: func(ctx *Context) error {
			text := ctx.Body
			if text == "" && len(ctx.Args) > 0 {
				text = strings.Join(ctx.Args, " ")
			}
			if text == "" {
				return ctx.ReplyQuoted(fmt.Sprintf("⚠️ Informe o texto ou link para gerar o QR Code.\nExemplo: `%sqr https://google.com`", ctx.Config.Prefix))
			}

			_ = ctx.React("⏳")
			pngBytes, err := qrcode.Encode(text, qrcode.Medium, 512)
			if err != nil {
				return ctx.ReplyQuoted(fmt.Sprintf("❌ Erro ao gerar QR Code: %v", err))
			}

			err = ctx.SendImageQuoted(pngBytes, "image/png", ctx.FormatCaption(fmt.Sprintf("📱 *QR Code Gerado:*\n%s", text)))
			if err != nil {
				return ctx.ReplyQuoted(fmt.Sprintf("❌ Erro ao enviar imagem do QR Code: %v", err))
			}

			_ = ctx.React("✨")
			return nil
		},
	})

	// Link Direto WhatsApp (Wa.me)
	r.Register(&Command{
		Name:        "wame",
		Aliases:     []string{"linkwa", "walink"},
		Description: "Gera um link direto wa.me para o contato mencionado ou número",
		Category:    "Utilitários",
		Handler: func(ctx *Context) error {
			targets := getTargetJIDs(ctx)
			if len(targets) > 0 {
				num := ctx.GetUserPhone(targets[0])
				_ = ctx.React("🔗")
				return ctx.ReplyQuoted(fmt.Sprintf("🔗 *Link direto do WhatsApp:*\nhttps://wa.me/%s", num))
			}

			re := regexp.MustCompile(`\d{8,15}`)
			for _, arg := range ctx.Args {
				match := re.FindString(arg)
				if match != "" {
					_ = ctx.React("🔗")
					return ctx.ReplyQuoted(fmt.Sprintf("🔗 *Link direto do WhatsApp:*\nhttps://wa.me/%s", match))
				}
			}

			_ = ctx.React("🔗")
			return ctx.ReplyQuoted(fmt.Sprintf("🔗 *Seu link direto:*\nhttps://wa.me/%s", ctx.GetUserPhone(ctx.Sender)))
		},
	})
}
