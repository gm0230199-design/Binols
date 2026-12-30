#!/usr/bin/env bash
# Instalador sin dependencias para Binols 7.2.6 en macOS Apple Silicon (arm64, CGO_ENABLED=0).
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
INSTALL_DIR="${HOME}/Applications/Binols"
BIN_DIR="${HOME}/.local/bin"

mkdir -p "$INSTALL_DIR" "$BIN_DIR"

for f in binols binols-hub LICENSE README.md MANUAL_DE_USO.md MANUAL_EN.md; do
  if [[ -f "$SCRIPT_DIR/$f" ]]; then
    cp -f "$SCRIPT_DIR/$f" "$INSTALL_DIR/$f"
  fi
done

chmod +x "$INSTALL_DIR/binols"
[[ -f "$INSTALL_DIR/binols-hub" ]] && chmod +x "$INSTALL_DIR/binols-hub"

# Quitar atributo quarantine de descarga si el usuario lo ejecuta localmente
xattr -dr com.apple.quarantine "$INSTALL_DIR" 2>/dev/null || true

ln -sf "$INSTALL_DIR/binols" "$BIN_DIR/binols"
[[ -f "$INSTALL_DIR/binols-hub" ]] && ln -sf "$INSTALL_DIR/binols-hub" "$BIN_DIR/binols-hub"

cat > "$INSTALL_DIR/Binols.command" <<EOF
#!/usr/bin/env bash
cd "$INSTALL_DIR"
exec "$INSTALL_DIR/binols" ui "\$@"
EOF
chmod +x "$INSTALL_DIR/Binols.command"

echo "Binols 7.2.6 instalado en $INSTALL_DIR"
echo "Abre $INSTALL_DIR/Binols.command o ejecuta 'binols --help'."
