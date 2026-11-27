package nav

import (
	"math"
	"testing"

	"fpsac/internal/geom"
	"fpsac/internal/mapdata"
	"fpsac/internal/sim"
)

func load(t *testing.T, f string) (*mapdata.Map, *geom.Map) {
	t.Helper()
	m, err := mapdata.Load("../../maps/" + f)
	if err != nil {
		t.Fatal(err)
	}
	return m, m.Geom()
}

func TestTraverseJumpOntoBlock(t *testing.T) {
	pp := sim.Default()
	m := &geom.Map{Boxes: []geom.AABB{{Min: geom.Vec3{X: 1, Z: -1}, Max: geom.Vec3{X: 2, Y: 0.75, Z: 1}}}}
	a, b := geom.Vec3{X: 0.5}, geom.Vec3{X: 1.5, Y: 0.75}
	for delay := 0; delay <= MaxJumpDelay; delay++ {
		if !Traverse(m, pp, a, b, true, delay) {
			t.Fatalf("salto com atraso %d falhou", delay)
		}
	}
	if Traverse(m, pp, a, b, false, 0) {
		t.Fatal("subir 0,75 m sem saltar deveria falhar")
	}
	if !Traverse(m, pp, b, a, false, 0) {
		t.Fatal("descer do bloco deveria funcionar")
	}
}

func follow(t *testing.T, g *Graph, m *geom.Map, pp sim.Params, from geom.Vec3, goal int32) sim.Player {
	t.Helper()
	start := g.Nearest(from)
	path := g.Find(start, goal)
	if path == nil {
		t.Fatalf("sem caminho de %v até %v", g.Nodes[start].Pos, g.Nodes[goal].Pos)
	}
	pl := sim.Player{Pos: g.Nodes[start].Pos, Grounded: true}
	f := NewFollower(g, path)
	for tick := 0; tick < 64*60 && !(f.Done() && at(&pl, g.Nodes[goal].Pos)); tick++ {
		mx, mz, jump := f.Input(pp, &pl)
		sim.Step(pp, m, &pl, sim.Input{MX: mx, MZ: mz, Yaw: pl.Yaw, Jump: jump})
		if m.Overlaps(pl.Pos, pp.Avatar) {
			t.Fatalf("invadiu a geometria em %v", pl.Pos)
		}
	}
	return pl
}

// De uma posição de início de cada time até cada nível elevado do mapa.
func TestReachElevatedLevels(t *testing.T) {
	pp := sim.Default()
	md, m := load(t, "arena.json")
	g, st := Build(m, pp, true)
	t.Logf("nós %d, caminhada %d, salto %d (de %d), queda %d (de %d)",
		st.Nodes, st.Walk, st.Jump, st.JumpTried, st.Drop, st.DropTried)
	if st.Jump == 0 || st.Drop == 0 {
		t.Fatal("sem ligações de salto ou de queda")
	}
	goals := map[string]geom.Vec3{
		"torre":             {X: 0, Y: 3, Z: 0},
		"plataforma norte":  {X: 0, Y: 3, Z: 13.5},
		"plataforma sul w":  {X: -9.5, Y: 1.5, Z: -12},
		"plataforma sul e":  {X: 9.5, Y: 1.5, Z: -12},
		"meio da passarela": {X: 0, Y: 3, Z: 7},
		"sala norte e":      {X: 11, Y: 0, Z: 13.5},
	}
	for _, sp := range md.Spawns[:2] {
		for name, p := range goals {
			goal := g.Nearest(p)
			if goal < 0 || math.Abs(g.Nodes[goal].Pos.Y-p.Y) > geom.Eps {
				t.Fatalf("%s: sem nó no nível certo", name)
			}
			pl := follow(t, g, m, pp, sp.Vec(), goal)
			if !at(&pl, g.Nodes[goal].Pos) {
				t.Errorf("time %d não chegou a %s: parou em %v", sp.Team, name, pl.Pos)
			}
		}
	}
}

func TestFlatHasNoJumps(t *testing.T) {
	_, m := load(t, "arena_flat.json")
	_, st := Build(m, sim.Default(), false)
	if st.Jump != 0 || st.JumpTried != 0 {
		t.Fatalf("mapa plano com saltos: %+v", st)
	}
}
