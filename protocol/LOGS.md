# Formato dos logs do servidor — v1

Logs binários gravados pelo servidor a cada execução (decisão D4), lidos pelos oráculos e pela análise **só por esta especificação**. Little-endian; floats em IEEE 754 com os bits preservados (NaN e ±∞ inclusive).

## Arquivos de uma execução

| Arquivo | Conteúdo |
|---|---|
| `server.log.bin` | Registros autoritativos (tipos 1–4; tipo 6 no modo FoW; tipos 7 e 8 com `-combat`) |
| `send.log.bin` | Log de envio: cada datagrama enviado, antes do emulador (tipo 5) |
| `summary.json` | Configuração da execução e contadores finais; no binário de controle, `disabled_defenses` lista as defesas desativadas; no modo FoW, `fow` traz FOV, θ_m, τ, pontos, raios lançados e pares por estado; com `-sentinel`, `sentinel_ids`; com `-combat` (D31), `combat` traz o intervalo da cadência em ticks e os totais de disparos, acertos em oponente e ticks com o botão de disparo dentro do intervalo (`fire_held`); por jogador, snapshots completos e delta, bytes de carga e, com `-combat`, `shots`, `hits` e `fire_held` |

Os dois `.bin` começam com um cabeçalho de 8 B: `"FWLG"` (4 B), versão `u16` = 1, reservado `u16` = 0.

## Enquadramento

Cada registro: `kind u8`, `len u16` (bytes do corpo), corpo de `len` bytes. Cada tipo tem corpo de tamanho fixo, exceto o tipo 5.

Tempos em nanossegundos de relógio monotônico desde o início da execução (`t0`).

## Tipo 1 — PlayerTick (79 B)

Um por jogador por tick, depois da simulação.

| Offset | Campo | Tipo | Descrição |
|---|---|---|---|
| 0 | `tick` | u32 | |
| 4 | `player` | u8 | |
| 5 | `flags` | u16 | bits abaixo |
| 7 | `seq` | u32 | `seq` aplicado; 0 se Comando Nulo |
| 11 | `m_x`, `m_z`, `yaw`, `pitch` | 4 × f32 | Comando aplicado, como recebido |
| 27 | `buttons` | u8 | |
| 28 | `x`, `y`, `z` | 3 × f64 | Posição depois do passo (m) |
| 52 | `vy` | f64 | Velocidade vertical (m/s) |
| 60 | `yaw` | f64 | Ângulo aplicado (graus) |
| 68 | `pitch` | f64 | Ângulo aplicado (graus) |
| 76 | `round` | u16 | Rodada |
| 78 | `reserved` | u8 | 0 |

Bits de `flags`: 0 Comando Nulo · 1 lacuna de `seq` · 2 tick anterior foi Nulo · 3 `m` normalizado · 4 yaw limitado · 5 pitch limitado · 6 pitch fora de ±89 · 7 saltou · 8 salto sem apoio · 9 bloqueio em X · 10 bloqueio em Z · 11 pousou · 12 bateu no teto · 13 apoiado depois do passo · 14 truncamento por rede · 15 início de rodada (reposicionado).

No servidor oficial há no máximo um registro por jogador por tick (Invariante 4). O binário de controle com `limite-comandos` desativado (A3) grava um registro por comando aplicado, todos com o mesmo `tick`.

O estado do passo é calculado e gravado em `float64` (D2). **Truncamento por rede** (bit 14) = yaw ou pitch limitado num tick com lacuna ou logo após um Comando Nulo, ou em ticks seguidos a um truncamento por rede enquanto o ângulo ainda não alcançou o pedido (cascata da mesma perda); os demais truncamentos são anomalias.

## Tipo 2 — TickTiming (40 B)

Um por tick.

| Offset | Campo | Tipo | Descrição |
|---|---|---|---|
| 0 | `tick` | u32 | |
| 4 | `scheduled_ns` | i64 | Início nominal: `tick · 15.625.000` |
| 12 | `start_ns` | i64 | Início real |
| 20 | `recv_ns` | u32 | Etapa de recepção e desserialização |
| 24 | `sim_ns` | u32 | Buffer de entrada + simulação (segurança); com `-combat`, inclui os disparos (tipo 8) |
| 28 | `fow_ns` | u32 | Filtro de visibilidade (0 no modo global) |
| 32 | `send_ns` | u32 | Montagem, serialização e envio dos snapshots |
| 36 | `flags` | u32 | bit 0 = tick atrasado (C4) |

