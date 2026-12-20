#!/usr/bin/env bash
# Publica uma versão nova do Flipping PoE2 no GitHub Releases.
#
# Antes: suba a constante Versao em main.go (ex.: "2.1.0" -> "2.2.0"),
# faça o commit e o git push. Depois:
#
#   scripts/publicar.sh "O que mudou nesta versão"
#   scripts/publicar.sh -f notas.md          (notas num arquivo)
#   scripts/publicar.sh                      (notas = commits desde a última tag)
#
# O script: compila Linux e Windows (./build.sh), calcula o SHA256 de cada
# binário, monta o latest.json (versão, notas, links e hashes) e cria a release
# vX.Y.Z com o gh, anexando tudo. Os programas já instalados leem
#   https://github.com/soaresprog/poe2-flipping/releases/latest/download/latest.json
# ao abrir e oferecem a atualização.
set -euo pipefail
cd "$(dirname "$0")/.."
REPO=soaresprog/poe2-flipping
export PATH="/home/linuxbrew/.linuxbrew/bin:$HOME/go/bin:$PATH"

erro() { echo "ERRO: $*" >&2; exit 1; }

NOTAS=""
if [[ ${1:-} == -f ]]; then
  [[ -f ${2:-} ]] || erro "arquivo de notas não encontrado: ${2:-}"
  NOTAS=$(cat "$2")
elif [[ -n ${1:-} ]]; then
  NOTAS=$1
fi

VERSAO=$(sed -n 's/^const Versao = "\([^"]*\)".*/\1/p' main.go)
[[ $VERSAO =~ ^[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.]+)?$ ]] || erro "não achei uma versão X.Y.Z em main.go (achei '$VERSAO')"
TAG="v$VERSAO"
echo "== Flipping PoE2 $VERSAO ($TAG)"

command -v gh >/dev/null || erro "falta o gh (GitHub CLI)"
gh auth status >/dev/null 2>&1 || erro "faça 'gh auth login' antes"
command -v python3 >/dev/null || erro "falta o python3 (usado para montar o latest.json)"

# 1) a tag não pode existir e a versão precisa ser maior que a última publicada
if gh release view "$TAG" --repo "$REPO" >/dev/null 2>&1; then
  erro "a release $TAG já existe. Suba a Versao em main.go."
fi
ULTIMA=$(gh release view --repo "$REPO" --json tagName -q .tagName 2>/dev/null || true)
if [[ -n $ULTIMA ]]; then
  MAIOR=$(printf '%s\n%s\n' "${ULTIMA#v}" "$VERSAO" | sort -V | tail -n1)
  if [[ $MAIOR != "$VERSAO" || ${ULTIMA#v} == "$VERSAO" ]]; then
    erro "a versão $VERSAO não é maior que a última publicada ($ULTIMA)"
  fi
  echo "   última publicada: $ULTIMA"
fi

# 2) o código da release é o da main no GitHub: tudo precisa estar commitado e enviado
if [[ -n $(git status --porcelain --untracked-files=no) ]]; then
  erro "há mudanças sem commit. Faça o commit (e o push) antes de publicar."
fi
git fetch -q origin main
if [[ $(git rev-parse HEAD) != $(git rev-parse origin/main) ]]; then
  erro "o commit local é diferente do origin/main. Dê 'git push' (ou 'git pull') antes de publicar."
fi

if [[ -z $NOTAS ]]; then
  if [[ -n $ULTIMA ]] && git rev-parse -q --verify "refs/tags/$ULTIMA" >/dev/null; then
    NOTAS=$(git log --pretty='- %s' "$ULTIMA"..HEAD)
  else
    NOTAS=$(git log --pretty='- %s' -n 10)
  fi
fi

# 3) testes e build (Linux com a janela Qt embutida + Windows)
go test ./... || erro "os testes falharam; nada foi publicado"
rm -f dist/poe2-flipping dist/PoeFlipping.exe
./build.sh
for f in dist/PoeFlipping.exe dist/poe2-flipping; do
  [[ -s $f ]] || erro "o build não gerou $f"
done
dist/poe2-flipping -versao | grep -qx "Flipping PoE2 $VERSAO" || erro "dist/poe2-flipping não diz a versão $VERSAO"

# 4) pasta da release: binários + SHA256SUMS.txt + latest.json
SAIDA="dist/release-$TAG"
rm -rf "$SAIDA"
mkdir -p "$SAIDA"
cp dist/PoeFlipping.exe dist/poe2-flipping "$SAIDA/"
(cd "$SAIDA" && sha256sum PoeFlipping.exe poe2-flipping > SHA256SUMS.txt)
cat "$SAIDA/SHA256SUMS.txt"

BASE="https://github.com/$REPO/releases/download/$TAG"
VERSAO="$VERSAO" NOTAS="$NOTAS" BASE="$BASE" SAIDA="$SAIDA" python3 -I - <<'PY'
import hashlib, json, os, datetime
saida, base = os.environ["SAIDA"], os.environ["BASE"]
def arq(nome):
    with open(os.path.join(saida, nome), "rb") as f:
        h = hashlib.sha256(f.read()).hexdigest()
    return {"nome": nome, "url": f"{base}/{nome}", "sha256": h}
info = {
    "versao": os.environ["VERSAO"],
    "notas": os.environ["NOTAS"].strip(),
    "data": datetime.datetime.now(datetime.timezone.utc).strftime("%Y-%m-%dT%H:%M:%SZ"),
    "arquivos": {"windows-amd64": arq("PoeFlipping.exe"), "linux-amd64": arq("poe2-flipping")},
}
with open(os.path.join(saida, "latest.json"), "w", encoding="utf-8") as f:
    json.dump(info, f, ensure_ascii=False, indent=2)
PY
echo "== latest.json"
cat "$SAIDA/latest.json"
echo

# 5) confirmação e publicação
echo "== Notas:"
echo "$NOTAS"
echo
read -r -p "Publicar a release $TAG em $REPO (pública)? [s/N] " RESP
[[ $RESP == [sS]* ]] || { echo "Cancelado. Nada foi publicado (arquivos em $SAIDA)."; exit 0; }

gh release create "$TAG" --repo "$REPO" --target main --title "Flipping PoE2 $VERSAO" --notes "$NOTAS" --latest \
  "$SAIDA/PoeFlipping.exe" "$SAIDA/poe2-flipping" "$SAIDA/SHA256SUMS.txt" "$SAIDA/latest.json"

echo "== Publicado: https://github.com/$REPO/releases/tag/$TAG"
echo "   Os programas instalados vão oferecer a atualização na próxima vez que abrirem."
