//go:build equiv

package game

// Equivalência entre versões do servidor (D31, D36). Conduz o servidor de
// forma determinística, sem relógio nem rede no caminho dos comandos: os
// comandos do traço entram direto na fila de recepção, um tick por vez, e os
// datagramas enviados a cada cliente são lidos de sockets locais. Imprime um
// SHA-256 dos datagramas e outro dos contadores determinísticos do resumo
// (por jogador, estados do filtro e raios). O mesmo arquivo roda em duas
// árvores (por exemplo, a tag coleta-v4 e a versão nova); hashes iguais
// mostram que as duas enviam os mesmos bytes com as mesmas opções.
//
//	go test -tags equiv -run TestEquiv -v ./server/internal/game/ \
//	    -args -trace traces/arena/n16_s1.trace -map maps/arena.json

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"flag"
	"fmt"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"sort"
	"testing"
	"time"

	"fpsac/internal/geom"
	"fpsac/internal/mapdata"
	"fpsac/internal/proto"
	"fpsac/internal/trace"
	"fpsac/server/internal/combat"
	"fpsac/server/internal/fow"
	"fpsac/server/internal/telemetry"
)

var (
	eqTrace = flag.String("trace", "", "traço (caminho a partir da raiz do repositório)")
	eqMap   = flag.String("map", "", "mapa JSON (caminho a partir da raiz do repositório)")
	eqTicks = flag.Int("ticks", 3840, "ticks conduzidos (3.840 = duas rodadas)")
)

type eqMode struct {
	name   string
	fow    bool
	points int
	tauMs  float64
	margin float64
	combat bool
}

func TestEquiv(t *testing.T) {
	if *eqTrace == "" || *eqMap == "" {
		t.Skip("sem -trace e -map")
	}
	root := filepath.Join("..", "..", "..")
	modes := []eqMode{
		{name: "global"},
		{name: "fow_P2a", fow: true, points: 10, tauMs: 81.25, margin: 15},
		{name: "fow_P3", fow: true, points: 10, tauMs: 181.25, margin: 90},
		{name: "fow3_P2a", fow: true, points: 3, tauMs: 31.25, margin: 15},
		{name: "fow_P1_combate", fow: true, points: 10, tauMs: 51.25, margin: 15, combat: true},
		{name: "global_combate", combat: true},
	}
	for _, m := range modes {
		d, c := runEquiv(t, root, m)
		fmt.Printf("EQUIV %-16s datagramas %x contadores %x\n", m.name, d, c)
	}
}

