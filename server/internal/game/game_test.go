package game

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"math"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"fpsac/internal/geom"
	"fpsac/internal/proto"
	"fpsac/server/internal/telemetry"
)

// testClient é um cliente mínimo: handshake, comandos a 64 Hz e leitura de
// snapshots.
type testClient struct {
	t     *testing.T
	conn  *net.UDPConn
	id    uint8
	mu    sync.Mutex
	snaps []proto.Snapshot
}

func dial(t *testing.T, srv netip.AddrPort, nonce uint32) *testClient {
	t.Helper()
	conn, err := net.DialUDP("udp", nil, net.UDPAddrFromAddrPort(srv))
	if err != nil {
		t.Fatal(err)
	}
	c := &testClient{t: t, conn: conn}
	buf := make([]byte, 2048)
	for try := 0; try < 50; try++ {
		conn.Write(proto.AppendHello(nil, proto.Hello{ClientNonce: nonce}))
		conn.SetReadDeadline(time.Now().Add(50 * time.Millisecond))
		n, err := conn.Read(buf)
		if err != nil {
			continue
		}
		w, err := proto.DecodeWelcome(buf[:n])
		if err == nil && w.ClientNonce == nonce {
			c.id = w.PlayerID
			conn.SetReadDeadline(time.Time{})
			go c.read()
			return c
		}
	}
	t.Fatal("sem WELCOME")
	return nil
}

func (c *testClient) read() {
	buf := make([]byte, 2048)
	for {
		n, err := c.conn.Read(buf)
		if err != nil {
			return
		}
		s, err := proto.DecodeSnapshot(buf[:n], nil)
		if err != nil {
			continue
		}
		s.Entities = append([]proto.Entity(nil), s.Entities...)
		c.mu.Lock()
		c.snaps = append(c.snaps, s)
		c.mu.Unlock()
	}
}

func (c *testClient) send(b []byte) { c.conn.Write(b) }

// serverTick devolve o tick do último snapshot recebido (ou 1).
func (c *testClient) serverTick() uint32 {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.snaps) == 0 {
		return 1
	}
	return c.snaps[len(c.snaps)-1].Tick
}

type rec struct {
	kind uint8
	body []byte
}

func readLog(t *testing.T, path string) []rec {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(b[:8]) != string(telemetry.FileHeader) {
		t.Fatalf("%s: cabeçalho %x", path, b[:8])
	}
	sizes := map[uint8]int{
		telemetry.KindPlayerTick: telemetry.PlayerTickSize, telemetry.KindTickTiming: telemetry.TickTimingSize,
		telemetry.KindReject: telemetry.RejectSize, telemetry.KindPush: telemetry.PushSize,
		telemetry.KindShot: telemetry.ShotSize, telemetry.KindCombat: telemetry.CombatSize,
	}
	var out []rec
	for off := 8; off < len(b); {
		if len(b)-off < 3 {
			t.Fatalf("%s: enquadramento truncado em %d", path, off)
		}
		k, n := b[off], int(binary.LittleEndian.Uint16(b[off+1:]))
		if want, ok := sizes[k]; ok && n != want {
			t.Fatalf("%s: tipo %d com %d B, esperado %d", path, k, n, want)
		}
		if off+3+n > len(b) {
			t.Fatalf("%s: corpo truncado", path)
		}
		out = append(out, rec{k, b[off+3 : off+3+n]})
		off += 3 + n
	}
	return out
}

func f64(b []byte) float64 { return math.Float64frombits(binary.LittleEndian.Uint64(b)) }

// Um cliente anda e gira a 600°/s (abaixo de ω_max) por 3 s contra uma
// parede; outro fica parado. Nada deve violar os limites, e os logs devem
// seguir protocol/LOGS.md.
func TestServerEndToEnd(t *testing.T) {
	if testing.Short() {
		t.Skip("teste de 3 s")
	}
	dir := t.TempDir()
	ready := make(chan netip.AddrPort, 1)
	cfg := DefaultConfig()
	cfg.Addr = "127.0.0.1:0"
	cfg.Ticks = 3 * 64
	cfg.LogDir = dir
	cfg.Ready = ready
	cfg.Map = &geom.Map{Boxes: []geom.AABB{{Min: geom.Vec3{X: 3, Z: -20}, Max: geom.Vec3{X: 4, Y: 3, Z: 20}}}}
	cfg.Spawns = []Spawn{{Pos: geom.Vec3{X: 0, Z: 0}, Yaw: 90}, {Pos: geom.Vec3{X: -5, Z: 0}, Yaw: 0}}
	srv, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- srv.Run(context.Background()) }()
	addr := <-ready

	a := dial(t, addr, 0xA)
	b := dial(t, addr, 0xB)

	// Comandos inválidos: devem ser rejeitados e contados.
	nan := proto.AppendCmd(nil, proto.Cmd{Seq: 1, MX: float32(math.NaN())})
	a.send(nan)                                                                  // A7
	a.send(append(proto.AppendCmd(nil, proto.Cmd{Seq: 1}), 0, 0, 0, 0))          // A1: u_k com dt
	a.send(append(proto.AppendCmd(nil, proto.Cmd{Seq: 1}), make([]byte, 12)...)) // A4: u_k com posição

	tk := time.NewTicker(time.Second / 64)
	defer tk.Stop()
	yaw := float32(90)
	stop := time.After(2500 * time.Millisecond)
	seq := uint32(0)
