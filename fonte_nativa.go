package main

// Fonte nativa: porte em Go da coleta e da análise do poe2-flip
// (~/.local/bin/poe2-flip + partes do ~/.local/bin/poe2-mercado), para quando
// o comando não existe (Windows, PC dos amigos).
//
// SÓ LEITURA: lê as médias públicas do poe.ninja (overview + details de cada
// item). Nunca cria ordem, compra, vende, lê o jogo nem usa a API de trade da GGG.
//
// O coleta.json e o details_ids.json têm o MESMO formato dos do poe2-flip, e
// flipNativo devolve o mesmo objeto que `poe2-flip --propostas N --json`.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"math"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

type OpcoesNativa struct {
	Pasta     string       // pasta de dados (coleta.json e details_ids.json, mesmo formato do poe2-flip)
	Cfg       CfgFlip      //
	Forcar    bool         // = --coletar
	SoCache   bool         // = --cache
	Propostas int          // = --propostas N
	Progresso func(string) // recados de progresso em português (pode ser nil)
}

const (
	natFonte       = "poe.ninja (médias diárias de negócios fechados na Currency Exchange)"
	natNinja       = "https://poe.ninja"
	natUA          = "PoE2-Flipping/2.0 (ferramenta pessoal, somente leitura)"
	natTimeout     = 15 * time.Second
	natNinjaPausaS = 2.0              // ninja_pausa_s do poe2-mercado (overviews)
	natMaxEspera   = 30 * time.Second // espera curta vira pausa; longa vira limite (fica para depois)
	natTravaVelha  = 5 * time.Minute  // trava de coleta mais velha que isso é de um programa que morreu
)

var (
	natBase  = []string{"divine", "chaos", "exalted"}
	natNome  = map[string]string{"divine": "Divine", "chaos": "Chaos", "exalted": "Exalted"}
	natNivel = []string{"baixa", "média", "alta"}

	natMaxAlvos  int        // só para testes: limita os itens baixados (0 = todos)
	natColetaMu  sync.Mutex // uma coleta por vez dentro do programa
	natRelogioNs = func() float64 { return float64(time.Now().UnixNano()) / 1e9 }
)

func natEhBase(id string) bool { return id == "divine" || id == "chaos" || id == "exalted" }

// natVerdade = truthiness do Python para um número opcional (None e 0 são falsos).
func natVerdade(p *float64) bool { return p != nil && *p != 0 }

// natOu = `x or padrao` do Python.
func natOu(p *float64, padrao float64) float64 {
	if natVerdade(p) {
		return *p
	}
	return padrao
}

func natPtr(v float64) *float64 { return &v }

// =============================================================================== tipos do coleta.json

// natOrd é um objeto JSON que preserva a ordem das chaves (como o dict do Python).
type natOrd[V any] struct {
	chaves []string
	m      map[string]V
}

func (o *natOrd[V]) set(k string, v V) {
	if o.m == nil {
		o.m = map[string]V{}
	}
	if _, tem := o.m[k]; !tem {
		o.chaves = append(o.chaves, k)
	}
	o.m[k] = v
}

func (o *natOrd[V]) get(k string) (V, bool) {
	v, tem := o.m[k]
	return v, tem
}

func (o *natOrd[V]) tamanho() int { return len(o.chaves) }

func (o *natOrd[V]) UnmarshalJSON(b []byte) error {
	*o = natOrd[V]{}
	dec := json.NewDecoder(bytes.NewReader(b))
	t, err := dec.Token()
	if err != nil {
		return err
	}
	if t == nil {
		return nil
	}
	if d, ok := t.(json.Delim); !ok || d != '{' {
		return fmt.Errorf("esperava um objeto JSON")
	}
	for dec.More() {
		kt, err := dec.Token()
		if err != nil {
			return err
		}
		k, _ := kt.(string)
		var v V
		if err := dec.Decode(&v); err != nil {
			return err
		}
		o.set(k, v)
	}
	_, err = dec.Token()
	return err
}

func (o natOrd[V]) MarshalJSON() ([]byte, error) {
	var buf bytes.Buffer
	buf.WriteByte('{')
	for i, k := range o.chaves {
		if i > 0 {
			buf.WriteByte(',')
		}
		kb, _ := json.Marshal(k)
		vb, err := json.Marshal(o.m[k])
		if err != nil {
			return nil, err
		}
		buf.Write(kb)
		buf.WriteByte(':')
		buf.Write(vb)
	}
	buf.WriteByte('}')
	return buf.Bytes(), nil
}

// natHist = tupla (dia, rate, vol) do history[] de um par.
type natHist struct {
	Dia       string
	Rate, Vol *float64
}

func (h *natHist) UnmarshalJSON(b []byte) error {
	var a []json.RawMessage
	if err := json.Unmarshal(b, &a); err != nil {
		return err
	}
	*h = natHist{}
	if len(a) > 0 {
		_ = json.Unmarshal(a[0], &h.Dia)
	}
	if len(a) > 1 {
		_ = json.Unmarshal(a[1], &h.Rate)
	}
	if len(a) > 2 {
		_ = json.Unmarshal(a[2], &h.Vol)
	}
	return nil
}

func (h natHist) MarshalJSON() ([]byte, error) { return json.Marshal([]any{h.Dia, h.Rate, h.Vol}) }

type natPar struct {
	Rate *float64  `json:"rate"`
	Vol  *float64  `json:"vol"`
	Hist []natHist `json:"hist"`
	Ok   *bool     `json:"ok,omitempty"`
}

type natItem struct {
	Cat    string         `json:"cat"`
	ID     string         `json:"id"`
	Nome   string         `json:"nome"`
	Pv     *float64       `json:"pv"`
	Vol    *float64       `json:"vol"`
	Var7d  *float64       `json:"var7d"`
	Pares  natOrd[natPar] `json:"pares"`
	Ts     float64        `json:"ts"`
	Antigo bool           `json:"antigo,omitempty"`
}

type natBaseColeta struct {
	DC  *natPar `json:"d_c"`
	DEx *natPar `json:"d_ex"`
	CEx *natPar `json:"c_ex"`
}

type natColeta struct {
	Liga                string           `json:"liga"`
	Ts                  float64          `json:"ts"`
	Core                map[string]any   `json:"core"`
	Base                natBaseColeta    `json:"base"`
	Itens               natOrd[*natItem] `json:"itens"`
	Falhas              []string         `json:"falhas"`
	Parcial             bool             `json:"parcial"`
	CategoriasDoMercado []string         `json:"categorias_do_mercado"`
	Alvos               int              `json:"alvos"`
}

func natLerColeta(caminho string) *natColeta {
	b, err := os.ReadFile(caminho)
	if err != nil {
		return nil
	}
	var c natColeta
	if err := json.Unmarshal(b, &c); err != nil {
		log.Printf("coleta guardada ilegível (%v)", err)
		return nil
	}
	return &c
}

func natGravarJSON(caminho string, v any) error {
	if err := os.MkdirAll(filepath.Dir(caminho), 0o755); err != nil {
		return err
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return err
	}
	tmp := caminho + ".tmp"
	if err := os.WriteFile(tmp, bytes.TrimRight(buf.Bytes(), "\n"), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, caminho)
}

// =============================================================================== cálculo

type natArvore struct {
	nome string
	t    map[string]float64 // unidades de cada moeda por 1 Divine
}

