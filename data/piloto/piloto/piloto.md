# Estudo piloto (Fase 7)

Campanhas: `runs/piloto`. Gerado por `analysis/pilot.py`.

## 1. Invariância do custo ao perfil de rede

Regra (3.7.2): o P99 do tick de cada execução em P3 tem de ficar dentro da faixa (mínimo a máximo) das execuções em P1, na mesma carga e tratamento. Execuções com θ_m e τ padrão, telemetria completa.

| Carga | Tratamento | P1: P99 por semente (ms) | Faixa P1 | P3: P99 por semente (ms) | Dentro? |
|---|---|---|---|---|---|
| 16 | fow | 0.344, 0.354, 0.373 | 0.344–0.373 | 0.356, 0.336, 0.366 | **não** |
| 16 | global | 0.096, 0.096, 0.095 | 0.095–0.096 | 0.096, 0.095, 0.096 | sim |
| 32 | fow | 1.286, 1.234, 1.264 | 1.234–1.286 | 1.272, 1.262, 1.263 | sim |
| 32 | global | 0.210, 0.206, 0.208 | 0.206–0.210 | 0.210, 0.210, 0.208 | **não** |

**Resultado:** a invariância **não** vale; pela regra, a campanha D é refeita cruzando os 4 perfis (400 execuções).

## 2. Margem θ_m e horizonte τ por perfil

Atraso de exposição a mais = P95 FoW − P95 global no par (mesma carga, perfil, semente e mapa); H2b exige < 50 ms em **todos** os pares. Banda = kbps por cliente com FoW; Δbanda = FoW − global (C3 exige ≤ 0). Exposições = trios enviados só pela margem ou só pelo envelope.

### P1

| θ_m (°) | τ (ms) | Sementes | Exposição a mais, P95 (ms) | Omissão | Exp. margem | Exp. envelope | Banda (kbps) | Δbanda (kbps) | C1 P99 (ms) | Vazamentos |
|---|---|---|---|---|---|---|---|---|---|---|
| 15 | 51.25 | 1001,1002,1003 | 27.4, 14.8, 19.1 | 0.49% | 33722 | 29083 | 71.6 | -26.4, -25.5, -26.8 | 0.373 | 0 |
| 30 | 51.25 | 1001 | 12.4 | 0.34% | 66054 | 30713 | 73.5 | -25.5 | 0.348 | 0 |
| 60 | 51.25 | 1001 | 12.7 | 0.34% | 122261 | 35026 | 75.2 | -23.9 | 0.360 | 0 |
| 90 | 51.25 | 1001 | 12.3 | 0.33% | 163907 | 37911 | 76.3 | -22.8 | 0.371 | 0 |
| 120 | 51.25 | 1001 | 11.7 | 0.33% | 204784 | 40530 | 77.4 | -21.6 | 0.380 | 0 |

Menor θ_m com todos os pares < 50 ms e sem vazamento: **15°** (τ = 51.25 ms, banda 71.6 kbps, 3 par(es)).

### P2a

| θ_m (°) | τ (ms) | Sementes | Exposição a mais, P95 (ms) | Omissão | Exp. margem | Exp. envelope | Banda (kbps) | Δbanda (kbps) | C1 P99 (ms) | Vazamentos |
|---|---|---|---|---|---|---|---|---|---|---|
| 15 | 81.25 | 1001,1002,1003 | 44.6, 44.4, 45.3 | 1.18% | 41085 | 36454 | 74.0 | -29.0, -28.5, -28.5 | 0.361 | 0 |
| 30 | 81.25 | 1001 | 22.6 | 0.62% | 74898 | 38347 | 75.2 | -28.1 | 0.363 | 0 |
| 60 | 81.25 | 1001 | 8.3 | 0.43% | 140063 | 45577 | 77.5 | -25.9 | 0.374 | 0 |
| 90 | 81.25 | 1001 | 8.5 | 0.39% | 185177 | 48956 | 78.8 | -24.6 | 0.361 | 0 |
| 120 | 81.25 | 1001 | 10.8 | 0.44% | 230417 | 52315 | 79.9 | -23.5 | 0.372 | 0 |

Menor θ_m com todos os pares < 50 ms e sem vazamento: **15°** (τ = 81.25 ms, banda 74.0 kbps, 3 par(es)).

### P2b

| θ_m (°) | τ (ms) | Sementes | Exposição a mais, P95 (ms) | Omissão | Exp. margem | Exp. envelope | Banda (kbps) | Δbanda (kbps) | C1 P99 (ms) | Vazamentos |
|---|---|---|---|---|---|---|---|---|---|---|
| 15 | 81.25 | 1001,1002,1003 | 44.5, 42.7, 45.5 | 1.28% | 40758 | 32484 | 72.0 | -30.1, -30.0, -30.0 | 0.367 | 0 |
| 30 | 81.25 | 1001 | 21.7 | 0.66% | 82939 | 36785 | 74.1 | -28.1 | 0.362 | 0 |
| 60 | 81.25 | 1001 | 9.0 | 0.50% | 137908 | 39546 | 75.0 | -27.2 | 0.378 | 0 |
| 90 | 81.25 | 1001 | 9.3 | 0.56% | 187168 | 44073 | 77.3 | -24.9 | 0.364 | 0 |
| 120 | 81.25 | 1001 | 9.5 | 0.49% | 244831 | 49469 | 79.6 | -22.6 | 0.369 | 0 |

