package geom

import "math"

// SegmentHitsBox indica se o segmento a→b atravessa o interior da caixa.
// Tocar a superfície não conta (método das placas, com desigualdade estrita).
func SegmentHitsBox(a, b Vec3, box AABB) bool {
	t0, t1 := 0.0, 1.0
	for _, ax := range [3][4]float64{
		{a.X, b.X - a.X, box.Min.X, box.Max.X},
		{a.Y, b.Y - a.Y, box.Min.Y, box.Max.Y},
		{a.Z, b.Z - a.Z, box.Min.Z, box.Max.Z},
	} {
		o, d, lo, hi := ax[0], ax[1], ax[2], ax[3]
		if d == 0 {
			if o <= lo || o >= hi {
				return false
			}
			continue
		}
		ta, tb := (lo-o)/d, (hi-o)/d
		if ta > tb {
			ta, tb = tb, ta
		}
		t0, t1 = math.Max(t0, ta), math.Min(t1, tb)
		if t0 >= t1 {
			return false
		}
	}
	return true
}

// Index é uma grade uniforme no plano XZ sobre as caixas de um mapa, para
// consultas de visada. É imutável depois de criada e pode ser usada por
// várias goroutines, cada uma com o seu Scratch.
type Index struct {
	m          *Map
	cell       float64
	x0, z0     float64
	nx, nz     int
	cells      [][]int32
	primitives int
}

// Scratch evita testar a mesma caixa duas vezes numa consulta.
type Scratch struct {
	mark  []uint32
	stamp uint32
}

// NewIndex constrói a grade com células de lado cell (m).
func NewIndex(m *Map, cell float64) *Index {
	ix := &Index{m: m, cell: cell, primitives: len(m.Boxes)}
	if len(m.Boxes) == 0 {
		return ix
	}
	minX, minZ := math.Inf(1), math.Inf(1)
	maxX, maxZ := math.Inf(-1), math.Inf(-1)
	for _, b := range m.Boxes {
		minX, minZ = math.Min(minX, b.Min.X), math.Min(minZ, b.Min.Z)
		maxX, maxZ = math.Max(maxX, b.Max.X), math.Max(maxZ, b.Max.Z)
	}
	ix.x0, ix.z0 = minX, minZ
	ix.nx = int(math.Ceil((maxX-minX)/cell)) + 1
	ix.nz = int(math.Ceil((maxZ-minZ)/cell)) + 1
	ix.cells = make([][]int32, ix.nx*ix.nz)
	for i, b := range m.Boxes {
		cx0, cz0 := ix.cellOf(b.Min.X, b.Min.Z)
		cx1, cz1 := ix.cellOf(b.Max.X, b.Max.Z)
		for cx := cx0; cx <= cx1; cx++ {
			for cz := cz0; cz <= cz1; cz++ {
				k := cz*ix.nx + cx
				ix.cells[k] = append(ix.cells[k], int32(i))
			}
		}
	}
	return ix
}

// Primitives devolve o número de caixas indexadas.
func (ix *Index) Primitives() int { return ix.primitives }

// Cells devolve as dimensões da grade.
func (ix *Index) Cells() (nx, nz int) { return ix.nx, ix.nz }

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func (ix *Index) cellOf(x, z float64) (int, int) {
	cx := clampInt(int(math.Floor((x-ix.x0)/ix.cell)), 0, ix.nx-1)
	cz := clampInt(int(math.Floor((z-ix.z0)/ix.cell)), 0, ix.nz-1)
	return cx, cz
}

// NewScratch cria o espaço de trabalho de uma goroutine.
func (ix *Index) NewScratch() *Scratch { return &Scratch{mark: make([]uint32, ix.primitives)} }

// Blocked indica se o segmento a→b atravessa alguma caixa. Percorre as células
// do segmento no plano XZ (Amanatides e Woo) e testa só as caixas delas.
func (ix *Index) Blocked(a, b Vec3, sc *Scratch) bool {
	if ix.primitives == 0 {
		return false
	}
	sc.stamp++
	if sc.stamp == 0 { // volta do contador
		clear(sc.mark)
		sc.stamp = 1
	}
	test := func(cx, cz int) bool {
		for _, i := range ix.cells[cz*ix.nx+cx] {
			if sc.mark[i] == sc.stamp {
				continue
			}
			sc.mark[i] = sc.stamp
			if SegmentHitsBox(a, b, ix.m.Boxes[i]) {
				return true
			}
		}
		return false
	}

	cx, cz := ix.cellOf(a.X, a.Z)
	ex, ez := ix.cellOf(b.X, b.Z)
	dx, dz := b.X-a.X, b.Z-a.Z
	stepX, stepZ := 1, 1
	if dx < 0 {
		stepX = -1
	}
	if dz < 0 {
		stepZ = -1
	}
	next := func(c int, step int, origin, x0, d float64) float64 {
		if d == 0 {
			return math.Inf(1)
		}
		bound := x0 + float64(c)*ix.cell
		if step > 0 {
			bound += ix.cell
		}
		return (bound - origin) / d
	}
	tMaxX := next(cx, stepX, a.X, ix.x0, dx)
	tMaxZ := next(cz, stepZ, a.Z, ix.z0, dz)
	tDeltaX, tDeltaZ := math.Inf(1), math.Inf(1)
	if dx != 0 {
		tDeltaX = ix.cell / math.Abs(dx)
	}
	if dz != 0 {
		tDeltaZ = ix.cell / math.Abs(dz)
	}
	for {
		if test(cx, cz) {
			return true
		}
		if cx == ex && cz == ez {
			return false
		}
		if tMaxX < tMaxZ {
			if tMaxX > 1 {
				return false
			}
			cx += stepX
			tMaxX += tDeltaX
		} else {
			if tMaxZ > 1 {
				return false
			}
			cz += stepZ
			tMaxZ += tDeltaZ
		}
		if cx < 0 || cz < 0 || cx >= ix.nx || cz >= ix.nz {
			return false
		}
	}
}

// BlockedBrute é a versão sem índice, para testes.
func (m *Map) BlockedBrute(a, b Vec3) bool {
	for _, box := range m.Boxes {
		if SegmentHitsBox(a, b, box) {
			return true
		}
	}
	return false
}