loop:
	for {
		select {
		case <-stop:
			break loop
		case <-tk.C:
			seq++
			yaw += 600.0 / 64
			a.send(proto.AppendCmd(nil, proto.Cmd{Seq: seq, Tick: a.serverTick() + 1, MZ: 1, MX: 0.3, Yaw: yaw, Buttons: proto.ButtonJump}))
			b.send(proto.AppendCmd(nil, proto.Cmd{Seq: seq, Tick: b.serverTick() + 1, Yaw: 0}))
		}
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}

	// Resumo.
	raw, err := os.ReadFile(filepath.Join(dir, "summary.json"))
	if err != nil {
		t.Fatal(err)
	}
	var sum summary
	if err := json.Unmarshal(raw, &sum); err != nil {
		t.Fatal(err)
	}
	if sum.Rejects["NONFINITE"] != 1 || sum.Rejects["LEN"] != 2 {
		t.Errorf("rejeições %v, esperado NONFINITE=1 e LEN=2", sum.Rejects)
	}
	if sum.LogDropped+sum.SendLogDrop+sum.RxDropped != 0 {
		t.Errorf("descartes de log ou recepção: %+v", sum)
	}
	for _, p := range sum.Players {
		if p.TruncAnomaly != 0 {
			t.Errorf("jogador %d: %d truncamentos anômalos com comandos legítimos", p.ID, p.TruncAnomaly)
		}
		if p.Applied < 100 {
			t.Errorf("jogador %d: só %d comandos aplicados", p.ID, p.Applied)
		}
	}
	if sum.LateTicks > uint64(sum.Ticks)/20 {
		t.Errorf("%d de %d ticks atrasados", sum.LateTicks, sum.Ticks)
	}

	// Log autoritativo: limites por tick, e nenhuma penetração na parede.
	pp := cfg.Params
	prev := map[uint8][]byte{}
	ticks := 0
	for _, r := range readLog(t, filepath.Join(dir, "server.log.bin")) {
		switch r.kind {
		case telemetry.KindTickTiming:
			ticks++
		case telemetry.KindPlayerTick:
			id := r.body[4]
			flags := binary.LittleEndian.Uint16(r.body[5:])
			x, y, z := f64(r.body[28:]), f64(r.body[36:]), f64(r.body[44:])
			if cfg.Map.Overlaps(geom.Vec3{X: x, Y: y, Z: z}, pp.Avatar) {
				t.Fatalf("jogador %d dentro da geometria em (%.3f, %.3f, %.3f)", id, x, y, z)
			}
			if p, ok := prev[id]; ok && flags&telemetry.FRoundStart == 0 {
				d := math.Hypot(x-f64(p[28:]), z-f64(p[44:]))
				if d > pp.VMax*pp.Dt()+1e-9 {
					t.Fatalf("jogador %d: deslocamento %.6f m num tick", id, d)
				}
				dyaw := math.Abs(math.Mod(f64(r.body[60:])-f64(p[60:])+540, 360) - 180)
				if dyaw > pp.MaxTurn()+1e-9 {
					t.Fatalf("jogador %d: rotação %.4f° num tick", id, dyaw)
				}
			}
			prev[id] = r.body
		}
	}
	if ticks != int(cfg.Ticks) {
		t.Errorf("%d registros de tempo, esperado %d", ticks, cfg.Ticks)
	}

	// Snapshots recebidos: A vê B como entidade, e o próprio estado avança.
	a.mu.Lock()
	defer a.mu.Unlock()
	if len(a.snaps) < 100 {
		t.Fatalf("A recebeu só %d snapshots", len(a.snaps))
	}
	last := a.snaps[len(a.snaps)-1]
	if len(last.Entities) != 1 || last.Entities[0].ID != b.id {
		t.Fatalf("A deveria ver só B: %+v", last.Entities)
	}
	if last.LastSeq == 0 {
		t.Fatal("last_seq não avançou")
	}
	if proto.DequantPos(last.Self.X) > 3-pp.Avatar.R+0.002 {
		t.Fatalf("A atravessou a parede: x = %.3f", proto.DequantPos(last.Self.X))
	}

	// Log de envio: todo snapshot e o WELCOME, com os bytes exatos.
	sends, welcomes := 0, 0
	for _, r := range readLog(t, filepath.Join(dir, "send.log.bin")) {
		if r.kind != telemetry.KindSend {
			continue
		}
		dg := r.body[telemetry.SendFixedSize:]
		if _, err := proto.Decode(dg, proto.ServerToClient); err != nil {
			t.Fatalf("datagrama do log não decodifica: %v", err)
		}
		if proto.Type(dg[3]) == proto.TypeWelcome {
			welcomes++
		} else {
			sends++
		}
	}
	if welcomes < 2 || sends < 2*100 {
		t.Fatalf("log de envio: %d WELCOME, %d snapshots", welcomes, sends)
	}
}
