package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestCompararVersoes(t *testing.T) {
	casos := []struct {
		a, b string
		quer int
	}{
		{"3.1.0", "3.0.0", 1},
		{"3.0.0", "3.1.0", -1},
		{"3.1.0", "3.1.0", 0},
		{"v3.1.0", "3.1.0", 0},
		{"3.10.0", "3.9.9", 1}, // número, não texto
		{"3.0.10", "3.0.9", 1},
		{"4.0.0", "3.99.99", 1},
		{"3.1", "3.1.0", 0},
		{"3", "2.9.9", 1},
		{"3.1.0-beta.1", "3.1.0", -1}, // pré-versão perde para a final
		{"3.1.0", "3.1.0-rc.2", 1},
		{"3.1.0-beta.2", "3.1.0-beta.10", -1},
		{"3.1.0-alpha", "3.1.0-beta", -1},
		{"3.1.0-alpha", "3.1.0-alpha.1", -1},
		{"3.1.0-1", "3.1.0-alpha", -1}, // numérico vem antes de texto
		{"3.1.0+build5", "3.1.0", 0},   // metadados não contam
		{" 3.2.0 ", "3.1.9", 1},
	}
	for _, c := range casos {
		got, err := compararVersoes(c.a, c.b)
		if err != nil {
			t.Fatalf("compararVersoes(%q, %q): erro %v", c.a, c.b, err)
		}
		if got != c.quer {
			t.Errorf("compararVersoes(%q, %q) = %d, queria %d", c.a, c.b, got, c.quer)
		}
	}
	for _, ruim := range []string{"", "abc", "1.2.3.4", "1..2", "1.-2.3", "1.2.x", "3.1.0-"} {
		if _, err := compararVersoes(ruim, "1.0.0"); err == nil {
			t.Errorf("compararVersoes(%q) devia dar erro", ruim)
		}
	}
	if c, _ := compararVersoes(Versao, Versao); c != 0 {
		t.Errorf("Versao %q não compara com ela mesma", Versao)
	}
}

func TestConferirSHA256(t *testing.T) {
	dados := []byte("flipping versão nova")
	h := sha256.Sum256(dados)
	hx := hex.EncodeToString(h[:])
	if err := conferirSHA256(h[:], hx); err != nil {
		t.Fatalf("hash certo recusado: %v", err)
	}
	if err := conferirSHA256(h[:], strings.ToUpper(hx)); err != nil {
		t.Errorf("hash em maiúsculas recusado: %v", err)
	}
	if err := conferirSHA256(h[:], hx+"  PoeFlipping.exe\n"); err != nil {
		t.Errorf("formato do sha256sum recusado: %v", err)
	}
	outro := sha256.Sum256([]byte("outra coisa"))
	if err := conferirSHA256(h[:], hex.EncodeToString(outro[:])); err != errHash {
		t.Errorf("hash errado aceito (err=%v)", err)
	}
	for _, ruim := range []string{"", "abc", strings.Repeat("z", 64), hx[:63]} {
		if err := conferirSHA256(h[:], ruim); err == nil {
			t.Errorf("hash inválido %q aceito", ruim)
		}
	}

	arq := filepath.Join(t.TempDir(), "bin")
	os.WriteFile(arq, dados, 0o644)
	if err := conferirArquivoSHA256(arq, hx); err != nil {
		t.Errorf("arquivo certo recusado: %v", err)
	}
	os.WriteFile(arq, append(dados, '!'), 0o644)
	if err := conferirArquivoSHA256(arq, hx); err != errHash {
		t.Errorf("arquivo alterado aceito (err=%v)", err)
	}
}

func TestTrocarArquivo(t *testing.T) {
	d := t.TempDir()
	exe := filepath.Join(d, "poe2-flipping")
	os.WriteFile(exe, []byte("velho"), 0o755)

	// o arquivo novo não existe: a troca falha e o antigo volta para o lugar
	if _, err := trocarArquivo(filepath.Join(d, "nao-existe"), exe); err == nil {
		t.Fatal("devia falhar")
	}
	if b, _ := os.ReadFile(exe); string(b) != "velho" {
		t.Errorf("exe não foi restaurado: %q", b)
	}

	novo := filepath.Join(d, "novo")
	os.WriteFile(novo, []byte("novo"), 0o755)
	velho, err := trocarArquivo(novo, exe)
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(exe); string(b) != "novo" {
		t.Errorf("exe não trocado: %q", b)
	}
	if velho != exe+".old" {
		t.Errorf("velho = %q", velho)
	}
	if b, _ := os.ReadFile(velho); string(b) != "velho" {
		t.Errorf(".old não guardou o antigo: %q", b)
	}

	// um .old de antes é substituído na próxima troca
	os.WriteFile(novo, []byte("mais novo"), 0o755)
	if _, err := trocarArquivo(novo, exe); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(exe + ".old"); string(b) != "novo" {
		t.Errorf(".old = %q", b)
	}
}

