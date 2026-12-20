#!/usr/bin/env bash
# Instala o Flipping PoE2 só para o seu usuário (tudo no ~/.local, sem sudo):
#   ~/.local/bin/poe2-flipping                         o programa (um arquivo só)
#   ~/.local/share/icons/hicolor/256x256/apps/...      o ícone
#   ~/.local/share/applications/poe2-flipping.desktop  o atalho "Flipping PoE2" do menu
# Se ainda não houver build, roda o ./build.sh linux antes. Pode rodar de novo quantas vezes quiser.
set -euo pipefail
DIR="$(cd "$(dirname "$0")" && pwd)"
[[ -x $DIR/dist/poe2-flipping ]] || "$DIR/build.sh" linux

mkdir -p ~/.local/bin ~/.local/share/applications ~/.local/share/icons/hicolor/256x256/apps
# o atalho antigo era um link para o script que subia o servidor Python; troca pelo programa
rm -f ~/.local/bin/poe2-flipping
install -m755 "$DIR/dist/poe2-flipping" ~/.local/bin/poe2-flipping
install -m644 "$DIR/icone.png" ~/.local/share/icons/hicolor/256x256/apps/poe2-flipping.png
rm -f ~/.local/share/icons/hicolor/scalable/apps/poe2-flipping.svg   # ícone da versão antiga

cat > ~/.local/share/applications/poe2-flipping.desktop <<D
[Desktop Entry]
Type=Application
Name=Flipping PoE2
GenericName=Oportunidades de flipping do Path of Exile 2
Comment=Melhores rotas de compra e revenda na Currency Exchange, com passo a passo (só leitura)
Exec=$HOME/.local/bin/poe2-flipping
TryExec=$HOME/.local/bin/poe2-flipping
Icon=poe2-flipping
Terminal=false
Categories=Game;
Keywords=poe2;path of exile;flip;flipping;currency;exchange;mercado;
StartupWMClass=poe2-flipping
StartupNotify=true
D
chmod +x ~/.local/share/applications/poe2-flipping.desktop
update-desktop-database ~/.local/share/applications 2>/dev/null || true
gtk-update-icon-cache -q ~/.local/share/icons/hicolor 2>/dev/null || true
command -v kbuildsycoca6 >/dev/null && kbuildsycoca6 >/dev/null 2>&1 || true
echo "instalado: $(~/.local/bin/poe2-flipping -versao) -> 'Flipping PoE2' no menu (ou o comando poe2-flipping)"
