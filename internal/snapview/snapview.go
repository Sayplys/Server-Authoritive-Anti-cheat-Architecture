// Package snapview é a visão de um cliente sobre as outras entidades e a
// codificação delta dos snapshots (METODOLOGIA.md, 3.3.5; protocol/SPEC.md,
// 3.4): o servidor monta o snapshot contra a última visão confirmada pelo
// cliente, e o cliente reconstrói a visão aplicando o snapshot à base.
//
// Compartilhado pelo servidor e pelos agentes (decisão D11); o oráculo de
// confidencialidade reimplementa a reconstrução em Python, só pela SPEC.
package snapview

import (
	"fmt"

	"fpsac/internal/proto"
)

// MaxIDs é o número de ids de jogador.
const MaxIDs = proto.MaxEntities + 1

// History é o número de visões guardadas por cliente (Sanglard, 2012: 32).
const History = 32

// MaxBaseAge é a idade máxima da base do delta, em ticks (16 = 250 ms).
const MaxBaseAge = 16

// Ent é o que o cliente sabe de uma entidade.
type Ent struct {
	Known   bool // metadados recebidos
	Spatial bool // posição e rotação presentes (não removida por DESPAWN)
	X, Y, Z int16
	Yaw     uint16
	Pitch   int16
	Team    uint8
	State   uint8
}

// View é a visão completa de um cliente num tick.
type View struct {
	Tick uint32
	Ents [MaxIDs]Ent
}

// Delta acrescenta a dst os registros que levam a visão base (nil = snapshot
// completo, sem base) à visão cur, em ordem crescente de id.
func Delta(dst []proto.Entity, base, cur *View) []proto.Entity {
	var zero Ent
	for id := range cur.Ents {
		c := &cur.Ents[id]
		b := &zero
		if base != nil {
			b = &base.Ents[id]
		}
		var e proto.Entity
		if c.Spatial {
			if !b.Spatial || b.X != c.X || b.Y != c.Y || b.Z != c.Z {
				e.Mask |= proto.MaskPos
				e.X, e.Y, e.Z = c.X, c.Y, c.Z
			}
			if !b.Spatial || b.Yaw != c.Yaw || b.Pitch != c.Pitch {
				e.Mask |= proto.MaskRot
				e.Yaw, e.Pitch = c.Yaw, c.Pitch
			}
		} else if b.Spatial {
			e.Mask |= proto.MaskDespawn
		}
		if c.Known && (!b.Known || b.Team != c.Team || b.State != c.State) {
			e.Mask |= proto.MaskMeta
			e.Team, e.State = c.Team, c.State
		}
		if e.Mask != 0 {
			e.ID = uint8(id)
			dst = append(dst, e)
		}
	}
	return dst
}

// Apply reconstrói em out a visão do snapshot s a partir de base (nil quando
// s.BaseTick = 0).
func Apply(out *View, base *View, s *proto.Snapshot) error {
	if s.BaseTick == 0 {
		*out = View{}
	} else {
		if base == nil || base.Tick != s.BaseTick {
			return fmt.Errorf("base %d indisponível", s.BaseTick)
		}
		*out = *base
	}
	out.Tick = s.Tick
	for _, e := range s.Entities {
		if int(e.ID) >= MaxIDs {
			return fmt.Errorf("id %d", e.ID)
		}
		x := &out.Ents[e.ID]
		if e.Mask&proto.MaskDespawn != 0 {
			x.Spatial = false
			x.X, x.Y, x.Z, x.Yaw, x.Pitch = 0, 0, 0, 0, 0
		}
		if e.Mask&(proto.MaskPos|proto.MaskRot) != 0 && !x.Spatial {
			// Reaparição: o protocolo exige POS e ROT juntos.
			if e.Mask&(proto.MaskPos|proto.MaskRot) != proto.MaskPos|proto.MaskRot {
				return fmt.Errorf("entidade %d reaparece sem POS e ROT", e.ID)
			}
			x.Spatial = true
		}
		if e.Mask&proto.MaskPos != 0 {
			x.X, x.Y, x.Z = e.X, e.Y, e.Z
		}
		if e.Mask&proto.MaskRot != 0 {
			x.Yaw, x.Pitch = e.Yaw, e.Pitch
		}
		if e.Mask&proto.MaskMeta != 0 {
			x.Known, x.Team, x.State = true, e.Team, e.State
		}
	}
	return nil
}

// Ring guarda as últimas History visões, indexadas por tick.
type Ring struct{ v [History]View }

// Put guarda a visão.
func (r *Ring) Put(v *View) { r.v[v.Tick%History] = *v }

// Get devolve a visão do tick, se ainda estiver guardada.
func (r *Ring) Get(tick uint32) *View {
	if tick == 0 {
		return nil
	}
	v := &r.v[tick%History]
	if v.Tick != tick {
		return nil
	}
	return v
}

// Slot devolve o espaço onde a visão do tick será montada.
func (r *Ring) Slot(tick uint32) *View { return &r.v[tick%History] }
