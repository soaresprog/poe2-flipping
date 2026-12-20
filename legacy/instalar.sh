#!/bin/bash
# OBSOLETO: instalava o app antigo (servidor Python). Use o ../instalar.sh do programa novo.
# Instala o comando poe2-flipping, o ícone e o atalho do menu (tudo no ~/.local, sem sudo).
set -eu
DIR="$(cd "$(dirname "$0")" && pwd)"
chmod +x "$DIR/bin/poe2-flipping" "$DIR/servidor.py"
mkdir -p ~/.local/bin ~/.local/share/applications ~/.local/share/icons/hicolor/scalable/apps
ln -sf "$DIR/bin/poe2-flipping" ~/.local/bin/poe2-flipping
cp "$DIR/icone.svg" ~/.local/share/icons/hicolor/scalable/apps/poe2-flipping.svg
cat > ~/.local/share/applications/poe2-flipping.desktop <<D
[Desktop Entry]
Type=Application
Name=Flipping PoE2
GenericName=Oportunidades de flipping do Path of Exile 2
Comment=Melhores rotas de compra e revenda na Currency Exchange, com passo a passo (só leitura)
Exec=$HOME/.local/bin/poe2-flipping
Icon=poe2-flipping
Terminal=false
Categories=Game;
Keywords=poe2;path of exile;flip;flipping;currency;exchange;mercado;
StartupWMClass=poe2-flipping
D
update-desktop-database ~/.local/share/applications 2>/dev/null || true
echo "instalado: comando poe2-flipping e 'Flipping PoE2' no menu"
