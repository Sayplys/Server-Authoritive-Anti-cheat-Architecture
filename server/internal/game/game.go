// Package game é o servidor autoritativo: sessões UDP, laço de 64 Hz com
// medição por etapa, buffer de entrada, simulação, rodadas, snapshots e logs.
//
// Fase 1: modo global com snapshots completos. Delta e FoW entram na Fase 4.
package game

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"fpsac/internal/geom"
	"fpsac/internal/proto"
	"fpsac/internal/sim"
	"fpsac/internal/vuln"
	"fpsac/server/internal/input"
	"fpsac/server/internal/telemetry"
)

// Config é a configuração de uma execução.
type Config struct {
	Addr       string
	FoW        bool
	MaxPlayers int
	RoundTicks uint32 // 1920 = 30 s
	Ticks      uint32 // duração da execução em ticks; 0 = até cancelar
	Map        *geom.Map
	MapHash    uint32
	Spawns     []Spawn
	Params     sim.Params
	LogDir     string
	// WaitPlayers > 0: o tick 1 só começa quando esse número de jogadores
	// tiver entrado (o tick do traço é o tick do servidor).
	WaitPlayers int
	// RoundSpawns, se não for nil, dá a posição de início do jogador id na
	// rodada (0-based); senão usa Spawns[id].
	RoundSpawns func(round, id int) Spawn
	// Ready, se não for nil, recebe o endereço local depois do bind.
	Ready chan<- netip.AddrPort
}

// Spawn é uma posição e orientação de reposicionamento.
type Spawn struct {
	Pos geom.Vec3
	Yaw float64
}

// DefaultConfig devolve a configuração da metodologia sem mapa.
func DefaultConfig() Config {
	return Config{
		Addr:       ":7777",
		MaxPlayers: 32,
		RoundTicks: 1920,
		Map:        &geom.Map{},
		Params:     sim.Default(),
		LogDir:     ".",
	}
}

// Counters são os contadores auxiliares de um jogador (ver summary.json).
type Counters struct {
	input.Counters
	TruncNet     uint64 `json:"trunc_net"`
	TruncAnomaly uint64 `json:"trunc_anomaly"`
	Normalized   uint64 `json:"normalized"`
	JumpIgnored  uint64 `json:"jump_ignored"`
	PitchClamped uint64 `json:"pitch_clamped"`
	Rejects      uint64 `json:"rejects"`
}

type session struct {
	id       uint8
	addr     netip.AddrPort
	nonce    uint32
	buf      *input.Buffer
	pl       sim.Player
	c        Counters
	joinTick uint32
	// ext guarda os campos a mais do u_k^vuln por seq; só o binário de
	// controle o preenche.
	ext map[uint32]cmdExt
}

// cmdExt são os campos que o u_k^vuln acrescenta ao CMD (protocol/SPEC.md,
// seção 6): dt (A1, 37 B) ou posição (A4, 45 B).
type cmdExt struct {
	dt     float64
	pos    geom.Vec3
	hasPos bool
}

// Tamanhos do u_k^vuln.
const (
	cmdVulnDT  = proto.CmdSize + 4
	cmdVulnPos = proto.CmdSize + 12
)

// decodeCmdVuln aceita o u_k^vuln quando a defesa correspondente está
// desativada; senão devolve ok = false e o pacote segue a decodificação
// normal (e é rejeitado por tamanho).
func decodeCmdVuln(b []byte) (proto.Cmd, cmdExt, bool, error) {
	f := func(o int) float64 { return float64(math.Float32frombits(binary.LittleEndian.Uint32(b[o:]))) }
	var e cmdExt
	switch {
	case len(b) == cmdVulnDT && vuln.Off(vuln.FixedStep):
		e.dt = f(proto.CmdSize)
	case len(b) == cmdVulnPos && vuln.Off(vuln.Position):
		e.pos, e.hasPos = geom.Vec3{X: f(proto.CmdSize), Y: f(proto.CmdSize + 4), Z: f(proto.CmdSize + 8)}, true
	default:
		return proto.Cmd{}, e, false, nil
	}
	c, err := proto.DecodeCmd(b[:proto.CmdSize])
	return c, e, true, err
}

