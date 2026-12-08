# 🍹 Caipirinha Bot

Bot de WhatsApp modular, rápido e leve (~35–60 MB RSS) escrito em **Go** com [`whatsmeow`](https://github.com/tulir/whatsmeow) e persistência em **SQLite (WAL mode)** — projetado para rodar tanto localmente quanto em VPS com recursos limitados (como Oracle Cloud Free Tier 1 OCPU / 1 GB RAM).

Conta com **100+ comandos** organizados em um `/menu` compacto (otimizado para telas Android e PC), incluindo figurinhas (inclusive **Sound Stickers** com áudio), download de mídia (YouTube, Spotify, Instagram, TikTok e X/Twitter), IA (Gemini + fallback Pollinations), moderação avançada por grupo, ranking de atividade e um **sistema completo de Economia & RPG isolado por grupo**.

---

## ⚡ Instalação Rápida (1 comando — Ubuntu / Debian / WSL)

Instala automaticamente todas as dependências (`Go`, `FFmpeg`, `ImageMagick`, `yt-dlp`, `Deno`), clona o repositório, abre um assistente interativo para configurar o número do dono/bot no `.env`, compila e já pergunta se quer iniciar:

```bash
curl -fsSL https://raw.githubusercontent.com/jocost4/caipirinha/master/install.sh | bash
```

---

## 📂 Estrutura do Projeto

```text
caipirinha/
├── cmd/bot/main.go                    # Entrypoint, fuso horário, registro de comandos e graceful shutdown
├── internal/
│   ├── bot/
│   │   ├── client.go                  # Cliente whatsmeow, pareamento por QR Code ou código de pareamento
│   │   └── handlers.go                # Roteador de eventos, cache de mídia, anti-flood, boas-vindas, atividade
│   ├── cobalt/
│   │   └── engine.go                  # Pool adaptativo de instâncias Cobalt com healthcheck e quarentena
│   ├── commands/
│   │   ├── registry.go                # Dispatcher, contexto, EcoKey por grupo, helpers de mídia e LID ↔ telefone
│   │   ├── stickers.go                # Figurinhas estáticas/animadas, Sound Stickers (/s, /sa), /roubar, /toimg, /tovideo
│   │   ├── media_dl.go                # /play (YouTube + Spotify), /video (/download), /ig, /tt, /tw
│   │   ├── memes.go                   # Filtros de imagem e figurinhas animadas (/flip, /invert, /blur, /pixelate...)
│   │   ├── ttp.go                     # Figurinhas de texto (/ttp) e texto animado (/attp)
│   │   ├── chat_ai.go                 # /ia (Gemini / fallback Pollinations), /simi, /tts
│   │   ├── admin.go                   # Moderação (/tagall, /totag, /kick, /warn, /soadm, /link, /fixar, /desfixar...)
│   │   ├── toggles.go                 # Ativar/desativar comandos ou módulos por grupo (/desativar, /ativar, /desativados)
│   │   ├── activity.go                # /topmsgs, /inativos, /kickinativos
│   │   ├── economy.go                 # /saldo, /daily, /minerar, /pix, /guardar, /sacar, /escudo, /level, /rank
│   │   ├── shop_aura.go               # /loja (títulos, pé-de-cabra, habeas corpus), /habeas, /aura, /daraura, /tiraraura
│   │   ├── events_pickaxe.go          # Evento de Farm de Fim de Semana (/evento) e leveling de picaretas (/picareta)
│   │   ├── rpg_expansion.go           # Classes (/classe), Procurados (/procurado) e Assalto em Dupla (/quadrilha)
│   │   ├── race_seasons_changelog.go  # Corrida PvP (/corrida), Temporadas Mensais (/hall, /temporada) e /changelog
│   │   ├── gambling_pvp.go            # Duelos de apostas PvP com confirmação (/apostar, /aceitar, /recusar)
│   │   ├── games*.go & rpg_games.go   # /d20, /assaltar, /assaltarbanco, /raspadinha, /cassino, /anagrama, /forca, /ttt
│   │   ├── data/words_1000.json       # Banco embutido de 1.000 palavras únicas (baralho persistente sem repetição)
│   │   ├── social*.go                 # /perfil, /casar, /divorciar, /casamento, /ship, ações com GIF
│   │   ├── cookies.go                 # Gestão remota de cookies.txt via WhatsApp (/cookies) com merge por domínio
│   │   ├── owner_cobalt.go            # Painel do dono (/painel) e gestão do pool Cobalt (/cobalt)
│   │   └── extra_*.go                 # /cep, /clima, /cotacao, /qr, /wame, notas do grupo (/anotar, /nota)
│   ├── config/config.go               # Carregamento de variáveis de ambiente (.env)
│   ├── logger/logger.go               # Logs estruturados em console e arquivo
│   └── storage/                       # SQLite (WAL): economia por grupo, temporadas, procurados, Cobalt e mapa LID
├── scripts/ig_fetch.py                # Extrator auxiliar para fotos, carrosséis e vídeos do Instagram
├── .env.example                       # Modelo de configuração
├── caipirinha.service                 # Unidade systemd para deploy em VPS
└── go.mod
```

---

## 🚀 Principais Comandos

> O prefixo padrão é configurável via `BOT_PREFIX` (ex.: `/` ou `!`) e pode ser personalizado por grupo com `/setprefix`. Use **`/menu`** (ou `/help`) para navegar pelas 7 categorias organizadas.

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
| `/twitter` | `/x`, `/tw`, `/twt` | Baixa vídeos, GIFs e fotos do X/Twitter (FixTweet com suporte a Quote Tweets + fallback) |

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
| `/link` | `/linkgrupo`, `/convite`, `/invite` | Admin | Obtém o link do grupo (`/link reset` revoga e gera um novo) |
| `/fixar` / `/desfixar` | `/pin`, `/unpin` | Admin | Fixa (`24h`, `7d` ou `30d`) ou desfixa a mensagem respondida no grupo |
| `/desativar` / `/ativar` | `/desativados` | Admin | Liga ou desliga comandos individuais ou módulos inteiros (ex.: `/desativar rpg`) silenciosamente por grupo |
| `/warn` / `/unwarn` | `/aviso`, `/tiraraviso` | Admin | Sistema de advertências (0–3) |
| `/soadm` | `/fechar`, `/abrir`, `/lock` | Admin | Fecha ou abre o envio de mensagens no grupo |
| `/antilink` / `/antifake` / `/autosticker` | - | Admin | Proteções e automações por grupo (`on`/`off`) |
| `/welcome` / `/goodbye` | `/bemvindo`, `/adeus` | Admin | Mensagens personalizadas de entrada e saída |
| `/setprefix` | `/prefixo` | Admin | Define um prefixo exclusivo para o grupo |
| `/topmsgs` | `/contador`, `/rankingmsgs` | Todos | Ranking de mensagens enviadas no grupo |
| `/inativos` / `/kickinativos` | `/listarinativos`, `/baninativos` | Todos / Admin | Lista e remove (com confirmação em 2 etapas) membros inativos há X dias |

### 💰 Economia, RPG, Jogos & Social *(perfis isolados por grupo)*
- **Economia & Progressão**: `/saldo` (`/banco`), `/daily`, `/minerar`, `/picareta` (6 níveis: Madeira → Netherita), `/classe` (`ladrao`, `minerador`, `advogado`, `seguranca`), `/pix`, `/guardar`, `/sacar`, `/escudo`, `/loja` (títulos, pé-de-cabra, habeas corpus, aura), `/habeas`, `/aura` (`/daraura`, `/tiraraura`), `/evento` (2x Moedas & XP nos fins de semana), `/level`, `/rank` (`/rank aura`, `/rank nivel`).
- **Temporadas & Hall da Fama**: `/temporada` e `/hall` — todo dia 1º do mês eterniza o Top 3 com medalhas permanentes (`🥇🥈🥉`) no perfil e faz reset suave de moedas/aura.
- **Crimes & Jogos**: `/d20` (crítico 20 Natural / falha crítica 1 Natural), `/assaltar`, `/assaltarbanco`, `/quadrilha @parceiro` (assalto em dupla 50/50), `/procurado @alvo valor` (mural de recompensas), `/fianca`, `/corrida` (corrida de cavalos PvP coletiva sem inflação), `/apostar` (`/bet` + `/aceitar`/`/recusar`), `/raspadinha`, `/cassino`, `/roleta`, `/anagrama` e `/forca` (**1.000 palavras únicas** sem repetição persistente por grupo), `/tictactoe` (`/ttt`), `/amigosdemerda` (`/adm`), `/ppt`, `/moeda`, `/dado`, `/sorteio`.
- **Social**: `/perfil`, `/casar`, `/divorciar`, `/casamento`, `/ship`, `/gado`, `/gay`, `/chance`, `/conselho`, `/beijar`, `/abracar`, `/tapa`, `/bater`, `/matar`, `/chutar`, `/cafune`, `/dancar`.
- **Utilitários**: `/menu` (`/help`, `/comandos`), `/mudancas` (`/changelog`, editável pelo dono com `/changelog set`), `/ping`, `/uptime`, `/cep`, `/clima`, `/cotacao`, `/qr`, `/wame`, `/anotar`, `/nota`, `/notas`, `/rmnota`.
- **Dono (`Owner`)**: `/painel`, `/cookies` (merge automático por domínio + preservação de `#HttpOnly_` + cópia temporária isolada por execução do `yt-dlp`), `/cobalt`, `/evento on|off|auto`, `/temporada fechar`, `/changelog set`, `/debugsticker`.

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
go test -race ./...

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
Em servidores de datacenter, exporte seus cookies em formato **Netscape** (ex.: extensão *Get cookies.txt LOCALLY*) e envie o arquivo `.txt` diretamente no WhatsApp para o bot com o comando `/cookies` (exclusivo do dono). O bot preserva cookies `#HttpOnly_`, faz merge inteligente por domínio e copia o arquivo para um temporário a cada execução do `yt-dlp` para nunca corromper o `cookies.txt` principal.
