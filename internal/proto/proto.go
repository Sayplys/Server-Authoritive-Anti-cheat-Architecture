// Package proto implementa o protocolo v1 de protocol/SPEC.md.
//
// Decodificação estrita: tamanho exato, ordem de verificação da seção 4 da
// especificação e um código de rejeição por pacote recusado. Compartilhado
// pelo servidor e pelos agentes (decisão D11); os oráculos não o usam.
package proto

import (
	"encoding/binary"
	"fmt"
	"fpsac/internal/vuln"
	"math"
)

// Constantes do cabeçalho.
const (
	Magic   uint16 = 0x5746
	Version uint8  = 1

	HeaderSize   = 4
	HelloSize    = 8
	WelcomeSize  = 18
	CmdSize      = 33
	SnapshotBase = 30
	ByeSize      = 5

	MaxEntities = 31
)

// Type é o tipo do pacote.
type Type uint8

const (
	TypeHello    Type = 0x01
	TypeWelcome  Type = 0x02
	TypeCmd      Type = 0x03
	TypeSnapshot Type = 0x04
	TypeBye      Type = 0x05
)

// Dir é o sentido do pacote.
type Dir uint8

const (
	ClientToServer Dir = iota
	ServerToClient
)

// Botões do comando.
const (
	ButtonJump uint8 = 1 << 0
	ButtonFire uint8 = 1 << 1

	buttonsReserved uint8 = 0xFC
)

// Bits do mask de entidade no snapshot.
const (
	MaskPos     uint8 = 1 << 0
	MaskRot     uint8 = 1 << 1
	MaskMeta    uint8 = 1 << 2
	MaskDespawn uint8 = 1 << 3

	maskReserved uint8 = 0xF0
)

// FlagGrounded indica, no estado próprio do snapshot, que o avatar está apoiado.
const FlagGrounded uint8 = 1 << 0

const selfFlagsReserved uint8 = 0xFE

// Limites de domínio do comando (SPEC, 3.3).
const (
	MaxAxis  = 1000
	MaxYaw   = 3600
	MaxPitch = 180
)

// Code é o código de rejeição da especificação.
type Code uint8

const (
	OK Code = iota
	RejLen
	RejMagic
	RejVersion
	RejType
	RejNonFinite
	RejDomain
	RejOrder
	RejReserved
)

var codeNames = [...]string{"ok", "LEN", "MAGIC", "VERSION", "TYPE", "NONFINITE", "DOMAIN", "ORDER", "RESERVED"}

func (c Code) String() string {
	if int(c) < len(codeNames) {
		return codeNames[c]
	}
	return fmt.Sprintf("Code(%d)", uint8(c))
}

// Error é uma rejeição de pacote.
type Error struct {
	Code   Code
	Detail string
}

func (e *Error) Error() string { return e.Code.String() + ": " + e.Detail }

func reject(c Code, format string, args ...any) error {
	return &Error{Code: c, Detail: fmt.Sprintf(format, args...)}
}

// CodeOf devolve o código de rejeição de um erro de decodificação (OK se nil).
func CodeOf(err error) Code {
	if err == nil {
		return OK
	}
	if e, ok := err.(*Error); ok {
		return e.Code
	}
	return RejLen
}

// Hello é enviado pelo cliente para abrir a sessão.
type Hello struct {
	ClientNonce uint32
}

// Welcome responde ao Hello.
type Welcome struct {
	ClientNonce uint32
	PlayerID    uint8
	TickHz      uint8
	MapHash     uint32
	ServerTick  uint32
}

// Cmd é o comando u_k.
type Cmd struct {
	Seq         uint32
	Tick        uint32
	AckSnapshot uint32
	MX, MZ      float32
	Yaw, Pitch  float32
	Buttons     uint8
}

// SelfState é o estado próprio do jogador no snapshot (quantizado).
type SelfState struct {
	X, Y, Z int16 // mm
	VY      int16 // mm/s
	Yaw     uint16
	Pitch   int16 // centésimos de grau
	Flags   uint8
}

// Entity é um registro de entidade do snapshot.
type Entity struct {
	ID      uint8
	Mask    uint8
	X, Y, Z int16
	Yaw     uint16
	Pitch   int16
	Team    uint8
	State   uint8
}

// Size devolve o tamanho do registro em bytes.
func (e Entity) Size() int {
	n := 2
	if e.Mask&MaskPos != 0 {
		n += 6
	}
	if e.Mask&MaskRot != 0 {
		n += 4
	}
	if e.Mask&MaskMeta != 0 {
		n += 2
	}
	return n
}

