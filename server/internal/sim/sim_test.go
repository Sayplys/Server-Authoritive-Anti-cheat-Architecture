package sim

import (
	"math"
	"testing"

	"fpsac/server/internal/geom"
)

const tol = 1e-9

func flat() *geom.Map { return &geom.Map{} }

func box(x0, y0, z0, x1, y1, z1 float64) geom.AABB {
	return geom.AABB{Min: geom.Vec3{X: x0, Y: y0, Z: z0}, Max: geom.Vec3{X: x1, Y: y1, Z: z1}}
}

func grounded(x, y, z float64) *Player {
	return &Player{Pos: geom.Vec3{X: x, Y: y, Z: z}, Grounded: true}
}

func TestNormalization(t *testing.T) {
	pp := Default()
	for _, mag := range []float64{1.05, 1.5, 2, 10} { // magnitudes de A2 (D10)
		pl := grounded(0, 0, 0)
		r := Step(pp, flat(), pl, Input{MX: mag / math.Sqrt2, MZ: mag / math.Sqrt2})
		d := math.Hypot(pl.Pos.X, pl.Pos.Z)
		if !r.Normalized || math.Abs(d-pp.VMax*pp.Dt()) > tol {
			t.Errorf("‖m‖=%.2f: deslocamento %.6f, normalizado=%v", mag, d, r.Normalized)
		}
	}
	pl := grounded(0, 0, 0)
	if r := Step(pp, flat(), pl, Input{MX: 0.6, MZ: 0.8}); r.Normalized {
		t.Error("‖m‖ = 1 não deveria ser marcado como normalizado")
	}
}

func TestMovementFrame(t *testing.T) {
	pp := Default()
	step := pp.VMax * pp.Dt()
	cases := []struct {
		yaw, mx, mz, wantX, wantZ float64
	}{
		{0, 0, 1, 0, step},   // yaw 0, frente = +Z
		{90, 0, 1, step, 0},  // yaw 90, frente = +X
		{0, 1, 0, step, 0},   // direita com yaw 0 = +X
		{90, 1, 0, 0, -step}, // direita com yaw 90 = −Z
	}
	for _, c := range cases {
		pl := grounded(0, 0, 0)
		pl.Yaw = c.yaw
		Step(pp, flat(), pl, Input{MX: c.mx, MZ: c.mz, Yaw: c.yaw})
		if math.Abs(pl.Pos.X-c.wantX) > tol || math.Abs(pl.Pos.Z-c.wantZ) > tol {
			t.Errorf("yaw %.0f m=(%.0f,%.0f): (%.5f, %.5f), esperado (%.5f, %.5f)",
				c.yaw, c.mx, c.mz, pl.Pos.X, pl.Pos.Z, c.wantX, c.wantZ)
		}
	}
}

func TestYawWraparoundAndLimit(t *testing.T) {
	pp := Default()
	pl := grounded(0, 0, 0)
	pl.Yaw = 355
	r := Step(pp, flat(), pl, Input{Yaw: 5}) // 10° pelo caminho curto, cruzando 0
	if r.YawLimited || math.Abs(pl.Yaw-5) > tol {
		t.Fatalf("355 → 5: yaw %.4f, limitado=%v", pl.Yaw, r.YawLimited)
	}
	pl.Yaw = 10
	r = Step(pp, flat(), pl, Input{Yaw: -350}) // mesmo ângulo que 10
	if r.YawLimited || math.Abs(pl.Yaw-10) > tol {
		t.Fatalf("−350 ≡ 10: yaw %.4f", pl.Yaw)
	}
	pl.Yaw = 0
	r = Step(pp, flat(), pl, Input{Yaw: 180 - 1}) // A9: 179° em um tick
	if !r.YawLimited || math.Abs(pl.Yaw-pp.MaxTurn()) > tol {
		t.Fatalf("A9: yaw %.4f, esperado %.4f", pl.Yaw, pp.MaxTurn())
	}
	pl.Yaw = 0
	Step(pp, flat(), pl, Input{Yaw: 350}) // −10°, sentido negativo
	if math.Abs(pl.Yaw-350) > tol {
		t.Fatalf("0 → 350: yaw %.4f", pl.Yaw)
	}
}

func TestPitchClampAndLimit(t *testing.T) {
	pp := Default()
	pl := grounded(0, 0, 0)
	pl.Pitch = 85
	r := Step(pp, flat(), pl, Input{Pitch: 120})
	if !r.PitchClamped || pl.Pitch != pp.PitchMax {
		t.Fatalf("pitch %.3f, clamped=%v", pl.Pitch, r.PitchClamped)
	}
	pl.Pitch = 0
	r = Step(pp, flat(), pl, Input{Pitch: -60})
	if !r.PitchLimited || math.Abs(pl.Pitch+pp.MaxTurn()) > tol {
		t.Fatalf("pitch %.3f, limitado=%v", pl.Pitch, r.PitchLimited)
	}
}