func runEquiv(t *testing.T, root string, m eqMode) ([]byte, []byte) {
	tr, err := trace.Load(rootPath(root, *eqTrace))
	if err != nil {
		t.Fatal(err)
	}
	md, err := mapdata.Load(rootPath(root, *eqMap))
	if err != nil {
		t.Fatal(err)
	}
	cfg := DefaultConfig()
	cfg.Map, cfg.MapHash = md.Geom(), md.Hash
	cfg.Spawns = make([]Spawn, len(md.Spawns))
	for i, s := range md.Spawns {
		cfg.Spawns[i] = Spawn{Pos: s.Vec(), Yaw: s.Yaw}
	}
	cfg.RoundSpawns = func(round, id int) Spawn {
		if round >= tr.Rounds() || id >= tr.Agents {
			return cfg.Spawns[id%len(cfg.Spawns)]
		}
		sp := tr.Spawn(round, id)
		return Spawn{Pos: geom.Vec3{X: sp.X, Y: sp.Y, Z: sp.Z}, Yaw: sp.Yaw}
	}
	cfg.FoW = m.fow
	if m.fow {
		cfg.FoWParams = fow.Default()
		cfg.FoWParams.Points, cfg.FoWParams.Tau, cfg.FoWParams.Margin = m.points, m.tauMs/1000, m.margin
	}
	cfg.Combat = m.combat
	cfg.CombatParams.IntervalTicks = combat.IntervalFor(600, cfg.Params.TickHz)
	cfg.LogDir = t.TempDir()
	cfg.Addr = "127.0.0.1:0"
	s, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if s.log, err = telemetry.Create(filepath.Join(cfg.LogDir, "server.log.bin"), 4096); err != nil {
		t.Fatal(err)
	}
	if s.sendLog, err = telemetry.Create(filepath.Join(cfg.LogDir, "send.log.bin"), 4096); err != nil {
		t.Fatal(err)
	}
	if s.conn, err = net.ListenUDP("udp", net.UDPAddrFromAddrPort(netip.MustParseAddrPort("127.0.0.1:0"))); err != nil {
		t.Fatal(err)
	}
	local := s.conn.LocalAddr().(*net.UDPAddr).AddrPort()
	s.t0 = time.Now()

	n := tr.Agents
	cl := make([]*net.UDPConn, n)
	addr := make([]netip.AddrPort, n)
	for i := range cl {
		c, err := net.ListenUDP("udp", net.UDPAddrFromAddrPort(netip.MustParseAddrPort("127.0.0.1:0")))
		if err != nil {
			t.Fatal(err)
		}
		c.SetReadBuffer(1 << 20)
		cl[i], addr[i] = c, c.LocalAddr().(*net.UDPAddr).AddrPort()
	}
	h := sha256.New()
	buf := make([]byte, 2048)
	recv := func(i int, tick uint32) {
		cl[i].SetReadDeadline(time.Now().Add(2 * time.Second))
		k, err := cl[i].Read(buf)
		if err != nil {
			t.Fatalf("cliente %d, tick %d: %v", i, tick, err)
		}
		var hdr [9]byte
		hdr[0] = byte(i)
		binary.LittleEndian.PutUint32(hdr[1:], tick)
		binary.LittleEndian.PutUint32(hdr[5:], uint32(k))
		h.Write(hdr[:])
		h.Write(buf[:k])
	}
	// Entrada na ordem dos ids, como o lobby.
	blk, sendBlk := s.log.Block(), s.sendLog.Block()
	for i := range cl {
		s.handle(packet{data: proto.AppendHello(nil, proto.Hello{ClientNonce: uint32(1000 + i)}), from: addr[i]}, blk, sendBlk)
		recv(i, 0) // WELCOME
	}
	s.log.Submit(blk)
	s.sendLog.Submit(sendBlk)

	ticks := *eqTicks
	if ticks > tr.Ticks {
		ticks = tr.Ticks
	}
	for tick := 1; tick <= ticks; tick++ {
		s.tick = uint32(tick)
		for i := 0; i < n; i++ {
			c := tr.Cmd(tick, i)
			ack := uint32(0)
			if tick > 1 {
				ack = uint32(tick - 1)
			}
			b := proto.AppendCmd(nil, proto.Cmd{Seq: uint32(tick), Tick: uint32(tick), AckSnapshot: ack,
				MX: c.MX, MZ: c.MZ, Yaw: c.Yaw, Pitch: c.Pitch, Buttons: c.Buttons})
			s.rx <- packet{data: b, from: addr[i]}
		}
		s.step(s.now())
		for i := 0; i < n; i++ {
			recv(i, uint32(tick))
		}
	}
	s.lastTick = uint32(ticks)
	s.conn.Close()
	for _, w := range []*telemetry.Writer{s.log, s.sendLog} {
		if err := w.Close(); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range cl {
		c.Close()
	}
	if err := s.writeSummary(local); err != nil {
		t.Fatal(err)
	}
	return h.Sum(nil), summaryHash(t, filepath.Join(cfg.LogDir, "summary.json"))
}

// rootPath resolve um caminho relativo à raiz do repositório (ou absoluto).
func rootPath(root, p string) string {
	if filepath.IsAbs(p) {
		return p
	}
	return filepath.Join(root, p)
}

// summaryHash resume os campos determinísticos do summary.json: contadores
// por jogador (sem endereço), estados do filtro e raios.
func summaryHash(t *testing.T, path string) []byte {
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var sum map[string]any
	if err := json.Unmarshal(b, &sum); err != nil {
		t.Fatal(err)
	}
	keep := map[string]any{"ticks": sum["ticks"], "rejects": sum["rejects"]}
	if ps, ok := sum["players"].([]any); ok {
		for _, p := range ps {
			delete(p.(map[string]any), "addr")
		}
		keep["players"] = ps
	}
	if f, ok := sum["fow"].(map[string]any); ok {
		keep["fow"] = map[string]any{"rays": f["rays"], "states": f["pair_ticks_by_state"],
			"fov": f["fov_deg"], "margin": f["margin_deg"], "tau": f["tau_s"], "points": f["points"]}
	}
	out, _ := json.Marshal(sortedKeys(keep))
	s := sha256.Sum256(out)
	return s[:]
}

func sortedKeys(v any) any {
	switch x := v.(type) {
	case map[string]any:
		ks := make([]string, 0, len(x))
		for k := range x {
			ks = append(ks, k)
		}
		sort.Strings(ks)
		out := make([][2]any, 0, len(ks))
		for _, k := range ks {
			out = append(out, [2]any{k, sortedKeys(x[k])})
		}
		return out
	case []any:
		for i := range x {
			x[i] = sortedKeys(x[i])
		}
		return x
	}
	return v
}
