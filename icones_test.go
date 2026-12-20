package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestChaveIcone(t *testing.T) {
	for _, c := range []struct {
		cat, id string
		ok      bool
	}{
		{"Currency", "divine", true},
		{"LineageSupportGems", "mórrigans-insight", true},
		{"UncutGems", "uncut-support-gem-5", true},
		{"Currency", "../x", false},
		{"Currency", "a/b", false},
		{"..", "divine", false},
		{"Currency", "", false},
		{"Currency", "x.webp", false},
	} {
		if _, ok := chaveIcone(c.cat, c.id); ok != c.ok {
			t.Errorf("chaveIcone(%q, %q) = %v, queria %v", c.cat, c.id, ok, c.ok)
		}
	}
}

func TestURLIconeValida(t *testing.T) {
	boas := []string{"https://assets.poe.ninja/poe2/items/stackablecurrency/currencyaddmodtorare.webp",
		"https://web.poecdn.com/gen/image/x.png"}
	ruins := []string{"http://assets.poe.ninja/x.webp", "https://poe.ninja.exemplo.com/x.webp", "https://exemplo.com/x.png", "", "file:///etc/passwd"}
	for _, u := range boas {
		if !urlIconeValida(u) {
			t.Errorf("%s deveria valer", u)
		}
	}
	for _, u := range ruins {
		if urlIconeValida(u) {
			t.Errorf("%s não deveria valer", u)
		}
	}
}

// Sem o arquivo no cache: 404 sem guardar (a tela mostra a inicial). Com o arquivo: serve do cache.
func TestServirIcone(t *testing.T) {
	pasta := t.TempDir()
	t.Setenv("POE2_FLIPPING_ICONES", pasta)
	ic := novoIcones()
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/icone/{cat}/{id}", ic.servir)

	pedir := func(caminho string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest("GET", caminho, nil))
		return w
	}
	if w := pedir("/api/icone/Currency/divine"); w.Code != 404 || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("sem cache: código %d, cache-control %q", w.Code, w.Header().Get("Cache-Control"))
	}
	// cabeçalho RIFF/WEBP mínimo, só para o teste (não é imagem do jogo)
	webp := append([]byte("RIFF\x1a\x00\x00\x00WEBPVP8 "), make([]byte, 14)...)
	if err := os.WriteFile(filepath.Join(pasta, "Currency__divine.webp"), webp, 0o644); err != nil {
		t.Fatal(err)
	}
	w := pedir("/api/icone/Currency/divine?v=3")
	if w.Code != 200 || w.Header().Get("Content-Type") != "image/webp" {
		t.Fatalf("com cache: código %d, tipo %q", w.Code, w.Header().Get("Content-Type"))
	}
	if w := pedir("/api/icone/Currency/x.y"); w.Code != 400 {
		t.Fatalf("chave inválida: código %d", w.Code)
	}
}
