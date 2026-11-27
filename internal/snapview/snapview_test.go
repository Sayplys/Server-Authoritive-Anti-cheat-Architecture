package snapview

import (
	"math/rand/v2"
	"testing"

	"fpsac/internal/proto"
)

func randomView(r *rand.Rand, tick uint32) View {
	v := View{Tick: tick}
	for id := range v.Ents {
		e := &v.Ents[id]
		e.Known = id%7 != 0 // metadados nunca são esquecidos: ids ausentes ficam ausentes
		if e.Known {
			e.Team, e.State = uint8(id%2), uint8(r.IntN(2))
			e.Spatial = r.IntN(2) == 0
		}
		if e.Spatial {
			e.X, e.Y, e.Z = int16(r.IntN(3)), int16(r.IntN(3)), int16(r.IntN(3))
			e.Yaw, e.Pitch = uint16(r.IntN(3)), int16(r.IntN(3))
		}
	}
	return v
}

// O cliente reconstrói exatamente a visão do servidor, com e sem base,
// passando pela codificação real do snapshot.
func TestDeltaRoundTrip(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	for i := 0; i < 20000; i++ {
		base := randomView(r, 100)
		cur := randomView(r, 101)
		var b *View
		if i%3 > 0 {
			b = &base
		}
		snap := proto.Snapshot{Tick: 101, Entities: Delta(nil, b, &cur)}
		if b != nil {
			snap.BaseTick = 100
		}
		if len(snap.Entities) > proto.MaxEntities {
			// 32 ids não cabem num snapshot; o servidor nunca inclui o próprio cliente.
			continue
		}
		dec, err := proto.DecodeSnapshot(proto.AppendSnapshot(nil, &snap), nil)
		if err != nil {
			t.Fatal(err)
		}
		var got View
		if err := Apply(&got, b, &dec); err != nil {
			t.Fatal(err)
		}
		if got != cur {
			t.Fatalf("iteração %d: visão reconstruída difere\n got %+v\nwant %+v", i, got.Ents[:4], cur.Ents[:4])
		}
	}
}

func TestDeltaUnchangedIsEmpty(t *testing.T) {
	r := rand.New(rand.NewPCG(3, 4))
	v := randomView(r, 5)
	if d := Delta(nil, &v, &v); len(d) != 0 {
		t.Fatalf("delta de visões iguais com %d registros", len(d))
	}
}
