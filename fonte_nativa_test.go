package main

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// Casos do autoteste() do poe2-flip (hand-off de 19/12/2026), sem internet.
func TestNatCalcularRota(t *testing.T) {
	conf := func(nome string, obtido, esperado, tol float64) {
		t.Helper()
		if math.Abs(obtido-esperado) > tol*math.Max(1, math.Abs(esperado)) {
			t.Errorf("%s: %.6g (esperado %.6g)", nome, obtido, esperado)
		}
	}
	tg := map[string]float64{"divine": 800, "chaos": 160, "exalted": 120}
	taxas := map[string]float64{"divine": 1.0, "chaos": 21.97, "exalted": 309.8}

	r := natCalcularRota(14.96, "chaos", 0.8373, "divine", taxas, tg, false)
	conf("valorDiv (Perfect Jeweller's no par Chaos)", r.ValorCompraDiv, 14.96/21.97, 1e-3)
	conf("itens por 1 Divine", r.ItensPorDiv, 21.97/14.96, 1e-3)
	conf("margem (venda a 0,8373 div)", r.Margem, 0.8373/(14.96/21.97)-1, 1e-3)
	conf("gold do ciclo (fórmula I10)", r.GoldPorDiv, 160*21.97+800*(21.97/14.96)*0.8373, 1e-3)
	if r.GoldPorDivLucro == nil {
		t.Fatal("gold_por_div_lucro deveria existir com margem positiva")
	}
	conf("gold por 1 Divine de lucro (J = I/F)", *r.GoldPorDivLucro, r.GoldPorDiv/r.Margem, 1e-3)

	r2 := natCalcularRota(0.70, "divine", 230.0, "exalted", taxas, tg, false)
	conf("gold comprando em Divine e vendendo por Exalted", r2.GoldPorDiv, 120*(1/0.70)*230.0, 1e-3)
	conf("margem Divine -> Exalted", r2.Margem, (230.0/309.8)/0.70-1, 1e-3)
	if r4 := natCalcularRota(1.0, "divine", 200.0, "exalted", taxas, tg, false); r4.GoldPorDivLucro != nil {
		t.Errorf("margem negativa não tem gold por lucro (veio %v)", *r4.GoldPorDivLucro)
	}

	// fechar_ciclo_em_divine soma o gold de voltar para Divine.
	r3 := natCalcularRota(14.96, "chaos", 230.0, "exalted", taxas, tg, true)
	conf("fechar ciclo", r3.GoldPorDiv, 160*21.97+120*(21.97/14.96)*230.0+800*(1+r3.Margem), 1e-9)

	arv, furo := natArvoresCotacao(21.97, 309.8, natPtr(15.36))
	conf("Exalted por Divine via Chaos", arv[1].t["exalted"], 337.46, 1e-3)
	if furo == nil || *furo < 0.085 || *furo > 0.095 {
		t.Fatalf("furo de ~9%% como no hand-off: %v", furo)
	}
	conf("furo do triângulo", *furo, 21.97*15.36/309.8-1, 1e-3)

	cfg := padraoCfgFlip()
	cfg.TaxaGold, cfg.Farm = tg, CfgFlipFarm{GoldPorHora: 200000, DivinePorHora: 1.0}
	_, _, pior, m, _ := natAvaliarPar(14.96, "chaos", 230.0, "exalted", arv, &cfg)
	conf("Chaos -> Exalted na pior cotação = razão direta", 1+m, (230.0/14.96)/15.36, 1e-3)
	if pior != "via Chaos" { // a árvore via Chaos usa o par Chaos/Exalted direto
		t.Errorf("pior cotação esperada 'via Chaos', veio %q", pior)
	}

	ref := natCotacaoReferencia(21.97, 309.8, natPtr(15.36), 1000, 1000, 1000)
	conf("referência: Exalted por Divine", ref["exalted"], 309.8*math.Pow(1+*furo, 1.0/3), 1e-3)
	conf("referência: Chaos por Divine", ref["chaos"], 21.97/math.Pow(1+*furo, 1.0/3), 1e-3)
}

func TestNatNum(t *testing.T) {
	casos := []struct {
		x     float64
		casas int
		quer  string
	}{
		{1234567.4, -1, "1.234.567"}, {-1500, -1, "-1.500"}, {150.4, -1, "150"}, {22.48, -1, "22,5"},
		{2.5, -1, "2,5"}, {0.0123, -1, "0,012"}, {0.001234, -1, "0,001234"}, {2.0, 2, "2"}, {5.25, 1, "5,2"},
	}
	for _, c := range casos {
		if got := natNum(c.x, c.casas); got != c.quer {
			t.Errorf("natNum(%v, %d) = %q, quer %q", c.x, c.casas, got, c.quer)
		}
	}
	if got := natPctFala(0.075); got != "7,5 por cento" {
		t.Errorf("natPctFala = %q", got)
	}
}

