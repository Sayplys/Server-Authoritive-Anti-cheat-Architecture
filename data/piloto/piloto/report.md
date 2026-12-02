# Relatório da campanha `piloto`

64 execuções concluídas de 64; 180 s cada, descarte inicial de 10 s; bancada `docker` + `netem`; commit `06de530`.

## Sonda por perfil

- **P1** (ok): subida: atraso 10.10 ms (nominal 10), σ 2.09 ms (nominal 2), perda 0.00% (nominal 0%) ok; descida: atraso 9.95 ms (nominal 10), σ 1.80 ms (nominal 2), perda 0.00% (nominal 0%) ok; RTT 20.05 ms (nominal 20) ok
- **P2a** (ok): subida: atraso 25.35 ms (nominal 25), σ 6.20 ms (nominal 5), perda 2.00% (nominal 1%) ok; descida: atraso 25.21 ms (nominal 25), σ 4.62 ms (nominal 5), perda 2.04% (nominal 1%) ok; RTT 50.56 ms (nominal 50) ok
- **P2b** (ok): subida: atraso 24.95 ms (nominal 25), σ 5.36 ms (nominal 5), perda 5.50% (nominal 3%) ok; descida: atraso 25.10 ms (nominal 25), σ 4.50 ms (nominal 5), perda 2.65% (nominal 3%) ok; RTT 50.05 ms (nominal 50) ok
- **P3** (ok): subida: atraso 75.69 ms (nominal 75), σ 17.63 ms (nominal 15), perda 7.50% (nominal 5%) ok; descida: atraso 74.36 ms (nominal 75), σ 14.19 ms (nominal 15), perda 3.24% (nominal 5%) ok; RTT 150.05 ms (nominal 150) ok

## Critérios (regra: todas as execuções ou todos os pares)

| Hipótese | Critério | Carga | Execuções/pares | Falhas | Pior valor | Origem do limite | Resultado |
|---|---|---|---|---|---|---|---|
| H1 | Violações = 0 | 16 (nominal) | 46 | 0 | 0.000 | segurança | atende |
| H1 | Violações = 0 | 32 | 12 | 0 | 0.000 | segurança | atende |
| H1 | FPR = 0 | 16 (nominal) | 46 | 0 | 0.000 | honesto | atende |
| H1 | FPR = 0 | 32 | 12 | 0 | 0.000 | honesto | atende |
| H2a | Vazamentos = 0 | 16 (nominal) | 31 | 0 | 0.000 | segurança | atende |
| H2a | Vazamentos = 0 | 32 | 6 | 0 | 0.000 | segurança | atende |
| H2b | Atraso de exposição a mais, P95 < 50 ms | 16 (nominal) | 31 | 5 | 132.657 | Liu et al. (2022) | **não atende** |
| H2b | Atraso de exposição a mais, P95 < 50 ms | 32 | 6 | 3 | 137.659 | Liu et al. (2022) | **não atende** |
| H3 | C1 P99 do tick ≤ 4,69 ms | 16 (nominal) | 31 | 0 | 0.380 | Randall (2020) | atende |
| H3 | C1 P99 do tick ≤ 4,69 ms | 32 | 6 | 0 | 1.286 | Randall (2020) | atende |
| H3 | C4 ticks atrasados FoW ≤ global | 16 (nominal) | 31 | 0 | 0.000 | comparativa | atende |
| H3 | C4 ticks atrasados FoW ≤ global | 32 | 6 | 0 | 0.000 | comparativa | atende |
| H4 | C3 banda FoW ≤ global | 16 (nominal) | 31 | 0 | -21.600 | comparativa | atende |
| H4 | C3 banda FoW ≤ global | 32 | 6 | 0 | -51.919 | comparativa | atende |
| H4 | C5 diferença P95 ≤ 15,625 ms | 16 (nominal) | 31 | 0 | 2.476 | resolução do sistema | atende |
| H4 | C5 diferença P95 ≤ 15,625 ms | 32 | 6 | 0 | 1.078 | resolução do sistema | atende |

Na carga nominal (16 agentes): H1 atende; H2a atende; H2b não atende; H3 atende; H4 atende.

## Por célula (média · mediana · mín–máx)

