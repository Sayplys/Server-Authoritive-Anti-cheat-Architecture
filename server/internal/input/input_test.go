package input

import (
	"testing"

	"fpsac/internal/proto"
)

func cmd(seq uint32) proto.Cmd { return proto.Cmd{Seq: seq, Tick: 100} }

func pops(b *Buffer, n int) []Popped {
	out := make([]Popped, n)
	for i := range out {
		out[i] = b.Pop()
	}
	return out
}

func seqs(ps []Popped) []int {
	out := make([]int, len(ps))
	for i, p := range ps {
		if p.Null {
			out[i] = 0
		} else {
			out[i] = int(p.Cmd.Seq)
		}
	}
	return out
}

func eq(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestPrefillThenOnePerTick(t *testing.T) {
	b := New()
	b.Push(cmd(1))
	if p := b.Pop(); !p.Null {
		t.Fatal("com 1 comando, ainda em pré-enchimento: deveria ser Nulo")
	}
	b.Push(cmd(2))
	b.Push(cmd(3))
	got := seqs(pops(b, 4))
	if !eq(got, []int{1, 2, 3, 0}) {
		t.Fatalf("aplicados %v", got)
	}
}

func TestReorderingWithinBuffer(t *testing.T) {
	b := New()
	b.Push(cmd(3))
	b.Push(cmd(1))
	b.Push(cmd(2))
	if got := seqs(pops(b, 3)); !eq(got, []int{1, 2, 3}) {
		t.Fatalf("ordem %v", got)
	}
}

func TestLateAndDuplicate(t *testing.T) {
	b := New()
	b.Push(cmd(1))
	b.Push(cmd(2))
	if r := b.Push(cmd(2)); r != DiscardDup {
		t.Fatalf("duplicado: %v", r)
	}
	b.Pop() // aplica 1
	if r := b.Push(cmd(1)); r != DiscardLate {
		t.Fatalf("replay de seq aplicado: %v", r) // A6
	}
	if b.C.DiscardLate != 1 || b.C.DiscardDup != 1 {
		t.Fatalf("contadores %+v", b.C)
	}
}

// A3: 10 comandos por tick; só 3 cabem e 1 é aplicado por tick.
func TestFloodNeutralized(t *testing.T) {
	b := New()
	seq := uint32(0)
	applied := 0
	for tick := 0; tick < 64; tick++ {
		for k := 0; k < 10; k++ {
			seq++
			b.Push(cmd(seq))
		}
		if p := b.Pop(); !p.Null {
			applied++
		}
	}
	if applied != 64 {
		t.Fatalf("aplicados %d em 64 ticks", applied)
	}
	if b.C.DiscardOverflow == 0 {
		t.Fatal("inundação deveria gerar descartes por overflow")
	}
}

func TestStarvationReturnsToPrefill(t *testing.T) {
	b := New()
	b.Push(cmd(1))
	b.Push(cmd(2))
	pops(b, 2)
	p := b.Pop() // vazio
	if !p.Null || b.C.Starvations != 1 {
		t.Fatalf("esperado Nulo por esvaziamento: %+v %+v", p, b.C)
	}
	b.Push(cmd(3))
	if p := b.Pop(); !p.Null || !p.AfterNull {
		t.Fatalf("com 1 comando após esvaziar, ainda em pré-enchimento: %+v", p)
	}
	b.Push(cmd(5)) // 4 perdido
	p = b.Pop()
	if p.Null || p.Cmd.Seq != 3 || !p.AfterNull || p.Gap {
		t.Fatalf("esperado seq 3 depois do Nulo: %+v", p)
	}
	p = b.Pop()
	if p.Null || p.Cmd.Seq != 5 || !p.Gap {
		t.Fatalf("esperado seq 5 com lacuna: %+v", p)
	}
}

func TestRoundReset(t *testing.T) {
	b := New()
	b.Push(cmd(1))
	b.Push(cmd(2))
	b.Push(proto.Cmd{Seq: 3, Tick: 2020}) // já é da rodada nova
	b.Reset(2020)
	if b.Len() != 1 || b.C.Round != 2 {
		t.Fatalf("Reset deveria manter só o comando da rodada nova: len %d, descartados %d", b.Len(), b.C.Round)
	}
	if r := b.Push(proto.Cmd{Seq: 4, Tick: 2019}); r != DiscardRound {
		t.Fatalf("comando da rodada anterior: %v", r)
	}
	if r := b.Push(proto.Cmd{Seq: 5, Tick: 2020}); r != Accepted {
		t.Fatalf("comando da rodada nova: %v", r)
	}
}
