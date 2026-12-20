// Flipping PoE2 — tela de oportunidades. SÓ LEITURA: mostra o que o poe2-flip calculou e explica como operar.
'use strict';

const $ = s => document.querySelector(s);
const NOME = { divine: 'Divine', chaos: 'Chaos', exalted: 'Exalted' };
const NIVEL = ['baixa', 'média', 'alta'];
const CATEGORIA = {
  Currency: 'Moeda', Runes: 'Runa', UncutGems: 'Gema bruta', Essences: 'Essência', Ritual: 'Omen',
  Breach: 'Breach', Delirium: 'Delirium', Abyss: 'Abyss', Fragments: 'Fragmento', Idols: 'Ídolo',
  SoulCores: 'Soul Core', LineageSupportGems: 'Gema de linhagem', Expedition: 'Expedition',
  Forgemarks: 'Forgemark', Verisium: 'Verisium',
};

let estado = null;            // último /api/estado
let rotasVisiveis = [];       // rotas na tela (já filtradas/ajustadas)
let timerEstado = null;

// ---------------------------------------------------------------------------------------------- números
const nf = (casas, min = 0) => new Intl.NumberFormat('pt-BR', { maximumFractionDigits: casas, minimumFractionDigits: min });
function num(x) {
  if (x == null || !isFinite(x)) return '?';
  const a = Math.abs(x);
  if (a >= 100) return nf(0).format(x);
  if (a >= 10) return nf(1).format(x);
  if (a >= 1) return nf(2).format(x);
  if (a === 0) return '0';
  return new Intl.NumberFormat('pt-BR', { maximumSignificantDigits: 3 }).format(x);
}
function inteiro(x) { return nf(0).format(Math.round(x)); }
function pct(x) { return nf(Math.abs(x) < 0.1 ? 1 : 0).format(x * 100) + '%'; }
function gold(g) {
  if (g >= 1e6) return nf(g >= 1e7 ? 0 : 1).format(g / 1e6) + ' mi';
  if (g >= 1000) return nf(0).format(g / 1000) + ' mil';
  return nf(0).format(g);
}
function horas(h) {
  if (h < 1) return Math.max(1, Math.round(h * 60)) + ' min';
  return nf(1).format(h) + ' h';
}
function lerGold(txt) {
  let t = String(txt || '').toLowerCase().replace(/\s+/g, '').replace(/gold|de/g, '');
  if (!t) return null;
  let mult = 1;
  if (/(mi|m|milh(ão|ões|oes|ao))$/.test(t)) { mult = 1e6; t = t.replace(/(mi|m|milh(ão|ões|oes|ao))$/, ''); }
  else if (/(mil|k)$/.test(t)) { mult = 1e3; t = t.replace(/(mil|k)$/, ''); }
  // "189.000" e "189000" são inteiros; "1,5" é decimal
  t = mult === 1 ? t.replace(/[.,]/g, '') : t.replace(/\./g, '').replace(',', '.');
  const v = parseFloat(t) * mult;
  return isFinite(v) && v > 0 ? v : null;
}
const semAcento = s => s.normalize('NFD').replace(/[̀-ͯ]/g, '').toLowerCase();
const esc = s => String(s).replace(/[&<>"']/g, c => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c]));

// ---------------------------------------------------------------------------------------------- ícones dos itens
// As imagens são da GGG: não ficam no repositório. O programa (icones.go) baixa uma vez a URL que o poe.ninja
// informa para cada item, guarda no cache local e serve em /api/icone/<categoria>/<id>. Enquanto não há imagem
// (ou sem internet), fica a plaquinha com a inicial do nome.
let iconesVersao = 0;
function inicial(nome) {
  const n = String(nome || '?').replace(/^(orb of|the)\s+/i, '').trim();
  return (n.match(/[\p{L}\p{N}]/u) || ['?'])[0].toUpperCase();
}
function iconeItem(cat, id, nome, tam = '') {
  const src = `/api/icone/${encodeURIComponent(cat)}/${encodeURIComponent(id)}?v=${iconesVersao}`;
  return `<span class="ic-item${tam ? ' ic-item--' + tam : ''}" aria-hidden="true"><span class="ic-item__ini">${esc(inicial(nome))}</span>` +
    `<img alt="" decoding="async" src="${src}"></span>`;
}
const iconeMoeda = (m, tam) => iconeItem('Currency', m, NOME[m], tam);
// nome da moeda com o ícone na frente (sem quebrar a linha entre os dois)
const moeda = (m, tam) => `<span class="com-ic">${iconeMoeda(m, tam)}${NOME[m]}</span>`;
const itemIc = (r, tam) => `<span class="com-ic">${iconeItem(r.cat, r.id, r.item, tam)}${esc(r.item)}</span>`;
// a imagem carregou: esconde a inicial; falhou (404 = ainda não baixado, ou sem internet): mostra a inicial
document.addEventListener('load', e => {
  if (e.target.tagName === 'IMG' && e.target.parentElement?.classList.contains('ic-item')) e.target.parentElement.classList.add('ic-ok');
}, true);
document.addEventListener('error', e => {
  if (e.target.tagName === 'IMG' && e.target.parentElement?.classList.contains('ic-item')) e.target.parentElement.classList.remove('ic-ok');
}, true);
// chegaram ícones novos no cache: tenta de novo só as plaquinhas que ainda estão com a inicial
function recarregarIcones(v) {
  if (v === iconesVersao) return;
  iconesVersao = v;
  document.querySelectorAll('.ic-item:not(.ic-ok) img').forEach(img => { img.src = img.src.replace(/\?v=\d+$/, '?v=' + v); });
}

function quando(ts) {
  const d = new Date(ts * 1000);
  const hoje = new Date();
  const dia = d.toDateString() === hoje.toDateString() ? 'hoje' :
    d.toLocaleDateString('pt-BR', { day: '2-digit', month: '2-digit', year: 'numeric' });
  return `${dia} às ${d.toLocaleTimeString('pt-BR', { hour: '2-digit', minute: '2-digit' })}`;
}
function idade(seg) {
  const m = Math.round(seg / 60);
  if (m < 1) return 'agora há pouco';
  if (m < 60) return `há ${m} min`;
  const h = Math.floor(m / 60);
  if (h < 48) return `há ${h} h${m % 60 && h < 6 ? ' ' + (m % 60) + ' min' : ''}`;
  return `há ${Math.round(h / 24)} dias`;
}
// "53,4 Exalted cada" e, para preço menor que 1, quantos itens saem por 1 moeda (é assim que o jogo mostra)
const moeda_ = m => moeda(m);
function precoTexto(p, moeda, item) {
  const base = `<span class="n">${num(p)} ${moeda_(moeda)}</span> cada`;
  if (p < 1) return `${base} (ou seja, uns <span class="n">${num(1 / p)} ${esc(item)}</span> por 1 ${moeda_(moeda)})`;
  return base;
}
function precoCurto(p, moeda) {
  return p < 1 ? `${num(p)} ${NOME[moeda]} cada · ${num(1 / p)} por 1 ${NOME[moeda]}` : `${num(p)} ${NOME[moeda]} cada`;
}

// ---------------------------------------------------------------------------------------------- glossário
const GLOSS = {
  divine: ['Divine', 'Divine Orb: a moeda mais valiosa do dia a dia. Aqui ela é a régua: todo lucro está em Divine.'],
  exalted: ['Exalted', 'Exalted Orb: moeda bem mais barata que o Divine ({ex} Exalted valem 1 Divine hoje). Muito usada para comprar coisas baratas.'],
  chaos: ['Chaos', 'Chaos Orb: moeda do meio ({c} Chaos valem 1 Divine hoje).'],
  exchange: ['Currency Exchange', 'Currency Exchange: o balcão de trocas do jogo, aberto pela NPC Ange no seu hideout. Você deixa uma ordem ("quero X, pago Y") e o jogo cruza com as ordens de outros jogadores, mesmo com você offline, sem conversar com ninguém.'],
  par: ['par', 'Par: cada item tem um mercado separado para cada moeda. O "par Exalted" de um item é onde ele é trocado por Exalted; o "par Divine", onde é trocado por Divine. O mesmo item pode estar mais barato num par do que no outro, e o flipping vive dessa diferença.'],
  ratio: ['Market Ratio', 'Market Ratio: a proporção pela qual a troca está saindo agora na Currency Exchange (por exemplo, 1 item por 53 Exalted). Segurando Alt em cima dele, o jogo mostra o livro de ordens.'],
  livro: ['livro de ordens', 'Livro de ordens: a lista das ofertas que outros jogadores deixaram esperando, cada uma com a sua proporção e a quantidade disponível. A do topo é a melhor oferta do momento.'],
  ordem: ['ordem', 'Ordem: o seu pedido de troca ("quero tanto de X e pago tanto de Y"). Quando alguém aceita a proporção, ela é preenchida, às vezes aos poucos.'],
  gold: ['gold', 'Gold: o ouro do jogo (o que cai dos monstros). A Currency Exchange cobra gold ao criar cada ordem, por unidade do que você PEDE (o lado "I Want"): 800 por Divine, 160 por Chaos, 120 por Exalted, e cada item tem a sua. Esse gold não volta se você cancelar.'],
  margem: ['margem', 'Margem: quanto a venda rende a mais que a compra, em porcentagem, antes de descontar o gold.'],
  liquido: ['lucro líquido', 'Lucro líquido: o lucro em Divine depois de descontar o gold gasto, convertido em tempo de farm ({gph} de gold por hora, e cada hora de farm vale {dph} Divine; ajustável no poe2-flip.yaml).'],
  volume: ['volume', 'Volume: quantos Divine por dia são negociados naquele par. Volume alto = mais fácil comprar e vender sem mexer no preço.'],
  confianca: ['confiança', 'Confiança: alta quando o par tem muito volume (300 Divine por dia ou mais) e a diferença se repetiu na maioria dos últimos 7 dias; baixa quando é pouco negociado ou a diferença apareceu só às vezes.'],
  ninja: ['poe.ninja', 'poe.ninja: site que junta os negócios fechados na Currency Exchange. Os preços daqui são médias do dia, não o preço deste minuto.'],
  handoff: ['hand-off', 'Hand-off: o documento-guia (19/12/2026) com a lógica de flipping que o poe2-flip segue. As taxas de gold por ordem vieram dele e ainda não foram conferidas no jogo: se você vir outro valor, anote.'],
};
function textoGloss(k) {
  const b = (estado && estado.base) || {};
  const f = ((estado && estado.config) || {}).farm || {};
  return GLOSS[k][1].replace('{ex}', num(b.exalted_por_divine || 300)).replace('{c}', num(b.chaos_por_divine || 22.5))
    .replace('{gph}', gold(f.gold_por_hora || 200000)).replace('{dph}', num(f.divine_por_hora ?? 1));
}

// Termos explicados na primeira vez em que aparecem no passo a passo.
function novoExplicador() {
  const vistos = new Set();
  let pendentes = [];
  return {
    t(k, rotulo) {
      const nome = rotulo || GLOSS[k][0];
      if (!vistos.has(k)) { vistos.add(k); pendentes.push(k); }
      const ic = NOME[k] ? iconeMoeda(k) : '';
      return `<span class="termo${ic ? ' com-ic' : ''}" title="${esc(textoGloss(k))}">${ic}${esc(nome)}</span>`;
    },
    blocos() {
      const h = pendentes.map(k => {
        const [nome] = GLOSS[k];
        const txt = textoGloss(k).replace(/^[^:]+:\s*/, '');
        return `<span class="explica"><b>${esc(nome)}:</b> ${esc(txt)}</span>`;
      }).join('');
      pendentes = [];
      return h;
    },
  };
}

function montarGlossario() {
  const ordem = ['divine', 'exalted', 'chaos', 'exchange', 'par', 'ordem', 'livro', 'ratio', 'gold', 'margem', 'liquido',
    'volume', 'confianca', 'ninja', 'handoff'];
  $('#glossario-corpo').innerHTML = '<dl class="glossario">' + ordem.map(k =>
    `<dt>${NOME[k] ? `<span class="com-ic">${iconeMoeda(k)}${esc(GLOSS[k][0])}</span>` : esc(GLOSS[k][0])}</dt><dd>${esc(textoGloss(k).replace(/^[^:]+:\s*/, ''))}</dd>`).join('') +
    `<dt>Flipping</dt><dd>Comprar um item onde ele está barato e revender onde está caro. Aqui, sempre dentro da Currency Exchange, comprando num par e vendendo em outro.</dd>
     <dt>Furo de cotação</dt><dd>Quando as três moedas não batem entre si (ex.: trocar Divine por Chaos e Chaos por Exalted dá mais Exalted do que trocar direto). O app sempre faz a conta pela cotação mais desfavorável para não te enganar.</dd></dl>`;
}

// ---------------------------------------------------------------------------------------------- confiança
function confTexto(r) {
  const vol = Math.min(r.vol_compra, r.vol_venda);
  const dias = r.dias_conferidos >= 3 ? (r.sinal === 'todos os dias' ? `a diferença apareceu nos ${r.dias_conferidos} dias conferidos` :
    r.sinal === 'só hoje' ? 'a diferença só apareceu hoje (pode ser atraso de preço)' :
      `a diferença apareceu em ${r.dias_positivos} de ${r.dias_conferidos} dias`) : 'pouca história para conferir';
  const movimento = vol >= 300 ? 'muito negociado' : vol >= 100 ? 'negociado razoavelmente' : 'pouco negociado';
  return `${movimento} (${inteiro(vol)} Divine por dia no par mais fraco); ${dias}`;
}
const CONF_CURTO = ['Arriscado para quem está começando.', 'Dá para tentar com cuidado.', 'A mais segura que existe aqui.'];

// ---------------------------------------------------------------------------------------------- filtros
function filtros() {
  return {
    busca: semAcento($('#f-busca').value.trim()),
    gold: lerGold($('#f-gold').value),
    conf: parseInt($('#f-conf').value, 10),
    moeda: $('#f-moeda').value,
    encolher: $('#f-encolher').checked,
  };
}
function salvarFiltros() {
  localStorage.setItem('flip.gold', $('#f-gold').value);
  localStorage.setItem('flip.conf', $('#f-conf').value);
  localStorage.setItem('flip.moeda', $('#f-moeda').value);
  localStorage.setItem('flip.encolher', $('#f-encolher').checked ? '1' : '');
}
function carregarFiltros() {
  $('#f-gold').value = localStorage.getItem('flip.gold') ?? '189000';
  $('#f-conf').value = localStorage.getItem('flip.conf') ?? '1';
  $('#f-moeda').value = localStorage.getItem('flip.moeda') ?? '';
  $('#f-encolher').checked = !!localStorage.getItem('flip.encolher');
  // ?gold=189000&busca=rune&conf=0 na URL tem prioridade (útil para o Quasar abrir já filtrado)
  const q = new URLSearchParams(location.search);
  if (q.has('gold')) $('#f-gold').value = q.get('gold');
  if (q.has('busca')) $('#f-busca').value = q.get('busca');
  if (q.has('conf')) $('#f-conf').value = q.get('conf');
  if (q.has('moeda') && NOME[q.get('moeda')]) $('#f-moeda').value = q.get('moeda');
}

// O poe2-flip não conta a taxa de gold de pedir o próprio item (cada item tem a sua e nenhuma fonte confiável lista).
// Em vez de chutar, o app mostra o teto: a maior taxa por unidade que ainda deixa lucro. O Nate confere no jogo.
const TAXA_ITEM = {};
function completar(r) {
  const farm = (estado.config || {}).farm || { gold_por_hora: 200000, divine_por_hora: 1 };
  const porGold = farm.divine_por_hora / farm.gold_por_hora;           // Divine por 1 de gold
  r.taxa_item = TAXA_ITEM[r.item] ?? null;
  r.gold_item = r.taxa_item != null ? r.taxa_item * r.pedido_itens : 0;
  r.liquido_ajustado = r.liquido_div - r.gold_item * porGold;
  r.gold_total = r.gold_ciclo + r.gold_item;
  r.horas_total = r.gold_total / farm.gold_por_hora;
  // maior taxa por unidade do item que ainda deixa lucro (não muda com o tamanho do pedido)
  r.taxa_max_item = porGold > 0 ? r.liquido_div / r.pedido_itens / porGold : null;
  return r;
}

const CAMPOS_ESCALA = ['pedido_div', 'pedido_itens', 'pedido_moeda', 'lucro_div', 'gold_ciclo', 'horas_farm', 'custo_gold_div', 'liquido_div'];
function encolher(r, fator) {
  const n = { ...r, fator, original: r };
  for (const c of CAMPOS_ESCALA) n[c] = r[c] * fator;
  return n;
}

function aplicar() {
  const f = filtros();
  const rotas = (estado && estado.dados && estado.dados.rotas) || [];
  let semGold = 0, semConf = 0, semBusca = 0, semMoeda = 0, pequenas = 0, comeTaxa = 0;
  const out = [];
  rotas.forEach((r0, i) => {
    let r = completar({ ...r0, pos_original: i + 1 });
    if (r.liquido_ajustado <= 0) { comeTaxa++; return; }      // a taxa do próprio item come o lucro
    if (f.busca && !semAcento(r.item).includes(f.busca)) { semBusca++; return; }
    if (f.moeda && r.comprar_em !== f.moeda && r.vender_em !== f.moeda) { semMoeda++; return; }
    if (r.confianca < f.conf) { semConf++; return; }
    if (f.gold && r.gold_total > f.gold) {
      if (!f.encolher) { semGold++; return; }
      r = completar(encolher(r, f.gold / r.gold_total));
      if (r.pedido_itens < 1) { semGold++; return; }
      pequenas++;
    }
    out.push(r);
  });
  out.sort((a, b) => b.liquido_ajustado - a.liquido_ajustado);
  rotasVisiveis = out;

  const partes = [`<b>${out.length}</b> de ${rotas.length} rotas com lucro`];
  if (semGold) partes.push(`${semGold} escondidas por custarem mais gold do que você tem`);
  if (pequenas) partes.push(`${pequenas} em tamanho menor para caber no seu gold`);
  if (semConf) partes.push(`${semConf} abaixo da confiança escolhida`);
  if (semBusca && f.busca) partes.push(`${semBusca} não batem com a busca`);
  if (semMoeda) partes.push(`${semMoeda} sem ${NOME[f.moeda]} na rota`);
  if (comeTaxa) partes.push(`${comeTaxa} descartadas porque a taxa de gold do próprio item come o lucro`);
  $('#resumo').innerHTML = rotas.length ? partes.join(' · ') + '. Ordenadas pelo lucro líquido.' : '';
  $('#busca-contagem').textContent = rotas.length ? `${out.length} ${out.length === 1 ? 'rota' : 'rotas'}` : '';
  sincronizarSegmentado();
  // busca que cai num item só: o ícone dele aparece na frente do campo
  const achados = f.busca ? [...new Map(out.map(r => [r.cat + '/' + r.id, r])).values()] : [];
  const lupa = $('#busca-icone');
  const chave = achados.length === 1 ? achados[0].cat + '/' + achados[0].id : '';
  if (lupa.dataset.chave !== chave) {
    lupa.dataset.chave = chave;
    lupa.innerHTML = chave ? iconeItem(achados[0].cat, achados[0].id, achados[0].item) : icone('search');
  }
  $('#gold-dica').textContent = f.gold ? `= ${gold(f.gold)} de gold` : ($('#f-gold').value ? 'não entendi o valor' : 'vazio = não filtra por gold');
  desenharLista();
  if (rotas.length && !out.length) {
    $('#vazio').hidden = false;
    $('#vazio').textContent = semGold && !f.encolher ?
      'Nenhuma rota cabe no seu gold com esses filtros. Marque "mostrar também as rotas caras em tamanho menor" ou baixe a confiança mínima.' :
      'Nenhuma rota com esses filtros. Tente limpar a busca ou baixar a confiança mínima.';
  } else $('#vazio').hidden = true;
}

// ---------------------------------------------------------------------------------------------- cartões
// Cartão: Spotlight Card (borda verde que segue o mouse) com um Stat Card do lucro em destaque,
// a rota e o custo em segundo plano, a barra de dias com lucro e o "Como fazer" como botão principal.
function desenharLista() {
  const lista = $('#lista');
  lista.innerHTML = rotasVisiveis.map((r, i) => {
    const B = NOME[r.comprar_em], S = NOME[r.vender_em];
    const pior = Math.abs(r.margem_conservadora - r.margem_bruta) > 0.002 ? ` <span class="fraco">(pior: ${pct(r.margem_conservadora)})</span>` : '';
    const dias = r.dias_conferidos ? r.dias_positivos / r.dias_conferidos : 0;
    const tomBarra = r.confianca === 2 ? '' : r.confianca === 1 ? ' progresso--ambar' : ' progresso--vermelho';
    return `<article class="cartao conf-borda-${r.confianca}${i < 3 ? ' top' : ''}">
     <div class="cartao-dentro">
      <div class="cartao-topo">
        <div class="esq"><span class="pos">#${i + 1}</span><span class="etiqueta">${esc(CATEGORIA[r.cat] || r.cat)}</span></div>
        <span class="conf conf-${r.confianca}" title="${esc(confTexto(r))}">Confiança ${NIVEL[r.confianca]}</span>
      </div>
      <h3 class="com-ic">${iconeItem(r.cat, r.id, r.item, 'g')}<span>${esc(r.item)}</span></h3>
      <div class="stat" role="group" aria-label="Lucro líquido: ${num(r.liquido_ajustado)} Divine">
        <div class="stat-valor"><span class="numero">${num(r.liquido_ajustado)}</span><span class="unidade">div</span></div>
        <p class="stat-rotulo">Lucro líquido · ${num(r.lucro_div)} div de lucro − ${horas(r.horas_total)} de farm em gold</p>
        <div class="stat-variacao"><span class="bolha">${icone('trending-up')}</span><span><span class="mais">+${pct(r.margem_bruta)}</span> de margem${pior}</span></div>
      </div>
      <div class="rota">
        <div class="lado"><span class="olho">Compra no par</span><b>${moeda(r.comprar_em)}</b><div class="preco">${precoCurto(r.preco_compra, r.comprar_em)}</div></div>
        <span class="seta">${icone('arrow-right')}</span>
        <div class="lado venda"><span class="olho">Vende no par</span><b>${moeda(r.vender_em)}</b><div class="preco">${precoCurto(r.preco_venda, r.vender_em)}</div></div>
      </div>
      <div class="metricas">
        <div class="metrica"><span class="olho">Investe</span><span class="valor" title="${num(r.pedido_moeda)} ${B}">${num(r.pedido_moeda)} ${iconeMoeda(r.comprar_em)}</span></div>
        <div class="metrica"><span class="olho">Custa de gold</span><span class="valor">${gold(r.gold_total)}</span></div>
        <div class="metrica"><span class="olho">Vale de farm</span><span class="valor">${horas(r.horas_total)}</span></div>
        <div class="metrica"><span class="olho">Quantidade</span><span class="valor">${inteiro(Math.max(1, Math.floor(r.pedido_itens)))} un.</span></div>
        <div class="metrica"><span class="olho">Margem</span><span class="valor">${pct(r.margem_bruta)}</span></div>
        <div class="metrica"><span class="olho">Volume/dia</span><span class="valor" title="Divine por dia no par de compra / de venda (${B} / ${S})">${inteiro(r.vol_compra)} / ${inteiro(r.vol_venda)}</span></div>
      </div>
      <div>
        <div class="progresso-cab"><span>Dias com lucro</span><span class="mono">${r.dias_positivos}/${r.dias_conferidos}</span></div>
        <div class="progresso${tomBarra}" role="progressbar" aria-label="Dias com lucro" aria-valuemin="0" aria-valuemax="100" aria-valuenow="${Math.round(dias * 100)}"><div class="progresso__barra" data-largura="${Math.round(dias * 100)}"></div></div>
      </div>
      <div class="extras">
        ${r.fator ? `<p class="linha-ic encolhida">${icone('scale')}<span>Versão menor: ${pct(r.fator)} do tamanho cheio (${gold(r.original.gold_total)} de gold), para caber no seu gold.</span></p>` : ''}
        <p class="linha-ic">${icone('coins')}<span>${r.taxa_item != null ?
          `Já inclui a taxa de pedir o item (${inteiro(r.taxa_item)} gold por unidade, tabela do wiki).` :
          `Falta a taxa de pedir o item: se o jogo cobrar mais de <b>${inteiro(r.taxa_max_item)} gold por unidade</b>, não compensa.`}</span></p>
        <p class="linha-ic">${icone(r.confianca === 2 ? 'shield-check' : r.confianca === 1 ? 'shield' : 'shield-alert')}<span>${esc(CONF_CURTO[r.confianca])} ${esc(confTexto(r).replace(/^./, c => c.toUpperCase()))}.</span></p>
      </div>
      <div class="cartao-pe">
        <button type="button" class="destaque" data-como="${i}">${icone('list-ordered')}Como fazer</button>
      </div>
     </div>
    </article>`;
  }).join('');
  // a CSP não deixa usar style="" no HTML; a largura das barras entra pelo JS
  requestAnimationFrame(() => lista.querySelectorAll('[data-largura]').forEach(b => { b.style.width = b.dataset.largura + '%'; }));
}

// Spotlight: a borda e o brilho do cartão seguem o mouse
function ligarSpotlight() {
  const lista = $('#lista');
  lista.addEventListener('pointermove', e => {
    const c = e.target.closest('.cartao');
    if (!c) return;
    const r = c.getBoundingClientRect();
    c.style.setProperty('--mx', (e.clientX - r.left) + 'px');
    c.style.setProperty('--my', (e.clientY - r.top) + 'px');
  });
  lista.addEventListener('pointerout', e => {
    const c = e.target.closest('.cartao');
    if (c && !c.contains(e.relatedTarget)) c.style.setProperty('--my', '-400px');
  });
}

// Segmented Control da confiança: escreve no <select id="f-conf"> (que continua sendo a fonte do valor)
function sincronizarSegmentado() {
  for (const [seg, sel] of [['#seg-conf', '#f-conf'], ['#seg-moeda', '#f-moeda']]) {
    const v = $(sel).value;
    document.querySelectorAll(seg + ' [data-valor]').forEach(b => b.setAttribute('aria-checked', String(b.dataset.valor === v)));
  }
}
// botões do filtro de moeda: ícone + nome (o ícone vem do cache local, como nos cartões)
function desenharFiltroMoeda() {
  document.querySelectorAll('#seg-moeda [data-valor]').forEach(b => {
    const m = b.dataset.valor;
    if (m) b.innerHTML = `${iconeMoeda(m)}<span>${NOME[m]}</span>`;
  });
}

// ---------------------------------------------------------------------------------------------- passo a passo
function taxasDivine() {
  const b = (estado && estado.base) || {};
  return { divine: 1, chaos: b.chaos_por_divine || 22.5, exalted: b.exalted_por_divine || 300 };
}

function abrirPassos(r) {
  const cfg = estado.config || {};
  const tg = cfg.taxa_gold || { divine: 800, chaos: 160, exalted: 120 };
  const farm = cfg.farm || { gold_por_hora: 200000, divine_por_hora: 1 };
  const T = taxasDivine();
  const Bt = NOME[r.comprar_em], St = NOME[r.vender_em], Xt = esc(r.item);
  const B = moeda(r.comprar_em), S = moeda(r.vender_em), X = itemIc(r);   // nome com o ícone na frente
  const ex = novoExplicador();
  const f = filtros();
  const N = Math.max(1, Math.floor(r.pedido_itens));
  const teste = Math.max(1, Math.round(N / 5));
  const mc = r.margem_conservadora;
  const porGold = farm.divine_por_hora / farm.gold_por_hora;
  // custo do gold por Divine investido (com a taxa do item, quando conhecida)
  const g = Math.max(0, r.margem_conservadora - r.margem_liquida) + (r.gold_item * porGold) / r.pedido_div;
  const pbMax = r.preco_compra * (1 + mc) / (1 + g);                     // acima disso, a conta não fecha
  const psMin = r.preco_venda * (1 + g) / (1 + mc);
  const goldConv = r.comprar_em === 'divine' ? 0 : tg[r.comprar_em] * r.pedido_moeda;
  const goldVenda = tg[r.vender_em] * r.pedido_itens * r.preco_venda;
  const liqSemConv = r.liquido_div + goldConv / farm.gold_por_hora * farm.divine_por_hora;
  const idadeSeg = estado.dados && estado.base && estado.base.ts ? estado.agora - estado.base.ts : null;
  const passos = [];
  const passo = (titulo, corpo) => passos.push(`<li><h3>${titulo}</h3>${corpo}${ex.blocos()}</li>`);

  // 1. a ideia
  passo('Entenda a jogada', `<p>Você vai comprar <span class="n">${inteiro(N)} ${X}</span> pagando em ${ex.t(r.comprar_em)} e revender
    cada um por ${ex.t(r.vender_em)}, tudo na ${ex.t('exchange')}. O mesmo item está mais barato no ${ex.t('par')} ${B} do que no par ${S};
    a diferença (a ${ex.t('margem')}, de <span class="n">${pct(r.margem_bruta)}</span>) é o seu lucro.</p>
    <p>Se tudo sair como nas médias, sobram <span class="n">${num(r.lucro_div)} ${moeda('divine')}</span>; tirando o ${ex.t('gold')} gasto nas ordens
    (<span class="n">${gold(r.gold_total)}</span>, que valem ${horas(r.horas_total)} de farm), o ${ex.t('liquido')} é <span class="n">${num(r.liquido_ajustado)} ${moeda('divine')}</span>.</p>`
    + (r.comprar_em !== 'chaos' && r.vender_em !== 'chaos' ? `<p class="fraco pequeno">Para ter ideia de valor: ${ex.t('chaos')} é a moeda do meio, que não entra nesta rota.</p>` : ''));

  // 2. conferir antes
  const velho = idadeSeg != null && idadeSeg > 3 * 3600;
  passo('Antes de começar, confira três coisas', `<ul>
    <li><b>Quando os dados foram coletados:</b> ${estado.base && estado.base.ts ? `${quando(estado.base.ts)} (${idade(idadeSeg)})` : 'desconhecido'}.
      São médias de negócios já fechados no ${ex.t('ninja')}, não o preço de agora.</li>
    <li><b>O preço atual no jogo:</b> no passo 5 você vai olhar o ${ex.t('ratio')} e o ${ex.t('livro')}. Se o preço lá estiver bem pior que o daqui, a oportunidade já sumiu.</li>
    <li><b>Se você tem gold:</b> a rota inteira pede uns <span class="n">${gold(r.gold_total)}</span> de gold${r.taxa_item == null ? ' (mais a taxa de pedir o item, que o jogo mostra na hora)' : ''}${f.gold ? `; você disse que tem <span class="n">${gold(f.gold)}</span>` : ''}.</li>
  </ul>` + (velho ? `<div class="alerta">${icone('triangle-alert')}<span>Estes dados têm mais de 3 horas. Clique em <b>Atualizar</b> antes de operar.</span></div>` : '')
    + (r.confianca === 0 ? `<div class="alerta">${icone('shield-alert')}<span>Confiança baixa: ${esc(confTexto(r))}. Se é a sua primeira vez, prefira uma rota de confiança alta.</span></div>` : '')
    + (r.fator ? `<div class="ok">${icone('scale')}<span>Esta é a versão menor (${pct(r.fator)} do tamanho cheio) para caber no seu gold. As quantidades abaixo já estão ajustadas.</span></div>` : ''));

  // 3. abrir a Exchange
  passo('Abra a Currency Exchange', `<p>No seu hideout, fale com a <b>Ange</b> e escolha <b>Currency Exchange</b>.
    Ela aparece em Kingsmarch, no Ato 4: a quest dela, "Hostile Takeover", termina com ela indo morar no seu hideout.
    Se ela ainda não está lá, essa quest é o primeiro passo.</p>
    <p>A janela tem dois lados: à esquerda <b>"I Want"</b> (o que você quer receber) e à direita <b>"I Have"</b> (o que você vai dar).
    Clique em cada lado para escolher o item; dá para usar a busca. Cada troca vira uma ${ex.t('ordem')}.</p>`);

  // 4. separar a moeda
  if (r.comprar_em === 'divine') {
    passo(`Separe os ${moeda('divine')}`, `<p>Você vai precisar de uns <span class="n">${num(r.pedido_moeda)} ${moeda('divine')}</span> no inventário ou no baú para pagar a compra.</p>`);
  } else {
    passo(`Separe os ${B} da compra`, `<p>Você vai pagar em ${B}: precisa de uns <span class="n">${inteiro(r.pedido_moeda)} ${B}</span>
      (≈ <span class="n">${num(r.pedido_div)} ${moeda('divine')}</span>).</p>
      <ul>
        <li><b>Já tem esses ${B} guardados?</b> Pule este passo. Assim você nem gasta o gold da troca (<span class="n">${gold(goldConv)}</span>)
          e o lucro líquido sobe para uns <span class="n">${num(liqSemConv)} ${moeda('divine')}</span>.</li>
        <li><b>Só tem Divine?</b> Troque na própria Currency Exchange: em <b>"I want"</b> escolha ${B}, em <b>"I have"</b> escolha ${moeda('divine')}.
          A cotação de referência é <span class="n">1 ${moeda('divine')} ≈ ${num(T[r.comprar_em])} ${B}</span>, ou seja,
          <b>I Want</b> <span class="n">${inteiro(r.pedido_moeda)} ${B}</span> e <b>I Have</b> <span class="n">${inteiro(Math.ceil(r.pedido_moeda / T[r.comprar_em]))} ${moeda('divine')}</span>.
          Essa ordem custa uns <span class="n">${gold(goldConv)}</span> de gold (${inteiro(tg[r.comprar_em])} por ${B} pedido, valor do ${ex.t('handoff')}, ainda não conferido no jogo).</li>
      </ul>`);
  }

  // 4. abrir a Exchange e conferir o preço
  passo('Confira o preço de compra no jogo', `<p>Em <b>"I Want"</b> escolha <b>${X}</b>; em <b>"I Have"</b>, <b>${B}</b>.
    Entre os dois lados aparece o ${ex.t('ratio')}. Segure <b>Alt</b> em cima dele para ver o ${ex.t('livro')}: as ofertas com que você vai concorrer e o estoque de cada uma
    (estoque 1 costuma ser um jogador só, não conte com ele). Compare com a referência daqui:</p>
    <ul>
      <li>Referência (média do poe.ninja): ${precoTexto(r.preco_compra, r.comprar_em, r.item)}.</li>
      <li><b>Teto:</b> não pague mais que <span class="n">${num(pbMax)} ${B}</span> por unidade${pbMax < 1 ? ` (menos de ${num(1 / pbMax)} itens por 1 ${B})` : ''}. Acima disso, o gold come o lucro.</li>
    </ul>
    <div class="alerta">${icone('triangle-alert')}<span>Se o preço no jogo estiver acima do teto, ou se o livro mal tiver itens à venda, <b>pare aqui</b>: a oportunidade sumiu desde a coleta. Não gastou nada ainda.</span></div>`);

  // 5. comprar
  const pagarTeste = Math.ceil(teste * r.preco_compra);
  passo('Compre aos poucos', `<p>Você não digita o preço: digita as <b>duas quantidades</b> (quanto quer e quanto dá) e o jogo calcula a proporção.
    Use a proporção do topo do livro (ou um tiquinho mais generosa, se quiser que encha rápido), sem passar do teto. Depois confirme a ordem.</p>
    <ul>
      <li><b>Primeiro um teste:</b> compre só <span class="n">${inteiro(teste)} unidades</span>. Pelo preço de referência fica
        <b>I Want</b> <span class="n">${inteiro(teste)} ${X}</span> e <b>I Have</b> <span class="n">${inteiro(pagarTeste)} ${B}</span>.
        Deu certo e o preço continua bom? Faça o resto.</li>
      <li>Se o jogo avisar que a proporção está ruim, você provavelmente está oferecendo mais do que o mercado pede: confira os números.</li>
      <li><b>No total:</b> até <span class="n">${inteiro(N)} unidades</span> (uns <span class="n">${num(r.pedido_moeda)} ${B}</span>). Mais que isso começa a empurrar o preço contra você
        (é ${pct(cfg.fracao_volume || 0.05)} do ${ex.t('volume')} diário do par mais fraco).</li>
      <li>Antes de confirmar, o jogo mostra a taxa em gold da ordem. Ela é cobrada na hora e <b>não volta</b> se você cancelar.</li>
      <li>Se a ordem não encher na hora, ela fica esperando, mesmo com você offline. Volte depois na Ange e recolha o que foi trocado na lista das suas ordens.</li>
    </ul>` + (r.taxa_item != null ?
      `<div class="ok">${icone('coins')}<span>A taxa de pedir ${X} (${inteiro(r.taxa_item)} gold por unidade, tabela do wiki) já está na conta: uns ${gold(r.gold_item)} nesta compra.</span></div>` :
      `<div class="alerta">${icone('coins')}<span><b>A taxa desta ordem é a única que o app não sabe:</b> é a de pedir ${X}, cobrada por unidade. Divida a taxa que o jogo mostrar
        pelo número de unidades: se passar de <b>${inteiro(r.taxa_max_item)} gold por unidade</b>, a rota dá prejuízo. Cancele antes de confirmar.</span></div>`));

  // 6. vender
  const querVenda = Math.max(1, Math.floor(N * r.preco_venda));
  const daVenda = Math.ceil(querVenda / r.preco_venda);
  passo(`Revenda no par ${S}`, `<p>Na Currency Exchange, agora ao contrário: em <b>"I Want"</b> escolha <b>${S}</b>; em <b>"I Have"</b>, <b>${X}</b>.
    Segure Alt no Market Ratio de novo e veja o livro de ordens desse par.</p>
    <ul>
      <li>Referência: ${precoTexto(r.preco_venda, r.vender_em, r.item)}. Vendendo tudo pela referência fica
        <b>I Want</b> <span class="n">${inteiro(querVenda)} ${S}</span> e <b>I Have</b> <span class="n">${inteiro(daVenda)} ${X}</span>.</li>
      <li><b>Piso:</b> não venda por menos que <span class="n">${num(psMin)} ${S}</span> por unidade${psMin < 1 ? ` (mais de ${num(1 / psMin)} itens por 1 ${S})` : ''}. Abaixo disso você empata ou perde.</li>
      <li>Para vender rápido, use a proporção do topo do livro. Para ganhar um pouco mais, peça um pouco acima e tenha paciência.</li>
      <li>Essa ordem custa uns <span class="n">${gold(goldVenda)}</span> de gold (${inteiro(tg[r.vender_em])} por ${S} pedido).</li>
    </ul>
    <div class="ok">${icone('check')}<span>Quando a ordem encher, recolha os ${S}. Se tudo sair na média: <b>${num(r.lucro_div)} ${moeda('divine')}</b> de lucro, ${num(r.liquido_ajustado)} líquidos depois do gold.</span></div>`);

  // 7. se não vender
  passo('E se não vender?', `<ul>
    <li><b>Espere algumas horas.</b> Os preços daqui são médias do dia; o livro de ordens anda devagar em alguns horários.</li>
    <li><b>Ajuste aos poucos</b> para perto do topo do livro, mas não abaixo do piso (<span class="n">${num(psMin)} ${S}</span>). Lembre que cancelar e refazer a ordem cobra gold de novo.</li>
    <li><b>O preço caiu de vez?</b> Segure os itens e confira de novo amanhã, ou venda no par em que estiver melhor (clique em Atualizar e busque "${Xt}").</li>
    <li><b>Não corra atrás do prejuízo:</b> uma rota que deu errado não fica certa comprando mais.</li>
  </ul>`);

  // 8. fechar o ciclo
  passo('Feche o ciclo e anote', `<p>${r.vender_em === 'divine' ? `Você terminou com ${moeda('divine')}, a régua do lucro: compare com o que tinha no começo.` :
    `Você terminou com ${S}. Se quiser voltar para Divine, troque na Currency Exchange (isso custa mais um pouco de gold, que a conta daqui não incluiu).`}</p>
    <p>Anote no Obsidian, na nota <b>PoE2 - Flipping</b>, seção "Anotações do Nate": o preço que você pagou, o que vendeu e a taxa de gold que o jogo mostrou.
    Assim dá para corrigir as contas do poe2-flip com o valor real.</p>`);

  $('#passos-titulo').innerHTML = `<span class="com-ic">${iconeItem(r.cat, r.id, r.item, 'gg')}<span>${esc(r.item)}</span></span>`;
  $('#passos-sub').innerHTML = `Comprar no par <b>${B}</b> e vender no par <b>${S}</b> · confiança <b>${NIVEL[r.confianca]}</b>`;
  $('#passos-corpo').innerHTML = `
    <div class="resumo-rota">
      <div><span class="olho">Lucro líquido</span><span class="mono">${num(r.liquido_ajustado)} div</span></div>
      <div><span class="olho">Margem</span><span class="mono">${pct(r.margem_bruta)}</span></div>
      <div><span class="olho">Gold</span><span class="mono">${gold(r.gold_total)}</span></div>
      <div><span class="olho">Farm</span><span class="mono">${horas(r.horas_total)}</span></div>
    </div>
    <ol class="passos">${passos.join('')}</ol>
    <p class="rodape-passos">Este app só lê dados públicos: não cria ordens, não compra, não vende e não mexe no jogo. Quem opera é você.
      O teto e o piso são aproximados (contam o gold das moedas, não a taxa de pedir o próprio item).</p>`;
  const dlg = $('#dlg-passos');
  dlg.showModal();
  $('#passos-corpo').scrollTop = 0;
}

// ---------------------------------------------------------------------------------------------- estado e atualização
function desenharCabecalho() {
  const d = estado.dados;
  const b = estado.base;
  $('#liga').textContent = d ? d.liga : '';
  const aviso = $('#aviso-dados');
  if (d && b && b.ts) {
    const seg = estado.agora - b.ts;
    $('#data-dados').textContent = `Dados de ${quando(b.ts)} (${idade(seg)})`;
    aviso.classList.toggle('alerta-viu--danger', seg > 3 * 3600);
    aviso.classList.toggle('alerta-viu--warning', seg <= 3 * 3600);
    $('#cotacao').textContent = `Cotação base: 1 Divine = ${num(b.chaos_por_divine)} Chaos = ${num(b.exalted_por_divine)} Exalted` +
      (b.parcial ? ' · coleta parcial (o site pediu para parar no meio)' : '');
  } else if (d) {
    $('#data-dados').textContent = `Dados de ${d.data.replace('T', ' às ')}`;
  } else {
    $('#data-dados').textContent = estado.atualizando ? 'Buscando os dados pela primeira vez…' : 'Ainda não há dados.';
  }
  const btn = $('#btn-atualizar');
  btn.disabled = estado.atualizando;
  btn.classList.toggle('girando', estado.atualizando);
  btn.querySelector('span').textContent = estado.atualizando ? 'Atualizando…' : 'Atualizar';
  $('#faixa-carregando').hidden = !estado.atualizando;
  if (estado.atualizando) {
    const s = Math.max(0, Math.round(estado.agora - estado.inicio));
    $('#cronometro').textContent = `${Math.floor(s / 60)}:${String(s % 60).padStart(2, '0')}`;
    $('#progresso').textContent = (estado.progresso ? estado.progresso + ' · ' : '') + 'Pode levar até 3 minutos. Você pode continuar usando a tela.';
  }
  $('#erro').textContent = estado.erro ? 'Não deu para atualizar: ' + estado.erro : '';
  $('#recado').hidden = !estado.aviso;
  $('#recado').textContent = estado.aviso || '';
}

let ultimaCarga = null;
async function buscarEstado() {
  clearTimeout(timerEstado);
  try {
    const r = await fetch('/api/estado', { cache: 'no-store' });
    estado = await r.json();
    desenharCabecalho();
    if (estado.icones) recarregarIcones(estado.icones.versao);
    if (estado.programa) renderPrograma(estado.programa);
    if (estado.carregado_em !== ultimaCarga) {
      const primeira = ultimaCarga === null;
      ultimaCarga = estado.carregado_em;
      montarGlossario();
      aplicar();
      // atalho: ...#como=2 abre o passo a passo da 2ª oportunidade da lista
      const m = primeira && location.hash.match(/como=(\d+)/);
      if (m && rotasVisiveis[+m[1] - 1]) abrirPassos(rotasVisiveis[+m[1] - 1]);
    }
  } catch (e) {
    if (!reabrindo) $('#erro').textContent = 'O app parou de responder. Feche a janela e abra o Flipping PoE2 de novo.';
  }
  timerEstado = setTimeout(buscarEstado, estado && estado.atualizando ? 1500 : estado?.icones?.baixando ? 3000 : 20000);
}

async function pedirAtualizacao() {
  $('#btn-atualizar').disabled = true;
  try {
    await fetch('/api/atualizar', { method: 'POST', headers: { 'Content-Type': 'application/json', 'X-Poe2-Flipping': '1' }, body: '{}' });
  } catch (e) { /* o buscarEstado mostra o erro */ }
  buscarEstado();
}

// ---------------------------------------------------------------------------------------------- versão nova do PROGRAMA
// Separado de tudo acima: o "Atualizar" do topo só busca preços; aqui é o arquivo do programa que é trocado
// (atualizacao.go). A procura roda em segundo plano no servidor; a tela só acompanha, sem travar nada.
let programa = null;          // último resumo de /api/programa
let reabrindo = false;        // a versão nova foi instalada e o programa está reabrindo
const ADIAR = 'pf-adiar-versao';

async function apiPrograma(caminho, metodo = 'GET') {
  const op = { method: metodo, cache: 'no-store' };
  if (metodo === 'POST') op.headers = { 'Content-Type': 'application/json', 'X-Poe2-Flipping': '1' };
  const r = await fetch('/api/programa' + caminho, op);
  const j = await r.json();
  if (!r.ok && !j.erro) j.erro = 'HTTP ' + r.status;
  return j;
}

function renderPrograma(r, recado) {
  programa = r;
  const btn = $('#btn-versao');
  const atual = 'v' + (r.atual || estado?.versao || '');
  const verificando = r.estado === 'verificando';
  btn.querySelector('.vp-giro').hidden = !verificando;
  btn.classList.toggle('tem-nova', !!r.nova && r.estado !== 'pronta');
  $('#versao-texto').textContent = recado ? `${atual} · ${recado}`
    : verificando ? `${atual} · verificando…`
    : r.estado === 'pronta' ? 'reabrindo…'
    : r.nova ? `v${r.nova.versao} disponível` : atual;
  btn.title = verificando ? 'Procurando uma versão nova do programa (a tela continua funcionando).'
    : r.estado === 'desligada' ? 'Versão do programa. A procura automática está desligada (POE2_FLIPPING_SEM_ATUALIZACAO).'
    : r.nova ? `A versão ${r.nova.versao} do programa está disponível (você está na ${r.atual}). Clique para ver.`
    : 'Versão do programa. Clique para procurar uma versão nova.';
  btn.disabled = verificando || r.estado === 'baixando' || r.estado === 'pronta';

  const box = $('#aviso-programa'), st = $('#ap-estado'), ok = $('#ap-atualizar'), depois = $('#ap-depois');
  if (!r.nova || r.estado === 'nenhuma' || r.estado === 'desligada' || r.estado === 'verificando') { box.hidden = true; return; }
  $('#ap-titulo').textContent = `Versão ${r.nova.versao} do Flipping PoE2 disponível`;
  $('#ap-notas').textContent = r.nova.notas || `Você está na versão ${r.atual}.`;
  st.hidden = true; st.classList.remove('erro');
  ok.disabled = false; depois.hidden = false;
  ok.querySelector('span').textContent = 'Atualizar agora';
  if (r.estado === 'baixando') {
    st.hidden = false; st.textContent = 'Baixando e conferindo a versão nova… (pode continuar usando a tela)';
    ok.disabled = true; depois.hidden = true;
  } else if (r.estado === 'pronta') {
    st.hidden = false; st.textContent = 'Pronto! Abrindo a versão nova…';
    ok.disabled = true; depois.hidden = true;
  } else if (r.estado === 'erro') {
    st.hidden = false; st.classList.add('erro');
    st.textContent = 'Não deu para atualizar: ' + (r.erro || 'erro desconhecido') + '. Nada foi trocado.';
    ok.querySelector('span').textContent = 'Tentar de novo';
  }
  const adiado = sessionStorage.getItem(ADIAR) === r.nova.versao;
  box.hidden = adiado && r.estado === 'disponivel';
}

// acompanha a procura que o programa faz sozinho ao abrir (ou a pedida pelo botão da versão)
async function acompanharPrograma() {
  for (let i = 0; i < 25; i++) {
    const r = await apiPrograma('').catch(() => null);
    if (r && r.estado) { renderPrograma(r); if (r.estado !== 'verificando') return r; }
    await new Promise(ok => setTimeout(ok, 2000));
  }
  return programa;
}

async function procurarVersao() {
  if (programa?.nova && programa.estado === 'disponivel') { // já tem: só mostra o aviso de novo
    sessionStorage.removeItem(ADIAR);
    return renderPrograma(programa);
  }
  renderPrograma({ ...(programa || {}), estado: 'verificando' });
  let r = await apiPrograma('/verificar', 'POST').catch(() => null);
  if (r && r.estado === 'verificando') r = await acompanharPrograma();
  if (!r || !r.estado) return renderPrograma({ ...(programa || {}), estado: 'nenhuma' }, 'não deu para procurar');
  sessionStorage.removeItem(ADIAR);
  renderPrograma(r, r.nova || r.estado === 'desligada' ? '' : 'é a mais nova (ou sem internet)');
  if (!r.nova) setTimeout(() => renderPrograma(programa), 5000);
}

async function atualizarPrograma() {
  renderPrograma({ ...(programa || {}), estado: 'baixando' });
  const r = await apiPrograma('/atualizar', 'POST').catch(e => ({ erro: 'sem resposta do programa (' + e.message + ')' }));
  if (r.erro) return renderPrograma({ ...(r.programa || programa || {}), estado: 'erro', erro: r.erro });
  reabrindo = true;
  renderPrograma({ ...(r.programa || programa || {}), estado: 'pronta' });
  // a janela própria fecha e abre de novo sozinha; no navegador, recarrega quando a versão nova responder
  const antiga = programa.atual;
  for (let i = 0; i < 60; i++) {
    await new Promise(ok => setTimeout(ok, 1000));
    const s = await fetch('/api/saude', { cache: 'no-store' }).then(x => x.json()).catch(() => null);
    if (s && s.versao && s.versao !== antiga) return location.reload();
  }
}

// ---------------------------------------------------------------------------------------------- início
document.addEventListener('DOMContentLoaded', () => {
  desenharIcones();
  carregarFiltros();
  let atraso;
  for (const id of ['#f-busca', '#f-gold']) $(id).addEventListener('input', () => { clearTimeout(atraso); atraso = setTimeout(() => { salvarFiltros(); aplicar(); }, 150); });
  for (const id of ['#f-conf', '#f-moeda', '#f-encolher']) $(id).addEventListener('change', () => { salvarFiltros(); aplicar(); });
  for (const [seg, sel] of [['#seg-conf', '#f-conf'], ['#seg-moeda', '#f-moeda']]) {
    document.querySelectorAll(seg + ' [data-valor]').forEach(b => b.addEventListener('click', () => {
      $(sel).value = b.dataset.valor;
      $(sel).dispatchEvent(new Event('change'));
    }));
  }
  desenharFiltroMoeda();
  sincronizarSegmentado();
  ligarSpotlight();
  $('#btn-atualizar').addEventListener('click', pedirAtualizacao);
  $('#btn-glossario').addEventListener('click', () => $('#dlg-glossario').showModal());
  $('#btn-versao').addEventListener('click', procurarVersao);
  $('#ap-atualizar').addEventListener('click', atualizarPrograma);
  $('#ap-depois').addEventListener('click', () => {
    if (programa?.nova) sessionStorage.setItem(ADIAR, programa.nova.versao);
    $('#aviso-programa').hidden = true;
  });
  $('#lista').addEventListener('click', e => {
    const b = e.target.closest('[data-como]');
    if (b) abrirPassos(rotasVisiveis[+b.dataset.como]);
  });
  document.querySelectorAll('dialog').forEach(d => {
    d.querySelector('.fechar').addEventListener('click', () => d.close());
    d.addEventListener('click', e => { if (e.target === d) d.close(); });
  });
  montarGlossario();
  buscarEstado();
  acompanharPrograma(); // a procura por versão nova já começou no programa; só acompanha
});