func TestNullCommand(t *testing.T) {
	pp := Default()
	pl := grounded(1, 0, 1)
	pl.Yaw, pl.Pitch = 30, 10
	r := Step(pp, flat(), pl, Input{Null: true, MX: 1, Yaw: 200, Jump: true})
	if pl.Pos != (geom.Vec3{X: 1, Z: 1}) || pl.Yaw != 30 || pl.Pitch != 10 || r.Jumped || !pl.Grounded {
		t.Fatalf("Comando Nulo alterou o estado: %+v %+v", pl, r)
	}
}

// Salto em solo plano: ápice ≈ 0,854 m e 38 ticks no ar (DEVELOPMENT_PLAN, 3.1).
func TestJumpApexAndDuration(t *testing.T) {
	pp := Default()
	pl := grounded(0, 0, 0)
	apex, ticks := 0.0, 0
	Step(pp, flat(), pl, Input{Jump: true})
	ticks++
	for !pl.Grounded {
		apex = math.Max(apex, pl.Pos.Y)
		Step(pp, flat(), pl, Input{})
		ticks++
		if ticks > 100 {
			t.Fatal("não pousou")
		}
	}
	if math.Abs(apex-0.853515625) > 1e-9 || ticks != 38 || pl.Pos.Y != 0 {
		t.Fatalf("ápice %.6f m, %d ticks, y final %.6f", apex, ticks, pl.Pos.Y)
	}
}

func TestJumpWithoutSupportIgnored(t *testing.T) {
	pp := Default()
	pl := &Player{Pos: geom.Vec3{Y: 2}}
	r := Step(pp, flat(), pl, Input{Jump: true})
	if !r.JumpIgnored || r.Jumped || pl.VY >= 0 {
		t.Fatalf("A10: %+v, vy %.4f", r, pl.VY)
	}
}

func TestWallStopsAndSlides(t *testing.T) {
	pp := Default()
	m := &geom.Map{Boxes: []geom.AABB{box(1, 0, -5, 2, 3, 5)}}
	pl := grounded(0.5, 0, 0)
	for i := 0; i < 20; i++ {
		Step(pp, m, pl, Input{MX: 1, MZ: 1, Yaw: 0}) // diagonal contra a parede em x = 1
	}
	if pl.Pos.X > 1-pp.Avatar.R+geom.Eps || m.Overlaps(pl.Pos, pp.Avatar) {
		t.Fatalf("atravessou a parede: x = %.6f", pl.Pos.X)
	}
	if pl.Pos.Z < 1 {
		t.Fatalf("não deslizou ao longo da parede: z = %.4f", pl.Pos.Z)
	}
}

func TestCornerNeverPenetrates(t *testing.T) {
	pp := Default()
	m := &geom.Map{Boxes: []geom.AABB{box(1, 0, 1, 2, 3, 2), box(-2, 0, 1, -1, 3, 2), box(-0.5, 0, 3, 0.5, 3, 4)}}
	for yaw := 0.0; yaw < 360; yaw += 7.5 {
		pl := grounded(0, 0, 0)
		pl.Yaw = yaw
		for i := 0; i < 200; i++ {
			Step(pp, m, pl, Input{MZ: 1, MX: 0.3, Yaw: yaw})
			if m.Overlaps(pl.Pos, pp.Avatar) {
				t.Fatalf("yaw %.1f, tick %d: penetrou em %+v", yaw, i, pl.Pos)
			}
		}
	}
}

func TestLandOnPlatformEdge(t *testing.T) {
	pp := Default()
	m := &geom.Map{Boxes: []geom.AABB{box(0, 0, 0, 2, 0.75, 2)}}
	// Centro 0,3 m fora da borda x = 0: o círculo de 0,4 m ainda apoia.
	pl := &Player{Pos: geom.Vec3{X: -0.3, Y: 1.2, Z: 1}}
	for i := 0; i < 64 && !pl.Grounded; i++ {
		Step(pp, m, pl, Input{})
	}
	if !pl.Grounded || math.Abs(pl.Pos.Y-0.75) > tol {
		t.Fatalf("não pousou na borda: %+v", pl)
	}
	// Centro 0,45 m fora: sem apoio, cai até o chão.
	pl = &Player{Pos: geom.Vec3{X: -0.45, Y: 1.2, Z: 1}}
	for i := 0; i < 64 && !pl.Grounded; i++ {
		Step(pp, m, pl, Input{})
	}
	if pl.Pos.Y != 0 {
		t.Fatalf("deveria cair até o chão: %+v", pl.Pos)
	}
}

