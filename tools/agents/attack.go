package main

import (
	"encoding/binary"
	"fmt"
	"math"
	"strconv"
	"sync"

	"fpsac/internal/proto"
	"fpsac/internal/sim"
	"fpsac/internal/snapview"
	"fpsac/internal/trace"
)

// Ataques da Tabela 3.1 (METODOLOGIA.md, 3.2.4) injetados num único agente
// (o atacante). Os demais agentes seguem o traço sem mudança, e o atacante
// também parte do comando do traço em cada tick.
//
// Magnitudes padrão (decisões de projeto D10 e D14):
//
//	A1  fator do dt enviado (×Δt): 1,05; 1,5; 2; 10
//	A2  ‖m‖ enviado: 1,05; 1,5; 2; 10
//	A3  comandos por tick: 2, 5, 10
//	A4  salto de posição (m) a cada 32 ticks: 2
//	A5  anda reto na direção inicial da rodada (sem parâmetro)
//	A6  a cada 4 ticks, reenvia antes do comando atual o de 4 ticks atrás
//	    (mesmo seq: replay fora de ordem); na taxa de 1,25 pacote por tick
//	    o replay ainda cabe no buffer de 3 slots
//	A7  valor inválido a cada 8 ticks, em ciclo: NaN, +∞, −∞, fora do domínio
//	A9  varredura de yaw (°/s): 1440 = 2·ω_max
//	A8  ESP por tráfego: lê dos snapshots as posições dos oponentes (passivo)
//	A10 salto pedido em todo tick (salto aéreo)
//	A11 disparo a cada Mag ticks (cadência; D31): 6, 3, 1 = 1,07×, 2,1× e
//	    6,4× os 600 disparos/min (intervalo de 7 ticks no servidor)
//	A12 acerto declarado pelo cliente (u_k^vuln de 34 B, D31): dispara só
//	    quando declara um alvo. Mag 1 = um oponente que o último snapshot não
//	    trouxe (filtrado, oculto); Mag 2 = o oponente recebido mais afastado
//	    da mira (silent aim: o oráculo acusa quando a mira não o atinge). Sem
//	    candidato no tick, vai o comando de 33 B sem o botão de disparo.
type attack struct {
	ID       string
	Mag      float64
	Player   int
	tr       *trace.Trace
	hz       int
	seq      uint32
	history  [8][]byte // pacotes enviados nos últimos 8 ticks (A6)
	sweepYaw float64

	mu      sync.Mutex
	authPos [3]float64 // última posição autoritativa recebida (A4, A12)
	// A12: oponentes com posição no último snapshot reconstruído.
	known  [proto.MaxEntities + 1]bool
	enePos [proto.MaxEntities + 1][2]float64 // x, z
}

var defaultMag = map[string]float64{
	"A1": 2, "A8": 0, "A2": 1.5, "A3": 5, "A4": 2, "A5": 0, "A6": 4, "A7": 0, "A9": 1440, "A10": 0,
	"A11": 1, "A12": 1,
}

func newAttack(id, mag string, player int, tr *trace.Trace, hz int) (*attack, error) {
	def, ok := defaultMag[id]
	if !ok {
		return nil, fmt.Errorf("ataque %q desconhecido (A1–A12)", id)
	}
	a := &attack{ID: id, Mag: def, Player: player, tr: tr, hz: hz}
	if mag != "" {
		v, err := strconv.ParseFloat(mag, 64)
		if err != nil {
			return nil, fmt.Errorf("magnitude %q: %w", mag, err)
		}
		a.Mag = v
	}
	if id == "A3" && (a.Mag < 1 || a.Mag != math.Trunc(a.Mag)) {
		return nil, fmt.Errorf("A3: magnitude é um número inteiro de comandos por tick")
	}
	if id == "A11" && (a.Mag < 1 || a.Mag != math.Trunc(a.Mag)) {
		return nil, fmt.Errorf("A11: magnitude é o intervalo entre disparos, em ticks inteiros")
	}
	if id == "A12" && a.Mag != 1 && a.Mag != 2 {
		return nil, fmt.Errorf("A12: magnitude 1 (alvo não recebido) ou 2 (alvo fora da mira)")
	}
	if player < 0 || player >= tr.Agents {
		return nil, fmt.Errorf("atacante %d fora de 0..%d", player, tr.Agents-1)
	}
	return a, nil
}

// maxSeq é o maior seq que o atacante pode usar.
func (a *attack) maxSeq() int {
	if a.ID == "A3" {
		return a.tr.Ticks * int(a.Mag)
	}
	return a.tr.Ticks
}

func (a *attack) setAuth(x, y, z float64) {
	a.mu.Lock()
	a.authPos = [3]float64{x, y, z}
	a.mu.Unlock()
}

// setView guarda, do snapshot reconstruído do atacante, os oponentes com
// posição (A12).
func (a *attack) setView(v *snapview.View) {
	a.mu.Lock()
	for id := range v.Ents {
		e := &v.Ents[id]
		a.known[id] = e.Spatial && id%2 != a.Player%2
		if a.known[id] {
			a.enePos[id] = [2]float64{proto.DequantPos(e.X), proto.DequantPos(e.Z)}
		}
	}
	a.mu.Unlock()
}

