# Relatório da campanha `piloto_confirmacao`

9 execuções concluídas de 9; 180 s cada, descarte inicial de 10 s; bancada `docker` + `netem`; commit `6c1bd38`.

## Sonda por perfil

- **P3** (ok): subida: atraso 74.04 ms (nominal 75), σ 14.08 ms (nominal 15), perda 7.00% (nominal 5%) ok; descida: atraso 76.64 ms (nominal 75), σ 19.46 ms (nominal 15), perda 3.23% (nominal 5%) ok; RTT 150.68 ms (nominal 150) ok

## Critérios (regra: todas as execuções ou todos os pares)

| Hipótese | Critério | Carga | Execuções/pares | Falhas | Pior valor | Origem do limite | Resultado |
|---|---|---|---|---|---|---|---|
| H1 | Violações = 0 | 16 (nominal) | 9 | 0 | 0.000 | segurança | atende |
| H1 | FPR = 0 | 16 (nominal) | 9 | 0 | 0.000 | honesto | atende |
| H2a | Vazamentos = 0 | 16 (nominal) | 6 | 0 | 0.000 | segurança | atende |
| H2b | Atraso de exposição a mais, P95 < 50 ms | 16 (nominal) | 6 | 0 | 49.504 | Liu et al. (2022) | atende |
| H3 | C1 P99 do tick ≤ 4,69 ms | 16 (nominal) | 6 | 0 | 0.385 | Randall (2020) | atende |
| H3 | C4 ticks atrasados FoW ≤ global | 16 (nominal) | 6 | 0 | 0.000 | comparativa | atende |
| H4 | C3 banda FoW ≤ global | 16 (nominal) | 6 | 0 | -25.643 | comparativa | atende |
| H4 | C5 diferença P95 ≤ 15,625 ms | 16 (nominal) | 6 | 0 | 0.523 | resolução do sistema | atende |

Na carga nominal (16 agentes): H1 atende; H2a atende; H2b atende; H3 atende; H4 atende.

## Por célula (média · mediana · mín–máx)

| Tratamento | Carga | Perfil | Ataque | N | C1 P99 (ms) | C4 | C3 (kbps) | C5 P95 (ms) | Violações | FP | Vazamentos | Exposição P95 (ms) | Omissão |
|---|---|---|---|---|---|---|---|---|---|---|---|---|---|
| fow | 16 | P3 | — | 6 | 0.369 · 0.376 · 0.347–0.385 | 0 · 0 · 0–0 | 77.7 · 77.7 · 75.6–79.2 | 201.6 · 201.6 · 201.2–201.8 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 45.5 · 46.0 · 40.0–49.5 | 0.0255 · 0.0254 · 0.0231–0.0286 |
| global | 16 | P3 | — | 3 | 0.096 · 0.096 · 0.095–0.098 | 0 · 0 · 0–0 | 105.2 · 105.1 · 104.9–105.6 | 201.3 · 201.5 · 200.9–201.6 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 126313 · 124058 · 123017–131865 | 0.0 · 0.0 · 0.0–0.0 | 0.0000 · 0.0000 · 0.0000–0.0000 |

No tratamento global, "vazamentos" é o controle positivo de A8 (todo oponente é enviado): não é critério.

## Figuras

![C1](figs/c1_tick_p99.svg)

![C3](figs/c3_banda.svg)

![C5](figs/c5_diferenca.svg)

![H2b](figs/h2b_exposicao.svg)

## Exclusões

Nenhuma.

Dados: `metrics.csv` (uma linha por execução) e `pairs.csv` (pares FoW × global).