// natArvoresCotacao = arvores_cotacao: as três formas coerentes de cotar Chaos e
// Exalted em Divine com os três pares diretos; furo = d_c * c_ex / d_ex - 1.
func natArvoresCotacao(dC, dEx float64, cEx *float64) ([]natArvore, *float64) {
	arv := []natArvore{{"direta", map[string]float64{"divine": 1.0, "chaos": dC, "exalted": dEx}}}
	if !natVerdade(cEx) {
		return arv, nil
	}
	c := *cEx
	arv = append(arv,
		natArvore{"via Chaos", map[string]float64{"divine": 1.0, "chaos": dC, "exalted": dC * c}},
		natArvore{"via Exalted", map[string]float64{"divine": 1.0, "chaos": dEx / c, "exalted": dEx}})
	furo := dC*c/dEx - 1
	return arv, &furo
}

// natCotacaoReferencia = cotacao_referencia: mínimos quadrados em log, pesados pelo volume.
func natCotacaoReferencia(dC, dEx float64, cEx *float64, vDC, vDEx, vCEx float64) map[string]float64 {
	if !natVerdade(cEx) {
		return map[string]float64{"divine": 1.0, "chaos": dC, "exalted": dEx}
	}
	l1, l2, l3 := math.Log(dC), math.Log(dEx), math.Log(*cEx)
	w1, w2, w3 := max(vDC, 1e-9), max(vDEx, 1e-9), max(vCEx, 1e-9)
	a, b, d := w1+w3, -w3, w2+w3
	r1, r2 := w1*l1-w3*l3, w2*l2+w3*l3
	det := a*d - b*b
	x, y := (r1*d-b*r2)/det, (a*r2-b*r1)/det
	return map[string]float64{"divine": 1.0, "chaos": math.Exp(x), "exalted": math.Exp(y)}
}

type natCalculo struct {
	ValorCompraDiv, ValorVendaDiv, Margem, ItensPorDiv, GoldPorDiv float64
	GoldPorDivLucro                                                *float64
}

// natCalcularRota = calcular_rota: ciclo partindo de 1 Divine. rate = unidades da
// moeda do par por 1 item; taxas = unidades de cada moeda por 1 Divine.
func natCalcularRota(rateB float64, b string, rateS float64, s string, taxas, taxaGold map[string]float64, fechar bool) natCalculo {
	vb, vs := rateB/taxas[b], rateS/taxas[s]
	margem := vs/vb - 1
	n := taxas[b] / rateB // itens comprados com 1 Divine
	gold := 0.0
	if b != "divine" {
		gold = taxaGold[b] * taxas[b] // 1) Divine -> moeda B
	}
	gold += taxaGold[s] * n * rateS // 3) itens -> moeda S
	if fechar && s != "divine" {
		gold += taxaGold["divine"] * (1 + margem) // 4) moeda S -> Divine
	}
	r := natCalculo{ValorCompraDiv: vb, ValorVendaDiv: vs, Margem: margem, ItensPorDiv: n, GoldPorDiv: gold}
	if margem > 0 {
		r.GoldPorDivLucro = natPtr(gold / margem)
	}
	return r
}

func natCustoGoldDiv(gold float64, cfg *CfgFlip) float64 {
	return gold / cfg.Farm.GoldPorHora * cfg.Farm.DivinePorHora
}

func natNivelCfg(txt string) int {
	t := natNorm(txt)
	switch {
	case strings.HasPrefix(t, "alt"):
		return 2
	case strings.HasPrefix(t, "baix"):
		return 0
	}
	return 1
}

func natNivelVolume(v float64, cfg *CfgFlip) int {
	switch {
	case v >= cfg.Confianca.Alta:
		return 2
	case v >= cfg.Confianca.Media:
		return 1
	}
	return 0
}

type natMargem struct {
	nome string
	m    float64
}

// natAvaliarPar = avaliar_par: margem em cada árvore; a conservadora é a pior.
func natAvaliarPar(rateB float64, b string, rateS float64, s string, arv []natArvore, cfg *CfgFlip) (natCalculo, []natMargem, string, float64, float64) {
	tg, fechar := cfg.TaxaGold, cfg.FecharCicloEmDivine
	direta := natCalcularRota(rateB, b, rateS, s, arv[0].t, tg, fechar)
	margens := make([]natMargem, 0, len(arv))
	pior := -1
	for i, a := range arv {
		m := natCalcularRota(rateB, b, rateS, s, a.t, tg, fechar).Margem
		margens = append(margens, natMargem{a.nome, m})
		if pior < 0 || m < margens[pior].m { // min() do Python: o primeiro menor
			pior = i
		}
	}
	m := margens[pior].m
	liquida := m - natCustoGoldDiv(direta.GoldPorDiv, cfg)
	return direta, margens, margens[pior].nome, m, liquida
}

type natDia struct {
	dia    string
	m, liq float64
}

type natRota struct {
	Item, ID, Cat, ComprarEm, VenderEm  string
	PrecoCompra, PrecoVenda             float64
	MargemBruta                         float64
	Margens                             []natMargem
	CotacaoPior                         string
	MargemConservadora, MargemLiquida   float64
	GoldPorDiv                          float64
	GoldPorDivLucro                     *float64
	VolCompra, VolVenda                 *float64
	PedidoDiv, PedidoItens, PedidoMoeda float64
	LucroDiv, GoldCiclo, HorasFarm      float64
	CustoGoldDiv, LiquidoDiv            float64
	DivPorHoraGold                      *float64
	Var7d                               *float64
	Historia                            []natDia
	DiasPositivos, DiasConferidos       int
	Sinal                               string
	ConfHistoria, ConfVolume, Confianca int
}

func natAny(p *float64) any {
	if p == nil {
		return nil
	}
	return *p
}

func (r *natRota) mapa() map[string]any {
	margens := map[string]any{}
	for _, m := range r.Margens {
		margens[m.nome] = m.m
	}
	hist := make([]any, 0, len(r.Historia))
	for _, d := range r.Historia {
		hist = append(hist, []any{d.dia, d.m, d.liq})
	}
	return map[string]any{
		"item": r.Item, "id": r.ID, "cat": r.Cat, "comprar_em": r.ComprarEm, "vender_em": r.VenderEm,
		"preco_compra": r.PrecoCompra, "preco_venda": r.PrecoVenda, "margem_bruta": r.MargemBruta,
		"margens_por_cotacao": margens, "cotacao_pior": r.CotacaoPior, "margem_conservadora": r.MargemConservadora,
		"margem_liquida": r.MargemLiquida, "gold_por_div": r.GoldPorDiv, "gold_por_div_lucro": natAny(r.GoldPorDivLucro),
		"vol_compra": natAny(r.VolCompra), "vol_venda": natAny(r.VolVenda), "pedido_div": r.PedidoDiv,
		"pedido_itens": r.PedidoItens, "pedido_moeda": r.PedidoMoeda, "lucro_div": r.LucroDiv,
		"gold_ciclo": r.GoldCiclo, "horas_farm": r.HorasFarm, "custo_gold_div": r.CustoGoldDiv,
		"liquido_div": r.LiquidoDiv, "div_por_hora_gold": natAny(r.DivPorHoraGold), "var7d": natAny(r.Var7d),
		"historia": hist, "dias_positivos": r.DiasPositivos, "dias_conferidos": r.DiasConferidos,
		"sinal": r.Sinal, "conf_historia": r.ConfHistoria, "conf_volume": r.ConfVolume, "confianca": r.Confianca,
	}
}

type natBaseInfo struct {
	dC, dEx    float64
	cEx        *float64
	arvores    []natArvore
	furo       *float64
	referencia map[string]float64
	core       map[string]any
	arvoresDia map[string][]natArvore
	furoDia    map[string]*float64
}

