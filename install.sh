#!/usr/bin/env bash
set -euo pipefail

# 🍹 Caipirinha Bot — Instalador Automático (Ubuntu / Debian / WSL)
# Uso:
#   curl -fsSL https://raw.githubusercontent.com/jocost4/caipirinha/master/install.sh | bash

REPO_URL="https://github.com/jocost4/caipirinha.git"
INSTALL_DIR="${CAIPIRINHA_DIR:-$PWD/caipirinha}"
GO_VERSION="1.24.2"

GREEN='\033[0;32m'
YELLOW='\033[1;33m'
CYAN='\033[0;36m'
RED='\033[0;31m'
NC='\033[0m'

info()  { echo -e "${CYAN}[INFO]${NC} $*"; }
ok()    { echo -e "${GREEN}[OK]${NC} $*"; }
warn()  { echo -e "${YELLOW}[AVISO]${NC} $*"; }
err()   { echo -e "${RED}[ERRO]${NC} $*" >&2; }

SUDO=""
if [ "$(id -u)" -ne 0 ]; then
  if command -v sudo >/dev/null 2>&1; then
    SUDO="sudo"
  else
    err "Execute como root ou instale o 'sudo'."
    exit 1
  fi
fi

echo -e "${GREEN}"
cat <<'BANNER'
   ____      _       _       _       _
  / ___|__ _(_)_ __ (_)_ __ (_)_ __ | |__   __ _
 | |   / _` | | '_ \| | '_ \| | '_ \| '_ \ / _` |
 | |__| (_| | | |_) | | | | | | | | | | | | (_| |
  \____\__,_|_| .__/|_|_| |_|_|_| |_|_| |_|\__,_|
              |_|
    🍹 Instalador Automático — Caipirinha Bot
BANNER
echo -e "${NC}"

# 1. Dependências do sistema (Debian / Ubuntu / WSL)
if command -v apt-get >/dev/null 2>&1; then
  info "Instalando dependências do sistema (git, gcc, ffmpeg, imagemagick, python3)..."
  $SUDO apt-get update -qq
  $SUDO apt-get install -y -qq git curl unzip build-essential ffmpeg imagemagick python3 python3-pip ca-certificates
  ok "Dependências do sistema instaladas."
else
  warn "apt-get não encontrado. Certifique-se de ter instalados: git, gcc, ffmpeg, imagemagick, python3 e pip3."
fi

# 2. Go 1.22+ (instala Go oficial se não houver ou for antigo)
need_go=1
if command -v go >/dev/null 2>&1; then
  GO_CURR="$(go version | awk '{print $3}' | sed 's/^go//')"
  GO_MAJOR="$(echo "$GO_CURR" | cut -d. -f1)"
  GO_MINOR="$(echo "$GO_CURR" | cut -d. -f2)"
  if [ "${GO_MAJOR:-0}" -gt 1 ] || { [ "${GO_MAJOR:-0}" -eq 1 ] && [ "${GO_MINOR:-0}" -ge 22 ]; }; then
    ok "Go $GO_CURR já instalado."
    need_go=0
  else
    warn "Go $GO_CURR é antigo (precisa 1.22+). Atualizando para Go $GO_VERSION..."
  fi
fi

if [ "$need_go" -eq 1 ]; then
  ARCH="$(uname -m)"
  case "$ARCH" in
    x86_64)  GO_ARCH="amd64" ;;
    aarch64|arm64) GO_ARCH="arm64" ;;
    *) err "Arquitetura não suportada automaticamente: $ARCH"; exit 1 ;;
  esac
  info "Baixando Go ${GO_VERSION} (${GO_ARCH})..."
  TMP_GO="/tmp/go${GO_VERSION}.linux-${GO_ARCH}.tar.gz"
  curl -fsSL "https://go.dev/dl/go${GO_VERSION}.linux-${GO_ARCH}.tar.gz" -o "$TMP_GO"
  $SUDO rm -rf /usr/local/go
  $SUDO tar -C /usr/local -xzf "$TMP_GO"
  rm -f "$TMP_GO"
  export PATH="/usr/local/go/bin:$PATH"
  if ! grep -q '/usr/local/go/bin' "$HOME/.bashrc" 2>/dev/null; then
    echo 'export PATH="/usr/local/go/bin:$PATH"' >> "$HOME/.bashrc"
  fi
  ok "Go $(go version | awk '{print $3}') instalado em /usr/local/go."
fi

# 3. yt-dlp + yt-dlp-ejs
info "Instalando/atualizando yt-dlp e yt-dlp-ejs..."
if pip3 install -q -U --break-system-packages yt-dlp yt-dlp-ejs 2>/dev/null; then
  ok "yt-dlp instalado."
elif pip3 install -q -U yt-dlp yt-dlp-ejs 2>/dev/null; then
  ok "yt-dlp instalado."
