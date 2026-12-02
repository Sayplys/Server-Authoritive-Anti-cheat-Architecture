# Relatório da campanha `piloto_pcap`

2 execuções concluídas de 2; 180 s cada, descarte inicial de 10 s; bancada `docker` + `netem`; commit `6c1bd38`.

## Sonda por perfil

- **P2a** (ok): subida: atraso 25.22 ms (nominal 25), σ 5.60 ms (nominal 5), perda 2.00% (nominal 1%) ok; descida: atraso 25.18 ms (nominal 25), σ 4.61 ms (nominal 5), perda 2.04% (nominal 1%) ok; RTT 50.40 ms (nominal 50) ok

## Critérios (regra: todas as execuções ou todos os pares)

| Hipótese | Critério | Carga | Execuções/pares | Falhas | Pior valor | Origem do limite | Resultado |
|---|---|---|---|---|---|---|---|
| H1 | Violações = 0 | 16 (nominal) | 2 | 0 | 0.000 | segurança | atende |
| H1 | FPR = 0 | 16 (nominal) | 2 | 0 | 0.000 | honesto | atende |
| H2a | Vazamentos = 0 | 16 (nominal) | 1 | 0 | 0.000 | segurança | atende |
| H2b | Atraso de exposição a mais, P95 < 50 ms | 16 (nominal) | 1 | 0 | 44.149 | Liu et al. (2022) | atende |
| H3 | C1 P99 do tick ≤ 4,69 ms | 16 (nominal) | 1 | 0 | 0.356 | Randall (2020) | atende |
| H3 | C4 ticks atrasados FoW ≤ global | 16 (nominal) | 1 | 0 | 0.000 | comparativa | atende |
| H4 | C3 banda FoW ≤ global | 16 (nominal) | 1 | 0 | -28.664 | comparativa | atende |
| H4 | C5 diferença P95 ≤ 15,625 ms | 16 (nominal) | 1 | 0 | -1.022 | resolução do sistema | atende |

Na carga nominal (16 agentes): H1 atende; H2a atende; H2b atende; H3 atende; H4 atende.

## Por célula (média · mediana · mín–máx)

| Tratamento | Carga | Perfil | Ataque | N | C1 P99 (ms) | C4 | C3 (kbps) | C5 P95 (ms) | Violações | FP | Vazamentos | Exposição P95 (ms) | Omissão |
|---|---|---|---|---|---|---|---|---|---|---|---|---|---|
| fow | 16 | P2a | — | 1 | 0.356 | 0 | 74.3 | 85.0 | 0 | 0 | 0 | 44.1 | 0.0107 |
| global | 16 | P2a | — | 1 | 0.099 | 0 | 103.0 | 86.1 | 0 | 0 | 111372 | 0.0 | 0.0000 |

No tratamento global, "vazamentos" é o controle positivo de A8 (todo oponente é enviado): não é critério.

## Figuras

![C1](figs/c1_tick_p99.svg)

![C3](figs/c3_banda.svg)

![C5](figs/c5_diferenca.svg)

![H2b](figs/h2b_exposicao.svg)

## Exclusões

Nenhuma.

Dados: `metrics.csv` (uma linha por execução) e `pairs.csv` (pares FoW × global).
