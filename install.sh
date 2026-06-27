#!/bin/sh
# eci-cli installer. Usage:
#   curl -fsSL https://raw.githubusercontent.com/Romeraaa/eci-cli/main/install.sh | sh
#
# Env:
#   ECI_VERSION      version tag to install (default: latest)
#   ECI_INSTALL_DIR  install directory (default: ~/.local/bin)
set -eu

REPO="Romeraaa/eci-cli"
BIN="eci"
INSTALL_DIR="${ECI_INSTALL_DIR:-$HOME/.local/bin}"

err() { printf 'install: %s\n' "$1" >&2; exit 1; }

# --- detect platform ---
os="$(uname -s | tr '[:upper:]' '[:lower:]')"
case "$os" in
  linux)  os="linux" ;;
  darwin) os="darwin" ;;
  msys*|mingw*|cygwin*) os="windows" ;;
  *) err "SO no soportado: $os" ;;
esac

arch="$(uname -m)"
case "$arch" in
  x86_64|amd64) arch="amd64" ;;
  arm64|aarch64) arch="arm64" ;;
  *) err "arquitectura no soportada: $arch" ;;
esac

ext="tar.gz"
[ "$os" = "windows" ] && ext="zip"

# --- resolve version ---
# Resolve "latest" via the releases/latest redirect (no GitHub API, so it isn't
# subject to unauthenticated API rate limits).
ver="${ECI_VERSION:-latest}"
if [ "$ver" = "latest" ]; then
  ver="$(curl -fsSLI -o /dev/null -w '%{url_effective}' \
    "https://github.com/$REPO/releases/latest" | sed -E 's#.*/tag/##')" || true
  case "$ver" in
    v*) : ;;
    *) err "no se pudo resolver la última versión (¿hay releases publicadas?)" ;;
  esac
fi

asset="${BIN}_${ver#v}_${os}_${arch}.${ext}"
url="https://github.com/$REPO/releases/download/$ver/$asset"

tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT

printf 'install: descargando %s\n' "$url" >&2
curl -fsSL "$url" -o "$tmp/$asset" || err "descarga fallida: $url"

cd "$tmp"
if [ "$ext" = "zip" ]; then
  unzip -q "$asset"
else
  tar -xzf "$asset"
fi

mkdir -p "$INSTALL_DIR"
binfile="$BIN"
[ "$os" = "windows" ] && binfile="$BIN.exe"
install -m 0755 "$binfile" "$INSTALL_DIR/$binfile" 2>/dev/null || {
  cp "$binfile" "$INSTALL_DIR/$binfile" && chmod 0755 "$INSTALL_DIR/$binfile"
}

printf 'install: instalado en %s/%s\n' "$INSTALL_DIR" "$binfile" >&2
case ":$PATH:" in
  *":$INSTALL_DIR:"*) ;;
  *) printf 'install: añade %s a tu PATH\n' "$INSTALL_DIR" >&2 ;;
esac
