#!/usr/bin/env bash
# Instalador automático de Binols Hub 7.2.2 para Oracle Cloud Always Free (Ubuntu 22.04/24.04 AMD64 o ARM64).
# Uso: sudo bash install-oracle.sh hub.tudominio.com
set -euo pipefail

if [[ "${EUID:-$(id -u)}" -ne 0 ]]; then
  echo "Error: ejecuta este script como root (sudo bash install-oracle.sh <tu-dominio>)" >&2
  exit 1
fi

DOMAIN="${1:-}"
if [[ -z "$DOMAIN" ]]; then
  echo "Uso: sudo bash install-oracle.sh <tu-dominio-o-duckdns>" >&2
  echo "Ejemplo: sudo bash install-oracle.sh binols-hub.duckdns.org" >&2
  exit 1
fi

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ARCH="$(uname -m)"
case "$ARCH" in
  x86_64|amd64)   BIN_SRC="$SCRIPT_DIR/binols-hub-linux-amd64" ;;
  aarch64|arm64)  BIN_SRC="$SCRIPT_DIR/binols-hub-linux-arm64" ;;
  *)
    echo "Arquitectura no soportada: $ARCH" >&2
    exit 1
    ;;
esac

if [[ ! -f "$BIN_SRC" ]]; then
  echo "No se encontró el binario $BIN_SRC junto al script." >&2
  exit 1
fi

echo "[1/6] Instalando dependencias y Caddy (HTTPS automático Let's Encrypt)..."
apt-get update -y
apt-get install -y --no-install-recommends ca-certificates curl debian-keyring debian-archive-keyring apt-transport-https iptables-persistent
if ! command -v caddy >/dev/null 2>&1; then
  curl -1sLf 'https://dl.cloudsmith.io/public/caddy/stable/gpg.key' | gpg --dearmor -o /usr/share/keyrings/caddy-stable-archive-keyring.gpg
  curl -1sLf 'https://dl.cloudsmith.io/public/caddy/stable/debian.deb.txt' > /etc/apt/sources.list.d/caddy-stable.list
  apt-get update -y
  apt-get install -y caddy
fi

echo "[2/6] Abriendo puertos 80/443 en iptables de Oracle Cloud Ubuntu..."
# Las imágenes Ubuntu de Oracle Cloud incluyen una regla REJECT al final de INPUT; insertamos ACCEPT antes.
for PORT in 80 443; do
  if ! iptables -C INPUT -p tcp --dport "$PORT" -j ACCEPT 2>/dev/null; then
    iptables -I INPUT 6 -m state --state NEW -p tcp --dport "$PORT" -j ACCEPT || iptables -I INPUT 1 -p tcp --dport "$PORT" -j ACCEPT
  fi
done
netfilter-persistent save || true

echo "[3/6] Creando usuario del sistema 'binols' y /var/lib/binols-hub..."
id -u binols >/dev/null 2>&1 || useradd --system --home /var/lib/binols-hub --shell /usr/sbin/nologin binols
install -d -o binols -g binols -m 0750 /var/lib/binols-hub /var/lib/binols-hub/keys
install -m 0755 "$BIN_SRC" /usr/local/bin/binols-hub

echo "[4/6] Instalando servicio systemd binols-hub.service..."
install -m 0644 "$SCRIPT_DIR/binols-hub.service" /etc/systemd/system/binols-hub.service
systemctl daemon-reload
systemctl enable --now binols-hub.service

echo "[5/6] Configurando Caddy HTTPS para $DOMAIN..."
sed "s|hub\.tudominio\.com|$DOMAIN|g" "$SCRIPT_DIR/Caddyfile" > /etc/caddy/Caddyfile
caddy validate --config /etc/caddy/Caddyfile
systemctl enable --now caddy
systemctl reload caddy

echo "[6/6] Verificando salud local del Hub..."
sleep 2
curl -fsS http://127.0.0.1:8787/health
echo ""
echo "=================================================================="
echo " Binols Hub 7.2.2 activo en https://$DOMAIN"
echo " Comprueba desde fuera: curl https://$DOMAIN/health"
echo " Siguiente paso: publica hub_endpoint.json en gm0230199-design/BinECU:"
echo "   {\"hub_url\": \"https://$DOMAIN\", \"active\": true}"
echo "=================================================================="