func TestCarregarCfgFlip(t *testing.T) {
	dir := t.TempDir()
	arq := filepath.Join(dir, "c.yaml")
	os.WriteFile(arq, []byte("taxa_gold:\n  chaos: 200\npedido:\n  capital_divine: 50\ncoleta:\n  paralelo: 9\n  pausa_s: 0.01\n  categorias: [Currency]\n"), 0o644)
	c := carregarCfgFlip(arq)
	if c.TaxaGold["chaos"] != 200 || c.TaxaGold["divine"] != 800 || c.TaxaGold["exalted"] != 120 {
		t.Errorf("taxa_gold mesclada errada: %v", c.TaxaGold)
	}
	if c.Pedido.CapitalDivine == nil || *c.Pedido.CapitalDivine != 50 || c.Pedido.FracaoVolume != 0.05 {
		t.Errorf("pedido errado: %+v", c.Pedido)
	}
	if c.Coleta.Paralelo != 4 || c.Coleta.PausaS != 0.2 || len(c.Coleta.Categorias) != 1 || c.Coleta.CacheMin != 60 {
		t.Errorf("travas da coleta erradas: %+v", c.Coleta)
	}
	os.WriteFile(arq, []byte("farm: [quebrado\n"), 0o644)
	if c := carregarCfgFlip(arq); c.Farm.GoldPorHora != 200000 || len(c.Coleta.Categorias) != 15 {
		t.Errorf("config quebrada deveria voltar aos padrões: %+v", c)
	}
}

