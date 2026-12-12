// Package game é o servidor autoritativo: sessões UDP, laço de 64 Hz com
// medição por etapa, buffer de entrada, simulação, rodadas, snapshots e logs.
//
// Snapshots com delta contra a última visão confirmada (internal/snapview);
// no modo FoW, os atributos espaciais de cada oponente só vão quando o filtro
// (server/internal/fow) não o classifica como ocluso ou fora do campo.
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
	"slices"
	"time"

	"fpsac/internal/geom"
	"fpsac/internal/proto"
	"fpsac/internal/sim"
	"fpsac/internal/snapview"
	"fpsac/internal/vuln"
	"fpsac/server/internal/combat"
	"fpsac/server/internal/fow"
	"fpsac/server/internal/input"
	"fpsac/server/internal/telemetry"
)

// Config é a configuração de uma execução.
type Config struct {
	Addr       string
	FoW        bool
	FoWParams  fow.Params
	MaxPlayers int
	RoundTicks uint32 // 1920 = 30 s
	Ticks      uint32 // duração da execução em ticks; 0 = até cancelar
	Map        *geom.Map
	MapHash    uint32
	Spawns     []Spawn
	Params     sim.Params
	LogDir     string
	// MinimalTelemetry grava só o tempo de cada tick (log tipo 2): mede a
	// perturbação da instrumentação. Não serve para a coleta (sem oráculos).
	MinimalTelemetry bool
	// WaitPlayers > 0: o tick 1 só começa quando esse número de jogadores
	// tiver entrado (o tick do traço é o tick do servidor).
	WaitPlayers int
	// RoundSpawns, se não for nil, dá a posição de início do jogador id na
	// rodada (0-based); senão usa Spawns[id].
	RoundSpawns func(round, id int) Spawn
	// Sentinels marca ids cujos atributos espaciais, quando enviados, são
	// trocados por um padrão de 64 bits (SentinelPattern), para a varredura
	// de memória do cliente (METODOLOGIA.md, 3.4.3 d). Só para esse ensaio.
	Sentinels map[uint8]bool
	// Ready, se não for nil, recebe o endereço local depois do bind.
	Ready chan<- netip.AddrPort
	// Combat liga o registro de disparos (D31): line trace e cadência, sem
	// dano nem compensação de latência. Desligado, o botão de disparo não tem
	// efeito, como nas campanhas D e S.
	Combat       bool
	CombatParams combat.Params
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
		FoWParams:  fow.Default(),
		LogDir:     ".",

		CombatParams: combat.Default(),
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
	// Combate (-combat): disparos registrados, acertos em oponentes e ticks
	// com o botão pressionado dentro do intervalo da cadência.
	Shots    uint64 `json:"shots,omitempty"`
	Hits     uint64 `json:"hits,omitempty"`
	FireHeld uint64 `json:"fire_held,omitempty"`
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

	ack      uint32 // último snapshot confirmado (ack_snapshot)
	truncNet bool   // o tick anterior foi truncamento por rede (cascata)
	views    snapview.Ring
	prevPos  geom.Vec3
	vel      geom.Vec3 // m/s, do último passo (envelope do FoW)
	snaps    [2]uint64 // snapshots completos e delta
	bytes    uint64    // bytes de carga enviados em snapshots

	// Combate: tick do último disparo registrado (0 = nenhum), botão de
	// disparo num comando aplicado neste tick e alvo enviado no u_k^vuln (A12).
	lastShot uint32
	fire     bool
	claim    uint8
	hasClaim bool
}

// cmdExt são os campos que o u_k^vuln acrescenta ao CMD (protocol/SPEC.md,
// seção 6): dt (A1, 37 B), posição (A4, 45 B) ou alvo do disparo (A12, 34 B).
type cmdExt struct {
	dt       float64
	pos      geom.Vec3
	hasPos   bool
	claim    uint8
	hasClaim bool
}

