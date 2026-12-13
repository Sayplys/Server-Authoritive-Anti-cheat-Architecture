// Command server é o servidor autoritativo do experimento.
//
// Uma execução de ensaio:
//
//	server -map maps/arena.json -trace traces/arena/n16_s1.trace -log runs/x
//
// Com -trace, o servidor espera todos os agentes do traço entrarem, roda
// os ticks do traço (mais uma folga para os últimos comandos) e usa as
// posições de início de cada rodada definidas nele. -fow liga o filtro de
// visibilidade (sem recompilar); sem ele, o modo é o estado global. -combat
// liga o registro de disparos (D31).
//
// Binário de controle (controles positivos, METODOLOGIA.md 3.4.4):
//
//	go build -tags vulnerable -o bin/server_controle ./server/cmd/server
//	bin/server_controle -disable colisao ...
//
// O binário oficial não tem a opção -disable (internal/vuln).
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"

	"fpsac/internal/geom"
	"fpsac/internal/mapdata"
	"fpsac/internal/trace"
	"fpsac/internal/vuln"
	"fpsac/server/internal/combat"
	"fpsac/server/internal/fow"
	"fpsac/server/internal/game"
)

// tailTicks é a folga depois do último tick do traço, para o servidor aplicar
// os comandos ainda no buffer (pré-enchimento de 2 mais a rede).
const tailTicks = 16

func main() {
	cfg := game.DefaultConfig()
	flag.StringVar(&cfg.Addr, "addr", cfg.Addr, "endereço UDP de escuta")
	flag.BoolVar(&cfg.FoW, "fow", false, "liga o filtro de visibilidade (FoW); desligado = estado global")
	flag.Float64Var(&cfg.FoWParams.FOV, "fov", cfg.FoWParams.FOV, "FoW: campo de visão horizontal (graus)")
	flag.Float64Var(&cfg.FoWParams.Margin, "margin", cfg.FoWParams.Margin, "FoW: margem θ_m (graus)")
	tauMs := flag.Float64("tau-ms", cfg.FoWParams.Tau*1000, "FoW: horizonte τ do envelope (ms); 0 = sem envelope")
	flag.IntVar(&cfg.FoWParams.Points, "fow-points", cfg.FoWParams.Points, "FoW: 10 pontos com envelope, ou 3 (sensibilidade, sem envelope)")
	envelope := flag.String("envelope", "auto", "FoW: envelope temporal e olho projetado (D35): auto = ligado com 10 pontos e desligado com 3 (coleta oficial); on; off")
	flag.StringVar(&cfg.LogDir, "log", "run", "pasta dos logs da execução")
	telem := flag.String("telemetry", "full", "full = todos os logs; minimal = só o tempo de cada tick (mede a perturbação da instrumentação; sem oráculos)")
	mapFile := flag.String("map", "", "mapa JSON (vazio = chão plano sem caixas)")
	traceFile := flag.String("trace", "", "traço: espera os agentes, usa as posições de início e a duração dele")
	ticks := flag.Uint("ticks", 0, "duração em ticks (0 = a do traço, ou até Ctrl+C)")
	players := flag.Int("players", cfg.MaxPlayers, "máximo de jogadores (1..32)")
	wait := flag.Int("wait", 0, "espera este número de jogadores antes do tick 1 (com -trace, o do traço)")
	flag.BoolVar(&cfg.Combat, "combat", false, "liga o registro de disparos (D31): line trace e cadência, sem dano; desligado = botão de disparo sem efeito")
	cadence := flag.Float64("cadence", 600, "combate: cadência em disparos por minuto (convertida no menor número inteiro de ticks que não a ultrapassa)")
	sentinel := flag.String("sentinel", "", "ids com sentinela de 64 bits no lugar da posição enviada (ensaio de varredura de memória), ex.: 1,3")
	if vuln.Enabled {
		flag.Func("disable", "defesas a desativar, separadas por vírgula (só no binário de controle)", vuln.Disable)
	}
	flag.Parse()
	if vuln.Enabled {
		fmt.Fprintln(os.Stderr, vuln.Banner())
	}
	cfg.FoWParams.Tau = *tauMs / 1000
	if m, ok := fow.ParseEnvMode(*envelope); ok {
		cfg.FoWParams.Envelope = m
	} else {
		fmt.Fprintln(os.Stderr, "server: -envelope deve ser auto, on ou off")
		os.Exit(2)
	}
	if *cadence <= 0 {
		fmt.Fprintln(os.Stderr, "server: -cadence deve ser positiva")
		os.Exit(2)
	}
	cfg.CombatParams.IntervalTicks = combat.IntervalFor(*cadence, cfg.Params.TickHz)
	switch *telem {
	case "full":
	case "minimal":
		cfg.MinimalTelemetry = true
	default:
		fmt.Fprintln(os.Stderr, "server: -telemetry deve ser full ou minimal")
		os.Exit(2)
	}
	if *sentinel != "" {
		cfg.Sentinels = map[uint8]bool{}
		for _, f := range strings.Split(*sentinel, ",") {
			id, err := strconv.Atoi(strings.TrimSpace(f))
			if err != nil || id < 0 || id > 31 {
				fmt.Fprintln(os.Stderr, "server: -sentinel inválido:", f)
				os.Exit(2)
			}
			cfg.Sentinels[uint8(id)] = true
		}
	}
	cfg.Ticks = uint32(*ticks)
	cfg.MaxPlayers = *players
	cfg.WaitPlayers = *wait

	fail := func(err error) {
		fmt.Fprintln(os.Stderr, "server:", err)
		os.Exit(2)
	}
	if *mapFile != "" {
		md, err := mapdata.Load(*mapFile)
		if err != nil {
			fail(err)
		}
		cfg.Map, cfg.MapHash = md.Geom(), md.Hash
		cfg.Spawns = make([]game.Spawn, len(md.Spawns))
		for i, s := range md.Spawns {
			cfg.Spawns[i] = game.Spawn{Pos: s.Vec(), Yaw: s.Yaw}
		}
	}
	if *traceFile != "" {
		tr, err := trace.Load(*traceFile)
		if err != nil {
			fail(err)
		}
		if tr.MapHash != cfg.MapHash {
			fail(fmt.Errorf("traço do mapa %08x, servidor com o mapa %08x", tr.MapHash, cfg.MapHash))
		}
		if uint32(tr.RoundTicks) != cfg.RoundTicks {
			fail(fmt.Errorf("traço com rodadas de %d ticks, servidor com %d", tr.RoundTicks, cfg.RoundTicks))
		}
		cfg.WaitPlayers = tr.Agents
		if cfg.Ticks == 0 {
			cfg.Ticks = uint32(tr.Ticks + tailTicks)
		}
		cfg.RoundSpawns = func(round, id int) game.Spawn {
			if round >= tr.Rounds() || id >= tr.Agents {
				return cfg.Spawns[id%len(cfg.Spawns)]
			}
			sp := tr.Spawn(round, id)
			return game.Spawn{Pos: geom.Vec3{X: sp.X, Y: sp.Y, Z: sp.Z}, Yaw: sp.Yaw}
		}
	}
	s, err := game.New(cfg)
	if err != nil {
		fail(err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	fmt.Fprintf(os.Stderr, "server: escutando em %s, logs em %s\n", cfg.Addr, cfg.LogDir)
	if err := s.Run(ctx); err != nil {
		fmt.Fprintln(os.Stderr, "server:", err)
		os.Exit(1)
	}
}
