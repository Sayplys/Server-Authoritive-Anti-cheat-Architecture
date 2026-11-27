// Package mapdata lê e valida o mapa em JSON (fonte única, maps/*.json),
// usado pelo servidor, pelo gerador de traços e pelos agentes. Os oráculos
// leem o mesmo arquivo pelo formato documentado em maps/README.md.
package mapdata

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"hash/crc32"
	"math"
	"os"

	"fpsac/internal/geom"
)

// Limite de coordenada imposto pela quantização do snapshot (1 mm em i16).
const MaxCoord = 32.767

// Tags de caixa.
const (
	TagWall     = "wall"     // parede (não escalável)
	TagCover    = "cover"    // cobertura baixa ou alta
	TagBlock    = "block"    // bloco de acesso (≤ 0,75 m acima do nível de baixo)
	TagPlatform = "platform" // plataforma caminhável
	TagWalkway  = "walkway"  // passarela (espessura ≥ 0,3 m)
)

// Box é uma AABB com nome e tag.
type Box struct {
	Name string     `json:"name"`
	Tag  string     `json:"tag"`
	Min  [3]float64 `json:"min"`
	Max  [3]float64 `json:"max"`
}

// AABB converte para geom.
func (b Box) AABB() geom.AABB {
	return geom.AABB{Min: geom.Vec3{X: b.Min[0], Y: b.Min[1], Z: b.Min[2]}, Max: geom.Vec3{X: b.Max[0], Y: b.Max[1], Z: b.Max[2]}}
}

// Spawn é uma posição de reposicionamento, na ordem do id de jogador.
type Spawn struct {
	Team int        `json:"team"`
	Pos  [3]float64 `json:"pos"`
	Yaw  float64    `json:"yaw"`
}

// Vec devolve a posição como geom.Vec3.
func (s Spawn) Vec() geom.Vec3 { return geom.Vec3{X: s.Pos[0], Y: s.Pos[1], Z: s.Pos[2]} }

// Map é o conteúdo do arquivo.
type Map struct {
	Name    string    `json:"name"`
	Version int       `json:"version"`
	Flat    bool      `json:"flat"`
	Levels  []float64 `json:"levels"`
	Boxes   []Box     `json:"boxes"`
	Spawns  []Spawn   `json:"spawns"`
	// Hash é o CRC-32 dos bytes do arquivo (campo map_hash do WELCOME).
	Hash uint32 `json:"-"`
}

// Geom devolve as caixas como geom.Map.
func (m *Map) Geom() *geom.Map {
	g := &geom.Map{Boxes: make([]geom.AABB, len(m.Boxes))}
	for i, b := range m.Boxes {
		g.Boxes[i] = b.AABB()
	}
	return g
}

// Encode serializa o mapa de forma determinística.
func Encode(m *Map) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetIndent("", "  ")
	if err := enc.Encode(m); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// Parse lê e valida um mapa.
func Parse(data []byte) (*Map, error) {
	var m Map
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&m); err != nil {
		return nil, err
	}
	m.Hash = crc32.ChecksumIEEE(data)
	if err := m.Validate(); err != nil {
		return nil, err
	}
	return &m, nil
}

// Load lê um mapa do disco.
func Load(path string) (*Map, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	m, err := Parse(data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return m, nil
}

// Validate confere as regras de construção do mapa.
func (m *Map) Validate() error {
	if m.Version != 1 {
		return fmt.Errorf("versão %d", m.Version)
	}
	if len(m.Boxes) == 0 || len(m.Spawns) == 0 {
		return errors.New("mapa sem caixas ou sem posições de reposicionamento")
	}
	names := map[string]bool{}
	for _, b := range m.Boxes {
		if names[b.Name] {
			return fmt.Errorf("caixa %q repetida", b.Name)
		}
		names[b.Name] = true
		for i := 0; i < 3; i++ {
			if !(b.Min[i] < b.Max[i]) {
				return fmt.Errorf("caixa %q degenerada no eixo %d", b.Name, i)
			}
			if math.Abs(b.Min[i]) > MaxCoord || math.Abs(b.Max[i]) > MaxCoord {
				return fmt.Errorf("caixa %q fora de ±%.3f m", b.Name, MaxCoord)
			}
		}
		if b.Min[1] < 0 {
			return fmt.Errorf("caixa %q abaixo do chão", b.Name)
		}
		switch b.Tag {
		case TagWall, TagCover, TagBlock, TagPlatform:
		case TagWalkway:
			if b.Max[1]-b.Min[1] < 0.3-geom.Eps {
				return fmt.Errorf("passarela %q com espessura < 0,3 m", b.Name)
			}
		default:
			return fmt.Errorf("caixa %q com tag %q", b.Name, b.Tag)
		}
	}
	g := m.Geom()
	avatar := geom.Cylinder{R: 0.4, H: 1.8}
	for i, s := range m.Spawns {
		p := s.Vec()
		if g.Overlaps(p, avatar) {
			return fmt.Errorf("posição %d dentro da geometria", i)
		}
		if _, ok := g.Support(p.X, p.Z, p.Y, geom.Eps, avatar.R); !ok {
			return fmt.Errorf("posição %d sem apoio", i)
		}
		for j := 0; j < i; j++ {
			q := m.Spawns[j].Vec()
			if math.Hypot(p.X-q.X, p.Z-q.Z) < 2*avatar.R && math.Abs(p.Y-q.Y) < avatar.H {
				return fmt.Errorf("posições %d e %d sobrepostas", j, i)
			}
		}
	}
	return nil
}
