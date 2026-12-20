package main

// Configuração do flipping: espelha o PADRAO e o carregar_config do poe2-flip
// (~/.local/bin/poe2-flip). O arquivo é o mesmo poe2-flip.yaml; chaves que não
// existem aqui (relatorio, comentários) são ignoradas.

import (
	"log"
	"os"

	"gopkg.in/yaml.v3"
)

type CfgFlipFarm struct {
	GoldPorHora   float64 `yaml:"gold_por_hora" json:"gold_por_hora"`
	DivinePorHora float64 `yaml:"divine_por_hora" json:"divine_por_hora"`
}

type CfgFlipFiltros struct {
	VolumeItem         float64 `yaml:"volume_item" json:"volume_item"`
	VolumePar          float64 `yaml:"volume_par" json:"volume_par"`
	MargemMinimaPct    float64 `yaml:"margem_minima_pct" json:"margem_minima_pct"`
	ConfiancaMinimaVoz string  `yaml:"confianca_minima_voz" json:"confianca_minima_voz"`
}

type CfgFlipPedido struct {
	FracaoVolume  float64  `yaml:"fracao_volume" json:"fracao_volume"`
	CapitalDivine *float64 `yaml:"capital_divine" json:"capital_divine"` // nil = sem teto
}

type CfgFlipConfianca struct {
	Alta  float64 `yaml:"alta" json:"alta"`
	Media float64 `yaml:"media" json:"media"`
}

type CfgFlipHistoria struct {
	Dias                 int     `yaml:"dias" json:"dias"`
	ToleranciaCotacaoPct float64 `yaml:"tolerancia_cotacao_pct" json:"tolerancia_cotacao_pct"`
}

type CfgFlipColeta struct {
	CacheMin   float64  `yaml:"cache_min" json:"cache_min"`
	Paralelo   int      `yaml:"paralelo" json:"paralelo"`
	PausaS     float64  `yaml:"pausa_s" json:"pausa_s"`
	Categorias []string `yaml:"categorias" json:"categorias"`
}

type CfgFlip struct {
	Farm                CfgFlipFarm        `yaml:"farm" json:"farm"`
	TaxaGold            map[string]float64 `yaml:"taxa_gold" json:"taxa_gold"`
	FecharCicloEmDivine bool               `yaml:"fechar_ciclo_em_divine" json:"fechar_ciclo_em_divine"`
	Filtros             CfgFlipFiltros     `yaml:"filtros" json:"filtros"`
	Pedido              CfgFlipPedido      `yaml:"pedido" json:"pedido"`
	Confianca           CfgFlipConfianca   `yaml:"confianca" json:"confianca"`
	Historia            CfgFlipHistoria    `yaml:"historia" json:"historia"`
	Coleta              CfgFlipColeta      `yaml:"coleta" json:"coleta"`

	// Fora do PADRAO do poe2-flip (no Linux a liga vem do poe2-mercado.yaml):
	// "auto" (ou vazio) = primeira liga de desafio indexada no poe.ninja.
	Liga            string `yaml:"liga" json:"liga"`
	IncluirHardcore bool   `yaml:"incluir_hardcore" json:"incluir_hardcore"`
}

func padraoCfgFlip() CfgFlip {
	return CfgFlip{
		Farm:     CfgFlipFarm{GoldPorHora: 200000, DivinePorHora: 1.0},
		TaxaGold: map[string]float64{"divine": 800, "chaos": 160, "exalted": 120},
		Filtros: CfgFlipFiltros{VolumeItem: 20, VolumePar: 50, MargemMinimaPct: 2,
			ConfiancaMinimaVoz: "média"},
		Pedido:    CfgFlipPedido{FracaoVolume: 0.05, CapitalDivine: nil},
		Confianca: CfgFlipConfianca{Alta: 300, Media: 100},
		Historia:  CfgFlipHistoria{Dias: 7, ToleranciaCotacaoPct: 3},
		Coleta: CfgFlipColeta{CacheMin: 60, Paralelo: 4, PausaS: 0.3,
			Categorias: []string{"Currency", "Fragments", "Abyss", "Breach", "Delirium", "Essences", "Expedition",
				"Forgemarks", "Idols", "LineageSupportGems", "Ritual", "Runes", "SoulCores", "UncutGems", "Verisium"}},
		Liga: "auto",
	}
}

// carregarCfgFlip mescla o yaml (se existir) sobre os padrões. Config quebrada
// não derruba nada: volta aos padrões, como o poe2-flip.
func carregarCfgFlip(caminho string) CfgFlip {
	cfg := padraoCfgFlip()
	if caminho != "" {
		if dados, err := os.ReadFile(caminho); err == nil {
			tentativa := padraoCfgFlip()
			if err := yaml.Unmarshal(dados, &tentativa); err != nil {
				log.Printf("config do flipping inválida (%v); usando padrões", err)
			} else {
				cfg = tentativa
			}
		}
	}
	natTravasCfg(&cfg)
	return cfg
}

// natTravasCfg aplica as travas do carregar_config (idempotente). Também é
// chamada pelo flipNativo, para o caso de a config ter sido montada à mão.
func natTravasCfg(c *CfgFlip) {
	if c.Coleta.Paralelo == 0 {
		c.Coleta.Paralelo = 4
	}
	c.Coleta.Paralelo = max(1, min(4, c.Coleta.Paralelo)) // regra: no máximo 4
	if c.Coleta.PausaS == 0 {
		c.Coleta.PausaS = 0.3
	}
	c.Coleta.PausaS = max(0.2, c.Coleta.PausaS)
	if c.Farm.GoldPorHora == 0 {
		c.Farm.GoldPorHora = 200000
	}
	// taxa_gold é um dicionário mesclado no Python: as moedas que faltarem ficam com o padrão.
	padrao := padraoCfgFlip().TaxaGold
	taxas := make(map[string]float64, len(padrao))
	for k, v := range padrao {
		taxas[k] = v
	}
	for k, v := range c.TaxaGold {
		taxas[k] = v
	}
	c.TaxaGold = taxas
	if c.Liga == "" {
		c.Liga = "auto"
	}
}
