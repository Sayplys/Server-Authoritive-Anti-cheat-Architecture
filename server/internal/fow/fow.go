// Package fow é o filtro de visibilidade do servidor (METODOLOGIA.md, 3.3.7):
// filtro otimista em dois estágios (frustum horizontal com margem θ_m e
// oclusão por raios), com envelope temporal do alvo e do observador.
//
// Estados (Tabela 3.2): Visível, Exposição por margem e Exposição por
// envelope recebem os atributos espaciais; Estritamente ocluso e Fora do
// campo não.
package fow

import (
	"math"

	"fpsac/internal/geom"
	"fpsac/internal/sim"
)

// State é o estado de visibilidade de um alvo para um observador.
type State uint8

const (
	Visible  State = iota // Φ verdadeiro e algum raio livre até o corpo
	Margin                // corpo visível só pela margem θ_m
	Envelope              // corpo ocluso, envelope visível
	Occluded              // estritamente ocluso
	OutField              // Φ falso
	Ally                  // aliado: sempre enviado, sem consulta
	None     State = 255  // o próprio observador ou id sem jogador
)

// Send indica se o estado recebe os atributos espaciais.
func (s State) Send() bool { return s <= Envelope || s == Ally }

var stateNames = [...]string{"visivel", "margem", "envelope", "ocluso", "fora_do_campo", "aliado"}

func (s State) String() string {
	if int(s) < len(stateNames) {
		return stateNames[s]
	}
	return "nenhum"
}

// Params são os parâmetros do filtro.
type Params struct {
	FOV    float64 // graus (90)
	Margin float64 // θ_m, graus (15)
	Tau    float64 // horizonte do envelope, s
	Points int     // 10 (padrão) ou 3 (condição de sensibilidade)
	// Envelope liga ou desliga o envelope temporal e o olho projetado
	// (D35). EnvAuto, o valor zero, é o comportamento congelado até a
	// coleta-v4: ligado com 10 pontos e τ > 0, desligado com 3.
	Envelope EnvMode
}

// EnvMode escolhe o envelope do filtro (D35).
type EnvMode int8

const (
	EnvAuto EnvMode = iota // 10 pontos e τ > 0: ligado; 3 pontos: desligado
	EnvOn                  // ligado com qualquer número de pontos (τ > 0)
	EnvOff                 // desligado
)

// String devolve o nome da opção -envelope.
func (m EnvMode) String() string {
	switch m {
	case EnvOn:
		return "on"
	case EnvOff:
		return "off"
	}
	return "auto"
}

// ParseEnvMode lê a opção -envelope (auto, on ou off).
func ParseEnvMode(s string) (EnvMode, bool) {
	switch s {
	case "auto", "":
		return EnvAuto, true
	case "on":
		return EnvOn, true
	case "off":
		return EnvOff, true
	}
	return EnvAuto, false
}

// EnvelopeOn diz se o envelope está ligado com estes parâmetros.
func (p Params) EnvelopeOn() bool {
	switch p.Envelope {
	case EnvOn:
		return p.Tau > 0
	case EnvOff:
		return false
	}
	return p.Points == 10 && p.Tau > 0
}

// Default devolve os valores iniciais da metodologia; τ = RTT_nom + D·Δt com
// RTT 0 (perfil P1) e D = 2.
func Default() Params { return Params{FOV: 90, Margin: 15, Tau: 2.0 / 64, Points: 10} }

// Actor é o estado de um jogador usado pelo filtro.
type Actor struct {
	Pos geom.Vec3 // base do cilindro
	Vel geom.Vec3 // m/s, do último passo
	Yaw float64
}

// Filter classifica pares observador–alvo. Não é seguro para uso concorrente
// (um Scratch por Filter).
type Filter struct {
	P   Params
	pp  sim.Params
	ix  *geom.Index
	sc  *geom.Scratch
	pts []geom.Vec3
	env bool // P.EnvelopeOn(), calculado em New
	// Rays conta os raios lançados (telemetria).
	Rays uint64
}

// New cria o filtro sobre o mapa.
func New(p Params, pp sim.Params, m *geom.Map) *Filter {
	ix := geom.NewIndex(m, 2)
	return &Filter{P: p, pp: pp, ix: ix, sc: ix.NewScratch(), pts: make([]geom.Vec3, 0, 10), env: p.EnvelopeOn()}
}

func add(a, b geom.Vec3) geom.Vec3           { return geom.Vec3{X: a.X + b.X, Y: a.Y + b.Y, Z: a.Z + b.Z} }
func scale(a geom.Vec3, k float64) geom.Vec3 { return geom.Vec3{X: a.X * k, Y: a.Y * k, Z: a.Z * k} }

// Eye devolve o olho e_A.
func (f *Filter) Eye(a *Actor) geom.Vec3 {
	return geom.Vec3{X: a.Pos.X, Y: a.Pos.Y + f.pp.EyeH, Z: a.Pos.Z}
}