// natAvaliarItem = avaliar_item: melhor rota (par de compra -> par de venda) pelo lucro líquido.
func natAvaliarItem(item *natItem, base *natBaseInfo, cfg *CfgFlip, semFiltro bool) *natRota {
	vmin := cfg.Filtros.VolumePar
	if semFiltro {
		vmin = 0
	}
	var chaves []string // pares com p.get("ok", True), na ordem do dict
	for _, k := range item.Pares.chaves {
		if p := item.Pares.m[k]; p.Ok == nil || *p.Ok {
			chaves = append(chaves, k)
		}
	}
	arv := base.arvores
	var melhor *natRota
	for _, b := range chaves {
		pb := item.Pares.m[b]
		for _, s := range chaves {
			ps := item.Pares.m[s]
			if b == s || !natVerdade(pb.Rate) || !natVerdade(ps.Rate) {
				continue
			}
			if natOu(pb.Vol, 0) < vmin || natOu(ps.Vol, 0) < vmin {
				continue
			}
			direta, margens, pior, m, liq := natAvaliarPar(*pb.Rate, b, *ps.Rate, s, arv, cfg)
			volMin := min(natOu(pb.Vol, 0), natOu(ps.Vol, 0))
			q := cfg.Pedido.FracaoVolume * volMin // Divine por ciclo
			if natVerdade(cfg.Pedido.CapitalDivine) {
				q = min(q, *cfg.Pedido.CapitalDivine)
			}
			gold := q * direta.GoldPorDiv
			horas := gold / cfg.Farm.GoldPorHora
			lucro := q * m
			r := &natRota{Item: item.Nome, ID: item.ID, Cat: item.Cat, ComprarEm: b, VenderEm: s,
				PrecoCompra: *pb.Rate, PrecoVenda: *ps.Rate, MargemBruta: direta.Margem, Margens: margens,
				CotacaoPior: pior, MargemConservadora: m, MargemLiquida: liq, GoldPorDiv: direta.GoldPorDiv,
				VolCompra: pb.Vol, VolVenda: ps.Vol, PedidoDiv: q, PedidoItens: q * direta.ItensPorDiv,
				PedidoMoeda: q * arv[0].t[b], LucroDiv: lucro, GoldCiclo: gold, HorasFarm: horas,
				CustoGoldDiv: natCustoGoldDiv(gold, cfg), LiquidoDiv: lucro - natCustoGoldDiv(gold, cfg),
				Var7d: item.Var7d}
			if m > 0 {
				r.GoldPorDivLucro = natPtr(direta.GoldPorDiv / m)
			}
			if horas > 0 {
				r.DivPorHoraGold = natPtr(lucro / horas)
			}
			if melhor == nil || r.LiquidoDiv > melhor.LiquidoDiv {
				melhor = r
			}
		}
	}
	if melhor != nil {
		natChecarHistoria(item, melhor, base, cfg)
		melhor.ConfVolume = natNivelVolume(min(natOu(melhor.VolCompra, 0), natOu(melhor.VolVenda, 0)), cfg)
		melhor.Confianca = min(melhor.ConfVolume, melhor.ConfHistoria)
	}
	return melhor
}

func natMapaHist(p natPar) map[string]*float64 {
	out := map[string]*float64{}
	for _, h := range p.Hist {
		out[h.Dia] = h.Rate
	}
	return out
}

// natChecarHistoria = checar_historia: a diferença se repete nos dias anteriores
// (sinal real) ou só aparece hoje (atraso de cotação)?
func natChecarHistoria(item *natItem, r *natRota, base *natBaseInfo, cfg *CfgFlip) {
	b, s := r.ComprarEm, r.VenderEm
	pb, _ := item.Pares.get(b)
	ps, _ := item.Pares.get(s)
	hb, hs := natMapaHist(pb), natMapaHist(ps)
	var dias []string
	for d := range hb {
		if _, ok := hs[d]; !ok {
			continue
		}
		if _, ok := base.arvoresDia[d]; !ok {
			continue
		}
		dias = append(dias, d)
	}
	sort.Sort(sort.Reverse(sort.StringSlice(dias)))
	if n := cfg.Historia.Dias; n >= 0 && n < len(dias) {
		dias = dias[:n]
	}
	serie := []natDia{}
	for _, d := range dias {
		if !natVerdade(hb[d]) || !natVerdade(hs[d]) {
			continue
		}
		_, _, _, m, liq := natAvaliarPar(*hb[d], b, *hs[d], s, base.arvoresDia[d], cfg)
		serie = append(serie, natDia{d, m, liq})
	}
	pos := 0
	for _, x := range serie {
		if x.liq > 0 {
			pos++
		}
	}
	n := len(serie)
	var nivel int
	var sinal string
	if n < 3 {
		nivel, sinal = 1, "pouca história"
	} else {
		frac := float64(pos) / float64(n)
		switch {
		case frac >= 0.7:
			nivel = 2
		case frac >= 0.4:
			nivel = 1
		default:
			nivel = 0
		}
		switch {
		case pos == 1 && serie[0].liq > 0:
			sinal = "só hoje"
		case pos == n:
			sinal = "todos os dias"
		default:
			sinal = fmt.Sprintf("%d de %d dias", pos, n)
		}
	}
	r.Historia, r.DiasPositivos, r.DiasConferidos, r.Sinal = serie, pos, n, sinal
	r.ConfHistoria = 0
	if pos > 0 {
		r.ConfHistoria = nivel
	}
}

type natTriangulo struct {
	caminho                                  string
	margem, goldPorDiv, liquida, horasPorDiv float64
}

func (t *natTriangulo) mapa() map[string]any {
	return map[string]any{"caminho": t.caminho, "margem": t.margem, "gold_por_div": t.goldPorDiv,
		"liquida": t.liquida, "horas_por_div": t.horasPorDiv}
}

// natTrianguloBase = triangulo_base: o furo das cotações base como rota.
func natTrianguloBase(base *natBaseInfo, cfg *CfgFlip) *natTriangulo {
	if !natVerdade(base.cEx) {
		return nil
	}
	dC, dEx, cEx := base.dC, base.dEx, *base.cEx
	tg := cfg.TaxaGold
	ida := dC*cEx/dEx - 1 // Divine -> Chaos -> Exalted -> Divine
	var caminho string
	var ganho, gold float64
	if ida >= 0 {
		caminho, ganho = "Divine, Chaos, Exalted, Divine", ida
		gold = tg["chaos"]*dC + tg["exalted"]*dC*cEx + tg["divine"]*(1+ida)
	} else {
		caminho, ganho = "Divine, Exalted, Chaos, Divine", dEx/cEx/dC-1
		gold = tg["exalted"]*dEx + tg["chaos"]*dEx/cEx + tg["divine"]*(1+ganho)
	}
	return &natTriangulo{caminho: caminho, margem: ganho, goldPorDiv: gold,
		liquida: ganho - natCustoGoldDiv(gold, cfg), horasPorDiv: gold / cfg.Farm.GoldPorHora}
}

