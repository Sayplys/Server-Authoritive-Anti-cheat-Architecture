// Package sim é a simulação autoritativa: um passo fixo de 1/64 s por
// jogador, a partir de um comando já aceito pelo buffer de entrada.
//
// Parâmetros e regras: METODOLOGIA.md, 3.3.2 (decisões de projeto na documentação do TCC).
package sim

import (
	"math"

	"fpsac/internal/geom"
	"fpsac/internal/vuln"
)

// Params são os parâmetros de projeto da simulação.
type Params struct {
	TickHz   int
	VMax     float64 // m/s, no solo e no ar
	Gravity  float64 // m/s²
	VJump    float64 // m/s
	OmegaMax float64 // graus/s
	PitchMax float64 // graus
	Avatar   geom.Cylinder
	EyeH     float64 // m acima da base
}

// Default devolve os valores fixados na metodologia.
func Default() Params {
	return Params{
		TickHz:   64,
		VMax:     6.0,
		Gravity:  20.0,
		VJump:    6.0,
		OmegaMax: 720.0,
		PitchMax: 89.0,
		Avatar:   geom.Cylinder{R: 0.4, H: 1.8},
		EyeH:     1.6,
	}
}

// Dt é a duração do passo em segundos.
func (p Params) Dt() float64 { return 1 / float64(p.TickHz) }

// MaxTurn é a rotação máxima por tick, em graus.
func (p Params) MaxTurn() float64 { return p.OmegaMax * p.Dt() }

// Player é o estado autoritativo de um avatar.
type Player struct {
	Pos      geom.Vec3
	VY       float64
	Yaw      float64 // graus, [0, 360)
	Pitch    float64 // graus, [−PitchMax, PitchMax]
	Grounded bool
}

// Input é o comando a aplicar neste tick. Null = Comando Nulo (sem movimento,
// sem rotação, sem botões).
type Input struct {
	MX, MZ     float64
	Yaw, Pitch float64
	Jump       bool
	Null       bool
	// DT é o dt enviado pelo cliente no u_k^vuln (A1). Ignorado, salvo no
	// binário de controle com o passo fixo desativado.
	DT float64
}

// Result descreve o que a simulação fez com o comando, para os contadores e o
// log autoritativo.
type Result struct {
	Normalized   bool // ‖m‖ > 1 reduzido a 1 (A2)
	YawLimited   bool // rotação de yaw truncada em ω_max·Δt
	PitchLimited bool // rotação de pitch truncada em ω_max·Δt
	PitchClamped bool // pitch pedido fora de [−PitchMax, PitchMax]
	Jumped       bool
	JumpIgnored  bool // salto pedido sem apoio (A10)
	BlockedX     bool
	BlockedZ     bool
	Landed       bool
	HitCeiling   bool
}

// WrapYaw reduz um ângulo a [0, 360).
func WrapYaw(deg float64) float64 {
	d := math.Mod(deg, 360)
	if d < 0 {
		d += 360
	}
	if d >= 360 {
		d = 0
	}
	return d
}

// AngleDelta devolve a menor diferença assinada to − from, em (−180, 180].
func AngleDelta(from, to float64) float64 {
	d := math.Mod(to-from, 360)
	if d <= -180 {
		d += 360
	} else if d > 180 {
		d -= 360
	}
	return d
}

func limit(delta, max float64) (float64, bool) {
	if delta > max {
		return max, true
	}
	if delta < -max {
		return -max, true
	}
	return delta, false
}

// Step aplica um comando ao jogador por um tick.
func Step(pp Params, m *geom.Map, pl *Player, in Input) Result {
	var r Result
	dt := pp.Dt()
	if vuln.Enabled && vuln.Off(vuln.FixedStep) && in.DT > 0 {
		dt = in.DT
	}
	angLimit := !(vuln.Enabled && vuln.Off(vuln.AngLimit))

	// Rotação, limitada a ω_max·Δt por eixo.
	if !in.Null {
		dYaw, lim := AngleDelta(pl.Yaw, WrapYaw(in.Yaw)), false
		if angLimit {
			dYaw, lim = limit(dYaw, pp.MaxTurn())
		}
		pl.Yaw, r.YawLimited = WrapYaw(pl.Yaw+dYaw), lim
		target := in.Pitch
		if target > pp.PitchMax {
			target, r.PitchClamped = pp.PitchMax, true
		} else if target < -pp.PitchMax {
			target, r.PitchClamped = -pp.PitchMax, true
		}
		dPitch, lim := target-pl.Pitch, false
		if angLimit {
			dPitch, lim = limit(dPitch, pp.MaxTurn())
		}
		pl.Pitch, r.PitchLimited = pl.Pitch+dPitch, lim
	}

	// Movimento horizontal: m normalizado, no referencial do yaw aplicado.
	mx, mz := in.MX, in.MZ
	if in.Null {
		mx, mz = 0, 0
	}
	if n := math.Hypot(mx, mz); n > 1 && !(vuln.Enabled && vuln.Off(vuln.Normalize)) {
		mx, mz, r.Normalized = mx/n, mz/n, true
	}
	s, c := math.Sincos(pl.Yaw * math.Pi / 180)
	// Frente = (sen ψ, cos ψ); direita = (cos ψ, −sen ψ) no plano XZ.
	vx := (mz*s + mx*c) * pp.VMax
	vz := (mz*c - mx*s) * pp.VMax
	if vuln.Enabled && vuln.Off(vuln.Collision) {
		pl.Pos.X += vx * dt
		pl.Pos.Z += vz * dt
	} else {
		pl.Pos.X, r.BlockedX = m.MoveX(pl.Pos, vx*dt, pp.Avatar)
		pl.Pos.Z, r.BlockedZ = m.MoveZ(pl.Pos, vz*dt, pp.Avatar)
	}

	// Apoio depois do deslocamento horizontal: sair de uma borda inicia a queda.
	if pl.Grounded {
		if _, ok := m.Support(pl.Pos.X, pl.Pos.Z, pl.Pos.Y, geom.Eps, pp.Avatar.R); !ok {
			pl.Grounded = false
		}
	}

	// Salto só com apoio.
	if in.Jump && !in.Null {
		if pl.Grounded || (vuln.Enabled && vuln.Off(vuln.JumpSupport)) {
			pl.VY, pl.Grounded, r.Jumped = pp.VJump, false, true
		} else {
			r.JumpIgnored = true
		}
	}

	// Dinâmica vertical (Euler semi-implícito).
	if !pl.Grounded {
		pl.VY -= pp.Gravity * dt
		dy := pl.VY * dt
		switch {
		case dy < 0:
			if top, ok := m.Support(pl.Pos.X, pl.Pos.Z, pl.Pos.Y, -dy, pp.Avatar.R); ok {
				pl.Pos.Y, pl.VY, pl.Grounded, r.Landed = top, 0, true, true
			} else {
				pl.Pos.Y += dy
			}
		case dy > 0:
			if bottom, ok := m.Ceiling(pl.Pos.X, pl.Pos.Z, pl.Pos.Y+pp.Avatar.H, dy, pp.Avatar.R); ok {
				pl.Pos.Y, pl.VY, r.HitCeiling = bottom-pp.Avatar.H, 0, true
			} else {
				pl.Pos.Y += dy
			}
		}
	}
	return r
}
