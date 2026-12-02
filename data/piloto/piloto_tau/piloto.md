# Estudo piloto (Fase 7)

Campanhas: `runs/piloto_tau`. Gerado por `analysis/pilot.py`.

## 1. Invariância do custo ao perfil de rede

Regra (3.7.2): o P99 do tick de cada execução em P3 tem de ficar dentro da faixa (mínimo a máximo) das execuções em P1, na mesma carga e tratamento. Execuções com θ_m e τ padrão, telemetria completa.

| Carga | Tratamento | P1: P99 por semente (ms) | Faixa P1 | P3: P99 por semente (ms) | Dentro? |
|---|---|---|---|---|---|

## 2. Margem θ_m e horizonte τ por perfil

Atraso de exposição a mais = P95 FoW − P95 global no par (mesma carga, perfil, semente e mapa); H2b exige < 50 ms em **todos** os pares. Banda = kbps por cliente com FoW; Δbanda = FoW − global (C3 exige ≤ 0). Exposições = trios enviados só pela margem ou só pelo envelope.

### P3

| θ_m (°) | τ (ms) | Sementes | Exposição a mais, P95 (ms) | Omissão | Exp. margem | Exp. envelope | Banda (kbps) | Δbanda (kbps) | C1 P99 (ms) | Vazamentos |
|---|---|---|---|---|---|---|---|---|---|---|
| 90 | 250 | 1001,1002,1003 | 39.5, 36.2, 44.7 | 2.39% | 185609 | 86280 | 77.8 | -27.3, -27.4, -26.8 | 0.376 | 0 |

Menor θ_m com todos os pares < 50 ms e sem vazamento: **90°** (τ = 250 ms, banda 77.8 kbps, 3 par(es)).

## 3. Período de estabilização

Aquecimento = excesso do custo do tick no início em relação ao custo esperado pela carga de trabalho. FoW: cada segundo dividido pelo previsto por a·oclusos + b·visíveis + c (ajuste nos segundos depois de 30 s), porque o custo do filtro acompanha a cena; global: pela mediana depois de 30 s. Média entre as execuções da mesma carga e tratamento. Há aquecimento se, nos primeiros 30 s, a curva passar do maior desvio que ela mesma tem depois de 30 s (o ruído normal da execução); estabilização = segundo seguinte ao último em que isso acontece. Execuções com telemetria completa e sem ataque.

| Carga | Tratamento | Execuções | Desvio médio nos s 1–10 (%) | Maior excesso nos s 1–30 (%) | Ruído: desvio máx. depois de 30 s (%) | Estabiliza em (s) |
|---|---|---|---|---|---|---|
| 16 | fow | 3 | -1, -2, -2, 1, 6, -0, -2, -2, -5, 4 | 5.6 | 12.2 | 0 |
| 16 | global | 3 | 6, 0, 5, 2, -2, 3, 7, -0, -1, -3 | 9.9 | 8.9 | 16 |

**Maior período de estabilização:** 16 s (**o descarte de 10 s não basta**; propor 16 s).

## 4. Efeito do relevo (arena × mapa plano)

FoW e global, 16 agentes, P2a, θ_m e τ padrão. Divergência de Trajetória = maior P95 por agente (m) entre a posição aplicada pelo servidor e a do traço (analysis/divergence.py); mede o efeito de saltos e desníveis sob perda, já que os agentes não reagem.

| Mapa | Semente | Omissão (FoW) | Exposição a mais, P95 (ms) | Divergência P95 máx. (m) |
|---|---|---|---|---|

## 5. Perturbação da instrumentação

Mesmas condições (FoW, P1, θ_m e τ padrão), telemetria completa × mínima (só o registro do tempo de cada tick). Diferença relativa da média entre sementes.

| Carga | Telemetria | P99 do tick por semente (ms) | Média do P99 (ms) |
|---|---|---|---|


## 6. Capacidade da máquina e exclusões

| Carga | Execuções | Período de envio, P99 máx. (ms) | Máx. (ms) | Gerador válido em todas? | Disco por execução (MB) |
|---|---|---|---|---|---|
| 16 | 6 | 15.627 | 18.369 | sim | 74 |

Exclusões registradas: 0