// natMontarBase = montar_base.
func natMontarBase(c *natColeta) (*natBaseInfo, error) {
	bd := c.Base
	if bd.DC == nil || bd.DEx == nil || !natVerdade(bd.DC.Rate) || !natVerdade(bd.DEx.Rate) {
		return nil, errors.New("a coleta guardada não tem as cotações Divine/Chaos e Divine/Exalted")
	}
	dC, dEx := *bd.DC.Rate, *bd.DEx.Rate
	var cEx, vCEx *float64
	cexPar := natPar{}
	if bd.CEx != nil {
		cexPar = *bd.CEx
		cEx, vCEx = bd.CEx.Rate, bd.CEx.Vol
	}
	arv, furo := natArvoresCotacao(dC, dEx, cEx)
	ref := natCotacaoReferencia(dC, dEx, cEx, natOu(bd.DC.Vol, 1), natOu(bd.DEx.Vol, 1), natOu(vCEx, 1))
	hDC, hDEx, hCEx := natMapaHist(*bd.DC), natMapaHist(*bd.DEx), natMapaHist(cexPar)
	arvDia, furoDia := map[string][]natArvore{}, map[string]*float64{}
	for d, rc := range hDC {
		re, ok := hDEx[d]
		if !ok || !natVerdade(rc) || !natVerdade(re) {
			continue
		}
		arvDia[d], furoDia[d] = natArvoresCotacao(*rc, *re, hCEx[d])
	}
	core := c.Core
	if core == nil {
		core = map[string]any{}
	}
	return &natBaseInfo{dC: dC, dEx: dEx, cEx: cEx, arvores: arv, furo: furo, referencia: ref, core: core,
		arvoresDia: arvDia, furoDia: furoDia}, nil
}

type natAnalise struct {
	liga       string
	ts         float64
	base       *natBaseInfo
	rotas      []*natRota
	armadilhas []*natRota
	triangulo  *natTriangulo
	parcial    bool
	falhas     []string
	itens      int
}

// natAnalisar = analisar.
func natAnalisar(c *natColeta, cfg *CfgFlip) (*natAnalise, error) {
	base, err := natMontarBase(c)
	if err != nil {
		return nil, err
	}
	an := &natAnalise{liga: c.Liga, ts: c.Ts, base: base, parcial: c.Parcial, falhas: c.Falhas,
		itens: c.Itens.tamanho(), triangulo: natTrianguloBase(base, cfg)}
	mmin := cfg.Filtros.MargemMinimaPct / 100
	for _, k := range c.Itens.chaves {
		item := c.Itens.m[k]
		if item == nil || (item.Cat == "Currency" && natEhBase(item.ID)) {
			continue
		}
		r := natAvaliarItem(item, base, cfg, false)
		if r == nil {
			continue
		}
		if r.MargemConservadora >= mmin && r.LiquidoDiv > 0 {
			an.rotas = append(an.rotas, r)
		} else if r.MargemBruta >= 0.06 {
			an.armadilhas = append(an.armadilhas, r) // parece lucro na média, mas some com gold ou cotação
		}
	}
	sort.SliceStable(an.rotas, func(i, j int) bool { return an.rotas[i].LiquidoDiv > an.rotas[j].LiquidoDiv })
	sort.SliceStable(an.armadilhas, func(i, j int) bool { return an.armadilhas[i].MargemBruta > an.armadilhas[j].MargemBruta })
	return an, nil
}

// =============================================================================== texto (para falar)

func natNorm(s string) string {
	troca := strings.NewReplacer("á", "a", "à", "a", "â", "a", "ã", "a", "ä", "a", "é", "e", "è", "e", "ê", "e",
		"ë", "e", "í", "i", "ì", "i", "î", "i", "ï", "i", "ó", "o", "ò", "o", "ô", "o", "õ", "o", "ö", "o",
		"ú", "u", "ù", "u", "û", "u", "ü", "u", "ç", "c", "ñ", "n")
	s = troca.Replace(strings.ToLower(s))
	var b strings.Builder
	espaco := false
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == ' ' {
			b.WriteRune(r)
			espaco = false
		} else if !espaco {
			b.WriteByte(' ')
			espaco = true
		}
	}
	return strings.TrimSpace(b.String())
}

func natFmt(x float64, casas int) string { return strconv.FormatFloat(x, 'f', casas, 64) }

func natTirarZeros(s string) string {
	if strings.Contains(s, ".") {
		s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	}
	return s
}

// natNum = num do poe2-mercado (casas < 0 = automático).
func natNum(x float64, casas int) string {
	if math.IsNaN(x) {
		return "?"
	}
	a := math.Abs(x)
	var s string
	switch {
	case casas >= 0:
		s = natFmt(x, casas)
	case a >= 1000:
		s = natFmt(x, 0)
		neg := strings.HasPrefix(s, "-")
		s = strings.TrimPrefix(s, "-")
		var b strings.Builder
		for i, r := range s {
			if i > 0 && (len(s)-i)%3 == 0 {
				b.WriteByte('.')
			}
			b.WriteRune(r)
		}
		if neg {
			return "-" + b.String()
		}
		return b.String()
	case a >= 100:
		s = natFmt(x, 0)
	case a >= 10:
		s = natFmt(x, 1)
	case a >= 1:
		s = natFmt(x, 2)
	case a >= 0.01:
		s = natFmt(x, 3)
	default:
		s = natFmt(x, 6)
	}
	return strings.ReplaceAll(natTirarZeros(s), ".", ",")
}

func natNumP(p *float64, casas int) string {
	if p == nil {
		return "?"
	}
	return natNum(*p, casas)
}

func natPctFala(x float64) string {
	v := x * 100
	var s string
	if math.Abs(v) < 10 {
		s = strings.TrimRight(strings.TrimRight(natFmt(v, 1), "0"), ".")
	} else {
		s = natFmt(v, 0)
	}
	return strings.ReplaceAll(strings.ReplaceAll(s, ".", ","), "-", "menos ") + " por cento"
}

func natGoldFala(g float64) string {
	switch {
	case g >= 1e6:
		if g < 2e6 {
			return natNum(g/1e6, 1) + " milhão"
		}
		return natNum(g/1e6, 1) + " milhões"
	case g >= 1000:
		return natNum(g/1000, 0) + " mil"
	}
	return natNum(g, 0)
}

func natHorasFala(h float64) string {
	if h < 1 {
		return fmt.Sprintf("%d minutos", max(1, int(math.RoundToEven(h*60))))
	}
	if h < 2 {
		return natNum(h, 1) + " hora"
	}
	return natNum(h, 1) + " horas"
}

func natRotaFala(i int, r *natRota) string {
	b, s := natNome[r.ComprarEm], natNome[r.VenderEm]
	volB, volS := natNumP(r.VolCompra, 0), natNumP(r.VolVenda, 0)
	t := fmt.Sprintf("Proposta %d: %s. Comprar no par %s a %s %s cada e vender no par %s a %s %s cada. Margem bruta de %s",
		i, r.Item, b, natNum(r.PrecoCompra, -1), b, s, natNum(r.PrecoVenda, -1), s, natPctFala(r.MargemBruta))
	if math.Abs(r.MargemConservadora-r.MargemBruta) > 0.002 {
		t += ", " + natPctFala(r.MargemConservadora) + " na cotação mais desfavorável"
	}
	t += fmt.Sprintf(". Por ciclo, no máximo %s unidades, uns %s %s: lucro de %s Divine, custa %s de gold, ou %s de farm, ",
		natNum(r.PedidoItens, 0), natNum(r.PedidoMoeda, 0), b, natNum(r.LucroDiv, -1), natGoldFala(r.GoldCiclo),
		natHorasFala(r.HorasFarm))
	if r.LiquidoDiv >= 0 {
		t += fmt.Sprintf("e sobram %s Divine líquidos. ", natNum(r.LiquidoDiv, -1))
	} else {
		t += fmt.Sprintf("e no líquido dá prejuízo de %s Divine. ", natNum(-r.LiquidoDiv, -1))
	}
	t += fmt.Sprintf("Volume de %s Divine por dia no par de compra e %s no de venda. Confiança %s", volB, volS,
		natNivel[r.Confianca])
	if r.DiasConferidos >= 3 {
		switch r.Sinal {
		case "só hoje":
			t += ": a diferença só aparece hoje, pode ser atraso de cotação"
		case "todos os dias":
			t += fmt.Sprintf(": a diferença se repetiu nos %d dias conferidos", r.DiasConferidos)
		default:
			t += fmt.Sprintf(": a diferença apareceu em %d de %d dias", r.DiasPositivos, r.DiasConferidos)
		}
	}
	return t + "."
}

