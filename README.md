# 🍹 Caipirinha Bot

Bot de WhatsApp de alta performance, baixo consumo de memória (< 35MB RSS) e arquitetura modular escrito em **Go** com a biblioteca [`whatsmeow`](https://github.com/tulir/whatsmeow) e persistência em **SQLite (WAL mode)**.

Projetado com base nas diretrizes de engenharia para rodar tanto localmente quanto em instâncias VPS com recursos limitados (como Oracle Cloud Free Tier 1 OCPU / 1GB RAM).

---

## 📂 Estrutura do Projeto

```text
caipirinha/
├── bin/
│   └── caipirinha              # Binário compilado final
├── cmd/
│   └── bot/
│       └── main.go             # Entrypoint, inicialização e graceful shutdown
├── internal/
│   ├── bot/
│   │   ├── client.go           # Conexão whatsmeow, pareamento via QR Code no terminal
│   │   └── handlers.go         # Roteador de eventos, anti-link e middleware com panic recovery
│   ├── commands/
│   │   ├── registry.go         # Dispatcher de comandos, contexto e helpers de resposta
│   │   ├── admin.go            # Comandos de moderação: !tagall, !kick, !promote, !demote, !antilink
│   │   ├── stickers.go         # Conversão de mídia (imagem/vídeo até 7s) para figurinha WebP (ffmpeg)
│   │   └── utils.go            # Comandos de utilidade: !ping, !uptime (RAM/goroutines), !help
│   ├── config/
│   │   └── config.go           # Leitura de variáveis de ambiente
│   └── storage/
│       └── db.go               # Persistência SQLite com WAL mode e isolamento de estado
├── .env.example                # Template de configuração
├── caipirinha.service          # Unidade do systemd para deploy em VPS
├── go.mod                      # Dependências Go
└── README.md
```

---

## 🚀 Comandos Disponíveis

| Comando | Sinônimos | Nível | Descrição |
|---|---|---|---|
| `!ping` | `!p` | Todos | Testa a latência e tempo de resposta do bot |
| `!uptime` | `!status`, `!info` | Todos | Exibe tempo online, uso real de memória RAM e contagem de goroutines |
| `!help` | `!menu`, `!ajuda` | Todos | Lista interativa e categorizada de comandos disponíveis |
| `!sticker` | `!s`, `!fig` | Todos | Converte imagem anexada/citada ou vídeo/GIF (até 7s) em figurinha WebP |
| `!tagall` | `!marcar`, `!todos` | Admin | Marca todos os participantes do grupo com texto opcional |
| `!kick` | `!ban`, `!expulsar` | Admin | Remove membro citado ou mencionado do grupo |
| `!promote` | `!promover` | Admin | Promove membro a administrador do grupo |
| `!demote` | `!rebaixar` | Admin | Rebaixa administrador para membro comum |
| `!antilink` | - | Admin | Ativa/desativa filtro automático contra envio de links externos |

---

## 🛠️ Como Executar Localmente

### 1. Pré-requisitos
- **Go** 1.22+ instalado
- **ffmpeg** instalado (`sudo apt install ffmpeg`)
- **yt-dlp** atualizado instalado (`pip install -U yt-dlp`)
- **deno** (ou node) instalado (exigido pelo yt-dlp para decodificação JS do YouTube)
- *(Opcional para VPS)*: Arquivo `cookies.txt` na raiz para autenticação do YouTube e bypass de anti-bot

### 2. Configuração
Copie o arquivo de exemplo:
```bash
cp .env.example .env
```

### 3. Compilação e Execução
```bash
# Compilar o binário
go build -o bin/caipirinha cmd/bot/main.go

# Executar localmente
./bin/caipirinha
```

Na primeira execução, o bot exibirá um **QR Code renderizado em blocos Unicode no terminal**. Abra o WhatsApp no celular (`Aparelhos conectados > Conectar um aparelho`) e aponte para o terminal.

Após a autenticação bem-sucedida, a sessão será salva localmente no arquivo `caipirinha.db`.

---

## 🌐 Deploy em VPS (Oracle Free Tier / Ubuntu)

Graças ao fluxo **Local-First**, você não precisa renderizar QR codes remotos via SSH:

1. Realize o primeiro pareamento no seu computador local (gerando o `caipirinha.db`).
2. Transfira o binário compilado e o arquivo `caipirinha.db` para o servidor remoto:
   ```bash
   rsync -avzP bin/caipirinha caipirinha.db caipirinha.service ubuntu@IP_VPS:/home/ubuntu/caipirinha/
   ```
3. No servidor, garanta as permissões e ative o serviço do systemd:
   ```bash
   sudo cp /home/ubuntu/caipirinha/caipirinha.service /etc/systemd/system/
   sudo systemctl daemon-reload
   sudo systemctl enable --now caipirinha
   ```
4. Monitore os logs do serviço em tempo real:
   ```bash
   journalctl -u caipirinha -f
   ```
