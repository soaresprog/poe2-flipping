package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"mime"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const (
	limiteFlip = 5 * time.Minute // uma coleta nova leva ~45-70 s; o poe2-flip pode esperar o poe2-mercado (até ~150 s)
	propostas  = 200
)

// ---------------------------------------------------------------- fontes de dados

// fonteDados devolve o mesmo JSON do `poe2-flip --propostas 200 --json`.
type fonteDados interface {
	descricao() string
	rodar(soCache, forcar bool, progresso func(string)) (map[string]any, error)
	arquivoColeta() string // coleta.json (de onde saem as cotações base)
}

// fonteComando: no PC do Nate, quem fala com o poe.ninja é o poe2-flip, que já
// respeita os limites do site, o cache de 60 min e a trava compartilhada com o
// poe2-mercado. O programa só roda o comando e lê a saída.
type fonteComando struct{ caminho string }

func (f fonteComando) descricao() string { return "comando " + f.caminho }

func (f fonteComando) arquivoColeta() string {
	if d := os.Getenv("POE2_FLIP_DADOS"); d != "" {
		return filepath.Join(d, "coleta.json")
	}
	return filepath.Join(casa(), ".local/share/poe2-flip/coleta.json")
}

func (f fonteComando) rodar(soCache, forcar bool, progresso func(string)) (map[string]any, error) {
	args := []string{"--propostas", fmt.Sprint(propostas), "--json"}
	if soCache {
		args = append(args, "--cache")
	} else if forcar {
		args = append(args, "--coletar")
	}
	log.Printf("rodando poe2-flip %s", strings.Join(args, " "))
	cmd := exec.Command(f.caminho, args...)
	var saida bytes.Buffer
	cmd.Stdout = &saida
	errPipe, err := cmd.StderrPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("não consegui rodar o poe2-flip (%v)", err)
	}
	lido := make(chan struct{})
	go func() { // stderr = progresso ("[hh:mm:ss] recado")
		defer close(lido)
		sc := bufio.NewScanner(errPipe)
		for sc.Scan() {
			linha := strings.TrimSpace(sc.Text())
			if linha == "" {
				continue
			}
			log.Printf("poe2-flip: %s", linha)
			if i := strings.Index(linha, "] "); i >= 0 {
				linha = linha[i+2:]
			}
			progresso(linha)
		}
	}()
	var estourou atomic.Bool
	relogio := time.AfterFunc(limiteFlip, func() { estourou.Store(true); cmd.Process.Kill() })
	<-lido
	errWait := cmd.Wait()
	relogio.Stop()
	if estourou.Load() {
		return nil, fmt.Errorf("o poe2-flip passou de %d minutos e foi interrompido. Os dados antigos continuam na tela", int(limiteFlip.Minutes()))
	}
	var dados map[string]any
	if err := json.Unmarshal(saida.Bytes(), &dados); err != nil {
		return nil, errors.New("o poe2-flip respondeu algo que não entendi. Rode `poe2-flip --propostas` no terminal para ver")
	}
	if rotas, _ := dados["rotas"].([]any); len(rotas) == 0 && errWait != nil {
		if t, _ := dados["texto"].(string); t != "" {
			return nil, errors.New(t)
		}
		return nil, errors.New("o poe2-flip falhou")
	}
	return dados, nil
}

// fonteEmbutida: sem o poe2-flip (Windows, PC dos amigos), o próprio programa
// lê as médias públicas do poe.ninja com a mesma conta (fonte_nativa.go).
type fonteEmbutida struct{ pasta, config string }

func (f fonteEmbutida) descricao() string     { return "embutida (poe.ninja), dados em " + f.pasta }
func (f fonteEmbutida) arquivoColeta() string { return filepath.Join(f.pasta, "coleta.json") }

func (f fonteEmbutida) rodar(soCache, forcar bool, progresso func(string)) (map[string]any, error) {
	return flipNativo(OpcoesNativa{Pasta: f.pasta, Cfg: carregarCfgFlip(f.config), Forcar: forcar,
		SoCache: soCache, Propostas: propostas, Progresso: progresso})
}

