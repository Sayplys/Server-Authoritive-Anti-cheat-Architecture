// Package input é o buffer de entrada por cliente (METODOLOGIA.md, 3.3.3):
// 3 slots ordenados por seq, pré-enchimento D = 2, um comando aplicado por
// tick, Drop-Tail quando cheio e Comando Nulo quando vazio, com retorno ao
// pré-enchimento depois de esvaziar. Sem command banking.
package input

import (
	"fpsac/internal/proto"
	"fpsac/internal/vuln"
)

// Parâmetros de projeto.
const (
	Slots   = 3
	Prefill = 2
)

// PushResult classifica a chegada de um comando.
type PushResult uint8

const (
	Accepted        PushResult = iota
	DiscardLate                // seq ≤ último aplicado (fora de ordem tardio ou replay, A6)
	DiscardDup                 // seq já está no buffer
	DiscardOverflow            // buffer cheio, Drop-Tail (inundação, A3)
	DiscardRound               // comando destinado a uma rodada anterior
)

var pushNames = [...]string{"accepted", "late", "dup", "overflow", "round"}

func (r PushResult) String() string { return pushNames[r] }

// Popped é o comando a aplicar no tick.
type Popped struct {
	Cmd  proto.Cmd
	Null bool // Comando Nulo (buffer em pré-enchimento ou vazio)
	// Gap indica que o comando aplicado pula sequências (seq > último + 1).
	Gap bool
	// AfterNull indica que o tick anterior deste cliente aplicou Comando Nulo.
	AfterNull bool
}

// Counters acumula os eventos do buffer.
type Counters struct {
	Applied         uint64 `json:"applied"`
	Null            uint64 `json:"null"`
	DiscardLate     uint64 `json:"discard_late"`
	DiscardDup      uint64 `json:"discard_dup"`
	DiscardOverflow uint64 `json:"discard_overflow"`
	Round           uint64 `json:"discard_round"`
	Starvations     uint64 `json:"starvations"` // vezes que o buffer esvaziou
}

// Buffer é o buffer de um cliente. O valor zero não serve; use New.
type Buffer struct {
	slots       []proto.Cmd // ordenado por seq; len ≤ Slots no binário oficial
	filling     bool
	lastApplied uint32
	hasApplied  bool
	prevNull    bool
	roundTick   uint32
	C           Counters
}

// New cria um buffer em pré-enchimento.
func New() *Buffer { return &Buffer{slots: make([]proto.Cmd, 0, Slots), filling: true} }

// Reset prepara o buffer para uma rodada que começa em roundTick: descarta
// os comandos com Tick < roundTick (os que já estão no buffer e os que
// chegarem depois) e mantém os destinados à nova rodada, que podem ter
// chegado um pouco antes da virada. Volta ao pré-enchimento.
func (b *Buffer) Reset(roundTick uint32) {
	kept := b.slots[:0]
	for _, c := range b.slots {
		if c.Tick >= roundTick {
			kept = append(kept, c)
		} else {
			b.C.Round++
		}
	}
	b.slots, b.filling, b.prevNull, b.roundTick = kept, true, false, roundTick
}

// LastApplied devolve o último seq aplicado (0 se nenhum).
func (b *Buffer) LastApplied() uint32 { return b.lastApplied }

// Len devolve o número de comandos no buffer.
func (b *Buffer) Len() int { return len(b.slots) }

// Push recebe um comando já desserializado.
func (b *Buffer) Push(c proto.Cmd) PushResult {
	// Validação de seq (A6); desativável só no binário de controle.
	seqCheck := !(vuln.Enabled && vuln.Off(vuln.SeqCheck))
	switch {
	case c.Tick < b.roundTick:
		b.C.Round++
		return DiscardRound
	case seqCheck && b.hasApplied && c.Seq <= b.lastApplied:
		b.C.DiscardLate++
		return DiscardLate
	}
	i := 0
	for ; i < len(b.slots); i++ {
		if seqCheck && b.slots[i].Seq == c.Seq {
			b.C.DiscardDup++
			return DiscardDup
		}
		if b.slots[i].Seq > c.Seq {
			break
		}
	}
	// Drop-Tail (A3); sem limite de slots só no binário de controle.
	if len(b.slots) == Slots && !(vuln.Enabled && vuln.Off(vuln.CmdLimit)) {
		b.C.DiscardOverflow++
		return DiscardOverflow
	}
	b.slots = append(b.slots, proto.Cmd{})
	copy(b.slots[i+1:], b.slots[i:])
	b.slots[i] = c
	return Accepted
}

// Pop devolve o comando do tick: o de menor seq, ou Comando Nulo.
func (b *Buffer) Pop() Popped {
	p := Popped{AfterNull: b.prevNull}
	if b.filling && len(b.slots) >= Prefill {
		b.filling = false
	}
	if b.filling || len(b.slots) == 0 {
		if !b.filling {
			b.filling = true
			b.C.Starvations++
		}
		p.Null = true
		b.prevNull = true
		b.C.Null++
		return p
	}
	return b.take(p)
}

// PopExtra devolve mais um comando no mesmo tick, se houver. Só o binário de
// controle com o limite de comandos desativado (A3) o chama.
func (b *Buffer) PopExtra() (Popped, bool) {
	if len(b.slots) == 0 {
		return Popped{}, false
	}
	return b.take(Popped{}), true
}

func (b *Buffer) take(p Popped) Popped {
	p.Cmd = b.slots[0]
	b.slots = append(b.slots[:0], b.slots[1:]...)
	p.Gap = b.hasApplied && p.Cmd.Seq > b.lastApplied+1
	b.lastApplied, b.hasApplied = p.Cmd.Seq, true
	b.prevNull = false
	b.C.Applied++
	return p
}
