package game

import (
	"context"
	"net/netip"
	"testing"
	"time"

	"fpsac/internal/geom"
	"fpsac/internal/proto"
	"fpsac/internal/snapview"
)

// lastTick devolve o tick do último snapshot recebido (0 se nenhum), usado
// como ack_snapshot.
func (c *testClient) lastTick() uint32 {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.snaps) == 0 {
		return 0
	}
	return c.snaps[len(c.snaps)-1].Tick
}

// runFoW roda 1 s com A (id 0) em x = 0 olhando para +X, o oponente B (id 1)
// em x = 8 e o aliado C (id 2) em x = 8, z = 5; os clientes confirmam os
// snapshots. Devolve os snapshots recebidos por A.
func runFoW(t *testing.T, m *geom.Map) []proto.Snapshot {
	t.Helper()
	ready := make(chan netip.AddrPort, 1)
	cfg := DefaultConfig()
	cfg.Addr, cfg.Ticks, cfg.LogDir, cfg.Ready, cfg.FoW, cfg.Map = "127.0.0.1:0", 64, t.TempDir(), ready, true, m
	cfg.WaitPlayers = 3
	cfg.Spawns = []Spawn{{Pos: geom.Vec3{}, Yaw: 90}, {Pos: geom.Vec3{X: 8}, Yaw: 270}, {Pos: geom.Vec3{X: 8, Z: 5}, Yaw: 270}}
	srv, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- srv.Run(context.Background()) }()
	addr := <-ready
	cs := []*testClient{dial(t, addr, 1), dial(t, addr, 2), dial(t, addr, 3)}
	tk := time.NewTicker(time.Second / 64)
	defer tk.Stop()
	stop := time.After(1200 * time.Millisecond)
	seq := uint32(0)
loop:
	for {
		select {
		case <-stop:
			break loop
		case <-tk.C:
			seq++
			for i, c := range cs {
				yaw := float32(cfg.Spawns[i].Yaw)
				c.send(proto.AppendCmd(nil, proto.Cmd{Seq: seq, Tick: c.serverTick() + 1, AckSnapshot: c.lastTick(), Yaw: yaw}))
			}
		}
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	a := cs[0]
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.id != 0 || len(a.snaps) < 50 {
		t.Fatalf("A: id %d, %d snapshots", a.id, len(a.snaps))
	}
	return a.snaps
}

// reconstruct aplica os snapshots em ordem e devolve a visão final e quantos
// vieram em delta.
func reconstruct(t *testing.T, snaps []proto.Snapshot, check func(v *snapview.View)) int {
	var ring snapview.Ring
	deltas := 0
	for i := range snaps {
		s := &snaps[i]
		var base *snapview.View
		if s.BaseTick != 0 {
			deltas++
			base = ring.Get(s.BaseTick)
		}
		v := ring.Slot(s.Tick)
		if err := snapview.Apply(v, base, s); err != nil {
			t.Fatalf("snapshot %d: %v", s.Tick, err)
		}
		check(v)
	}
	return deltas
}

func TestFoWHidesOccludedOpponent(t *testing.T) {
	if testing.Short() {
		t.Skip("teste de 1 s")
	}
	wall := &geom.Map{Boxes: []geom.AABB{{Min: geom.Vec3{X: 3, Z: -20}, Max: geom.Vec3{X: 4, Y: 3, Z: 20}}}}
	snaps := runFoW(t, wall)
	deltas := reconstruct(t, snaps, func(v *snapview.View) {
		if b := v.Ents[1]; b.Spatial || !b.Known || b.Team != 1 {
			t.Fatalf("tick %d: oponente atrás da parede na visão de A: %+v", v.Tick, b)
		}
		if c := v.Ents[2]; !c.Spatial || c.X != 8000 || c.Z != 5000 {
			t.Fatalf("tick %d: aliado sem posição na visão de A: %+v", v.Tick, c)
		}
	})
	if deltas < len(snaps)/2 {
		t.Errorf("só %d de %d snapshots em delta, com os clientes confirmando", deltas, len(snaps))
	}
}

func TestFoWSendsVisibleOpponent(t *testing.T) {
	if testing.Short() {
		t.Skip("teste de 1 s")
	}
	snaps := runFoW(t, &geom.Map{})
	reconstruct(t, snaps, func(v *snapview.View) {
		if b := v.Ents[1]; !b.Spatial || b.X != 8000 {
			t.Fatalf("tick %d: oponente visível sem posição na visão de A: %+v", v.Tick, b)
		}
	})
}