// Compara a análise em Go com a do poe2-flip sobre a MESMA coleta.json (sem internet).
func TestNatEquivalenciaPython(t *testing.T) {
	casa, _ := os.UserHomeDir()
	origem := filepath.Join(casa, ".local/share/poe2-flip/coleta.json")
	dados, err := os.ReadFile(origem)
	if err != nil {
		t.Skipf("sem %s", origem)
	}
	flip, err := exec.LookPath("poe2-flip")
	if err != nil {
		if p := filepath.Join(casa, ".local/bin/poe2-flip"); natExiste(p) {
			flip = p
		} else {
			t.Skip("sem o comando poe2-flip")
		}
	}
	// Cópia numa pasta temporária: os dois leem exatamente o mesmo arquivo, e nada toca a pasta do Nate.
	pasta := t.TempDir()
	if err := os.WriteFile(filepath.Join(pasta, "coleta.json"), dados, 0o644); err != nil {
		t.Fatal(err)
	}
	real := filepath.Join(casa, ".config/quasar/poe2-flip.yaml")
	variantes := []struct {
		nome, yaml string
		n          int
	}{
		{"config real", "", 200},
		{"config real, 3 propostas", "", 3},
		{"capital e fechar ciclo", "fechar_ciclo_em_divine: true\npedido: {fracao_volume: 0.1, capital_divine: 5}\n" +
			"farm: {gold_por_hora: 150000, divine_por_hora: 2.5}\n", 200},
		{"filtros soltos e voz alta", "filtros: {volume_item: 0, volume_par: 0, margem_minima_pct: 0.5, " +
			"confianca_minima_voz: alta}\nconfianca: {alta: 1000, media: 50}\nhistoria: {dias: 4, tolerancia_cotacao_pct: 20}\n", 15},
		{"taxas diferentes e nada passa", "taxa_gold: {divine: 5000, exalted: 900}\nfiltros: {margem_minima_pct: 40}\n", 5},
	}
	for _, v := range variantes {
		t.Run(v.nome, func(t *testing.T) {
			cfgArq := real
			if v.yaml != "" {
				cfgArq = filepath.Join(t.TempDir(), "poe2-flip.yaml")
				if err := os.WriteFile(cfgArq, []byte(v.yaml), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			natCompararComPython(t, flip, pasta, cfgArq, v.n)
		})
	}
}

func natCompararComPython(t *testing.T, flip, pasta, cfgArq string, n int) {
	cmd := exec.Command(flip, "--propostas", fmt.Sprint(n), "--json", "--cache", "--sem-nota")
	cmd.Env = append(os.Environ(), "POE2_FLIP_DADOS="+pasta, "POE2_FLIP_CONFIG="+cfgArq)
	saida, err := cmd.Output()
	if err != nil {
		t.Fatalf("poe2-flip falhou: %v\n%s", err, saida)
	}
	var py map[string]any
	if err := json.Unmarshal(saida, &py); err != nil {
		t.Fatalf("saída do poe2-flip: %v", err)
	}

	gol, err := flipNativo(OpcoesNativa{Pasta: pasta, Cfg: carregarCfgFlip(cfgArq), SoCache: true, Propostas: n})
	if err != nil {
		t.Fatal(err)
	}
	if !natExiste(filepath.Join(pasta, "coleta.json")) || natExiste(filepath.Join(pasta, "estado.json")) {
		t.Error("com SoCache não deveria gravar nada")
	}

	rp, _ := py["rotas"].([]any)
	rg, _ := gol["rotas"].([]any)
	t.Logf("rotas: python %d, go %d", len(rp), len(rg))
	for i := 0; i < min(len(rp), len(rg)); i++ {
		a, b := rp[i].(map[string]any), rg[i].(map[string]any)
		if a["id"] != b["id"] || a["comprar_em"] != b["comprar_em"] || a["vender_em"] != b["vender_em"] {
			t.Errorf("rota %d: python %v %v->%v, go %v %v->%v", i, a["id"], a["comprar_em"], a["vender_em"],
				b["id"], b["comprar_em"], b["vender_em"])
		}
	}
	textoPy, textoGo := py["texto"], gol["texto"]
	delete(py, "texto")
	delete(gol, "texto")
	var difs []string
	natComparar("", py, gol, &difs)
	for i, d := range difs {
		if i >= 30 {
			t.Errorf("... e mais %d diferenças", len(difs)-30)
			break
		}
		t.Error(d)
	}
	if textoPy != textoGo {
		a, b := fmt.Sprint(textoPy), fmt.Sprint(textoGo)
		i := 0
		for i < len(a) && i < len(b) && a[i] == b[i] {
			i++
		}
		t.Errorf("texto difere a partir do byte %d:\npython: …%s\ngo:     …%s", i, natTrecho(a, i), natTrecho(b, i))
	} else {
		t.Logf("texto idêntico (%d bytes)", len(fmt.Sprint(textoGo)))
	}
}

func natTrecho(s string, i int) string {
	ini := max(0, i-60)
	return s[ini:min(len(s), i+80)]
}

func natExiste(p string) bool { _, err := os.Stat(p); return err == nil }

func natComparar(caminho string, a, b any, difs *[]string) {
	switch x := a.(type) {
	case map[string]any:
		y, ok := b.(map[string]any)
		if !ok {
			*difs = append(*difs, fmt.Sprintf("%s: tipo python objeto, go %T", caminho, b))
			return
		}
		for k := range x {
			if _, tem := y[k]; !tem {
				*difs = append(*difs, fmt.Sprintf("%s.%s: falta no go", caminho, k))
			}
		}
		for k := range y {
			if _, tem := x[k]; !tem {
				*difs = append(*difs, fmt.Sprintf("%s.%s: sobra no go", caminho, k))
			}
		}
		for k, v := range x {
			if w, tem := y[k]; tem {
				natComparar(caminho+"."+k, v, w, difs)
			}
		}
	case []any:
		y, ok := b.([]any)
		if !ok || len(x) != len(y) {
			*difs = append(*difs, fmt.Sprintf("%s: lista python %d itens, go %v", caminho, len(x), b))
			return
		}
		for i := range x {
			natComparar(fmt.Sprintf("%s[%d]", caminho, i), x[i], y[i], difs)
		}
	case float64:
		y, ok := b.(float64)
		if !ok || math.Abs(x-y) > 1e-9*math.Max(math.Abs(x), math.Abs(y)) {
			*difs = append(*difs, fmt.Sprintf("%s: python %v, go %v", caminho, x, b))
		}
	default:
		if a != b {
			*difs = append(*difs, fmt.Sprintf("%s: python %#v, go %#v", caminho, a, b))
		}
	}
}

// Coleta real pequena (rede): só roda com POE2_FLIP_TESTE_REDE=1, numa pasta temporária,
// só Currency e no máximo 8 itens. Uma vez; se der 429/403 o erro aparece e para.
func TestNatColetaRede(t *testing.T) {
	if os.Getenv("POE2_FLIP_TESTE_REDE") != "1" {
		t.Skip("defina POE2_FLIP_TESTE_REDE=1 para a coleta real pequena")
	}
	pasta := t.TempDir()
	if d := os.Getenv("POE2_FLIP_TESTE_PASTA"); d != "" {
		pasta = d
	}
	cfg := padraoCfgFlip()
	cfg.Coleta.Categorias = []string{"Currency"}
	natTravasCfg(&cfg)
	natMaxAlvos = 8
	defer func() { natMaxAlvos = 0 }()
	res, err := flipNativo(OpcoesNativa{Pasta: pasta, Cfg: cfg, Forcar: true, Propostas: 5,
		Progresso: func(s string) { t.Log("progresso:", s) }})
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("liga %v, data %v, origem %v, furo %v, rotas %d", res["liga"], res["data"], res["origem"],
		res["furo_cotacao"], len(res["rotas"].([]any)))
	if res["origem"] != "nova" {
		t.Errorf("origem %v, esperava nova", res["origem"])
	}
	c := natLerColeta(filepath.Join(pasta, "coleta.json"))
	if c == nil || c.Base.DC == nil || c.Itens.tamanho() == 0 {
		t.Fatalf("coleta.json incompleto: %+v", c)
	}
	t.Logf("coleta.json: %d itens, alvos %d, falhas %v, parcial %v, d_c %v", c.Itens.tamanho(), c.Alvos,
		c.Falhas, c.Parcial, *c.Base.DC.Rate)
	// Segunda chamada sem forçar: tem que vir do cache, sem rede.
	res2, err := flipNativo(OpcoesNativa{Pasta: pasta, Cfg: cfg, Propostas: 5})
	if err != nil || res2["origem"] != "cache" {
		t.Errorf("segunda chamada: origem %v, erro %v", res2["origem"], err)
	}
}