Menor θ_m com todos os pares < 50 ms e sem vazamento: **15°** (τ = 81.25 ms, banda 72.0 kbps, 3 par(es)).

### P3

| θ_m (°) | τ (ms) | Sementes | Exposição a mais, P95 (ms) | Omissão | Exp. margem | Exp. envelope | Banda (kbps) | Δbanda (kbps) | C1 P99 (ms) | Vazamentos |
|---|---|---|---|---|---|---|---|---|---|---|
| 15 | 181.25 | 1001,1002,1003 | 132.7, 132.1, 131.6 | 5.64% | 36557 | 46303 | 72.6 | -32.5, -32.0, -32.5 | 0.366 | 0 |
| 30 | 181.25 | 1001 | 103.4 | 4.45% | 60778 | 48642 | 73.1 | -32.0 | 0.366 | 0 |
| 60 | 181.25 | 1001 | 53.0 | 2.55% | 130548 | 60635 | 75.8 | -29.3 | 0.372 | 0 |
| 90 | 181.25 | 1001 | 47.7 | 2.53% | 155614 | 63633 | 76.1 | -29.0 | 0.363 | 0 |
| 120 | 181.25 | 1001 | 45.9 | 2.55% | 213183 | 75604 | 78.3 | -26.9 | 0.368 | 0 |

Menor θ_m com todos os pares < 50 ms e sem vazamento: **90°** (τ = 181.25 ms, banda 76.1 kbps, 1 par(es)).

## 3. Período de estabilização

Aquecimento = excesso do custo do tick no início em relação ao custo esperado pela carga de trabalho. FoW: cada segundo dividido pelo previsto por a·oclusos + b·visíveis + c (ajuste nos segundos depois de 30 s), porque o custo do filtro acompanha a cena; global: pela mediana depois de 30 s. Média entre as execuções da mesma carga e tratamento. Há aquecimento se, nos primeiros 30 s, a curva passar do maior desvio que ela mesma tem depois de 30 s (o ruído normal da execução); estabilização = segundo seguinte ao último em que isso acontece. Execuções com telemetria completa e sem ataque.

| Carga | Tratamento | Execuções | Desvio médio nos s 1–10 (%) | Maior excesso nos s 1–30 (%) | Ruído: desvio máx. depois de 30 s (%) | Estabiliza em (s) |
|---|---|---|---|---|---|---|
| 16 | fow | 31 | -3, -4, -4, 6, -1, -3, -6, -6, -4, -3 | 6.0 | 13.4 | 0 |
| 16 | global | 15 | 1, 1, 2, -0, -2, 1, -1, 2, 2, -1 | 2.5 | 3.5 | 0 |
| 32 | fow | 6 | 4, -1, -3, -1, 3, 0, -1, -3, -1, -6 | 4.5 | 7.2 | 0 |
| 32 | global | 6 | 2, -1, 1, -2, -5, -0, -2, -0, -0, 1 | 4.1 | 6.2 | 0 |

**Maior período de estabilização:** 0 s (o descarte de 10 s basta).

## 4. Efeito do relevo (arena × mapa plano)

FoW e global, 16 agentes, P2a, θ_m e τ padrão. Divergência de Trajetória = maior P95 por agente (m) entre a posição aplicada pelo servidor e a do traço (analysis/divergence.py); mede o efeito de saltos e desníveis sob perda, já que os agentes não reagem.

| Mapa | Semente | Omissão (FoW) | Exposição a mais, P95 (ms) | Divergência P95 máx. (m) |
|---|---|---|---|---|
| arena | 1001 | 1.20% | 44.6 | 24.900 |
| arena | 1002 | 1.10% | 44.4 | 21.500 |
| arena | 1003 | 1.23% | 45.3 | 30.600 |
| arena_flat | 1001 | 1.30% | 44.7 | 23.900 |
| arena_flat | 1002 | 1.39% | 46.1 | 25.000 |
| arena_flat | 1003 | 1.42% | 45.1 | 35.100 |

## 5. Perturbação da instrumentação

Mesmas condições (FoW, P1, θ_m e τ padrão), telemetria completa × mínima (só o registro do tempo de cada tick). Diferença relativa da média entre sementes.

| Carga | Telemetria | P99 do tick por semente (ms) | Média do P99 (ms) |
|---|---|---|---|
| 16 | full | 0.344, 0.354, 0.373 | 0.357 |
| 16 | minimal | 0.347, 0.351, 0.371 | 0.356 |
| 32 | full | 1.286, 1.234, 1.264 | 1.261 |
| 32 | minimal | 1.274, 1.212, 1.264 | 1.250 |

- 16 agentes: a instrumentação completa muda o P99 em +0.3% (+0.001 ms).
- 32 agentes: a instrumentação completa muda o P99 em +0.9% (+0.011 ms).

## 6. Capacidade da máquina e exclusões

| Carga | Execuções | Período de envio, P99 máx. (ms) | Máx. (ms) | Gerador válido em todas? | Disco por execução (MB) |
|---|---|---|---|---|---|
| 16 | 46 | 15.628 | 17.536 | sim | 73 |
| 32 | 12 | 15.626 | 18.318 | sim | 190 |

Exclusões registradas: 0

