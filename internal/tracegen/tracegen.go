// Package tracegen gera traços de comandos offline (protocol/TRACES.md).
//
// Cada agente segue uma máquina de estados — patrulha, combate, cobertura e
// jump-peek — e decide só por linha de visada sobre a geometria estática
// (METODOLOGIA.md, 3.4.1). A rotação respeita ω_traço = 600°/s, abaixo do
// ω_max do servidor, para que comandos legítimos nunca sejam truncados.
// Determinístico: mesma semente, mesmo arquivo.
package tracegen

import (
	"math"
	"math/rand/v2"

	"fpsac/internal/geom"
	"fpsac/internal/mapdata"
	"fpsac/internal/nav"
	"fpsac/internal/proto"
	"fpsac/internal/sim"
	"fpsac/internal/trace"
)

// Parâmetros de comportamento (projeto).
const (
	OmegaTrace     = 600.0 // graus/s
	DecisionEvery  = 4     // ticks entre decisões de visada
	ViewHalfAngle  = 60.0  // graus: meia-abertura do cone de atenção
	ViewRange      = 40.0  // m
	AimTolerance   = 5.0   // graus para disparar
	CoverRadius    = 8.0   // m
	StuckTicks     = 64
	CenterBias     = 0.7 // probabilidade de patrulhar o centro ou o lado inimigo
	ElevatedBias   = 0.3 // probabilidade de o destino ser um nó elevado (y > 0)
	PitchLimit     = 60.0
	PushChance     = 0.5 // ao fim de um combate, chance de avançar em vez de buscar cobertura
	EyeHeight      = 1.6
	CenterHeight   = 0.9
	StrafeMagnitud = 0.6
)

// Config descreve um traço.
type Config struct {
	Map        *mapdata.Map
	Agents     int
	Ticks      int
	RoundTicks int
	Seed       uint64
	NoJump     bool
	Params     sim.Params
}

type mode uint8

const (
	patrol mode = iota
	combat
	cover
	peek
)

type agent struct {
	id, team  int
	pl        sim.Player
	rng       *rand.Rand
	mode      mode
	follower  *nav.Follower
	enemy     int
	lastSeen  int
	until     int
	strafe    float64
	strafeEnd int
	coverNode int32
	goal      int32 // destino de patrulha em andamento (−1 = nenhum)
	pushUntil int   // até este tick, patrulha atirando em vez de parar para combater
	aiming    bool  // mirando um inimigo visível neste intervalo de decisão
	bh        *Behavior
	sc        *geom.Scratch
	lastPos   geom.Vec3
	stuckAt   int
	lookYaw   float64
	lookPitch float64
	fire      bool
	peekJump  int
}

// Generator guarda o grafo e o índice de um mapa, para gerar vários traços.
type Generator struct {
	md       *mapdata.Map
	m        *geom.Map
	ix       *geom.Index
	g        *nav.Graph
	nodes    []int32 // nós candidatos a destino de patrulha
	elevated []int32 // os mesmos, só acima do chão
	pp       sim.Params
	Stats    nav.Stats
	// Reachable é o número de nós alcançáveis a partir das posições de início.
	Reachable int
}

// NewGenerator constrói o grafo de navegação do mapa.
func NewGenerator(md *mapdata.Map, pp sim.Params, allowJump bool) *Generator {
	m := md.Geom()
	g, st := nav.Build(m, pp, allowJump)
	gen := &Generator{md: md, m: m, ix: geom.NewIndex(m, 2), g: g, pp: pp, Stats: st}
	// Destinos: só nós alcançáveis a partir das posições de início (busca em
	// largura). Exclui, por exemplo, o topo das paredes.
	seen := make([]bool, len(g.Nodes))
	var queue []int32
	for _, s := range md.Spawns {
		if n := g.Nearest(s.Vec()); n >= 0 && !seen[n] {
			seen[n] = true
			queue = append(queue, n)
		}
	}
	for len(queue) > 0 {
		n := queue[0]
		queue = queue[1:]
		for _, e := range g.Nodes[n].Edges {
			if !seen[e.To] {
				seen[e.To] = true
				queue = append(queue, e.To)
			}
		}
	}
	for i := range g.Nodes {
		if !seen[i] {
			continue
		}
		gen.nodes = append(gen.nodes, int32(i))
		if g.Nodes[i].Pos.Y > geom.Eps {
			gen.elevated = append(gen.elevated, int32(i))
		}
	}
	gen.Reachable = len(gen.nodes)
	return gen
}

func f32(v float64) float64 { return float64(float32(v)) }

func clampTurn(from, to, max float64) float64 {
	d := sim.AngleDelta(from, to)
	return from + math.Max(-max, math.Min(max, d))
}

