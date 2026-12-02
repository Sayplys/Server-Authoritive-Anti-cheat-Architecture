# Relatório da campanha `campanha_m`

120 execuções concluídas de 120; 180 s cada, descarte inicial de 10 s; bancada `docker` + `netem`; commit `2e5d49f`.

## Sonda por perfil

- **P1** (ok): subida: atraso 9.98 ms (nominal 10), σ 2.00 ms (nominal 2), perda 0.00% (nominal 0%) ok; descida: atraso 9.91 ms (nominal 10), σ 1.83 ms (nominal 2), perda 0.00% (nominal 0%) ok; RTT 19.89 ms (nominal 20) ok
- **P2a** (ok): subida: atraso 25.52 ms (nominal 25), σ 6.08 ms (nominal 5), perda 1.50% (nominal 1%) ok; descida: atraso 25.14 ms (nominal 25), σ 4.62 ms (nominal 5), perda 2.03% (nominal 1%) ok; RTT 50.66 ms (nominal 50) ok
- **P2b** (ok): subida: atraso 25.09 ms (nominal 25), σ 5.48 ms (nominal 5), perda 6.00% (nominal 3%) ok; descida: atraso 25.09 ms (nominal 25), σ 4.52 ms (nominal 5), perda 2.66% (nominal 3%) ok; RTT 50.19 ms (nominal 50) ok
- **P3** (ok): subida: atraso 76.98 ms (nominal 75), σ 21.68 ms (nominal 15), perda 7.50% (nominal 5%) ok; descida: atraso 74.39 ms (nominal 75), σ 14.23 ms (nominal 15), perda 3.24% (nominal 5%) ok; RTT 151.37 ms (nominal 150) ok

## Critérios (regra: todas as execuções ou todos os pares)

| Hipótese | Critério | Carga | Execuções/pares | Falhas | Pior valor | Origem do limite | Resultado |
|---|---|---|---|---|---|---|---|
| H1 | Violações = 0 | 16 (nominal) | 120 | 0 | 0.000 | segurança | atende |
| H1 | FPR = 0 | 16 (nominal) | 120 | 0 | 0.000 | honesto | atende |
| H2a | Vazamentos = 0 | 16 (nominal) | 100 | 0 | 0.000 | segurança | atende |
| H2b | Atraso de exposição a mais, P95 < 50 ms | 16 (nominal) | 100 | 16 | 140.502 | Liu et al. (2022) | **não atende** |
| H3 | C1 P99 do tick ≤ 4,69 ms | 16 (nominal) | 100 | 0 | 0.379 | Randall (2020) | atende |
| H3 | C4 ticks atrasados FoW ≤ global | 16 (nominal) | 100 | 0 | 0.000 | comparativa | atende |
| H4 | C3 banda FoW ≤ global | 16 (nominal) | 100 | 0 | -20.469 | comparativa | atende |
| H4 | C5 diferença P95 ≤ 15,625 ms | 16 (nominal) | 100 | 0 | 3.591 | resolução do sistema | atende |

Na carga nominal (16 agentes): H1 atende; H2a atende; H2b não atende; H3 atende; H4 atende.

## Por célula (média · mediana · mín–máx)

| Tratamento | Carga | Perfil | Ataque | N | C1 P99 (ms) | C4 | C3 (kbps) | C5 P95 (ms) | Violações | FP | Vazamentos | Exposição P95 (ms) | Omissão |
|---|---|---|---|---|---|---|---|---|---|---|---|---|---|
| fow | 16 | P1 | — | 25 | 0.354 · 0.357 · 0.332–0.372 | 0 · 0 · 0–0 | 73.2 · 73.0 · 70.3–75.8 | 50.7 · 50.9 · 47.8–53.4 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 7.7 · 0.0 · 0.0–27.9 | 0.0034 · 0.0032 · 0.0023–0.0058 |
| fow | 16 | P2a | — | 25 | 0.355 · 0.355 · 0.340–0.371 | 0 · 0 · 0–0 | 76.2 · 75.9 · 72.4–80.4 | 85.7 · 85.5 · 82.9–88.5 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 19.4 · 12.6 · 3.7–45.3 | 0.0063 · 0.0050 · 0.0037–0.0128 |
| fow | 16 | P2b | — | 25 | 0.356 · 0.354 · 0.338–0.379 | 0 · 0 · 0–0 | 74.6 · 74.3 · 70.7–78.8 | 87.1 · 87.2 · 85.4–89.7 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 18.8 · 11.9 · 0.0–47.8 | 0.0069 · 0.0056 · 0.0041–0.0147 |
| fow | 16 | P3 | — | 25 | 0.356 · 0.355 · 0.340–0.378 | 0 · 0 · 0–0 | 74.8 · 74.9 · 70.3–80.6 | 201.3 · 201.3 · 200.8–201.7 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 79.3 · 63.5 · 39.1–140.5 | 0.0344 · 0.0246 · 0.0191–0.0597 |
| global | 16 | P1 | — | 5 | 0.093 · 0.093 · 0.092–0.094 | 0 · 0 · 0–0 | 97.4 · 97.5 · 95.3–99.0 | 50.7 · 50.8 · 48.2–53.1 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 115518 · 115521 · 110203–120372 | 0.0 · 0.0 · 0.0–0.0 | 0.0000 · 0.0000 · 0.0000–0.0000 |
| global | 16 | P2a | — | 5 | 0.095 · 0.095 · 0.094–0.095 | 0 · 0 · 0–0 | 102.2 · 102.4 · 101.2–103.5 | 85.8 · 85.4 · 84.2–87.3 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 114741 · 115952 · 111554–118469 | 0.0 · 0.0 · 0.0–0.0 | 0.0000 · 0.0000 · 0.0000–0.0000 |
| global | 16 | P2b | — | 5 | 0.095 · 0.095 · 0.094–0.096 | 0 · 0 · 0–0 | 101.7 · 101.7 · 101.0–102.9 | 87.3 · 87.5 · 85.2–88.6 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 116360 · 116370 · 113189–120626 | 0.0 · 0.0 · 0.0–0.0 | 0.0000 · 0.0000 · 0.0000–0.0000 |
| global | 16 | P3 | — | 5 | 0.095 · 0.095 · 0.094–0.095 | 0 · 0 · 0–0 | 104.7 · 104.4 · 104.0–105.7 | 201.2 · 201.3 · 201.1–201.3 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 124630 · 126737 · 117948–130301 | 0.0 · 0.0 · 0.0–0.0 | 0.0000 · 0.0000 · 0.0000–0.0000 |

No tratamento global, "vazamentos" é o controle positivo de A8 (todo oponente é enviado): não é critério.

## Figuras

![C1](figs/c1_tick_p99.svg)

![C3](figs/c3_banda.svg)

![C5](figs/c5_diferenca.svg)

![H2b](figs/h2b_exposicao.svg)

## Exclusões

Nenhuma.

Dados: `metrics.csv` (uma linha por execução) e `pairs.csv` (pares FoW × global).
