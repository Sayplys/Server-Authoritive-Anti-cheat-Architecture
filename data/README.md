# Resultados derivados das campanhas

Esta pasta guarda os resultados de cada execução usados no Capítulo 4 do TCC: as saídas dos oráculos, os resumos do servidor e dos agentes, a rede aplicada e os relatórios de cada campanha. Com eles, cada número das tabelas e figuras pode ser conferido sem refazer a coleta.

Ficam de fora os registros brutos: os logs binários do servidor e dos agentes (`server.log.bin`, `send.log.bin`, `agents.log.bin`, formato em `protocol/LOGS.md`), as capturas de pacotes e os traços, cerca de 45 GB no total. Os traços se regeneram pela semente (`make traces`) e são conferidos pelo `MANIFEST.sha256` de cada pasta em `traces/`. Os logs binários ficam disponíveis sob pedido. Como `analysis/report.py`, `analysis/etapas.py` e os oráculos leem os logs binários, os arquivos `metrics.csv`, `pairs.csv`, `etapas.csv`, `integrity.json` e `confidentiality.json` desta pasta são saídas, e não podem ser refeitos só com o que está aqui.

## Campanhas

| Pasta | Campanha (TCC, Tabelas 3.9 e 4.1) | Commit (tag) | Execuções |
|---|---|---|---|
| `rede_realizada/` | Portão de rede: rede realizada sob carga, com captura (Tabela 4.2) | 2e5d49f (`coleta-v2`) | 4 |
| `campanha_m/` | M: escolha da margem θ_m por perfil (Figura 4.1) | 2e5d49f (`coleta-v2`) | 120 |
| `oficial/` | Coleta oficial: D, S, sensibilidade e relevo | 2e5d49f (`coleta-v2`) | 528 (504 válidas; as 24 do A1 foram excluídas pelo gerador de carga, D30) |
| `suplementar_a1/` | Suplementar do A1, que repõe as 24 execuções excluídas | ad3ce7d (`coleta-v3`) | 24 |
| `coleta_final/` | Relatório que junta `oficial/` e `suplementar_a1/` com as mesmas regras (Tabela 4.5 e Figuras 4.2, 4.3 e 4.5) o tempo de cada etapa do tick na campanha D (Figura 4.4, `analysis/etapas.py`) e o custo do filtro por par testado (Figura 4.6) | 97d0677 | — |
| `portao_p2r/` | Portão do perfil P2r: rede realizada com perda em rajada, com captura nas duas pontas (Tabela 4.2) | 697e10f (`coleta-v5`) | 1 |
| `suplementar_revisao/` | Suplementar da revisão: P2r nos dois tratamentos e os dois fatores da sensibilidade, `fow3e` (3 pontos com envelope) e `fowne` (10 pontos sem envelope) (Seção 4.7, Tabelas 4.8 e 4.9, Figura 4.8) | 697e10f (`coleta-v5`) | 40 |
| `suplementar_combate/` | Suplementar de combate, com o registro de disparos ligado e os ataques A11 e A12 (Seção 4.8) | 3b187c3³ | 110 (111 tentativas; uma repetida, Seção 4.1.2) |
| `piloto/` | Estudo piloto (Seções 3.7.2 e 4.2): `piloto/` (64), `piloto_confirmacao/` (9), `piloto_tau/` (6), `piloto_pcap/` (2) e a calibração da rede (`calibracao/`) | 06de530, 6c1bd38, 82b9310 | 81 |
| `controles/coleta-v1/` | Controles positivos rodados logo depois da tag `coleta-v1` (servidor igual ao da `coleta-v2`); a tabela de resultado está em `controles/coleta-v1.log` | 719e8f1 (`coleta-v1`)¹ | 18 variantes × controle e oficial |
| `controles/coleta-v3/` | Os mesmos controles refeitos com o gerador corrigido | ad3ce7d (`coleta-v3`)¹ | 18 variantes × controle e oficial |
| `controles/coleta-v5/` | Os controles refeitos antes das campanhas suplementares, com os de A11 e A12; a tabela de resultado está em `controles/coleta-v5/RESULTADO.md` | 697e10f (`coleta-v5`)¹ | 23 variantes × controle e oficial |
| `sentinelas/` | Varredura de memória do cliente Unity com sentinelas (Seção 4.4; roteiro em `tools/memscan/memscan.py`): resultado da varredura (`memscan_*.json`) e resumo do servidor (`summary_*.json`), com FoW e sem ele (controle positivo) | servidor `coleta-v4`²; cliente Unity compilado antes de 079c1b7 | 2 |

