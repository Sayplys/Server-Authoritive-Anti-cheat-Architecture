package tracegen

import (
	"bytes"
	"math"
	"testing"

	"fpsac/internal/mapdata"
	"fpsac/internal/proto"
	"fpsac/internal/sim"
	"fpsac/internal/trace"
)

func gen(t *testing.T, mapFile string, agents int, seed uint64, noJump bool) (*Generator, *trace.Trace) {
	t.Helper()
	md, err := mapdata.Load("../../maps/" + mapFile)
	if err != nil {
		t.Fatal(err)
	}
	g := NewGenerator(md, sim.Default(), !noJump)
	tr, err := g.Generate(Config{Map: md, Agents: agents, Ticks: 2 * 1920, RoundTicks: 1920, Seed: seed, NoJump: noJump, Params: sim.Default()})
	if err != nil {
		t.Fatal(err)
	}
	return g, tr
}

func TestDeterministic(t *testing.T) {
	_, a := gen(t, "arena.json", 8, 7, false)
	_, b := gen(t, "arena.json", 8, 7, false)
	_, c := gen(t, "arena.json", 8, 8, false)
	if !bytes.Equal(a.Bytes(), b.Bytes()) {
		t.Fatal("mesma semente gerou arquivos diferentes")
	}
	if bytes.Equal(a.Bytes(), c.Bytes()) {
		t.Fatal("sementes diferentes geraram o mesmo arquivo")
	}
	if _, err := trace.Parse(a.Bytes()); err != nil {
		t.Fatal(err)
	}
}

// Reaplicar os comandos do traço na simulação, a partir das posições de
// início, reproduz a posição esperada de cada tick (é o que o servidor faz
// sem perda). Também confere ω_traço e que os agentes andam, atiram e saltam.
func TestReplayMatchesExpected(t *testing.T) {
	g, tr := gen(t, "arena.json", 16, 3, false)
	pp := sim.Default()
	maxTurn := OmegaTrace*pp.Dt() + 1e-3
	players := make([]sim.Player, tr.Agents)
	dist := make([]float64, tr.Agents)
	fires, jumps := 0, 0
	for tick := 1; tick <= tr.Ticks; tick++ {
		for a := 0; a < tr.Agents; a++ {
			if tr.RoundStart(tick) {
				s := tr.Spawn(tr.RoundOf(tick), a)
				players[a] = sim.Player{Pos: g.md.Spawns[0].Vec(), Yaw: s.Yaw, Grounded: true}
				players[a].Pos.X, players[a].Pos.Y, players[a].Pos.Z = s.X, s.Y, s.Z
			}
			c := tr.Cmd(tick, a)
			prev := players[a]
			if d := math.Abs(sim.AngleDelta(prev.Yaw, sim.WrapYaw(float64(c.Yaw)))); d > maxTurn {
				t.Fatalf("tick %d agente %d: giro de %.3f° > ω_traço", tick, a, d)
			}
			sim.Step(pp, g.m, &players[a], sim.Input{
				MX: float64(c.MX), MZ: float64(c.MZ), Yaw: float64(c.Yaw), Pitch: float64(c.Pitch),
				Jump: c.Buttons&proto.ButtonJump != 0,
			})
			p := players[a].Pos
			if math.Abs(p.X-float64(c.X)) > 1e-5 || math.Abs(p.Y-float64(c.Y)) > 1e-5 || math.Abs(p.Z-float64(c.Z)) > 1e-5 {
				t.Fatalf("tick %d agente %d: reprodução %v, esperado (%g, %g, %g)", tick, a, p, c.X, c.Y, c.Z)
			}
			if g.m.Overlaps(p, pp.Avatar) {
				t.Fatalf("tick %d agente %d: dentro da geometria", tick, a)
			}
			dist[a] += math.Hypot(p.X-prev.Pos.X, p.Z-prev.Pos.Z)
			if c.Buttons&proto.ButtonFire != 0 {
				fires++
			}
			if c.Buttons&proto.ButtonJump != 0 {
				jumps++
			}
		}
	}
	for a, d := range dist {
		if d < 20 {
			t.Errorf("agente %d andou só %.1f m em 60 s", a, d)
		}
	}
	if fires == 0 || jumps == 0 {
		t.Errorf("sem combate (%d disparos) ou sem salto (%d)", fires, jumps)
	}
	t.Logf("disparos %d, ticks com salto %d, distância média %.0f m", fires, jumps, mean(dist))
}

func TestFlatNoJump(t *testing.T) {
	_, tr := gen(t, "arena_flat.json", 8, 1, true)
	for tick := 1; tick <= tr.Ticks; tick++ {
		for a := 0; a < tr.Agents; a++ {
			if tr.Cmd(tick, a).Buttons&proto.ButtonJump != 0 {
				t.Fatalf("salto no mapa plano, tick %d agente %d", tick, a)
			}
		}
	}
}

func mean(v []float64) float64 {
	s := 0.0
	for _, x := range v {
		s += x
	}
	return s / float64(len(v))
}

// Com 16 agentes, o comportamento mistura os estados, os agentes alcançam
// destinos elevados e quase não travam.
func TestBehaviorMix(t *testing.T) {
	md, err := mapdata.Load("../../maps/arena.json")
	if err != nil {
		t.Fatal(err)
	}
	g := NewGenerator(md, sim.Default(), true)
	_, bh, err := g.GenerateStats(Config{Map: md, Agents: 16, Ticks: 11520, RoundTicks: 1920, Seed: 1, Params: sim.Default()})
	if err != nil {
		t.Fatal(err)
	}
	tot := 0
	for _, v := range bh.Ticks {
		tot += v
	}
	share := func(m mode) float64 { return float64(bh.Ticks[m]) / float64(tot) }
	t.Logf("patrulha %.2f combate %.2f cobertura %.2f peek %.2f; destinos %d alcançados %d (elevados %d); travamentos %d",
		share(patrol), share(combat), share(cover), share(peek), bh.Goals, bh.Reached, bh.ReachedElevated, bh.Stuck)
	if share(patrol) < 0.3 || share(combat) < 0.1 || share(cover) < 0.05 {
		t.Errorf("mistura de estados desequilibrada")
	}
	if bh.ReachedElevated == 0 || float64(bh.Stuck) > 0.1*float64(bh.Goals) {
		t.Errorf("sem destinos elevados alcançados ou travamentos demais")
	}
}
