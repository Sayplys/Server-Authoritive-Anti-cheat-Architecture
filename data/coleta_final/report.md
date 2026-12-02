# Relatório das campanhas `oficial` + `suplementar_a1`

528 execuções concluídas no total. Por campanha:

- `oficial` (`runs/oficial`): 504 de 528 concluídas; 180 s, descarte de 10 s; bancada `docker` + `netem`; commit `2e5d49f` (tag `coleta-v2`).
- `suplementar_a1` (`runs/suplementar_a1`): 24 de 24 concluídas; 180 s, descarte de 10 s; bancada `docker` + `netem`; commit `ad3ce7d` (tag `coleta-v3`).

## Sonda por perfil (`oficial`)

- **P1** (ok): subida: atraso 9.96 ms (nominal 10), σ 2.00 ms (nominal 2), perda 0.00% (nominal 0%) ok; descida: atraso 10.02 ms (nominal 10), σ 2.07 ms (nominal 2), perda 0.00% (nominal 0%) ok; RTT 19.97 ms (nominal 20) ok
- **P2a** (ok): subida: atraso 25.39 ms (nominal 25), σ 5.52 ms (nominal 5), perda 2.00% (nominal 1%) ok; descida: atraso 25.21 ms (nominal 25), σ 4.62 ms (nominal 5), perda 2.04% (nominal 1%) ok; RTT 50.60 ms (nominal 50) ok
- **P2b** (ok): subida: atraso 25.03 ms (nominal 25), σ 6.19 ms (nominal 5), perda 6.00% (nominal 3%) ok; descida: atraso 25.08 ms (nominal 25), σ 4.49 ms (nominal 5), perda 2.66% (nominal 3%) ok; RTT 50.11 ms (nominal 50) ok
- **P3** (ok): subida: atraso 76.76 ms (nominal 75), σ 21.57 ms (nominal 15), perda 6.00% (nominal 5%) ok; descida: atraso 74.32 ms (nominal 75), σ 14.12 ms (nominal 15), perda 3.19% (nominal 5%) ok; RTT 151.09 ms (nominal 150) ok

## Sonda por perfil (`suplementar_a1`)

- **P1** (ok): subida: atraso 9.95 ms (nominal 10), σ 2.02 ms (nominal 2), perda 0.00% (nominal 0%) ok; descida: atraso 10.02 ms (nominal 10), σ 2.08 ms (nominal 2), perda 0.00% (nominal 0%) ok; RTT 19.97 ms (nominal 20) ok
- **P3** (ok): subida: atraso 77.17 ms (nominal 75), σ 20.80 ms (nominal 15), perda 7.50% (nominal 5%) ok; descida: atraso 74.39 ms (nominal 75), σ 14.20 ms (nominal 15), perda 3.24% (nominal 5%) ok; RTT 151.56 ms (nominal 150) ok

## Critérios (regra: todas as execuções ou todos os pares)

| Hipótese | Critério | Carga | Execuções/pares | Falhas | Pior valor | Origem do limite | Resultado |
|---|---|---|---|---|---|---|---|
| H1 | Violações = 0 | 2 | 80 | 0 | 0.000 | segurança | atende |
| H1 | Violações = 0 | 4 | 80 | 0 | 0.000 | segurança | atende |
| H1 | Violações = 0 | 8 | 80 | 0 | 0.000 | segurança | atende |
| H1 | Violações = 0 | 16 (nominal) | 208 | 0 | 0.000 | segurança | atende |
| H1 | Violações = 0 | 32 | 80 | 0 | 0.000 | segurança | atende |
| H1 | FPR = 0 | 2 | 80 | 0 | 0.000 | honesto | atende |
| H1 | FPR = 0 | 4 | 80 | 0 | 0.000 | honesto | atende |
| H1 | FPR = 0 | 8 | 80 | 0 | 0.000 | honesto | atende |
| H1 | FPR = 0 | 16 (nominal) | 208 | 0 | 0.000 | honesto | atende |
| H1 | FPR = 0 | 32 | 80 | 0 | 0.000 | honesto | atende |
| H2a | Vazamentos = 0 | 2 | 40 | 0 | 0.000 | segurança | atende |
| H2a | Vazamentos = 0 | 4 | 40 | 0 | 0.000 | segurança | atende |
| H2a | Vazamentos = 0 | 8 | 40 | 0 | 0.000 | segurança | atende |
| H2a | Vazamentos = 0 | 16 (nominal) | 158 | 0 | 0.000 | segurança | atende |
| H2a | Vazamentos = 0 | 32 | 40 | 0 | 0.000 | segurança | atende |
| H2b | Atraso de exposição a mais, P95 < 50 ms | 2 | 40 | 4 | 79.224 | Liu et al. (2022) | **não atende** |
| H2b | Atraso de exposição a mais, P95 < 50 ms | 4 | 40 | 4 | 71.097 | Liu et al. (2022) | **não atende** |
| H2b | Atraso de exposição a mais, P95 < 50 ms | 8 | 40 | 0 | 48.669 | Liu et al. (2022) | atende |
| H2b | Atraso de exposição a mais, P95 < 50 ms | 16 (nominal) | 40 | 0 | 48.228 | Liu et al. (2022) | atende |
| H2b | Atraso de exposição a mais, P95 < 50 ms | 32 | 40 | 0 | 49.013 | Liu et al. (2022) | atende |
| H3 | C1 P99 do tick ≤ 4,69 ms | 2 | 40 | 0 | 0.028 | Randall (2020) | atende |
| H3 | C1 P99 do tick ≤ 4,69 ms | 4 | 40 | 0 | 0.047 | Randall (2020) | atende |
| H3 | C1 P99 do tick ≤ 4,69 ms | 8 | 40 | 0 | 0.123 | Randall (2020) | atende |
| H3 | C1 P99 do tick ≤ 4,69 ms | 16 (nominal) | 158 | 0 | 0.397 | Randall (2020) | atende |
| H3 | C1 P99 do tick ≤ 4,69 ms | 32 | 40 | 0 | 1.293 | Randall (2020) | atende |
| H3 | C4 ticks atrasados FoW ≤ global | 2 | 40 | 0 | 0.000 | comparativa | atende |
| H3 | C4 ticks atrasados FoW ≤ global | 4 | 40 | 0 | 0.000 | comparativa | atende |
| H3 | C4 ticks atrasados FoW ≤ global | 8 | 40 | 0 | 0.000 | comparativa | atende |
| H3 | C4 ticks atrasados FoW ≤ global | 16 (nominal) | 40 | 0 | 0.000 | comparativa | atende |
| H3 | C4 ticks atrasados FoW ≤ global | 32 | 40 | 0 | 0.000 | comparativa | atende |
| H4 | C3 banda FoW ≤ global | 2 | 40 | 0 | -3.104 | comparativa | atende |
| H4 | C3 banda FoW ≤ global | 4 | 40 | 0 | -6.141 | comparativa | atende |
| H4 | C3 banda FoW ≤ global | 8 | 40 | 0 | -12.651 | comparativa | atende |
| H4 | C3 banda FoW ≤ global | 16 (nominal) | 40 | 0 | -25.441 | comparativa | atende |
| H4 | C3 banda FoW ≤ global | 32 | 40 | 0 | -51.456 | comparativa | atende |
| H4 | C5 diferença P95 ≤ 15,625 ms | 2 | 40 | 0 | 0.979 | resolução do sistema | atende |
| H4 | C5 diferença P95 ≤ 15,625 ms | 4 | 40 | 0 | 4.880 | resolução do sistema | atende |
| H4 | C5 diferença P95 ≤ 15,625 ms | 8 | 40 | 0 | 1.829 | resolução do sistema | atende |
| H4 | C5 diferença P95 ≤ 15,625 ms | 16 (nominal) | 40 | 0 | 5.035 | resolução do sistema | atende |
| H4 | C5 diferença P95 ≤ 15,625 ms | 32 | 40 | 0 | 5.145 | resolução do sistema | atende |