else
  warn "Não foi possível instalar yt-dlp via pip3 automaticamente. Instale depois com: pip3 install -U yt-dlp yt-dlp-ejs"
fi

# 4. Deno (runtime JS para desafios do YouTube no yt-dlp)
if ! command -v deno >/dev/null 2>&1; then
  info "Instalando Deno (usado pelo yt-dlp no YouTube)..."
  curl -fsSL https://deno.land/install.sh | sh -s -- --yes >/dev/null 2>&1 || warn "Falha ao instalar Deno (opcional)."
  export PATH="$HOME/.deno/bin:$PATH"
fi

# 5. Clonar ou atualizar o repositório
if [ -d "$INSTALL_DIR/.git" ]; then
  info "Repositório já existe em $INSTALL_DIR — atualizando..."
  git -C "$INSTALL_DIR" pull --ff-only || warn "Não foi possível dar pull automático."
else
  info "Clonando Caipirinha Bot em $INSTALL_DIR..."
  git clone "$REPO_URL" "$INSTALL_DIR"
fi
cd "$INSTALL_DIR"
ok "Repositório pronto em $INSTALL_DIR."

# 6. Configuração interativa do .env (lendo de /dev/tty para funcionar com curl | bash)
echo ""
info "=== Configuração do .env ==="
if [ -t 0 ] || [ -r /dev/tty ]; then
  read_tty() {
    local prompt="$1"
    local default="$2"
    local val=""
    printf "%s" "$prompt" > /dev/tty
    IFS= read -r val < /dev/tty || true
    val="${val:-$default}"
    printf "%s" "$val"
  }

  BOT_NAME="$(read_tty "Nome do bot [Caipirinha Bot]: " "Caipirinha Bot")"
  BOT_PREFIX="$(read_tty "Prefixo dos comandos [/]: " "/")"
  BOT_OWNERS="$(read_tty "Seu número de WhatsApp (Dono, só dígitos com DDI+DDD, ex: 5511999999999): " "")"
  BOT_OWNERS="$(echo "$BOT_OWNERS" | tr -cd '0-9,')"
  BOT_PAIR_PHONE="$(read_tty "Número do BOT para código de pareamento (deixe vazio para usar QR Code): " "")"
  BOT_PAIR_PHONE="$(echo "$BOT_PAIR_PHONE" | tr -cd '0-9')"
  GEMINI_API_KEY="$(read_tty "GEMINI_API_KEY para /ia e /simi (opcional, Enter para pular): " "")"

  cat > .env <<EOF
# Configurações do Caipirinha Bot
BOT_NAME="${BOT_NAME}"
BOT_PREFIX="${BOT_PREFIX}"
BOT_DB_PATH="caipirinha.db"

# Número do bot para pareamento por código (vazio = QR Code)
BOT_PAIR_PHONE="${BOT_PAIR_PHONE}"

# Números dos donos (separados por vírgula)
BOT_OWNERS="${BOT_OWNERS}"

# Reações de emoji nos comandos (true = desativado por segurança)
BOT_DISABLE_REACTIONS="true"

# Google Gemini API (opcional — fallback automático para Pollinations)
GEMINI_API_KEY="${GEMINI_API_KEY}"
GEMINI_MODEL="gemini-3.5-flash-lite"
EOF
  chmod 600 .env
  ok "Arquivo .env criado com sucesso!"
else
  cp -n .env.example .env 2>/dev/null || true
  warn "Terminal não interativo: copiado .env.example para .env. Edite .env manualmente."
fi

# 7. Compilar o bot
echo ""
info "Compilando o Caipirinha Bot (pode levar ~30-60s na primeira vez)..."
export PATH="/usr/local/go/bin:$HOME/.local/bin:$HOME/.deno/bin:$PATH"
CGO_ENABLED=1 go build -o caipirinha ./cmd/bot
ok "Binário compilado: $INSTALL_DIR/caipirinha"

# 8. Iniciar agora?
echo ""
ok "🎉 Instalação concluída!"
echo -e "   Pasta: ${CYAN}$INSTALL_DIR${NC}"
echo -e "   Para rodar depois: ${CYAN}cd \"$INSTALL_DIR\" && ./caipirinha${NC}"
echo ""

if [ -r /dev/tty ]; then
  printf "Deseja iniciar o Caipirinha Bot agora para parear o WhatsApp? [S/n]: " > /dev/tty
  IFS= read -r START_NOW < /dev/tty || START_NOW="s"
  case "${START_NOW:-s}" in
    [nN]|[nN][aA][oO]|[nN][ãÃ][oO])
      info "Beleza! Quando quiser rodar, execute: cd \"$INSTALL_DIR\" && ./caipirinha"
      ;;
    *)
      info "Iniciando Caipirinha Bot..."
      exec ./caipirinha
      ;;
  esac
fi