func natHoraLocal(ts float64) time.Time {
	seg := math.Floor(ts)
	return time.Unix(int64(seg), int64((ts-seg)*1e9))
}

func natCabecalho(an *natAnalise, cfg *CfgFlip) string {
	dt := natHoraLocal(an.ts)
	base := an.base
	t := fmt.Sprintf("Flipping na Currency Exchange, liga %s. Dados do poe.ninja coletados em %s às %s; são médias de "+
		"negócios fechados, não preço ao vivo. Um Divine vale %s Chaos e %s Exalted.", an.liga, dt.Format("02/01"),
		dt.Format("15:04"), natNum(base.dC, -1), natNum(base.dEx, -1))
	if f := base.furo; f != nil && math.Abs(*f)*100 > cfg.Historia.ToleranciaCotacaoPct {
		t += fmt.Sprintf(" As cotações base não fecham: pelo Chaos, um Divine sai a %s Exalted, e pelo par direto a %s, "+
			"diferença de %s; em cada rota usei a cotação mais desfavorável.", natNum(base.dC**base.cEx, 0),
			natNum(base.dEx, 0), natPctFala(math.Abs(*f)))
	}
	if an.parcial {
		t += " O site pediu para parar no meio da coleta, então parte dos itens é da coleta anterior."
	}
	return t
}

func natRodape(cfg *CfgFlip) string {
	tg := cfg.TaxaGold
	return fmt.Sprintf("Contas com gold de %s por Divine, %s por Chaos e %s por Exalted pedido, valores do hand-off "+
		"ainda não confirmados no jogo; a taxa de pedir o item ficou de fora. O gold vira tempo a %s por hora, e cada "+
		"hora de farm vale %s Divine; ajuste no arquivo de configuração. Antes de operar, confirme no livro de ordens "+
		"do jogo, com Alt sobre o Market Ratio.", natNum(tg["divine"], 0), natNum(tg["chaos"], 0),
		natNum(tg["exalted"], 0), natGoldFala(cfg.Farm.GoldPorHora), natNum(cfg.Farm.DivinePorHora, -1))
}

// natTextoPropostas = texto_propostas.
func natTextoPropostas(an *natAnalise, cfg *CfgFlip, n int) string {
	partes := []string{natCabecalho(an, cfg)}
	cmin := natNivelCfg(cfg.Filtros.ConfiancaMinimaVoz)
	var boas []*natRota
	for _, r := range an.rotas {
		if r.Confianca >= cmin {
			boas = append(boas, r)
		}
	}
	escolhidas := boas[:min(n, len(boas))]
	switch {
	case len(escolhidas) == 0 && len(an.rotas) > 0:
		r := an.rotas[0]
		partes = append(partes, fmt.Sprintf("Nenhuma rota com lucro tem confiança %s ou maior. A melhor de confiança "+
			"%s é esta, com cuidado:", natNivel[cmin], natNivel[r.Confianca]), natRotaFala(1, r))
	case len(escolhidas) == 0:
		partes = append(partes, "Nenhuma rota dá lucro líquido agora depois do gold e da cotação desfavorável.")
		if len(an.armadilhas) > 0 {
			a := an.armadilhas[0]
			partes = append(partes, fmt.Sprintf("A maior margem bruta é %s, %s, mas ela some com o gold de %s por "+
				"Divine investido ou com a cotação.", a.Item, natPctFala(a.MargemBruta), natGoldFala(a.GoldPorDiv)))
		}
	default:
		fora := len(an.rotas) - len(boas)
		t := fmt.Sprintf("%d rotas dão lucro líquido", len(an.rotas))
		if fora > 0 {
			t += fmt.Sprintf(", %d delas com confiança baixa, que deixei de fora", fora)
		}
		if len(escolhidas) > 1 {
			t += fmt.Sprintf(". As %d melhores:", len(escolhidas))
		} else {
			t += ". A melhor:"
		}
		partes = append(partes, t)
		for i, r := range escolhidas {
			partes = append(partes, natRotaFala(i+1, r))
		}
	}
	partes = append(partes, natRodape(cfg))
	return strings.Join(partes, " ")
}

// =============================================================================== HTTP

type natLimite struct{ espera int }

func (e *natLimite) Error() string { return fmt.Sprintf("limite de pedidos; aguarde %d s", e.espera) }

type natSemConexao struct{ msg string }

func (e *natSemConexao) Error() string { return e.msg }

type natSemLiga struct{ msg string }

func (e *natSemLiga) Error() string { return e.msg }

type natOcupado struct{ msg string }

func (e *natOcupado) Error() string { return e.msg }

type natErroHTTP struct {
	host   string
	codigo int
}

func (e *natErroHTTP) Error() string { return fmt.Sprintf("%s respondeu %d", e.host, e.codigo) }

func natEh403(err error) bool {
	var e *natErroHTTP
	return errors.As(err, &e) && e.codigo == 403
}

func natEhLimite(err error) bool {
	var e *natLimite
	return errors.As(err, &e)
}

func natEhSemConexao(err error) bool {
	var e *natSemConexao
	return errors.As(err, &e)
}

// natHTTP: pedidos educados, como o Http do poe2-mercado: User-Agent próprio,
// pausa mínima entre pedidos ao mesmo site, 429/403 viram bloqueio guardado
// (sem repetir), leitura dos cabeçalhos X-Rate-Limit-*, IPv4 primeiro.
type natHTTP struct {
	cli       *http.Client
	mu        sync.Mutex
	ultimo    map[string]float64
	bloqueado map[string]float64 // host -> bloqueado até (epoch s); fica no estado.json
	maxEspera time.Duration
	dormir    func(time.Duration)
}

func natNovoHTTP(bloqueado map[string]float64) *natHTTP {
	dialer := &net.Dialer{Timeout: 10 * time.Second}
	tr := &http.Transport{
		Proxy: http.ProxyFromEnvironment,
		DialContext: func(ctx context.Context, rede, end string) (net.Conn, error) {
			// Há redes com IPv6 quebrado; IPv4 primeiro e, se não der, qualquer um.
			if c, err := dialer.DialContext(ctx, "tcp4", end); err == nil {
				return c, nil
			}
			return dialer.DialContext(ctx, rede, end)
		},
		TLSHandshakeTimeout: 10 * time.Second,
		MaxIdleConnsPerHost: 4,
	}
	if bloqueado == nil {
		bloqueado = map[string]float64{}
	}
	return &natHTTP{cli: &http.Client{Timeout: natTimeout, Transport: tr}, ultimo: map[string]float64{},
		bloqueado: bloqueado, maxEspera: natMaxEspera, dormir: time.Sleep}
}

