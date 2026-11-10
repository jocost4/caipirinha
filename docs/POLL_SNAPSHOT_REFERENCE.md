# Modelo de Implementação: Enquete Nativa Imutável no WhatsApp (Whatsmeow & Baileys)

## 📌 Contexto e Descoberta
O WhatsApp suporta uma mensagem especial de protocolo chamada **`PollResultSnapshotMessage`** (campo `88` em `waE2E.Message`).
Ao contrário de enquetes comuns interativas (`PollCreationMessage`), o `PollResultSnapshotMessage`:
1. **É 100% imutável:** O WhatsApp renderiza a mensagem como uma apuração finalizada/fechada.
2. **Renderiza nativamente em todas as plataformas:** Funciona tanto no **WhatsApp Mobile (Android/iOS)** quanto no **WhatsApp Web / Desktop**.
3. **Exibe graficamente:** Título, barras de porcentagem preenchidas proporcionalmente aos votos e contadores numéricos individuais.
4. **Regra de ouro:** **NÃO** misturar com `PollResultSnapshotMessageV3` simultaneamente (isso corrompe o parsing do protobuf no WhatsApp e a mensagem é silenciosamente descartada).

---

## 🛠️ Implementação em Go (Whatsmeow)

```go
package commands

import (
	"context"
	"fmt"

	"google.golang.org/protobuf/proto"
	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
)

func SendPollSnapshot(cli *whatsmeow.Client, chat types.JID, title string, options []PollOption) (*whatsmeow.SendResponse, error) {
	var pollVotes []*waE2E.PollResultSnapshotMessage_PollVote
	for _, opt := range options {
		pollVotes = append(pollVotes, &waE2E.PollResultSnapshotMessage_PollVote{
			OptionName:      proto.String(opt.Name),
			OptionVoteCount: proto.Int64(opt.VoteCount),
		})
	}

	pollSnapshotMsg := &waE2E.Message{
		PollResultSnapshotMessage: &waE2E.PollResultSnapshotMessage{
			Name:      proto.String(title),
			PollVotes: pollVotes,
			PollType:  waE2E.PollType_POLL.Enum(), // 0 = POLL
		},
	}

	resp, err := cli.SendMessage(context.Background(), chat, pollSnapshotMsg)
	return &resp, err
}
```

---

## 🛠️ Implementação em Node.js (Baileys)

```javascript
import { generateWAMessageFromContent } from baileys;

async function sendPollSnapshot(sock, chatId, title, options, quoted = null) {
    const pollVotes = options.map(opt => ({
        optionName: opt.name,
        optionVoteCount: { low: opt.voteCount, high: 0, unsigned: true },
    }));

    const payload = {
        pollResultSnapshotMessage: {
            name: title,
            pollVotes: pollVotes,
            pollType: 0 // POLL
        }
    };

    const message = generateWAMessageFromContent(chatId, payload, { quoted });
    await sock.relayMessage(chatId, message.message, { messageId: message.key.id });
    return message;
}
```

---

## 💡 Menções (@) Clicáveis em Notificações de Voto
Para que o WhatsApp renderize menções azuis e notifique o usuário marcado:
1. No texto, insira sempre o número de telefone/JID com `@`: `@556599...` (e **não** o display name `@Ronaldo`).
2. No `ContextInfo.MentionedJID`, inclua o JID completo: `556599...@s.whatsapp.net` (e o LID se for grupo LID).