// angleOff devolve |ang(v_ep) − ψ| no plano XZ, em graus; 0 se p está sobre e.
func angleOff(e, p geom.Vec3, yaw float64) float64 {
	dx, dz := p.X-e.X, p.Z-e.Z
	if dx*dx+dz*dz < 1e-12 {
		return 0
	}
	// yaw 0 = +Z, 90 = +X (maps/README.md).
	return math.Abs(sim.AngleDelta(yaw, math.Atan2(dx, dz)*180/math.Pi))
}

// box devolve a caixa do cilindro com base em p.
func (f *Filter) box(p geom.Vec3) (lo, hi geom.Vec3) {
	r, h := f.pp.Avatar.R, f.pp.Avatar.H
	return geom.Vec3{X: p.X - r, Y: p.Y, Z: p.Z - r}, geom.Vec3{X: p.X + r, Y: p.Y + h, Z: p.Z + r}
}

// boxPoints acrescenta os 8 vértices, o centro e a câmera.
func (f *Filter) boxPoints(dst []geom.Vec3, lo, hi, cam geom.Vec3) []geom.Vec3 {
	for i := 0; i < 8; i++ {
		p := lo
		if i&1 != 0 {
			p.X = hi.X
		}
		if i&2 != 0 {
			p.Y = hi.Y
		}
		if i&4 != 0 {
			p.Z = hi.Z
		}
		dst = append(dst, p)
	}
	return append(dst, scale(add(lo, hi), 0.5), cam)
}

// BodyPoints devolve os pontos do corpo do alvo: 10 (vértices, centro e
// câmera) ou 3 (topo, centro e pés + 5 cm). O centro e a câmera vêm primeiro
// no teste, por serem os mais prováveis de estar livres.
func (f *Filter) BodyPoints(dst []geom.Vec3, b *Actor) []geom.Vec3 {
	p := b.Pos
	if f.P.Points == 3 {
		return append(dst,
			geom.Vec3{X: p.X, Y: p.Y + f.pp.Avatar.H/2, Z: p.Z},
			geom.Vec3{X: p.X, Y: p.Y + f.pp.Avatar.H, Z: p.Z},
			geom.Vec3{X: p.X, Y: p.Y + 0.05, Z: p.Z})
	}
	lo, hi := f.box(p)
	return f.boxPoints(dst, lo, hi, geom.Vec3{X: p.X, Y: p.Y + f.pp.EyeH, Z: p.Z})
}

// EnvelopePoints devolve os 10 pontos do envelope do alvo: a caixa varrida
// de B até B + v_B·τ (vértices e centro) e a câmera em B + v_B·τ.
func (f *Filter) EnvelopePoints(dst []geom.Vec3, b *Actor) []geom.Vec3 {
	d := scale(b.Vel, f.P.Tau)
	lo, hi := f.box(b.Pos)
	lo2, hi2 := add(lo, d), add(hi, d)
	lo = geom.Vec3{X: math.Min(lo.X, lo2.X), Y: math.Min(lo.Y, lo2.Y), Z: math.Min(lo.Z, lo2.Z)}
	hi = geom.Vec3{X: math.Max(hi.X, hi2.X), Y: math.Max(hi.Y, hi2.Y), Z: math.Max(hi.Z, hi2.Z)}
	cam := add(b.Pos, d)
	cam.Y += f.pp.EyeH
	return f.boxPoints(dst, lo, hi, cam)
}

func (f *Filter) anyFree(e geom.Vec3, pts []geom.Vec3) bool {
	// Centro e câmera (os dois últimos) primeiro.
	n := len(pts)
	order := func(i int) int {
		if n == 10 {
			return (i + 8) % 10
		}
		return i
	}
	for i := 0; i < n; i++ {
		f.Rays++
		if !f.ix.Blocked(e, pts[order(i)], f.sc) {
			return true
		}
	}
	return false
}

// Classify devolve o estado de b para o observador a.
func (f *Filter) Classify(a, b *Actor) State {
	half, wide := f.P.FOV/2, f.P.FOV/2+f.P.Margin
	eA := f.Eye(a)
	env := f.env
	eA2 := add(eA, scale(a.Vel, f.P.Tau))
	center := geom.Vec3{X: b.Pos.X, Y: b.Pos.Y + f.pp.Avatar.H/2, Z: b.Pos.Z}
	angBody := angleOff(eA, center, a.Yaw)

	// Estágio 1: frustum (com margem), também pelo envelope.
	inField := angBody <= wide
	if !inField && env {
		center2 := add(center, scale(b.Vel, f.P.Tau))
		inField = angleOff(eA, center2, a.Yaw) <= wide ||
			angleOff(eA2, center, a.Yaw) <= wide || angleOff(eA2, center2, a.Yaw) <= wide
	}
	if !inField {
		return OutField
	}

	// Estágio 2: oclusão.
	if angBody <= wide {
		f.pts = f.BodyPoints(f.pts[:0], b)
		if f.anyFree(eA, f.pts) {
			if angBody <= half {
				return Visible
			}
			return Margin
		}
	}
	if env {
		f.pts = f.EnvelopePoints(f.pts[:0], b)
		if f.anyFree(eA, f.pts) || f.anyFree(eA2, f.pts) {
			return Envelope
		}
	}
	return Occluded
}