func (h *natHTTP) pedir(endereco string, pausa float64) ([]byte, error) {
	u, err := url.Parse(endereco)
	if err != nil {
		return nil, err
	}
	host := u.Hostname()
	// Reserva a vez: começa só depois do bloqueio e de `pausa` desde o último pedido ao site.
	h.mu.Lock()
	agoraS := natRelogioNs()
	if b := h.bloqueado[host]; b > agoraS {
		falta := b - agoraS
		if time.Duration(falta*float64(time.Second)) > h.maxEspera {
			h.mu.Unlock()
			return nil, &natLimite{int(falta) + 1}
		}
	}
	inicio := max(agoraS, h.bloqueado[host], h.ultimo[host]+pausa)
	h.ultimo[host] = inicio
	h.mu.Unlock()
	if espera := inicio - agoraS; espera > 0 {
		h.dormir(time.Duration(espera * float64(time.Second)))
	}

	req, err := http.NewRequest(http.MethodGet, endereco, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", natUA)
	req.Header.Set("Accept", "application/json")
	resp, err := h.cli.Do(req)
	if err != nil {
		h.marcar(host)
		return nil, &natSemConexao{fmt.Sprintf("%s: %v", host, natSemURL(err))}
	}
	defer resp.Body.Close()
	corpo, err := io.ReadAll(io.LimitReader(resp.Body, 64<<20))
	h.marcar(host)
	if resp.StatusCode >= 400 {
		switch resp.StatusCode {
		case http.StatusTooManyRequests:
			seg, e := strconv.Atoi(strings.TrimSpace(resp.Header.Get("Retry-After")))
			if e != nil || seg <= 0 {
				seg = 60
			}
			h.bloquear(host, float64(seg))
			return nil, &natLimite{seg}
		case http.StatusForbidden: // Cloudflare / acesso negado: não insiste por 6 h
			h.bloquear(host, 6*3600)
		}
		return nil, &natErroHTTP{host, resp.StatusCode}
	}
	if err != nil {
		return nil, &natSemConexao{fmt.Sprintf("%s: %v", host, natSemURL(err))}
	}
	h.respeitarLimites(host, resp.Header)
	return corpo, nil
}

// natSemURL tira o endereço da mensagem do erro (fica só o motivo).
func natSemURL(err error) error {
	var ue *url.Error
	if errors.As(err, &ue) {
		return ue.Err
	}
	return err
}

func (h *natHTTP) marcar(host string) {
	h.mu.Lock()
	h.ultimo[host] = max(h.ultimo[host], natRelogioNs())
	h.mu.Unlock()
}

func (h *natHTTP) bloquear(host string, seg float64) {
	h.mu.Lock()
	h.bloqueado[host] = max(h.bloqueado[host], natRelogioNs()+seg)
	h.mu.Unlock()
}

// Ex.: x-rate-limit-ip: 5:15:60,10:90:300  /  x-rate-limit-ip-state: 1:15:0,1:90:0
func (h *natHTTP) respeitarLimites(host string, cab http.Header) {
	for _, regra := range strings.Split(strings.ToLower(cab.Get("X-Rate-Limit-Rules")), ",") {
		regra = strings.TrimSpace(regra)
		if regra == "" {
			continue
		}
		lim := strings.Split(cab.Get("X-Rate-Limit-"+regra), ",")
		est := strings.Split(cab.Get("X-Rate-Limit-"+regra+"-State"), ",")
		for i := 0; i < len(lim) && i < len(est); i++ {
			l, okL := natTresInts(lim[i])
			s, okS := natTresInts(est[i])
			if !okL || !okS {
				continue
			}
			mx, per, cur, bloqueio := l[0], l[1], s[0], s[2]
			if bloqueio > 0 {
				h.bloquear(host, float64(bloqueio))
			} else if cur >= mx-max(2, mx/4) { // deixa folga
				h.bloquear(host, float64(per))
			}
		}
	}
}

func natTresInts(s string) ([3]int, bool) {
	var out [3]int
	p := strings.Split(strings.TrimSpace(s), ":")
	if len(p) != 3 {
		return out, false
	}
	for i, x := range p {
		v, err := strconv.Atoi(x)
		if err != nil {
			return out, false
		}
		out[i] = v
	}
	return out, true
}

// =============================================================================== coleta

type natEstado struct {
	BloqueadoAte map[string]float64 `json:"bloqueado_ate"`
}

func natLerEstado(caminho string) natEstado {
	var e natEstado
	if b, err := os.ReadFile(caminho); err == nil {
		_ = json.Unmarshal(b, &e)
	}
	if e.BloqueadoAte == nil {
		e.BloqueadoAte = map[string]float64{}
	}
	return e
}

func natURL(liga, rota string, q ...string) string {
	partes := []string{"league=" + url.QueryEscape(liga)}
	for i := 0; i+1 < len(q); i += 2 {
		partes = append(partes, q[i]+"="+url.QueryEscape(q[i+1]))
	}
	return natNinja + "/poe2/api/economy/exchange/current/" + rota + "?" + strings.Join(partes, "&")
}

type natRates struct {
	Rates map[string]any `json:"rates"`
}

type natDetalhes struct {
	Core  *natRates `json:"core"`
	Pairs []struct {
		ID      string   `json:"id"`
		Rate    *float64 `json:"rate"`
		Vol     *float64 `json:"volumePrimaryValue"`
		History []struct {
			Timestamp string   `json:"timestamp"`
			Rate      *float64 `json:"rate"`
			Vol       *float64 `json:"volumePrimaryValue"`
		} `json:"history"`
	} `json:"pairs"`
}

type natOverview struct {
	Core  *natRates `json:"core"`
	Items []struct {
		ID        string `json:"id"`
		Name      string `json:"name"`
		DetailsID string `json:"detailsId"`
	} `json:"items"`
	Lines []struct {
		ID           string   `json:"id"`
		PrimaryValue *float64 `json:"primaryValue"`
		Vol          *float64 `json:"volumePrimaryValue"`
		Sparkline    *struct {
			TotalChange *float64 `json:"totalChange"`
		} `json:"sparkline"`
	} `json:"lines"`
}

func (r *natRates) mapa() map[string]any {
	if r == nil || r.Rates == nil {
		return map[string]any{}
	}
	return r.Rates
}

func natDecodificar(corpo []byte, v any) error {
	if err := json.Unmarshal(corpo, v); err != nil {
		return fmt.Errorf("resposta inválida do poe.ninja (%v)", err)
	}
	return nil
}

// natPares = _pares: só os pares em Divine, Chaos e Exalted, na ordem do poe.ninja.
func natPares(j *natDetalhes) natOrd[natPar] {
	var out natOrd[natPar]
	for _, p := range j.Pairs {
		if !natEhBase(p.ID) {
			continue
		}
		hist := make([]natHist, 0, len(p.History))
		for _, h := range p.History {
			dia := h.Timestamp
			if len(dia) > 10 {
				dia = dia[:10]
			}
			hist = append(hist, natHist{Dia: dia, Rate: h.Rate, Vol: h.Vol})
		}
		out.set(p.ID, natPar{Rate: p.Rate, Vol: p.Vol, Hist: hist})
	}
	return out
}

// natDetectarLiga: porte do detectar_liga do poe2-mercado, só com o index-state
// do poe.ninja (sem a lista de ligas do trade da GGG).
func natDetectarLiga(h *natHTTP, cfg *CfgFlip) (string, error) {
	corpo, err := h.pedir(natNinja+"/poe2/api/data/index-state", 1)
	if err != nil {
		return "", err
	}
	var st struct {
		EconomyLeagues []struct {
			Name     string `json:"name"`
			Hardcore bool   `json:"hardcore"`
			Indexed  bool   `json:"indexed"`
		} `json:"economyLeagues"`
	}
	if err := natDecodificar(corpo, &st); err != nil {
		return "", err
	}
	if cfg.Liga != "" && cfg.Liga != "auto" {
		for _, l := range st.EconomyLeagues {
			if l.Name == cfg.Liga {
				return l.Name, nil
			}
		}
		return "", &natSemLiga{fmt.Sprintf("a liga %q não aparece no poe.ninja", cfg.Liga)}
	}
	for _, l := range st.EconomyLeagues {
		if !l.Indexed || l.Name == "Standard" || l.Name == "Hardcore" {
			continue
		}
		if l.Hardcore && !cfg.IncluirHardcore {
			continue
		}
		return l.Name, nil
	}
	return "", &natSemLiga{"nenhuma liga de desafio ativa (só Standard/Hardcore)"}
}

type natAlvo struct {
	cat, id, det, nome string
	pv, vol, var7d     *float64
}

// natTravar: trava simples em arquivo (uma coleta por vez entre programas que usam a mesma pasta).
func natTravar(pasta string) (func(), error) {
	caminho := filepath.Join(pasta, "coleta.lock")
	t0 := time.Now()
	for {
		f, err := os.OpenFile(caminho, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
		if err == nil {
			fmt.Fprintf(f, "%d\n", os.Getpid())
			f.Close()
			return func() { os.Remove(caminho) }, nil
		}
		if !os.IsExist(err) {
			return nil, fmt.Errorf("não consegui criar a trava de coleta (%v)", err)
		}
		if st, e := os.Stat(caminho); e == nil && time.Since(st.ModTime()) > natTravaVelha {
			os.Remove(caminho) // sobrou de um programa que morreu no meio
			continue
		}
		if time.Since(t0) > 150*time.Second {
			return nil, &natOcupado{"outra coleta está em andamento"}
		}
		time.Sleep(3 * time.Second)
	}
}

// natColetar = coletar: cache de cache_min; senão coleta nova com trava.
func natColetar(o *OpcoesNativa, cfg *CfgFlip, prog func(string)) (*natColeta, string, error) {
	arquivo := filepath.Join(o.Pasta, "coleta.json")
	cache := natLerColeta(arquivo)
	if cache != nil && !o.Forcar && natRelogioNs()-cache.Ts < cfg.Coleta.CacheMin*60 {
		return cache, "cache", nil
	}
	natColetaMu.Lock()
	defer natColetaMu.Unlock()
	if err := os.MkdirAll(o.Pasta, 0o755); err != nil {
		return nil, "", fmt.Errorf("não consegui criar a pasta de dados %s (%v)", o.Pasta, err)
	}
	soltar, err := natTravar(o.Pasta)
	if err != nil {
		return nil, "", err
	}
	defer soltar()
	if !o.Forcar { // outra chamada pode ter acabado de coletar enquanto esta esperava
		if c := natLerColeta(arquivo); c != nil && natRelogioNs()-c.Ts < cfg.Coleta.CacheMin*60 {
			return c, "cache", nil
		}
	}
	arqEstado := filepath.Join(o.Pasta, "estado.json")
	estado := natLerEstado(arqEstado)
	h := natNovoHTTP(estado.BloqueadoAte)
	defer func() {
		h.mu.Lock()
		agoraS := natRelogioNs()
		for k, v := range h.bloqueado {
			if v <= agoraS {
				delete(h.bloqueado, k)
			}
		}
		_ = natGravarJSON(arqEstado, natEstado{BloqueadoAte: h.bloqueado})
		h.mu.Unlock()
	}()
	c, err := natColetarRede(o.Pasta, cfg, h, cache, o.Forcar, prog)
	if err != nil {
		return nil, "", err
	}
	return c, "nova", nil
}

// natColetarRede = _coletar (sem o histórico do poe2-mercado: baixa sempre os overviews).
func natColetarRede(pasta string, cfg *CfgFlip, h *natHTTP, anterior *natColeta, forcar bool, prog func(string)) (*natColeta, error) {
	prog("Procurando a liga atual no poe.ninja")
	liga, err := natDetectarLiga(h, cfg)
	if err != nil {
		return nil, err
	}
	vmin := cfg.Filtros.VolumeItem
	arqIDs := filepath.Join(pasta, "details_ids.json")
	ids := map[string]map[string]string{}
	if b, err := os.ReadFile(arqIDs); err == nil {
		_ = json.Unmarshal(b, &ids)
	}
	var alvos []natAlvo
	core := map[string]any{}
	falhas := []string{}
	cats := cfg.Coleta.Categorias
	for i, cat := range cats {
		prog(fmt.Sprintf("Liga %s: baixando a lista de %s (%d de %d)", liga, cat, i+1, len(cats)))
		corpo, err := h.pedir(natURL(liga, "overview", "type", cat), natNinjaPausaS)
		var j natOverview
		if err == nil {
			err = natDecodificar(corpo, &j)
		}
		if err != nil {
			if natEhSemConexao(err) {
				return nil, err
			}
			falhas = append(falhas, fmt.Sprintf("overview %s: %v", cat, err))
			if natEhLimite(err) || natEh403(err) {
				break
			}
			continue
		}
		if cat == "Currency" {
			core = j.Core.mapa()
		}
		mapa := ids[cat]
		if mapa == nil {
			mapa = map[string]string{}
			ids[cat] = mapa
		}
		nomes := map[string]string{}
		for _, it := range j.Items {
			nomes[it.ID] = it.Name
			det := it.DetailsID
			if det == "" {
				det = it.ID
			}
			mapa[it.ID] = det
		}
		var linhas natOrd[natAlvo]
		for _, l := range j.Lines {
			nome := nomes[l.ID]
			if nome == "" {
				nome = l.ID
			}
			a := natAlvo{cat: cat, id: l.ID, nome: nome, pv: l.PrimaryValue, vol: l.Vol}
			if l.Sparkline != nil {
				a.var7d = l.Sparkline.TotalChange
			}
			linhas.set(l.ID, a)
		}
		for _, iid := range linhas.chaves {
			a := linhas.m[iid]
			if natOu(a.vol, 0) >= vmin && !(cat == "Currency" && natEhBase(iid)) {
				a.det = mapa[iid]
				if a.det == "" {
					a.det = iid
				}
				alvos = append(alvos, a)
			}
		}
	}
	if err := natGravarJSON(arqIDs, ids); err != nil {
		log.Printf("não gravei %s: %v", arqIDs, err)
	}

	// Cotações base pelos pares diretos: Divine/Chaos e Divine/Exalted (details do Divine) e Chaos/Exalted.
	prog("Baixando as cotações Divine, Chaos e Exalted")
	cur := ids["Currency"]
	idDe := func(id, padrao string) string {
		if v, ok := cur[id]; ok && v != "" {
			return v
		}
		return padrao
	}
	var jd, jc natDetalhes
	corpo, err := h.pedir(natURL(liga, "details", "type", "Currency", "id", idDe("divine", "divine-orb")), 1)
	if err == nil {
		err = natDecodificar(corpo, &jd)
	}
	if err != nil {
		return nil, err
	}
	pd := natPares(&jd)
	corpo, err = h.pedir(natURL(liga, "details", "type", "Currency", "id", idDe("chaos", "chaos-orb")), 1)
	if err == nil {
		err = natDecodificar(corpo, &jc)
	}
	if err != nil {
		return nil, err
	}
	pc := natPares(&jc)
	var base natBaseColeta
	if p, ok := pd.get("chaos"); ok {
		base.DC = &p
	}
	if p, ok := pd.get("exalted"); ok {
		base.DEx = &p
	}
	if p, ok := pc.get("exalted"); ok {
		base.CEx = &p
	}
	if base.DC == nil || base.DEx == nil || !natVerdade(base.DC.Rate) || !natVerdade(base.DEx.Rate) {
		return nil, errors.New("o poe.ninja não devolveu os pares Divine/Chaos e Divine/Exalted")
	}
	if len(core) == 0 {
		core = jd.Core.mapa()
	}

	// Details de cada item: no máximo `paralelo` ao mesmo tempo; reaproveita o que for recente; para se o site pedir.
	if natMaxAlvos > 0 && len(alvos) > natMaxAlvos {
		alvos = alvos[:natMaxAlvos]
	}
	var velhos natOrd[*natItem]
	if anterior != nil && anterior.Liga == liga {
		velhos = anterior.Itens
	}
	limiteIdade := cfg.Coleta.CacheMin * 60
	if forcar {
		limiteIdade = 0
	}
	resultado := make([]*natItem, len(alvos))
	var parar atomic.Bool
	var muFalhas sync.Mutex
	var feitos atomic.Int64
	divDe := map[string]float64{"divine": 1, "chaos": *base.DC.Rate, "exalted": *base.DEx.Rate}
	fila := make(chan int)
	var wg sync.WaitGroup
	for w := 0; w < cfg.Coleta.Paralelo; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for idx := range fila {
				a := alvos[idx]
				chave := a.cat + ":" + a.id
				if v, ok := velhos.get(chave); ok && v != nil && natRelogioNs()-v.Ts < limiteIdade {
					resultado[idx] = v
					continue
				}
				if parar.Load() {
					continue
				}
				corpo, err := h.pedir(natURL(liga, "details", "type", a.cat, "id", a.det), cfg.Coleta.PausaS)
				var j natDetalhes
				if err == nil {
					err = natDecodificar(corpo, &j)
				}
				if err != nil {
					muFalhas.Lock()
					falhas = append(falhas, fmt.Sprintf("details %s: %v", a.nome, err))
					muFalhas.Unlock()
					var eh *natErroHTTP
					if natEhLimite(err) || natEhSemConexao(err) || (errors.As(err, &eh) && (eh.codigo == 403 || eh.codigo == 429)) {
						parar.Store(true)
					}
					continue
				}
				it := &natItem{Cat: a.cat, ID: a.id, Nome: a.nome, Pv: a.pv, Vol: a.vol, Var7d: a.var7d,
					Pares: natPares(&j), Ts: natRelogioNs()}
				// Sanidade: o valor do par em Divine tem que ficar perto do primaryValue (descarta par invertido).
				for _, moeda := range it.Pares.chaves {
					p := it.Pares.m[moeda]
					if natVerdade(p.Rate) && natVerdade(a.pv) {
						razao := *p.Rate / divDe[moeda] / *a.pv
						ok := 1.0/3 <= razao && razao <= 3
						p.Ok = &ok
						it.Pares.m[moeda] = p
					}
				}
				resultado[idx] = it
				if n := feitos.Add(1); n%10 == 0 {
					prog(fmt.Sprintf("Detalhes dos itens: %d de %d", n, len(alvos)))
				}
			}
		}()
	}
	if len(alvos) > 0 {
		prog(fmt.Sprintf("Baixando os detalhes de %d itens", len(alvos)))
	}
	for i := range alvos {
		fila <- i
	}
	close(fila)
	wg.Wait()

	var itens natOrd[*natItem]
	for i, it := range resultado {
		if it != nil {
			itens.set(alvos[i].cat+":"+alvos[i].id, it)
		}
	}
	parcial := parar.Load()
	if parcial { // completa com o que tinha antes, marcado
		for _, k := range velhos.chaves {
			if _, tem := itens.get(k); !tem && velhos.m[k] != nil {
				v := *velhos.m[k]
				v.Antigo = true
				itens.set(k, &v)
			}
		}
	}
	if len(falhas) > 20 {
		falhas = falhas[:20]
	}
	c := &natColeta{Liga: liga, Ts: natRelogioNs(), Core: core, Base: base, Itens: itens, Falhas: falhas,
		Parcial: parcial, CategoriasDoMercado: []string{}, Alvos: len(alvos)}
	if err := natGravarJSON(filepath.Join(pasta, "coleta.json"), c); err != nil {
		return nil, fmt.Errorf("não consegui gravar a coleta (%v)", err)
	}
	return c, nil
}

