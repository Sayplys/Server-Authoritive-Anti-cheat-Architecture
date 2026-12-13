# Relatório da campanha `suplementar_revisao`

40 execuções concluídas de 40; 180 s cada, descarte inicial de 10 s; bancada `docker` + `netem`; commit `697e10f`.

## Sonda por perfil

- **P2a** (ok): subida: atraso 25.07 ms (nominal 25), σ 4.95 ms (nominal 5), perda 2.00% (nominal 1%) ok; descida: atraso 25.46 ms (nominal 25), σ 5.48 ms (nominal 5), perda 2.04% (nominal 1%) ok; RTT 50.53 ms (nominal 50) ok
- **P2r** (ok): subida: atraso 25.07 ms (nominal 25), σ 5.33 ms (nominal 5), perda 35.00% (nominal 3%) ok; descida: atraso 25.43 ms (nominal 25), σ 4.44 ms (nominal 5), perda 0.00% (nominal 3%) ok; RTT 50.50 ms (nominal 50) ok

## Critérios (regra: todas as execuções ou todos os pares)

| Hipótese | Critério | Carga | Execuções/pares | Falhas | Pior valor | Origem do limite | Resultado |
|---|---|---|---|---|---|---|---|
| H1 | Violações = 0 | 16 (nominal) | 40 | 0 | 0.000 | segurança | atende |
| H1 | FPR = 0 | 16 (nominal) | 40 | 0 | 0.000 | honesto | atende |
| H2a | Vazamentos = 0 | 16 (nominal) | 10 | 0 | 0.000 | segurança | atende |
| H2b | Atraso de exposição a mais, P95 < 50 ms | 16 (nominal) | 10 | 0 | 48.551 | Liu et al. (2022) | atende |
| H3 | C1 P99 do tick ≤ 4,69 ms | 16 (nominal) | 10 | 0 | 0.366 | Randall (2020) | atende |
| H3 | C4 ticks atrasados FoW ≤ global | 16 (nominal) | 10 | 0 | 0.000 | comparativa | atende |
| H4 | C3 banda FoW ≤ global | 16 (nominal) | 10 | 0 | -29.589 | comparativa | atende |
| H4 | C5 diferença P95 ≤ 15,625 ms | 16 (nominal) | 10 | 0 | 1.143 | resolução do sistema | atende |

Na carga nominal (16 agentes): H1 atende; H2a atende; H2b atende; H3 atende; H4 atende.

## Por célula (média · mediana · mín–máx)

| Tratamento | Carga | Perfil | Ataque | N | C1 P99 (ms) | C4 | C3 (kbps) | C5 P95 (ms) | Violações | FP | Vazamentos | Exposição P95 (ms) | Omissão |
|---|---|---|---|---|---|---|---|---|---|---|---|---|---|
| fow | 16 | P2r | — | 10 | 0.349 · 0.347 · 0.330–0.366 | 0 · 0 · 0–0 | 72.2 · 72.3 · 70.5–73.6 | 89.8 · 89.5 · 86.8–92.4 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 46.6 · 47.2 · 43.7–48.6 | 0.0139 · 0.0140 · 0.0119–0.0156 |
| fow3e | 16 | P2a | — | 10 | 0.292 · 0.290 · 0.277–0.311 | 0 · 0 · 0–0 | 73.8 · 73.7 · 73.0–74.8 | 85.8 · 86.5 · 82.7–88.3 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 3 · 2 · 0–10 | 44.5 · 44.6 · 43.1–45.8 | 0.0118 · 0.0116 · 0.0112–0.0133 |
| fowne | 16 | P2a | — | 10 | 0.183 · 0.183 · 0.176–0.191 | 0 · 0 · 0–0 | 73.0 · 72.9 · 72.2–74.0 | 85.8 · 85.9 · 82.9–88.8 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 71.2 · 71.1 · 69.4–74.3 | 0.0314 · 0.0312 · 0.0294–0.0336 |
| global | 16 | P2r | — | 10 | 0.096 · 0.096 · 0.094–0.097 | 0 · 0 · 0–0 | 102.5 · 102.7 · 101.1–103.7 | 90.6 · 90.8 · 87.6–92.8 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 118151 · 119206 · 113240–123654 | 0.0 · 0.0 · 0.0–0.0 | 0.0000 · 0.0000 · 0.0000–0.0000 |

No tratamento global, "vazamentos" é o controle positivo de A8 (todo oponente é enviado): não é critério.

## Figuras

![C1](figs/c1_tick_p99.svg)

![C3](figs/c3_banda.svg)

![C5](figs/c5_diferenca.svg)

![H2b](figs/h2b_exposicao.svg)

## Exclusões

Nenhuma.

Dados: `metrics.csv` (uma linha por execução) e `pairs.csv` (pares FoW × global).
