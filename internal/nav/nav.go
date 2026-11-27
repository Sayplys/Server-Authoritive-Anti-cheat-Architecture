// Package nav é o grafo de navegação dos agentes: pontos caminháveis a cada
// Spacing metros em cada superfície (chão e topo das caixas), ligações de
// caminhada no mesmo nível e ligações de salto e de queda entre níveis.
//
// Toda ligação de salto ou de queda é validada pela própria simulação do
// servidor (internal/sim), e a de salto precisa funcionar com a decolagem
// atrasada em 0, 1 e 2 ticks (DEVELOPMENT_PLAN, Fase 2).
package nav

import (
	"container/heap"
	"math"
	"sort"

	"fpsac/internal/geom"
	"fpsac/internal/sim"
)

// Spacing é a distância entre pontos vizinhos (m).
const Spacing = 0.5

// Tipos de ligação.
const (
	Walk uint8 = iota
	Jump
	Drop
)

// JumpHoldTicks é por quantos ticks o botão de salto fica pressionado.
const JumpHoldTicks = 3

// MaxJumpDelay é o atraso de decolagem que toda ligação de salto tolera.
const MaxJumpDelay = 2

// Edge é uma ligação dirigida.
type Edge struct {
	To   int32
	Kind uint8
	Cost float32
}

// Node é um ponto caminhável (base do cilindro).
type Node struct {
	Pos   geom.Vec3
	Edges []Edge
}

// Graph é o grafo de navegação de um mapa.
type Graph struct {
	Nodes []Node
	// cell indexa os nós por célula XZ de lado Spacing, para busca do mais próximo.
	cell map[[2]int32][]int32
}

// Stats resume a construção.
type Stats struct {
	Nodes, Walk, Jump, Drop    int
	JumpTried, DropTried       int
	JumpRejected, DropRejected int
}

func key(x, z float64) [2]int32 {
	return [2]int32{int32(math.Floor(x / Spacing)), int32(math.Floor(z / Spacing))}
}

// Build constrói o grafo. allowJump = false omite as ligações de salto (mapa
// plano). As quedas continuam permitidas.
func Build(m *geom.Map, pp sim.Params, allowJump bool) (*Graph, Stats) {
	var st Stats
	g := &Graph{cell: map[[2]int32][]int32{}}
	r := pp.Avatar.R

	// Superfícies: chão e topo de cada caixa.
	minX, minZ, maxX, maxZ := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	tops := map[float64]bool{0: true}
	for _, b := range m.Boxes {
		minX, minZ = math.Min(minX, b.Min.X), math.Min(minZ, b.Min.Z)
		maxX, maxZ = math.Max(maxX, b.Max.X), math.Max(maxZ, b.Max.Z)
		tops[b.Max.Y] = true
	}
	heights := make([]float64, 0, len(tops))
	for h := range tops {
		heights = append(heights, h)
	}
	sort.Float64s(heights)

	// Nós: em cada ponto da grade, uma altura por superfície onde o
	// cilindro cabe e tem apoio exatamente naquela altura.
	for x := math.Ceil(minX/Spacing) * Spacing; x <= maxX; x += Spacing {
		for z := math.Ceil(minZ/Spacing) * Spacing; z <= maxZ; z += Spacing {
			for _, h := range heights {
				p := geom.Vec3{X: x, Y: h, Z: z}
				if m.Overlaps(p, pp.Avatar) {
					continue
				}
				if y, ok := m.Support(x, z, h, geom.Eps, r); !ok || math.Abs(y-h) > geom.Eps {
					continue
				}
				id := int32(len(g.Nodes))
				g.Nodes = append(g.Nodes, Node{Pos: p})
				k := key(x, z)
				g.cell[k] = append(g.cell[k], id)
			}
		}
	}
	st.Nodes = len(g.Nodes)

	// Ligações.
	for i := range g.Nodes {
		a := g.Nodes[i].Pos
		for _, j := range g.near(a, 1.5) {
			if int(j) == i {
				continue
			}
			b := g.Nodes[j].Pos
			d := math.Hypot(b.X-a.X, b.Z-a.Z)
			dy := b.Y - a.Y
			switch {
			case math.Abs(dy) <= geom.Eps:
				// Caminhada: 8 vizinhos, trecho sem obstáculo e com apoio.
				if d <= Spacing*math.Sqrt2+geom.Eps && walkable(m, pp, a, b) {
					g.Nodes[i].Edges = append(g.Nodes[i].Edges, Edge{To: j, Kind: Walk, Cost: float32(d)})
					st.Walk++
				}
			case dy > 0 && dy <= 0.75+geom.Eps && allowJump:
				if d > 1.25 || d < Spacing-geom.Eps {
					continue
				}
				st.JumpTried++
				ok := true
				for delay := 0; delay <= MaxJumpDelay && ok; delay++ {
					ok = Traverse(m, pp, a, b, true, delay)
				}
				if ok {
					g.Nodes[i].Edges = append(g.Nodes[i].Edges, Edge{To: j, Kind: Jump, Cost: float32(d) + 1})
					st.Jump++
				} else {
					st.JumpRejected++
				}
			case dy < 0:
				if d > 1.25 || d < Spacing-geom.Eps {
					continue
				}
				st.DropTried++
				if Traverse(m, pp, a, b, false, 0) {
					g.Nodes[i].Edges = append(g.Nodes[i].Edges, Edge{To: j, Kind: Drop, Cost: float32(d) + 0.5})
					st.Drop++
				} else {
					st.DropRejected++
				}
			}
		}
	}
	return g, st
}