func escolherFonte() fonteDados {
	if os.Getenv("POE2_FLIPPING_FONTE") != "embutida" {
		if c := acharFlip(); c != "" {
			return fonteComando{caminho: c}
		}
	}
	pasta := pastaDados()
	if runtime.GOOS == "linux" {
		pasta = filepath.Join(pasta, "embutida")
	}
	return fonteEmbutida{pasta: pasta, config: caminhoConfig()}
}

func acharFlip() string {
	if runtime.GOOS == "windows" {
		return ""
	}
	if c := os.Getenv("POE2_FLIP"); c != "" {
		return c
	}
	if c, err := exec.LookPath("poe2-flip"); err == nil {
		return c
	}
	// aberto pelo menu, o PATH pode não ter o ~/.local/bin
	c := filepath.Join(casa(), ".local/bin/poe2-flip")
	if st, err := os.Stat(c); err == nil && st.Mode()&0o111 != 0 {
		return c
	}
	return ""
}

// ---------------------------------------------------------------- pastas

func casa() string { h, _ := os.UserHomeDir(); return h }

// pastaDados: Linux ~/.local/share/poe2-flipping; Windows %LOCALAPPDATA%\PoeFlipping.
func pastaDados() string {
	if runtime.GOOS == "windows" {
		if d := os.Getenv("LOCALAPPDATA"); d != "" {
			return filepath.Join(d, "PoeFlipping")
		}
		return filepath.Join(casa(), "AppData", "Local", "PoeFlipping")
	}
	if d := os.Getenv("XDG_DATA_HOME"); d != "" {
		return filepath.Join(d, "poe2-flipping")
	}
	return filepath.Join(casa(), ".local/share/poe2-flipping")
}

// caminhoConfig: no Linux, o mesmo yaml do poe2-flip; no Windows, config.yaml
// na pasta de dados (opcional: sem ele, valem os padrões).
func caminhoConfig() string {
	if runtime.GOOS == "windows" {
		return filepath.Join(pastaDados(), "config.yaml")
	}
	if c := os.Getenv("POE2_FLIP_CONFIG"); c != "" {
		return c
	}
	return filepath.Join(casa(), ".config/quasar/poe2-flip.yaml")
}

func caminhoNota() string {
	if runtime.GOOS == "windows" {
		return ""
	}
	n := filepath.Join(casa(), "Documentos/Quasar/PoE2 - Flipping.md")
	if _, err := os.Stat(n); err != nil {
		return ""
	}
	return n
}

