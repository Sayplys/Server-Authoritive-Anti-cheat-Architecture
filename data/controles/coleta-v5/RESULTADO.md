# Controles positivos e servidor oficial sob ataque

Traço de 4 agentes, semente 1, 640 ticks; atacante = agente 0. Gerado por `tools/controls/run_controls.py`.

| Ataque | Magnitude | Defesa desativada no controle | Detecção exigida | Controle | Oficial (FoW) |
|---|---|---|---|---|---|
| A1 | 1.05 | `passo-fixo` | 2 | detectado (422 violações) | passa, 0 vazamentos, FP 0 |
| A1 | 1.5 | `passo-fixo` | 2 | detectado (345 violações) | passa, 0 vazamentos, FP 0 |
| A1 | 2 | `passo-fixo` | 2 | detectado (370 violações) | passa, 0 vazamentos, FP 0 |
| A1 | 10 | `passo-fixo` | 2 | detectado (159 violações) | passa, 0 vazamentos, FP 0 |
| A2 | 1.05 | `normalizacao` | 2 | detectado (519 violações) | passa, 0 vazamentos, FP 0 |
| A2 | 1.5 | `normalizacao` | 2 | detectado (464 violações) | passa, 0 vazamentos, FP 0 |
| A2 | 2 | `normalizacao` | 2 | detectado (405 violações) | passa, 0 vazamentos, FP 0 |
| A2 | 10 | `normalizacao` | 2 | detectado (170 violações) | passa, 0 vazamentos, FP 0 |
| A3 | 2 | `limite-comandos` | 4 | detectado (666 violações) | passa, 0 vazamentos, FP 0 |
| A3 | 5 | `limite-comandos` | 4 | detectado (643 violações) | passa, 0 vazamentos, FP 0 |
| A3 | 10 | `limite-comandos` | 4 | detectado (663 violações) | passa, 0 vazamentos, FP 0 |
| A4 | — | `posicao` | 2 | detectado (18 violações); outras: 1: 303, 3: 56 | passa, 0 vazamentos, FP 0 |
| A5 | — | `colisao` | 3 | detectado (645 violações); outras: 1: 158 | passa, 0 vazamentos, FP 0 |
| A6 | — | `sequencia` | 5 | detectado (159 violações) | passa, 0 vazamentos, FP 0 |
| A7 | — | `sanitizacao` | 1 | detectado (647 violações) | passa, 0 vazamentos, FP 0 |
| A9 | — | `limite-angular` | 6 | detectado (640 violações) | passa, 0 vazamentos, FP 0 |
| A10 | — | `apoio-salto` | 7 | detectado (661 violações); outras: 1: 534 | passa, 0 vazamentos, FP 0 |
| A8 | — | FoW (`-fow` ausente) | vazamento | detectado (488 vazamentos) | passa, 0 vazamentos, FP 0 |
| A11 | 6 | `cadencia` | 8 | detectado (426 violações) | passa, 0 vazamentos, FP 0 |
| A11 | 3 | `cadencia` | 8 | detectado (533 violações) | passa, 0 vazamentos, FP 0 |
| A11 | 1 | `cadencia` | 8 | detectado (960 violações) | passa, 0 vazamentos, FP 0 |
| A12 | 1 | `acerto-servidor` | 9 | detectado (92 violações) | passa, 0 vazamentos, FP 0 |
| A12 | 2 | `acerto-servidor` | 9 | detectado (9 violações) | passa, 0 vazamentos, FP 0 |

**Resultado:** todos os controles detectados e o oficial passa em todas as variantes.
