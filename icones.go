package main

// Ícones das moedas e dos itens (Divine, Exalted, Chaos, Orb of Alchemy, ...).
//
// DIREITOS: as imagens dos itens são da Grinding Gear Games (Path of Exile 2).
// Por isso NENHUMA imagem do jogo vai para o repositório nem para dentro do
// binário. O programa usa a URL que a própria fonte dos preços devolve (o campo
// "image" de cada item no overview do poe.ninja, servido de assets.poe.ninja),
// baixa cada ícone UMA vez para o cache local do usuário e, dali em diante,
// serve só do cache (não baixa de novo a cada abertura):
//
//	Linux:   ~/.cache/poe2-flipping/icones/   (ou $XDG_CACHE_HOME/poe2-flipping/icones)
//	Windows: %LOCALAPPDATA%\PoeFlipping\icones\
//	(POE2_FLIPPING_ICONES troca a pasta; útil para testar)
//
// Nome do arquivo estável por item: <categoria>__<id do poe.ninja>.<ext>
// (ex.: Currency__divine.webp). O indice.json guarda a URL de cada item.
//
// Sem ícone, sem internet ou com o site recusando, a tela mostra uma
// "plaquinha" com a inicial do nome no lugar: nada quebra.

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"time"
)

const (
	iconeIdadeOverview = 6 * time.Hour    // item sem URL conhecida: relê o overview da categoria no máximo a cada 6 h
	iconeEsperaFalha   = 30 * time.Minute // download que falhou: não tenta de novo antes disso
	iconeTamanhoMax    = 2 << 20          // 2 MB (um ícone tem ~5-20 kB)
	iconeParalelo      = 4
)

// As moedas base aparecem em toda rota (comprar/vender) e no filtro.
var iconesBase = []string{"Currency/divine", "Currency/exalted", "Currency/chaos"}

var reParteIcone = regexp.MustCompile(`^[\p{L}\p{N}][\p{L}\p{N}_-]{0,79}$`) // ids do poe.ninja (podem ter acento: mórrigans-insight)

var extsIcone = []string{".webp", ".png", ".jpg", ".gif"}

type indiceIcones struct {
	Itens    map[string]string  `json:"itens"`    // "Categoria/id" -> URL da imagem (do poe.ninja)
	Overview map[string]float64 `json:"overview"` // categoria -> quando o overview foi lido (epoch s)
}

type icones struct {
	pasta string
	rede  *natHTTP     // overview do poe.ninja (mesmas regras educadas da fonte embutida)
	cli   *http.Client // download das imagens

	mu        sync.Mutex
	indice    indiceIcones
	falhou    map[string]time.Time // chave -> quando o download falhou
	versao    int                  // sobe quando chega ícone novo (a tela recarrega as plaquinhas)
	rodando   bool
	pendentes map[string]bool
	liga      string
}

func pastaIcones() string {
	if d := os.Getenv("POE2_FLIPPING_ICONES"); d != "" {
		return d
	}
	if runtime.GOOS == "windows" {
		return filepath.Join(pastaDados(), "icones")
	}
	if d := os.Getenv("XDG_CACHE_HOME"); d != "" {
		return filepath.Join(d, "poe2-flipping", "icones")
	}
	return filepath.Join(casa(), ".cache", "poe2-flipping", "icones")
}

func novoIcones() *icones {
	ic := &icones{pasta: pastaIcones(), rede: natNovoHTTP(nil), falhou: map[string]time.Time{},
		pendentes: map[string]bool{}}
	ic.cli = &http.Client{Timeout: 20 * time.Second, Transport: ic.rede.cli.Transport}
	ic.indice = indiceIcones{Itens: map[string]string{}, Overview: map[string]float64{}}
	if b, err := os.ReadFile(filepath.Join(ic.pasta, "indice.json")); err == nil {
		var ind indiceIcones
		if json.Unmarshal(b, &ind) == nil {
			if ind.Itens != nil {
				ic.indice.Itens = ind.Itens
			}
			if ind.Overview != nil {
				ic.indice.Overview = ind.Overview
			}
		}
	}
	return ic
}

// chaveIcone valida "Categoria/id" (só letras, números, - e _, sem barra nem ponto: vira nome de arquivo).
func chaveIcone(cat, id string) (string, bool) {
	if !reParteIcone.MatchString(cat) || !reParteIcone.MatchString(id) {
		return "", false
	}
	return cat + "/" + id, true
}

