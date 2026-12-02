// Package combat resolve os disparos no servidor (decisão D31).
//
// O cliente envia só o botão de disparo e a mira (yaw, pitch); quem decide o
// resultado é o servidor (Gambetta, partes I e IV). O acerto é um line trace
// (Lee e Chang, 2018, §3.5) do olho do atirador na direção do yaw e do pitch
// aplicados no tick, contra os cilindros dos outros jogadores e as caixas do
// mapa, no estado do próprio tick: sem compensação de latência (retrocesso),
// sem dispersão, sem dano. O primeiro jogador no caminho, de qualquer time,
// recebe o tiro; uma caixa antes dele o bloqueia.
//
// A cadência é a do AK-47 do CS:GO (600 disparos/min; Liu et al., 2021,
// Tabela 1): no mínimo 0,1 s entre disparos, arredondado para cima em ticks
// (7 ticks a 64 Hz, 109,4 ms), para nunca passar de 600/min.
package combat

import (
	"math"

	"fpsac/internal/geom"
)

// Params são os parâmetros do combate.
type Params struct {
	// IntervalTicks é o número mínimo de ticks entre dois disparos
	// registrados do mesmo jogador.
	IntervalTicks uint32
}

// Default devolve os valores da D31: 600 disparos/min a 64 Hz.
func Default() Params { return Params{IntervalTicks: IntervalFor(600, 64)} }

// IntervalFor converte uma cadência (disparos por minuto) no menor número
// inteiro de ticks que não a ultrapassa.
func IntervalFor(perMin float64, hz int) uint32 {
	return uint32(math.Ceil(60 / perMin * float64(hz)))
}

// Dir devolve o vetor unitário da mira: yaw 0 = +Z e 90 = +X (sim.Step),
// pitch positivo para cima.
func Dir(yaw, pitch float64) geom.Vec3 {
	sy, cy := math.Sincos(yaw * math.Pi / 180)
	sp, cp := math.Sincos(pitch * math.Pi / 180)
	return geom.Vec3{X: cp * sy, Y: sp, Z: cp * cy}
}

// RayCylinder devolve a menor distância t ≥ 0 em que o raio o + t·d entra no
// cilindro vertical com base em p, raio r e altura h. Tangência e toque na
// borda não contam (desigualdade estrita, como em geom.SegmentHitsBox).
func RayCylinder(o, d, p geom.Vec3, r, h float64) (float64, bool) {
	t0, t1 := math.Inf(-1), math.Inf(1)
	ox, oz := o.X-p.X, o.Z-p.Z
	if a := d.X*d.X + d.Z*d.Z; a < 1e-18 {
		if ox*ox+oz*oz >= r*r {
			return 0, false
		}
	} else {
		b := ox*d.X + oz*d.Z
		disc := b*b - a*(ox*ox+oz*oz-r*r)
		if disc <= 0 {
			return 0, false
		}
		s := math.Sqrt(disc)
		t0, t1 = (-b-s)/a, (-b+s)/a
	}
	y0, y1 := p.Y-o.Y, p.Y+h-o.Y
	if math.Abs(d.Y) < 1e-18 {
		if y0 >= 0 || y1 <= 0 {
			return 0, false
		}
	} else {
		s0, s1 := y0/d.Y, y1/d.Y
		if s0 > s1 {
			s0, s1 = s1, s0
		}
		t0, t1 = math.Max(t0, s0), math.Min(t1, s1)
	}
	if t0 >= t1 || t1 <= 0 {
		return 0, false
	}
	return math.Max(t0, 0), true
}

// Body é um jogador candidato a alvo.
type Body struct {
	ID  uint8
	Pos geom.Vec3
}

// Trace devolve o primeiro jogador (exceto skip) atingido pelo raio que sai
// de eye na direção dir, e a distância até ele; −1 e +∞ se o raio não atinge
// ninguém ou se uma caixa do mapa fica antes do primeiro jogador. O chão
// (y = 0) não precisa de teste: um raio que passa abaixo dele não volta a
// subir até um jogador, cuja base fica em y ≥ 0.
func Trace(ix *geom.Index, sc *geom.Scratch, eye, dir geom.Vec3, bodies []Body, skip uint8, c geom.Cylinder) (int, float64) {
	best, bestT := -1, math.Inf(1)
	for _, b := range bodies {
		if b.ID == skip {
			continue
		}
		if t, ok := RayCylinder(eye, dir, b.Pos, c.R, c.H); ok && t < bestT {
			best, bestT = int(b.ID), t
		}
	}
	if best < 0 {
		return -1, math.Inf(1)
	}
	end := geom.Vec3{X: eye.X + dir.X*bestT, Y: eye.Y + dir.Y*bestT, Z: eye.Z + dir.Z*bestT}
	if ix.Blocked(eye, end, sc) {
		return -1, math.Inf(1)
	}
	return best, bestT
}
