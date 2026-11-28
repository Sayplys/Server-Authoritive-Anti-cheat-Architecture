# Bancada experimental

Como preparar a máquina e rodar as campanhas (METODOLOGIA.md, 3.3.6, 3.5 e 3.7; decisões D5 e D19).

Há duas bancadas, escolhidas na especificação da campanha (`tools/orchestrator/campaigns/*.json`):

| | Desenvolvimento | Oficial (coleta) |
|---|---|---|
| Servidor | processo local, `taskset -c 2,3`, `GOMAXPROCS=2` | contêiner Docker, `--cpuset-cpus 2,3`, `--memory 2g`, `GOMAXPROCS=2` |
| Rede | `tools/netemu` (espaço de usuário) | `tc/netem` com IFB (`bench/netem.sh`) |
| PCAP | gravado pelo netemu | `tcpdump` em `docker0` e no `eth0` do contêiner (`bench/capture.sh`) |
| Root | não | sim |
| Uso | mini-campanha, testes da bancada | piloto (Fase 7) e campanhas (Fase 8) |

A bancada de desenvolvimento não vale para a coleta: o modelo de canal é o mesmo, mas a implementação não é o netem que a metodologia descreve e avalia (Jurgelionis et al., 2011), e a máquina não tem o isolamento da D5.

## 1. Preparação da máquina (uma vez, com root)

**1.1 Isolamento de CPU (D5).** Acrescente aos parâmetros do kernel e reinicie:

```
isolcpus=domain,2,3,8,9 nohz_full=2,3,8,9
```

Nesta máquina o boot é pelo systemd-boot: edite a linha `options` de `/boot/loader/entries/<entrada>.conf`. Depois do reinício, `cat /proc/cmdline` deve mostrar os dois parâmetros.

**1.2 Pacotes e módulos.**

```sh
sudo pacman -S --needed tcpdump
sudo modprobe ifb numifbs=0
sudo modprobe sch_netem
```

**1.3 Docker.** O usuário já está no grupo `docker`; falta o serviço:

```sh
sudo systemctl enable --now docker
docker build -f bench/server.Dockerfile -t fpsac-server .
```

**1.4 Permissão para o orquestrador.** O orquestrador chama `bench/netem.sh` e `bench/capture.sh` com `sudo -n`. Para não pedir senha a cada execução, crie `/etc/sudoers.d/fpsac` (com `sudo visudo -f /etc/sudoers.d/fpsac`):

```
eu ALL=(root) NOPASSWD: /home/eu/projects/faculdade/tcc/server-side-anti-cheat-fps-game/bench/netem.sh, /home/eu/projects/faculdade/tcc/server-side-anti-cheat-fps-game/bench/capture.sh
```

Atenção: como os scripts pertencem ao seu usuário, quem puder editá-los ganha root. Numa máquina de uso pessoal, prefira copiá-los para um diretório do root (`/usr/local/sbin/`) e apontar a regra para lá, ou remover a regra ao fim da coleta.

## 2. Antes de cada sessão de coleta (com root)

```sh
echo performance | sudo tee /sys/devices/system/cpu/cpu*/cpufreq/scaling_governor
echo 0 | sudo tee /sys/devices/system/cpu/cpufreq/boost
```

Feche programas pesados; deixe as CPUs 8 e 9 sem carga (são as irmãs SMT do servidor). O orquestrador registra o ambiente em `env.json` e o relatório aponta qualquer desvio da D5 (governador, boost, isolamento, árvore git suja).

## 3. Calibração da rede (piloto, Fase 7)

```sh
python3 -I tools/orchestrator/orchestrate.py calibrate tools/orchestrator/campaigns/oficial.json runs/calibracao --n 3000
```

Mede o atraso de base da bancada (perfil P0, sem emulação) e, para cada perfil, 3.000 datagramas por sentido com a sonda (`tools/probe`), comparando o realizado com o nominal (±10%, descontada a base). Se algum perfil sair da tolerância, ajuste `bench/profiles.json` e repita; registre a configuração final (`runs/calibracao/calibration.json`). Para conferir os parâmetros que o `tc` vai receber, sem root: `bench/netem.sh args P2a`.

## 4. Campanhas

```sh
python3 -I tools/orchestrator/orchestrate.py run tools/orchestrator/campaigns/oficial.json runs/oficial
python3 -I analysis/report.py runs/oficial
```

`oficial.json` tem as 288 execuções da Tabela 3.9 (D 100, R 60, S 108, sensibilidade 10, relevo 10), em ordem aleatorizada pela semente mestre. Antes da primeira execução, a sonda confere cada perfil (200 datagramas); se o RTT de algum divergir mais de 10% do nominal, o lote é invalidado. Cada execução segue as 6 etapas de 3.7.3 e é registrada em `runs/oficial/state.jsonl`. Se a coleta for interrompida, o mesmo comando retoma de onde parou; execuções com dados inválidos são repetidas até `max_attempts` vezes, e o motivo fica registrado.

Para gravar PCAP nas duas pontas, acrescente `"pcap": true` à especificação: cada execução ganha `client.pcap`, `server.pcap` e `network_realized.json` (perda e atraso realizados por sentido, `analysis/pcap_pair.py`). Com 16 agentes, conte ~60 MB por execução.

## 5. Mini-campanha (sem root)

```sh
make minicampaign
```

18 execuções de 30 s (tratamentos FoW e global, 4 e 16 agentes, P1 e P3, duas sementes de piloto, e uma célula com ataque), do plano ao relatório (`runs/mini/report.md`). Serve para validar a bancada e o pipeline, não como coleta.
