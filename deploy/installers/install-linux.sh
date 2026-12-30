#!/usr/bin/env bash
# Instalador sin dependencias para Binols 7.2.6 en Linux x86_64 (CGO_ENABLED=0, X11 puro Go).
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
INSTALL_DIR="${HOME}/.local/share/binols"
BIN_DIR="${HOME}/.local/bin"
APP_DIR="${HOME}/.local/share/applications"

mkdir -p "$INSTALL_DIR" "$BIN_DIR" "$APP_DIR"

for f in binols binols-hub LICENSE README.md MANUAL_DE_USO.md MANUAL_EN.md; do
  if [[ -f "$SCRIPT_DIR/$f" ]]; then
    cp -f "$SCRIPT_DIR/$f" "$INSTALL_DIR/$f"
  fi
done

chmod +x "$INSTALL_DIR/binols"
[[ -f "$INSTALL_DIR/binols-hub" ]] && chmod +x "$INSTALL_DIR/binols-hub"

ln -sf "$INSTALL_DIR/binols" "$BIN_DIR/binols"
[[ -f "$INSTALL_DIR/binols-hub" ]] && ln -sf "$INSTALL_DIR/binols-hub" "$BIN_DIR/binols-hub"

cat > "$APP_DIR/binols.desktop" <<EOF
[Desktop Entry]
Type=Application
Name=Binols 7.2.6
Comment=Native ECU Calibration & Map Editor
Exec=$INSTALL_DIR/binols ui
Terminal=false
Categories=Development;Engineering;
EOF

echo "Binols 7.2.6 instalado en $INSTALL_DIR"
echo "Ejecuta 'binols ui' o 'binols --help' (asegura ~/.local/bin en tu PATH)."
