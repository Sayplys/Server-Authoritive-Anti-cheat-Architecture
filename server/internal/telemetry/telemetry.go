// Package telemetry grava os logs binários de protocol/LOGS.md.
//
// O laço do tick só acrescenta registros a um bloco em memória; ao fim do
// tick o bloco vai por canal para uma goroutine que escreve em disco
// (decisão D4). Se o canal encher, o bloco é descartado e contado: uma
// execução com descarte de log é inválida.
package telemetry

import (
	"bufio"
	"encoding/binary"
	"math"
	"os"
	"sync"
	"sync/atomic"
)

// Tipos de registro.
const (
	KindPlayerTick uint8 = 1
	KindTickTiming uint8 = 2
	KindReject     uint8 = 3
	KindPush       uint8 = 4
	KindSend       uint8 = 5
	KindVisibility uint8 = 6
	KindShot       uint8 = 7
	KindCombat     uint8 = 8
)

// Tamanhos dos corpos de tamanho fixo.
const (
	PlayerTickSize = 79
	TickTimingSize = 40
	RejectSize     = 12
	PushSize       = 22
	SendFixedSize  = 13
	ShotSize       = 16
	CombatSize     = 12
)

// Bits de Shot.flags.
const (
	// ShotClaimed: o alvo veio do cliente (u_k^vuln), não do line trace; só
	// no binário de controle com acerto-servidor desativado (A12).
	ShotClaimed uint8 = 1 << iota
	// ShotAlly: o primeiro jogador no caminho é do time do atirador.
	ShotAlly
)

// Bits de PlayerTick.flags.
const (
	FNull uint16 = 1 << iota
	FGap
	FAfterNull
	FNormalized
	FYawLimited
	FPitchLimited
	FPitchClamped
	FJumped
	FJumpIgnored
	FBlockedX
	FBlockedZ
	FLanded
	FHitCeiling
	FGrounded
	FTruncNet
	FRoundStart
)

// FileHeader abre os arquivos .bin.
var FileHeader = []byte{'F', 'W', 'L', 'G', 1, 0, 0, 0}

var le = binary.LittleEndian

// Block acumula os registros de um tick.
type Block struct {
	b []byte
	// minimal: só o registro tipo 2 (TickTiming) é gravado; os demais Add*
	// não fazem nada. Serve para medir a perturbação da instrumentação.
	minimal bool
}

func (k *Block) frame(kind uint8, n int) []byte {
	k.b = append(k.b, kind)
	k.b = le.AppendUint16(k.b, uint16(n))
	return k.b
}

// PlayerTick descreve o registro tipo 1.
type PlayerTick struct {
	Tick                 uint32
	Player               uint8
	Flags                uint16
	Seq                  uint32
	MX, MZ, CYaw, CPitch float32
	Buttons              uint8
	X, Y, Z, VY          float64
	Yaw, Pitch           float64
	Round                uint16
}

// AddPlayerTick acrescenta um registro tipo 1.
func (k *Block) AddPlayerTick(r PlayerTick) {
	if k.minimal {
		return
	}
	b := k.frame(KindPlayerTick, PlayerTickSize)
	b = le.AppendUint32(b, r.Tick)
	b = append(b, r.Player)
	b = le.AppendUint16(b, r.Flags)
	b = le.AppendUint32(b, r.Seq)
	for _, f := range [...]float32{r.MX, r.MZ, r.CYaw, r.CPitch} {
		b = le.AppendUint32(b, math.Float32bits(f))
	}
	b = append(b, r.Buttons)
	for _, f := range [...]float64{r.X, r.Y, r.Z, r.VY, r.Yaw, r.Pitch} {
		b = le.AppendUint64(b, math.Float64bits(f))
	}
	b = le.AppendUint16(b, r.Round)
	k.b = append(b, 0)
}

// TickTiming descreve o registro tipo 2.
type TickTiming struct {
	Tick                       uint32
	ScheduledNs, StartNs       int64
	RecvNs, SimNs, FoWNs, Send uint32
	Late                       bool
}

// AddTickTiming acrescenta um registro tipo 2.
func (k *Block) AddTickTiming(r TickTiming) {
	b := k.frame(KindTickTiming, TickTimingSize)
	b = le.AppendUint32(b, r.Tick)
	b = le.AppendUint64(b, uint64(r.ScheduledNs))
	b = le.AppendUint64(b, uint64(r.StartNs))
	b = le.AppendUint32(b, r.RecvNs)
	b = le.AppendUint32(b, r.SimNs)
	b = le.AppendUint32(b, r.FoWNs)
	b = le.AppendUint32(b, r.Send)
	var f uint32
	if r.Late {
		f = 1
	}
	k.b = le.AppendUint32(b, f)
}

// AddReject acrescenta um registro tipo 3.
func (k *Block) AddReject(tick uint32, player, code uint8, size int, ptype uint8) {
	if k.minimal {
		return
	}
	b := k.frame(KindReject, RejectSize)
	b = le.AppendUint32(b, tick)
	b = append(b, player, code)
	b = le.AppendUint16(b, uint16(min(size, math.MaxUint16)))
	k.b = append(b, ptype, 0, 0, 0)
}

