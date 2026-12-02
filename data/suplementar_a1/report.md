# Relatório da campanha `suplementar_a1`

24 execuções concluídas de 24; 180 s cada, descarte inicial de 10 s; bancada `docker` + `netem`; commit `ad3ce7d`.

## Sonda por perfil

- **P1** (ok): subida: atraso 9.95 ms (nominal 10), σ 2.02 ms (nominal 2), perda 0.00% (nominal 0%) ok; descida: atraso 10.02 ms (nominal 10), σ 2.08 ms (nominal 2), perda 0.00% (nominal 0%) ok; RTT 19.97 ms (nominal 20) ok
- **P3** (ok): subida: atraso 77.17 ms (nominal 75), σ 20.80 ms (nominal 15), perda 7.50% (nominal 5%) ok; descida: atraso 74.39 ms (nominal 75), σ 14.20 ms (nominal 15), perda 3.24% (nominal 5%) ok; RTT 151.56 ms (nominal 150) ok

## Critérios (regra: todas as execuções ou todos os pares)

| Hipótese | Critério | Carga | Execuções/pares | Falhas | Pior valor | Origem do limite | Resultado |
|---|---|---|---|---|---|---|---|
| H1 | Violações = 0 | 16 (nominal) | 24 | 0 | 0.000 | segurança | atende |
| H1 | FPR = 0 | 16 (nominal) | 24 | 0 | 0.000 | honesto | atende |
| H2a | Vazamentos = 0 | 16 (nominal) | 24 | 0 | 0.000 | segurança | atende |
| H3 | C1 P99 do tick ≤ 4,69 ms | 16 (nominal) | 24 | 0 | 0.397 | Randall (2020) | atende |

Na carga nominal (16 agentes): H1 atende; H2a atende; H3 atende.

## Por célula (média · mediana · mín–máx)

| Tratamento | Carga | Perfil | Ataque | N | C1 P99 (ms) | C4 | C3 (kbps) | C5 P95 (ms) | Violações | FP | Vazamentos | Exposição P95 (ms) | Omissão |
|---|---|---|---|---|---|---|---|---|---|---|---|---|---|
| fow | 16 | P1 | A1×1.05 | 3 | 0.369 · 0.361 · 0.358–0.388 | 0 · 0 · 0–0 | 71.1 · 71.2 · 70.0–72.3 | 51.1 · 51.8 · 48.9–52.7 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 24.6 · 28.2 · 16.3–29.2 | 0.0563 · 0.0591 · 0.0493–0.0605 |
| fow | 16 | P1 | A1×1.5 | 3 | 0.378 · 0.372 · 0.370–0.392 | 0 · 0 · 0–0 | 70.5 · 69.9 · 69.4–72.2 | 49.6 · 48.8 · 47.6–52.5 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 20.4 · 16.4 · 16.3–28.5 | 0.0556 · 0.0585 · 0.0491–0.0591 |
| fow | 16 | P1 | A1×10 | 3 | 0.370 · 0.362 · 0.358–0.391 | 0 · 0 · 0–0 | 70.6 · 69.9 · 69.5–72.3 | 49.8 · 48.7 · 48.0–52.7 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 20.6 · 16.5 · 16.1–29.3 | 0.0557 · 0.0587 · 0.0492–0.0590 |
| fow | 16 | P1 | A1×2 | 3 | 0.371 · 0.363 · 0.360–0.391 | 0 · 0 · 0–0 | 70.5 · 69.9 · 69.4–72.3 | 49.7 · 48.8 · 47.6–52.7 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 20.5 · 16.3 · 16.2–29.0 | 0.0556 · 0.0585 · 0.0491–0.0592 |
| fow | 16 | P3 | A1×1.05 | 3 | 0.378 · 0.379 · 0.362–0.392 | 0 · 0 · 0–0 | 75.4 · 75.8 · 74.6–75.8 | 201.4 · 201.5 · 201.0–201.7 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 49.4 · 48.4 · 46.3–53.5 | 0.1077 · 0.1152 · 0.0927–0.1153 |
| fow | 16 | P3 | A1×1.5 | 3 | 0.373 · 0.373 · 0.354–0.390 | 0 · 0 · 0–0 | 75.5 · 75.5 · 75.5–75.6 | 201.4 · 201.5 · 201.2–201.6 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 52.1 · 50.9 · 48.8–56.4 | 0.1072 · 0.1083 · 0.1044–0.1089 |
| fow | 16 | P3 | A1×10 | 3 | 0.380 · 0.380 · 0.374–0.387 | 0 · 0 · 0–0 | 75.7 · 75.5 · 74.6–77.2 | 201.4 · 201.4 · 201.1–201.6 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 43.0 · 42.6 · 35.7–50.6 | 0.1044 · 0.1120 · 0.0805–0.1208 |
| fow | 16 | P3 | A1×2 | 3 | 0.380 · 0.384 · 0.359–0.397 | 0 · 0 · 0–0 | 75.8 · 75.4 · 75.2–76.7 | 201.4 · 201.5 · 201.1–201.6 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 39.4 · 38.1 · 36.6–43.6 | 0.1082 · 0.1122 · 0.0941–0.1182 |

No tratamento global, "vazamentos" é o controle positivo de A8 (todo oponente é enviado): não é critério.

## Figuras

![C1](figs/c1_tick_p99.svg)

![C3](figs/c3_banda.svg)

![C5](figs/c5_diferenca.svg)

![H2b](figs/h2b_exposicao.svg)

## Exclusões

Nenhuma.

Dados: `metrics.csv` (uma linha por execução) e `pairs.csv` (pares FoW × global).
