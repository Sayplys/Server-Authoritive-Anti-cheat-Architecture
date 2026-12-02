// Package vuln lista as defesas que o binário de controle pode desativar,
// uma de cada vez, para os controles positivos (METODOLOGIA.md, 3.4.4,
// Tabela 3.4).
//
// No binário oficial (sem a build tag "vulnerable") Enabled é a constante
// false e Off devolve sempre false: o compilador elimina todo código
// guardado por "if vuln.Enabled && vuln.Off(...)", e o modo vulnerável não
// existe no executável. O binário de controle é gerado com
//
//	go build -tags vulnerable -o bin/server_controle ./server/cmd/server
package vuln

// Defense identifica uma defesa do servidor.
type Defense uint8

const (
	FixedStep   Defense = iota // A1: passo fixo; aceita dt do cliente (u_k^vuln de 37 B)
	Position                   // A4: posição do cliente ignorada; aceita posição (u_k^vuln de 45 B)
	Normalize                  // A2: normalização ‖m‖ ≤ 1
	CmdLimit                   // A3: um comando por tick e Drop-Tail no buffer
	Collision                  // A5: resolução de colisão
	SeqCheck                   // A6: seq estritamente crescente
	Sanitize                   // A7: rejeição de valores não finitos e fora do domínio
	AngLimit                   // A9: limite angular ω_max·Δt
	JumpSupport                // A10: impulso vertical só com apoio
	Cadence                    // A11: no máximo um disparo a cada IntervalTicks (D31)
	HitCheck                   // A12: acerto pelo line trace; aceita o alvo do cliente (u_k^vuln de 34 B)
	count
)

// Names são os nomes aceitos por -disable, na ordem das constantes.
var Names = [count]string{
	"passo-fixo", "posicao", "normalizacao", "limite-comandos", "colisao",
	"sequencia", "sanitizacao", "limite-angular", "apoio-salto",
	"cadencia", "acerto-servidor",
}
