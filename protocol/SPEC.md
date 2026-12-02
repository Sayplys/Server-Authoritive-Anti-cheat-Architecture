# Protocolo de rede — v1

Especificação única do protocolo UDP entre servidor (Go), agentes headless (Go) e cliente Unity (C#). Os oráculos (Python) leem os mesmos pacotes a partir do log de envio e dos PCAPs **só por esta especificação e pelos vetores de teste** de `vectors/`, sem código compartilhado com o servidor (decisão de projeto D9).

Decisões de origem: D1 (UDP próprio), D2 (`float64` na simulação), D3 (binário little-endian, tamanho exato, posição quantizada). Metodologia: `METODOLOGIA.md`, 3.3.2–3.3.5 e 3.3.7.

## 1. Convenções

- Todos os inteiros e floats em **little-endian**; floats em IEEE 754 `float32`.
- Um pacote por datagrama UDP; sem fragmentação, sem retransmissão.
- Todo pacote tem **tamanho exato**: fixo por tipo, ou, no snapshot, derivado dos próprios campos. Qualquer byte a mais ou a menos rejeita o pacote inteiro.
- Ângulos em **graus**. Distâncias em **metros** na simulação; no snapshot, quantizadas.
- `u8`, `u16`, `u32`: inteiros sem sinal; `i16`: inteiro com sinal (complemento de dois).

## 2. Cabeçalho (4 B, em todo pacote)

| Offset | Campo | Tipo | Valor |
|---|---|---|---|
| 0 | `magic` | u16 | `0x5746` (bytes `46 57`, "FW") |
| 2 | `version` | u8 | `1` |
| 3 | `type` | u8 | ver seção 3 |

## 3. Tipos

| `type` | Nome | Sentido | Tamanho |
|---|---|---|---|
| `0x01` | HELLO | cliente → servidor | 8 B |
| `0x02` | WELCOME | servidor → cliente | 18 B |
| `0x03` | CMD | cliente → servidor | 33 B |
| `0x04` | SNAPSHOT | servidor → cliente | 30 B + Σ registros (seção 3.4) |
| `0x05` | BYE | ambos | 5 B |

### 3.1 HELLO (8 B)

| Offset | Campo | Tipo | Descrição |
|---|---|---|---|
| 4 | `client_nonce` | u32 | Escolhido pelo cliente; ecoado no WELCOME |

### 3.2 WELCOME (18 B)

| Offset | Campo | Tipo | Descrição |
|---|---|---|---|
| 4 | `client_nonce` | u32 | Eco do HELLO |
| 8 | `player_id` | u8 | 0–31 |
| 9 | `tick_hz` | u8 | 64 |
| 10 | `map_hash` | u32 | CRC-32 do arquivo de mapa JSON |
| 14 | `server_tick` | u32 | Tick atual do servidor |

### 3.3 CMD — comando `u_k` (33 B)

`u_k = (seq, tick, ack_snapshot, m_x, m_z, yaw, pitch, botões)`. **Não há campo de `dt` nem de posição**: um comando com esses campos a mais (variante `u_k^vuln` dos binários de controle) tem outro tamanho e é rejeitado (A1, A4).

| Offset | Campo | Tipo | Descrição |
|---|---|---|---|
| 4 | `seq` | u32 | Número de sequência do comando, crescente por cliente |
| 8 | `tick` | u32 | Tick do servidor a que o cliente destina o comando |
| 12 | `ack_snapshot` | u32 | Tick do último snapshot recebido (base do delta) |
| 16 | `m_x` | f32 | Eixo de movimento X |
| 20 | `m_z` | f32 | Eixo de movimento Z |
| 24 | `yaw` | f32 | Graus |
| 28 | `pitch` | f32 | Graus |
| 32 | `buttons` | u8 | bit 0 = salto; bit 1 = disparo (processado só com `-combat`, D31); bits 2–7 = 0 |

**Validação na desserialização** (sem estado):

| Regra | Rejeição |
|---|---|
| Tamanho ≠ 33 | `LEN` |
| `m_x`, `m_z`, `yaw` ou `pitch` NaN ou ±∞ | `NONFINITE` (A7) |
| `|m_x| > 1000`, `|m_z| > 1000`, `|yaw| > 3600` ou `|pitch| > 180` | `DOMAIN` (A7) |
| Algum bit 2–7 de `buttons` ligado | `RESERVED` |

Valores **dentro** do domínio não são rejeitados, são tratados na simulação (fora deste documento): `m` normalizado para `‖m‖ ≤ 1` (A2), `yaw` reduzido a [0, 360), `pitch` limitado a [−89, 89], variação angular limitada a `ω_max · Δt` (A9). `seq`, `tick` e `ack_snapshot` são validados com estado, no buffer de entrada (A3, A6).

### 3.4 SNAPSHOT

**Parte fixa (30 B):**

| Offset | Campo | Tipo | Descrição |
|---|---|---|---|
| 4 | `tick` | u32 | Tick do servidor deste snapshot |
| 8 | `base_tick` | u32 | Base do delta; `0` = snapshot completo |
| 12 | `last_seq` | u32 | Último `seq` deste cliente processado pelo servidor |
| 16 | `self.x` | i16 | Posição X, mm |
| 18 | `self.y` | i16 | Posição Y (base do avatar), mm |
| 20 | `self.z` | i16 | Posição Z, mm |
| 22 | `self.vy` | i16 | Velocidade vertical, mm/s |
| 24 | `self.yaw` | u16 | `yaw · 65536 / 360` |
| 26 | `self.pitch` | i16 | Centésimos de grau |
| 28 | `self.flags` | u8 | bit 0 = apoiado no chão; bits 1–7 = 0 |
| 29 | `n` | u8 | Número de registros de entidade, 0–31 |

O estado do próprio jogador vai **sempre**, nos dois tratamentos (por isso o C5 é controle de regressão).

**Registros de entidade** (`n` registros, logo após a parte fixa, com `id` estritamente crescente):

| Campo | Tipo | Presente se | Bytes |
|---|---|---|---|
| `id` | u8 | sempre | 1 |
| `mask` | u8 | sempre | 1 |
| `x, y, z` | 3 × i16 (mm) | `mask` bit 0 (`POS`) | 6 |
| `yaw, pitch` | u16 + i16 | `mask` bit 1 (`ROT`) | 4 |
| `team, state` | 2 × u8 | `mask` bit 2 (`META`) | 2 |
| — | — | `mask` bit 3 (`DESPAWN`) | 0 |

Os campos aparecem nessa ordem. O tamanho de cada registro é `2 + 6·POS + 4·ROT + 2·META`, e o tamanho total do snapshot deve ser exatamente `30 + Σ registros`.

- `POS` e `ROT` são **atributos espaciais**: só vão para entidades nos estados Visível, Exposição por margem ou Exposição por envelope (Tabela 3.2).
- `META` são **metadados públicos** (time, estado vivo/morto): podem ir para qualquer entidade, inclusive oclusa.
- `DESPAWN` remove o estado espacial da entidade no cliente, no mesmo tick em que ela passa a estritamente oclusa ou fora do campo. Pode vir com `META`, nunca com `POS` ou `ROT`.

**Delta (`base_tick ≠ 0`):** cada campo omitido mantém o valor do snapshot `base_tick`; entidade ausente da lista mantém todo o seu estado da base. Snapshot completo (`base_tick = 0`) quando o cliente nunca confirmou um snapshot ou quando `tick − ack_snapshot > 16`.

**Validação na desserialização:**

| Regra | Rejeição |
|---|---|
| Tamanho < 30 ou ≠ `30 + Σ registros` | `LEN` |
| `n > 31` | `DOMAIN` |
| `id` não estritamente crescente | `ORDER` |
| `mask` com bits 4–7, ou `DESPAWN` junto de `POS`/`ROT` | `RESERVED` |
| Bits reservados em `self.flags` | `RESERVED` |

**Quantização:** 1 mm em `i16` limita o mapa a ±32,767 m por eixo, a partir da origem do mapa; o mapa da Fase 2 respeita esse limite. A quantização afeta só o que o cliente recebe; servidor e oráculo de integridade usam `float64`. O efeito sobre o oráculo de confidencialidade é verificado na Fase 4.

**Orçamento (C3):** com 5 entidades visíveis completas, o snapshot tem 30 + 5 × 14 = 100 B (128 B com IP/UDP). A média do C3 é medida pelo log de envio e não pode passar de 80 kbps (156 B por tick); o servidor **não trunca** snapshots para caber.

### 3.5 BYE (5 B)

| Offset | Campo | Tipo | Descrição |
|---|---|---|---|
| 4 | `reason` | u8 | 0 = normal; 1 = fim do ensaio; 2 = erro de protocolo |

## 4. Rejeições comuns a todos os tipos

| Regra | Rejeição |
|---|---|
| Datagrama com menos de 4 B | `LEN` |
| `magic ≠ 0x5746` | `MAGIC` |
| `version ≠ 1` | `VERSION` |
| `type` fora de 0x01–0x05 ou no sentido errado | `TYPE` |
| Tamanho diferente do fixo do tipo | `LEN` |

Toda rejeição gera um contador com o código acima; o pacote não altera o estado.

**Ordem de verificação** (a primeira regra violada define o código):

1. Cabeçalho: tamanho < 4 (`LEN`), `magic` (`MAGIC`), `version` (`VERSION`), `type` e sentido (`TYPE`).
2. Tipos de tamanho fixo: tamanho (`LEN`); no CMD, depois, `NONFINITE`, `DOMAIN` e `RESERVED`, nessa ordem.
3. SNAPSHOT: tamanho < 30 (`LEN`); `self.flags` (`RESERVED`); `n > 31` (`DOMAIN`); depois cada registro em ordem: bytes suficientes para `id` e `mask` (`LEN`), `mask` (`RESERVED`), `id` crescente (`ORDER`), bytes suficientes para os campos (`LEN`); por fim, bytes sobrando (`LEN`).

## 5. Vetores de teste

`vectors/manifest.json` lista cada vetor `vectors/*.bin` com o resultado esperado (`ok` ou o código de rejeição) e os campos decodificados. Gerados por `gen_vectors.py` (`python3 protocol/gen_vectors.py`). Toda implementação (Go, C#, Python) deve passar em todos os vetores.

## 6. `u_k^vuln`: comando dos binários de controle

Formato que **só** o binário de controle (`-tags vulnerable`, `internal/vuln`) aceita, e só com a defesa correspondente desativada. O servidor oficial o rejeita com `LEN`, como qualquer pacote de tamanho diferente de 33 B (A1, A4, A12). Os 33 primeiros bytes são um CMD normal (seção 3.3), validado como tal.

| Tamanho | Campo a mais (offset 33) | Defesa desativada | Efeito no controle |
|---|---|---|---|
| 37 B | `dt` f32 (s) | `passo-fixo` | O passo usa o `dt` do cliente (A1) |
| 45 B | `x`, `y`, `z` 3 × f32 (m) | `posicao` | A posição do jogador vira a do cliente antes do passo (A4) |
| 34 B | `alvo` u8 (id; 255 = nenhum) | `acerto-servidor` | Com `-combat`, o disparo do tick registra o alvo do cliente em vez do line trace (A12, D31) |
