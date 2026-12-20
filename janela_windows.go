package main

import (
	"errors"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"unsafe"

	webview2 "github.com/jchv/go-webview2"
	"golang.org/x/sys/windows"
)

func prepararJanela() {}

// janela aberta (WebView2) ou Edge em modo app, para fechar ao reabrir o
// programa depois de uma atualização
var (
	janelaMu    sync.Mutex
	janelaAtual webview2.WebView
	edgeCmd     *exec.Cmd
)

// fecharJanela fecha a janela (para reabrir o programa já atualizado).
func fecharJanela() {
	janelaMu.Lock()
	w, cmd := janelaAtual, edgeCmd
	janelaMu.Unlock()
	if w != nil {
		w.Dispatch(func() { w.Terminate() })
	}
	if cmd != nil && cmd.Process != nil {
		cmd.Process.Kill()
	}
}

// reiniciarPrograma abre a versão (nova) do .exe e este processo termina em
// seguida (o main() sai depois). O novo espera este fechar antes de abrir a
// janela, para não brigar pela pasta de dados do WebView2.
func reiniciarPrograma(exe string) error {
	if exe == "" {
		return errors.New("caminho do programa desconhecido")
	}
	args := []string{}
	for i := 1; i < len(os.Args); i++ { // não repete um -reiniciado-de antigo
		if a := os.Args[i]; a == "-reiniciado-de" || a == "--reiniciado-de" {
			i++
		} else if !strings.HasPrefix(a, "-reiniciado-de=") && !strings.HasPrefix(a, "--reiniciado-de=") {
			args = append(args, a)
		}
	}
	args = append(args, "-reiniciado-de", strconv.Itoa(os.Getpid()))
	cmd := exec.Command(exe, args...)
	cmd.Dir = filepath.Dir(exe)
	return cmd.Start()
}

// aguardarProcessoAnterior: depois de reiniciar, espera o processo antigo
// terminar (até 15 s).
func aguardarProcessoAnterior(pid int) {
	if pid <= 0 {
		return
	}
	h, err := windows.OpenProcess(windows.SYNCHRONIZE, false, uint32(pid))
	if err != nil {
		return
	}
	defer windows.CloseHandle(h)
	windows.WaitForSingleObject(h, 15000)
}

// abrirJanela abre a interface numa janela própria usando o WebView2 (o motor
// do Edge que já vem no Windows 10/11). Bloqueia até a janela fechar.
func abrirJanela(url string, navegador bool) error {
	if navegador {
		return navegadorApp(url)
	}
	dados := filepath.Join(pastaDados(), "WebView2")
	w := webview2.NewWithOptions(webview2.WebViewOptions{
		AutoFocus: true,
		DataPath:  dados,
		WindowOptions: webview2.WindowOptions{
			Title: "Flipping PoE2", Width: 1280, Height: 900, IconId: 1, Center: true,
		},
	})
	if w == nil {
		log.Printf("WebView2 indisponível; tentando o Edge em modo app")
		if navegadorApp(url) == nil {
			return nil
		}
		return errors.New("Não consegui abrir a janela. Instale o \"Microsoft Edge WebView2 Runtime\" " +
			"(grátis, site da Microsoft: go.microsoft.com/fwlink/p/?LinkId=2124703) e abra o programa de novo.")
	}
	defer w.Destroy()
	janelaMu.Lock()
	janelaAtual = w
	janelaMu.Unlock()
	defer func() {
		janelaMu.Lock()
		janelaAtual = nil
		janelaMu.Unlock()
	}()
	w.SetSize(760, 520, webview2.HintMin)
	w.Navigate(url)
	w.Run()
	return nil
}

// navegadorApp: plano B, o Edge (que vem no Windows) em modo app.
func navegadorApp(url string) error {
	for _, edge := range []string{
		filepath.Join(os.Getenv("ProgramFiles(x86)"), `Microsoft\Edge\Application\msedge.exe`),
		filepath.Join(os.Getenv("ProgramFiles"), `Microsoft\Edge\Application\msedge.exe`),
	} {
		if _, err := os.Stat(edge); err == nil {
			perfil := filepath.Join(pastaDados(), "perfil-edge")
			cmd := exec.Command(edge, "--app="+url, "--user-data-dir="+perfil, "--no-first-run")
			if err := cmd.Start(); err != nil {
				return err
			}
			janelaMu.Lock()
			edgeCmd = cmd
			janelaMu.Unlock()
			err := cmd.Wait()
			janelaMu.Lock()
			edgeCmd = nil
			janelaMu.Unlock()
			return err
		}
	}
	return errors.New("não achei o Microsoft Edge")
}

func abrirNoNavegador(url string) error {
	return exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start()
}

var procMessageBox = windows.NewLazySystemDLL("user32.dll").NewProc("MessageBoxW")

func avisarErro(msg string) {
	log.Print(msg)
	t, _ := syscall.UTF16PtrFromString("Flipping PoE2")
	m, _ := syscall.UTF16PtrFromString(msg)
	procMessageBox.Call(0, uintptr(unsafe.Pointer(m)), uintptr(unsafe.Pointer(t)), 0x10)
}
