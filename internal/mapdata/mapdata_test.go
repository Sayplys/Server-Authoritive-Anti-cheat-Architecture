package mapdata

import (
	"bytes"
	"os"
	"strings"
	"testing"
)

func TestRepositoryMaps(t *testing.T) {
	for _, f := range []string{"../../maps/arena.json", "../../maps/arena_flat.json"} {
		m, err := Load(f)
		if err != nil {
			t.Fatal(err)
		}
		if len(m.Spawns) != 32 {
			t.Errorf("%s: %d posições, esperado 32", f, len(m.Spawns))
		}
		// Reserializar dá os mesmos bytes: o arquivo é a forma canônica.
		raw, _ := os.ReadFile(f)
		again, err := Encode(m)
		if err != nil || !bytes.Equal(raw, again) {
			t.Errorf("%s: reserialização difere", f)
		}
		for i, s := range m.Spawns {
			if s.Team != i%2 {
				t.Errorf("%s: posição %d do time %d", f, i, s.Team)
			}
		}
	}
}

func TestFlatHasNoClimbable(t *testing.T) {
	m, err := Load("../../maps/arena_flat.json")
	if err != nil {
		t.Fatal(err)
	}
	for _, b := range m.Boxes {
		if b.Tag == TagBlock || b.Tag == TagPlatform || b.Tag == TagWalkway {
			t.Errorf("variante plana com %s %q", b.Tag, b.Name)
		}
	}
}

func TestValidateRejects(t *testing.T) {
	base := `{"name":"t","version":1,"flat":false,"levels":[0],
	"boxes":[%s],"spawns":[{"team":0,"pos":[0,0,0],"yaw":0}]}`
	cases := map[string]string{
		"degenerada":     `{"name":"a","tag":"wall","min":[1,0,1],"max":[1,2,2]}`,
		"fora do limite": `{"name":"a","tag":"wall","min":[30,0,1],"max":[33,2,2]}`,
		"passarela fina": `{"name":"a","tag":"walkway","min":[3,2,3],"max":[4,2.1,4]}`,
		"tag":            `{"name":"a","tag":"lava","min":[3,0,3],"max":[4,1,4]}`,
		"início dentro":  `{"name":"a","tag":"wall","min":[-1,0,-1],"max":[1,2,1]}`,
	}
	for name, box := range cases {
		if _, err := Parse([]byte(strings.Replace(base, "%s", box, 1))); err == nil {
			t.Errorf("%s: deveria ser rejeitado", name)
		}
	}
}