func eye(p geom.Vec3) geom.Vec3    { return geom.Vec3{X: p.X, Y: p.Y + EyeHeight, Z: p.Z} }
func center(p geom.Vec3) geom.Vec3 { return geom.Vec3{X: p.X, Y: p.Y + CenterHeight, Z: p.Z} }

func yawTo(from, to geom.Vec3) float64 {
	return sim.WrapYaw(math.Atan2(to.X-from.X, to.Z-from.Z) * 180 / math.Pi)
}

func pitchTo(from, to geom.Vec3) float64 {
	d := math.Hypot(to.X-from.X, to.Z-from.Z)
	return math.Atan2(to.Y-from.Y, d) * 180 / math.Pi
}

// Behavior resume o comportamento de um traço (agente-ticks por estado e
// destinos de patrulha).
type Behavior struct {
	// Ticks conta agente-ticks em patrulha, combate, cobertura e jump-peek.
	Ticks                    [4]int // patrulha, combate, cobertura, jump-peek
	Goals, GoalsElevated     int
	Reached, ReachedElevated int
	Replans, Stuck           int
}

// Generate produz um traço.
func (gen *Generator) Generate(cfg Config) (*trace.Trace, error) {
	tr, _, err := gen.GenerateStats(cfg)
	return tr, err
}

// GenerateStats produz um traço e as estatísticas de comportamento.
func (gen *Generator) GenerateStats(cfg Config) (*trace.Trace, Behavior, error) {
	var bh Behavior
	flags := uint32(0)
	if cfg.NoJump {
		flags |= trace.FlagNoJump
	}
	tr, err := trace.New(trace.Header{
		Agents: cfg.Agents, Ticks: cfg.Ticks, RoundTicks: cfg.RoundTicks,
		Seed: cfg.Seed, MapHash: gen.md.Hash, Flags: flags,
	})
	if err != nil {
		return nil, bh, err
	}
	pp := gen.pp
	sc := gen.ix.NewScratch()
	agents := make([]*agent, cfg.Agents)
	for a := range agents {
		agents[a] = &agent{id: a, team: a % 2, rng: rand.New(rand.NewPCG(cfg.Seed, uint64(a)+1<<32)), bh: &bh, sc: sc}
	}
	maxTurn := OmegaTrace * pp.Dt()

	for tick := 1; tick <= cfg.Ticks; tick++ {
		if tr.RoundStart(tick) {
			gen.respawn(tr, agents, tr.RoundOf(tick), cfg.Seed)
		}
		if (tick-1)%DecisionEvery == 0 {
			for _, ag := range agents {
				gen.decide(ag, agents, tick, sc)
			}
		}
		for _, ag := range agents {
			bh.Ticks[ag.mode]++
			mx, mz, jump := gen.move(ag, tick)
			if cfg.NoJump {
				jump = false
			}
			yaw := sim.WrapYaw(clampTurn(ag.pl.Yaw, ag.lookYaw, maxTurn))
			pitch := ag.pl.Pitch + math.Max(-maxTurn, math.Min(maxTurn, ag.lookPitch-ag.pl.Pitch))
			in := sim.Input{MX: f32(mx), MZ: f32(mz), Yaw: f32(yaw), Pitch: f32(pitch), Jump: jump}
			sim.Step(pp, gen.m, &ag.pl, in)
			var buttons uint8
			if jump {
				buttons |= proto.ButtonJump
			}
			if ag.fire {
				buttons |= proto.ButtonFire
			}
			tr.SetCmd(tick, ag.id, trace.Cmd{
				MX: float32(in.MX), MZ: float32(in.MZ), Yaw: float32(in.Yaw), Pitch: float32(in.Pitch),
				Buttons: buttons,
				X:       float32(ag.pl.Pos.X), Y: float32(ag.pl.Pos.Y), Z: float32(ag.pl.Pos.Z),
			})
		}
	}
	return tr, bh, nil
}

// respawn reposiciona todos no início da rodada, sorteando as posições de
// cada time entre as do mapa.
func (gen *Generator) respawn(tr *trace.Trace, agents []*agent, round int, seed uint64) {
	r := rand.New(rand.NewPCG(seed, uint64(round)+1<<40))
	var slots [2][]mapdata.Spawn
	for _, s := range gen.md.Spawns {
		slots[s.Team] = append(slots[s.Team], s)
	}
	for team := range slots {
		r.Shuffle(len(slots[team]), func(i, j int) { slots[team][i], slots[team][j] = slots[team][j], slots[team][i] })
	}
	for _, ag := range agents {
		s := slots[ag.team][ag.id/2]
		ag.pl = sim.Player{Pos: s.Vec(), Yaw: s.Yaw, Grounded: true}
		ag.mode, ag.follower, ag.fire, ag.goal = patrol, nil, false, -1
		ag.lookYaw, ag.lookPitch = s.Yaw, 0
		ag.lastPos, ag.stuckAt = ag.pl.Pos, 0
		tr.SetSpawn(round, ag.id, trace.Spawn{X: s.Pos[0], Y: s.Pos[1], Z: s.Pos[2], Yaw: s.Yaw})
	}
}

