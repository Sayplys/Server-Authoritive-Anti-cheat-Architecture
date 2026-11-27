# Formato dos logs do servidor — v1

Logs binários gravados pelo servidor a cada execução (decisão D4), lidos pelos oráculos e pela análise **só por esta especificação**. Little-endian; floats em IEEE 754 com os bits preservados (NaN e ±∞ inclusive).

## Arquivos de uma execução

| Arquivo | Conteúdo |
|---|---|
| `server.log.bin` | Registros autoritativos (tipos 1–4) |
| `send.log.bin` | Log de envio: cada datagrama enviado, antes do emulador (tipo 5) |
| `summary.json` | Configuração da execução e contadores finais |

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

O estado do passo é calculado e gravado em `float64` (D2). **Truncamento por rede** (bit 14) = yaw ou pitch limitado num tick com lacuna ou logo após um Comando Nulo; os demais truncamentos são anomalias.

## Tipo 2 — TickTiming (40 B)

Um por tick.

| Offset | Campo | Tipo | Descrição |
|---|---|---|---|
| 0 | `tick` | u32 | |
| 4 | `scheduled_ns` | i64 | Início nominal: `tick · 15.625.000` |
| 12 | `start_ns` | i64 | Início real |
| 20 | `recv_ns` | u32 | Etapa de recepção e desserialização |
| 24 | `sim_ns` | u32 | Buffer de entrada + simulação (segurança) |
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
