#!/usr/bin/env bash
# Gera o Flipping PoE2 em dist/:
#   dist/poe2-flipping     -> Linux (um arquivo só: interface, janela Qt e ícone embutidos)
#   dist/PoeFlipping.exe   -> Windows (um arquivo só, portátil; manda para os amigos)
#   dist/poe2-flipping.png -> ícone para o atalho
# Uso: ./build.sh            (tudo)
#      ./build.sh linux      (só o Linux)
#      ./build.sh windows    (só o .exe)
#      ./build.sh janela     (recompila a janela Qt; precisa do podman)
# A versão vem da constante Versao em main.go.
set -euo pipefail
cd "$(dirname "$0")"
export PATH="/home/linuxbrew/.linuxbrew/bin:$HOME/go/bin:$PATH" CGO_ENABLED=0
ALVO="${1:-tudo}"
VERSAO=$(sed -n 's/^const Versao = "\([^"]*\)".*/\1/p' main.go)
mkdir -p dist

# Janela Qt WebEngine (Linux). Usa as bibliotecas Qt do próprio sistema; os
# cabeçalhos (-devel) não existem no Bazzite, então compila num container
# Fedora da mesma versão (reaproveita o container do Go Nate, se existir).
compilar_janela() {
  local IMG=registry.fedoraproject.org/fedora-toolbox:$(rpm -E %fedora) C=gt-build
  if ! podman container exists "$C"; then
    C=pf-build
    podman container exists "$C" || {
      podman run -d --name "$C" "$IMG" sleep infinity
      podman exec "$C" dnf install -y -q gcc-c++ qt6-qtwebengine-devel qt6-qtbase-devel pkgconf-pkg-config
    }
  fi
  podman start "$C" >/dev/null
  podman exec "$C" mkdir -p /tmp/pf
  podman cp janela-linux/janela.cpp "$C":/tmp/pf/janela.cpp
  podman exec -w /tmp/pf "$C" bash -c \
    'g++ -O2 -std=c++17 -fPIC janela.cpp -o poe2-flipping-janela $(pkg-config --cflags --libs Qt6WebEngineWidgets Qt6WebEngineCore Qt6Widgets) -Wl,--as-needed -s'
  podman cp "$C":/tmp/pf/poe2-flipping-janela janela-linux/poe2-flipping-janela
  podman stop -t 1 "$C" >/dev/null 2>&1 || true
}

if [[ $ALVO == janela || ! -s janela-linux/poe2-flipping-janela ]]; then
  [[ $ALVO == windows ]] || compilar_janela
fi

if [[ $ALVO == tudo || $ALVO == windows ]]; then
  command -v go-winres >/dev/null || go install github.com/tc-hib/go-winres@latest
  V4="${VERSAO%%-*}.0"
  sed -E -e "s/(\"(version|file_version|product_version)\": )\"[0-9.]+\"/\1\"$V4\"/g" \
         -e "s/(\"(ProductVersion|FileVersion)\": )\"[^\"]*\"/\1\"$VERSAO\"/g" winres/winres.json > winres/.winres-versao.json
  (cd winres && go-winres make --in .winres-versao.json --out ../rsrc --arch amd64)
  rm -f winres/.winres-versao.json
  GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "-s -w -H=windowsgui" -o dist/PoeFlipping.exe .
fi

if [[ $ALVO == tudo || $ALVO == linux || $ALVO == janela ]]; then
  GOOS=linux GOARCH=amd64 go build -trimpath -ldflags "-s -w" -o dist/poe2-flipping.novo .
  mv -f dist/poe2-flipping.novo dist/poe2-flipping
fi
cp -f icone.png dist/poe2-flipping.png
ls -lh dist/