O commit de cada campanha está em `env.json` (`git_commit`, com `git_dirty` falso em todas).

¹ Os controles não gravam o commit; a versão vem da data da bateria, logo depois de cada tag.

² Ensaio manual, sem `env.json`: servidor e agentes compilados da tag `coleta-v4` (a árvore só tinha a mais `analysis/etapas.py` e arquivos de `data/`, fora do código Go), cena fixa de `bin/sentinelfixture` (4 jogadores, 1.280 ticks) e executável Linux do cliente. O commit 079c1b7, posterior à compilação do cliente, só renomeia constantes dos logs, com os mesmos bytes gravados.

³ Commit seguinte à tag `coleta-v5`, que só acrescenta `data/coleta_final/custo_par.csv` e a linha dele neste arquivo; o código é o da tag. Em `suplementar_combate/state.jsonl`, a primeira tentativa de `fow_n16_P1_s3_arena_A11x6_cb` aparece excluída, com o motivo: outro processo carregou a máquina durante 20 s dela. A pasta dessa tentativa não foi exportada.

## Arquivos

Por campanha:

- `env.json`: ambiente da bancada (CPU, kernel, isolamento dos núcleos, governador, versões, commit) e a especificação da campanha;
- `plan.json`: as execuções na ordem sorteada pela semente mestre;
- `state.jsonl`: cada tentativa, com o estado e o motivo de exclusão;
- `probe/`: a sonda de rede antes de cada lote e o `qdisc` aplicado;
- `check.json` (só no portão): o resultado do portão por perfil;
- `*.log` e `piloto.md`: saídas do orquestrador, da escolha de θ_m e do piloto;
- `margins.json` ou `margens.json`: θ_m por perfil (escolhido pela campanha M);
- `metrics.csv`, `pairs.csv`, `report.md` e `figs/`: saídas de `analysis/report.py`.
- `etapas.csv` e `etapas_resumo.csv` (só em `coleta_final/`): tempo de recepção, simulação, filtro e envio por execução e por tratamento e carga, saídas de `analysis/etapas.py`.
- `custo_par.csv` (só em `coleta_final/`): custo do filtro por par testado nas 200 execuções FoW da campanha D. Para cada execução, o tempo do filtro em cada tick, depois dos 640 ticks iniciais, é ajustado por mínimos quadrados, sem constante, ao número de pares em cada estado (visível, na margem, no envelope, ocluso e fora do campo de visão), lidos de `server.log.bin`. As colunas `us_*` dão o custo de um par em cada estado (µs), as `fatia_*` a fração dos pares em cada estado, `us_por_par` o custo médio por par e `r2_por_tick` o R² do ajuste.

Por execução (`runs/<id>/`, com o id no formato `<tratamento>_n<agentes>_<perfil>_s<semente>_<mapa>[_<ataque>]`):

- `config.json`: configuração da execução;
- `summary.json`: resumo do servidor (contadores por jogador, estados do filtro);
- `agents.json`: resumo dos agentes (período de envio, ataque e seus contadores);
- `integrity.json` e `confidentiality.json`: saídas dos oráculos;
- `qdisc.txt`: a configuração do netem aplicada;
- `network_realized.json` (só no portão): atraso, desvio e perda medidos por captura;
- `*.out` e `divergence.json` (nos controles): saída dos oráculos e da verificação de cada controle.

Os caminhos dentro dos arquivos são relativos à raiz do repositório e apontam para `runs/<campanha>/`, onde os dados foram gerados; aqui eles estão em `data/<pasta>/`, conforme a tabela acima. O nome da máquina e a linha de boot do kernel foram removidos do `env.json` e do `config.json`.