Na carga nominal (16 agentes): H1 atende; H2a atende; H2b atende; H3 atende; H4 atende.

## Por célula (média · mediana · mín–máx)

| Tratamento | Carga | Perfil | Ataque | N | C1 P99 (ms) | C4 | C3 (kbps) | C5 P95 (ms) | Violações | FP | Vazamentos | Exposição P95 (ms) | Omissão |
|---|---|---|---|---|---|---|---|---|---|---|---|---|---|
| fow | 2 | P1 | — | 10 | 0.024 · 0.025 · 0.023–0.026 | 0 · 0 · 0–0 | 31.0 · 30.9 · 30.7–31.3 | 49.8 · 50.3 · 45.9–52.5 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 20.2 · 18.5 · 9.9–29.7 | 0.0057 · 0.0055 · 0.0028–0.0085 |
| fow | 2 | P2a | — | 10 | 0.026 · 0.025 · 0.025–0.028 | 0 · 0 · 0–0 | 30.8 · 30.8 · 30.6–31.1 | 87.4 · 87.6 · 85.5–88.8 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 47.7 · 47.4 · 44.0–55.3 | 0.0165 · 0.0153 · 0.0142–0.0203 |
| fow | 2 | P2b | — | 10 | 0.026 · 0.025 · 0.025–0.028 | 0 · 0 · 0–0 | 30.7 · 30.7 · 30.2–31.0 | 88.4 · 88.3 · 87.3–89.4 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 45.2 · 45.1 · 36.8–54.0 | 0.0212 · 0.0211 · 0.0154–0.0287 |
| fow | 2 | P3 | — | 10 | 0.026 · 0.026 · 0.026–0.027 | 0 · 0 · 0–0 | 31.0 · 30.9 · 30.6–31.6 | 200.9 · 200.9 · 200.3–201.5 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 32.0 · 28.2 · 6.5–79.2 | 0.0304 · 0.0249 · 0.0112–0.0577 |
| fow | 4 | P1 | — | 10 | 0.040 · 0.040 · 0.039–0.042 | 0 · 0 · 0–0 | 37.4 · 37.3 · 36.8–37.9 | 51.5 · 51.5 · 50.3–53.5 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 27.9 · 28.4 · 22.4–30.2 | 0.0056 · 0.0056 · 0.0034–0.0077 |
| fow | 4 | P2a | — | 10 | 0.040 · 0.041 · 0.038–0.042 | 0 · 0 · 0–0 | 37.2 · 37.3 · 36.5–37.9 | 86.0 · 87.1 · 82.7–87.6 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 47.2 · 46.8 · 44.5–50.8 | 0.0142 · 0.0133 · 0.0112–0.0202 |
| fow | 4 | P2b | — | 10 | 0.041 · 0.041 · 0.039–0.043 | 0 · 0 · 0–0 | 36.6 · 36.6 · 36.2–37.2 | 86.8 · 86.6 · 84.9–89.3 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 47.1 · 47.1 · 43.8–50.4 | 0.0166 · 0.0165 · 0.0120–0.0248 |
| fow | 4 | P3 | — | 10 | 0.045 · 0.045 · 0.043–0.047 | 0 · 0 · 0–0 | 37.8 · 37.8 · 37.1–38.4 | 201.0 · 201.0 · 200.6–201.3 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 45.1 · 43.8 · 31.7–71.1 | 0.0259 · 0.0264 · 0.0162–0.0411 |
| fow | 8 | P1 | — | 10 | 0.114 · 0.115 · 0.105–0.121 | 0 · 0 · 0–0 | 48.5 · 48.6 · 47.6–49.3 | 49.5 · 49.2 · 46.1–53.1 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 18.8 · 16.7 · 14.6–27.5 | 0.0040 · 0.0041 · 0.0025–0.0058 |
| fow | 8 | P2a | — | 10 | 0.111 · 0.111 · 0.107–0.116 | 0 · 0 · 0–0 | 49.5 · 49.7 · 48.6–50.1 | 86.1 · 86.3 · 82.4–88.5 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 45.9 · 45.8 · 43.1–48.7 | 0.0122 · 0.0122 · 0.0096–0.0145 |
| fow | 8 | P2b | — | 10 | 0.113 · 0.113 · 0.109–0.116 | 0 · 0 · 0–0 | 48.6 · 48.7 · 47.9–49.3 | 86.9 · 86.6 · 85.3–89.3 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 46.2 · 46.4 · 42.8–48.4 | 0.0140 · 0.0139 · 0.0119–0.0171 |
| fow | 8 | P3 | — | 10 | 0.116 · 0.116 · 0.110–0.123 | 0 · 0 · 0–0 | 50.9 · 50.9 · 49.7–51.6 | 201.3 · 201.3 · 201.1–201.6 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 38.0 · 39.5 · 24.4–46.7 | 0.0225 · 0.0229 · 0.0154–0.0275 |
| fow | 16 | P1 | — | 10 | 0.354 · 0.353 · 0.338–0.377 | 0 · 0 · 0–0 | 71.2 · 71.3 · 69.9–72.7 | 49.8 · 49.7 · 47.7–52.6 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 18.1 · 17.4 · 15.4–28.2 | 0.0046 · 0.0045 · 0.0033–0.0061 |
| fow | 16 | P1 | A10 | 3 | 0.368 · 0.360 · 0.359–0.386 | 0 · 0 · 0–0 | 73.7 · 73.2 · 72.7–75.2 | 49.6 · 48.5 · 47.9–52.4 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 19.5 · 15.3 · 15.3–28.0 | 0.0042 · 0.0036 · 0.0032–0.0058 |
| fow | 16 | P1 | A1×1.05 | 3 | 0.369 · 0.361 · 0.358–0.388 | 0 · 0 · 0–0 | 71.1 · 71.2 · 70.0–72.3 | 51.1 · 51.8 · 48.9–52.7 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 24.6 · 28.2 · 16.3–29.2 | 0.0563 · 0.0591 · 0.0493–0.0605 |
| fow | 16 | P1 | A1×1.5 | 3 | 0.378 · 0.372 · 0.370–0.392 | 0 · 0 · 0–0 | 70.5 · 69.9 · 69.4–72.2 | 49.6 · 48.8 · 47.6–52.5 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 20.4 · 16.4 · 16.3–28.5 | 0.0556 · 0.0585 · 0.0491–0.0591 |
| fow | 16 | P1 | A1×10 | 3 | 0.370 · 0.362 · 0.358–0.391 | 0 · 0 · 0–0 | 70.6 · 69.9 · 69.5–72.3 | 49.8 · 48.7 · 48.0–52.7 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 20.6 · 16.5 · 16.1–29.3 | 0.0557 · 0.0587 · 0.0492–0.0590 |
| fow | 16 | P1 | A1×2 | 3 | 0.371 · 0.363 · 0.360–0.391 | 0 · 0 · 0–0 | 70.5 · 69.9 · 69.4–72.3 | 49.7 · 48.8 · 47.6–52.7 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 20.5 · 16.3 · 16.2–29.0 | 0.0556 · 0.0585 · 0.0491–0.0592 |
| fow | 16 | P1 | A2×1.05 | 3 | 0.361 · 0.357 · 0.346–0.380 | 0 · 0 · 0–0 | 73.0 · 72.5 · 71.9–74.7 | 49.6 · 48.7 · 47.5–52.7 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 19.8 · 15.8 · 15.7–28.0 | 0.0042 · 0.0036 · 0.0035–0.0054 |
| fow | 16 | P1 | A2×1.5 | 3 | 0.363 · 0.357 · 0.350–0.383 | 0 · 0 · 0–0 | 73.1 · 72.6 · 72.0–74.7 | 49.7 · 48.8 · 47.8–52.7 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 19.8 · 15.8 · 15.7–28.1 | 0.0042 · 0.0037 · 0.0035–0.0053 |
| fow | 16 | P1 | A2×10 | 3 | 0.361 · 0.357 · 0.344–0.381 | 0 · 0 · 0–0 | 73.0 · 72.5 · 71.9–74.7 | 49.7 · 48.7 · 47.6–52.7 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 19.7 · 15.7 · 15.6–27.7 | 0.0041 · 0.0036 · 0.0035–0.0053 |
| fow | 16 | P1 | A2×2 | 3 | 0.360 · 0.357 · 0.345–0.378 | 0 · 0 · 0–0 | 73.1 · 72.6 · 72.0–74.7 | 49.8 · 48.9 · 47.9–52.8 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 19.8 · 15.8 · 15.8–27.8 | 0.0043 · 0.0037 · 0.0037–0.0054 |
| fow | 16 | P1 | A3×10 | 3 | 0.360 · 0.360 · 0.342–0.377 | 0 · 0 · 0–0 | 73.3 · 72.8 · 72.2–74.8 | 49.7 · 48.8 · 47.6–52.7 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 18.9 · 15.6 · 15.3–25.7 | 0.0050 · 0.0046 · 0.0041–0.0063 |
| fow | 16 | P1 | A3×2 | 3 | 0.360 · 0.354 · 0.346–0.379 | 0 · 0 · 0–0 | 73.2 · 72.6 · 72.3–74.8 | 49.7 · 48.6 · 47.9–52.5 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 20.0 · 16.1 · 15.4–28.6 | 0.0082 · 0.0071 · 0.0066–0.0109 |
| fow | 16 | P1 | A3×5 | 3 | 0.361 · 0.355 · 0.350–0.379 | 0 · 0 · 0–0 | 73.1 · 72.4 · 72.1–74.8 | 49.2 · 48.0 · 47.3–52.2 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 16.8 · 15.5 · 14.9–20.0 | 0.0051 · 0.0046 · 0.0039–0.0067 |
| fow | 16 | P1 | A4 | 3 | 0.361 · 0.356 · 0.350–0.378 | 0 · 0 · 0–0 | 73.1 · 72.4 · 72.1–74.8 | 49.6 · 48.7 · 47.6–52.6 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 19.8 · 15.7 · 15.6–28.2 | 0.0043 · 0.0041 · 0.0034–0.0054 |
| fow | 16 | P1 | A5 | 3 | 0.367 · 0.361 · 0.355–0.383 | 0 · 0 · 0–0 | 70.4 · 69.8 · 69.4–72.1 | 49.8 · 48.8 · 47.8–52.7 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 19.8 · 15.8 · 15.6–27.9 | 0.0055 · 0.0048 · 0.0038–0.0081 |
| fow | 16 | P1 | A6 | 3 | 0.361 · 0.357 · 0.351–0.376 | 0 · 0 · 0–0 | 73.3 · 72.8 · 72.3–74.8 | 49.8 · 48.8 · 47.9–52.6 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 19.9 · 15.7 · 15.7–28.3 | 0.0044 · 0.0036 · 0.0034–0.0061 |
| fow | 16 | P1 | A7 | 3 | 0.360 · 0.355 · 0.347–0.377 | 0 · 0 · 0–0 | 73.0 · 72.5 · 71.8–74.7 | 49.7 · 49.0 · 47.4–52.6 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 20.0 · 15.7 · 15.6–28.5 | 0.0043 · 0.0037 · 0.0034–0.0058 |
| fow | 16 | P1 | A8 | 3 | 0.360 · 0.357 · 0.343–0.380 | 0 · 0 · 0–0 | 73.3 · 72.9 · 72.2–74.9 | 49.8 · 48.9 · 47.7–52.8 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 20.1 · 15.7 · 15.7–28.9 | 0.0043 · 0.0035 · 0.0034–0.0061 |
| fow | 16 | P1 | A9 | 3 | 0.353 · 0.351 · 0.333–0.374 | 0 · 0 · 0–0 | 72.9 · 72.2 · 72.0–74.5 | 49.7 · 48.4 · 47.9–52.8 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 20.8 · 16.4 · 16.2–29.9 | 0.0059 · 0.0054 · 0.0040–0.0083 |
| fow | 16 | P2a | — | 20 | 0.339 · 0.337 · 0.322–0.365 | 0 · 0 · 0–0 | 72.4 · 72.4 · 70.2–74.7 | 86.3 · 86.5 · 82.9–88.8 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 45.4 · 45.3 · 42.4–47.4 | 0.0130 · 0.0129 · 0.0114–0.0152 |
| fow | 16 | P2b | — | 10 | 0.349 · 0.347 · 0.337–0.367 | 0 · 0 · 0–0 | 71.9 · 71.9 · 71.0–72.9 | 87.0 · 86.5 · 85.5–89.4 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 44.9 · 44.6 · 43.1–48.0 | 0.0134 · 0.0134 · 0.0118–0.0147 |
| fow | 16 | P3 | — | 10 | 0.359 · 0.357 · 0.347–0.373 | 0 · 0 · 0–0 | 76.8 · 76.8 · 75.3–77.8 | 201.3 · 201.3 · 201.0–201.5 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 40.9 · 39.4 · 35.8–48.2 | 0.0229 · 0.0227 · 0.0213–0.0258 |
| fow | 16 | P3 | A10 | 3 | 0.377 · 0.383 · 0.356–0.390 | 0 · 0 · 0–0 | 79.4 · 79.8 · 78.1–80.3 | 201.4 · 201.5 · 201.2–201.5 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 38.7 · 37.0 · 35.7–43.5 | 0.0229 · 0.0222 · 0.0206–0.0259 |
| fow | 16 | P3 | A1×1.05 | 3 | 0.378 · 0.379 · 0.362–0.392 | 0 · 0 · 0–0 | 75.4 · 75.8 · 74.6–75.8 | 201.4 · 201.5 · 201.0–201.7 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 49.4 · 48.4 · 46.3–53.5 | 0.1077 · 0.1152 · 0.0927–0.1153 |
| fow | 16 | P3 | A1×1.5 | 3 | 0.373 · 0.373 · 0.354–0.390 | 0 · 0 · 0–0 | 75.5 · 75.5 · 75.5–75.6 | 201.4 · 201.5 · 201.2–201.6 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 52.1 · 50.9 · 48.8–56.4 | 0.1072 · 0.1083 · 0.1044–0.1089 |
| fow | 16 | P3 | A1×10 | 3 | 0.380 · 0.380 · 0.374–0.387 | 0 · 0 · 0–0 | 75.7 · 75.5 · 74.6–77.2 | 201.4 · 201.4 · 201.1–201.6 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 43.0 · 42.6 · 35.7–50.6 | 0.1044 · 0.1120 · 0.0805–0.1208 |
| fow | 16 | P3 | A1×2 | 3 | 0.380 · 0.384 · 0.359–0.397 | 0 · 0 · 0–0 | 75.8 · 75.4 · 75.2–76.7 | 201.4 · 201.5 · 201.1–201.6 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 39.4 · 38.1 · 36.6–43.6 | 0.1082 · 0.1122 · 0.0941–0.1182 |
| fow | 16 | P3 | A2×1.05 | 3 | 0.364 · 0.369 · 0.349–0.373 | 0 · 0 · 0–0 | 79.0 · 79.1 · 78.5–79.4 | 201.6 · 201.5 · 201.4–201.7 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 40.7 · 37.2 · 36.6–48.2 | 0.0234 · 0.0231 · 0.0223–0.0248 |
| fow | 16 | P3 | A2×1.5 | 3 | 0.367 · 0.373 · 0.356–0.374 | 0 · 0 · 0–0 | 79.1 · 79.4 · 78.3–79.5 | 201.5 · 201.5 · 201.4–201.6 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 41.1 · 36.6 · 36.4–50.3 | 0.0241 · 0.0227 · 0.0216–0.0279 |
| fow | 16 | P3 | A2×10 | 3 | 0.365 · 0.369 · 0.354–0.372 | 0 · 0 · 0–0 | 78.9 · 78.6 · 78.1–80.0 | 201.3 · 201.3 · 201.1–201.5 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 38.5 · 40.5 · 32.8–42.1 | 0.0228 · 0.0223 · 0.0222–0.0238 |
| fow | 16 | P3 | A2×2 | 3 | 0.366 · 0.371 · 0.351–0.376 | 0 · 0 · 0–0 | 78.9 · 78.9 · 78.2–79.7 | 201.2 · 201.1 · 201.0–201.3 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 39.0 · 39.9 · 36.9–40.3 | 0.0220 · 0.0220 · 0.0214–0.0227 |
| fow | 16 | P3 | A3×10 | 3 | 0.361 · 0.367 · 0.350–0.367 | 0 · 0 · 0–0 | 79.4 · 79.6 · 78.9–79.8 | 201.2 · 201.2 · 201.0–201.5 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 33.5 · 34.6 · 30.1–35.8 | 0.0220 · 0.0220 · 0.0217–0.0223 |
| fow | 16 | P3 | A3×2 | 3 | 0.367 · 0.369 · 0.356–0.377 | 0 · 0 · 0–0 | 79.0 · 78.7 · 78.3–79.9 | 201.5 · 201.6 · 201.0–201.8 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 41.7 · 41.1 · 37.6–46.4 | 0.0292 · 0.0290 · 0.0260–0.0327 |
| fow | 16 | P3 | A3×5 | 3 | 0.363 · 0.366 · 0.351–0.371 | 0 · 0 · 0–0 | 79.2 · 79.1 · 78.4–80.1 | 201.7 · 201.8 · 201.5–201.8 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 34.9 · 34.8 · 31.7–38.3 | 0.0245 · 0.0250 · 0.0233–0.0252 |
| fow | 16 | P3 | A4 | 3 | 0.369 · 0.372 · 0.357–0.379 | 0 · 0 · 0–0 | 79.4 · 79.7 · 78.6–79.7 | 201.1 · 201.0 · 201.0–201.4 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 38.9 · 37.4 · 35.8–43.5 | 0.0226 · 0.0225 · 0.0221–0.0233 |
| fow | 16 | P3 | A5 | 3 | 0.370 · 0.379 · 0.352–0.380 | 0 · 0 · 0–0 | 76.1 · 75.9 · 75.3–77.1 | 201.3 · 201.2 · 201.1–201.6 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 41.9 · 39.4 · 34.3–52.2 | 0.0249 · 0.0236 · 0.0223–0.0287 |
| fow | 16 | P3 | A6 | 3 | 0.368 · 0.374 · 0.354–0.375 | 0 · 0 · 0–0 | 79.5 · 79.4 · 78.9–80.2 | 201.5 · 201.7 · 201.1–201.8 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 37.3 · 37.3 · 35.7–38.8 | 0.0219 · 0.0225 · 0.0203–0.0228 |
| fow | 16 | P3 | A7 | 3 | 0.363 · 0.367 · 0.354–0.368 | 0 · 0 · 0–0 | 79.1 · 79.1 · 78.2–79.9 | 201.2 · 201.3 · 200.8–201.5 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 45.0 · 42.4 · 38.3–54.1 | 0.0238 · 0.0228 · 0.0211–0.0275 |
| fow | 16 | P3 | A8 | 3 | 0.366 · 0.371 · 0.354–0.374 | 0 · 0 · 0–0 | 78.9 · 78.7 · 78.6–79.4 | 201.5 · 201.5 · 201.2–201.8 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 40.7 · 40.8 · 32.5–48.9 | 0.0233 · 0.0212 · 0.0209–0.0277 |
| fow | 16 | P3 | A9 | 3 | 0.370 · 0.375 · 0.355–0.379 | 0 · 0 · 0–0 | 78.8 · 78.4 · 78.3–79.8 | 201.3 · 201.2 · 201.1–201.5 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 42.0 · 41.0 · 39.7–45.3 | 0.0239 · 0.0240 · 0.0235–0.0242 |
| fow | 32 | P1 | — | 10 | 1.261 · 1.261 · 1.240–1.293 | 0 · 0 · 0–0 | 116.1 · 116.9 · 112.1–119.0 | 50.2 · 50.6 · 46.8–52.9 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 21.1 · 18.3 · 15.2–27.9 | 0.0057 · 0.0057 · 0.0032–0.0073 |
| fow | 32 | P2a | — | 10 | 1.243 · 1.244 · 1.217–1.279 | 0 · 0 · 0–0 | 121.7 · 121.9 · 120.2–122.5 | 86.0 · 85.7 · 83.6–88.9 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 44.6 · 44.4 · 43.4–46.2 | 0.0133 · 0.0135 · 0.0126–0.0138 |
| fow | 32 | P2b | — | 10 | 1.241 · 1.243 · 1.194–1.280 | 0 · 0 · 0–0 | 118.7 · 118.8 · 116.6–119.8 | 88.0 · 88.3 · 86.0–89.9 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 45.2 · 45.1 · 42.9–47.0 | 0.0144 · 0.0145 · 0.0135–0.0150 |
| fow | 32 | P3 | — | 10 | 1.280 · 1.277 · 1.272–1.290 | 0 · 0 · 0–0 | 128.6 · 128.8 · 125.2–130.1 | 202.1 · 202.2 · 201.8–202.5 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 40.5 · 40.5 · 33.2–49.0 | 0.0232 · 0.0236 · 0.0207–0.0253 |
| fow3 | 16 | P2a | — | 10 | 0.123 · 0.123 · 0.121–0.124 | 0 · 0 · 0–0 | 71.6 · 71.8 · 70.8–72.6 | 85.6 · 85.2 · 83.4–88.4 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 4 · 3 · 0–8 | 201.4 · 199.4 · 191.8–215.7 | 0.1639 · 0.1623 · 0.1563–0.1799 |
| global | 2 | P1 | — | 10 | 0.020 · 0.020 · 0.019–0.021 | 0 · 0 · 0–0 | 34.6 · 34.7 · 34.5–34.8 | 49.8 · 50.3 · 45.8–52.7 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 1780 · 1786 · 1575–1960 | 0.0 · 0.0 · 0.0–0.0 | 0.0000 · 0.0000 · 0.0000–0.0000 |
| global | 2 | P2a | — | 10 | 0.020 · 0.020 · 0.019–0.020 | 0 · 0 · 0–0 | 34.7 · 34.6 · 34.6–34.8 | 87.5 · 87.4 · 86.2–88.7 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 1798 · 1816 · 1572–2097 | 0.0 · 0.0 · 0.0–0.0 | 0.0000 · 0.0000 · 0.0000–0.0000 |
| global | 2 | P2b | — | 10 | 0.021 · 0.020 · 0.020–0.025 | 0 · 0 · 0–0 | 34.5 · 34.5 · 34.5–34.6 | 88.2 · 88.3 · 87.3–89.2 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 1779 · 1773 · 1567–2077 | 0.0 · 0.0 · 0.0–0.0 | 0.0000 · 0.0000 · 0.0000–0.0000 |
| global | 2 | P3 | — | 10 | 0.020 · 0.020 · 0.019–0.021 | 0 · 0 · 0–0 | 34.7 · 34.7 · 34.6–34.8 | 201.2 · 201.1 · 200.3–202.1 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 1924 · 1945 · 1464–2313 | 0.0 · 0.0 · 0.0–0.0 | 0.0000 · 0.0000 · 0.0000–0.0000 |
| global | 4 | P1 | — | 10 | 0.024 · 0.024 · 0.024–0.025 | 0 · 0 · 0–0 | 43.9 · 44.0 · 43.3–44.6 | 51.6 · 51.5 · 50.3–53.6 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 6749 · 6680 · 6171–7874 | 0.0 · 0.0 · 0.0–0.0 | 0.0000 · 0.0000 · 0.0000–0.0000 |
| global | 4 | P2a | — | 10 | 0.024 · 0.024 · 0.024–0.026 | 0 · 0 · 0–0 | 44.3 · 44.4 · 43.8–44.9 | 85.1 · 84.4 · 82.6–88.1 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 6938 · 7058 · 6189–7470 | 0.0 · 0.0 · 0.0–0.0 | 0.0000 · 0.0000 · 0.0000–0.0000 |
| global | 4 | P2b | — | 10 | 0.025 · 0.025 · 0.024–0.029 | 0 · 0 · 0–0 | 44.1 · 44.2 · 43.5–44.7 | 87.4 · 87.4 · 85.0–89.6 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 7022 · 7037 · 6214–7796 | 0.0 · 0.0 · 0.0–0.0 | 0.0000 · 0.0000 · 0.0000–0.0000 |
| global | 4 | P3 | — | 10 | 0.029 · 0.029 · 0.028–0.030 | 0 · 0 · 0–0 | 44.8 · 44.9 · 44.1–45.1 | 200.9 · 200.9 · 200.5–201.5 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 7839 · 7932 · 7090–8502 | 0.0 · 0.0 · 0.0–0.0 | 0.0000 · 0.0000 · 0.0000–0.0000 |
| global | 8 | P1 | — | 10 | 0.045 · 0.045 · 0.045–0.048 | 0 · 0 · 0–0 | 61.8 · 62.0 · 60.8–62.7 | 49.5 · 49.2 · 46.1–53.1 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 28634 · 28594 · 27127–29868 | 0.0 · 0.0 · 0.0–0.0 | 0.0000 · 0.0000 · 0.0000–0.0000 |
| global | 8 | P2a | — | 10 | 0.046 · 0.045 · 0.045–0.047 | 0 · 0 · 0–0 | 63.9 · 63.9 · 63.2–64.8 | 86.8 · 86.9 · 84.0–88.4 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 28421 · 28498 · 26267–30640 | 0.0 · 0.0 · 0.0–0.0 | 0.0000 · 0.0000 · 0.0000–0.0000 |
| global | 8 | P2b | — | 10 | 0.046 · 0.046 · 0.045–0.047 | 0 · 0 · 0–0 | 63.5 · 63.4 · 62.7–64.3 | 87.7 · 87.6 · 85.5–89.7 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 29100 · 29338 · 27154–30518 | 0.0 · 0.0 · 0.0–0.0 | 0.0000 · 0.0000 · 0.0000–0.0000 |
| global | 8 | P3 | — | 10 | 0.046 · 0.045 · 0.045–0.046 | 0 · 0 · 0–0 | 64.7 · 64.6 · 64.1–65.6 | 201.0 · 201.0 · 200.8–201.4 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 31003 · 31060 · 28777–32410 | 0.0 · 0.0 · 0.0–0.0 | 0.0000 · 0.0000 · 0.0000–0.0000 |
| global | 16 | P1 | — | 10 | 0.095 · 0.094 · 0.093–0.100 | 0 · 0 · 0–0 | 97.5 · 97.8 · 95.4–99.5 | 49.6 · 49.5 · 47.6–52.4 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 115325 · 115288 · 113853–116754 | 0.0 · 0.0 · 0.0–0.0 | 0.0000 · 0.0000 · 0.0000–0.0000 |
| global | 16 | P2a | — | 10 | 0.095 · 0.095 · 0.094–0.098 | 0 · 0 · 0–0 | 103.1 · 103.1 · 101.5–104.3 | 85.6 · 86.2 · 82.7–87.3 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 115726 · 114768 · 113934–122064 | 0.0 · 0.0 · 0.0–0.0 | 0.0000 · 0.0000 · 0.0000–0.0000 |
| global | 16 | P2b | — | 10 | 0.095 · 0.095 · 0.094–0.098 | 0 · 0 · 0–0 | 102.5 · 102.7 · 100.7–103.6 | 87.6 · 87.7 · 85.7–88.6 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 117744 · 117550 · 113680–124221 | 0.0 · 0.0 · 0.0–0.0 | 0.0000 · 0.0000 · 0.0000–0.0000 |
| global | 16 | P3 | — | 10 | 0.095 · 0.095 · 0.094–0.096 | 0 · 0 · 0–0 | 105.4 · 105.4 · 103.6–106.5 | 201.1 · 201.2 · 200.8–201.5 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 126997 · 127245 · 116860–131726 | 0.0 · 0.0 · 0.0–0.0 | 0.0000 · 0.0000 · 0.0000–0.0000 |
| global | 32 | P1 | — | 10 | 0.210 · 0.208 · 0.205–0.227 | 0 · 0 · 0–0 | 169.9 · 170.3 · 163.6–174.5 | 49.5 · 50.1 · 46.2–52.2 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 466501 · 467344 · 454570–475483 | 0.0 · 0.0 · 0.0–0.0 | 0.0000 · 0.0000 · 0.0000–0.0000 |
| global | 32 | P2a | — | 10 | 0.208 · 0.208 · 0.205–0.212 | 0 · 0 · 0–0 | 182.2 · 182.4 · 179.7–183.1 | 84.9 · 84.0 · 83.0–88.3 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 465253 · 465405 · 456632–472284 | 0.0 · 0.0 · 0.0–0.0 | 0.0000 · 0.0000 · 0.0000–0.0000 |
| global | 32 | P2b | — | 10 | 0.207 · 0.207 · 0.204–0.209 | 0 · 0 · 0–0 | 181.1 · 181.3 · 179.0–182.2 | 87.4 · 87.1 · 85.7–89.4 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 478077 · 476967 · 473121–488833 | 0.0 · 0.0 · 0.0–0.0 | 0.0000 · 0.0000 · 0.0000–0.0000 |
| global | 32 | P3 | — | 10 | 0.207 · 0.206 · 0.205–0.213 | 0 · 0 · 0–0 | 186.9 · 186.9 · 184.8–188.0 | 201.5 · 201.4 · 201.3–201.8 | 0 · 0 · 0–0 | 0 · 0 · 0–0 | 513744 · 513337 · 497301–526452 | 0.0 · 0.0 · 0.0–0.0 | 0.0000 · 0.0000 · 0.0000–0.0000 |