| Tratamento | Carga | Perfil | Ataque | N | C1 P99 (ms) | C4 | C3 (kbps) | C5 P95 (ms) | Violações | FP | Vazamentos | Exposição P95 (ms) | Omissão |
|---|---|---|---|---|---|---|---|---|---|---|---|---|---|
| fow | 16 | P1 | — | 7 | 0.362 · 0.360 · 0.344–0.380 | 0 · 0 · 0–0 | 73.9 · 73.5 · 70.2–77.4 | 51.4 · 52.1 · 47.8–52.4 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 15.8 · 12.7 · 11.7–27.4 | 0.0040 · 0.0034 · 0.0031–0.0059 |
| fow | 16 | P2a | — | 10 | 0.354 · 0.361 · 0.319–0.374 | 0 · 0 · 0–0 | 74.6 · 74.1 · 70.5–79.9 | 85.8 · 85.7 · 83.4–88.7 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 32.0 · 44.5 · 8.3–46.1 | 0.0095 · 0.0115 · 0.0039–0.0142 |
| fow | 16 | P2b | — | 7 | 0.360 · 0.364 · 0.334–0.378 | 0 · 0 · 0–0 | 74.6 · 74.1 · 71.8–79.6 | 86.8 · 86.0 · 86.0–89.4 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 26.0 · 21.7 · 9.0–45.5 | 0.0087 · 0.0066 · 0.0049–0.0134 |
| fow | 16 | P3 | — | 7 | 0.361 · 0.366 · 0.336–0.372 | 0 · 0 · 0–0 | 74.4 · 73.1 · 72.5–78.3 | 201.3 · 201.3 · 201.0–201.4 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 92.3 · 103.4 · 45.9–132.7 | 0.0414 · 0.0445 · 0.0253–0.0590 |
| fow | 32 | P1 | — | 3 | 1.261 · 1.264 · 1.234–1.286 | 0 · 0 · 0–0 | 118.2 · 118.3 · 117.6–118.8 | 51.3 · 51.0 · 50.2–52.6 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 22.1 · 20.3 · 17.5–28.5 | 0.0061 · 0.0060 · 0.0057–0.0066 |
| fow | 32 | P3 | — | 3 | 1.266 · 1.263 · 1.262–1.272 | 0 · 0 · 0–0 | 118.4 · 118.6 · 117.0–119.6 | 201.6 · 201.6 · 201.5–201.8 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 136.1 · 135.4 · 135.2–137.7 | 0.0608 · 0.0603 · 0.0587–0.0635 |
| global | 16 | P1 | — | 3 | 0.095 · 0.096 · 0.095–0.096 | 0 · 0 · 0–0 | 97.8 · 98.7 · 95.7–99.0 | 50.3 · 51.1 · 47.7–52.0 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 112477 · 113453 · 110130–113848 | 0.0 · 0.0 · 0.0–0.0 | 0.0000 · 0.0000 · 0.0000–0.0000 |
| global | 16 | P2a | — | 6 | 0.096 · 0.096 · 0.095–0.097 | 0 · 0 · 0–0 | 102.5 · 102.5 · 101.6–103.3 | 86.6 · 86.8 · 84.6–87.9 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 122792 · 121306 · 112221–134623 | 0.0 · 0.0 · 0.0–0.0 | 0.0000 · 0.0000 · 0.0000–0.0000 |
| global | 16 | P2b | — | 3 | 0.096 · 0.096 · 0.095–0.096 | 0 · 0 · 0–0 | 102.0 · 102.0 · 101.8–102.2 | 86.5 · 86.7 · 85.7–87.0 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 114911 · 115021 · 112754–116959 | 0.0 · 0.0 · 0.0–0.0 | 0.0000 · 0.0000 · 0.0000–0.0000 |
| global | 16 | P3 | — | 3 | 0.095 · 0.096 · 0.095–0.096 | 0 · 0 · 0–0 | 104.9 · 105.1 · 104.5–105.1 | 201.2 · 201.2 · 201.1–201.3 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 126705 · 124757 · 123683–131675 | 0.0 · 0.0 · 0.0–0.0 | 0.0000 · 0.0000 · 0.0000–0.0000 |
| global | 32 | P1 | — | 3 | 0.208 · 0.208 · 0.206–0.210 | 0 · 0 · 0–0 | 171.6 · 171.0 · 170.2–173.7 | 50.6 · 50.5 · 49.1–52.1 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 459741 · 459416 · 458619–461189 | 0.0 · 0.0 · 0.0–0.0 | 0.0000 · 0.0000 · 0.0000–0.0000 |
| global | 32 | P3 | — | 3 | 0.209 · 0.210 · 0.208–0.210 | 0 · 0 · 0–0 | 187.3 · 186.9 · 186.1–188.7 | 201.5 · 201.5 · 201.4–201.7 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 508994 · 510385 · 503791–512807 | 0.0 · 0.0 · 0.0–0.0 | 0.0000 · 0.0000 · 0.0000–0.0000 |

No tratamento global, "vazamentos" é o controle positivo de A8 (todo oponente é enviado): não é critério.

## Figuras

![C1](figs/c1_tick_p99.svg)

![C3](figs/c3_banda.svg)

![C5](figs/c5_diferenca.svg)

![H2b](figs/h2b_exposicao.svg)

## Exclusões

Nenhuma.

Dados: `metrics.csv` (uma linha por execução) e `pairs.csv` (pares FoW × global).
