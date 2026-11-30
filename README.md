# 🍹 Caipirinha Bot

Bot de WhatsApp modular, rápido e leve (~35–60 MB RSS) escrito em **Go** com [`whatsmeow`](https://github.com/tulir/whatsmeow) e persistência em **SQLite (WAL mode)** — projetado para rodar tanto localmente quanto em VPS com recursos limitados (como Oracle Cloud Free Tier 1 OCPU / 1 GB RAM).

Conta com **100+ comandos** distribuídos em figurinhas (inclusive **figurinhas com áudio / Sound Stickers**), download de mídia (YouTube, Spotify, Instagram, TikTok e X/Twitter), IA (Gemini + fallback Pollinations), moderação de grupos, ranking de atividade, economia/RPG, jogos e utilitários.

---

## 📂 Estrutura do Projeto

```text
caipirinha/
├── cmd/bot/main.go             # Entrypoint, registro de comandos e graceful shutdown
├── internal/
│   ├── bot/
│   │   ├── client.go           # Cliente whatsmeow, pareamento por QR Code ou código de pareamento
│   │   └── handlers.go         # Roteador de eventos, cache de mídia, anti-flood, boas-vindas, atividade
│   ├── cobalt/
│   │   └── engine.go           # Pool adaptativo de instâncias Cobalt com healthcheck e quarentena
│   ├── commands/
│   │   ├── registry.go         # Dispatcher, contexto, helpers de mídia/áudio e resolução LID ↔ telefone
│   │   ├── stickers.go         # Figurinhas estáticas/animadas, Sound Stickers (/s, /sa), /roubar, /toimg, /tovideo
│   │   ├── media_dl.go         # /play (YouTube + Spotify), /video (/download), /ig, /tt, /tw
│   │   ├── memes.go            # Filtros de imagem e figurinhas animadas (/flip, /invert, /blur, /pixelate...)
│   │   ├── ttp.go              # Figurinhas de texto (/ttp) e texto animado (/attp)
│   │   ├── chat_ai.go          # /ia (Gemini + Google Search / fallback Pollinations), /simi, /tts
│   │   ├── admin.go            # Moderação (/tagall, /totag, /kick, /warn, /soadm, /antilink, /welcome...)
│   │   ├── activity.go         # /topmsgs, /inativos, /kickinativos
│   │   ├── economy.go          # /saldo, /daily, /minerar, /pix, /guardar, /sacar, /escudo, /level, /rank
│   │   ├── gambling_pvp.go     # Duelos de apostas PvP com confirmação (/apostar, /aceitar, /recusar)
│   │   ├── games*.go           # Cassino, roleta, assalto, jogo da velha (/ttt), forca, anagrama, amigos de merda
│   │   ├── social*.go          # /perfil, /casar, /divorciar, /casamento, /ship, ações com GIF
│   │   ├── cookies.go          # Gestão remota de cookies.txt via WhatsApp (/cookies) com merge por domínio
│   │   ├── owner_cobalt.go     # Painel do dono (/painel) e gestão do pool Cobalt (/cobalt)
│   │   └── extra_*.go          # /cep, /clima, /cotacao, /qr, /wame, notas do grupo (/anotar, /nota)
│   ├── config/config.go        # Carregamento de variáveis de ambiente (.env)
│   ├── logger/logger.go        # Logs estruturados em console e arquivo
│   └── storage/                # SQLite (WAL): economia, grupos, atividade, notas, Cobalt e mapa LID
├── scripts/ig_fetch.py         # Extrator auxiliar para fotos, carrosséis e vídeos do Instagram
├── .env.example                # Modelo de configuração
├── caipirinha.service          # Unidade systemd para deploy em VPS
└── go.mod
```

---

## 🚀 Principais Comandos

> O prefixo padrão é configurável via `BOT_PREFIX` (ex.: `/` ou `!`) e pode ser personalizado por grupo com `/setprefix`.

### 🎨 Figurinhas, Texto & Filtros
| Comando | Sinônimos | Descrição |
|---|---|---|
| `/s` | `/sticker`, `/fig`, `/crop`, `/cortar` | Converte imagem, vídeo/GIF (até 10s) ou link em figurinha — **com áudio por padrão** (use `-crop` para preencher 512×512) |
| `/sa` | `/snoaudio`, `/s-sem-audio` | Cria figurinha **sem áudio** |
| `/roubar` | `/take`, `/rename`, `/renomear` | Altera pacote/autor (`Pacote \| Autor`) preservando o áudio em Sound Stickers |
| `/toimg` | `/toimage`, `/foto` | Converte figurinha em imagem PNG |
| `/tovideo` | `/tovid`, `/mp4`, `/togif` | Converte figurinha animada em vídeo MP4 |
| `/ttp` / `/attp` | `/texto`, `/atexto` | Gera figurinha de texto estática (`texto \| borda \| cor \| fundo`) ou animada arco-íris |
| `/flip` | `/vflip`, `/invert`, `/grayscale`, `/blur`, `/sepia`, `/pixelate`, `/edge` | Aplica filtros em imagens e **figurinhas (inclusive animadas)** |

### 📥 Download de Mídia
| Comando | Sinônimos | Descrição |
|---|---|---|
| `/play` | `/ytmp3`, `/audio`, `/musica`, `/tocar`, `/spotify`, `/sp` | Baixa áudio MP3 por busca no YouTube, link do YouTube ou **link de música do Spotify** |
| `/video` | `/download`, `/dl`, `/baixar`, `/ytmp4`, `/yt` | Baixa vídeo/foto/GIF por busca ou link (YouTube, Spotify, Instagram, TikTok, X/Twitter) |
| `/instagram` | `/ig`, `/reels`, `/insta` | Baixa Reels, vídeos e fotos/carrosséis do Instagram |
| `/tiktok` | `/tt`, `/tik`, `/tk` | Baixa vídeos do TikTok sem marca d'água |
| `/twitter` | `/x`, `/tw`, `/twt` | Baixa vídeos, GIFs e fotos do X/Twitter (FixTweet + fallback) |

### 🤖 IA & Voz
| Comando | Sinônimos | Descrição |
|---|---|---|
| `/ia` | `/gpt`, `/ai`, `/chat`, `/iris` | Assistente de IA (usa **Gemini** se `GEMINI_API_KEY` estiver configurada, com fallback para Pollinations; aceita `-audio` para responder em voz) |
| `/simi` | `/simsimi` | Chat zueiro estilo SimSimi clássico |
| `/tts` | `/falar`, `/voz` | Converte texto em áudio de voz (Opus/PTT) |

### 🛡️ Administração & Atividade do Grupo
| Comando | Sinônimos | Nível | Descrição |
|---|---|---|---|
| `/tagall` / `/totag` | `/marcar`, `/hidetag` | Admin | Marca todos os membros (visível ou invisível) |
| `/kick` / `/promote` / `/demote` | `/ban`, `/promover`, `/rebaixar` | Admin | Gerencia membros e administradores |
| `/warn` / `/unwarn` | `/aviso`, `/tiraraviso` | Admin | Sistema de advertências (0–3) |
| `/soadm` | `/fechar`, `/abrir`, `/lock` | Admin | Fecha ou abre o envio de mensagens no grupo |
| `/antilink` / `/antifake` / `/autosticker` | - | Admin | Proteções e automações por grupo (`on`/`off`) |
| `/welcome` / `/goodbye` | `/bemvindo`, `/adeus` | Admin | Mensagens personalizadas de entrada e saída |
| `/setprefix` | `/prefixo` | Admin | Define um prefixo exclusivo para o grupo |
| `/topmsgs` | `/contador`, `/rankingmsgs` | Todos | Ranking de mensagens enviadas no grupo |
| `/inativos` / `/kickinativos` | `/listarinativos`, `/baninativos` | Todos / Admin | Lista e remove (com confirmação em 2 etapas) membros inativos há X dias |

### 💰 Economia, Jogos, Social & Utilitários
- **Economia & RPG**: `/saldo`, `/daily`, `/minerar`, `/pix`, `/guardar`, `/sacar`, `/escudo`, `/level` (`/elo`, `/patente`), `/rank` (filtrado para o grupo atual; `/rank global` exclusivo do dono).
- **Jogos**: `/apostar` (`/bet` + `/aceitar` / `/recusar`), `/tictactoe` (`/ttt`), `/amigosdemerda` (`/adm`), `/forca`, `/anagrama`, `/ppt` (`/pedra`, `/papel`, `/tesoura`), `/moeda` (`/cara`, `/coroa`), `/dado`, `/cassino`, `/roleta`, `/raspadinha`, `/assaltar`, `/assaltarbanco`, `/sorteio`.
- **Social**: `/perfil`, `/casar`, `/divorciar`, `/casamento`, `/ship`, `/gado`, `/gay`, `/chance`, `/conselho`, `/beijar`, `/abracar`, `/tapa`, `/bater`, `/matar`, `/chutar`, `/cafune`, `/dancar`.
- **Utilitários**: `/ping`, `/uptime`, `/help` (`/menu`), `/cep`, `/clima`, `/cotacao`, `/qr`, `/wame`, `/anotar`, `/nota`, `/notas`, `/rmnota`.
- **Dono (`Owner`)**: `/painel`, `/cookies` (aceita `.txt` anexado, citado ou texto colado com merge automático e suporte a `#HttpOnly_`), `/cobalt`, `/debugsticker`.

---

## 🛠️ Requisitos e Execução Local

### 1. Pré-requisitos
- **Go 1.22+** (com CGO habilitado para `go-sqlite3`)
- **FFmpeg** (`sudo apt install ffmpeg`)
- **ImageMagick** (`sudo apt install imagemagick`) — necessário para decodificar WebP animado em `/tovideo`, `/toimg` e filtros de meme
- **yt-dlp** + **yt-dlp-ejs** (`pip install -U yt-dlp yt-dlp-ejs`) e **Python 3**
- **Deno** (runtime JS usado pelo `yt-dlp` para desafios do YouTube) e opcionalmente `bgutil-ytdlp-pot-provider` para PO Token em VPS

### 2. Configuração
```bash
cp .env.example .env
# Edite .env com BOT_NAME, BOT_PREFIX, BOT_OWNERS e (opcional) GEMINI_API_KEY
```

### 3. Compilação, Testes e Execução
```bash
# Rodar testes
go test ./...

# Compilar
go build -o caipirinha ./cmd/bot

# Executar (QR Code no terminal ou código de pareamento com -phone)
./caipirinha
# ou: ./caipirinha -phone 5511999999999
```

---

## 🌐 Deploy em VPS (Ubuntu / systemd)

```bash
# Compilar na VPS
cd /home/ubuntu/caipirinha
go build -o caipirinha.new ./cmd/bot

# Troca atômica e reinício do serviço
sudo systemctl stop caipirinha.service
mv -f caipirinha.new caipirinha
sudo systemctl start caipirinha.service

# Verificar status e logs
sudo systemctl status caipirinha.service
journalctl -u caipirinha.service -f
```

### Cookies em VPS (YouTube / Instagram / X)
Em servidores de datacenter, exporte seus cookies em formato **Netscape** (ex.: extensão *Cookie-Editor*) e envie o arquivo `.txt` diretamente no WhatsApp para o bot com o comando `/cookies` (exclusivo do dono). O bot preserva cookies `#HttpOnly_` e faz merge inteligente por domínio sem sobrescrever outras plataformas.