// Snapshot é o snapshot enviado a um cliente.
type Snapshot struct {
	Tick     uint32
	BaseTick uint32
	LastSeq  uint32
	Self     SelfState
	Entities []Entity
}

// Size devolve o tamanho do snapshot codificado.
func (s *Snapshot) Size() int {
	n := SnapshotBase
	for _, e := range s.Entities {
		n += e.Size()
	}
	return n
}

// Bye encerra a sessão.
type Bye struct {
	Reason uint8
}

var le = binary.LittleEndian

// PeekType valida o cabeçalho e o sentido e devolve o tipo do pacote.
func PeekType(b []byte, dir Dir) (Type, error) {
	if len(b) < HeaderSize {
		return 0, reject(RejLen, "datagrama com %d B", len(b))
	}
	if m := le.Uint16(b); m != Magic {
		return 0, reject(RejMagic, "magic 0x%04x", m)
	}
	if b[2] != Version {
		return 0, reject(RejVersion, "versão %d", b[2])
	}
	t := Type(b[3])
	switch {
	case t == TypeBye:
	case dir == ClientToServer && (t == TypeHello || t == TypeCmd):
	case dir == ServerToClient && (t == TypeWelcome || t == TypeSnapshot):
	default:
		return 0, reject(RejType, "tipo 0x%02x no sentido %d", uint8(t), dir)
	}
	return t, nil
}

func fixedSize(b []byte, want int) error {
	if len(b) != want {
		return reject(RejLen, "%d B, esperado %d", len(b), want)
	}
	return nil
}

func checkType(b []byte, dir Dir, want Type) error {
	t, err := PeekType(b, dir)
	if err != nil {
		return err
	}
	if t != want {
		return reject(RejType, "tipo 0x%02x, esperado 0x%02x", uint8(t), uint8(want))
	}
	return nil
}

// DecodeHello decodifica um HELLO (cliente → servidor).
func DecodeHello(b []byte) (Hello, error) {
	if err := checkType(b, ClientToServer, TypeHello); err != nil {
		return Hello{}, err
	}
	if err := fixedSize(b, HelloSize); err != nil {
		return Hello{}, err
	}
	return Hello{ClientNonce: le.Uint32(b[4:])}, nil
}

// DecodeWelcome decodifica um WELCOME (servidor → cliente).
func DecodeWelcome(b []byte) (Welcome, error) {
	if err := checkType(b, ServerToClient, TypeWelcome); err != nil {
		return Welcome{}, err
	}
	if err := fixedSize(b, WelcomeSize); err != nil {
		return Welcome{}, err
	}
	return Welcome{
		ClientNonce: le.Uint32(b[4:]),
		PlayerID:    b[8],
		TickHz:      b[9],
		MapHash:     le.Uint32(b[10:]),
		ServerTick:  le.Uint32(b[14:]),
	}, nil
}

func finite(f float32) bool {
	return !math.IsNaN(float64(f)) && !math.IsInf(float64(f), 0)
}

func within(f float32, limit float64) bool {
	return math.Abs(float64(f)) <= limit
}

// DecodeCmd decodifica um CMD (cliente → servidor), com as validações sem estado.
func DecodeCmd(b []byte) (Cmd, error) {
	if err := checkType(b, ClientToServer, TypeCmd); err != nil {
		return Cmd{}, err
	}
	if err := fixedSize(b, CmdSize); err != nil {
		return Cmd{}, err
	}
	c := Cmd{
		Seq:         le.Uint32(b[4:]),
		Tick:        le.Uint32(b[8:]),
		AckSnapshot: le.Uint32(b[12:]),
		MX:          math.Float32frombits(le.Uint32(b[16:])),
		MZ:          math.Float32frombits(le.Uint32(b[20:])),
		Yaw:         math.Float32frombits(le.Uint32(b[24:])),
		Pitch:       math.Float32frombits(le.Uint32(b[28:])),
		Buttons:     b[32],
	}
	// Sanitização numérica (A7); desativável só no binário de controle.
	if !(vuln.Enabled && vuln.Off(vuln.Sanitize)) {
		if !finite(c.MX) || !finite(c.MZ) || !finite(c.Yaw) || !finite(c.Pitch) {
			return Cmd{}, reject(RejNonFinite, "valor não finito")
		}
		if !within(c.MX, MaxAxis) || !within(c.MZ, MaxAxis) || !within(c.Yaw, MaxYaw) || !within(c.Pitch, MaxPitch) {
			return Cmd{}, reject(RejDomain, "fora do domínio")
		}
	}
	if c.Buttons&buttonsReserved != 0 {
		return Cmd{}, reject(RejReserved, "botões 0x%02x", c.Buttons)
	}
	return c, nil
}