Tick atrasado: duração total > 15,625 ms, ou início real depois do início nominal do tick seguinte.

## Tipo 3 — Reject (12 B)

Um por datagrama rejeitado na desserialização.

| Offset | Campo | Tipo | Descrição |
|---|---|---|---|
| 0 | `tick` | u32 | |
| 4 | `player` | u8 | 255 se o remetente não tem sessão |
| 5 | `code` | u8 | Código de `SPEC.md`, seção 4 (1 = LEN … 8 = RESERVED) |
| 6 | `size` | u16 | Tamanho do datagrama |
| 8 | `type` | u8 | Byte de tipo do cabeçalho, 0 se < 4 B |
| 9 | `reserved` | 3 B | 0 |

## Tipo 4 — Push (22 B)

Um por comando desserializado, com o resultado no buffer.

| Offset | Campo | Tipo | Descrição |
|---|---|---|---|
| 0 | `tick` | u32 | Tick em que chegou |
| 4 | `player` | u8 | |
| 5 | `result` | u8 | 0 aceito · 1 tardio · 2 duplicado · 3 overflow · 4 rodada anterior |
| 6 | `seq` | u32 | |
| 10 | `cmd_tick` | u32 | Campo `tick` do comando |
| 14 | `recv_ns` | i64 | Instante de recepção |

## Tipo 5 — Send (variável)

Um por datagrama enviado, gravado no momento da chamada de envio.

| Offset | Campo | Tipo | Descrição |
|---|---|---|---|
| 0 | `tick` | u32 | |
| 4 | `player` | u8 | Destinatário |
| 5 | `send_ns` | i64 | |
| 13 | `datagram` | `len − 13` B | Bytes exatos enviados (cabeçalho do protocolo incluído; sem IP/UDP) |

A banda do C3 é `Σ (len − 13 + 28) · 8` por cliente e por segundo.

## Tipo 6 — Visibility (6 + n B, modo FoW)

Um por observador por tick, depois do filtro de visibilidade.

| Offset | Campo | Tipo | Descrição |
|---|---|---|---|
| 0 | `tick` | u32 | |
| 4 | `observer` | u8 | |
| 5 | `n` | u8 | Número de ids (máximo de jogadores) |
| 6 | `state[n]` | n × u8 | Estado de cada id para o observador |

Estados (Tabela 3.2): 0 Visível · 1 Exposição por margem · 2 Exposição por envelope · 3 Estritamente ocluso · 4 Fora do campo · 5 Aliado (sempre enviado, sem consulta) · 255 o próprio observador ou id sem jogador. Os estados 0, 1, 2 e 5 recebem `POS` e `ROT`; 3 e 4 só `META` e, na transição, `DESPAWN`. O oráculo de confidencialidade confere esta coerência contra o log de envio.

## Tipo 7 — Shot (16 B, com `-combat`)

Um por disparo registrado, depois da simulação de todos os jogadores no tick (D31). O jogador dispara se algum comando aplicado no tick tem o bit 1 de `buttons` e se passaram pelo menos `interval_ticks` (7 a 600 disparos/min) desde o disparo anterior dele. O resultado é o line trace do olho (`y + 1,6`) na direção do yaw e do pitch aplicados (tipo 1 do mesmo tick; yaw 0 = +Z, 90 = +X, pitch positivo para cima) contra os cilindros dos outros jogadores no mesmo tick: o primeiro atingido, de qualquer time, recebe o tiro, e uma caixa antes dele o bloqueia. Sem compensação de latência e sem dano.

| Offset | Campo | Tipo | Descrição |
|---|---|---|---|
| 0 | `tick` | u32 | |
| 4 | `shooter` | u8 | |
| 5 | `target` | u8 | Jogador atingido; 255 = nenhum |
| 6 | `flags` | u8 | bit 0 = alvo enviado pelo cliente (binário de controle, `acerto-servidor` desativado, A12) · bit 1 = alvo do time do atirador |
| 7 | `reserved` | u8 | 0 |
| 8 | `dist` | f64 | Distância do olho à entrada no cilindro (m); +∞ sem alvo; NaN com o bit 0 |

O oráculo de integridade refaz o line trace pelo tipo 1 e audita as invariantes 8 (cadência) e 9 (resultado).

