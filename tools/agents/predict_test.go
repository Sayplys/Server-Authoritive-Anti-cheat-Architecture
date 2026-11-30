package main

import (
	"math/rand"
	"testing"

	"fpsac/internal/geom"
	"fpsac/internal/mapdata"
	"fpsac/internal/proto"
	"fpsac/internal/sim"
	"fpsac/internal/trace"
)

// predictRef é a predição como era na tag coleta-v2: reaplica desde
// LastSeq+1, sem limite. Serve de referência para a equivalência (D30).
func (r *runner) predictRef(a *agent, s *proto.Snapshot) sim.Player {
	pl := sim.Player{
		Pos: geom.Vec3{X: proto.DequantPos(s.Self.X), Y: proto.DequantPos(s.Self.Y), Z: proto.DequantPos(s.Self.Z)},
		VY:  proto.DequantPos(s.Self.VY), Yaw: proto.DequantYaw(s.Self.Yaw), Pitch: proto.DequantPitch(s.Self.Pitch),
		Grounded: s.Self.Flags&proto.FlagGrounded != 0,
	}
	sent := int(a.sentMax.Load())
	for seq := int(s.LastSeq) + 1; seq <= sent && seq <= r.tr.Ticks; seq++ {
		if r.tr.RoundStart(seq) {
			sp := r.tr.Spawn(r.tr.RoundOf(seq), a.id)
			pl = sim.Player{Pos: geom.Vec3{X: sp.X, Y: sp.Y, Z: sp.Z}, Yaw: sp.Yaw, Grounded: true}
		}
		c := r.tr.Cmd(seq, a.id)
		sim.Step(r.pp, r.m, &pl, sim.Input{
			MX: float64(c.MX), MZ: float64(c.MZ), Yaw: float64(c.Yaw), Pitch: float64(c.Pitch),
			Jump: c.Buttons&proto.ButtonJump != 0,
		})
	}
	return pl
}

func testRunner(t *testing.T, ticks, roundTicks int) *runner {
	t.Helper()
	md, err := mapdata.Load("../../maps/arena.json")
	if err != nil {
		t.Fatal(err)
	}
	tr, err := trace.New(trace.Header{Agents: 2, Ticks: ticks, RoundTicks: roundTicks, MapHash: md.Hash})
	if err != nil {
		t.Fatal(err)
	}
	rng := rand.New(rand.NewSource(30))
	for round := 0; round < tr.Rounds(); round++ {
		for id := 0; id < tr.Agents; id++ {
			sp := md.Spawns[rng.Intn(len(md.Spawns))]
			tr.SetSpawn(round, id, trace.Spawn{X: sp.Pos[0], Y: sp.Pos[1], Z: sp.Pos[2], Yaw: sp.Yaw})
		}
	}
	for tick := 1; tick <= ticks; tick++ {
		for id := 0; id < tr.Agents; id++ {
			var b uint8
			if rng.Intn(8) == 0 {
				b = proto.ButtonJump
			}
			tr.SetCmd(tick, id, trace.Cmd{MX: float32(rng.Float64()*2 - 1), MZ: float32(rng.Float64()*2 - 1),
				Yaw: float32(rng.Float64() * 360), Pitch: float32(rng.Float64()*120 - 60), Buttons: b})
		}
	}
	return &runner{tr: tr, m: md.Geom(), pp: sim.Default()}
}

// A predição com o início limitado (replayStart) é idêntica à de referência
// em todo par (último confirmado, último enviado), inclusive os que cruzam um
// início de rodada, passam do fim do traço ou nunca foram confirmados.
func TestPredictEquivalentToReference(t *testing.T) {
	r := testRunner(t, 260, 48)
	a := &agent{id: 1}
	self := proto.SelfState{X: 1234, Y: 0, Z: -2345, VY: 0, Yaw: 9000, Pitch: 0, Flags: proto.FlagGrounded}
	n := 0
	for last := 0; last <= r.tr.Ticks; last++ {
		for sent := last; sent <= r.tr.Ticks+2; sent++ {
			a.sentMax.Store(uint32(sent))
			s := &proto.Snapshot{LastSeq: uint32(last), Self: self}
			if got, want := r.predict(a, s), r.predictRef(a, s); got != want {
				t.Fatalf("LastSeq=%d sent=%d: %+v, referência %+v", last, sent, got, want)
			}
			n++
		}
	}
	t.Logf("%d pares idênticos", n)
}

// Um atacante nunca confirmado (LastSeq = 0) reaplica no máximo uma rodada.
func TestReplayStartBoundedForUnackedSender(t *testing.T) {
	h := trace.Header{Ticks: 11520, RoundTicks: 1920}
	for sent := 1; sent <= h.Ticks+5; sent++ {
		st := replayStart(h, 0, sent)
		end := sent
		if end > h.Ticks {
			end = h.Ticks
		}
		if n := end - st + 1; n > h.RoundTicks || n < 1 {
			t.Fatalf("sent=%d: reaplica %d comandos (início %d)", sent, n, st)
		}
	}
	if st := replayStart(h, 100, 90); st != 101 {
		t.Fatalf("sem nada a reaplicar, início %d, esperado 101", st)
	}
}
