# Flipping PoE2

Programa que mostra as melhores oportunidades de **flipping** na Currency Exchange do Path of Exile 2
(comprar um item num par de moedas onde ele está barato e revender em outro par onde está caro) e explica,
passo a passo e em português, como fazer cada uma.

**Só leitura.** O programa não cria ordens, não compra, não vende, não clica e não lê o jogo. Quem opera é você.

É um **programa único** (feito em Go, como o Go Nate): a tela vai embutida dentro do arquivo, ele abre uma
janela própria e, quando você fecha a janela, ele fecha junto. Não precisa de Python nem de terminal.

## Como instalar (Linux)

```bash
cd ~/apps/poe2-flipping && ./instalar.sh
```

Isso copia o programa para `~/.local/bin/poe2-flipping`, instala o ícone e cria o atalho **Flipping PoE2** no
menu do KDE. Tudo no seu usuário, sem sudo. Pode rodar de novo quantas vezes quiser (por exemplo, depois de
recompilar).

## Como abrir

- **Menu do KDE:** procure **Flipping PoE2** e clique. (Dá para fixar na barra de tarefas com o botão direito.)
- **Duplo clique** no arquivo `dist/poe2-flipping` (ou `~/.local/bin/poe2-flipping`).
- **Terminal:** `poe2-flipping`

A janela é uma janela Qt nativa (o mesmo motor web do KDE). Se ela não abrir, o programa usa o Brave/Chromium em
modo app (sem barra de endereço) como plano B.

Atalhos na janela: **F5** recarrega a tela, **Ctrl +** / **Ctrl -** / **Ctrl 0** mudam o tamanho das letras.

Opções do programa (para quem usa o terminal):

| Comando | O que faz |
|---|---|
| `poe2-flipping -navegador` | abre no navegador em modo app em vez da janela própria |
| `poe2-flipping -servidor` | só sobe o servidor local e mostra o endereço (fecha sozinho após 20 min sem a página aberta) |
| `poe2-flipping -porta 8795` | usa outra porta (o padrão é 8790; se estiver ocupada, ele pega uma livre sozinho) |
| `poe2-flipping -versao` | mostra a versão |

Dá para abrir já filtrado (modo `-servidor` ou `-navegador`): `http://127.0.0.1:8790/?gold=189000&busca=rune&conf=0`
(`conf`: 0 = todas, 1 = média ou alta, 2 = só alta).

## Como atualizar os dados (preços)

Clique em **Atualizar** no canto de cima. Esse botão **só busca preços novos**; ele não troca o programa (para isso,
veja "Atualização do programa" logo abaixo). A tela continua funcionando enquanto ele busca (pode levar até 3 minutos).

- Se a coleta guardada tiver **menos de 1 hora**, ele reaproveita (o poe.ninja só muda mais ou menos 1 vez por hora)
  e avisa na tela. Assim o programa não fica batendo no site à toa.
- Ao abrir, o programa mostra a última coleta guardada, sem ir à internet. A data e a hora dos dados ficam sempre
  no topo.

**Atenção:** os números são médias de negócios já fechados (poe.ninja), não o preço ao vivo. Confira no jogo
(segure Alt em cima do Market Ratio para ver o livro de ordens) antes de operar.

## Atualização do programa (automática)