## Tipo 8 — Combat (12 B, com `-combat`)

Um por tick: o tempo da etapa de combate, já contado em `sim_ns` do tipo 2 (e, portanto, no C1).

| Offset | Campo | Tipo | Descrição |
|---|---|---|---|
| 0 | `tick` | u32 | |
| 4 | `combat_ns` | u32 | Duração da etapa de combate |
| 8 | `shots` | u16 | Disparos registrados no tick |
| 10 | `reserved` | u16 | 0 |

---

# Log dos agentes — v1

Gravado por `tools/agents` em `agents.log.bin` (mesmo cabeçalho `"FWLG"` e mesmo enquadramento `kind u8, len u16, corpo`). Tempos em nanossegundos de relógio monotônico desde o início do processo de agentes (relógio próprio, sem relação com o do servidor).

## Tipo 10 — Arrival (83 B)

Um por snapshot recebido.

| Offset | Campo | Tipo | Descrição |
|---|---|---|---|
| 0 | `agent` | u8 | Id do jogador |
| 1 | `recv_ns` | i64 | Instante de chegada |
| 9 | `tick` | u32 | Tick do snapshot |
| 13 | `last_seq` | u32 | Último `seq` do agente aplicado pelo servidor |
| 17 | `size` | u16 | Tamanho do datagrama |
| 19 | `pred_x`, `pred_y`, `pred_z` | 3 × f64 | Pose prevista (self-prediction) na chegada: estado do snapshot mais os comandos não confirmados |
| 43 | `pred_yaw`, `pred_pitch` | 2 × f64 | Graus |
| 59 | `auth_x`, `auth_y`, `auth_z` | 3 × f64 | Estado próprio do snapshot (desquantizado) |

A pose prevista é a "pose exibida" do cliente headless (`METODOLOGIA.md`, 3.4.1), usada pelo oráculo de confidencialidade para a omissão e o atraso de exposição.

## Tipo 11 — Ack (21 B)

Um por comando confirmado: a latência de resposta (C5) é `ack_ns − send_ns`.

| Offset | Campo | Tipo | Descrição |
|---|---|---|---|
| 0 | `agent` | u8 | |
| 1 | `seq` | u32 | |
| 5 | `send_ns` | i64 | Envio do comando |
| 13 | `ack_ns` | i64 | Chegada do primeiro snapshot com `last_seq ≥ seq` |

## Tipo 12 — SendTick (20 B)

Um por tick do agendador de envio (todos os agentes enviam no mesmo tick).

| Offset | Campo | Tipo | Descrição |
|---|---|---|---|
| 0 | `tick` | u32 | Tick do traço enviado |
| 4 | `scheduled_ns` | i64 | Instante nominal |
| 12 | `start_ns` | i64 | Instante real do primeiro envio |

`agents.json` traz, por agente, `delta_without_base` (deltas cuja base o agente não tinha; sem rede emulada, deve ser 0). Com um ataque injetado (`-attack`, A1–A12), traz `"attack": {"id", "mag", "player"}` (A8: também `esp_known_enemies_mean`, a média de oponentes com posição recebida por snapshot); o atacante usa seq próprios (A3 envia vários por tick) e reenvia pacotes sem seq novo (A6).

Controle do gerador de carga: o P99 do intervalo entre `start_ns` consecutivos acima de 15,625 + 1 ms invalida a execução.

---

# Logs do cliente Unity — v1

Gravados em `-fpsac-log` (ou no campo `logDir` do Inspector).

- `unity.log.bin`: mesmo cabeçalho e mesmos tipos 10, 11 e 12 do log dos agentes, com o id do jogador do Unity. A análise dos agentes serve para ele sem mudança (`analysis/unity_run.py` resume).
- `unity_latency.csv`: uma linha por comando, `seq, t_input_s, t_display_s, latency_ms, frame`, depois de uma linha de comentário com o modo (replay ou ao vivo), a taxa de quadros alvo e a versão do Unity. `t_input_s` é a amostragem da entrada (em replay, o envio do comando, convertido para o relógio do Unity); `t_display_s` é o fim do primeiro quadro cuja pose prevista inclui o comando. Os dois em `Time.realtimeSinceStartupAsDouble`. Latência descritiva (METODOLOGIA.md, 3.5.5).