func TestWalkOffEdgeFalls(t *testing.T) {
	pp := Default()
	m := &geom.Map{Boxes: []geom.AABB{box(0, 0, 0, 2, 1.5, 2)}}
	pl := grounded(1, 1.5, 1)
	pl.Yaw = 90
	fell := false
	for i := 0; i < 64; i++ {
		Step(pp, m, pl, Input{MZ: 1, Yaw: 90})
		if !pl.Grounded {
			fell = true
		}
	}
	if !fell || pl.Pos.Y != 0 || pl.Pos.X < 2+pp.Avatar.R-geom.Eps {
		t.Fatalf("não caiu da plataforma: %+v", pl)
	}
}

func TestCeilingUnderWalkway(t *testing.T) {
	pp := Default()
	// Passarela com face inferior a 2,2 m: o salto (topo a 1,8 + 0,854) bate nela.
	m := &geom.Map{Boxes: []geom.AABB{box(-2, 2.2, -2, 2, 2.5, 2)}}
	pl := grounded(0, 0, 0)
	hit := false
	Step(pp, m, pl, Input{Jump: true})
	for i := 0; i < 64 && !pl.Grounded; i++ {
		r := Step(pp, m, pl, Input{})
		hit = hit || r.HitCeiling
		if pl.Pos.Y+pp.Avatar.H > 2.2+geom.Eps {
			t.Fatalf("cabeça atravessou a passarela: y = %.4f", pl.Pos.Y)
		}
	}
	if !hit || pl.Pos.Y != 0 {
		t.Fatalf("sem contato com a face inferior (hit=%v) ou sem pouso: %+v", hit, pl.Pos)
	}
}

func TestClimbBlockByJump(t *testing.T) {
	pp := Default()
	m := &geom.Map{Boxes: []geom.AABB{box(1, 0, -2, 3, 0.75, 2)}} // bloco de 0,75 m
	pl := grounded(0, 0, 0)
	pl.Yaw = 90
	Step(pp, m, pl, Input{MZ: 1, Yaw: 90, Jump: true})
	onTop := false
	for i := 0; i < 64 && !onTop; i++ {
		Step(pp, m, pl, Input{MZ: 1, Yaw: 90})
		if m.Overlaps(pl.Pos, pp.Avatar) {
			t.Fatalf("tick %d: penetrou no bloco: %+v", i, pl.Pos)
		}
		onTop = pl.Grounded && pl.Pos.Y == 0.75
	}
	if !onTop {
		t.Fatalf("não subiu no bloco: %+v", pl)
	}
}

// Passeio aleatório num mapa com blocos, plataformas e uma passarela: o
// cilindro nunca invade a geometria, a rotação nunca passa de ω_max·Δt e o
// deslocamento horizontal nunca passa de v_max·Δt.
func TestRandomWalkInvariants(t *testing.T) {
	pp := Default()
	m := &geom.Map{Boxes: []geom.AABB{
		box(2, 0, -1, 3, 0.75, 1),     // bloco de acesso
		box(3, 0, -3, 7, 1.5, 3),      // plataforma de 1,5 m
		box(-6, 2.2, -1, 6, 2.5, 1),   // passarela
		box(-4, 0, 4, -3, 3, 8),       // parede
		box(-8, 0, -8, -7.5, 4, 8),    // muro
		box(0.3, 0, -6, 0.6, 2.0, -2), // pilar fino
	}}
	seed := uint64(1)
	rnd := func() float64 { // xorshift, determinístico
		seed ^= seed << 13
		seed ^= seed >> 7
		seed ^= seed << 17
		return float64(seed%1_000_000) / 1_000_000
	}
	pl := grounded(0, 0, 0)
	for i := 0; i < 50_000; i++ {
		prev := *pl
		in := Input{
			MX: rnd()*4 - 2, MZ: rnd()*4 - 2,
			Yaw: rnd()*720 - 360, Pitch: rnd()*200 - 100,
			Jump: rnd() < 0.05, Null: rnd() < 0.05,
		}
		Step(pp, m, pl, in)
		if m.Overlaps(pl.Pos, pp.Avatar) {
			t.Fatalf("tick %d: penetrou em %+v (antes %+v)", i, pl.Pos, prev.Pos)
		}
		if d := math.Hypot(pl.Pos.X-prev.Pos.X, pl.Pos.Z-prev.Pos.Z); d > pp.VMax*pp.Dt()+1e-12 {
			t.Fatalf("tick %d: deslocamento horizontal %.6f", i, d)
		}
		if d := math.Abs(AngleDelta(prev.Yaw, pl.Yaw)); d > pp.MaxTurn()+1e-9 {
			t.Fatalf("tick %d: rotação de yaw %.6f", i, d)
		}
		if math.Abs(pl.Pitch) > pp.PitchMax+1e-12 {
			t.Fatalf("tick %d: pitch %.4f", i, pl.Pitch)
		}
		if math.Abs(pl.Pos.X) > 20 || math.Abs(pl.Pos.Z) > 20 {
			*pl = *grounded(0, 0, 0) // mantém o passeio perto da geometria
		}
	}
}
