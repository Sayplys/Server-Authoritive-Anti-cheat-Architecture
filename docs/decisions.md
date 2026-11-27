# Decisões de projeto

Registro das decisões D1–D9 da Fase 0 do plano de desenvolvimento, fechadas em 27/11/2026 com as recomendações do plano. Metodologia de referência: `METODOLOGIA.md` (pasta `docs/` do TCC); as seções 3.x e Tabelas 3.x seguem a numeração dela.

Uma decisão só muda com nova entrada datada abaixo da original. Depois da tag de congelamento (Fase 7), nenhuma decisão que afete os critérios muda.

| # | Tema | Decisão | Motivo |
|---|---|---|---|
| D1 | Transporte | NGO removido do projeto Unity; UDP próprio, com o protocolo de `protocol/SPEC.md`. | A metodologia define servidor Go e protocolo próprio. O NGO assume servidor Unity e esconde o que precisa ser medido (bytes por cliente, tempo por etapa). |
| D2 | Precisão numérica | `float64` na simulação (Go) e nos oráculos (Python). | Arredondamento em `float32` consumiria as tolerâncias de 1e-4 m e 0,001°. |
| D3 | Formato de wire | Binário little-endian versionado, com tamanho exato por tipo de pacote (o snapshot tem tamanho exato derivado dos próprios campos); `float32` nos eixos de entrada e nos ângulos do comando; posição quantizada a 1 mm no snapshot. | Cabe no orçamento de 128 B de carga por datagrama (C3). Com tamanho exato, um comando com campos a mais (`dt`, posição: A1, A4) falha na desserialização. A quantização é validada contra o oráculo de confidencialidade na Fase 4. |
| D4 | Log autoritativo | Registros binários de tamanho fixo com os bits IEEE 754 preservados, gravados por goroutine separada; conversão para Parquet fora do ensaio. | `encoding/json` falha com NaN e infinito, e A7 exige preservá-los no log. Escrita fora do laço reduz a perturbação do tick. |
| D5 | Máquina de ensaio | Esta máquina: Ryzen 5 9600X, Arch Linux, kernel 7.2.11. Servidor em `--cpuset-cpus=2,3`, boot com `isolcpus=domain,2,3,8,9` e `nohz_full=2,3,8,9`, CPUs 8 e 9 sem carga, governador `performance`, boost desligado, `GOMAXPROCS=2`. Agentes, Unity e captura em 0, 1, 4–7, 10 e 11; máquina dedicada para os agentes se o piloto mostrar saturação. | Validade das medições de tempo (C1, C2, C4); ver `METODOLOGIA.md`, 3.3.6. |
| D6 | Segurança com FoW | Campanha S sempre com FoW ligado. | A8 só faz sentido com o filtro ativo. |
| D7 | Sementes de segurança | A campanha S usa as sementes 1, 2 e 3 (das 1–10 oficiais). | A metodologia fixa N = 3 sem dizer quais. |
| D8 | Linha de base da sensibilidade | Só 10 execuções novas com 3 pontos (FoW, 16 agentes, P2a), pareadas com a célula FoW/16/P2a (10 pontos) da campanha R. | Fecha as 10 execuções da Tabela 3.9 reaproveitando a célula de R. |
| D9 | Estrutura | Monorepo conforme o plano (seção 4), com um único commit e tag por rodada experimental. Um único módulo Go na raiz (`go.mod`), cobrindo `server/` e `tools/`. | Agentes, orquestrador e servidor compartilham o código Go de serialização sem duplicar; os oráculos (Python) continuam sem código compartilhado com o servidor, só com a especificação, o mapa e os vetores de teste. |

## Ajustes ao plano

- **D9:** o plano previa `go mod init` dentro de `server/`. Com o módulo dentro de `server/`, os pacotes `server/internal/...` não poderiam ser importados pelos agentes em `tools/`. O módulo fica na raiz; a regra de independência dos oráculos não muda.

## Decisões posteriores

| # | Data | Tema | Decisão | Motivo |
|---|---|---|---|---|
| D10 | 2026-11-27 | Magnitudes de A2 | `‖m‖` = 1,05; 1,5; 2; 10, espelhando as de A1. Provisória até o piloto. | A metodologia deixava as 4 magnitudes de A2 em aberto. |
| D11 | 2026-11-27 | Pacotes Go compartilhados | Protocolo (`internal/proto`), geometria (`internal/geom`), simulação (`internal/sim`) e mapa (`internal/mapdata`) na raiz do módulo; buffer, laço e logs continuam em `server/internal/`. | Pacotes sob `server/internal/` não podem ser importados por `tools/`; os agentes precisam do mesmo codificador. |
| D12 | 2026-11-27 | Agendamento do tick | O laço dorme até 1,5 ms antes do início nominal e termina em espera ativa. Mede o atraso de início em cada tick (log tipo 2). | Com só o timer do Go, o início atrasava 260 µs na mediana e 750 µs no P99; com a espera ativa, 0,3 µs e 6 µs. A espera ocupa o núcleo do servidor, já reservado pela D5. |
| D13 | 2026-11-27 | Critérios de sucesso | Critérios revisados (`METODOLOGIA.md`, 3.6.0): C1 ≤ 4,69 ms (Randall, 2020: Δt × 0,9 ÷ 3); C3 e C4 comparativos (FoW ≤ global); C5 ≤ 1 tick; H2 dividida em H2a (vazamentos = 0) e H2b (atraso de exposição a mais, P95 < 50 ms, Liu et al., 2022); C2, omissão, kbps e DP do tick só relatados; regra "todas as execuções"; N = 10 sem expansão. Sem mudança de código: os logs já registram o necessário. | Os limites anteriores eram escolhas do autor sem sustentação; cada limite agora vem de propriedade de segurança, comparação com a linha de base ou literatura. |