// near devolve os nós a até radius (m) de p no plano XZ.
func (g *Graph) near(p geom.Vec3, radius float64) []int32 {
	var out []int32
	k := key(p.X, p.Z)
	n := int32(math.Ceil(radius/Spacing)) + 1
	for dx := -n; dx <= n; dx++ {
		for dz := -n; dz <= n; dz++ {
			for _, id := range g.cell[[2]int32{k[0] + dx, k[1] + dz}] {
				q := g.Nodes[id].Pos
				if math.Hypot(q.X-p.X, q.Z-p.Z) <= radius+geom.Eps {
					out = append(out, id)
				}
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

// Nearest devolve o nó mais próximo de p (no mesmo nível, se houver), ou -1.
func (g *Graph) Nearest(p geom.Vec3) int32 {
	best, bestD := int32(-1), math.Inf(1)
	for r := 1.0; r <= 4 && best < 0; r *= 2 {
		for _, id := range g.near(p, r) {
			q := g.Nodes[id].Pos
			d := math.Hypot(q.X-p.X, q.Z-p.Z) + 4*math.Abs(q.Y-p.Y)
			if d < bestD {
				best, bestD = id, d
			}
		}
	}
	return best
}

// walkable confere o trecho a→b no mesmo nível: ponto médio sem colisão e
// com apoio.
func walkable(m *geom.Map, pp sim.Params, a, b geom.Vec3) bool {
	mid := geom.Vec3{X: (a.X + b.X) / 2, Y: a.Y, Z: (a.Z + b.Z) / 2}
	if m.Overlaps(mid, pp.Avatar) {
		return false
	}
	y, ok := m.Support(mid.X, mid.Z, a.Y, geom.Eps, pp.Avatar.R)
	return ok && math.Abs(y-a.Y) <= geom.Eps
}

// Steer devolve o comando de movimento (m no referencial do yaw) que leva a
// posição atual em direção a target, reduzindo a magnitude perto do alvo
// para parar sobre ele.
func Steer(pp sim.Params, pos, target geom.Vec3, yaw float64) (mx, mz float64) {
	dx, dz := target.X-pos.X, target.Z-pos.Z
	d := math.Hypot(dx, dz)
	if d < 1e-9 {
		return 0, 0
	}
	mag := math.Min(1, d/(pp.VMax*pp.Dt()))
	wx, wz := dx/d*mag, dz/d*mag
	s, c := math.Sincos(yaw * math.Pi / 180)
	// Inverso de sim.Step: frente = (s, c), direita = (c, −s).
	return wx*c - wz*s, wx*s + wz*c
}

// Traverse simula o trajeto a→b a partir do repouso em a. Com jump, o botão
// é pressionado no tick delay e mantido por JumpHoldTicks. Sucesso: apoiado
// na altura de b e sobre b em até 96 ticks.
func Traverse(m *geom.Map, pp sim.Params, a, b geom.Vec3, jump bool, delay int) bool {
	pl := sim.Player{Pos: a, Grounded: true}
	for t := 0; t < 96; t++ {
		mx, mz := Steer(pp, pl.Pos, b, pl.Yaw)
		in := sim.Input{MX: mx, MZ: mz, Yaw: pl.Yaw, Jump: jump && t >= delay && t < delay+JumpHoldTicks}
		sim.Step(pp, m, &pl, in)
		if m.Overlaps(pl.Pos, pp.Avatar) {
			return false
		}
		if pl.Grounded && math.Abs(pl.Pos.Y-b.Y) <= geom.Eps &&
			math.Hypot(pl.Pos.X-b.X, pl.Pos.Z-b.Z) <= 1e-6 {
			return true
		}
		if pl.Grounded && pl.Pos.Y < math.Min(a.Y, b.Y)-geom.Eps {
			return false // caiu para um nível abaixo dos dois
		}
	}
	return false
}

// Path é a sequência de nós de um caminho.
type Path []int32

type item struct {
	id  int32
	f   float64
	idx int
}
type pq []*item

func (q pq) Len() int           { return len(q) }
func (q pq) Less(i, j int) bool { return q[i].f < q[j].f || (q[i].f == q[j].f && q[i].id < q[j].id) }
func (q pq) Swap(i, j int)      { q[i], q[j] = q[j], q[i]; q[i].idx = i; q[j].idx = j }
func (q *pq) Push(x any)        { it := x.(*item); it.idx = len(*q); *q = append(*q, it) }
func (q *pq) Pop() any          { old := *q; it := old[len(old)-1]; *q = old[:len(old)-1]; return it }

// Find devolve o caminho mais curto de from a to (A*), ou nil.
func (g *Graph) Find(from, to int32) Path {
	if from < 0 || to < 0 {
		return nil
	}
	n := len(g.Nodes)
	gs := make([]float64, n)
	prev := make([]int32, n)
	for i := range gs {
		gs[i], prev[i] = math.Inf(1), -1
	}
	goal := g.Nodes[to].Pos
	h := func(id int32) float64 {
		p := g.Nodes[id].Pos
		return math.Hypot(p.X-goal.X, p.Z-goal.Z)
	}
	gs[from] = 0
	q := &pq{{id: from, f: h(from)}}
	closed := make([]bool, n)
	for q.Len() > 0 {
		cur := heap.Pop(q).(*item).id
		if cur == to {
			var p Path
			for c := to; c >= 0; c = prev[c] {
				p = append(p, c)
			}
			for i, j := 0, len(p)-1; i < j; i, j = i+1, j-1 {
				p[i], p[j] = p[j], p[i]
			}
			return p
		}
		if closed[cur] {
			continue
		}
		closed[cur] = true
		for _, e := range g.Nodes[cur].Edges {
			ng := gs[cur] + float64(e.Cost)
			if ng < gs[e.To] {
				gs[e.To], prev[e.To] = ng, cur
				heap.Push(q, &item{id: e.To, f: ng + h(e.To)})
			}
		}
	}
	return nil
}

// EdgeKind devolve o tipo da ligação a→b.
func (g *Graph) EdgeKind(a, b int32) (uint8, bool) {
	for _, e := range g.Nodes[a].Edges {
		if e.To == b {
			return e.Kind, true
		}
	}
	return 0, false
}

// Follower gera, tick a tick, o comando de movimento que percorre um caminho.
// O agente para exatamente sobre cada nó antes de seguir, e numa ligação de
// salto pressiona o botão por JumpHoldTicks a partir do nó de origem, como na
// validação da ligação.
type Follower struct {
	g        *Graph
	path     Path
	i        int
	jumpLeft int
	approach bool // ainda indo até path[0]
}

// NewFollower começa a percorrer path: primeiro vai em linha reta até
// path[0] (o nó mais próximo de onde o agente está), depois segue o caminho.
func NewFollower(g *Graph, path Path) *Follower { return &Follower{g: g, path: path, approach: true} }

// Done indica se o caminho terminou.
func (f *Follower) Done() bool { return !f.approach && f.i >= len(f.path)-1 }

// Target devolve o próximo nó do caminho.
func (f *Follower) Target() geom.Vec3 {
	if f.approach {
		return f.g.Nodes[f.path[0]].Pos
	}
	if f.Done() {
		return f.g.Nodes[f.path[len(f.path)-1]].Pos
	}
	return f.g.Nodes[f.path[f.i+1]].Pos
}

func at(pl *sim.Player, p geom.Vec3) bool {
	return pl.Grounded && math.Abs(pl.Pos.Y-p.Y) <= geom.Eps && math.Hypot(pl.Pos.X-p.X, pl.Pos.Z-p.Z) <= 1e-6
}

// Input devolve o movimento e o botão de salto do próximo tick.
func (f *Follower) Input(pp sim.Params, pl *sim.Player) (mx, mz float64, jump bool) {
	if f.approach && at(pl, f.g.Nodes[f.path[0]].Pos) {
		f.approach = false
	}
	if f.approach {
		mx, mz = Steer(pp, pl.Pos, f.Target(), pl.Yaw)
		return mx, mz, false
	}
	for !f.Done() && at(pl, f.g.Nodes[f.path[f.i+1]].Pos) {
		f.i++
		f.jumpLeft = 0
	}
	if f.Done() {
		return 0, 0, false
	}
	a := f.g.Nodes[f.path[f.i]].Pos
	if k, _ := f.g.EdgeKind(f.path[f.i], f.path[f.i+1]); k == Jump && f.jumpLeft == 0 && at(pl, a) {
		f.jumpLeft = JumpHoldTicks
	}
	if f.jumpLeft > 0 {
		jump = true
		f.jumpLeft--
	}
	mx, mz = Steer(pp, pl.Pos, f.Target(), pl.Yaw)
	return mx, mz, jump
}

// NearestReachable devolve o nó mais próximo de p no plano XZ, no nível de p
// (±0,8 m), cujo trecho reto até p não é bloqueado segundo blocked. Procura
// até 4 m; −1 se não houver.
func (g *Graph) NearestReachable(p geom.Vec3, blocked func(a, b geom.Vec3) bool) int32 {
	ids := g.near(p, 4)
	sort.SliceStable(ids, func(i, j int) bool {
		a, b := g.Nodes[ids[i]].Pos, g.Nodes[ids[j]].Pos
		return math.Hypot(a.X-p.X, a.Z-p.Z) < math.Hypot(b.X-p.X, b.Z-p.Z)
	})
	for _, id := range ids {
		q := g.Nodes[id].Pos
		if math.Abs(q.Y-p.Y) > 0.8 {
			continue
		}
		if !blocked(p, q) {
			return id
		}
	}
	return -1
}