// visibleEnemy devolve o inimigo visível mais próximo dentro do cone de
// atenção, ou −1.
func (gen *Generator) visibleEnemy(ag *agent, agents []*agent, sc *geom.Scratch) int {
	best, bestD := -1, math.Inf(1)
	e := eye(ag.pl.Pos)
	for _, o := range agents {
		if o.team == ag.team {
			continue
		}
		d := math.Hypot(o.pl.Pos.X-ag.pl.Pos.X, o.pl.Pos.Z-ag.pl.Pos.Z)
		if d > ViewRange || d >= bestD {
			continue
		}
		if math.Abs(sim.AngleDelta(ag.pl.Yaw, yawTo(ag.pl.Pos, o.pl.Pos))) > ViewHalfAngle {
			continue
		}
		if !gen.ix.Blocked(e, eye(o.pl.Pos), sc) || !gen.ix.Blocked(e, center(o.pl.Pos), sc) {
			best, bestD = o.id, d
		}
	}
	return best
}

// startNode é o nó mais próximo com trecho reto livre até o agente (o
// cilindro passa: testa na altura do centro e a 0,3 m do chão).
func (gen *Generator) startNode(p geom.Vec3, sc *geom.Scratch) int32 {
	blocked := func(a, b geom.Vec3) bool {
		for _, h := range [2]float64{0.3, CenterHeight} {
			if gen.ix.Blocked(geom.Vec3{X: a.X, Y: a.Y + h, Z: a.Z}, geom.Vec3{X: b.X, Y: b.Y + h, Z: b.Z}, sc) {
				return true
			}
		}
		return false
	}
	if n := gen.g.NearestReachable(p, blocked); n >= 0 {
		return n
	}
	return gen.g.Nearest(p)
}

func (gen *Generator) pathTo(ag *agent, goal int32) bool {
	start := gen.startNode(ag.pl.Pos, ag.sc)
	if start < 0 || goal < 0 {
		return false
	}
	p := gen.g.Find(start, goal)
	if p == nil {
		return false
	}
	// Do ponto atual até o primeiro nó, e depois o caminho.
	ag.follower = nav.NewFollower(gen.g, p)
	return true
}

func (gen *Generator) patrolGoal(ag *agent) {
	// Retoma o destino interrompido por combate ou cobertura.
	if ag.goal >= 0 && gen.pathTo(ag, ag.goal) {
		return
	}
	ag.goal = -1
	pool := gen.nodes
	if len(gen.elevated) > 0 && ag.rng.Float64() < ElevatedBias {
		pool = gen.elevated
	}
	for try := 0; try < 8; try++ {
		n := pool[ag.rng.IntN(len(pool))]
		x := gen.g.Nodes[n].Pos.X
		enemySide := (ag.team == 0 && x > -4) || (ag.team == 1 && x < 4)
		if ag.rng.Float64() < CenterBias && !enemySide {
			continue
		}
		if gen.pathTo(ag, n) {
			ag.goal = n
			ag.bh.Goals++
			if gen.g.Nodes[n].Pos.Y > geom.Eps {
				ag.bh.GoalsElevated++
			}
			return
		}
	}
}

func (gen *Generator) coverNode(ag *agent, from geom.Vec3, sc *geom.Scratch) int32 {
	start := gen.startNode(ag.pl.Pos, sc)
	if start < 0 {
		return -1
	}
	best, bestD := int32(-1), math.Inf(1)
	p0 := gen.g.Nodes[start].Pos
	for i := range gen.g.Nodes {
		q := gen.g.Nodes[i].Pos
		d := math.Hypot(q.X-p0.X, q.Z-p0.Z)
		if d > CoverRadius || d >= bestD || math.Abs(q.Y-p0.Y) > geom.Eps || len(gen.g.Nodes[i].Edges) == 0 {
			continue
		}
		if gen.ix.Blocked(from, eye(q), sc) && gen.ix.Blocked(from, center(q), sc) {
			best, bestD = int32(i), d
		}
	}
	return best
}

