package geom

import (
	"math/rand/v2"
	"testing"
)

func bx(x0, y0, z0, x1, y1, z1 float64) AABB {
	return AABB{Min: Vec3{x0, y0, z0}, Max: Vec3{x1, y1, z1}}
}

func TestSegmentHitsBox(t *testing.T) {
	b := bx(0, 0, 0, 1, 2, 1)
	cases := []struct {
		a, c Vec3
		want bool
	}{
		{Vec3{-1, 1, 0.5}, Vec3{2, 1, 0.5}, true},     // atravessa
		{Vec3{-1, 3, 0.5}, Vec3{2, 3, 0.5}, false},    // por cima
		{Vec3{-1, 2, 0.5}, Vec3{2, 2, 0.5}, false},    // rente ao topo: não conta
		{Vec3{-1, 1, 0.5}, Vec3{-0.1, 1, 0.5}, false}, // para antes
		{Vec3{0.5, 1, 0.5}, Vec3{0.6, 1, 0.5}, true},  // dentro
		{Vec3{-1, 1, -1}, Vec3{2, 1, 2}, true},        // diagonal
		{Vec3{-1, 1, 1}, Vec3{2, 1, 1}, false},        // rente à face
	}
	for i, c := range cases {
		if got := SegmentHitsBox(c.a, c.c, b); got != c.want {
			t.Errorf("caso %d: %v, esperado %v", i, got, c.want)
		}
	}
}

// A grade dá o mesmo resultado que testar todas as caixas.
func TestIndexMatchesBrute(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	m := &Map{}
	for i := 0; i < 80; i++ {
		x, z := r.Float64()*40-20, r.Float64()*30-15
		m.Boxes = append(m.Boxes, bx(x, 0, z, x+0.3+r.Float64()*4, 0.5+r.Float64()*4, z+0.3+r.Float64()*4))
	}
	m.Boxes = append(m.Boxes, bx(-25, 0, -18, 25, 8, -17), bx(-25, 0, 17, 25, 8, 18)) // garante a extensão
	for _, cell := range []float64{1, 2, 3.7} {
		ix := NewIndex(m, cell)
		sc := ix.NewScratch()
		for i := 0; i < 20000; i++ {
			a := Vec3{r.Float64()*44 - 22, r.Float64() * 5, r.Float64()*32 - 16}
			b := Vec3{r.Float64()*44 - 22, r.Float64() * 5, r.Float64()*32 - 16}
			if i%10 == 0 { // segmentos alinhados aos eixos
				b.Z = a.Z
			}
			if got, want := ix.Blocked(a, b, sc), m.BlockedBrute(a, b); got != want {
				t.Fatalf("célula %.1f, %v → %v: grade %v, força bruta %v", cell, a, b, got, want)
			}
		}
	}
}

func TestOverlapsAndSupport(t *testing.T) {
	m := &Map{Boxes: []AABB{bx(0, 0, 0, 2, 1.5, 2)}}
	c := Cylinder{R: 0.4, H: 1.8}
	if !m.Overlaps(Vec3{2.3, 0, 1}, c) {
		t.Error("cilindro a 0,3 m da face deveria invadir")
	}
	if m.Overlaps(Vec3{2.4, 0, 1}, c) {
		t.Error("cilindro encostado na face não deveria invadir")
	}
	if m.Overlaps(Vec3{1, 1.5, 1}, c) {
		t.Error("em pé no topo não invade")
	}
	if y, ok := m.Support(1, 1, 1.5, Eps, 0.4); !ok || y != 1.5 {
		t.Errorf("apoio no topo: %v %v", y, ok)
	}
	if _, ok := m.Support(2.45, 1, 1.5, Eps, 0.4); ok {
		t.Error("fora da borda não deveria ter apoio")
	}
}

func BenchmarkIndexBlocked(b *testing.B) {
	r := rand.New(rand.NewPCG(3, 4))
	m := &Map{}
	for i := 0; i < 60; i++ {
		x, z := r.Float64()*40-20, r.Float64()*30-15
		m.Boxes = append(m.Boxes, bx(x, 0, z, x+1+r.Float64()*3, 1+r.Float64()*4, z+1+r.Float64()*3))
	}
	ix := NewIndex(m, 2)
	sc := ix.NewScratch()
	segs := make([][2]Vec3, 1024)
	for i := range segs {
		segs[i] = [2]Vec3{
			{r.Float64()*40 - 20, 1.6, r.Float64()*30 - 15},
			{r.Float64()*40 - 20, 1.0, r.Float64()*30 - 15},
		}
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		s := segs[i%len(segs)]
		ix.Blocked(s[0], s[1], sc)
	}
}
