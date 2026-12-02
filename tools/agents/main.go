// Command agents roda todos os agentes headless de um traço contra o servidor.
//
//	agents -server 127.0.0.1:7777 -trace traces/arena/n16_s1.trace -map maps/arena.json -log runs/x
//
// Cada agente entra em sequência (o id de jogador é o índice no traço),
// reproduz os comandos do traço sem reagir aos snapshots (seq = tick do
// traço), faz a self-prediction a cada snapshot e mede a latência de resposta
// (C5). Logs em protocol/LOGS.md, "Log dos agentes".
//
// Com -attack, o agente -attacker injeta um ataque da Tabela 3.1 (attack.go):
//
//	agents ... -attack A3 -mag 5 -attacker 0
package main

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"math"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"sort"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"fpsac/internal/geom"
	"fpsac/internal/mapdata"
	"fpsac/internal/proto"
	"fpsac/internal/sim"
	"fpsac/internal/snapview"
	"fpsac/internal/trace"
)

const (
	kindArrival  = 10
	kindAck      = 11
	kindSendTick = 12
)

var le = binary.LittleEndian

// logWriter grava registros enquadrados por uma goroutine.
type logWriter struct {
	ch   chan []byte
	done chan error
}

func newLog(path string) (*logWriter, error) {
	f, err := os.Create(path)
	if err != nil {
		return nil, err
	}
	w := &logWriter{ch: make(chan []byte, 1<<16), done: make(chan error, 1)}
	go func() {
		buf := make([]byte, 0, 1<<20)
		buf = append(buf, 'F', 'W', 'L', 'G', 1, 0, 0, 0)
		var werr error
		for rec := range w.ch {
			buf = append(buf, rec...)
			if len(buf) > 1<<20 && werr == nil {
				_, werr = f.Write(buf)
				buf = buf[:0]
			}
		}
		if werr == nil {
			_, werr = f.Write(buf)
		}
		if cerr := f.Close(); werr == nil {
			werr = cerr
		}
		w.done <- werr
	}()
	return w, nil
}

func (w *logWriter) put(kind uint8, body []byte) {
	rec := make([]byte, 0, 3+len(body))
	rec = append(rec, kind)
	rec = le.AppendUint16(rec, uint16(len(body)))
	w.ch <- append(rec, body...)
}

func (w *logWriter) close() error {
	close(w.ch)
	return <-w.done
}

type agent struct {
	id      int
	conn    *net.UDPConn
	sendNs  []atomic.Int64 // instante de envio por seq (índice = seq)
	sentMax atomic.Uint32  // maior seq enviado
	sendErr uint64         // datagramas recusados pelo sistema (só a goroutine de envio escreve)

	ackSnap atomic.Uint32 // último snapshot reconstruído (vai no ack_snapshot)

	// Só a goroutine de leitura usa os campos abaixo.
	views    snapview.Ring
	noBase   uint64 // delta com base indisponível
	espSum   uint64 // A8: soma de oponentes com posição conhecida, por snapshot
	lastAck  uint32
	snaps    uint64
	badSnaps uint64
	acks     uint64
}

type runner struct {
	tr   *trace.Trace
	m    *geom.Map
	pp   sim.Params
	t0   time.Time
	log  *logWriter
	stop atomic.Bool
	atk  *attack // nil = só agentes legítimos
}

func (r *runner) now() int64 { return time.Since(r.t0).Nanoseconds() }

func (r *runner) join(srv *net.UDPAddr, id int) (*agent, error) {
	conn, err := net.DialUDP("udp", nil, srv)
	if err != nil {
		return nil, err
	}
	if err := conn.SetReadBuffer(1 << 20); err != nil {
		conn.Close()
		return nil, fmt.Errorf("agente %d: buffer de recepção: %w", id, err)
	}
	nonce := uint32(0xA6E00000) | uint32(id)
	buf := make([]byte, 2048)
	for try := 0; try < 100; try++ {
		// HELLO perdido ou recusado (servidor ainda subindo) é repetido pelo laço.
		_, _ = conn.Write(proto.AppendHello(nil, proto.Hello{ClientNonce: nonce}))
		if err := conn.SetReadDeadline(time.Now().Add(50 * time.Millisecond)); err != nil {
			conn.Close()
			return nil, fmt.Errorf("agente %d: %w", id, err)
		}
		n, err := conn.Read(buf)
		if err != nil {
			continue
		}
		w, err := proto.DecodeWelcome(buf[:n])
		if err != nil || w.ClientNonce != nonce {
			continue
		}
		if int(w.PlayerID) != id {
			conn.Close()
			return nil, fmt.Errorf("agente %d recebeu o id %d (o servidor já tinha jogadores?)", id, w.PlayerID)
		}
		if err := conn.SetReadDeadline(time.Time{}); err != nil {
			conn.Close()
			return nil, fmt.Errorf("agente %d: %w", id, err)
		}
		maxSeq := r.tr.Ticks
		if r.atk != nil && r.atk.Player == id {
			maxSeq = r.atk.maxSeq()
		}
		return &agent{id: id, conn: conn, sendNs: make([]atomic.Int64, maxSeq+1)}, nil
	}
	conn.Close()
	return nil, fmt.Errorf("agente %d sem WELCOME", id)
}

