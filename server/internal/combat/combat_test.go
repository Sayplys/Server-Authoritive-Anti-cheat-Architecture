package combat

import (
	"math"
	"testing"

	"fpsac/internal/geom"
)

var avatar = geom.Cylinder{R: 0.4, H: 1.8}

func near(a, b float64) bool { return math.Abs(a-b) < 1e-9 }

func TestIntervalFor(t *testing.T) {
	for _, c := range []struct {
		perMin float64
		want   uint32
	}{
		{600, 7},  // 6,4 ticks → 7 (109,4 ms; nunca acima de 600/min)
		{640, 6},  // 6,0 ticks exatos
		{3840, 1}, // um por tick
	} {
		if got := IntervalFor(c.perMin, 64); got != c.want {
			t.Errorf("IntervalFor(%g) = %d, esperado %d", c.perMin, got, c.want)
		}
	}
	if Default().IntervalTicks != 7 {
		t.Errorf("padrão %d ticks, esperado 7", Default().IntervalTicks)
	}
}

func TestDir(t *testing.T) {
	for _, c := range []struct {
		yaw, pitch float64
		want       geom.Vec3
	}{
		{0, 0, geom.Vec3{Z: 1}},
		{90, 0, geom.Vec3{X: 1}},
		{180, 0, geom.Vec3{Z: -1}},
		{0, 90, geom.Vec3{Y: 1}},
		{0, -30, geom.Vec3{Y: -0.5, Z: math.Sqrt(3) / 2}},
	} {
		d := Dir(c.yaw, c.pitch)
		if !near(d.X, c.want.X) || !near(d.Y, c.want.Y) || !near(d.Z, c.want.Z) {
			t.Errorf("Dir(%g, %g) = %+v, esperado %+v", c.yaw, c.pitch, d, c.want)
		}
	}
}

func TestRayCylinder(t *testing.T) {
	z := geom.Vec3{Z: 1}
	for _, c := range []struct {
		name  string
		o, d  geom.Vec3
		p     geom.Vec3
		hit   bool
		wantT float64
	}{
		{"de frente, na altura do olho", geom.Vec3{Y: 1.6, Z: -5}, z, geom.Vec3{}, true, 4.6},
		{"deslocado 0,39 m", geom.Vec3{X: 0.39, Y: 1.6, Z: -5}, z, geom.Vec3{}, true, 5 - math.Sqrt(0.4*0.4-0.39*0.39)},
		{"deslocado 0,41 m", geom.Vec3{X: 0.41, Y: 1.6, Z: -5}, z, geom.Vec3{}, false, 0},
		{"tangente (0,4 m)", geom.Vec3{X: 0.4, Y: 1.6, Z: -5}, z, geom.Vec3{}, false, 0},
		{"acima da cabeça", geom.Vec3{Y: 1.6, Z: -5}, z, geom.Vec3{Y: -0.3}, false, 0},
		{"rente ao topo", geom.Vec3{Y: 1.8, Z: -5}, z, geom.Vec3{}, false, 0},
		{"alvo atrás", geom.Vec3{Y: 1.6, Z: 5}, z, geom.Vec3{}, false, 0},
		{"de cima, pela tampa", geom.Vec3{Y: 5}, geom.Vec3{Y: -1}, geom.Vec3{}, true, 3.2},
		{"vertical ao lado", geom.Vec3{X: 1, Y: 5}, geom.Vec3{Y: -1}, geom.Vec3{}, false, 0},
		{"de dentro do cilindro", geom.Vec3{Y: 1}, z, geom.Vec3{}, true, 0},
		{"descendo até os pés", geom.Vec3{Y: 1.6, Z: -5}, Dir(0, -math.Atan2(1.5, 5)*180/math.Pi), geom.Vec3{}, true, -1},
	} {
		got, ok := RayCylinder(c.o, c.d, c.p, avatar.R, avatar.H)
		if ok != c.hit || (ok && c.wantT >= 0 && !near(got, c.wantT)) {
			t.Errorf("%s: (%.6f, %v), esperado (%.6f, %v)", c.name, got, ok, c.wantT, c.hit)
		}
	}
}

func TestTrace(t *testing.T) {
	wall := geom.AABB{Min: geom.Vec3{X: -2, Z: 2}, Max: geom.Vec3{X: 2, Y: 3, Z: 2.5}}
	open := &geom.Map{}
	walled := &geom.Map{Boxes: []geom.AABB{wall}}
	eye := geom.Vec3{Y: 1.6}
	fwd := Dir(0, 0)
	b := func(id uint8, z float64) Body { return Body{ID: id, Pos: geom.Vec3{Z: z}} }
	for _, c := range []struct {
		name   string
		m      *geom.Map
		bodies []Body
		want   int
		wantT  float64
	}{
		{"o mais próximo dos dois", open, []Body{b(0, 0), b(3, 8), b(1, 5)}, 1, 4.6},
		{"ignora o atirador", open, []Body{b(0, 0)}, -1, math.Inf(1)},
		{"companheiro antes do oponente", open, []Body{b(0, 0), b(2, 3), b(1, 5)}, 2, 2.6},
		{"parede antes do alvo", walled, []Body{b(0, 0), b(1, 5)}, -1, math.Inf(1)},
		{"parede depois do alvo", walled, []Body{b(0, 0), b(1, 1.5)}, 1, 1.1},
		{"ninguém na mira", open, []Body{b(0, 0), {ID: 1, Pos: geom.Vec3{X: 3, Z: 5}}}, -1, math.Inf(1)},
	} {
		ix := geom.NewIndex(c.m, 2)
		got, d := Trace(ix, ix.NewScratch(), eye, fwd, c.bodies, 0, avatar)
		if got != c.want || !(near(d, c.wantT) || (math.IsInf(d, 1) && math.IsInf(c.wantT, 1))) {
			t.Errorf("%s: (%d, %g), esperado (%d, %g)", c.name, got, d, c.want, c.wantT)
		}
	}
}