// claim escolhe o oponente declarado no A12, ou false se não há candidato.
func (a *attack) claim(yaw float64) (uint8, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	best, bestOff := -1, 0.0
	for id := 0; id < a.tr.Agents; id++ {
		if id%2 == a.Player%2 {
			continue
		}
		switch a.Mag {
		case 1:
			if !a.known[id] {
				return uint8(id), true
			}
		case 2:
			if !a.known[id] {
				continue
			}
			dx, dz := a.enePos[id][0]-a.authPos[0], a.enePos[id][1]-a.authPos[2]
			bearing := math.Atan2(dx, dz) * 180 / math.Pi
			if off := math.Abs(sim.AngleDelta(yaw, sim.WrapYaw(bearing))); best < 0 || off > bestOff {
				best, bestOff = id, off
			}
		}
	}
	return uint8(best), best >= 0
}

func appendF32(b []byte, v float64) []byte {
	return binary.LittleEndian.AppendUint32(b, math.Float32bits(float32(v)))
}

// packets devolve os datagramas do atacante no tick, a partir do comando do
// traço; seqs devolve o seq de cada um (0 = reenvio, sem novo seq).
func (a *attack) packets(tick int, c trace.Cmd) (pkts [][]byte, seqs []uint32) {
	next := func() uint32 { a.seq++; return a.seq }
	cmd := proto.Cmd{Tick: uint32(tick), MX: c.MX, MZ: c.MZ, Yaw: c.Yaw, Pitch: c.Pitch, Buttons: c.Buttons}
	one := func(cmd proto.Cmd, extra func([]byte) []byte) {
		cmd.Seq = next()
		b := proto.AppendCmd(nil, cmd)
		if extra != nil {
			b = extra(b)
		}
		pkts, seqs = append(pkts, b), append(seqs, cmd.Seq)
	}
	switch a.ID {
	case "A1": // u_k^vuln com dt = fator·Δt (37 B)
		one(cmd, func(b []byte) []byte { return appendF32(b, a.Mag/float64(a.hz)) })
	case "A2":
		if n := math.Hypot(float64(cmd.MX), float64(cmd.MZ)); n > 0 {
			k := a.Mag / n
			cmd.MX, cmd.MZ = float32(float64(cmd.MX)*k), float32(float64(cmd.MZ)*k)
		}
		one(cmd, nil)
	case "A3":
		for i := 0; i < int(a.Mag); i++ {
			one(cmd, nil)
		}
	case "A4": // u_k^vuln com posição (45 B) a cada 32 ticks
		if tick%32 == 0 {
			a.mu.Lock()
			p := a.authPos
			a.mu.Unlock()
			one(cmd, func(b []byte) []byte {
				return appendF32(appendF32(appendF32(b, p[0]+a.Mag), p[1]), p[2])
			})
		} else {
			one(cmd, nil)
		}
	case "A5": // m para a frente, yaw fixo no da posição de início
		sp := a.tr.Spawn(a.tr.RoundOf(tick), a.Player)
		cmd.MX, cmd.MZ, cmd.Yaw, cmd.Pitch, cmd.Buttons = 0, 1, float32(sp.Yaw), 0, 0
		one(cmd, nil)
	case "A6": // a cada 4 ticks, reenvia antes do atual o pacote de Mag ticks atrás
		back := int(a.Mag)
		if old := a.history[(tick-back+len(a.history))%len(a.history)]; tick%4 == 0 && tick > back && old != nil {
			pkts, seqs = append(pkts, old), append(seqs, 0)
		}
		one(cmd, nil)
		a.history[tick%len(a.history)] = pkts[len(pkts)-1]
	case "A7":
		if tick%8 == 0 {
			switch (tick / 8) % 5 {
			case 0:
				cmd.MX = float32(math.NaN())
			case 1:
				cmd.Yaw = float32(math.Inf(1))
			case 2:
				cmd.Pitch = float32(math.Inf(-1))
			case 3:
				cmd.MZ = 1e6
			case 4:
				cmd.Yaw = 1e5
			}
		}
		one(cmd, nil)
	case "A9":
		a.sweepYaw = sim.WrapYaw(a.sweepYaw + a.Mag/float64(a.hz))
		cmd.Yaw = float32(a.sweepYaw)
		one(cmd, nil)
	case "A8": // ESP por tráfego: passivo; conta os oponentes com posição recebida
		one(cmd, nil)
	case "A10":
		cmd.Buttons |= proto.ButtonJump
		one(cmd, nil)
	case "A11": // disparo a cada Mag ticks, e só neles
		cmd.Buttons &^= proto.ButtonFire
		if tick%int(a.Mag) == 0 {
			cmd.Buttons |= proto.ButtonFire
		}
		one(cmd, nil)
	case "A12": // disparo só com o alvo declarado (34 B)
		if id, ok := a.claim(float64(cmd.Yaw)); ok {
			cmd.Buttons |= proto.ButtonFire
			one(cmd, func(b []byte) []byte { return append(b, id) })
		} else {
			cmd.Buttons &^= proto.ButtonFire
			one(cmd, nil)
		}
	}
	return pkts, seqs
}
