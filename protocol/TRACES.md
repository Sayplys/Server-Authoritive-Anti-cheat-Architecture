# Formato dos traços — v1

Um traço é a sequência de comandos de todos os agentes de uma execução, gerada offline por `tools/tracegen` para uma combinação (mapa, carga, semente) e reproduzida pelos agentes sem reagir aos snapshots (`METODOLOGIA.md`, 3.1.4). Mesma semente → mesmo arquivo, byte a byte. Little-endian.

## Convenções

- O tick `t` do traço é o tick do servidor: o agente envia o comando de `t` com `seq = t` e `tick = t`. O servidor só começa a contar ticks quando todos os agentes entraram.
- Rodadas de `round_ticks` ticks; no primeiro tick de cada rodada as posições voltam às do traço.
- Os comandos já estão arredondados para `float32`, como no protocolo; a posição esperada vem da simulação offline com esses mesmos valores. Sem perda nem Comando Nulo, o servidor reproduz a posição esperada.

## Cabeçalho (32 B)

| Offset | Campo | Tipo | Descrição |
|---|---|---|---|
| 0 | `magic` | 4 B | `"FWTR"` |
| 4 | `version` | u16 | 1 |
| 6 | `agents` | u16 | Número de agentes (1–32) |
| 8 | `ticks` | u32 | Ticks do traço (11.520 = 180 s) |
| 12 | `round_ticks` | u32 | 1.920 (30 s) |
| 16 | `seed` | u64 | Semente da geração |
| 24 | `map_hash` | u32 | CRC-32 do mapa (igual ao WELCOME) |
| 28 | `flags` | u32 | bit 0 = sem salto (mapa plano) |

## Posições de início (32 B por agente por rodada)

`rounds = ceil(ticks / round_ticks)` blocos de `agents` registros: `x, y, z, yaw` em `f64`. O agente `a` é o jogador de id `a` (time `a mod 2`).

## Comandos (29 B por agente por tick)

`ticks` blocos de `agents` registros, na ordem dos ticks `1..ticks`:

| Offset | Campo | Tipo | Descrição |
|---|---|---|---|
| 0 | `m_x`, `m_z` | 2 × f32 | Movimento no referencial do yaw |
| 8 | `yaw`, `pitch` | 2 × f32 | Graus |
| 16 | `buttons` | u8 | bit 0 = salto; bit 1 = disparo |
| 17 | `x`, `y`, `z` | 3 × f32 | Posição esperada depois do passo (m) |

## Divergência de Trajetória

Para cada `seq` aplicado pelo servidor (log tipo 1), a divergência é a distância entre a posição do log e a posição esperada do traço no tick `seq`. É relatada por condição como contador de controle.
