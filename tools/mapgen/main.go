// Command mapgen gera maps/arena.json e maps/arena_flat.json.
//
// A arena é simétrica em X (time 0 a oeste, time 1 a leste) e tem:
// corredores e áreas abertas (três raias), salas de início, coberturas baixas
// (1,2 m, abaixo dos olhos) e altas (2,0 m), três níveis (0; 1,5; 3,0 m),
// blocos de acesso de 0,75 m, plataformas e uma passarela de 0,3 m de
// espessura a 3,0 m. Tudo dentro de ±32,767 m (quantização do snapshot).
//
// A variante plana mantém a planta e torna inacessíveis os elementos
// elevados: blocos, plataformas e a torre viram paredes de 5 m; a passarela
// some (sem a torre, ficaria inalcançável e só daria sombra).
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"

	"fpsac/internal/mapdata"
)

const (
	outerH = 8.0
	innerH = 5.0
	lowH   = 1.2
	highH  = 2.0
	step   = 0.75
	lvl1   = 1.5
	lvl2   = 3.0
	walkT  = 0.3
)

type builder struct{ boxes []mapdata.Box }

func (b *builder) add(name, tag string, x0, y0, z0, x1, y1, z1 float64) {
	b.boxes = append(b.boxes, mapdata.Box{Name: name, Tag: tag, Min: [3]float64{x0, y0, z0}, Max: [3]float64{x1, y1, z1}})
}

// sym acrescenta a caixa do lado oeste e o espelho dela no lado leste.
func (b *builder) sym(name, tag string, x0, y0, z0, x1, y1, z1 float64) {
	b.add(name+"_w", tag, x0, y0, z0, x1, y1, z1)
	b.add(name+"_e", tag, -x1, y0, z0, -x0, y1, z1)
}

func arena() *builder {
	b := &builder{}
	// Contorno: área interna x ∈ [−24, 24], z ∈ [−16, 16].
	b.add("outer_n", mapdata.TagWall, -25, 0, 16, 25, outerH, 17)
	b.add("outer_s", mapdata.TagWall, -25, 0, -17, 25, outerH, -16)
	b.add("outer_w", mapdata.TagWall, -25, 0, -16, -24, outerH, 16)
	b.add("outer_e", mapdata.TagWall, 24, 0, -16, 25, outerH, 16)

	// Sala de início: paredes com porta central de 4 m (z ∈ [−2, 2]).
	b.sym("spawn_wall_s", mapdata.TagWall, -16.5, 0, -8, -16, innerH, -2)
	b.sym("spawn_wall_n", mapdata.TagWall, -16.5, 0, 2, -16, innerH, 8)

	// Paredes longas que separam as três raias (norte, centro, sul).
	b.sym("lane_wall_n", mapdata.TagWall, -12, 0, 5, -4, innerH, 5.5)
	b.sym("lane_wall_s", mapdata.TagWall, -12, 0, -5.5, -4, innerH, -5)

	// Raia norte: sala fechada encostada no contorno, com porta de 2 m na
	// parede sul (x ∈ [−11,5; −9,5]), e corredor de 5 m entre a sala e a
	// parede da raia, com coberturas baixa e alta.
	b.sym("room_n_wall_w", mapdata.TagWall, -14.5, 0, 11, -14, innerH, 16)
	b.sym("room_n_wall_e", mapdata.TagWall, -8, 0, 11, -7.5, innerH, 16)
	b.sym("room_n_wall_s1", mapdata.TagWall, -14.5, 0, 10.5, -11.5, innerH, 11)
	b.sym("room_n_wall_s2", mapdata.TagWall, -9.5, 0, 10.5, -7.5, innerH, 11)
	b.sym("cover_n_low", mapdata.TagCover, -11, 0, 7, -10, lowH, 8)
	b.sym("cover_n_high", mapdata.TagCover, -6, 0, 8, -4.5, highH, 9.5)

	// Raia central: cobertura alta na saída da sala de início e baixa na
	// frente da torre.
	b.sym("cover_c_high", mapdata.TagCover, -13, 0, -1.5, -12, highH, 1.5)
	b.sym("cover_c_low", mapdata.TagCover, -9, 0, -1, -8, lowH, 1)

	// Raia sul: plataforma a 1,5 m com bloco de acesso de 0,75 m.
	b.sym("plat_s", mapdata.TagPlatform, -12, 0, -14, -7, lvl1, -10)
	b.sym("plat_s_block", mapdata.TagBlock, -7, 0, -12.5, -5.8, step, -11)
	b.sym("cover_s_high", mapdata.TagCover, -3, 0, -9, -1.5, highH, -7.5)

	// Torre central a 3,0 m com escada de blocos dos dois lados.
	b.add("tower", mapdata.TagPlatform, -2, 0, -2, 2, lvl2, 2)
	b.sym("tower_step1", mapdata.TagBlock, -5.6, 0, -1, -4.4, step, 1)
	b.sym("tower_step2", mapdata.TagBlock, -4.4, 0, -1, -3.2, 2*step, 1)
	b.sym("tower_step3", mapdata.TagBlock, -3.2, 0, -1, -2, 3*step, 1)

	// Passarela da torre até a plataforma norte, também a 3,0 m: quem anda
	// embaixo dela passa com 0,9 m de folga sobre a cabeça.
	b.add("walkway", mapdata.TagWalkway, -1, lvl2-walkT, 2, 1, lvl2, 12)
	b.add("plat_n", mapdata.TagPlatform, -3, 0, 12, 3, lvl2, 15)
	return b
}

