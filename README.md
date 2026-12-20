# Flipping PoE2

App local que mostra as melhores oportunidades de **flipping** na Currency Exchange do Path of Exile 2
(comprar um item num par de moedas onde ele está barato e revender em outro par onde está caro) e explica,
passo a passo e em português, como fazer cada uma.

**Só leitura.** O app não cria ordens, não compra, não vende, não clica e não lê o jogo. Quem opera é você.

## Como abrir

- Pelo menu do KDE: procure **Flipping PoE2**.
- Ou no terminal: `poe2-flipping`

Isso sobe o servidor local (http://127.0.0.1:8790/) e abre uma janela do Brave em modo app (sem barra de endereço).
O servidor fecha sozinho depois de 20 minutos sem nenhuma janela aberta.

Outros comandos:

| Comando | O que faz |
|---|---|
| `poe2-flipping --servidor` | só sobe o servidor, sem abrir janela |
| `poe2-flipping --parar` | fecha o servidor |

Dá para abrir já filtrado: `http://127.0.0.1:8790/?gold=189000&busca=rune&conf=0`
(`conf`: 0 = todas, 1 = média ou alta, 2 = só alta).

## Como atualizar os dados

Clique em **Atualizar** no canto de cima. A tela continua funcionando enquanto ele busca (pode levar até 3 minutos).

- Se a coleta guardada tiver **menos de 1 hora**, ele reaproveita (o poe.ninja só muda mais ou menos 1 vez por hora)
  e avisa na tela. Assim o app não fica batendo no site à toa.
- Ao abrir, o app mostra a última coleta guardada, sem ir à internet. A data e a hora dos dados ficam sempre no topo.

**Atenção:** os números são médias de negócios já fechados (poe.ninja), não o preço ao vivo. Confira no jogo
(segure Alt em cima do Market Ratio para ver o livro de ordens) antes de operar.

## Como usar

1. Digite o seu gold no campo **Seu gold** (ex.: `189000`, `189 mil` ou `189k`). Rotas que custam mais gold somem
   (ou aparecem em tamanho menor, se marcar a caixinha).
2. Comece por rotas de **confiança alta**.
3. Clique em **Como fazer** no card: abre o passo a passo com quantidades, preço-teto de compra, preço-piso de venda
   e o que fazer se não vender. Os termos do jogo são explicados na primeira vez que aparecem; tem também o botão
   **Glossário**.
4. Depois de operar, anote o que pagou, o que vendeu e a taxa de gold real na nota **PoE2 - Flipping** do Obsidian.

## De onde vêm os números

Tudo é calculado pelo comando `poe2-flip` (`~/.local/bin/poe2-flip`), que o app roda com
`--propostas 200 --json`. Ajustes (gold por hora de farm, quanto vale 1 hora de farm em Divine, taxas de gold)
ficam em `~/.config/quasar/poe2-flip.yaml`.

- As taxas de gold por moeda (800 Divine, 160 Chaos, 120 Exalted) vêm do hand-off e **ainda não foram conferidas no jogo**.
- A taxa de pedir o próprio item não entra na conta; o card mostra o teto: se o jogo cobrar mais que aquilo por unidade,
  a rota não compensa.

## Arquivos

| Arquivo | Para quê |
|---|---|
| `servidor.py` | servidor local (Python do sistema, sem dependências além de PyYAML, que já vem no sistema) |
| `web/` | a página (HTML, CSS, JS, fontes Inter e Geist Mono, ícones Lucide embutidos) |
| `bin/poe2-flipping` | sobe o servidor e abre a janela |
| `instalar.sh` | instala o comando, o ícone e o atalho do menu (pode rodar de novo quantas vezes quiser, sem sudo) |
| `icone.svg` | ícone do menu |

Log do servidor: `~/.local/state/poe2-flipping/servidor.log`.
Porta diferente: `POE2_FLIPPING_PORTA=8795 poe2-flipping`.

## Instalar de novo

```bash
cd ~/apps/poe2-flipping && ./instalar.sh
```