// =============================================================================== entrada

func natErroFala(err error) string {
	var lim *natLimite
	var sc *natSemConexao
	var eh *natErroHTTP
	switch {
	case errors.As(err, &lim):
		return fmt.Sprintf("o poe.ninja pediu para esperar (%d s)", lim.espera)
	case errors.As(err, &sc):
		return "sem conexão com o poe.ninja (" + sc.msg + ")"
	case errors.As(err, &eh) && eh.codigo == 403:
		return "o poe.ninja recusou o acesso (403); tento de novo daqui a algumas horas"
	}
	return err.Error()
}

// flipNativo devolve o mesmo objeto que `poe2-flip --propostas N --json`.
func flipNativo(o OpcoesNativa) (map[string]any, error) {
	prog := func(string) {}
	if o.Progresso != nil {
		var mu sync.Mutex
		prog = func(s string) { mu.Lock(); defer mu.Unlock(); o.Progresso(s) }
	}
	if o.Pasta == "" {
		return nil, errors.New("a pasta de dados não foi informada")
	}
	cfg := o.Cfg
	natTravasCfg(&cfg)
	arquivo := filepath.Join(o.Pasta, "coleta.json")
	var cache *natColeta
	origem := "cache"
	if o.SoCache {
		if cache = natLerColeta(arquivo); cache == nil {
			return nil, errors.New("ainda não há coleta guardada; atualize com internet para baixar os preços do poe.ninja")
		}
	} else {
		c, org, err := natColetar(&o, &cfg, prog)
		if err != nil {
			var semLiga *natSemLiga
			cache = natLerColeta(arquivo)
			if cache == nil || errors.As(err, &semLiga) {
				return nil, fmt.Errorf("não consegui coletar agora: %s", natErroFala(err))
			}
			log.Printf("coleta falhou (%v); usando a coleta guardada", err)
			prog("usando a coleta guardada: " + natErroFala(err))
		} else {
			cache, origem = c, org
		}
	}
	an, err := natAnalisar(cache, &cfg)
	if err != nil {
		return nil, err
	}
	n := o.Propostas
	if n <= 0 {
		n = 3
	}
	lista := make([]any, 0, min(max(n, 10), len(an.rotas)))
	for _, r := range an.rotas[:min(max(n, 10), len(an.rotas))] {
		lista = append(lista, r.mapa())
	}
	var tri any
	if an.triangulo != nil {
		tri = an.triangulo.mapa()
	}
	out := map[string]any{
		"texto":        natTextoPropostas(an, &cfg, n),
		"liga":         an.liga,
		"data":         natHoraLocal(an.ts).Format("2006-01-02T15:04"),
		"fonte":        natFonte,
		"origem":       origem,
		"nota":         nil,
		"furo_cotacao": natAny(an.base.furo),
		"triangulo":    tri,
		"rotas":        lista,
	}
	// Ida e volta pelo JSON: os tipos ficam iguais aos de decodificar a saída do
	// poe2-flip (map[string]any, []any, float64, string, nil).
	b, err := json.Marshal(out)
	if err != nil {
		return nil, fmt.Errorf("erro ao montar o resultado (%v)", err)
	}
	var norm map[string]any
	if err := json.Unmarshal(b, &norm); err != nil {
		return nil, err
	}
	return norm, nil
}
