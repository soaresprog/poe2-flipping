// Flipping PoE2: programa único (Linux e Windows) que mostra as melhores
// oportunidades de flipping da Currency Exchange do Path of Exile 2, com o
// passo a passo de cada uma.
//
// SÓ LEITURA: nunca cria ordem, compra, vende, clica nem lê o jogo.
//
// Como o Go Nate: a interface (web/) vai embutida no binário, o programa sobe
// um servidor só em 127.0.0.1 e abre uma janela própria (Linux: janela Qt
// WebEngine embutida; Windows: WebView2; plano B: navegador em modo app).
// Fechou a janela, o programa termina.
package main

import (
	"context"
	"embed"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"strconv"
	"time"
)

// Versao do programa. Ao publicar uma versão nova, suba este número (versão
// semântica X.Y.Z): o build.sh e o scripts/publicar.sh leem daqui, e a
// atualização automática (atualizacao.go) compara com o latest.json.
const Versao = "2.1.0"

//go:embed web
var webFS embed.FS

func main() {
	porta := flag.Int("porta", portaPadrao(), "porta local (se estiver ocupada, usa outra livre)")
	soServidor := flag.Bool("servidor", false, "só sobe o servidor (sem janela); fecha depois de 20 min sem a página aberta")
	navegador := flag.Bool("navegador", false, "abre no navegador em modo app em vez da janela própria")
	versao := flag.Bool("versao", false, "mostra a versão e sai")
	reiniciadoDe := flag.Int("reiniciado-de", 0, "uso interno: PID do processo anterior (ao reabrir depois de atualizar)")
	flag.Parse()
	if *versao {
		fmt.Println("Flipping PoE2", Versao)
		return
	}
	aguardarProcessoAnterior(*reiniciadoDe) // Windows: espera o .exe antigo fechar
	log.SetFlags(log.Ltime)
	prepararLog()

	// atualização do PROGRAMA (não dos preços): procura versão nova em
	// segundo plano; a tela mostra o aviso se houver
	exe := caminhoExecutavel()
	limparVelhos(exe) // .old de uma atualização anterior
	programa := novoAtualizador(exe)
	go func() {
		ctx, cancelar := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancelar()
		programa.verificar(ctx)
	}()

	if !*soServidor {
		prepararJanela() // extrai a janela antes de qualquer outro processo ser aberto
	}
	web, _ := fs.Sub(webFS, "web")
	estado := novoEstado()
	log.Printf("Flipping PoE2 %s; fonte dos dados: %s", Versao, estado.fonte.descricao())

	ln, err := escutar(*porta)
	if err != nil {
		avisarErro("Não consegui abrir o servidor local do Flipping PoE2: " + err.Error())
		os.Exit(1)
	}
	url := fmt.Sprintf("http://%s/", ln.Addr().String())
	srv := &http.Server{Handler: rotas(estado, web, programa), ReadHeaderTimeout: 10 * time.Second}
	go func() {
		if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Printf("servidor: %v", err)
		}
	}()
	log.Printf("servidor em %s", url)
	estado.atualizar(true, false) // ao abrir: mostra a coleta guardada, sem internet

	if *soServidor {
		fmt.Println(url)
		esperarOcioso(estado)
	} else if err := abrirJanela(url, *navegador); err != nil && !reinicioPedido() {
		log.Printf("janela: %v", err)
		// Sem janela própria nem navegador em modo app: abre no navegador
		// padrão e mantém o servidor enquanto a página estiver aberta.
		if abrirNoNavegador(url) != nil {
			avisarErro("Não consegui abrir a janela do Flipping PoE2.\n\n" + err.Error())
			os.Exit(1)
		}
		esperarOcioso(estado)
	}
	ctx, cancelar := context.WithTimeout(context.Background(), 2*time.Second)
	srv.Shutdown(ctx)
	cancelar()
	if reinicioPedido() { // o programa foi atualizado: abre a versão nova
		log.Printf("reabrindo o programa (versão nova)")
		if err := reiniciarPrograma(exe); err != nil {
			log.Printf("não consegui reabrir: %v", err)
			avisarErro("O Flipping PoE2 foi atualizado, mas não consegui abrir de novo sozinho. Abra o programa outra vez. (" + err.Error() + ")")
		}
	}
}

func portaPadrao() int {
	if p, err := strconv.Atoi(os.Getenv("POE2_FLIPPING_PORTA")); err == nil && p > 0 {
		return p
	}
	return 8790
}

// escutar tenta a porta pedida; se estiver ocupada (outra janela do app, ou
// outro programa), pega uma livre. Só 127.0.0.1: nada fica exposto na rede.
func escutar(porta int) (net.Listener, error) {
	if ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", porta)); err == nil {
		return ln, nil
	} else {
		log.Printf("porta %d ocupada (%v); usando outra", porta, err)
	}
	return net.Listen("tcp", "127.0.0.1:0")
}

// esperarOcioso segura o programa (modo servidor ou navegador comum) até a
// página ficar 20 minutos sem consultar o estado (ou o programa ser atualizado).
func esperarOcioso(e *Estado) {
	relogio := time.NewTicker(30 * time.Second)
	defer relogio.Stop()
	for {
		select {
		case <-pedidoReinicio:
			return
		case <-relogio.C:
		}
		if e.ocioso(20 * time.Minute) {
			log.Printf("nenhuma página aberta há 20 min; fechando")
			return
		}
	}
}