// Tamanhos do u_k^vuln.
const (
	cmdVulnDT  = proto.CmdSize + 4
	cmdVulnPos = proto.CmdSize + 12
	cmdVulnHit = proto.CmdSize + 1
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
	case len(b) == cmdVulnHit && vuln.Off(vuln.HitCheck):
		e.claim, e.hasClaim = b[proto.CmdSize], true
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
	filter   *fow.Filter
	vis      [snapview.MaxIDs][snapview.MaxIDs]fow.State
	visCount [6]uint64
	cur      snapview.View
	late     uint64
	rejects  map[string]uint64
	unknown  uint64
	rxDrop   uint64
	period   time.Duration
	lastTick uint32
	tickBase int64 // instante (ns desde t0) do tick 0

	// Combate (-combat): índice das caixas para o line trace e os corpos do tick.
	cix    *geom.Index
	csc    *geom.Scratch
	bodies []combat.Body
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
	var filter *fow.Filter
	if cfg.FoW {
		if p := cfg.FoWParams; p.FOV <= 0 || p.FOV >= 360 || p.Margin < 0 || p.Tau < 0 || (p.Points != 10 && p.Points != 3) {
			return nil, fmt.Errorf("parâmetros do FoW inválidos: %+v", p)
		}
		filter = fow.New(cfg.FoWParams, cfg.Params, cfg.Map)
	}
	var cix *geom.Index
	if cfg.Combat {
		if cfg.CombatParams.IntervalTicks == 0 {
			return nil, errors.New("combate: intervalo de 0 ticks entre disparos")
		}
		cix = geom.NewIndex(cfg.Map, 2)
	}
	return &Server{
		cix:      cix,
		filter:   filter,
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
	s.log.Minimal = s.cfg.MinimalTelemetry
	// Falha antes do laço: fecha os logs já abertos (e suas goroutines).
	abort := func(e error) error {
		for _, w := range []*telemetry.Writer{s.log, s.sendLog} {
			if w != nil {
				_ = w.Close() // o erro que importa é e
			}
		}
		return e
	}
	if s.sendLog, err = telemetry.Create(filepath.Join(s.cfg.LogDir, "send.log.bin"), 4096); err != nil {
		return abort(err)
	}
	s.sendLog.Minimal = s.cfg.MinimalTelemetry
	laddr, err := net.ResolveUDPAddr("udp", s.cfg.Addr)
	if err != nil {
		return abort(err)
	}
	if s.conn, err = net.ListenUDP("udp", laddr); err != nil {
		return abort(err)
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

	// 2. Buffer de entrada e simulação; com -combat, os disparos do tick no
	// estado já simulado (o tempo entra em sim_ns, logo no C1).
	for _, ss := range s.byID {
		if ss != nil {
			s.simulate(ss, blk, newRound)
		}
	}
	if s.cfg.Combat {
		s.combat(blk)
	}
	t2 := s.now()

	// 3. Filtro de visibilidade.
	for _, ss := range s.byID {
		if ss != nil {
			if newRound {
				ss.vel = geom.Vec3{}
			} else {
				ss.vel = geom.Vec3{X: (ss.pl.Pos.X - ss.prevPos.X) * float64(s.cfg.Params.TickHz),
					Y: (ss.pl.Pos.Y - ss.prevPos.Y) * float64(s.cfg.Params.TickHz),
					Z: (ss.pl.Pos.Z - ss.prevPos.Z) * float64(s.cfg.Params.TickHz)}
			}
			ss.prevPos = ss.pl.Pos
		}
	}
	if s.filter != nil {
		s.visibility(blk)
	}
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
	ss.prevPos, ss.vel = sp.Pos, geom.Vec3{}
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
		if c.AckSnapshot > ss.ack && c.AckSnapshot < s.tick {
			ss.ack = c.AckSnapshot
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
		if s.cfg.Combat && c.Buttons&proto.ButtonFire != 0 {
			ss.fire = true
		}
		if vuln.Enabled {
			if e, ok := ss.ext[c.Seq]; ok {
				delete(ss.ext, c.Seq)
				in.DT = e.dt
				if e.hasPos {
					ss.pl.Pos = e.pos // A4: posição do cliente aceita
				}
				if e.hasClaim {
					ss.claim, ss.hasClaim = e.claim, true // A12: alvo do cliente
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

	// Truncamento por rede: no tick com lacuna ou depois de um Comando Nulo e,
	// em cascata, nos ticks seguintes em que o ângulo ainda está alcançando o
	// pedido (o servidor ficou para trás pela própria truncagem anterior).
	if r.YawLimited || r.PitchLimited {
		if pop.Gap || pop.AfterNull || ss.truncNet {
			f |= telemetry.FTruncNet
			ss.c.TruncNet++
			ss.truncNet = true
		} else {
			ss.c.TruncAnomaly++
		}
	} else {
		ss.truncNet = false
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

// combat registra os disparos do tick (D31), depois da simulação de todos os
// jogadores: cada um que pediu disparo num comando aplicado, fora do
// intervalo da cadência, atira do olho na direção do yaw e do pitch
// aplicados, contra o estado do próprio tick (sem retrocesso).
func (s *Server) combat(blk *telemetry.Block) {
	start := s.now()
	s.bodies = s.bodies[:0]
	for _, ss := range s.byID {
		if ss != nil {
			s.bodies = append(s.bodies, combat.Body{ID: ss.id, Pos: ss.pl.Pos})
		}
	}
	if s.csc == nil {
		s.csc = s.cix.NewScratch()
	}
	pp := s.cfg.Params
	cadence := !(vuln.Enabled && vuln.Off(vuln.Cadence))
	var shots uint16
	for _, ss := range s.byID {
		if ss == nil {
			continue
		}
		fire, claim, hasClaim := ss.fire, ss.claim, ss.hasClaim
		ss.fire, ss.hasClaim = false, false
		if !fire {
			continue
		}
		if cadence && ss.lastShot != 0 && s.tick-ss.lastShot < s.cfg.CombatParams.IntervalTicks {
			ss.c.FireHeld++
			continue
		}
		ss.lastShot = s.tick
		eye := geom.Vec3{X: ss.pl.Pos.X, Y: ss.pl.Pos.Y + pp.EyeH, Z: ss.pl.Pos.Z}
		tgt, dist := combat.Trace(s.cix, s.csc, eye, combat.Dir(ss.pl.Yaw, ss.pl.Pitch), s.bodies, ss.id, pp.Avatar)
		var flags uint8
		if vuln.Enabled && hasClaim && vuln.Off(vuln.HitCheck) {
			tgt, dist, flags = int(claim), math.NaN(), telemetry.ShotClaimed
			if claim == 255 {
				tgt = -1
			}
		}
		target := uint8(255)
		if tgt >= 0 {
			target = uint8(tgt)
			if target%2 == ss.id%2 {
				flags |= telemetry.ShotAlly
			} else {
				ss.c.Hits++
			}
		}
		ss.c.Shots++
		shots++
		blk.AddShot(s.tick, ss.id, target, flags, dist)
	}
	blk.AddCombat(s.tick, uint32(s.now()-start), shots)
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

// SentinelPattern devolve os campos x, y, z e yaw que formam a sentinela do
// id: em little-endian, os 8 bytes 57 7E 2B 1A 4D 3C <id> 5E.
func SentinelPattern(id uint8) (x, y, z int16, yaw uint16) {
	return 0x7E57, 0x1A2B, 0x3C4D, 0x5E00 | uint16(id)
}

// visibility classifica cada par observador–alvo e grava o log tipo 6.
func (s *Server) visibility(blk *telemetry.Block) {
	var states [snapview.MaxIDs]uint8
	n := len(s.byID)
	for _, a := range s.byID {
		if a == nil {
			continue
		}
		obs := fow.Actor{Pos: a.pl.Pos, Vel: a.vel, Yaw: a.pl.Yaw}
		for id, b := range s.byID {
			st := fow.None
			switch {
			case b == nil || b == a:
			case b.id%2 == a.id%2:
				st = fow.Ally
			default:
				tgt := fow.Actor{Pos: b.pl.Pos, Vel: b.vel, Yaw: b.pl.Yaw}
				st = s.filter.Classify(&obs, &tgt)
			}
			s.vis[a.id][id] = st
			states[id] = uint8(st)
			if st != fow.None {
				s.visCount[st]++
			}
		}
		blk.AddVisibility(s.tick, a.id, states[:n])
	}
}

// sendSnapshots envia a cada cliente o delta contra a última visão que ele
// confirmou (completo sem base válida ou com base de mais de 16 ticks).
func (s *Server) sendSnapshots(blk *telemetry.Block) {
	for _, dst := range s.byID {
		if dst == nil {
			continue
		}
		cur := &s.cur
		*cur = snapview.View{Tick: s.tick}
		for _, o := range s.byID {
			if o == nil || o == dst {
				continue
			}
			e := &cur.Ents[o.id]
			e.Known, e.Team, e.State = true, o.id%2, 1
			if s.filter == nil || s.vis[dst.id][o.id].Send() {
				e.Spatial = true
				e.X, e.Y, e.Z = proto.QuantPos(o.pl.Pos.X), proto.QuantPos(o.pl.Pos.Y), proto.QuantPos(o.pl.Pos.Z)
				e.Yaw, e.Pitch = proto.QuantYaw(o.pl.Yaw), proto.QuantPitch(o.pl.Pitch)
				if s.cfg.Sentinels[o.id] {
					e.X, e.Y, e.Z, e.Yaw = SentinelPattern(o.id)
				}
			}
		}
		var base *snapview.View
		if dst.ack != 0 && s.tick-dst.ack <= snapview.MaxBaseAge {
			base = dst.views.Get(dst.ack)
		}
		snap := proto.Snapshot{Tick: s.tick, LastSeq: dst.buf.LastApplied(), Self: selfState(&dst.pl)}
		if base != nil {
			snap.BaseTick = base.Tick
			dst.snaps[1]++
		} else {
			dst.snaps[0]++
		}
		s.ents = snapview.Delta(s.ents[:0], base, cur)
		snap.Entities = s.ents
		dst.views.Put(cur)
		s.snapBuf = proto.AppendSnapshot(s.snapBuf[:0], &snap)
		dst.bytes += uint64(len(s.snapBuf))
		blk.AddSend(s.tick, dst.id, s.now(), s.snapBuf)
		s.conn.WriteToUDPAddrPort(s.snapBuf, dst.addr)
	}
}

type playerSummary struct {
	ID         uint8  `json:"id"`
	Addr       string `json:"addr"`
	JoinTick   uint32 `json:"join_tick"`
	SnapsFull  uint64 `json:"snapshots_full"`
	SnapsDelta uint64 `json:"snapshots_delta"`
	SnapBytes  uint64 `json:"snapshot_payload_bytes"`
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
	Telemetry    string            `json:"telemetry"`
	// CPU, heap e GC do processo (Tabela 3.10, descritivas), lidos depois do último tick.
	Runtime runtimeStats `json:"runtime"`
	// Defesas desativadas: só no binário de controle (internal/vuln).
	Disabled []string `json:"disabled_defenses,omitempty"`
	// Ids com sentinela (ensaio de varredura de memória).
	Sentinels []uint8 `json:"sentinel_ids,omitempty"`
	// Modo FoW: parâmetros, raios lançados e contagem de pares por estado.
	FoW *fowSummary `json:"fow,omitempty"`
	// Combate (-combat, D31): intervalo da cadência e totais.
	Combat *combatSummary `json:"combat,omitempty"`
}

type combatSummary struct {
	IntervalTicks uint32 `json:"interval_ticks"`
	Shots         uint64 `json:"shots"`
	Hits          uint64 `json:"hits"`
	FireHeld      uint64 `json:"fire_held"`
}

type fowSummary struct {
	FOV    float64 `json:"fov_deg"`
	Margin float64 `json:"margin_deg"`
	Tau    float64 `json:"tau_s"`
	Points int     `json:"points"`
	// Envelope: envelope temporal e olho projetado ligados (D35).
	Envelope bool              `json:"envelope"`
	Rays     uint64            `json:"rays"`
	States   map[string]uint64 `json:"pair_ticks_by_state"`
}

func (s *Server) writeSummary(local netip.AddrPort) error {
	mode := "global"
	if s.cfg.FoW {
		mode = "fow"
	}
	sum := summary{
		Runtime: readRuntimeStats(),
		Version: 1, Mode: mode, TickHz: s.cfg.Params.TickHz, RoundTicks: s.cfg.RoundTicks,
		Ticks: s.lastTick, LateTicks: s.late, Rejects: s.rejects, Unknown: s.unknown,
		RxDropped: s.rxDrop, LogDropped: s.log.Dropped.Load(), SendLogDrop: s.sendLog.Dropped.Load(),
		GOMAXPROCS: runtime.GOMAXPROCS(0), Addr: local.String(), MapHash: s.cfg.MapHash,
		Params: s.cfg.Params, ProtocolVer: int(proto.Version),
		InputSlots: input.Slots, InputPrefill: input.Prefill, Telemetry: map[bool]string{false: "full", true: "minimal"}[s.cfg.MinimalTelemetry],
		Disabled: vuln.Disabled(),
	}
	for id := range s.cfg.Sentinels {
		sum.Sentinels = append(sum.Sentinels, id)
	}
	slices.Sort(sum.Sentinels)
	if s.filter != nil {
		p := s.filter.P
		sum.FoW = &fowSummary{FOV: p.FOV, Margin: p.Margin, Tau: p.Tau, Points: p.Points, Envelope: p.EnvelopeOn(), Rays: s.filter.Rays, States: map[string]uint64{}}
		for st, n := range s.visCount {
			sum.FoW.States[fow.State(st).String()] = n
		}
	}
	if s.cfg.Combat {
		sum.Combat = &combatSummary{IntervalTicks: s.cfg.CombatParams.IntervalTicks}
		for _, ss := range s.all {
			sum.Combat.Shots += ss.c.Shots
			sum.Combat.Hits += ss.c.Hits
			sum.Combat.FireHeld += ss.c.FireHeld
		}
	}
	for _, ss := range s.all {
		ss.c.Counters = ss.buf.C
		sum.Players = append(sum.Players, playerSummary{ID: ss.id, Addr: ss.addr.String(), JoinTick: ss.joinTick,
			SnapsFull: ss.snaps[0], SnapsDelta: ss.snaps[1], SnapBytes: ss.bytes, Counters: ss.c})
	}
	b, err := json.MarshalIndent(sum, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(s.cfg.LogDir, "summary.json"), append(b, '\n'), 0o644)
}