func (ic *icones) arquivoBase(chave string) string {
	return filepath.Join(ic.pasta, strings.Replace(chave, "/", "__", 1))
}

// noCache devolve o arquivo já baixado do item, se houver.
func (ic *icones) noCache(chave string) string {
	base := ic.arquivoBase(chave)
	for _, ext := range extsIcone {
		if st, err := os.Stat(base + ext); err == nil && st.Size() > 0 {
			return base + ext
		}
	}
	return ""
}

func (ic *icones) resumo() map[string]any {
	ic.mu.Lock()
	defer ic.mu.Unlock()
	return map[string]any{"versao": ic.versao, "baixando": ic.rodando}
}

func (ic *icones) gravarIndice() {
	ic.mu.Lock()
	b, err := json.MarshalIndent(ic.indice, "", " ")
	ic.mu.Unlock()
	if err != nil || os.MkdirAll(ic.pasta, 0o755) != nil {
		return
	}
	tmp := filepath.Join(ic.pasta, "indice.json.tmp")
	if os.WriteFile(tmp, b, 0o644) == nil {
		os.Rename(tmp, filepath.Join(ic.pasta, "indice.json"))
	}
}

// preparar garante (em segundo plano) os ícones das moedas base e dos itens das
// rotas. Só vai à internet pelo que ainda não está no cache.
func (ic *icones) preparar(liga string, dados map[string]any) {
	chaves := append([]string{}, iconesBase...)
	if rotas, ok := dados["rotas"].([]any); ok {
		for _, r := range rotas {
			m, _ := r.(map[string]any)
			cat, _ := m["cat"].(string)
			id, _ := m["id"].(string)
			if k, ok := chaveIcone(cat, id); ok {
				chaves = append(chaves, k)
			}
		}
	}
	ic.mu.Lock()
	if liga != "" {
		ic.liga = liga
	}
	for _, k := range chaves {
		if ic.noCache(k) == "" {
			ic.pendentes[k] = true
		}
	}
	if len(ic.pendentes) == 0 || ic.rodando || ic.liga == "" {
		ic.mu.Unlock()
		return
	}
	ic.rodando = true
	ic.mu.Unlock()
	go ic.trabalhar()
}

func (ic *icones) trabalhar() {
	defer func() {
		ic.mu.Lock()
		ic.rodando = false
		ic.mu.Unlock()
	}()
	for {
		ic.mu.Lock()
		var lote []string
		for k := range ic.pendentes {
			lote = append(lote, k)
		}
		ic.pendentes = map[string]bool{}
		liga := ic.liga
		ic.mu.Unlock()
		if len(lote) == 0 {
			return
		}
		if !ic.resolverLote(liga, lote) {
			return // sem internet: fica para a próxima abertura/atualização (a tela mostra a inicial)
		}
	}
}

// resolverLote: 1) descobre as URLs que faltam (overview das categorias),
// 2) baixa os ícones que faltam. Devolve false se a internet estiver fora.
func (ic *icones) resolverLote(liga string, lote []string) bool {
	// 1. categorias com itens sem URL conhecida
	cats := map[string]bool{}
	ic.mu.Lock()
	for _, k := range lote {
		if ic.indice.Itens[k] == "" {
			cat := strings.SplitN(k, "/", 2)[0]
			if time.Since(time.Unix(int64(ic.indice.Overview[cat]), 0)) > iconeIdadeOverview {
				cats[cat] = true
			}
		}
	}
	ic.mu.Unlock()
	mudou := false
	for cat := range cats {
		corpo, err := ic.rede.pedir(natURL(liga, "overview", "type", cat), natNinjaPausaS)
		if err != nil {
			log.Printf("ícones: overview %s: %v", cat, err)
			if natEhSemConexao(err) || natEhLimite(err) {
				if mudou {
					ic.gravarIndice()
				}
				return !natEhSemConexao(err)
			}
			continue
		}
		var j struct {
			Items []struct {
				ID    string `json:"id"`
				Image string `json:"image"`
			} `json:"items"`
		}
		if json.Unmarshal(corpo, &j) != nil {
			continue
		}
		ic.mu.Lock()
		for _, it := range j.Items {
			if k, ok := chaveIcone(cat, it.ID); ok && urlIconeValida(it.Image) {
				ic.indice.Itens[k] = it.Image
			}
		}
		ic.indice.Overview[cat] = float64(time.Now().Unix())
		ic.mu.Unlock()
		mudou = true
	}
	if mudou {
		ic.gravarIndice()
	}

	// 2. downloads (até 4 de cada vez)
	var wg sync.WaitGroup
	vez := make(chan struct{}, iconeParalelo)
	offline := false
	baixados := 0
	var muB sync.Mutex
	for _, k := range lote {
		ic.mu.Lock()
		u := ic.indice.Itens[k]
		quando, falhouAntes := ic.falhou[k]
		ic.mu.Unlock()
		if u == "" || ic.noCache(k) != "" || (falhouAntes && time.Since(quando) < iconeEsperaFalha) {
			continue
		}
		wg.Add(1)
		vez <- struct{}{}
		go func(k, u string) {
			defer func() { <-vez; wg.Done() }()
			muB.Lock()
			parar := offline
			muB.Unlock()
			if parar {
				return
			}
			if err := ic.baixar(k, u); err != nil {
				log.Printf("ícones: %s: %v", k, err)
				ic.mu.Lock()
				ic.falhou[k] = time.Now()
				ic.mu.Unlock()
				var se *natSemConexao
				if errors.As(err, &se) {
					muB.Lock()
					offline = true
					muB.Unlock()
				}
				return
			}
			muB.Lock()
			baixados++
			muB.Unlock()
		}(k, u)
	}
	wg.Wait()
	if baixados > 0 {
		ic.mu.Lock()
		ic.versao++
		ic.mu.Unlock()
		log.Printf("ícones: %d baixados para %s", baixados, ic.pasta)
	}
	return !offline
}

