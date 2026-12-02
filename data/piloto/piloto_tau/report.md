# Relatório da campanha `piloto_tau`

6 execuções concluídas de 6; 180 s cada, descarte inicial de 10 s; bancada `docker` + `netem`; commit `82b9310`.

## Sonda por perfil

- **P3** (ok): subida: atraso 73.79 ms (nominal 75), σ 14.03 ms (nominal 15), perda 7.00% (nominal 5%) ok; descida: atraso 76.56 ms (nominal 75), σ 19.45 ms (nominal 15), perda 3.23% (nominal 5%) ok; RTT 150.36 ms (nominal 150) ok

## Critérios (regra: todas as execuções ou todos os pares)

| Hipótese | Critério | Carga | Execuções/pares | Falhas | Pior valor | Origem do limite | Resultado |
|---|---|---|---|---|---|---|---|
| H1 | Violações = 0 | 16 (nominal) | 6 | 0 | 0.000 | segurança | atende |
| H1 | FPR = 0 | 16 (nominal) | 6 | 0 | 0.000 | honesto | atende |
| H2a | Vazamentos = 0 | 16 (nominal) | 3 | 0 | 0.000 | segurança | atende |
| H2b | Atraso de exposição a mais, P95 < 50 ms | 16 (nominal) | 3 | 0 | 44.685 | Liu et al. (2022) | atende |
| H3 | C1 P99 do tick ≤ 4,69 ms | 16 (nominal) | 3 | 0 | 0.376 | Randall (2020) | atende |
| H3 | C4 ticks atrasados FoW ≤ global | 16 (nominal) | 3 | 0 | 0.000 | comparativa | atende |
| H4 | C3 banda FoW ≤ global | 16 (nominal) | 3 | 0 | -26.799 | comparativa | atende |
| H4 | C5 diferença P95 ≤ 15,625 ms | 16 (nominal) | 3 | 0 | 0.223 | resolução do sistema | atende |

Na carga nominal (16 agentes): H1 atende; H2a atende; H2b atende; H3 atende; H4 atende.

## Por célula (média · mediana · mín–máx)

| Tratamento | Carga | Perfil | Ataque | N | C1 P99 (ms) | C4 | C3 (kbps) | C5 P95 (ms) | Violações | FP | Vazamentos | Exposição P95 (ms) | Omissão |
|---|---|---|---|---|---|---|---|---|---|---|---|---|---|
| fow | 16 | P3 | — | 3 | 0.362 · 0.366 · 0.345–0.376 | 0 · 0 · 0–0 | 77.8 · 77.9 · 77.3–78.2 | 201.5 · 201.5 · 201.3–201.7 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 40.1 · 39.5 · 36.2–44.7 | 0.0239 · 0.0230 · 0.0226–0.0262 |
| global | 16 | P3 | — | 3 | 0.097 · 0.097 · 0.097–0.097 | 0 · 0 · 0–0 | 104.9 · 105.0 · 104.6–105.2 | 201.4 · 201.4 · 201.1–201.7 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 124337 · 123663 · 121267–128082 | 0.0 · 0.0 · 0.0–0.0 | 0.0000 · 0.0000 · 0.0000–0.0000 |

No tratamento global, "vazamentos" é o controle positivo de A8 (todo oponente é enviado): não é critério.

## Figuras

![C1](figs/c1_tick_p99.svg)

![C3](figs/c3_banda.svg)

![C5](figs/c5_diferenca.svg)

![H2b](figs/h2b_exposicao.svg)

## Exclusões

Nenhuma.

Dados: `metrics.csv` (uma linha por execução) e `pairs.csv` (pares FoW × global).
