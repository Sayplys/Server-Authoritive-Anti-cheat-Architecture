// Package geom tem a geometria estática do mapa (AABB) e as consultas de
// colisão do cilindro do avatar.
//
// Convenção: Y é vertical; o cilindro tem a base em (x, y, z), raio R e
// altura H. O chão é o plano y = 0 mais o topo das AABB.
package geom

import "math"

// Eps é a tolerância geométrica (epsilon_geo).
const Eps = 1e-4

// Vec3 é um vetor em metros.
type Vec3 struct{ X, Y, Z float64 }

// AABB é uma caixa alinhada aos eixos.
type AABB struct{ Min, Max Vec3 }

// Map é o conjunto de AABB estáticas, com o plano y = 0 como chão.
type Map struct {
	Boxes []AABB
}

// Cylinder descreve o avatar.
type Cylinder struct{ R, H float64 }

// circleRectDist2 devolve o quadrado da distância, no plano XZ, entre o ponto
// (x, z) e o retângulo da caixa.
func circleRectDist2(x, z float64, b AABB) float64 {
	dx := math.Max(b.Min.X-x, math.Max(0, x-b.Max.X))
	dz := math.Max(b.Min.Z-z, math.Max(0, z-b.Max.Z))
	return dx*dx + dz*dz
}

// verticalOverlap indica se o intervalo [y, y+h] invade a caixa além de Eps.
func verticalOverlap(y, h float64, b AABB) bool {
	return y < b.Max.Y-Eps && y+h > b.Min.Y+Eps
}

// footprintOverlap indica se o círculo de raio r em (x, z) invade o retângulo
// da caixa além de Eps.
func footprintOverlap(x, z, r float64, b AABB) bool {
	rr := r - Eps
	return circleRectDist2(x, z, b) < rr*rr
}

// Overlaps indica se o cilindro com base em p invade alguma caixa.
func (m *Map) Overlaps(p Vec3, c Cylinder) bool {
	for _, b := range m.Boxes {
		if verticalOverlap(p.Y, c.H, b) && footprintOverlap(p.X, p.Z, c.R, b) {
			return true
		}
	}
	return p.Y < -Eps
}

// contactOffset devolve até onde o centro do círculo pode avançar no eixo, a
// partir da face da caixa, dada a distância perpendicular d ao retângulo:
// sqrt(R² − d²), ou 0 se d ≥ R.
func contactOffset(r, d float64) (float64, bool) {
	if d >= r {
		return 0, false
	}
	return math.Sqrt(r*r - d*d), true
}

// MoveX desloca o cilindro em dx no eixo X, parando no primeiro contato.
// Devolve a nova coordenada x e se houve bloqueio.
func (m *Map) MoveX(p Vec3, dx float64, c Cylinder) (float64, bool) {
	return m.moveAxis(p.X, p.Z, p.Y, dx, c, false)
}

// MoveZ desloca o cilindro em dz no eixo Z, parando no primeiro contato.
func (m *Map) MoveZ(p Vec3, dz float64, c Cylinder) (float64, bool) {
	return m.moveAxis(p.Z, p.X, p.Y, dz, c, true)
}

// moveAxis move a coordenada a (X, ou Z se swap) em delta, com a outra
// coordenada horizontal o fixa.
func (m *Map) moveAxis(a, o, y, delta float64, c Cylinder, swap bool) (float64, bool) {
	if delta == 0 {
		return a, false
	}
	target := a + delta
	blocked := false
	for _, b := range m.Boxes {
		if !verticalOverlap(y, c.H, b) {
			continue
		}
		aMin, aMax, oMin, oMax := b.Min.X, b.Max.X, b.Min.Z, b.Max.Z
		if swap {
			aMin, aMax, oMin, oMax = b.Min.Z, b.Max.Z, b.Min.X, b.Max.X
		}
		dO := math.Max(oMin-o, math.Max(0, o-oMax))
		// O movimento para na distância R; a sobreposição só conta abaixo de
		// R − Eps, o que deixa uma folga contra erro de arredondamento.
		off, touch := contactOffset(c.R, dO)
		if !touch {
			continue
		}
		if delta > 0 {
			limit := aMin - off
			if a <= limit+Eps && target > limit {
				target, blocked = math.Max(a, limit), true
			}
		} else {
			limit := aMax + off
			if a >= limit-Eps && target < limit {
				target, blocked = math.Min(a, limit), true
			}
		}
	}
	return target, blocked
}

// Support devolve a altura de apoio mais alta em [y−depth, y+Eps] sob o
// círculo em (x, z): o chão (0) ou o topo de uma caixa.
func (m *Map) Support(x, z, y, depth, r float64) (float64, bool) {
	best, found := math.Inf(-1), false
	if y-depth <= Eps && y >= -Eps {
		best, found = 0, true
	}
	for _, b := range m.Boxes {
		top := b.Max.Y
		if top > y+Eps || top < y-depth-Eps {
			continue
		}
		if footprintOverlap(x, z, r, b) && top > best {
			best, found = top, true
		}
	}
	return best, found
}

// Ceiling devolve a face inferior mais baixa em [yTop−Eps, yTop+rise] acima
// do círculo em (x, z), para um cilindro cujo topo está em yTop.
func (m *Map) Ceiling(x, z, yTop, rise, r float64) (float64, bool) {
	best, found := math.Inf(1), false
	for _, b := range m.Boxes {
		bottom := b.Min.Y
		if bottom < yTop-Eps || bottom > yTop+rise+Eps {
			continue
		}
		if footprintOverlap(x, z, r, b) && bottom < best {
			best, found = bottom, true
		}
	}
	return best, found
}
