//go:build vulnerable

package vuln

import (
	"fmt"
	"strings"
)

// Enabled é true no binário de controle.
const Enabled = true

// marker identifica o binário de controle; o teste de build verifica que ele
// não aparece no binário oficial.
const marker = "FPSAC-BINARIO-DE-CONTROLE-VULNERAVEL"

var disabled [count]bool

// Off indica se a defesa d foi desativada.
func Off(d Defense) bool { return disabled[d] }

// Disable desativa as defesas da lista separada por vírgulas.
func Disable(list string) error {
	for _, name := range strings.Split(list, ",") {
		name = strings.TrimSpace(name)
		if name == "" {
			continue
		}
		found := false
		for i, n := range Names {
			if n == name {
				disabled[i], found = true, true
			}
		}
		if !found {
			return fmt.Errorf("defesa %q desconhecida (válidas: %s)", name, strings.Join(Names[:], ", "))
		}
	}
	return nil
}

// Disabled devolve os nomes das defesas desativadas.
func Disabled() []string {
	var out []string
	for i, d := range disabled {
		if d {
			out = append(out, Names[i])
		}
	}
	return out
}

// Banner é o aviso impresso na partida do binário de controle.
func Banner() string {
	return marker + ": defesas desativadas = [" + strings.Join(Disabled(), ", ") + "]"
}