// decide atualiza o estado do agente (a cada DecisionEvery ticks).
func (gen *Generator) decide(ag *agent, agents []*agent, tick int, sc *geom.Scratch) {
	seen := gen.visibleEnemy(ag, agents, sc)
	if seen >= 0 {
		ag.lastSeen = tick
	}
	switch ag.mode {
	case patrol:
		if seen >= 0 && tick >= ag.pushUntil {
			ag.mode, ag.enemy, ag.follower = combat, seen, nil
			ag.until = tick + 64 + ag.rng.IntN(128)
			ag.strafeEnd = 0
		}
	case combat:
		if seen >= 0 {
			ag.enemy = seen
		}
		if tick-ag.lastSeen > 32 {
			ag.mode, ag.follower = patrol, nil
		} else if tick >= ag.until {
			c := int32(-1)
			if ag.rng.Float64() >= PushChance {
				c = gen.coverNode(ag, eye(agents[ag.enemy].pl.Pos), sc)
			}
			if c >= 0 && gen.pathTo(ag, c) {
				ag.mode, ag.coverNode, ag.until = cover, c, 0
			} else {
				ag.mode, ag.follower = patrol, nil
				ag.pushUntil = tick + 128 + ag.rng.IntN(128)
			}
		}
	case cover:
		if ag.follower != nil && ag.follower.Done() && ag.until == 0 {
			ag.until = tick + 32 + ag.rng.IntN(64)
		}
		if ag.until != 0 && tick >= ag.until {
			if ag.rng.IntN(2) == 0 && ag.pl.Grounded {
				ag.mode, ag.until, ag.peekJump = peek, tick+12, nav.JumpHoldTicks
			} else {
				ag.mode, ag.follower = patrol, nil
				ag.pushUntil = tick + 128 + ag.rng.IntN(128)
			}
		}
	case peek:
		if tick >= ag.until {
			if gen.pathTo(ag, ag.coverNode) {
				ag.mode, ag.until = cover, 0
			} else {
				ag.mode, ag.follower = patrol, nil
				ag.pushUntil = tick + 128 + ag.rng.IntN(128)
			}
		}
	}
	ag.fire = false
	ag.aiming = (ag.mode == combat || ag.mode == peek || ag.mode == patrol) && seen >= 0
	if ag.aiming {
		target := eye(agents[seen].pl.Pos)
		ag.lookYaw = yawTo(ag.pl.Pos, target)
		ag.lookPitch = math.Max(-PitchLimit, math.Min(PitchLimit, pitchTo(eye(ag.pl.Pos), target)))
		ag.fire = math.Abs(sim.AngleDelta(ag.pl.Yaw, ag.lookYaw)) < AimTolerance
	}
}

// move devolve o movimento do tick conforme o estado.
func (gen *Generator) move(ag *agent, tick int) (mx, mz float64, jump bool) {
	pp := gen.pp
	// Destravamento: sem progresso por StuckTicks enquanto segue um caminho,
	// replaneja (patrulha) ou desiste da cobertura.
	following := ag.follower != nil && !ag.follower.Done() && (ag.mode == patrol || ag.mode == cover)
	if !following || math.Hypot(ag.pl.Pos.X-ag.lastPos.X, ag.pl.Pos.Z-ag.lastPos.Z) > 0.05 {
		ag.lastPos, ag.stuckAt = ag.pl.Pos, tick
	} else if tick-ag.stuckAt > StuckTicks {
		ag.bh.Stuck++
		ag.stuckAt = tick
		if ag.mode == cover {
			ag.mode = patrol
		} else {
			ag.goal = -1
		}
		ag.follower = nil
	}

	switch ag.mode {
	case patrol, cover:
		if ag.mode == patrol && ag.follower != nil && ag.follower.Done() && ag.goal >= 0 {
			ag.bh.Reached++
			if gen.g.Nodes[ag.goal].Pos.Y > geom.Eps {
				ag.bh.ReachedElevated++
			}
			ag.goal = -1 // destino alcançado
		}
		if ag.follower == nil || (ag.mode == patrol && ag.follower.Done()) {
			if ag.mode == cover {
				return 0, 0, false
			}
			gen.patrolGoal(ag)
			if ag.follower == nil {
				return 0, 0, false
			}
		}
		mx, mz, jump = ag.follower.Input(pp, &ag.pl)
		if ag.mode == patrol && !ag.aiming {
			t := ag.follower.Target()
			if math.Hypot(t.X-ag.pl.Pos.X, t.Z-ag.pl.Pos.Z) > 0.05 {
				ag.lookYaw, ag.lookPitch = yawTo(ag.pl.Pos, t), 0
			}
		}
		return mx, mz, jump
	case combat:
		if tick >= ag.strafeEnd {
			ag.strafe = float64(2*ag.rng.IntN(2) - 1)
			ag.strafeEnd = tick + 32 + ag.rng.IntN(32)
		}
		// Anda de lado em relação ao próprio yaw.
		return ag.strafe * StrafeMagnitud, 0, false
	case peek:
		if ag.peekJump > 0 {
			ag.peekJump--
			jump = true
		}
		return 0, 0.8, jump // para a frente, na direção do inimigo
	}
	return 0, 0, false
}
