package commands

import (
	"fmt"
	"strings"

	"caipirinha/internal/storage"
)

// Feature group keys that can be toggled per group via /desativar <modulo> and /ativar <modulo>
var featureModuleAliases = map[string]string{
	"rpg":        "rpg",
	"economia":   "economia",
	"economy":    "economia",
	"jogos":      "jogos",
	"games":      "jogos",
	"aura":       "aura",
	"ia":         "ia",
	"ai":         "ia",
	"social":     "social",
	"midia":      "midia",
	"mídia":      "midia",
	"downloads":  "midia",
	"figurinhas": "figurinhas",
	"stickers":   "figurinhas",
}

// protectedToggleCommands cannot be disabled so admins never lock themselves out
var protectedToggleCommands = map[string]bool{
	"ativar":      true,
	"desativar":   true,
	"desativados": true,
	"help":        true,
	"ping":        true,
}

func commandModules(cmd *Command) []string {
	if cmd == nil {
		return nil
	}
	var mods []string
	switch cmd.Category {
	case "Economia & RPG":
		mods = append(mods, "rpg", "economia")
	case "Jogos", "Jogos & RPG":
		mods = append(mods, "rpg", "jogos")
	case "Chat & IA", "Chat & Voz":
		mods = append(mods, "ia")
	case "Social & Diversão":
		mods = append(mods, "social")
	case "Mídia":
		mods = append(mods, "midia")
	case "Figurinhas & Texto", "Memes & Imagens":
		mods = append(mods, "figurinhas")
	}
	if cmd.Name == "aura" || cmd.Name == "daraura" || cmd.Name == "tiraraura" {
		mods = append(mods, "aura", "rpg")
	}
	return mods
}

// IsCommandDisabledInGroup checks if a command or one of its modules is disabled in groupJID
func IsCommandDisabledInGroup(db *storage.DB, groupJID string, cmd *Command) (bool, string) {
	if db == nil || groupJID == "" || cmd == nil || protectedToggleCommands[cmd.Name] {
		return false, ""
	}
	disabledList, err := db.ListGroupDisabledFeatures(groupJID)
	if err != nil || len(disabledList) == 0 {
		return false, ""
	}
	disabledSet := make(map[string]bool, len(disabledList))
	for _, k := range disabledList {
		disabledSet[k] = true
	}
	if disabledSet["cmd:"+cmd.Name] {
		return true, fmt.Sprintf("comando `%s` desativado", cmd.Name)
	}
	for _, mod := range commandModules(cmd) {
		if disabledSet["mod:"+mod] {
			return true, fmt.Sprintf("módulo `%s` desativado", mod)
		}
	}
	return false, ""
}

func resolveToggleTarget(r *Registry, raw string) (featureKey string, displayLabel string, errMsg string) {
	clean := strings.ToLower(strings.TrimSpace(raw))
	clean = strings.TrimLeft(clean, "/!.")
	if clean == "" {
		return "", "", "informe o nome de um comando ou módulo"
	}
	if mod, ok := featureModuleAliases[clean]; ok {
		return "mod:" + mod, fmt.Sprintf("módulo *%s*", mod), ""
	}
	if cmd := r.Get(clean); cmd != nil {
		if protectedToggleCommands[cmd.Name] {
			return "", "", fmt.Sprintf("o comando `%s` é protegido e não pode ser desativado", cmd.Name)
		}
		return "cmd:" + cmd.Name, fmt.Sprintf("comando *%s*", cmd.Name), ""
	}
	return "", "", fmt.Sprintf("comando ou módulo `%s` não encontrado", clean)
}

