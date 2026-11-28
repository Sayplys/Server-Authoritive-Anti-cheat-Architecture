// Package trace lê e escreve o formato de protocol/TRACES.md.
package trace

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"os"
)

// Constantes do formato.
const (
	HeaderSize = 32
	SpawnSize  = 32
	CmdSize    = 29
	Version    = 1

	FlagNoJump uint32 = 1
)

var magic = [4]byte{'F', 'W', 'T', 'R'}

// Header é o cabeçalho do traço.
type Header struct {
	Agents     int
	Ticks      int
	RoundTicks int
	Seed       uint64
	MapHash    uint32
	Flags      uint32
}

// Rounds devolve o número de rodadas.
func (h Header) Rounds() int { return (h.Ticks + h.RoundTicks - 1) / h.RoundTicks }

// Size devolve o tamanho do arquivo.
func (h Header) Size() int {
	return HeaderSize + h.Rounds()*h.Agents*SpawnSize + h.Ticks*h.Agents*CmdSize
}

// Spawn é a posição de início de um agente numa rodada.
type Spawn struct{ X, Y, Z, Yaw float64 }

// Cmd é o comando de um agente num tick, com a posição esperada.
type Cmd struct {
	MX, MZ, Yaw, Pitch float32
	Buttons            uint8
	X, Y, Z            float32
}

// Trace é um traço em memória.
type Trace struct {
	Header
	buf []byte
}

var le = binary.LittleEndian

// New aloca um traço vazio.
func New(h Header) (*Trace, error) {
	if h.Agents < 1 || h.Agents > 32 || h.Ticks < 1 || h.RoundTicks < 1 {
		return nil, fmt.Errorf("cabeçalho inválido: %+v", h)
	}
	t := &Trace{Header: h, buf: make([]byte, h.Size())}
	copy(t.buf, magic[:])
	le.PutUint16(t.buf[4:], Version)
	le.PutUint16(t.buf[6:], uint16(h.Agents))
	le.PutUint32(t.buf[8:], uint32(h.Ticks))
	le.PutUint32(t.buf[12:], uint32(h.RoundTicks))
	le.PutUint64(t.buf[16:], h.Seed)
	le.PutUint32(t.buf[24:], h.MapHash)
	le.PutUint32(t.buf[28:], h.Flags)
	return t, nil
}

// Parse lê um traço de bytes.
func Parse(b []byte) (*Trace, error) {
	if len(b) < HeaderSize || [4]byte(b[:4]) != magic {
		return nil, errors.New("não é um traço FWTR")
	}
	if v := le.Uint16(b[4:]); v != Version {
		return nil, fmt.Errorf("versão %d", v)
	}
	h := Header{
		Agents: int(le.Uint16(b[6:])), Ticks: int(le.Uint32(b[8:])), RoundTicks: int(le.Uint32(b[12:])),
		Seed: le.Uint64(b[16:]), MapHash: le.Uint32(b[24:]), Flags: le.Uint32(b[28:]),
	}
	if h.Agents < 1 || h.RoundTicks < 1 || len(b) != h.Size() {
		return nil, fmt.Errorf("tamanho %d B, esperado %d", len(b), h.Size())
	}
	return &Trace{Header: h, buf: b}, nil
}

// Load lê um traço do disco.
func Load(path string) (*Trace, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err // o erro de os.ReadFile já traz o caminho
	}
	t, err := Parse(b)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return t, nil
}

// Bytes devolve o arquivo.
func (t *Trace) Bytes() []byte { return t.buf }

func (t *Trace) spawnOff(round, agent int) int {
	return HeaderSize + (round*t.Agents+agent)*SpawnSize
}

func (t *Trace) cmdOff(tick, agent int) int {
	return HeaderSize + t.Rounds()*t.Agents*SpawnSize + ((tick-1)*t.Agents+agent)*CmdSize
}

// SetSpawn grava a posição de início do agente na rodada (0-based).
func (t *Trace) SetSpawn(round, agent int, s Spawn) {
	b := t.buf[t.spawnOff(round, agent):]
	for i, v := range [4]float64{s.X, s.Y, s.Z, s.Yaw} {
		le.PutUint64(b[8*i:], math.Float64bits(v))
	}
}

// Spawn lê a posição de início do agente na rodada (0-based).
func (t *Trace) Spawn(round, agent int) Spawn {
	b := t.buf[t.spawnOff(round, agent):]
	f := func(i int) float64 { return math.Float64frombits(le.Uint64(b[8*i:])) }
	return Spawn{f(0), f(1), f(2), f(3)}
}

// SetCmd grava o comando do agente no tick (1-based).
func (t *Trace) SetCmd(tick, agent int, c Cmd) {
	b := t.buf[t.cmdOff(tick, agent):]
	for i, v := range [4]float32{c.MX, c.MZ, c.Yaw, c.Pitch} {
		le.PutUint32(b[4*i:], math.Float32bits(v))
	}
	b[16] = c.Buttons
	for i, v := range [3]float32{c.X, c.Y, c.Z} {
		le.PutUint32(b[17+4*i:], math.Float32bits(v))
	}
}

// Cmd lê o comando do agente no tick (1-based).
func (t *Trace) Cmd(tick, agent int) Cmd {
	b := t.buf[t.cmdOff(tick, agent):]
	f := func(off int) float32 { return math.Float32frombits(le.Uint32(b[off:])) }
	return Cmd{MX: f(0), MZ: f(4), Yaw: f(8), Pitch: f(12), Buttons: b[16], X: f(17), Y: f(21), Z: f(25)}
}

// RoundOf devolve a rodada (0-based) do tick (1-based).
func (h Header) RoundOf(tick int) int { return (tick - 1) / h.RoundTicks }

// RoundStart indica se o tick abre uma rodada.
func (h Header) RoundStart(tick int) bool { return (tick-1)%h.RoundTicks == 0 }
