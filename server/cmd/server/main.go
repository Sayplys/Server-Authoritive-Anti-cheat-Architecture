// Command server é o servidor autoritativo do experimento.
//
// Fase 1: modo global, mapa vazio (chão plano) e reposicionamento em círculo.
// O mapa de arena e os traços entram na Fase 2; o FoW, na Fase 4.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"fpsac/server/internal/game"
)

func main() {
	cfg := game.DefaultConfig()
	flag.StringVar(&cfg.Addr, "addr", cfg.Addr, "endereço UDP de escuta")
	flag.BoolVar(&cfg.FoW, "fow", false, "liga o filtro de visibilidade (FoW); desligado = estado global")
	flag.StringVar(&cfg.LogDir, "log", "run", "pasta dos logs da execução")
	ticks := flag.Uint("ticks", 0, "duração em ticks (0 = até Ctrl+C)")
	players := flag.Int("players", cfg.MaxPlayers, "máximo de jogadores (1..32)")
	flag.Parse()
	cfg.Ticks = uint32(*ticks)
	cfg.MaxPlayers = *players

	if cfg.FoW {
		fmt.Fprintln(os.Stderr, "server: FoW ainda não implementado (Fase 4)")
		os.Exit(2)
	}
	s, err := game.New(cfg)
	if err != nil {
		fmt.Fprintln(os.Stderr, "server:", err)
		os.Exit(2)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	fmt.Fprintf(os.Stderr, "server: escutando em %s, logs em %s\n", cfg.Addr, cfg.LogDir)
	if err := s.Run(ctx); err != nil {
		fmt.Fprintln(os.Stderr, "server:", err)
		os.Exit(1)
	}
}