func registerToggleCommands(r *Registry) {
	r.Register(&Command{
		Name:         "desativar",
		Aliases:      []string{"disable", "desligar"},
		Description:  "Desativa um comando ou módulo inteiro neste grupo (ex: /desativar rpg, /desativar assaltar)",
		Category:     "Administração",
		RequireGroup: true,
		RequireAdmin: true,
		Handler: func(ctx *Context) error {
			if len(ctx.Args) == 0 {
				return ctx.ReplyQuoted(fmt.Sprintf(
					"⚙️ *DESATIVAR COMANDOS OU MÓDULOS*\n\n"+
						"Use: `%sdesativar <comando ou módulo>`\n\n"+
						"📦 *Módulos disponíveis:*\n"+
						"• `rpg` (Economia, Jogos, Loja, D20 e Aura)\n"+
						"• `economia` | `jogos` | `aura`\n"+
						"• `ia` | `social` | `midia` | `figurinhas`\n\n"+
						"💡 *Exemplos:*\n"+
						"• `%sdesativar rpg`\n"+
						"• `%sdesativar assaltar`\n"+
						"• `%sdesativados` (ver o que está desligado)",
					ctx.Config.Prefix, ctx.Config.Prefix, ctx.Config.Prefix, ctx.Config.Prefix,
				))
			}

			key, label, errMsg := resolveToggleTarget(ctx.Registry, ctx.Args[0])
			if errMsg != "" {
				return ctx.ReplyQuoted("⚠️ " + errMsg + ".")
			}

			if err := ctx.Storage.DisableGroupFeature(ctx.Chat.String(), key); err != nil {
				return ctx.ReplyQuoted(fmt.Sprintf("❌ Erro ao salvar configuração: %v", err))
			}
			_ = ctx.React("🔇")
			return ctx.ReplyQuoted(fmt.Sprintf("🔇 %s foi *desativado* neste grupo!\nPara reativar quando quiser, use `%sativar %s`.", label, ctx.Config.Prefix, strings.TrimLeft(strings.ToLower(ctx.Args[0]), "/!.")))
		},
	})

	r.Register(&Command{
		Name:         "ativar",
		Aliases:      []string{"enable", "ligar"},
		Description:  "Reativa um comando ou módulo previamente desativado neste grupo",
		Category:     "Administração",
		RequireGroup: true,
		RequireAdmin: true,
		Handler: func(ctx *Context) error {
			if len(ctx.Args) == 0 {
				return ctx.ReplyQuoted(fmt.Sprintf("⚠️ Informe o comando ou módulo para reativar.\nExemplo: `%sativar rpg` ou `%sativar assaltar`", ctx.Config.Prefix, ctx.Config.Prefix))
			}

			key, label, errMsg := resolveToggleTarget(ctx.Registry, ctx.Args[0])
			if errMsg != "" {
				return ctx.ReplyQuoted("⚠️ " + errMsg + ".")
			}

			if err := ctx.Storage.EnableGroupFeature(ctx.Chat.String(), key); err != nil {
				return ctx.ReplyQuoted(fmt.Sprintf("❌ Erro ao salvar configuração: %v", err))
			}
			_ = ctx.React("✅")
			return ctx.ReplyQuoted(fmt.Sprintf("✅ %s foi *reativado* neste grupo!", label))
		},
	})

	r.Register(&Command{
		Name:         "desativados",
		Aliases:      []string{"disabled", "bloqueados"},
		Description:  "Lista os comandos e módulos desativados neste grupo",
		Category:     "Administração",
		RequireGroup: true,
		RequireAdmin: true,
		Handler: func(ctx *Context) error {
			list, err := ctx.Storage.ListGroupDisabledFeatures(ctx.Chat.String())
			if err != nil {
				return ctx.ReplyQuoted("❌ Erro ao consultar itens desativados.")
			}
			if len(list) == 0 {
				return ctx.ReplyQuoted("✅ Todos os comandos e módulos estão *ativos* neste grupo!")
			}
			var sb strings.Builder
			sb.WriteString("🔇 *DESATIVADOS NESTE GRUPO:*\n\n")
			for _, k := range list {
				if strings.HasPrefix(k, "mod:") {
					sb.WriteString(fmt.Sprintf("• 📦 Módulo: `%s`\n", strings.TrimPrefix(k, "mod:")))
				} else if strings.HasPrefix(k, "cmd:") {
					sb.WriteString(fmt.Sprintf("• 🔧 Comando: `%s%s`\n", ctx.Config.Prefix, strings.TrimPrefix(k, "cmd:")))
				}
			}
			sb.WriteString(fmt.Sprintf("\n💡 Para reativar: `%sativar <nome>`", ctx.Config.Prefix))
			return ctx.ReplyQuoted(sb.String())
		},
	})
}