// DecodeSnapshot decodifica um SNAPSHOT (servidor → cliente). Os registros são
// acrescentados a dst[:0], para reaproveitar memória entre chamadas.
func DecodeSnapshot(b []byte, dst []Entity) (Snapshot, error) {
	if err := checkType(b, ServerToClient, TypeSnapshot); err != nil {
		return Snapshot{}, err
	}
	if len(b) < SnapshotBase {
		return Snapshot{}, reject(RejLen, "%d B, mínimo %d", len(b), SnapshotBase)
	}
	s := Snapshot{
		Tick:     le.Uint32(b[4:]),
		BaseTick: le.Uint32(b[8:]),
		LastSeq:  le.Uint32(b[12:]),
		Self: SelfState{
			X:     int16(le.Uint16(b[16:])),
			Y:     int16(le.Uint16(b[18:])),
			Z:     int16(le.Uint16(b[20:])),
			VY:    int16(le.Uint16(b[22:])),
			Yaw:   le.Uint16(b[24:]),
			Pitch: int16(le.Uint16(b[26:])),
			Flags: b[28],
		},
	}
	if s.Self.Flags&selfFlagsReserved != 0 {
		return Snapshot{}, reject(RejReserved, "self.flags 0x%02x", s.Self.Flags)
	}
	n := int(b[29])
	if n > MaxEntities {
		return Snapshot{}, reject(RejDomain, "n = %d", n)
	}
	ents := dst[:0]
	off := SnapshotBase
	prev := -1
	for i := 0; i < n; i++ {
		if len(b)-off < 2 {
			return Snapshot{}, reject(RejLen, "registro %d sem id e mask", i)
		}
		e := Entity{ID: b[off], Mask: b[off+1]}
		if e.Mask&maskReserved != 0 || (e.Mask&MaskDespawn != 0 && e.Mask&(MaskPos|MaskRot) != 0) {
			return Snapshot{}, reject(RejReserved, "mask 0x%02x", e.Mask)
		}
		if int(e.ID) <= prev {
			return Snapshot{}, reject(RejOrder, "id %d depois de %d", e.ID, prev)
		}
		prev = int(e.ID)
		if len(b)-off < e.Size() {
			return Snapshot{}, reject(RejLen, "registro %d truncado", i)
		}
		p := off + 2
		if e.Mask&MaskPos != 0 {
			e.X = int16(le.Uint16(b[p:]))
			e.Y = int16(le.Uint16(b[p+2:]))
			e.Z = int16(le.Uint16(b[p+4:]))
			p += 6
		}
		if e.Mask&MaskRot != 0 {
			e.Yaw = le.Uint16(b[p:])
			e.Pitch = int16(le.Uint16(b[p+2:]))
			p += 4
		}
		if e.Mask&MaskMeta != 0 {
			e.Team, e.State = b[p], b[p+1]
		}
		off += e.Size()
		ents = append(ents, e)
	}
	if off != len(b) {
		return Snapshot{}, reject(RejLen, "%d B sobrando", len(b)-off)
	}
	s.Entities = ents
	return s, nil
}

// DecodeBye decodifica um BYE em qualquer sentido.
func DecodeBye(b []byte, dir Dir) (Bye, error) {
	if err := checkType(b, dir, TypeBye); err != nil {
		return Bye{}, err
	}
	if err := fixedSize(b, ByeSize); err != nil {
		return Bye{}, err
	}
	return Bye{Reason: b[4]}, nil
}

// Decode decodifica qualquer pacote do sentido dir e devolve a mensagem tipada
// (Hello, Welcome, Cmd, Snapshot ou Bye).
func Decode(b []byte, dir Dir) (any, error) {
	t, err := PeekType(b, dir)
	if err != nil {
		return nil, err
	}
	switch t {
	case TypeHello:
		return DecodeHello(b)
	case TypeWelcome:
		return DecodeWelcome(b)
	case TypeCmd:
		return DecodeCmd(b)
	case TypeSnapshot:
		return DecodeSnapshot(b, nil)
	default:
		return DecodeBye(b, dir)
	}
}

func appendHeader(dst []byte, t Type) []byte {
	dst = le.AppendUint16(dst, Magic)
	return append(dst, Version, uint8(t))
}