// predict refaz a pose prevista: estado do snapshot mais os comandos enviados
// e ainda não aplicados, com a mesma simulação do servidor.
func (r *runner) predict(a *agent, s *proto.Snapshot) sim.Player {
	pl := sim.Player{
		Pos: geom.Vec3{X: proto.DequantPos(s.Self.X), Y: proto.DequantPos(s.Self.Y), Z: proto.DequantPos(s.Self.Z)},
		VY:  proto.DequantPos(s.Self.VY), Yaw: proto.DequantYaw(s.Self.Yaw), Pitch: proto.DequantPitch(s.Self.Pitch),
		Grounded: s.Self.Flags&proto.FlagGrounded != 0,
	}
	sent := int(a.sentMax.Load())
	for seq := replayStart(r.tr.Header, int(s.LastSeq), sent); seq <= sent && seq <= r.tr.Ticks; seq++ {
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

// replayStart é o primeiro seq que a predição reaplica: o seguinte ao último
// confirmado, mas nunca antes do início da rodada do último enviado. O que vem
// antes desse início seria descartado pelo reaparecimento (RoundStart), então
// o resultado é o mesmo de reaplicar desde LastSeq+1; só o custo fica limitado
// a uma rodada. Sem isso, um atacante que nunca é confirmado (A1: todo comando
// rejeitado) reaplica a execução inteira a cada snapshot e satura o gerador
// (decisão D30).
func replayStart(h trace.Header, lastSeq, sent int) int {
	start := lastSeq + 1
	if sent > h.Ticks {
		sent = h.Ticks
	}
	if sent >= 1 {
		if rs := h.RoundOf(sent)*h.RoundTicks + 1; rs > start {
			start = rs
		}
	}
	return start
}

func (r *runner) read(a *agent, wg *sync.WaitGroup) {
	defer wg.Done()
	buf := make([]byte, 2048)
	var ents []proto.Entity
	for {
		n, err := a.conn.Read(buf)
		recv := r.now()
		if err != nil {
			return
		}
		if t, err := proto.PeekType(buf[:n], proto.ServerToClient); err == nil && t == proto.TypeWelcome {
			continue // WELCOME atrasado de um HELLO repetido (rede com RTT > 50 ms)
		}
		s, err := proto.DecodeSnapshot(buf[:n], ents)
		if err != nil {
			a.badSnaps++
			continue
		}
		ents = s.Entities
		var base *snapview.View
		if s.BaseTick != 0 {
			base = a.views.Get(s.BaseTick)
		}
		v := a.views.Slot(s.Tick)
		if err := snapview.Apply(v, base, &s); err != nil {
			// Base fora da janela: não confirma este snapshot.
			v.Tick = 0
			a.noBase++
		} else if s.Tick > a.ackSnap.Load() {
			a.ackSnap.Store(s.Tick)
		}
		if v.Tick != 0 && r.atk != nil && r.atk.Player == a.id {
			if r.atk.ID == "A12" {
				r.atk.setView(v)
			}
			for id := range v.Ents {
				if e := &v.Ents[id]; e.Spatial && id%2 != a.id%2 {
					a.espSum++
				}
			}
		}
		a.snaps++
		if r.atk != nil && r.atk.Player == a.id {
			r.atk.setAuth(proto.DequantPos(s.Self.X), proto.DequantPos(s.Self.Y), proto.DequantPos(s.Self.Z))
		}
		pl := r.predict(a, &s)
		body := make([]byte, 0, 83)
		body = append(body, uint8(a.id))
		body = le.AppendUint64(body, uint64(recv))
		body = le.AppendUint32(body, s.Tick)
		body = le.AppendUint32(body, s.LastSeq)
		body = le.AppendUint16(body, uint16(n))
		for _, v := range [...]float64{pl.Pos.X, pl.Pos.Y, pl.Pos.Z, pl.Yaw, pl.Pitch,
			proto.DequantPos(s.Self.X), proto.DequantPos(s.Self.Y), proto.DequantPos(s.Self.Z)} {
			body = le.AppendUint64(body, math.Float64bits(v))
		}
		r.log.put(kindArrival, body)

		// C5: primeira confirmação de cada seq.
		for seq := a.lastAck + 1; seq <= s.LastSeq && int(seq) < len(a.sendNs); seq++ {
			sent := a.sendNs[seq].Load()
			if sent == 0 {
				continue
			}
			ack := make([]byte, 0, 21)
			ack = append(ack, uint8(a.id))
			ack = le.AppendUint32(ack, seq)
			ack = le.AppendUint64(ack, uint64(sent))
			ack = le.AppendUint64(ack, uint64(recv))
			r.log.put(kindAck, ack)
			a.acks++
		}
		if s.LastSeq > a.lastAck {
			a.lastAck = s.LastSeq
		}
	}
}

// waitUntil: espera ativa no último 1,5 ms, como no servidor (D12).
func (r *runner) waitUntil(ctx context.Context, ns int64) error {
	for {
		d := time.Duration(ns - r.now())
		if d <= 0 {
			return nil
		}
		if d > 1500*time.Microsecond {
			t := time.NewTimer(d - 1500*time.Microsecond)
			select {
			case <-ctx.Done():
				t.Stop()
				return ctx.Err()
			case <-t.C:
			}
			continue
		}
		runtime.Gosched()
	}
}

func (r *runner) send(ctx context.Context, agents []*agent) error {
	period := (time.Second / time.Duration(r.pp.TickHz)).Nanoseconds()
	base := r.now()
	pkt := make([]byte, 0, proto.CmdSize)
	for tick := 1; tick <= r.tr.Ticks; tick++ {
		scheduled := base + int64(tick-1)*period
		if err := r.waitUntil(ctx, scheduled); err != nil {
			return err
		}
		start := r.now()
		for _, a := range agents {
			c := r.tr.Cmd(tick, a.id)
			if r.atk != nil && r.atk.Player == a.id {
				pkts, seqs := r.atk.packets(tick, c)
				for i, p := range pkts {
					if seq := seqs[i]; seq != 0 && int(seq) < len(a.sendNs) {
						a.sendNs[seq].Store(r.now())
						a.sentMax.Store(seq)
					}
					a.write(p)
				}
				continue
			}
			pkt = proto.AppendCmd(pkt[:0], proto.Cmd{
				Seq: uint32(tick), Tick: uint32(tick), AckSnapshot: a.lastAckSnapshot(),
				MX: c.MX, MZ: c.MZ, Yaw: c.Yaw, Pitch: c.Pitch, Buttons: c.Buttons,
			})
			a.sendNs[tick].Store(r.now())
			a.sentMax.Store(uint32(tick))
			a.write(pkt)
		}
		body := make([]byte, 0, 20)
		body = le.AppendUint32(body, uint32(tick))
		body = le.AppendUint64(body, uint64(scheduled))
		body = le.AppendUint64(body, uint64(start))
		r.log.put(kindSendTick, body)
	}
	return nil
}

// write envia um datagrama e conta a recusa do sistema, que não é perda de rede.
func (a *agent) write(p []byte) {
	if _, err := a.conn.Write(p); err != nil {
		a.sendErr++
	}
}

// lastAckSnapshot é o último snapshot reconstruído: a base do próximo delta.
func (a *agent) lastAckSnapshot() uint32 { return a.ackSnap.Load() }

type agentSummary struct {
	ID        int    `json:"id"`
	Snapshots uint64 `json:"snapshots"`
	BadSnaps  uint64 `json:"bad_snapshots"`
	NoBase    uint64 `json:"delta_without_base"`
	Acks      uint64 `json:"acks"`
	SendErrs  uint64 `json:"send_errors"`
}

type summary struct {
	Trace           string         `json:"trace"`
	Agents          int            `json:"agents"`
	Ticks           int            `json:"ticks"`
	SendIntervalP99 float64        `json:"send_interval_p99_ms"`
	SendIntervalMax float64        `json:"send_interval_max_ms"`
	SendValid       bool           `json:"send_valid"`
	PerAgent        []agentSummary `json:"per_agent"`
	Attack          *attackSummary `json:"attack,omitempty"`
}

type attackSummary struct {
	ID     string  `json:"id"`
	Mag    float64 `json:"mag"`
	Player int     `json:"player"`
	// A8: média de oponentes com posição conhecida por snapshot recebido.
	ESPKnown float64 `json:"esp_known_enemies_mean,omitempty"`
}

func main() {
	srvAddr := flag.String("server", "127.0.0.1:7777", "endereço do servidor")
	traceFile := flag.String("trace", "", "traço")
	mapFile := flag.String("map", "maps/arena.json", "mapa (para a self-prediction)")
	logDir := flag.String("log", "run", "pasta dos logs")
	atkID := flag.String("attack", "", "ataque injetado no atacante: A1–A12 (vazio = nenhum)")
	atkMag := flag.String("mag", "", "magnitude do ataque (vazio = padrão, ver attack.go)")
	atkPlayer := flag.Int("attacker", 0, "id do agente atacante")
	external := flag.Int("external", -1, "id do traço reproduzido por um cliente externo (Unity), que entra antes; -1 = nenhum")
	flag.Parse()

	fail := func(err error) {
		fmt.Fprintln(os.Stderr, "agents:", err)
		os.Exit(1)
	}
	tr, err := trace.Load(*traceFile)
	if err != nil {
		fail(err)
	}
	md, err := mapdata.Load(*mapFile)
	if err != nil {
		fail(err)
	}
	if md.Hash != tr.MapHash {
		fail(fmt.Errorf("traço do mapa %08x, mapa %08x", tr.MapHash, md.Hash))
	}
	srv, err := net.ResolveUDPAddr("udp", *srvAddr)
	if err != nil {
		fail(err)
	}
	if err := os.MkdirAll(*logDir, 0o755); err != nil {
		fail(err)
	}
	r := &runner{tr: tr, m: md.Geom(), pp: sim.Default(), t0: time.Now()}
	if *atkID != "" {
		if r.atk, err = newAttack(*atkID, *atkMag, *atkPlayer, tr, r.pp.TickHz); err != nil {
			fail(err)
		}
	}
	if r.log, err = newLog(filepath.Join(*logDir, "agents.log.bin")); err != nil {
		fail(err)
	}

	if *external >= tr.Agents {
		fail(fmt.Errorf("-external %d fora de 0..%d", *external, tr.Agents-1))
	}
	all := make([]*agent, tr.Agents)
	var agents []*agent
	for i := range all {
		if i == *external {
			continue // o cliente externo já entrou com esse id
		}
		if all[i], err = r.join(srv, i); err != nil {
			fail(err)
		}
		agents = append(agents, all[i])
	}
	var wg sync.WaitGroup
	for _, a := range agents {
		wg.Add(1)
		go r.read(a, &wg)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	sendErr := r.send(ctx, agents)
	// Espera os últimos snapshots e encerra.
	time.Sleep(500 * time.Millisecond)
	for _, a := range agents {
		_, _ = a.conn.Write(proto.AppendBye(nil, proto.Bye{Reason: 1})) // o servidor encerra sozinho sem o BYE
		_ = a.conn.Close()
	}
	wg.Wait()
	if err := r.log.close(); err != nil {
		fail(err)
	}
	if sendErr != nil && !errors.Is(sendErr, context.Canceled) {
		fail(sendErr)
	}
	if err := writeSummary(*logDir, *traceFile, tr, agents, r.atk); err != nil {
		fail(err)
	}
}

// writeSummary relê os SendTick do log para o controle do gerador de carga.
func writeSummary(dir, traceFile string, tr *trace.Trace, agents []*agent, atk *attack) error {
	b, err := os.ReadFile(filepath.Join(dir, "agents.log.bin"))
	if err != nil {
		return err
	}
	var starts []int64
	for off := 8; off+3 <= len(b); {
		k, n := b[off], int(le.Uint16(b[off+1:]))
		if k == kindSendTick {
			starts = append(starts, int64(le.Uint64(b[off+3+12:])))
		}
		off += 3 + n
	}
	var iv []float64
	for i := 1; i < len(starts); i++ {
		iv = append(iv, float64(starts[i]-starts[i-1])/1e6)
	}
	sort.Float64s(iv)
	sum := summary{Trace: traceFile, Agents: tr.Agents, Ticks: tr.Ticks}
	if len(iv) > 0 {
		sum.SendIntervalP99 = iv[int(0.99*float64(len(iv)-1))]
		sum.SendIntervalMax = iv[len(iv)-1]
	}
	sum.SendValid = sum.SendIntervalP99 <= 15.625+1
	for _, a := range agents {
		sum.PerAgent = append(sum.PerAgent, agentSummary{ID: a.id, Snapshots: a.snaps, BadSnaps: a.badSnaps, NoBase: a.noBase, Acks: a.acks, SendErrs: a.sendErr})
	}
	if atk != nil {
		sum.Attack = &attackSummary{ID: atk.ID, Mag: atk.Mag, Player: atk.Player}
		if a := byID(agents, atk.Player); a != nil && atk.ID == "A8" && a.snaps > 0 {
			sum.Attack.ESPKnown = float64(a.espSum) / float64(a.snaps)
		}
	}
	out, err := json.MarshalIndent(sum, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "agents.json"), append(out, '\n'), 0o644)
}

func byID(agents []*agent, id int) *agent {
	for _, a := range agents {
		if a.id == id {
			return a
		}
	}
	return nil
}
