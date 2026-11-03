package commands

import (
	"fmt"
	"math/rand"
	"strings"
	"sync"
	"time"
)

type marriageProposal struct {
	proposerJID string
	timestamp   time.Time
}

var (
	marriageMutex    sync.Mutex
	pendingMarriages = make(map[string]marriageProposal)
)

func RegisterSocialCommands(r *Registry) {
	// !ship / !casal
	r.Register(&Command{
		Name:        "ship",
		Aliases:     []string{"amor", "shippar", "calcamor"},
		Description: "Calcula o medidor de amor e compatibilidade entre duas pessoas",
		Category:    "Social & Diversão",
		Handler: func(ctx *Context) error {
			targets := getTargetJIDs(ctx)
			var p1, p2 string

			if len(targets) >= 2 {
				p1 = ctx.GetUserPhone(targets[0])
				p2 = ctx.GetUserPhone(targets[1])
			} else if len(targets) == 1 {
				p1 = ctx.GetUserPhone(ctx.Sender)
				p2 = ctx.GetUserPhone(targets[0])
			} else if len(ctx.Args) >= 2 {
				p1 = ctx.Args[0]
				p2 = ctx.Args[1]
			} else if len(ctx.Args) == 1 {
				p1 = ctx.GetUserPhone(ctx.Sender)
				p2 = ctx.Args[0]
			} else {
				return ctx.ReplyQuoted("❤️ Mencione ou digite o nome de uma ou duas pessoas para shippar! Exemplo: `!ship @usuario`")
			}

			_ = ctx.React("💘")

			// Deterministic seed based on sorted names so results stay consistent for a pair today
			combined := p1 + ":" + p2
			if p1 > p2 {
				combined = p2 + ":" + p1
			}
			hash := 0
			for _, c := range combined {
				hash = int(c) + ((hash << 5) - hash)
			}
			uHash := uint(hash)
			percent := int(uHash % 101)

			// Build progress bar (10 blocks)
			filled := percent / 10
			empty := 10 - filled
			bar := strings.Repeat("█", filled) + strings.Repeat("░", empty)

			var comment string
			switch {
			case percent <= 15:
				comment = "💔 Vixi... Incompatibilidade total! É melhor continuarem apenas como estranhos."
			case percent <= 35:
				comment = "👀 Amizade colorida no máximo. Romance aqui vai dar faísca errada!"
			case percent <= 55:
				comment = "🤔 Tem um clima no ar, mas alguém vai precisar tomar coragem primeiro."
			case percent <= 75:
				comment = "🔥 O romance tá esquentando! Combinação ótima, rola até casamento de cartório!"
			case percent <= 95:
				comment = "💍 Almas gêmeas detectadas! O amor de vocês foi escrito nas estrelas!"
			default:
				comment = "💖 PERFEIÇÃO ABSOLUTA (100%)! Preparem o buquê e os padrinhos agora mesmo!"
			}

			msg := fmt.Sprintf("💘 ─── *MEDIDOR DE AMOR (SHIP)* ─── 💘\n\n"+
				"👩❤️👨 *Casal:* @%s & @%s\n"+
				"📊 *Compatibilidade:* *%d%%*\n\n"+
				"[%s]\n\n"+
				"📜 *Diagnóstico dos Astros:*\n_%s_\n"+
				"\n────────────────────────────\n"+
				"🔥 *Próximo passo:* Mande um beijo com `%sbeijar @%s`!",
				p1, p2, percent, bar, comment, ctx.Config.Prefix, p2)

			return ctx.ReplyQuoted(msg)
		},
	})

	// !gado / !gadometro
	r.Register(&Command{
		Name:        "gado",
		Aliases:     []string{"gadometro", "corno", "cornometro"},
		Description: "Mede a porcentagem de gado/gado-mestre de um participante",
		Category:    "Social & Diversão",
		Handler: func(ctx *Context) error {
			target := ctx.GetUserPhone(ctx.Sender)
			targets := getTargetJIDs(ctx)
			if len(targets) > 0 {
				target = ctx.GetUserPhone(targets[0])
			} else if len(ctx.Args) > 0 {
				target = ctx.Args[0]
			}

			_ = ctx.React("🐂")
			percent := rand.Intn(101)

			var desc string
			switch {
			case percent <= 20:
				desc = "Coração blindado de ferro! Não gasta 1 centavo com elogio furado."
			case percent <= 50:
				desc = "Gado moderado. Curte os stories mas ainda finge desinteresse."
			case percent <= 80:
				desc = "Gado clássico! Manda 'bom dia meu raio de sol' e responde em 2 segundos."
			default:
				desc = "🚨 GADO MESTRE SUPREMO! Já comprou aliança no primeiro encontro e pasta na frente de casa!"
			}

			msg := fmt.Sprintf("🐂 *GADÔMETRO OFICIAL* 🐂\n\n"+
				"👤 Avaliado: @%s\n"+
				"📊 Nível: *%d%%*\n"+
				"📢 Veredito: %s", target, percent, desc)
			return ctx.ReplyQuoted(msg)
		},
	})

	// !gay / !gaymetro
	r.Register(&Command{
		Name:        "gay",
		Aliases:     []string{"gaymetro"},
		Description: "Mede a porcentagem gaymetro bem-humorada de um participante",
		Category:    "Social & Diversão",
		Handler: func(ctx *Context) error {
			target := ctx.GetUserPhone(ctx.Sender)
			targets := getTargetJIDs(ctx)
			if len(targets) > 0 {
				target = ctx.GetUserPhone(targets[0])
			} else if len(ctx.Args) > 0 {
				target = ctx.Args[0]
			}

			_ = ctx.React("🌈")
			percent := rand.Intn(101)

			msg := fmt.Sprintf("🌈 *GAYMETRO CAIPIRINHA* 🌈\n\n"+
				"👤 Avaliado: @%s\n"+
				"📊 Medição: *%d%%*\n"+
				"✨ Brilho e purpurina certificados pelo bot!", target, percent)
			return ctx.ReplyQuoted(msg)
		},
	})

	// !conselho / !conselhob (Provérbios e reflexões)
	r.Register(&Command{
		Name:        "chance",
		Aliases:     []string{"probabilidade", "porcentagem"},
		Description: "Calcula a probabilidade/chance de algo acontecer ou ser verdade",
		Category:    "Social & Diversão",
		Handler: func(ctx *Context) error {
			if len(ctx.Args) == 0 {
				return ctx.ReplyQuoted(fmt.Sprintf("🎲 Pergunte algo para calcular a chance!\nExemplo: `%schance de eu ganhar na loteria`", ctx.Config.Prefix))
			}
			question := strings.TrimSpace(strings.Join(ctx.Args, " "))
			percent := rand.Intn(101)
			_ = ctx.React("🔮")
			return ctx.ReplyQuoted(fmt.Sprintf("🔮 *ORÁCULO DA CHANCE* 🔮\n\n❓ Pergunta: *%s*\n📊 Probabilidade: *%d%%*", question, percent))
		},
	})

	// !tapa / !slap
	r.Register(&Command{
		Name:         "tapa",
		Aliases:      []string{"slap", "bofete"},
		Description:  "Dá um tapa virtual em outro membro do grupo",
		Category:     "Social & Diversão",
		RequireGroup: true,
		Handler: func(ctx *Context) error {
			targets := getTargetJIDs(ctx)
			if len(targets) == 0 {
				return ctx.ReplyQuoted(fmt.Sprintf("👋 Mencione ou cite a mensagem de quem você quer dar um tapa!\nExemplo: `%stapa @usuario`", ctx.Config.Prefix))
			}
			_ = ctx.React("👋")
			return ctx.ReplyQuoted(fmt.Sprintf("👋💥 *POW!* @%s deu um tapa estalado na cara de @%s!", ctx.GetUserPhone(ctx.Sender), ctx.GetUserPhone(targets[0])))
		},
	})

	// !beijar / !kiss
	r.Register(&Command{
		Name:         "beijar",
		Aliases:      []string{"kiss", "beijo"},
		Description:  "Dá um beijo carinhoso em outro membro do grupo",
		Category:     "Social & Diversão",
		RequireGroup: true,
		Handler: func(ctx *Context) error {
			targets := getTargetJIDs(ctx)
			if len(targets) == 0 {
				return ctx.ReplyQuoted(fmt.Sprintf("💋 Mencione ou cite quem você quer beijar!\nExemplo: `%sbeijar @usuario`", ctx.Config.Prefix))
			}
			_ = ctx.React("😘")
			return ctx.ReplyQuoted(fmt.Sprintf("💋✨ @%s deu um beijo cheio de carinho em @%s! Que fofos! 💕", ctx.GetUserPhone(ctx.Sender), ctx.GetUserPhone(targets[0])))
		},
	})

	// !conselho / !conselhob (Provérbios e reflexões)
	r.Register(&Command{
		Name:        "conselho",
		Aliases:     []string{"conselhos", "sabedoria", "proverbio"},
		Description: "Recebe uma pílula de sabedoria, conselho de vida ou provérbio",
		Category:    "Social & Diversão",
		Handler: func(ctx *Context) error {
			conselhos := []string{
				"Nunca tome decisões importantes quando estiver com raiva, nem faça promessas quando estiver feliz demais.",
				"O maior erro que você pode cometer na vida é o medo constante de cometer um erro.",
				"Não conte seus planos a ninguém antes que eles se concretizem. A inveja tem sono leve.",
				"Seja como a água: contorne os obstáculos com calma, mas seja forte o bastante para mover montanhas quando necessário.",
				"Trate as pessoas bem na subida, porque você poderá encontrá-las na descida.",
				"O tolo pensa que sabe tudo; o sábio sabe que tem muito a aprender a cada dia.",
				"Trabalhe em silêncio e deixe que o seu sucesso faça o barulho por você.",
				"Quem planta vento colhe tempestade, mas quem semeia paciência colhe paz.",
				"A resposta calma desvia a fúria, mas a palavra dura desperta a ira. (Provérbios 15:1)",
				"Acima de tudo, guarde o seu coração, pois dele brotam as fontes da vida. (Provérbios 4:23)",
				"Não espere as condições ideais para começar. Comece com o que tem e faça o melhor que pode.",
				"Valorize quem ficou com você no escuro, porque no claro todo mundo é amigo.",
			}

			_ = ctx.React("📜")
			pick := conselhos[rand.Intn(len(conselhos))]
			msg := fmt.Sprintf("📜 *CONSELHO DA CAIPIRINHA* 📜\n\n\"%s\"\n\n💡 _Reflita e leve consigo para o dia de hoje._", pick)
			return ctx.ReplyQuoted(msg)
		},
	})

	// Bloco de Notas do Grupo: !anotar [chave] [texto]
	r.Register(&Command{
		Name:         "anotar",
		Aliases:      []string{"salvarnota", "setnota"},
		Description:  "Salva uma anotação vinculada a uma palavra-chave no grupo",
		Category:     "Utilidades & Grupo",
		RequireGroup: true,
		Handler: func(ctx *Context) error {
			if len(ctx.Args) < 2 {
				return ctx.ReplyQuoted("📝 Uso correto: `!anotar [chave] [conteúdo]`\nExemplo: `!anotar pix Chave: meuemail@gmail.com`")
			}

			key := strings.ToLower(ctx.Args[0])
			content := strings.TrimSpace(strings.Join(ctx.Args[1:], " "))
			groupJID := ctx.Chat.ToNonAD().String()
			creator := ctx.Sender.User

			err := ctx.Storage.SetNote(groupJID, key, content, creator)
			if err != nil {
				return ctx.ReplyQuoted(fmt.Sprintf("❌ Erro ao salvar nota: %v", err))
			}

			_ = ctx.React("📌")
			return ctx.ReplyQuoted(fmt.Sprintf("📌 Anotação *%s* salva com sucesso no grupo!\nPara ler: `%snota %s`", key, ctx.Config.Prefix, key))
		},
	})

	// Ler nota: !nota [chave]
	r.Register(&Command{
		Name:         "nota",
		Aliases:      []string{"lembrete", "anotacao"},
		Description:  "Lê o conteúdo de uma anotação salva",
		Category:     "Utilidades & Grupo",
		RequireGroup: true,
		Handler: func(ctx *Context) error {
			if len(ctx.Args) == 0 {
				return ctx.ReplyQuoted(fmt.Sprintf("📝 Digite a palavra-chave da nota. Exemplo: `%snota pix` ou veja a lista com `%snotas`", ctx.Config.Prefix, ctx.Config.Prefix))
			}

			key := strings.ToLower(ctx.Args[0])
			groupJID := ctx.Chat.ToNonAD().String()

			content, err := ctx.Storage.GetNote(groupJID, key)
			if err != nil {
				return ctx.ReplyQuoted(fmt.Sprintf("❌ Erro ao buscar nota: %v", err))
			}
			if content == "" {
				return ctx.ReplyQuoted(fmt.Sprintf("⚠️ Nenhuma anotação encontrada para `%s`. Use `%snotas` para ver as existentes.", key, ctx.Config.Prefix))
			}

			_ = ctx.React("📖")
			return ctx.ReplyQuoted(fmt.Sprintf("📌 *ANOTAÇÃO: %s*\n\n%s", strings.ToUpper(key), content))
		},
	})

	// Listar notas: !notas
	r.Register(&Command{
		Name:         "notas",
		Aliases:      []string{"listarnotas", "anotacoes"},
		Description:  "Lista todas as anotações salvas neste grupo",
		Category:     "Utilidades & Grupo",
		RequireGroup: true,
		Handler: func(ctx *Context) error {
			groupJID := ctx.Chat.ToNonAD().String()
			keys, err := ctx.Storage.ListNotes(groupJID)
			if err != nil {
				return ctx.ReplyQuoted(fmt.Sprintf("❌ Erro ao listar notas: %v", err))
			}

			if len(keys) == 0 {
				return ctx.ReplyQuoted(fmt.Sprintf("📝 O bloco de notas deste grupo está vazio! Crie uma com `%sanotar [chave] [texto]`.", ctx.Config.Prefix))
			}

			_ = ctx.React("📋")
			var sb strings.Builder
			sb.WriteString("📋 *NOTAS SALVAS DO GRUPO* 📋\n\n")
			for i, k := range keys {
				sb.WriteString(fmt.Sprintf("%d. `%s`\n", i+1, k))
			}
			sb.WriteString(fmt.Sprintf("\nUse `%snota [nome]` para visualizar ou `%srmnota [nome]` para deletar.", ctx.Config.Prefix, ctx.Config.Prefix))
			return ctx.ReplyQuoted(sb.String())
		},
	})

	// Deletar nota: !rmnota [chave]
	r.Register(&Command{
		Name:         "rmnota",
		Aliases:      []string{"delnota", "tirarnota"},
		Description:  "Deleta uma anotação salva no grupo",
		Category:     "Utilidades & Grupo",
		RequireGroup: true,
		Handler: func(ctx *Context) error {
			if len(ctx.Args) == 0 {
				return ctx.ReplyQuoted("🗑️ Digite a chave da nota a ser apagada. Exemplo: `!rmnota pix`")
			}

			key := strings.ToLower(ctx.Args[0])
			groupJID := ctx.Chat.ToNonAD().String()

			done, err := ctx.Storage.DeleteNote(groupJID, key)
			if err != nil {
				return ctx.ReplyQuoted(fmt.Sprintf("❌ Erro ao remover nota: %v", err))
			}
			if !done {
				return ctx.ReplyQuoted(fmt.Sprintf("⚠️ A anotação `%s` não existe neste grupo.", key))
			}

			_ = ctx.React("🗑️")
			return ctx.ReplyQuoted(fmt.Sprintf("🗑️ Anotação *%s* foi excluída com sucesso!", key))
		},
	})
	// !perfil / !profile
	r.Register(&Command{
		Name:        "perfil",
		Aliases:     []string{"profile", "status", "meuperfil"},
		Description: "Exibe o cartão de perfil unificado do usuário (patente, nível, saldo, casamento e advertências)",
		Category:    "Social & Diversão",
		Handler: func(ctx *Context) error {
			targetJID := ctx.Sender.ToNonAD().String()
			targetName := ctx.GetUserPhone(ctx.Sender)

			targets := getTargetJIDs(ctx)
			if len(targets) > 0 {
				targetJID = targets[0].ToNonAD().String()
				targetName = ctx.GetUserPhone(targets[0])
			}

			userEco, err := ctx.Storage.GetUserEconomy(targetJID)
			if err != nil {
				return ctx.ReplyQuoted(fmt.Sprintf("❌ Erro ao buscar dados de economia: %v", err))
			}

			rank := GetMilitaryRank(userEco.Level)
			totalWealth := userEco.Balance + userEco.BankBalance

			xpInLevel := userEco.XP % 100
			filled := xpInLevel / 10
			if filled > 10 {
				filled = 10
			}
			empty := 10 - filled
			progressBar := strings.Repeat("█", filled) + strings.Repeat("░", empty)

			relStatus := "🍃 Solteiro(a) e desimpedido(a)"
			marriage, err := ctx.Storage.GetMarriage(targetJID)
			if err == nil && marriage != nil {
				partnerPhone := marriage.PartnerJID
				if idx := strings.Index(partnerPhone, "@"); idx != -1 {
					partnerPhone = partnerPhone[:idx]
				}
				days := int(time.Since(marriage.MarriedAt).Hours() / 24)
				relStatus = fmt.Sprintf("💍 Casado(a) com @%s (há %d dias)", partnerPhone, days)
			}

			warnCount := 0
			if ctx.IsGroup {
				warnCount, _ = ctx.Storage.GetWarnings(ctx.Chat.ToNonAD().String(), targetJID)
			}

			_ = ctx.React("🪪")
			msg := fmt.Sprintf("╔════ 🪪 *PERFIL DO USUÁRIO* ════╗\n"+
				"👤 *Membro:* @%s\n"+
				"🎖️ *Patente Militar:* %s\n"+
				"⭐ *Nível:* %d | *XP:* %d\n"+
				"📊 *Progresso:* [%s] %d%%\n"+
				"─────────────────────────────\n"+
				"💰 *PATRIMÔNIO*\n"+
				"├ 👛 Carteira: *%d moedas*\n"+
				"├ 🏦 Cofre do Banco: *%d moedas*\n"+
				"└ 💎 Total: *%d moedas*\n"+
				"─────────────────────────────\n"+
				"❤️ *RELACIONAMENTO*\n"+
				"└ %s\n"+
				"─────────────────────────────\n"+
				"⚠️ *ADVERTÊNCIAS NO GRUPO:* %d/3\n"+
				"╚═════════════════════════════╝",
				targetName, rank, userEco.Level, userEco.XP, progressBar, xpInLevel,
				userEco.Balance, userEco.BankBalance, totalWealth,
				relStatus, warnCount)

			return ctx.ReplyQuoted(msg)
		},
	})

	// !casar @usuario
	r.Register(&Command{
		Name:         "casar",
		Aliases:      []string{"marry", "pedido"},
		Description:  "Pede um membro do grupo em casamento ou aceita uma proposta pendente",
		Category:     "Social & Diversão",
		RequireGroup: true,
		Handler: func(ctx *Context) error {
			targets := getTargetJIDs(ctx)
			if len(targets) == 0 {
				return ctx.ReplyQuoted(fmt.Sprintf("💍 Mencione a pessoa com quem você deseja casar!\nExemplo: `%scasar @usuario`", ctx.Config.Prefix))
			}

			senderJID := ctx.Sender.ToNonAD().String()
			targetJID := targets[0].ToNonAD().String()

			if senderJID == targetJID {
				return ctx.ReplyQuoted("👀 Narcisismo tem limite! Você não pode casar consigo mesmo.")
			}

			if ctx.Client.Store.ID != nil && targetJID == ctx.Client.Store.ID.ToNonAD().String() {
				return ctx.ReplyQuoted("🤖 Eu aprecio o carinho, mas sou apenas uma inteligência artificial! Procure um ser humano de verdade.")
			}

			if m, _ := ctx.Storage.GetMarriage(senderJID); m != nil {
				pPhone := m.PartnerJID
				if idx := strings.Index(pPhone, "@"); idx != -1 {
					pPhone = pPhone[:idx]
				}
				return ctx.ReplyQuoted(fmt.Sprintf("💍 Você já é casado(a) com @%s! Para se casar com outra pessoa, use `%sdivorciar` primeiro.", pPhone, ctx.Config.Prefix))
			}

			if m, _ := ctx.Storage.GetMarriage(targetJID); m != nil {
				pPhone := m.PartnerJID
				if idx := strings.Index(pPhone, "@"); idx != -1 {
					pPhone = pPhone[:idx]
				}
				return ctx.ReplyQuoted(fmt.Sprintf("❌ @%s já é casado(a) com @%s! Nada de fura-olho por aqui.", ctx.GetUserPhone(targets[0]), pPhone))
			}

			marriageMutex.Lock()
			prop, exists := pendingMarriages[senderJID]
			if exists && prop.proposerJID == targetJID && time.Since(prop.timestamp) < 3*time.Minute {
				delete(pendingMarriages, senderJID)
				marriageMutex.Unlock()

				err := ctx.Storage.SetMarriage(senderJID, targetJID)
				if err != nil {
					return ctx.ReplyQuoted(fmt.Sprintf("❌ Erro ao registrar matrimônio: %v", err))
				}

				_ = ctx.React("💍")
				msg := fmt.Sprintf("🎉🔔 *VIVAM OS NOIVOS!* 🔔🎉\n\n"+
					"💍👰🤵 @%s e @%s agora estão oficialmente **CASADOS**!\n\n"+
					"Que esta união seja repleta de amor, cumplicidade e moedas no banco! 💕\n"+
					"Use `%scasal` para ver a certidão de casamento de vocês a qualquer momento.",
					ctx.GetUserPhone(ctx.Sender), ctx.GetUserPhone(targets[0]), ctx.Config.Prefix)
				return ctx.ReplyQuoted(msg)
			}

			pendingMarriages[targetJID] = marriageProposal{
				proposerJID: senderJID,
				timestamp:   time.Now(),
			}
			marriageMutex.Unlock()

			_ = ctx.React("💌")
			msg := fmt.Sprintf("💍 *PEDIDO DE CASAMENTO!* 💍\n\n"+
				"💖 @%s ajoelhou-se e pediu a mão de @%s em casamento!\n\n"+
				"👉 @%s, você aceita? Para dizer SIM e oficializar, digite:\n"+
				"`%scasar @%s`\n\n"+
				"⏳ _(A proposta expira em 3 minutos)_",
				ctx.GetUserPhone(ctx.Sender), ctx.GetUserPhone(targets[0]),
				ctx.GetUserPhone(targets[0]), ctx.Config.Prefix, ctx.GetUserPhone(ctx.Sender))
			return ctx.ReplyQuoted(msg)
		},
	})

	// !divorciar
	r.Register(&Command{
		Name:        "divorciar",
		Aliases:     []string{"divorce", "separar"},
		Description: "Pede divórcio do parceiro(a) atual",
		Category:    "Social & Diversão",
		Handler: func(ctx *Context) error {
			senderJID := ctx.Sender.ToNonAD().String()
			partnerJID, err := ctx.Storage.DeleteMarriage(senderJID)
			if err != nil || partnerJID == "" {
				return ctx.ReplyQuoted("💔 Você não está casado(a) com ninguém para se divorciar! Segue o baile de solteiro(a).")
			}

			pPhone := partnerJID
			if idx := strings.Index(pPhone, "@"); idx != -1 {
				pPhone = pPhone[:idx]
			}

			_ = ctx.React("💔")
			msg := fmt.Sprintf("💔 *O AMOR ACABOU...* 😭\n\n"+
				"O casamento entre @%s e @%s chegou ao fim.\n"+
				"Os anéis foram devolvidos, os bens foram partilhados e cada um seguiu seu rumo na pista! 🥀",
				ctx.GetUserPhone(ctx.Sender), pPhone)
			return ctx.ReplyQuoted(msg)
		},
	})

	// !casal / !casamento
	r.Register(&Command{
		Name:        "casamento",
		Aliases:     []string{"casal", "certidao"},
		Description: "Exibe a certidão e o tempo de união do casamento",
		Category:    "Social & Diversão",
		Handler: func(ctx *Context) error {
			targetJID := ctx.Sender.ToNonAD().String()
			targets := getTargetJIDs(ctx)
			if len(targets) > 0 {
				targetJID = targets[0].ToNonAD().String()
			}

			marriage, err := ctx.Storage.GetMarriage(targetJID)
			if err != nil || marriage == nil {
				return ctx.ReplyQuoted(fmt.Sprintf("🍃 @%s está solteiro(a) e na pista!", ctx.GetUserPhone(ctx.Sender)))
			}

			pPhone := marriage.PartnerJID
			if idx := strings.Index(pPhone, "@"); idx != -1 {
				pPhone = pPhone[:idx]
			}

			targetPhone := targetJID
			if idx := strings.Index(targetPhone, "@"); idx != -1 {
				targetPhone = targetPhone[:idx]
			}

			duration := time.Since(marriage.MarriedAt)
			days := int(duration.Hours() / 24)
			hours := int(duration.Hours()) % 24
			minutes := int(duration.Minutes()) % 60

			_ = ctx.React("💍")
			msg := fmt.Sprintf("╭── 💍 *CERTIDÃO DE CASAMENTO* ──╮\n"+
				"│ 👰🤵 *Cônjuges:* @%s ❤️ @%s\n"+
				"│ 📅 *Data:* %s\n"+
				"│ ⏳ *Tempo Juntos:* %d dias, %d h e %d min\n"+
				"╰────────────────────────────────╯\n\n"+
				"💕 _\"O amor não se vê com os olhos, mas com o coração.\"_",
				targetPhone, pPhone,
				marriage.MarriedAt.Format("02/01/2006 às 15:04"),
				days, hours, minutes)
			return ctx.ReplyQuoted(msg)
		},
	})
}