No tratamento global, "vazamentos" é o controle positivo de A8 (todo oponente é enviado): não é critério.

## Figuras

![C1](figs/c1_tick_p99.svg)

![C3](figs/c3_banda.svg)

![C5](figs/c5_diferenca.svg)

![H2b](figs/h2b_exposicao.svg)

## Exclusões

- `fow_n16_P3_s2_arena_A1x1.5`: gerador de carga saturado (P99 do período 19.469678 ms) (substituída: concluída em `runs/suplementar_a1`, D30)
- `fow_n16_P3_s2_arena_A1x1.5`: gerador de carga saturado (P99 do período 19.499555 ms) (substituída: concluída em `runs/suplementar_a1`, D30)
- `fow_n16_P3_s2_arena_A1x1.5`: gerador de carga saturado (P99 do período 19.496734 ms) (substituída: concluída em `runs/suplementar_a1`, D30)
- `fow_n16_P3_s3_arena_A1x2`: gerador de carga saturado (P99 do período 19.322718 ms) (substituída: concluída em `runs/suplementar_a1`, D30)
- `fow_n16_P3_s3_arena_A1x2`: gerador de carga saturado (P99 do período 19.088911 ms) (substituída: concluída em `runs/suplementar_a1`, D30)
- `fow_n16_P3_s3_arena_A1x2`: gerador de carga saturado (P99 do período 19.165141 ms) (substituída: concluída em `runs/suplementar_a1`, D30)
- `fow_n16_P3_s3_arena_A1x1.05`: gerador de carga saturado (P99 do período 19.242392 ms) (substituída: concluída em `runs/suplementar_a1`, D30)
- `fow_n16_P3_s3_arena_A1x1.05`: gerador de carga saturado (P99 do período 19.031888 ms) (substituída: concluída em `runs/suplementar_a1`, D30)
- `fow_n16_P3_s3_arena_A1x1.05`: gerador de carga saturado (P99 do período 19.002586 ms) (substituída: concluída em `runs/suplementar_a1`, D30)
- `fow_n16_P1_s1_arena_A1x10`: gerador de carga saturado (P99 do período 19.595711 ms) (substituída: concluída em `runs/suplementar_a1`, D30)
- `fow_n16_P1_s1_arena_A1x10`: gerador de carga saturado (P99 do período 19.514064 ms) (substituída: concluída em `runs/suplementar_a1`, D30)
- `fow_n16_P1_s1_arena_A1x10`: gerador de carga saturado (P99 do período 19.554264 ms) (substituída: concluída em `runs/suplementar_a1`, D30)
- `fow_n16_P1_s2_arena_A1x2`: gerador de carga saturado (P99 do período 18.831877 ms) (substituída: concluída em `runs/suplementar_a1`, D30)
- `fow_n16_P1_s2_arena_A1x2`: gerador de carga saturado (P99 do período 18.878004 ms) (substituída: concluída em `runs/suplementar_a1`, D30)
- `fow_n16_P1_s2_arena_A1x2`: gerador de carga saturado (P99 do período 18.740124 ms) (substituída: concluída em `runs/suplementar_a1`, D30)
- `fow_n16_P3_s2_arena_A1x2`: gerador de carga saturado (P99 do período 19.540124 ms) (substituída: concluída em `runs/suplementar_a1`, D30)
- `fow_n16_P3_s2_arena_A1x2`: gerador de carga saturado (P99 do período 19.448347 ms) (substituída: concluída em `runs/suplementar_a1`, D30)
- `fow_n16_P3_s2_arena_A1x2`: gerador de carga saturado (P99 do período 19.304476 ms) (substituída: concluída em `runs/suplementar_a1`, D30)
- `fow_n16_P1_s2_arena_A1x1.5`: gerador de carga saturado (P99 do período 18.848484 ms) (substituída: concluída em `runs/suplementar_a1`, D30)
- `fow_n16_P1_s2_arena_A1x1.5`: gerador de carga saturado (P99 do período 18.761584 ms) (substituída: concluída em `runs/suplementar_a1`, D30)
- `fow_n16_P1_s2_arena_A1x1.5`: gerador de carga saturado (P99 do período 18.487231 ms) (substituída: concluída em `runs/suplementar_a1`, D30)
- `fow_n16_P3_s1_arena_A1x2`: gerador de carga saturado (P99 do período 19.348151 ms) (substituída: concluída em `runs/suplementar_a1`, D30)
- `fow_n16_P3_s1_arena_A1x2`: gerador de carga saturado (P99 do período 19.254241 ms) (substituída: concluída em `runs/suplementar_a1`, D30)
- `fow_n16_P3_s1_arena_A1x2`: gerador de carga saturado (P99 do período 19.255405 ms) (substituída: concluída em `runs/suplementar_a1`, D30)
- `fow_n16_P1_s1_arena_A1x2`: gerador de carga saturado (P99 do período 19.442298 ms) (substituída: concluída em `runs/suplementar_a1`, D30)
- `fow_n16_P1_s1_arena_A1x2`: gerador de carga saturado (P99 do período 19.52611 ms) (substituída: concluída em `runs/suplementar_a1`, D30)
- `fow_n16_P1_s1_arena_A1x2`: gerador de carga saturado (P99 do período 19.443197 ms) (substituída: concluída em `runs/suplementar_a1`, D30)
- `fow_n16_P1_s1_arena_A1x1.05`: gerador de carga saturado (P99 do período 19.565273 ms) (substituída: concluída em `runs/suplementar_a1`, D30)
- `fow_n16_P1_s1_arena_A1x1.05`: gerador de carga saturado (P99 do período 19.373115 ms) (substituída: concluída em `runs/suplementar_a1`, D30)
- `fow_n16_P1_s1_arena_A1x1.05`: gerador de carga saturado (P99 do período 19.627366 ms) (substituída: concluída em `runs/suplementar_a1`, D30)
- `fow_n16_P1_s3_arena_A1x2`: gerador de carga saturado (P99 do período 19.716876 ms) (substituída: concluída em `runs/suplementar_a1`, D30)
- `fow_n16_P1_s3_arena_A1x2`: gerador de carga saturado (P99 do período 19.692008 ms) (substituída: concluída em `runs/suplementar_a1`, D30)
- `fow_n16_P1_s3_arena_A1x2`: gerador de carga saturado (P99 do período 19.783042 ms) (substituída: concluída em `runs/suplementar_a1`, D30)
- `fow_n16_P1_s2_arena_A1x1.05`: gerador de carga saturado (P99 do período 18.57165 ms) (substituída: concluída em `runs/suplementar_a1`, D30)
- `fow_n16_P1_s2_arena_A1x1.05`: gerador de carga saturado (P99 do período 18.595032 ms) (substituída: concluída em `runs/suplementar_a1`, D30)
- `fow_n16_P1_s2_arena_A1x1.05`: gerador de carga saturado (P99 do período 18.922022 ms) (substituída: concluída em `runs/suplementar_a1`, D30)
- `fow_n16_P3_s3_arena_A1x10`: gerador de carga saturado (P99 do período 18.998622 ms) (substituída: concluída em `runs/suplementar_a1`, D30)
- `fow_n16_P3_s3_arena_A1x10`: gerador de carga saturado (P99 do período 19.173591 ms) (substituída: concluída em `runs/suplementar_a1`, D30)
- `fow_n16_P3_s3_arena_A1x10`: gerador de carga saturado (P99 do período 19.197574 ms) (substituída: concluída em `runs/suplementar_a1`, D30)
- `fow_n16_P3_s2_arena_A1x1.05`: gerador de carga saturado (P99 do período 19.596727 ms) (substituída: concluída em `runs/suplementar_a1`, D30)
- `fow_n16_P3_s2_arena_A1x1.05`: gerador de carga saturado (P99 do período 19.571303 ms) (substituída: concluída em `runs/suplementar_a1`, D30)
- `fow_n16_P3_s2_arena_A1x1.05`: gerador de carga saturado (P99 do período 19.520396 ms) (substituída: concluída em `runs/suplementar_a1`, D30)
- `fow_n16_P3_s3_arena_A1x1.5`: gerador de carga saturado (P99 do período 19.112309 ms) (substituída: concluída em `runs/suplementar_a1`, D30)
- `fow_n16_P3_s3_arena_A1x1.5`: gerador de carga saturado (P99 do período 19.156287 ms) (substituída: concluída em `runs/suplementar_a1`, D30)
- `fow_n16_P3_s3_arena_A1x1.5`: gerador de carga saturado (P99 do período 19.230614 ms) (substituída: concluída em `runs/suplementar_a1`, D30)
- `fow_n16_P1_s2_arena_A1x10`: gerador de carga saturado (P99 do período 18.695543 ms) (substituída: concluída em `runs/suplementar_a1`, D30)
- `fow_n16_P1_s2_arena_A1x10`: gerador de carga saturado (P99 do período 18.581095 ms) (substituída: concluída em `runs/suplementar_a1`, D30)
- `fow_n16_P1_s2_arena_A1x10`: gerador de carga saturado (P99 do período 18.782467 ms) (substituída: concluída em `runs/suplementar_a1`, D30)
- `fow_n16_P1_s3_arena_A1x1.5`: gerador de carga saturado (P99 do período 19.535229 ms) (substituída: concluída em `runs/suplementar_a1`, D30)
- `fow_n16_P1_s3_arena_A1x1.5`: gerador de carga saturado (P99 do período 19.594376 ms) (substituída: concluída em `runs/suplementar_a1`, D30)
- `fow_n16_P1_s3_arena_A1x1.5`: gerador de carga saturado (P99 do período 19.687285 ms) (substituída: concluída em `runs/suplementar_a1`, D30)
- `fow_n16_P1_s3_arena_A1x10`: gerador de carga saturado (P99 do período 19.694722 ms) (substituída: concluída em `runs/suplementar_a1`, D30)
- `fow_n16_P1_s3_arena_A1x10`: gerador de carga saturado (P99 do período 19.668823 ms) (substituída: concluída em `runs/suplementar_a1`, D30)
- `fow_n16_P1_s3_arena_A1x10`: gerador de carga saturado (P99 do período 19.785942 ms) (substituída: concluída em `runs/suplementar_a1`, D30)
- `fow_n16_P1_s1_arena_A1x1.5`: gerador de carga saturado (P99 do período 19.532941 ms) (substituída: concluída em `runs/suplementar_a1`, D30)
- `fow_n16_P1_s1_arena_A1x1.5`: gerador de carga saturado (P99 do período 19.696355 ms) (substituída: concluída em `runs/suplementar_a1`, D30)
- `fow_n16_P1_s1_arena_A1x1.5`: gerador de carga saturado (P99 do período 19.566413 ms) (substituída: concluída em `runs/suplementar_a1`, D30)
- `fow_n16_P3_s1_arena_A1x10`: gerador de carga saturado (P99 do período 19.184526 ms) (substituída: concluída em `runs/suplementar_a1`, D30)
- `fow_n16_P3_s1_arena_A1x10`: gerador de carga saturado (P99 do período 19.355103 ms) (substituída: concluída em `runs/suplementar_a1`, D30)
- `fow_n16_P3_s1_arena_A1x10`: gerador de carga saturado (P99 do período 19.26094 ms) (substituída: concluída em `runs/suplementar_a1`, D30)
- `fow_n16_P3_s2_arena_A1x10`: gerador de carga saturado (P99 do período 19.531956 ms) (substituída: concluída em `runs/suplementar_a1`, D30)
- `fow_n16_P3_s2_arena_A1x10`: gerador de carga saturado (P99 do período 19.5136 ms) (substituída: concluída em `runs/suplementar_a1`, D30)
- `fow_n16_P3_s2_arena_A1x10`: gerador de carga saturado (P99 do período 19.459755 ms) (substituída: concluída em `runs/suplementar_a1`, D30)
- `fow_n16_P1_s3_arena_A1x1.05`: gerador de carga saturado (P99 do período 19.749725 ms) (substituída: concluída em `runs/suplementar_a1`, D30)
- `fow_n16_P1_s3_arena_A1x1.05`: gerador de carga saturado (P99 do período 19.735401 ms) (substituída: concluída em `runs/suplementar_a1`, D30)
- `fow_n16_P1_s3_arena_A1x1.05`: gerador de carga saturado (P99 do período 19.820611 ms) (substituída: concluída em `runs/suplementar_a1`, D30)
- `fow_n16_P3_s1_arena_A1x1.5`: gerador de carga saturado (P99 do período 19.342866 ms) (substituída: concluída em `runs/suplementar_a1`, D30)
- `fow_n16_P3_s1_arena_A1x1.5`: gerador de carga saturado (P99 do período 19.202076 ms) (substituída: concluída em `runs/suplementar_a1`, D30)
- `fow_n16_P3_s1_arena_A1x1.5`: gerador de carga saturado (P99 do período 19.338655 ms) (substituída: concluída em `runs/suplementar_a1`, D30)
- `fow_n16_P3_s1_arena_A1x1.05`: gerador de carga saturado (P99 do período 19.214226 ms) (substituída: concluída em `runs/suplementar_a1`, D30)
- `fow_n16_P3_s1_arena_A1x1.05`: gerador de carga saturado (P99 do período 19.269716 ms) (substituída: concluída em `runs/suplementar_a1`, D30)
- `fow_n16_P3_s1_arena_A1x1.05`: gerador de carga saturado (P99 do período 19.247005 ms) (substituída: concluída em `runs/suplementar_a1`, D30)

Dados: `metrics.csv` (uma linha por execução) e `pairs.csv` (pares FoW × global).
