// Command sentinelfixture gera a cena do ensaio de varredura de memória
// (METODOLOGIA.md, 3.4.3 d; Fase 5): quatro jogadores parados, em que, para o
// observador 0, o oponente 1 está visível e o oponente 3 está estritamente
// ocluso (atrás de uma parede, dentro do campo de visão). O jogador 2 é aliado
// do observador e fica longe. As posições são escolhidas com o próprio filtro
// FoW do servidor.
//
//	sentinelfixture -map maps/arena.json -ticks 1280 -out /tmp/sentinel.trace
//
// Depois: server -fow -sentinel 1,3 com esse traço; o cliente observador deve
// ter na memória a sentinela de 1 e não a de 3 (com -fow), e as duas sem -fow.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"math"
	"os"

	"fpsac/internal/geom"
	"fpsac/internal/mapdata"
	"fpsac/internal/sim"
	"fpsac/internal/trace"
	"fpsac/server/internal/fow"
)

type pick struct {
	X, Z, Yaw float64
}

func main() {
	mapFile := flag.String("map", "maps/arena.json", "mapa")
	ticks := flag.Int("ticks", 1280, "duração em ticks (uma rodada no máximo)")
	out := flag.String("out", "sentinel.trace", "traço de saída")
	flag.Parse()
	fail := func(err error) { fmt.Fprintln(os.Stderr, "sentinelfixture:", err); os.Exit(1) }
	if *ticks > 1920 {
		fail(fmt.Errorf("-ticks %d passa de uma rodada (1920)", *ticks))
	}
	md, err := mapdata.Load(*mapFile)
	if err != nil {
		fail(err)
	}
	m := md.Geom()
	pp := sim.Default()
	f := fow.New(fow.Default(), pp, m)

	free := func(x, z float64) bool {
		return !m.Overlaps(geom.Vec3{X: x, Z: z}, geom.Cylinder{R: pp.Avatar.R + 0.1, H: pp.Avatar.H})
	}
	actor := func(p pick) fow.Actor { return fow.Actor{Pos: geom.Vec3{X: p.X, Z: p.Z}, Yaw: p.Yaw} }
	var x0, x1, z0, z1 = math.Inf(1), math.Inf(-1), math.Inf(1), math.Inf(-1)
	for _, b := range m.Boxes {
		x0, x1 = math.Min(x0, b.Min.X), math.Max(x1, b.Max.X)
		z0, z1 = math.Min(z0, b.Min.Z), math.Max(z1, b.Max.Z)
	}

	// Busca determinística: o primeiro observador (grade de 1 m, 4 yaws) com um
	// oponente visível a 4–10 m e um ocluso a 4–12 m dentro do campo de visão.
	var obs, vis, occ pick
	found := false
search:
	for x := math.Ceil(x0) + 1; x < x1-1; x++ {
		for z := math.Ceil(z0) + 1; z < z1-1; z++ {
			if !free(x, z) {
				continue
			}
			for _, yaw := range []float64{0, 90, 180, 270} {
				o := pick{x, z, yaw}
				oa := actor(o)
				var gotVis, gotOcc bool
				for dx := -12.0; dx <= 12 && !(gotVis && gotOcc); dx += 0.5 {
					for dz := -12.0; dz <= 12 && !(gotVis && gotOcc); dz += 0.5 {
						d := math.Hypot(dx, dz)
						tx, tz := x+dx, z+dz
						if d < 4 || d > 12 || tx < x0+1 || tx > x1-1 || tz < z0+1 || tz > z1-1 || !free(tx, tz) {
							continue
						}
						t := pick{tx, tz, 0}
						ta := actor(t)
						st := f.Classify(&oa, &ta)
						if !gotVis && st == fow.Visible && d <= 10 {
							vis, gotVis = t, true
						} else if !gotOcc && st == fow.Occluded && (!gotVis || math.Hypot(tx-vis.X, tz-vis.Z) > 2) {
							occ, gotOcc = t, true
						}
					}
				}
				if gotVis && gotOcc {
					obs, found = o, true
					break search
				}
			}
		}
	}
	if !found {
		fail(fmt.Errorf("nenhuma cena encontrada no mapa"))
	}
	// Aliado: o primeiro ponto livre a mais de 6 m de todos.
	var ally pick
	for x := math.Ceil(x0) + 1; x < x1-1 && ally == (pick{}); x++ {
		for z := math.Ceil(z0) + 1; z < z1-1; z++ {
			if free(x, z) && math.Hypot(x-obs.X, z-obs.Z) > 6 && math.Hypot(x-vis.X, z-vis.Z) > 6 && math.Hypot(x-occ.X, z-occ.Z) > 6 {
				ally = pick{x, z, 0}
				break
			}
		}
	}

	players := []pick{obs, vis, ally, occ}
	tr, err := trace.New(trace.Header{Agents: 4, Ticks: *ticks, RoundTicks: 1920, Seed: 0, MapHash: md.Hash})
	if err != nil {
		fail(err)
	}
	for a, p := range players {
		tr.SetSpawn(0, a, trace.Spawn{X: p.X, Z: p.Z, Yaw: p.Yaw})
		for t := 1; t <= *ticks; t++ {
			tr.SetCmd(t, a, trace.Cmd{Yaw: float32(p.Yaw), X: float32(p.X), Z: float32(p.Z)})
		}
	}
	if err := os.WriteFile(*out, tr.Bytes(), 0o644); err != nil {
		fail(err)
	}
	oa := actor(obs)
	va, ca := actor(vis), actor(occ)
	desc := map[string]any{
		"trace": *out, "map_hash": fmt.Sprintf("%08x", md.Hash),
		"observer": obs, "visible_opponent": vis, "ally": ally, "occluded_opponent": occ,
		"state_visible": f.Classify(&oa, &va).String(), "state_occluded": f.Classify(&oa, &ca).String(),
		"sentinel_ids": []int{1, 3},
	}
	b, _ := json.MarshalIndent(desc, "", "  ")
	os.WriteFile(*out+".json", append(b, '\n'), 0o644)
	fmt.Println(string(b))
}
