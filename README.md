# Servidor autoritativo com Fog of War para FPS

Bancada experimental de um Trabalho de Conclusão de Curso que avalia se um **servidor estritamente autoritativo com filtro de visibilidade (Fog of War, FoW)** é viável como defesa contra trapaças em jogos de tiro em primeira pessoa (FPS).

Duas classes de trapaça motivam o trabalho:

- **Trapaças cinemáticas** (speed hack, teleporte, command banking, ângulos impossíveis): o cliente manda só entradas, e o servidor simula o movimento e rejeita o que é fisicamente impossível.
- **Wallhack/ESP**: o servidor só envia a um jogador os oponentes que ele poderia ver. O que não chega à máquina do trapaceiro não pode ser lido da memória dele.

O experimento compara a **mesma base de código** com o filtro ligado (FoW) e desligado (estado global), sob carga gerada por agentes sintéticos e rede emulada. Não há jogadores humanos.

## Hipóteses

| | Pergunta | Evidência |
|---|---|---|
| H1 | O servidor mantém a integridade cinemática? | Zero violações das 7 invariantes (9 com o combate da campanha suplementar, D31) e nenhum falso positivo em agentes legítimos |
| H2a | O filtro impede o vazamento de posição? | Zero vazamentos em todos os perfis de rede |
| H2b | O filtro prejudica o jogador honesto? | Atraso de exposição a mais (FoW − global) com P95 < 50 ms |
| H3 | O custo de CPU cabe no tick? | P99 do tick com FoW ≤ 4,69 ms; FoW não perde mais ticks que o global |
| H4 | O custo de rede é aceitável? | Banda por cliente com FoW ≤ global; latência de resposta com no máximo 1 tick a mais |

A hipótese geral só se sustenta se todas valerem juntas na carga nominal (16 agentes, 64 Hz). A justificativa de cada limite e as decisões de projeto (D1, D2, …, citadas nos comentários do código) ficam na documentação do TCC, fora deste repositório.

## Componentes

```
agentes headless (Go) ──UDP──▶ [rede emulada: netem ou netemu] ──UDP──▶ servidor autoritativo (Go, 64 Hz)
cliente Unity (C#)   ──UDP──▶                                          │
                                                                        ├─ simulação cinemática + buffer de entrada
                                                                        ├─ filtro FoW (frustum, 10 raios, envelopes)
                                                                        └─ logs binários ──▶ oráculos (Python) ──▶ análise
```

- **Servidor** (`server/`): laço de 64 Hz, simulação cinemática com colisão AABB, buffer de entrada com limite de comandos por tick, snapshots com codificação delta e filtro FoW ligado por `-fow`, sem recompilar. Os logs autoritativos são gravados por uma goroutine separada. O binário de controle (`-tags vulnerable`) desliga cada defesa isoladamente, para os controles positivos.
- **Protocolo** (`protocol/`): UDP próprio, binário little-endian com tamanho exato por tipo de pacote e 33 vetores de teste. Python e C# o implementam só a partir da especificação.
- **Agentes** (`tools/agents/`): clientes headless que reproduzem traços de comandos determinísticos, com self-prediction, e podem injetar os ataques A1–A7, A9 e A10. O A8 (ESP) é medido pelo oráculo de confidencialidade.
- **Oráculos** (`oracles/`): verificadores independentes do servidor. Não compartilham código com ele, só a especificação, o mapa e os logs.
  - `integrity.py` confere as 7 invariantes cinemáticas e, com `-combat` (D31), a cadência (8) e o resultado de cada disparo por line trace (9).
  - `confidentiality.py` confere vazamentos, omissão indevida e atraso de exposição.