// urlIconeValida: só https e só dos sites da própria fonte (poe.ninja / GGG).
func urlIconeValida(s string) bool {
	u, err := url.Parse(s)
	if err != nil || u.Scheme != "https" {
		return false
	}
	h := strings.ToLower(u.Hostname())
	for _, dom := range []string{"poe.ninja", "poecdn.com", "pathofexile.com"} {
		if h == dom || strings.HasSuffix(h, "."+dom) {
			return true
		}
	}
	return false
}

func (ic *icones) baixar(chave, endereco string) error {
	req, err := http.NewRequest(http.MethodGet, endereco, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", natUA)
	req.Header.Set("Accept", "image/webp,image/png,image/*")
	resp, err := ic.cli.Do(req)
	if err != nil {
		return &natSemConexao{natSemURL(err).Error()}
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	corpo, err := io.ReadAll(io.LimitReader(resp.Body, iconeTamanhoMax+1))
	if err != nil {
		return &natSemConexao{err.Error()}
	}
	if len(corpo) == 0 || len(corpo) > iconeTamanhoMax {
		return fmt.Errorf("tamanho estranho (%d bytes)", len(corpo))
	}
	tipo := http.DetectContentType(corpo)
	ext := strings.ToLower(path.Ext(req.URL.Path))
	switch {
	case tipo == "image/webp":
		ext = ".webp"
	case tipo == "image/png":
		ext = ".png"
	case tipo == "image/jpeg":
		ext = ".jpg"
	case tipo == "image/gif":
		ext = ".gif"
	default:
		return fmt.Errorf("não é imagem (%s)", tipo)
	}
	if err := os.MkdirAll(ic.pasta, 0o755); err != nil {
		return err
	}
	destino := ic.arquivoBase(chave) + ext
	tmp := destino + ".tmp"
	if err := os.WriteFile(tmp, corpo, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, destino)
}

// servir: GET /api/icone/{cat}/{id}. Nunca espera a internet: ou o ícone está
// no cache, ou responde 404 (a tela mostra a inicial e tenta de novo quando a
// versão dos ícones subir).
func (ic *icones) servir(w http.ResponseWriter, r *http.Request) {
	chave, ok := chaveIcone(r.PathValue("cat"), r.PathValue("id"))
	if !ok {
		http.Error(w, "ícone inválido", http.StatusBadRequest)
		return
	}
	arq := ic.noCache(chave)
	if arq == "" {
		w.Header().Set("Cache-Control", "no-store")
		http.Error(w, "sem ícone", http.StatusNotFound)
		return
	}
	tipos := map[string]string{".webp": "image/webp", ".png": "image/png", ".jpg": "image/jpeg", ".gif": "image/gif"}
	w.Header().Set("Content-Type", tipos[filepath.Ext(arq)])
	w.Header().Set("Cache-Control", "private, max-age=86400")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	http.ServeFile(w, r, arq)
}
