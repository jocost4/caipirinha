package commands

import (
	"fmt"
	"strings"
	"unicode"
)

func registerPrefixCommand(r *Registry) {
	r.Register(&Command{
		Name:         "setprefix",
		Aliases:      []string{"prefix", "prefixo"},
		Description:  "Define ou altera o prefixo de comandos exclusivo para este grupo",
		Category:     "Administração",
		RequireGroup: true,
		RequireAdmin: true,
		Handler: func(ctx *Context) error {
			current := ""
			if ctx.Storage != nil {
				current = ctx.Storage.GetGroupPrefix(ctx.Chat.String())
			}
			defaultPrefix := "/"
			if ctx.Config != nil && ctx.Config.Prefix != "" {
				defaultPrefix = ctx.Config.Prefix
			}

			if len(ctx.Args) == 0 {
				active := current
				if active == "" {
					active = defaultPrefix + " (padrão)"
				}
				pfx := ctx.GetPrefix()
				msg := "⚙️ *CONFIGURAÇÃO DE PREFIXO DO GRUPO*\n\n" +
					fmt.Sprintf("📌 *Prefixo Ativo:* `%s`\n", active) +
					fmt.Sprintf("🌐 *Prefixo Padrão Global:* `%s`\n\n", defaultPrefix) +
					"💡 *Como alterar:*\n" +
					fmt.Sprintf("• Definir novo prefixo: `%ssetprefix <símbolo>` (ex: `%ssetprefix !`)\n", pfx, pfx) +
					fmt.Sprintf("• Restaurar prefixo padrão: `%ssetprefix reset` ou `%ssetprefix padrão`", pfx, pfx)
				return ctx.ReplyQuoted(msg)
			}

			arg := strings.TrimSpace(ctx.Args[0])
			argLower := strings.ToLower(arg)
			if argLower == "reset" || argLower == "default" || argLower == "padrao" || argLower == "padrão" {
				if ctx.Storage != nil {
					_ = ctx.Storage.SetGroupPrefix(ctx.Chat.String(), "")
				}
				return ctx.ReplyQuoted(fmt.Sprintf("✅ *Prefixo restaurado com sucesso!*\nEste grupo agora responde ao prefixo padrão `%s`.", defaultPrefix))
			}

			if len(arg) > 5 {
				return ctx.ReplyQuoted("⚠️ *Prefixo inválido:* O prefixo deve ter no máximo 5 caracteres.")
			}

			for _, ch := range arg {
				if unicode.IsSpace(ch) {
					return ctx.ReplyQuoted("⚠️ *Prefixo inválido:* O prefixo não pode conter espaços ou quebras de linha.")
				}
			}

			if ctx.Storage != nil {
				err := ctx.Storage.SetGroupPrefix(ctx.Chat.String(), arg)
				if err != nil {
					return ctx.ReplyQuoted("❌ Erro ao salvar o novo prefixo do grupo.")
				}
			}

			_ = ctx.React("✅")
			return ctx.ReplyQuoted(fmt.Sprintf("🔒 *Prefixo do grupo travado com sucesso!*\n\nA partir de agora, neste grupo o bot responderá *exclusivamente* ao prefixo: `%s`\n\nExemplo: `%smenu`", arg, arg))
		},
	})
}
