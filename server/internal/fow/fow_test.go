package fow

import (
	"testing"

	"fpsac/internal/geom"
	"fpsac/internal/sim"
)

// Parede entre x = -0,5 e 0,5, de z = -5 a 5, com 3 m de altura.
func wallMap() *geom.Map {
	return &geom.Map{Boxes: []geom.AABB{{Min: geom.Vec3{X: -0.5, Y: 0, Z: -5}, Max: geom.Vec3{X: 0.5, Y: 3, Z: 5}}}}
}

func TestClassify(t *testing.T) {
	p := Default()
	f := New(p, sim.Default(), wallMap())
	obs := Actor{Pos: geom.Vec3{X: -5}, Yaw: 90} // olhando para +X
	cases := []struct {
		name string
		b    Actor
		want State
	}{
		{"atrás da parede", Actor{Pos: geom.Vec3{X: 5}}, Occluded},
		{"ao lado, visível", Actor{Pos: geom.Vec3{X: -2, Z: 1}}, Visible},
		{"atrás do observador", Actor{Pos: geom.Vec3{X: -9}}, OutField},
		{"na margem (50°)", Actor{Pos: geom.Vec3{X: -5 + 1.2856, Z: 1.5321}}, Margin},
	}
	for _, c := range cases {
		if got := f.Classify(&obs, &c.b); got != c.want {
			t.Errorf("%s: %v, esperado %v", c.name, got, c.want)
		}
	}
	// Envelope do alvo: B atrás do fim da parede, andando para fora dela.
	// Com τ = 0,2 s (1,2 m a 6 m/s) o envelope passa da quina; com τ = 0 não.
	near := Actor{Pos: geom.Vec3{X: -5, Z: 3}, Yaw: 90}
	b0 := Actor{Pos: geom.Vec3{X: 3, Z: 5.2}, Vel: geom.Vec3{Z: 6}}
	p.Tau = 0.2
	if got := New(p, sim.Default(), wallMap()).Classify(&near, &b0); got != Envelope {
		t.Errorf("τ = 0,2 s: %v, esperado envelope", got)
	}
	p.Tau = 0
	if got := New(p, sim.Default(), wallMap()).Classify(&near, &b0); got != Occluded {
		t.Errorf("τ = 0: %v, esperado ocluso", got)
	}
	// Envelope do observador: ele sai de trás da parede.
	peek := Actor{Pos: geom.Vec3{X: -1, Z: 5.2}, Vel: geom.Vec3{Z: 6}, Yaw: 90}
	b := Actor{Pos: geom.Vec3{X: 3, Z: 4}}
	if got := f.Classify(&peek, &b); got == Occluded || got == OutField {
		t.Errorf("observador saindo da parede: %v", got)
	}
}