type packet struct {
	data   []byte
	from   netip.AddrPort
	recvNs int64
}

// Server é uma execução do servidor.
type Server struct {
	cfg      Config
	conn     *net.UDPConn
	t0       time.Time
	tick     uint32
	round    uint16
	sessions map[netip.AddrPort]*session
	byID     []*session
	all      []*session // todas as sessões da execução, para o resumo
	rx       chan packet
	log      *telemetry.Writer
	sendLog  *telemetry.Writer

	snapBuf  []byte
	ents     []proto.Entity
	late     uint64
	rejects  map[string]uint64
	unknown  uint64
	rxDrop   uint64
	period   time.Duration
	lastTick uint32
	tickBase int64 // instante (ns desde t0) do tick 0
}

// New valida a configuração.
func New(cfg Config) (*Server, error) {
	if cfg.Map == nil {
		cfg.Map = &geom.Map{}
	}
	if cfg.MaxPlayers <= 0 || cfg.MaxPlayers > proto.MaxEntities+1 {
		return nil, fmt.Errorf("MaxPlayers %d fora de 1..%d", cfg.MaxPlayers, proto.MaxEntities+1)
	}
	if cfg.RoundTicks == 0 {
		return nil, errors.New("RoundTicks = 0")
	}
	if len(cfg.Spawns) == 0 {
		cfg.Spawns = ringSpawns(cfg.MaxPlayers, 5)
	}
	return &Server{
		cfg:      cfg,
		sessions: make(map[netip.AddrPort]*session),
		byID:     make([]*session, cfg.MaxPlayers),
		rx:       make(chan packet, 8192),
		rejects:  make(map[string]uint64),
		period:   time.Second / time.Duration(cfg.Params.TickHz),
	}, nil
}

// ringSpawns distribui posições num círculo de raio r, voltadas para o centro.
func ringSpawns(n int, r float64) []Spawn {
	out := make([]Spawn, n)
	for i := range out {
		a := 2 * math.Pi * float64(i) / float64(n)
		s, c := math.Sincos(a)
		yaw := sim.WrapYaw(a*180/math.Pi + 180)
		out[i] = Spawn{Pos: geom.Vec3{X: r * s, Z: r * c}, Yaw: yaw}
	}
	return out
}

// Run executa até ctx ser cancelado ou Ticks terminar.
func (s *Server) Run(ctx context.Context) (err error) {
	if err := os.MkdirAll(s.cfg.LogDir, 0o755); err != nil {
		return err
	}
	if s.log, err = telemetry.Create(filepath.Join(s.cfg.LogDir, "server.log.bin"), 4096); err != nil {
		return err
	}
	if s.sendLog, err = telemetry.Create(filepath.Join(s.cfg.LogDir, "send.log.bin"), 4096); err != nil {
		return err
	}
	laddr, err := net.ResolveUDPAddr("udp", s.cfg.Addr)
	if err != nil {
		return err
	}
	if s.conn, err = net.ListenUDP("udp", laddr); err != nil {
		return err
	}
	local := s.conn.LocalAddr().(*net.UDPAddr).AddrPort()
	if s.cfg.Ready != nil {
		s.cfg.Ready <- local
	}

	s.t0 = time.Now()
	readerDone := make(chan struct{})
	go s.reader(readerDone)

	if err = s.lobby(ctx); err == nil {
		err = s.loop(ctx)
	}

	s.conn.Close()
	<-readerDone
	for _, w := range []*telemetry.Writer{s.log, s.sendLog} {
		if cerr := w.Close(); err == nil {
			err = cerr
		}
	}
	if serr := s.writeSummary(local); err == nil {
		err = serr
	}
	return err
}

func (s *Server) now() int64 { return time.Since(s.t0).Nanoseconds() }