// AddPush acrescenta um registro tipo 4.
func (k *Block) AddPush(tick uint32, player, result uint8, seq, cmdTick uint32, recvNs int64) {
	if k.minimal {
		return
	}
	b := k.frame(KindPush, PushSize)
	b = le.AppendUint32(b, tick)
	b = append(b, player, result)
	b = le.AppendUint32(b, seq)
	b = le.AppendUint32(b, cmdTick)
	k.b = le.AppendUint64(b, uint64(recvNs))
}

// AddSend acrescenta um registro tipo 5 com o datagrama enviado.
func (k *Block) AddSend(tick uint32, player uint8, sendNs int64, datagram []byte) {
	if k.minimal {
		return
	}
	b := k.frame(KindSend, SendFixedSize+len(datagram))
	b = le.AppendUint32(b, tick)
	b = append(b, player)
	b = le.AppendUint64(b, uint64(sendNs))
	k.b = append(b, datagram...)
}

// AddVisibility acrescenta um registro tipo 6: o estado de visibilidade de
// cada id (índice) para o observador; 255 = o próprio observador ou sem jogador.
func (k *Block) AddVisibility(tick uint32, observer uint8, states []uint8) {
	if k.minimal {
		return
	}
	b := k.frame(KindVisibility, 6+len(states))
	b = le.AppendUint32(b, tick)
	b = append(b, observer, uint8(len(states)))
	k.b = append(b, states...)
}

// AddShot acrescenta um registro tipo 7: um disparo registrado (modo
// -combat). target = 255 se o raio não atinge nenhum jogador; dist = +Inf
// nesse caso, e NaN quando o alvo veio do cliente.
func (k *Block) AddShot(tick uint32, shooter, target, flags uint8, dist float64) {
	if k.minimal {
		return
	}
	b := k.frame(KindShot, ShotSize)
	b = le.AppendUint32(b, tick)
	b = append(b, shooter, target, flags, 0)
	k.b = le.AppendUint64(b, math.Float64bits(dist))
}

// AddCombat acrescenta um registro tipo 8: o tempo da etapa de combate do
// tick (já incluído em sim_ns do tipo 2) e o número de disparos registrados.
func (k *Block) AddCombat(tick uint32, ns uint32, shots uint16) {
	if k.minimal {
		return
	}
	b := k.frame(KindCombat, CombatSize)
	b = le.AppendUint32(b, tick)
	b = le.AppendUint32(b, ns)
	b = le.AppendUint16(b, shots)
	k.b = append(b, 0, 0)
}

// Len devolve o tamanho acumulado.
func (k *Block) Len() int { return len(k.b) }

// Bytes devolve o conteúdo acumulado.
func (k *Block) Bytes() []byte { return k.b }

// Writer grava blocos num arquivo por uma goroutine.
type Writer struct {
	f       *os.File
	w       *bufio.Writer
	ch      chan *Block
	pool    sync.Pool
	done    chan error
	Dropped atomic.Uint64
	// Minimal faz os blocos gravarem só o tempo de cada tick (ver Block).
	Minimal bool
}

// Create abre o arquivo, grava o cabeçalho e inicia a goroutine de escrita.
func Create(path string, queue int) (*Writer, error) {
	f, err := os.Create(path)
	if err != nil {
		return nil, err
	}
	w := &Writer{f: f, w: bufio.NewWriterSize(f, 1<<20), ch: make(chan *Block, queue), done: make(chan error, 1)}
	w.pool.New = func() any { return &Block{b: make([]byte, 0, 16<<10)} }
	if _, err := w.w.Write(FileHeader); err != nil {
		f.Close()
		return nil, err
	}
	go w.loop()
	return w, nil
}

func (w *Writer) loop() {
	var err error
	for blk := range w.ch {
		if err == nil {
			_, err = w.w.Write(blk.b)
		}
		blk.b = blk.b[:0]
		w.pool.Put(blk)
	}
	if ferr := w.w.Flush(); err == nil {
		err = ferr
	}
	if cerr := w.f.Close(); err == nil {
		err = cerr
	}
	w.done <- err
}

// Block devolve um bloco vazio para o tick.
func (w *Writer) Block() *Block {
	blk := w.pool.Get().(*Block)
	blk.minimal = w.Minimal
	return blk
}

// Submit entrega o bloco à goroutine de escrita sem bloquear.
func (w *Writer) Submit(blk *Block) {
	if len(blk.b) == 0 {
		w.pool.Put(blk)
		return
	}
	select {
	case w.ch <- blk:
	default:
		w.Dropped.Add(1)
		blk.b = blk.b[:0]
		w.pool.Put(blk)
	}
}

// Close termina a escrita e devolve o primeiro erro de disco.
func (w *Writer) Close() error {
	close(w.ch)
	return <-w.done
}