// AppendHello codifica um HELLO.
func AppendHello(dst []byte, m Hello) []byte {
	dst = appendHeader(dst, TypeHello)
	return le.AppendUint32(dst, m.ClientNonce)
}

// AppendWelcome codifica um WELCOME.
func AppendWelcome(dst []byte, m Welcome) []byte {
	dst = appendHeader(dst, TypeWelcome)
	dst = le.AppendUint32(dst, m.ClientNonce)
	dst = append(dst, m.PlayerID, m.TickHz)
	dst = le.AppendUint32(dst, m.MapHash)
	return le.AppendUint32(dst, m.ServerTick)
}

// AppendCmd codifica um CMD.
func AppendCmd(dst []byte, m Cmd) []byte {
	dst = appendHeader(dst, TypeCmd)
	dst = le.AppendUint32(dst, m.Seq)
	dst = le.AppendUint32(dst, m.Tick)
	dst = le.AppendUint32(dst, m.AckSnapshot)
	dst = le.AppendUint32(dst, math.Float32bits(m.MX))
	dst = le.AppendUint32(dst, math.Float32bits(m.MZ))
	dst = le.AppendUint32(dst, math.Float32bits(m.Yaw))
	dst = le.AppendUint32(dst, math.Float32bits(m.Pitch))
	return append(dst, m.Buttons)
}

// AppendSnapshot codifica um SNAPSHOT. Os registros devem vir com id crescente
// e masks válidos; o chamador é o servidor, que os monta.
func AppendSnapshot(dst []byte, s *Snapshot) []byte {
	dst = appendHeader(dst, TypeSnapshot)
	dst = le.AppendUint32(dst, s.Tick)
	dst = le.AppendUint32(dst, s.BaseTick)
	dst = le.AppendUint32(dst, s.LastSeq)
	dst = le.AppendUint16(dst, uint16(s.Self.X))
	dst = le.AppendUint16(dst, uint16(s.Self.Y))
	dst = le.AppendUint16(dst, uint16(s.Self.Z))
	dst = le.AppendUint16(dst, uint16(s.Self.VY))
	dst = le.AppendUint16(dst, s.Self.Yaw)
	dst = le.AppendUint16(dst, uint16(s.Self.Pitch))
	dst = append(dst, s.Self.Flags, uint8(len(s.Entities)))
	for _, e := range s.Entities {
		dst = append(dst, e.ID, e.Mask)
		if e.Mask&MaskPos != 0 {
			dst = le.AppendUint16(dst, uint16(e.X))
			dst = le.AppendUint16(dst, uint16(e.Y))
			dst = le.AppendUint16(dst, uint16(e.Z))
		}
		if e.Mask&MaskRot != 0 {
			dst = le.AppendUint16(dst, e.Yaw)
			dst = le.AppendUint16(dst, uint16(e.Pitch))
		}
		if e.Mask&MaskMeta != 0 {
			dst = append(dst, e.Team, e.State)
		}
	}
	return dst
}

// AppendBye codifica um BYE.
func AppendBye(dst []byte, m Bye) []byte {
	dst = appendHeader(dst, TypeBye)
	return append(dst, m.Reason)
}

// Quantização do snapshot (SPEC, 3.4).

// QuantPos converte metros em milímetros, saturando em ±32767 mm.
func QuantPos(m float64) int16 {
	return int16(clampRound(m*1000, math.MinInt16, math.MaxInt16))
}

// QuantVel converte m/s em mm/s, saturando em ±32767.
func QuantVel(v float64) int16 { return QuantPos(v) }

// QuantYaw converte graus em [0, 360) para u16 (65536 passos por volta).
func QuantYaw(deg float64) uint16 {
	d := math.Mod(deg, 360)
	if d < 0 {
		d += 360
	}
	return uint16(int(math.Round(d*65536/360)) & 0xFFFF)
}

// QuantPitch converte graus em centésimos de grau.
func QuantPitch(deg float64) int16 {
	return int16(clampRound(deg*100, math.MinInt16, math.MaxInt16))
}

// DequantPos, DequantYaw e DequantPitch fazem a conversão inversa.
func DequantPos(q int16) float64   { return float64(q) / 1000 }
func DequantYaw(q uint16) float64  { return float64(q) * 360 / 65536 }
func DequantPitch(q int16) float64 { return float64(q) / 100 }

func clampRound(x, lo, hi float64) float64 {
	return math.Max(lo, math.Min(hi, math.Round(x)))
}
