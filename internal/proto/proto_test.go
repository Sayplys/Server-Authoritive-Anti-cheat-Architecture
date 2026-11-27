package proto

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"
)

const vectorsDir = "../../protocol/vectors"

type manifest struct {
	ProtocolVersion int `json:"protocol_version"`
	Vectors         []struct {
		File      string `json:"file"`
		Direction string `json:"direction"`
		Size      int    `json:"size"`
		Expect    string `json:"expect"`
	} `json:"vectors"`
}

func loadManifest(t *testing.T) manifest {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(vectorsDir, "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	var m manifest
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	if m.ProtocolVersion != int(Version) || len(m.Vectors) == 0 {
		t.Fatalf("manifesto inválido: versão %d, %d vetores", m.ProtocolVersion, len(m.Vectors))
	}
	return m
}

func encode(msg any) []byte {
	switch m := msg.(type) {
	case Hello:
		return AppendHello(nil, m)
	case Welcome:
		return AppendWelcome(nil, m)
	case Cmd:
		return AppendCmd(nil, m)
	case Snapshot:
		return AppendSnapshot(nil, &m)
	case Bye:
		return AppendBye(nil, m)
	}
	return nil
}

// Todos os vetores de protocol/vectors: código esperado e, nos válidos,
// recodificação byte a byte.
func TestVectors(t *testing.T) {
	for _, v := range loadManifest(t).Vectors {
		t.Run(v.File, func(t *testing.T) {
			b, err := os.ReadFile(filepath.Join(vectorsDir, v.File))
			if err != nil {
				t.Fatal(err)
			}
			if len(b) != v.Size {
				t.Fatalf("tamanho %d, manifesto diz %d", len(b), v.Size)
			}
			dir := ClientToServer
			if v.Direction == "s2c" {
				dir = ServerToClient
			}
			msg, err := Decode(b, dir)
			if got := CodeOf(err).String(); got != v.Expect {
				t.Fatalf("código %s, esperado %s (%v)", got, v.Expect, err)
			}
			if err != nil {
				return
			}
			if re := encode(msg); !bytes.Equal(re, b) {
				t.Fatalf("recodificação difere:\n got %x\nwant %x", re, b)
			}
		})
	}
}

func TestCmdFields(t *testing.T) {
	b, err := os.ReadFile(filepath.Join(vectorsDir, "cmd_ok.bin"))
	if err != nil {
		t.Fatal(err)
	}
	c, err := DecodeCmd(b)
	if err != nil {
		t.Fatal(err)
	}
	want := Cmd{Seq: 42, Tick: 1002, AckSnapshot: 1000, MX: 0.6, MZ: -0.8, Yaw: 90, Pitch: -4.5, Buttons: ButtonJump}
	if c != want {
		t.Fatalf("%+v, esperado %+v", c, want)
	}
}

func TestSnapshotSizeMatchesEncoding(t *testing.T) {
	s := Snapshot{
		Tick: 7, BaseTick: 3, LastSeq: 9,
		Self: SelfState{X: 1, Y: 2, Z: 3, Flags: FlagGrounded},
		Entities: []Entity{
			{ID: 1, Mask: MaskPos | MaskRot | MaskMeta, X: 10, Team: 1},
			{ID: 4, Mask: MaskRot, Yaw: 100},
			{ID: 9, Mask: MaskDespawn | MaskMeta, Team: 2},
			{ID: 30, Mask: MaskDespawn},
		},
	}
	b := AppendSnapshot(nil, &s)
	if len(b) != s.Size() {
		t.Fatalf("codificado %d B, Size() = %d", len(b), s.Size())
	}
	got, err := DecodeSnapshot(b, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Entities) != 4 || got.Entities[2] != s.Entities[2] {
		t.Fatalf("registros diferem: %+v", got.Entities)
	}
}

func TestQuantization(t *testing.T) {
	if q := QuantPos(1.2345); q != 1235 {
		t.Errorf("QuantPos(1.2345) = %d", q)
	}
	if q := QuantPos(40); q != math.MaxInt16 {
		t.Errorf("QuantPos(40) = %d, esperado saturar", q)
	}
	if q := QuantYaw(-90); q != 49152 {
		t.Errorf("QuantYaw(-90) = %d", q)
	}
	if q := QuantYaw(359.999); q != 0 && q != 65535 {
		t.Errorf("QuantYaw(359.999) = %d", q)
	}
	if q := QuantPitch(-89); q != -8900 {
		t.Errorf("QuantPitch(-89) = %d", q)
	}
	for _, deg := range []float64{0, 45.5, 180, 270.25} {
		if d := math.Abs(DequantYaw(QuantYaw(deg)) - deg); d > 360.0/65536 {
			t.Errorf("yaw %.3f: erro %.6f", deg, d)
		}
	}
}

// Um comando aleatório nunca deve derrubar o decodificador.
func FuzzDecode(f *testing.F) {
	f.Add(AppendCmd(nil, Cmd{Seq: 1}))
	f.Add(AppendSnapshot(nil, &Snapshot{Entities: []Entity{{ID: 1, Mask: MaskPos}}}))
	f.Fuzz(func(t *testing.T, b []byte) {
		for _, dir := range []Dir{ClientToServer, ServerToClient} {
			msg, err := Decode(b, dir)
			if err == nil && !bytes.Equal(encode(msg), b) {
				t.Fatalf("aceito mas não recodifica: %x", b)
			}
		}
	})
}
