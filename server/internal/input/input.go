// Package input é o buffer de entrada por cliente (METODOLOGIA.md, 3.3.3):
// 3 slots ordenados por seq, pré-enchimento D = 2, um comando aplicado por
// tick, Drop-Tail quando cheio e Comando Nulo quando vazio, com retorno ao
// pré-enchimento depois de esvaziar. Sem command banking.
package input

import "fpsac/internal/proto"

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
	slots       [Slots]proto.Cmd
	n           int
	filling     bool
	lastApplied uint32
	hasApplied  bool
	prevNull    bool
	roundTick   uint32
	C           Counters
}

// New cria um buffer em pré-enchimento.
func New() *Buffer { return &Buffer{filling: true} }

// Reset esvazia o buffer no início de uma rodada que começa em roundTick:
// comandos com Tick < roundTick passam a ser descartados.
func (b *Buffer) Reset(roundTick uint32) {
	b.n, b.filling, b.prevNull, b.roundTick = 0, true, false, roundTick
}

// LastApplied devolve o último seq aplicado (0 se nenhum).
func (b *Buffer) LastApplied() uint32 { return b.lastApplied }

// Len devolve o número de comandos no buffer.
func (b *Buffer) Len() int { return b.n }

// Push recebe um comando já desserializado.
func (b *Buffer) Push(c proto.Cmd) PushResult {
	switch {
	case c.Tick < b.roundTick:
		b.C.Round++
		return DiscardRound
	case b.hasApplied && c.Seq <= b.lastApplied:
		b.C.DiscardLate++
		return DiscardLate
	}
	i := 0
	for ; i < b.n; i++ {
		if b.slots[i].Seq == c.Seq {
			b.C.DiscardDup++
			return DiscardDup
		}
		if b.slots[i].Seq > c.Seq {
			break
		}
	}
	if b.n == Slots {
		b.C.DiscardOverflow++
		return DiscardOverflow
	}
	copy(b.slots[i+1:b.n+1], b.slots[i:b.n])
	b.slots[i] = c
	b.n++
	return Accepted
}

// Pop devolve o comando do tick: o de menor seq, ou Comando Nulo.
func (b *Buffer) Pop() Popped {
	p := Popped{AfterNull: b.prevNull}
	if b.filling && b.n >= Prefill {
		b.filling = false
	}
	if b.filling || b.n == 0 {
		if !b.filling {
			b.filling = true
			b.C.Starvations++
		}
		p.Null = true
		b.prevNull = true
		b.C.Null++
		return p
	}
	p.Cmd = b.slots[0]
	copy(b.slots[:b.n-1], b.slots[1:b.n])
	b.n--
	p.Gap = b.hasApplied && p.Cmd.Seq > b.lastApplied+1
	b.lastApplied, b.hasApplied = p.Cmd.Seq, true
	b.prevNull = false
	b.C.Applied++
	return p
}
