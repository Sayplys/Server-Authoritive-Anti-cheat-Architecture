// Command server é o servidor autoritativo do experimento.
//
// Fase 0: apenas o ponto de entrada e os parâmetros de inicialização.
// O laço de 64 Hz, o protocolo (protocol/SPEC.md) e o FoW entram nas Fases 1 e 4.
package main

import (
	"flag"
	"fmt"
	"os"
)

// protocolVersion acompanha protocol/SPEC.md.
const protocolVersion = 1

func main() {
	addr := flag.String("addr", ":7777", "endereço UDP de escuta")
	fow := flag.Bool("fow", false, "liga o filtro de visibilidade (FoW); desligado = estado global")
	flag.Parse()

	mode := "global"
	if *fow {
		mode = "fow"
	}
	fmt.Fprintf(os.Stderr, "server: protocolo v%d, modo %s, escuta em %s (não implementado: Fase 1)\n",
		protocolVersion, mode, *addr)
	os.Exit(2)
}