O programa se atualiza sozinho pelo GitHub Releases do repositório público
[soaresprog/poe2-flipping](https://github.com/soaresprog/poe2-flipping), igual ao Go Nate. Isso é separado do botão
**Atualizar** (que só mexe nos preços).

**Como você (ou o amigo no Windows) recebe uma versão nova:**

1. Ao abrir, o programa procura uma versão nova **em segundo plano**. No canto de cima aparece a versão (ex.: `v2.1.0`)
   com uma rodinha e "verificando…"; a tela continua funcionando normalmente.
2. Se houver versão nova, aparece um aviso no canto de baixo da janela: **"Versão X do Flipping PoE2 disponível"**, com
   as novidades e os botões **Atualizar agora** e **Depois**. "Depois" esconde o aviso até fechar o programa; para
   ver de novo, clique na versão no topo (que fica verde, escrito "vX disponível").
3. Em **Atualizar agora**, o programa baixa a versão nova, **confere o SHA256** com o da release e só então troca o
   arquivo. Se o download vier diferente, nada é trocado e o aviso mostra o erro.
4. O programa fecha e abre de novo sozinho, já na versão nova (uns segundos).
   - **Linux:** o arquivo `~/.local/bin/poe2-flipping` é trocado na hora.
   - **Windows:** o `PoeFlipping.exe` em uso é renomeado para `PoeFlipping.exe.old`, o novo vai no lugar e o `.old` é
     apagado na próxima vez que o programa abre. Se a troca falhar, o arquivo antigo volta. Dica: deixe o `.exe`
     numa pasta sua (Documentos, Área de Trabalho), não em `Arquivos de Programas`, senão ele não tem permissão para
     se trocar.
5. Sem internet, ou se ainda não existir nenhuma release, ele não mostra nada (só anota no log).

Clicar na versão no topo procura de novo na hora. Para desligar a procura automática, abra com a variável
`POE2_FLIPPING_SEM_ATUALIZACAO=1`.

## Como publicar uma versão nova

Tudo pelo script `scripts/publicar.sh` (precisa do `gh` logado na conta `soaresprog`; ele já está).

1. Faça as mudanças e teste: `go test ./...` e `./build.sh linux && ./instalar.sh`.
2. Suba a versão na constante `Versao` em `main.go` (versão semântica `X.Y.Z`, ex.: `"2.1.0"` → `"2.2.0"`).
   Ela precisa ser **maior** que a última publicada.
3. Faça o commit e o push:
   ```bash
   git add -A && git commit -m "Flipping PoE2 2.2.0: o que mudou" && git push
   ```
4. Publique:
   ```bash
   scripts/publicar.sh "O que mudou nesta versão"     # notas na linha de comando
   scripts/publicar.sh -f notas.md                     # notas num arquivo
   scripts/publicar.sh                                  # notas = commits desde a última versão
   ```
   O script confere que a versão é maior que a última release, que não há mudanças sem commit e que o seu commit é
   igual ao `origin/main`; roda os testes; compila os dois programas (`./build.sh`); calcula o SHA256 de cada um
   (`SHA256SUMS.txt`); monta o `latest.json` (versão, notas, links e hashes) em `dist/release-vX.Y.Z/`; mostra tudo
   e **pergunta antes de publicar**. Respondendo `s`, cria a release `vX.Y.Z` com o `gh` e anexa os arquivos.
5. Pronto: quem abrir o programa (Linux ou Windows) vê o aviso "Atualizar agora". Para o seu próprio PC, também dá
   para rodar `./instalar.sh` direto.

O programa lê sempre
`https://github.com/soaresprog/poe2-flipping/releases/latest/download/latest.json` (a última release publicada).
Exemplo do `latest.json`:

```json
{
  "versao": "2.2.0",
  "notas": "- o que mudou",
  "data": "2026-12-20T12:00:00Z",
  "arquivos": {
    "windows-amd64": { "nome": "PoeFlipping.exe", "url": "https://github.com/.../PoeFlipping.exe", "sha256": "…" },
    "linux-amd64":   { "nome": "poe2-flipping",   "url": "https://github.com/.../poe2-flipping",   "sha256": "…" }
  }
}
```

**Importante:** cópias feitas antes desta mudança (o `PoeFlipping.exe` que já foi mandado para amigos, e o
`~/.local/bin/poe2-flipping` instalado antes) não sabem se atualizar. Elas precisam receber o programa da primeira
release uma vez "na mão" (no Linux: `./instalar.sh`); dali em diante, as versões novas chegam sozinhas.

## Como usar

1. Digite o seu gold no campo **Seu gold** (ex.: `189000`, `189 mil` ou `189k`). Rotas que custam mais gold somem
   (ou aparecem em tamanho menor, se marcar a caixinha).
2. Use a busca para filtrar por item e **Moeda da rota** (Todas, Divine, Exalted ou Chaos) para ver só as rotas que
   compram ou vendem naquela moeda. Comece por rotas de **confiança alta**.
3. Clique em **Como fazer** no card: abre o passo a passo com quantidades, preço-teto de compra, preço-piso de venda
   e o que fazer se não vender. Os termos do jogo são explicados na primeira vez que aparecem; tem também o botão
   **Glossário**.
4. Depois de operar, anote o que pagou, o que vendeu e a taxa de gold real na nota **PoE2 - Flipping** do Obsidian.

## Visual (2.1)

Tema verde e preto feito com o catálogo **VIU** (servidor `ui_catalog`, api.virtues.now). Base: o estilo web
**Modal** (fundo quase preto, bordas finas com tom verde, verde "Lime Pulse" só no que importa). Componentes do VIU
portados para HTML/CSS puro (a tela não usa React), com a origem anotada no topo do `web/estilo.css`:

| Componente do VIU | Onde aparece |
|---|---|
| `21st:ravikatiyar162/card-10` (Stat Card) | lucro líquido em destaque no card, com a margem no indicador |
| `21st:claude-ai/spotlight` (Spotlight Cards) | borda verde que acompanha o mouse nos cards |
| `21st:quantvansh/watermelon-dot-badge` (Dot Badge) | selo de confiança e selo da liga |
| `21st:alwkala/progress` (Progress Bar) | barra de "dias com lucro" e a barra do "Atualizando…" |
| `21st:sean0205/c-stepper-15` (Vertical Titled Stepper) | passo a passo do "Como fazer" |
| `21st:sean0205/c-input-group-25` (Search Input with Results Count) | busca por item com a contagem de rotas |
| `21st:adobe/css-segmentedcontrol` (Segmented Control) | confiança mínima e moeda da rota (com o ícone de cada moeda) |
| `21st:redrob-labs/alert` (Alert) | aviso da data dos dados, faixa de carregamento e erros |

Layout: filtros e aviso dos dados numa coluna à esquerda (vão para cima em telas estreitas) e os cards à direita.
Fontes Inter + Geist Mono (OFL) e ícones Lucide (ISC) continuam embutidos: nada é baixado ao abrir. Os ícones dos
itens do jogo são outra coisa: vêm do cache local (veja "Ícones das moedas e dos itens").

## Ícones das moedas e dos itens

Cada moeda e cada item (Divine, Exalted, Chaos, Orb of Alchemy, Reaver Catalyst, Uncut Support Gem…) aparece com o
ícone dele nos cards, no passo a passo "Como fazer", na busca (quando ela cai num item só) e no filtro de moeda.

- **De onde vêm:** do próprio poe.ninja, a mesma fonte dos preços. O overview de cada categoria já traz a URL da
  imagem de cada item (campo `image`, servido de `assets.poe.ninja`). O programa usa essa URL; não inventa endereço.
- **Baixados uma vez só**, em segundo plano, para o cache local (nome estável por item, ex.: `Currency__divine.webp`):
  - Linux: `~/.cache/poe2-flipping/icones/`
  - Windows: `%LOCALAPPDATA%\PoeFlipping\icones\`

  Ao abrir de novo, tudo sai do cache, sem internet. Só vai à rede um item novo que ainda não tem ícone (no máximo
  1 leitura do overview por categoria a cada 6 horas, e o download só daquele ícone). Apagar a pasta é seguro: os
  ícones voltam na próxima abertura.
- **Sem internet ou sem ícone:** aparece uma plaquinha discreta com a inicial do nome (no tom verde e preto do tema).
  A tela continua funcionando normalmente.
- **Direitos:** as imagens dos itens são da **Grinding Gear Games**. Por isso **nenhuma imagem do jogo está neste
  repositório nem dentro do programa**: elas ficam só no cache local de quem usa, baixadas da URL da fonte. Detalhes
  no comentário do topo de `icones.go`.

## De onde vêm os números

- **No seu PC (Linux):** o programa roda o comando `poe2-flip` (`~/.local/bin/poe2-flip`) com
  `--propostas 200 --json`, igual ao app antigo. É o `poe2-flip` que fala com o poe.ninja, respeitando os limites
  do site, o cache de 60 minutos e a trava compartilhada com o `poe2-mercado`. As cotações base saem do cache dele
  (`~/.local/share/poe2-flip/coleta.json`).
- **Sem o `poe2-flip` (Windows, PC dos amigos):** o próprio programa lê as médias públicas do poe.ninja com a mesma
  conta (arquivo `fonte_nativa.go`), com no máximo 4 pedidos ao mesmo tempo, pausa entre eles, cache de 60 minutos
  e parada imediata se o site pedir para esperar. Nunca usa a API de trade da GGG.

Ajustes (gold por hora de farm, quanto vale 1 hora de farm em Divine, taxas de gold) ficam em
`~/.config/quasar/poe2-flip.yaml` (no Windows, `%LOCALAPPDATA%\PoeFlipping\config.yaml`, opcional).

- As taxas de gold por moeda (800 Divine, 160 Chaos, 120 Exalted) vêm do hand-off e **ainda não foram conferidas no jogo**.
- A taxa de pedir o próprio item não entra na conta; o card mostra o teto: se o jogo cobrar mais que aquilo por unidade,
  a rota não compensa.

## Windows (para os amigos)

O arquivo `dist/PoeFlipping.exe` é o programa inteiro para Windows 10/11: **um arquivo só, sem instalar**.
Mande o `.exe` para o amigo; ele dá duplo clique e pronto.

- A janela usa o **WebView2** (o motor do Edge, que já vem no Windows 10/11). Se faltar, o programa avisa e mostra o
  link do "Microsoft Edge WebView2 Runtime" (grátis, da Microsoft).
- O Windows SmartScreen pode avisar "o Windows protegeu o computador" porque o `.exe` não é assinado: clique em
  **Mais informações → Executar assim mesmo**.
- Na primeira vez, a lista começa vazia e o programa faz a coleta no poe.ninja sozinho (leva de 1 a 3 minutos).
- Dados e log ficam em `%LOCALAPPDATA%\PoeFlipping`.

## Como compilar

Precisa do Go (já instalado pelo brew). A janela Qt do Linux é compilada num container Fedora pelo podman
(reaproveita o container do Go Nate); o binário dela já fica salvo em `janela-linux/`, então normalmente nem precisa.

```bash
./build.sh            # Linux + Windows
./build.sh linux      # só o Linux
./build.sh windows    # só o .exe
./build.sh janela     # recompila a janela Qt e o Linux
go test ./...         # confere a conta em Go (bate com a do poe2-flip) e a atualização (versões, SHA256, troca)
```

Saída em `dist/`: `poe2-flipping` (Linux), `PoeFlipping.exe` (Windows) e `poe2-flipping.png` (ícone).
A versão fica na constante `Versao` em `main.go` (é ela que a atualização automática compara).

## Arquivos

| Arquivo | Para quê |
|---|---|
| `main.go` | abre o servidor local (só 127.0.0.1) e a janela |
| `servidor.go` | API da tela, estado, Atualizar (preços) em segundo plano, roda o `poe2-flip` |
| `icones.go`, `icones_test.go` | ícones dos itens: URL do poe.ninja, cache local (nada do jogo no repositório) e `/api/icone/…` |
| `atualizacao.go`, `atualizacao_test.go` | atualização automática do programa pelo GitHub Releases (versões, SHA256, troca segura) |
| `scripts/publicar.sh` | publica uma versão nova (build, SHA256SUMS, latest.json, release com o `gh`) |
| `fonte_nativa.go`, `config_flip.go` | a conta do `poe2-flip` em Go, para quando ele não existe (Windows) |
| `janela_linux.go`, `janela-linux/` | janela Qt WebEngine (embutida no binário) e plano B do navegador |
| `janela_windows.go`, `winres/` | janela WebView2, ícone e dados do `.exe` |
| `web/` | a tela (HTML, CSS, JS, fontes Inter e Geist Mono, ícones Lucide), embutida no binário |
| `build.sh`, `instalar.sh` | compilar e instalar |
| `icone.svg`, `icone.png` | ícone |
| `legacy/` | o servidor Python antigo (não é mais usado pelo atalho; guardado só como referência) |

Log: `~/.local/state/poe2-flipping/programa.log` (Windows: `%LOCALAPPDATA%\PoeFlipping\programa.log`).