- **Cliente Unity** (`client/`): Unity 6. Predição e reconciliação, interpolação, modo replay de traço e medição de latência input-to-display. O núcleo em C# puro é testado fora do Editor.
- **Bancada** (`bench/`, `tools/orchestrator/`): duas versões.
  - **Oficial:** servidor em contêiner Docker com CPUs isoladas, e `tc/netem` com IFB.
  - **Desenvolvimento:** sem root, com processo local e o emulador em espaço de usuário `tools/netemu`.

  O orquestrador roda as campanhas em ordem aleatorizada, retoma execuções interrompidas e registra o ambiente.
- **Análise** (`analysis/`): verificação de cada execução, atraso e perda realizados a partir de PCAP, o relatório da campanha (critérios C1–C5, hipóteses H1–H4, pares FoW × global, boxplots) e o tempo de cada etapa do tick (`etapas.py`).

## Estrutura do repositório

| Pasta | Conteúdo |
|---|---|
| `server/cmd/server` | Servidor oficial (e o de controle, com `-tags vulnerable`) |
| `server/cmd/sentinelfixture` | Cena fixa para o ensaio de varredura de memória |
| `server/internal/` | Laço do jogo, buffer de entrada, filtro FoW, telemetria |
| `internal/` | Código Go compartilhado por servidor e ferramentas: protocolo, geometria, simulação, mapa, navegação, traços, visão delta |
| `tools/agents` | Agentes headless e ataques |
| `tools/tracegen`, `tools/mapgen` | Geração determinística de traços e do mapa |
| `tools/netemu`, `tools/probe` | Emulador de rede sem root e sonda de atraso e perda |
| `tools/orchestrator` | Orquestrador e especificações das campanhas (`campaigns/*.json`) |
| `tools/controls` | Controles positivos (cada defesa desligada sob o ataque correspondente) |
| `tools/replay`, `tools/mapview`, `tools/memscan` | Replay em HTML, desenho do mapa em SVG e varredura de memória do cliente |
| `oracles/` | Oráculos de integridade e confidencialidade e seus testes |
| `analysis/` | Verificação, PCAP e relatório |
| `bench/` | Dockerfile do servidor, netem com IFB, captura, perfis de rede (Tabela 3.5) |
| `protocol/` | `SPEC.md` (protocolo), `LOGS.md` (logs), `TRACES.md` (traços), vetores de teste |
| `maps/` | Arena com três níveis e a variante plana |
| `traces/` | Manifestos SHA-256 dos traços; os traços são regerados pela semente |
| `client/` | Projeto Unity e testes do C# fora do Editor |
| `data/` | Resultados derivados das campanhas do TCC, sem os logs binários ([`data/README.md`](data/README.md)) |

Saídas locais (`bin/`, `runs/`, `*.trace`, `*.pcap`) ficam fora do git. A configuração da máquina da bancada oficial (CPUs, memória) também fica fora do repositório (decisão D20) e é passada ao orquestrador por `--machine` ou `FPSAC_MACHINE`.

## Como rodar

Veja [`SETUP.md`](SETUP.md): requisitos, instalação em Linux e Windows, uma execução de exemplo, mini-campanha, cliente Unity e bancada oficial.

Resumo, em Linux:

```sh
make check          # vet, build, testes Go e dos oráculos
make traces         # regera os traços (confira com git status traces/)
make minicampaign   # 18 execuções curtas, do plano ao relatório, sem root
```

## Reprodutibilidade

- Traços determinísticos: mesma semente, mesmo arquivo, conferido pelo `MANIFEST.sha256` de cada pasta.
- A perda emulada usa a semente do traço, então os pares FoW × global veem a mesma sequência de perdas.
- Cada campanha registra o ambiente (`env.json`: kernel, isolamento, governador, versões, commit e árvore suja), e o relatório aponta os desvios.
- Os resultados de cada execução das campanhas (saídas dos oráculos, resumos, relatórios) estão em `data/`, ligados ao commit de cada campanha; os logs binários, de cerca de 45 GB, ficam fora do repositório.
- A coleta oficial só vale com o código congelado numa tag git. Qualquer correção depois dela exige nova tag e a repetição das campanhas afetadas.
