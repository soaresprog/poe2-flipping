package main

import (
	"errors"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"unsafe"

	webview2 "github.com/jchv/go-webview2"
	"golang.org/x/sys/windows"
)

func prepararJanela() {}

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
			return exec.Command(edge, "--app="+url, "--user-data-dir="+perfil, "--no-first-run").Run()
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
