package main

import (
	"encoding/binary"
	"fmt"
	"math"
	"strconv"
	"sync"

	"fpsac/internal/proto"
	"fpsac/internal/sim"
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
	authPos [3]float64 // última posição autoritativa recebida (A4)
}

var defaultMag = map[string]float64{
	"A1": 2, "A8": 0, "A2": 1.5, "A3": 5, "A4": 2, "A5": 0, "A6": 4, "A7": 0, "A9": 1440, "A10": 0,
}

func newAttack(id, mag string, player int, tr *trace.Trace, hz int) (*attack, error) {
	def, ok := defaultMag[id]
	if !ok {
		return nil, fmt.Errorf("ataque %q desconhecido (A1–A10)", id)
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
	}
	return pkts, seqs
}
