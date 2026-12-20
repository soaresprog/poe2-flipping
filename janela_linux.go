package main

import (
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"errors"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"
)

// A janela Qt WebEngine (janela-linux/janela.cpp, compilada pelo build.sh) e o
// ícone vão dentro do binário: o programa é um arquivo só.
//
//go:embed janela-linux/poe2-flipping-janela
var janelaQt []byte

//go:embed icone.png
var iconePNG []byte

func prepararJanela() {
	extrair("icone.png", iconePNG, 0o644)
	extrair("janela", janelaQt, 0o755)
}

// abrirJanela abre a interface numa janela própria e bloqueia até ela fechar.
// Sem a janela Qt (ou com -navegador), usa um navegador Chromium em modo app.
func abrirJanela(url string, navegador bool) error {
	icone := extrair("icone.png", iconePNG, 0o644)
	if !navegador {
		if exe := extrair("janela", janelaQt, 0o755); exe != "" {
			args := []string{url}
			if icone != "" {
				args = append(args, icone)
			}
			var err error
			// "text file busy": um fork feito ao mesmo tempo em outra goroutine
			// (o poe2-flip) pode herdar por um instante o arquivo recém-gravado.
			for tentativa := 0; tentativa < 20; tentativa++ {
				cmd := exec.Command(exe, args...)
				cmd.Stdout, cmd.Stderr = os.Stderr, os.Stderr
				cmd.SysProcAttr = &syscall.SysProcAttr{Pdeathsig: syscall.SIGTERM}
				if err = cmd.Run(); !errors.Is(err, syscall.ETXTBSY) {
					break
				}
				time.Sleep(100 * time.Millisecond)
			}
			if err == nil {
				return nil
			}
			var sair *exec.ExitError
			if errors.As(err, &sair) && sair.ExitCode() >= 0 && sair.ExitCode() != 127 {
				log.Printf("a janela fechou com erro (%v)", err)
				return nil // abriu e fechou: não insiste com outra janela
			}
			log.Printf("a janela Qt não abriu (%v); usando navegador em modo app", err)
		}
	}
	return navegadorApp(url)
}

// extrair grava o arquivo embutido em ~/.cache/poe2-flipping (com o hash no
// nome, para cada versão ter o seu) e devolve o caminho.
func extrair(nome string, dados []byte, modo os.FileMode) string {
	if len(dados) == 0 {
		return ""
	}
	cache, err := os.UserCacheDir()
	if err != nil {
		return ""
	}
	h := sha256.Sum256(dados)
	pasta := filepath.Join(cache, "poe2-flipping")
	ext := filepath.Ext(nome)
	destino := filepath.Join(pasta, nome[:len(nome)-len(ext)]+"-"+hex.EncodeToString(h[:6])+ext)
	if st, err := os.Stat(destino); err == nil && st.Size() == int64(len(dados)) {
		return destino
	}
	if os.MkdirAll(pasta, 0o755) != nil {
		return ""
	}
	tmp := destino + ".tmp"
	if os.WriteFile(tmp, dados, modo) != nil || os.Rename(tmp, destino) != nil {
		os.Remove(tmp)
		return ""
	}
	// apaga as versões antigas do mesmo arquivo
	if velhos, _ := filepath.Glob(filepath.Join(pasta, nome[:len(nome)-len(ext)]+"-*"+ext)); len(velhos) > 0 {
		for _, v := range velhos {
			if v != destino {
				os.Remove(v)
			}
		}
	}
	return destino
}

func navegadorApp(url string) error {
	perfil := filepath.Join(pastaDados(), "perfil-navegador")
	for _, c := range [][]string{
		{"flatpak", "run", "com.brave.Browser"},
		{"flatpak", "run", "org.chromium.Chromium"},
		{"flatpak", "run", "com.google.Chrome"},
		{"chromium-browser"}, {"chromium"}, {"google-chrome"}, {"brave-browser"},
	} {
		if _, err := exec.LookPath(c[0]); err != nil {
			continue
		}
		p := perfil
		if c[0] == "flatpak" {
			if exec.Command("flatpak", "info", c[2]).Run() != nil {
				continue
			}
			// o sandbox do navegador sempre enxerga a própria pasta em ~/.var/app
			p = filepath.Join(casa(), ".var/app", c[2], "data/poe2-flipping")
		}
		args := append(c[1:], "--app="+url, "--user-data-dir="+p, "--no-first-run",
			"--no-default-browser-check", "--class=poe2-flipping", "--window-size=1280,900")
		log.Printf("abrindo no navegador em modo app: %s", c[len(c)-1])
		return exec.Command(c[0], args...).Run()
	}
	return errors.New("não achei a janela Qt nem um navegador Chromium")
}

func abrirNoNavegador(url string) error { return exec.Command("xdg-open", url).Start() }

func avisarErro(msg string) {
	log.Print(msg)
	if _, err := exec.LookPath("kdialog"); err == nil {
		exec.Command("kdialog", "--title", "Flipping PoE2", "--error", msg).Run()
	} else if _, err := exec.LookPath("notify-send"); err == nil {
		exec.Command("notify-send", "-a", "Flipping PoE2", "Flipping PoE2", msg).Run()
	}
}