func flat(src *builder) *builder {
	b := &builder{}
	for _, x := range src.boxes {
		switch x.Tag {
		case mapdata.TagWalkway:
			continue
		case mapdata.TagBlock, mapdata.TagPlatform:
			x.Tag = mapdata.TagWall
			x.Max[1] = innerH
		}
		b.boxes = append(b.boxes, x)
	}
	return b
}

// spawns: 16 por time, intercalados na ordem do id de jogador (par = time 0).
func spawns() []mapdata.Spawn {
	var west []mapdata.Spawn
	for _, x := range []float64{-23, -21.5, -20, -18.5} {
		for _, z := range []float64{-4.5, -1.5, 1.5, 4.5} {
			west = append(west, mapdata.Spawn{Team: 0, Pos: [3]float64{x, 0, z}, Yaw: 90})
		}
	}
	out := make([]mapdata.Spawn, 0, 32)
	for _, s := range west {
		e := s
		e.Team, e.Pos[0], e.Yaw = 1, -s.Pos[0], 270
		out = append(out, s, e)
	}
	return out
}

func write(dir, file string, m *mapdata.Map) error {
	sort.SliceStable(m.Boxes, func(i, j int) bool { return m.Boxes[i].Name < m.Boxes[j].Name })
	data, err := mapdata.Encode(m)
	if err != nil {
		return err
	}
	parsed, err := mapdata.Parse(data)
	if err != nil {
		return fmt.Errorf("%s inválido: %w", file, err)
	}
	if err := os.WriteFile(filepath.Join(dir, file), data, 0o644); err != nil {
		return err
	}
	fmt.Printf("%s: %d caixas, %d posições, hash %08x\n", file, len(m.Boxes), len(m.Spawns), parsed.Hash)
	return nil
}

func main() {
	dir := flag.String("out", "maps", "pasta de saída")
	flag.Parse()
	a := arena()
	levels := []float64{0, lvl1, lvl2}
	if err := write(*dir, "arena.json", &mapdata.Map{Name: "arena", Version: 1, Levels: levels, Boxes: a.boxes, Spawns: spawns()}); err != nil {
		fmt.Fprintln(os.Stderr, "mapgen:", err)
		os.Exit(1)
	}
	if err := write(*dir, "arena_flat.json", &mapdata.Map{Name: "arena_flat", Version: 1, Flat: true, Levels: []float64{0}, Boxes: flat(a).boxes, Spawns: spawns()}); err != nil {
		fmt.Fprintln(os.Stderr, "mapgen:", err)
		os.Exit(1)
	}
}
