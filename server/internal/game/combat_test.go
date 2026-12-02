package game

import (
	"bytes"
	"encoding/binary"
	"math"
	"net"
	"net/netip"
	"path/filepath"
	"testing"

	"fpsac/internal/geom"
	"fpsac/internal/proto"
	"fpsac/server/internal/input"
	"fpsac/server/internal/telemetry"
)

// directRun roda o servidor sem a recepção por rede: as sessões são criadas
// à mão e cada tick recebe no buffer o comando de cmd, de forma
// determinística (sem relógio nem perda). Os snapshots vão para um socket
// local que ninguém lê. Devolve os datagramas do log de envio, na ordem, e o
// log autoritativo.
func directRun(t *testing.T, cfg Config, ticks uint32, cmd func(id uint8, tick uint32) proto.Cmd) (sends [][]byte, log []rec, sum *Server) {
	t.Helper()
	dir := t.TempDir()
	cfg.LogDir = dir
	s, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if s.log, err = telemetry.Create(filepath.Join(dir, "server.log.bin"), 4096); err != nil {
		t.Fatal(err)
	}
	if s.sendLog, err = telemetry.Create(filepath.Join(dir, "send.log.bin"), 4096); err != nil {
		t.Fatal(err)
	}
	if s.conn, err = net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)}); err != nil {
		t.Fatal(err)
	}
	sink := s.conn.LocalAddr().(*net.UDPAddr).AddrPort()
	for i := 0; i < cfg.MaxPlayers; i++ {
		ss := &session{id: uint8(i), addr: sink, buf: input.New()}
		s.sessions[netip.AddrPortFrom(netip.MustParseAddr("127.0.0.2"), uint16(9000+i))] = ss
		s.byID[i], s.all = ss, append(s.all, ss)
		s.respawn(ss)
	}
	for s.tick = 1; s.tick <= ticks; s.tick++ {
		for _, ss := range s.byID {
			c := cmd(ss.id, s.tick)
			c.Seq, c.Tick = s.tick, s.tick
			ss.buf.Push(c)
			if s.tick > 1 {
				ss.ack = s.tick - 1 // o cliente confirmou o snapshot anterior: deltas
			}
		}
		s.step(s.now())
	}
	s.lastTick = ticks
	s.conn.Close()
	if err := s.log.Close(); err != nil {
		t.Fatal(err)
	}
	if err := s.sendLog.Close(); err != nil {
		t.Fatal(err)
	}
	for _, r := range readLog(t, filepath.Join(dir, "send.log.bin")) {
		if r.kind == telemetry.KindSend {
			sends = append(sends, r.body[telemetry.SendFixedSize:])
		}
	}
	return sends, readLog(t, filepath.Join(dir, "server.log.bin")), s
}

// Dois pares frente a frente a 5 m: o par 0–1 em campo aberto, o par 2–3
// separado por uma parede. Os quatro seguram o disparo em todo tick, parados.
func combatScenario(on bool) (Config, func(uint8, uint32) proto.Cmd) {
	cfg := DefaultConfig()
	cfg.MaxPlayers = 4
	cfg.FoW = true
	cfg.Combat = on
	cfg.Map = &geom.Map{Boxes: []geom.AABB{{Min: geom.Vec3{X: 8, Z: 2}, Max: geom.Vec3{X: 12, Y: 3, Z: 2.5}}}}
	cfg.Spawns = []Spawn{
		{Pos: geom.Vec3{X: 0, Z: 0}, Yaw: 0}, {Pos: geom.Vec3{X: 0, Z: 5}, Yaw: 180},
		{Pos: geom.Vec3{X: 10, Z: 0}, Yaw: 0}, {Pos: geom.Vec3{X: 10, Z: 5}, Yaw: 180},
	}
	cmd := func(id uint8, tick uint32) proto.Cmd {
		return proto.Cmd{Yaw: float32(cfg.Spawns[id].Yaw), Buttons: proto.ButtonFire}
	}
	return cfg, cmd
}

func TestCombatCadenceAndTargets(t *testing.T) {
	cfg, cmd := combatScenario(true)
	const ticks = 200
	_, log, s := directRun(t, cfg, ticks, cmd)

	shots := map[uint8][]uint32{}
	combatRecs := 0
	for _, r := range log {
		switch r.kind {
		case telemetry.KindShot:
			tick, shooter, target, flags := binary.LittleEndian.Uint32(r.body), r.body[4], r.body[5], r.body[6]
			dist := math.Float64frombits(binary.LittleEndian.Uint64(r.body[8:]))
			shots[shooter] = append(shots[shooter], tick)
			want := map[uint8]uint8{0: 1, 1: 0, 2: 255, 3: 255}[shooter]
			if target != want || flags != 0 {
				t.Fatalf("tick %d: jogador %d acertou %d (flags %d), esperado %d", tick, shooter, target, flags, want)
			}
			if target != 255 && math.Abs(dist-4.6) > 1e-9 {
				t.Fatalf("tick %d: distância %g, esperado 4,6 m", tick, dist)
			}
		case telemetry.KindCombat:
			combatRecs++
		}
	}
	if combatRecs != ticks {
		t.Errorf("%d registros de combate, esperado um por tick (%d)", combatRecs, ticks)
	}
	total := 0
	for id := uint8(0); id < 4; id++ {
		ts := shots[id]
		total += len(ts)
		if len(ts) < ticks/7-2 {
			t.Fatalf("jogador %d: só %d disparos em %d ticks", id, len(ts), ticks)
		}
		for i := 1; i < len(ts); i++ {
			if ts[i]-ts[i-1] != 7 {
				t.Fatalf("jogador %d: disparos nos ticks %d e %d (cadência de 7 ticks)", id, ts[i-1], ts[i])
			}
		}
	}
	var sumShots, sumHits, held uint64
	for _, ss := range s.all {
		sumShots, sumHits, held = sumShots+ss.c.Shots, sumHits+ss.c.Hits, held+ss.c.FireHeld
	}
	if sumShots != uint64(total) || sumHits != uint64(len(shots[0])+len(shots[1])) || held == 0 {
		t.Errorf("contadores: %d disparos, %d acertos, %d retidos", sumShots, sumHits, held)
	}
}

// O combate não muda nada do que é enviado: os snapshots são idênticos byte
// a byte com e sem -combat (C3, C5 e H2b não dependem dele, D31).
func TestCombatDoesNotChangeSnapshots(t *testing.T) {
	cfgOn, cmd := combatScenario(true)
	cfgOff, _ := combatScenario(false)
	on, _, _ := directRun(t, cfgOn, 300, cmd)
	off, logOff, _ := directRun(t, cfgOff, 300, cmd)
	if len(on) != len(off) || len(on) != 4*300 {
		t.Fatalf("%d e %d datagramas, esperado %d", len(on), len(off), 4*300)
	}
	for i := range on {
		if !bytes.Equal(on[i], off[i]) {
			t.Fatalf("datagrama %d difere com -combat", i)
		}
	}
	for _, r := range logOff {
		if r.kind == telemetry.KindShot || r.kind == telemetry.KindCombat {
			t.Fatal("registro de combate sem -combat")
		}
	}
}