func TestLimparVelhos(t *testing.T) {
	d := t.TempDir()
	exe := filepath.Join(d, "PoeFlipping.exe")
	os.WriteFile(exe, []byte("atual"), 0o755)
	os.WriteFile(exe+".old", []byte("x"), 0o755)
	os.WriteFile(filepath.Join(d, prefixoTemp+"123"), []byte("x"), 0o755)
	os.WriteFile(filepath.Join(d, "outro.old"), []byte("fica"), 0o644)
	limparVelhos(exe)
	for i := 0; i < 50; i++ {
		a, _ := filepath.Glob(exe + ".old*")
		b, _ := filepath.Glob(filepath.Join(d, prefixoTemp+"*"))
		if len(a)+len(b) == 0 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if a, _ := filepath.Glob(exe + ".old*"); len(a) != 0 {
		t.Errorf(".old sobrou: %v", a)
	}
	if b, _ := filepath.Glob(filepath.Join(d, prefixoTemp+"*")); len(b) != 0 {
		t.Errorf("temporário sobrou: %v", b)
	}
	if _, err := os.Stat(exe); err != nil {
		t.Errorf("apagou o programa: %v", err)
	}
	if _, err := os.Stat(filepath.Join(d, "outro.old")); err != nil {
		t.Errorf("apagou arquivo que não era dele: %v", err)
	}
}

// Fluxo completo: latest.json num servidor de teste, baixa, confere e troca.
func TestAtualizarFluxo(t *testing.T) {
	novo := []byte("binario da versao 99")
	h := sha256.Sum256(novo)
	hashCerto := hex.EncodeToString(h[:])
	hashDaRelease := hashCerto

	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/latest.json":
			json.NewEncoder(w).Encode(infoRelease{Versao: "99.0.0", Notas: "teste", Arquivos: map[string]arquivoRelease{
				plataforma(): {Nome: "bin", URL: srv.URL + "/bin", SHA256: hashDaRelease},
			}})
		case "/bin":
			w.Write(novo)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	t.Setenv("POE2_FLIPPING_ATUALIZACAO_URL", srv.URL+"/latest.json")

	d := t.TempDir()
	exe := filepath.Join(d, "poe2-flipping")
	os.WriteFile(exe, []byte("versao atual"), 0o755)

	// hash errado: não troca nada
	hashDaRelease = strings.Repeat("0", 64)
	u := novoAtualizador(exe)
	u.verificar(context.Background())
	if u.resumo()["estado"] != "disponivel" {
		t.Fatalf("estado = %v", u.resumo())
	}
	if err := u.atualizar(context.Background()); err != errHash {
		t.Fatalf("hash errado: err = %v", err)
	}
	if b, _ := os.ReadFile(exe); string(b) != "versao atual" {
		t.Fatalf("trocou mesmo com hash errado: %q", b)
	}
	if sobras, _ := filepath.Glob(filepath.Join(d, prefixoTemp+"*")); len(sobras) != 0 {
		t.Errorf("temporários sobrando: %v", sobras)
	}

	// hash certo: troca
	hashDaRelease = hashCerto
	u = novoAtualizador(exe)
	u.verificar(context.Background())
	if err := u.atualizar(context.Background()); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(exe); string(b) != string(novo) {
		t.Fatalf("binário não foi trocado: %q", b)
	}
	if u.resumo()["estado"] != "pronta" {
		t.Errorf("estado = %v", u.resumo())
	}
}

func TestVerificarSemInternetFicaQuieto(t *testing.T) {
	t.Setenv("POE2_FLIPPING_ATUALIZACAO_URL", "http://127.0.0.1:1/latest.json")
	u := novoAtualizador("")
	u.verificar(context.Background())
	r := u.resumo()
	if r["estado"] != "nenhuma" || r["erro"] != nil || r["nova"] != nil {
		t.Errorf("sem internet devia ficar quieto: %v", r)
	}
}

// Release com versão igual ou menor que a atual, ou sem binário para este
// sistema: não oferece nada.
func TestVerificarSemVersaoNova(t *testing.T) {
	for _, c := range []struct {
		versao string
		plat   string
	}{{Versao, plataforma()}, {"0.0.1", plataforma()}, {"99.0.0", "plan9-mips"}} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			json.NewEncoder(w).Encode(infoRelease{Versao: c.versao, Arquivos: map[string]arquivoRelease{
				c.plat: {Nome: "bin", URL: "http://127.0.0.1:1/bin", SHA256: strings.Repeat("0", 64)},
			}})
		}))
		t.Setenv("POE2_FLIPPING_ATUALIZACAO_URL", srv.URL)
		u := novoAtualizador("")
		u.verificar(context.Background())
		if r := u.resumo(); r["estado"] != "nenhuma" || r["nova"] != nil {
			t.Errorf("versão %s/%s: %v", c.versao, c.plat, r)
		}
		srv.Close()
	}
}

func TestAtualizacaoDesligada(t *testing.T) {
	t.Setenv("POE2_FLIPPING_SEM_ATUALIZACAO", "1")
	t.Setenv("POE2_FLIPPING_ATUALIZACAO_URL", "http://127.0.0.1:1/latest.json")
	u := novoAtualizador("")
	u.verificar(context.Background())
	if r := u.resumo(); r["estado"] != "desligada" {
		t.Errorf("devia ficar desligada: %v", r)
	}
}