func (s *Server) reader(done chan<- struct{}) {
	defer close(done)
	buf := make([]byte, 2048)
	for {
		n, from, err := s.conn.ReadFromUDPAddrPort(buf)
		if err != nil {
			return
		}
		p := packet{data: append([]byte(nil), buf[:n]...), from: from, recvNs: s.now()}
		select {
		case s.rx <- p:
		default:
			s.rxDrop++ // só esta goroutine escreve; lido depois do fim
		}
	}
}

// waitUntil dorme até perto do instante e termina em espera ativa, para
// reduzir o atraso de agendamento do tick.
func (s *Server) waitUntil(ctx context.Context, ns int64) error {
	const spin = 1500 * time.Microsecond
	for {
		d := time.Duration(ns - s.now())
		if d <= 0 {
			return nil
		}
		if d > spin {
			t := time.NewTimer(d - spin)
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

// lobby atende HELLOs até WaitPlayers jogadores entrarem, antes do tick 1.
func (s *Server) lobby(ctx context.Context) error {
	periodNs := s.period.Nanoseconds()
	if s.cfg.WaitPlayers <= 0 {
		return nil
	}
	blk, sendBlk := s.log.Block(), s.sendLog.Block()
	for len(s.sessions) < s.cfg.WaitPlayers {
		select {
		case <-ctx.Done():
			s.log.Submit(blk)
			s.sendLog.Submit(sendBlk)
			return nil
		case p := <-s.rx:
			s.handle(p, blk, sendBlk)
		}
	}
	s.log.Submit(blk)
	s.sendLog.Submit(sendBlk)
	// O tick 1 começa agora.
	s.tickBase = s.now() - periodNs
	return nil
}

func (s *Server) loop(ctx context.Context) error {
	periodNs := s.period.Nanoseconds()
	if s.cfg.WaitPlayers > 0 && len(s.sessions) < s.cfg.WaitPlayers {
		return nil // cancelado no lobby
	}
	for s.tick = 1; s.cfg.Ticks == 0 || s.tick <= s.cfg.Ticks; s.tick++ {
		scheduled := s.tickBase + int64(s.tick)*periodNs
		if err := s.waitUntil(ctx, scheduled); err != nil {
			s.lastTick = s.tick - 1
			return nil
		}
		s.step(scheduled)
	}
	s.lastTick = s.cfg.Ticks
	return nil
}

func (s *Server) roundStart() bool { return (s.tick-1)%s.cfg.RoundTicks == 0 }

// step executa um tick.
func (s *Server) step(scheduled int64) {
	start := s.now()
	blk := s.log.Block()
	sendBlk := s.sendLog.Block()

	newRound := s.roundStart()
	if newRound {
		s.round = uint16((s.tick-1)/s.cfg.RoundTicks + 1)
		for _, ss := range s.byID {
			if ss != nil {
				s.respawn(ss)
			}
		}
	}

	// 1. Recepção e desserialização.
	s.drain(blk, sendBlk)
	t1 := s.now()

	// 2. Buffer de entrada e simulação.
	for _, ss := range s.byID {
		if ss != nil {
			s.simulate(ss, blk, newRound)
		}
	}
	t2 := s.now()

	// 3. Filtro de visibilidade: Fase 4.
	t3 := s.now()

	// 4. Snapshots.
	s.sendSnapshots(sendBlk)
	end := s.now()

	late := end-start > s.period.Nanoseconds() || start >= scheduled+s.period.Nanoseconds()
	if late {
		s.late++
	}
	blk.AddTickTiming(telemetry.TickTiming{
		Tick: s.tick, ScheduledNs: scheduled, StartNs: start,
		RecvNs: uint32(t1 - start), SimNs: uint32(t2 - t1), FoWNs: uint32(t3 - t2), Send: uint32(end - t3),
		Late: late,
	})
	s.log.Submit(blk)
	s.sendLog.Submit(sendBlk)
}

func (s *Server) respawn(ss *session) {
	sp := s.cfg.Spawns[int(ss.id)%len(s.cfg.Spawns)]
	if s.cfg.RoundSpawns != nil {
		round := 0
		if s.round > 0 {
			round = int(s.round) - 1
		}
		sp = s.cfg.RoundSpawns(round, int(ss.id))
	}
	ss.pl = sim.Player{Pos: sp.Pos, Yaw: sp.Yaw, Grounded: true}
	ss.buf.Reset(s.tick)
}

func (s *Server) drain(blk, sendBlk *telemetry.Block) {
	for {
		select {
		case p := <-s.rx:
			s.handle(p, blk, sendBlk)
		default:
			return
		}
	}
}

func (s *Server) reject(blk *telemetry.Block, ss *session, p packet, err error) {
	player := uint8(255)
	if ss != nil {
		player = ss.id
		ss.c.Rejects++
	}
	code := proto.CodeOf(err)
	s.rejects[code.String()]++
	var ptype uint8
	if len(p.data) >= proto.HeaderSize {
		ptype = p.data[3]
	}
	blk.AddReject(s.tick, player, uint8(code), len(p.data), ptype)
}

func (s *Server) handle(p packet, blk, sendBlk *telemetry.Block) {
	ss := s.sessions[p.from]
	t, err := proto.PeekType(p.data, proto.ClientToServer)
	if err != nil {
		s.reject(blk, ss, p, err)
		return
	}
	switch t {
	case proto.TypeHello:
		h, err := proto.DecodeHello(p.data)
		if err != nil {
			s.reject(blk, ss, p, err)
			return
		}
		s.hello(p.from, h, sendBlk)
	case proto.TypeCmd:
		var (
			c   proto.Cmd
			ext cmdExt
			vok bool
		)
		if vuln.Enabled {
			c, ext, vok, err = decodeCmdVuln(p.data)
		}
		if !vok {
			c, err = proto.DecodeCmd(p.data)
		}
		if err != nil {
			s.reject(blk, ss, p, err)
			return
		}
		if ss == nil {
			s.unknown++
			return
		}
		r := ss.buf.Push(c)
		if vuln.Enabled && vok && r == input.Accepted {
			if ss.ext == nil {
				ss.ext = make(map[uint32]cmdExt)
			}
			ss.ext[c.Seq] = ext
		}
		blk.AddPush(s.tick, ss.id, uint8(r), c.Seq, c.Tick, p.recvNs)
	case proto.TypeBye:
		if _, err := proto.DecodeBye(p.data, proto.ClientToServer); err != nil {
			s.reject(blk, ss, p, err)
			return
		}
		if ss != nil {
			s.byID[ss.id] = nil
			delete(s.sessions, p.from)
		}
	}
}

func (s *Server) hello(from netip.AddrPort, h proto.Hello, sendBlk *telemetry.Block) {
	ss := s.sessions[from]
	if ss == nil {
		id := -1
		for i, x := range s.byID {
			if x == nil {
				id = i
				break
			}
		}
		if id < 0 {
			s.unknown++
			return
		}
		ss = &session{id: uint8(id), addr: from, nonce: h.ClientNonce, buf: input.New(), joinTick: s.tick}
		s.sessions[from] = ss
		s.byID[id] = ss
		s.all = append(s.all, ss)
		s.respawn(ss)
	}
	w := proto.AppendWelcome(nil, proto.Welcome{
		ClientNonce: h.ClientNonce, PlayerID: ss.id, TickHz: uint8(s.cfg.Params.TickHz),
		MapHash: s.cfg.MapHash, ServerTick: s.tick,
	})
	sendBlk.AddSend(s.tick, ss.id, s.now(), w)
	s.conn.WriteToUDPAddrPort(w, from)
}

func (s *Server) simulate(ss *session, blk *telemetry.Block, newRound bool) {
	pop := ss.buf.Pop()
	s.apply(ss, blk, newRound, pop)
	// Command banking (A3): todos os comandos do buffer no mesmo tick, só no
	// binário de controle com o limite de comandos desativado.
	if vuln.Enabled && vuln.Off(vuln.CmdLimit) && !pop.Null {
		for {
			extra, ok := ss.buf.PopExtra()
			if !ok {
				break
			}
			s.apply(ss, blk, false, extra)
		}
	}
}

// apply executa um passo da simulação com o comando e grava o PlayerTick.
func (s *Server) apply(ss *session, blk *telemetry.Block, newRound bool, pop input.Popped) {
	in := sim.Input{Null: pop.Null}
	if !pop.Null {
		c := pop.Cmd
		in = sim.Input{
			MX: float64(c.MX), MZ: float64(c.MZ),
			Yaw: float64(c.Yaw), Pitch: float64(c.Pitch),
			Jump: c.Buttons&proto.ButtonJump != 0,
		}
		if vuln.Enabled {
			if e, ok := ss.ext[c.Seq]; ok {
				delete(ss.ext, c.Seq)
				in.DT = e.dt
				if e.hasPos {
					ss.pl.Pos = e.pos // A4: posição do cliente aceita
				}
			}
		}
	}
	r := sim.Step(s.cfg.Params, s.cfg.Map, &ss.pl, in)

	var f uint16
	set := func(cond bool, bit uint16) {
		if cond {
			f |= bit
		}
	}
	set(pop.Null, telemetry.FNull)
	set(pop.Gap, telemetry.FGap)
	set(pop.AfterNull, telemetry.FAfterNull)
	set(r.Normalized, telemetry.FNormalized)
	set(r.YawLimited, telemetry.FYawLimited)
	set(r.PitchLimited, telemetry.FPitchLimited)
	set(r.PitchClamped, telemetry.FPitchClamped)
	set(r.Jumped, telemetry.FJumped)
	set(r.JumpIgnored, telemetry.FJumpIgnored)
	set(r.BlockedX, telemetry.FBlockedX)
	set(r.BlockedZ, telemetry.FBlockedZ)
	set(r.Landed, telemetry.FLanded)
	set(r.HitCeiling, telemetry.FHitCeiling)
	set(ss.pl.Grounded, telemetry.FGrounded)
	set(newRound, telemetry.FRoundStart)

	if r.YawLimited || r.PitchLimited {
		if pop.Gap || pop.AfterNull {
			f |= telemetry.FTruncNet
			ss.c.TruncNet++
		} else {
			ss.c.TruncAnomaly++
		}
	}
	if r.Normalized {
		ss.c.Normalized++
	}
	if r.JumpIgnored {
		ss.c.JumpIgnored++
	}
	if r.PitchClamped {
		ss.c.PitchClamped++
	}

	blk.AddPlayerTick(telemetry.PlayerTick{
		Tick: s.tick, Player: ss.id, Flags: f, Seq: pop.Cmd.Seq,
		MX: pop.Cmd.MX, MZ: pop.Cmd.MZ, CYaw: pop.Cmd.Yaw, CPitch: pop.Cmd.Pitch, Buttons: pop.Cmd.Buttons,
		X: ss.pl.Pos.X, Y: ss.pl.Pos.Y, Z: ss.pl.Pos.Z, VY: ss.pl.VY,
		Yaw: ss.pl.Yaw, Pitch: ss.pl.Pitch, Round: s.round,
	})
}

func selfState(pl *sim.Player) proto.SelfState {
	st := proto.SelfState{
		X: proto.QuantPos(pl.Pos.X), Y: proto.QuantPos(pl.Pos.Y), Z: proto.QuantPos(pl.Pos.Z),
		VY: proto.QuantVel(pl.VY), Yaw: proto.QuantYaw(pl.Yaw), Pitch: proto.QuantPitch(pl.Pitch),
	}
	if pl.Grounded {
		st.Flags = proto.FlagGrounded
	}
	return st
}

// sendSnapshots envia um snapshot completo a cada cliente (modo global).
func (s *Server) sendSnapshots(blk *telemetry.Block) {
	for _, dst := range s.byID {
		if dst == nil {
			continue
		}
		s.ents = s.ents[:0]
		for _, o := range s.byID {
			if o == nil || o == dst {
				continue
			}
			s.ents = append(s.ents, proto.Entity{
				ID: o.id, Mask: proto.MaskPos | proto.MaskRot | proto.MaskMeta,
				X: proto.QuantPos(o.pl.Pos.X), Y: proto.QuantPos(o.pl.Pos.Y), Z: proto.QuantPos(o.pl.Pos.Z),
				Yaw: proto.QuantYaw(o.pl.Yaw), Pitch: proto.QuantPitch(o.pl.Pitch),
				Team: o.id % 2, State: 1,
			})
		}
		snap := proto.Snapshot{
			Tick: s.tick, LastSeq: dst.buf.LastApplied(), Self: selfState(&dst.pl), Entities: s.ents,
		}
		s.snapBuf = proto.AppendSnapshot(s.snapBuf[:0], &snap)
		blk.AddSend(s.tick, dst.id, s.now(), s.snapBuf)
		s.conn.WriteToUDPAddrPort(s.snapBuf, dst.addr)
	}
}

type playerSummary struct {
	ID       uint8  `json:"id"`
	Addr     string `json:"addr"`
	JoinTick uint32 `json:"join_tick"`
	Counters
}

type summary struct {
	Version      int               `json:"log_version"`
	Mode         string            `json:"mode"`
	TickHz       int               `json:"tick_hz"`
	RoundTicks   uint32            `json:"round_ticks"`
	Ticks        uint32            `json:"ticks"`
	LateTicks    uint64            `json:"late_ticks"`
	Rejects      map[string]uint64 `json:"rejects"`
	Unknown      uint64            `json:"unknown_sender"`
	RxDropped    uint64            `json:"rx_dropped"`
	LogDropped   uint64            `json:"log_blocks_dropped"`
	SendLogDrop  uint64            `json:"send_log_blocks_dropped"`
	GOMAXPROCS   int               `json:"gomaxprocs"`
	Addr         string            `json:"addr"`
	MapHash      uint32            `json:"map_hash"`
	Players      []playerSummary   `json:"players"`
	Params       sim.Params        `json:"params"`
	ProtocolVer  int               `json:"protocol_version"`
	InputSlots   int               `json:"input_slots"`
	InputPrefill int               `json:"input_prefill"`
	// Defesas desativadas: só no binário de controle (internal/vuln).
	Disabled []string `json:"disabled_defenses,omitempty"`
}

func (s *Server) writeSummary(local netip.AddrPort) error {
	mode := "global"
	if s.cfg.FoW {
		mode = "fow"
	}
	sum := summary{
		Version: 1, Mode: mode, TickHz: s.cfg.Params.TickHz, RoundTicks: s.cfg.RoundTicks,
		Ticks: s.lastTick, LateTicks: s.late, Rejects: s.rejects, Unknown: s.unknown,
		RxDropped: s.rxDrop, LogDropped: s.log.Dropped.Load(), SendLogDrop: s.sendLog.Dropped.Load(),
		GOMAXPROCS: runtime.GOMAXPROCS(0), Addr: local.String(), MapHash: s.cfg.MapHash,
		Params: s.cfg.Params, ProtocolVer: int(proto.Version),
		InputSlots: input.Slots, InputPrefill: input.Prefill,
		Disabled: vuln.Disabled(),
	}
	for _, ss := range s.all {
		ss.c.Counters = ss.buf.C
		sum.Players = append(sum.Players, playerSummary{ID: ss.id, Addr: ss.addr.String(), JoinTick: ss.joinTick, Counters: ss.c})
	}
	b, err := json.MarshalIndent(sum, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(s.cfg.LogDir, "summary.json"), append(b, '\n'), 0o644)
}