// prepararLog: Linux ~/.local/state/poe2-flipping/programa.log (e o terminal);
// Windows programa.log na pasta de dados (o .exe não tem console).
func prepararLog() {
	pasta := pastaDados()
	if runtime.GOOS != "windows" {
		pasta = filepath.Join(casa(), ".local/state/poe2-flipping")
		if d := os.Getenv("XDG_STATE_HOME"); d != "" {
			pasta = filepath.Join(d, "poe2-flipping")
		}
	}
	if os.MkdirAll(pasta, 0o755) != nil {
		return
	}
	arq := filepath.Join(pasta, "programa.log")
	if st, err := os.Stat(arq); err == nil && st.Size() > 2<<20 { // não deixa crescer sem fim
		os.Rename(arq, arq+".1")
	}
	f, err := os.OpenFile(arq, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	if runtime.GOOS == "windows" {
		log.SetOutput(f)
	} else {
		log.SetOutput(io.MultiWriter(os.Stderr, f))
	}
}

// ---------------------------------------------------------------- estado

type Estado struct {
	mu          sync.Mutex
	fonte       fonteDados
	dados       map[string]any
	base        map[string]any
	carregadoEm float64
	atualizando bool
	inicio      float64
	progresso   string
	erro        string
	aviso       string
	ultimo      time.Time
	ic          *icones // ícones dos itens (cache local, ver icones.go)
}

func novoEstado() *Estado {
	return &Estado{fonte: escolherFonte(), ultimo: time.Now(), ic: novoIcones()}
}

func agora() float64 { return float64(time.Now().UnixNano()) / 1e9 }

func nulo(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func (e *Estado) foto() map[string]any {
	e.mu.Lock()
	defer e.mu.Unlock()
	var carregado, inicio any
	if e.carregadoEm > 0 {
		carregado = e.carregadoEm
	}
	if e.inicio > 0 {
		inicio = e.inicio
	}
	return map[string]any{"versao": Versao, "dados": e.dados, "base": e.base, "carregado_em": carregado,
		"atualizando": e.atualizando, "inicio": inicio, "progresso": e.progresso, "erro": nulo(e.erro),
		"aviso": nulo(e.aviso), "config": lerConfig(), "agora": agora(), "fonte": e.fonte.descricao(),
		"icones": e.ic.resumo()}
}

func (e *Estado) tocar() { e.mu.Lock(); e.ultimo = time.Now(); e.mu.Unlock() }

func (e *Estado) ocioso(limite time.Duration) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return !e.atualizando && time.Since(e.ultimo) > limite
}

// lerConfig: taxas de gold e farm (só para mostrar e montar o passo a passo).
func lerConfig() map[string]any {
	c := carregarCfgFlip(caminhoConfig())
	return map[string]any{
		"taxa_gold":     c.TaxaGold,
		"farm":          map[string]float64{"gold_por_hora": c.Farm.GoldPorHora, "divine_por_hora": c.Farm.DivinePorHora},
		"fracao_volume": c.Pedido.FracaoVolume,
		"nota":          caminhoNota(),
	}
}

// lerBase: cotações base (Chaos e Exalted por Divine) do coleta.json. Só leitura, sem rede.
func lerBase(arquivo string) map[string]any {
	b, err := os.ReadFile(arquivo)
	if err != nil {
		return nil
	}
	type par struct {
		Rate *float64 `json:"rate"`
	}
	var c struct {
		Ts      *float64 `json:"ts"`
		Parcial any      `json:"parcial"`
		Base    struct {
			DC  *par `json:"d_c"`
			DEx *par `json:"d_ex"`
			CEx *par `json:"c_ex"`
		} `json:"base"`
	}
	if json.Unmarshal(b, &c) != nil {
		return nil
	}
	taxa := func(p *par) any {
		if p == nil || p.Rate == nil {
			return nil
		}
		return *p.Rate
	}
	var ts any
	if c.Ts != nil {
		ts = *c.Ts
	}
	return map[string]any{"chaos_por_divine": taxa(c.Base.DC), "exalted_por_divine": taxa(c.Base.DEx),
		"exalted_por_chaos": taxa(c.Base.CEx), "ts": ts, "parcial": c.Parcial}
}

func (e *Estado) rodarFlip(soCache, forcar bool) {
	dados, err := e.fonte.rodar(soCache, forcar, func(p string) {
		e.mu.Lock()
		e.progresso = p
		e.mu.Unlock()
	})
	e.mu.Lock()
	defer e.mu.Unlock()
	if err != nil {
		e.erro = err.Error()
		log.Printf("dados: erro: %v", err)
		return
	}
	e.dados = dados
	e.base = lerBase(e.fonte.arquivoColeta())
	liga, _ := dados["liga"].(string)
	e.ic.preparar(liga, dados) // em segundo plano; só baixa o que ainda não está no cache
	e.carregadoEm = agora()
	e.erro = ""
	if !soCache && dados["origem"] == "cache" {
		e.aviso = "Os dados guardados ainda tinham menos de 1 hora, então foram reaproveitados: o poe.ninja " +
			"só muda cerca de 1 vez por hora, e pedir de novo só gastaria o limite do site. " +
			"Tente de novo mais tarde para uma coleta nova."
	}
	n := 0
	if r, ok := dados["rotas"].([]any); ok {
		n = len(r)
	}
	log.Printf("dados carregados: %d rotas (origem %v)", n, dados["origem"])
}

// atualizar roda a fonte numa goroutine (a tela continua funcionando).
// soCache: só o que está guardado (ao abrir); se não houver nada, coleta.
func (e *Estado) atualizar(soCache, forcar bool) bool {
	e.mu.Lock()
	if e.atualizando {
		e.mu.Unlock()
		return false
	}
	e.atualizando, e.inicio, e.progresso, e.aviso = true, agora(), "", ""
	e.mu.Unlock()
	go func() {
		defer func() {
			e.mu.Lock()
			e.atualizando, e.progresso = false, ""
			e.mu.Unlock()
		}()
		e.rodarFlip(soCache, forcar)
		e.mu.Lock()
		vazio := e.dados == nil
		if soCache && vazio {
			e.erro = ""
		}
		e.mu.Unlock()
		if soCache && vazio { // ainda não havia coleta guardada: faz uma
			e.rodarFlip(false, false)
		}
	}()
	return true
}

// ---------------------------------------------------------------- HTTP

func responderJSON(w http.ResponseWriter, codigo int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(codigo)
	json.NewEncoder(w).Encode(v)
}

// hostLocal recusa pedidos com outro Host (proteção contra DNS rebinding).
func hostLocal(r *http.Request) bool {
	h, _, err := net.SplitHostPort(r.Host)
	if err != nil {
		h = r.Host
	}
	return h == "127.0.0.1" || h == "localhost"
}

// pedidoDaPagina: só a própria página pode pedir ações (cabeçalho próprio:
// outro site não consegue mandar sem CORS).
func pedidoDaPagina(w http.ResponseWriter, r *http.Request) bool {
	if r.Header.Get("X-Poe2-Flipping") != "1" {
		responderJSON(w, 403, map[string]string{"erro": "pedido recusado"})
		return false
	}
	return true
}

func rotas(e *Estado, web fs.FS, programa *atualizador) http.Handler {
	mime.AddExtensionType(".ttf", "font/ttf")
	mime.AddExtensionType(".js", "text/javascript; charset=utf-8")
	arquivos := http.FileServer(http.FS(web))
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/estado", func(w http.ResponseWriter, r *http.Request) {
		e.tocar()
		foto := e.foto()
		foto["programa"] = programa.resumo() // atualização do programa (separada dos preços)
		responderJSON(w, 200, foto)
	})
	mux.HandleFunc("GET /api/saude", func(w http.ResponseWriter, r *http.Request) {
		responderJSON(w, 200, map[string]any{"ok": true, "app": "poe2-flipping", "versao": Versao, "programa": "go"})
	})
	mux.HandleFunc("GET /api/icone/{cat}/{id}", e.ic.servir) // ícone do item, só do cache local
	mux.HandleFunc("POST /api/atualizar", func(w http.ResponseWriter, r *http.Request) {
		e.tocar()
		if !pedidoDaPagina(w, r) {
			return
		}
		var corpo struct {
			Forcar bool `json:"forcar"`
		}
		json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&corpo)
		iniciou := e.atualizar(false, corpo.Forcar)
		responderJSON(w, 202, map[string]any{"iniciou": iniciou, "atualizando": true})
	})
	// ---- atualização do PROGRAMA (atualizacao.go). Não confundir com o
	// /api/atualizar acima, que só busca os preços.
	mux.HandleFunc("GET /api/programa", func(w http.ResponseWriter, r *http.Request) {
		responderJSON(w, 200, programa.resumo())
	})
	mux.HandleFunc("POST /api/programa/verificar", func(w http.ResponseWriter, r *http.Request) {
		if !pedidoDaPagina(w, r) {
			return
		}
		// em segundo plano: a tela acompanha pelo GET /api/programa
		pronto := make(chan struct{})
		go func() {
			ctx, cancelar := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancelar()
			programa.verificar(ctx)
			close(pronto)
		}()
		select { // quase sempre responde já com o resultado; se demorar, com "verificando"
		case <-pronto:
		case <-time.After(1500 * time.Millisecond):
		}
		responderJSON(w, 200, programa.resumo())
	})
	mux.HandleFunc("POST /api/programa/atualizar", func(w http.ResponseWriter, r *http.Request) {
		if !pedidoDaPagina(w, r) {
			return
		}
		// baixa, confere o SHA256 e troca o arquivo do programa; depois reabre
		ctx, cancelar := context.WithTimeout(r.Context(), 15*time.Minute)
		defer cancelar()
		if err := programa.atualizar(ctx); err != nil {
			responderJSON(w, 500, map[string]any{"erro": err.Error(), "programa": programa.resumo()})
			return
		}
		responderJSON(w, 200, map[string]any{"ok": true, "reiniciando": true, "programa": programa.resumo()})
		pedirReinicio()
	})
	mux.Handle("GET /", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		e.tocar()
		w.Header().Set("Cache-Control", "no-cache")
		arquivos.ServeHTTP(w, r)
	}))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !hostLocal(r) {
			http.Error(w, "pedido recusado", http.StatusForbidden)
			return
		}
		mux.ServeHTTP(w, r)
	})
}
