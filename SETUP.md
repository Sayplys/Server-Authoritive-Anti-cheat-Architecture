# Setup e execução

Como preparar o ambiente em Linux ou Windows e rodar o projeto, de uma execução isolada até as campanhas. O que é cada componente está no [`README.md`](README.md).

## O que roda onde

| | Linux | Windows nativo | Windows + WSL2 |
|---|---|---|---|
| Build e testes Go, oráculos | sim | sim | sim |
| Servidor, agentes, traços, replay, mapa | sim | sim | sim |
| Cliente Unity e testes do C# | sim | sim | Unity no Windows |
| Orquestrador, mini-campanha, controles positivos | sim | **não** | sim |
| Sonda (`tools/probe`), emulador (`tools/netemu`) | sim | sonda **não** | sim |
| Varredura de memória (`tools/memscan`) | sim | **não** | **não** (só processos do WSL) |
| **Bancada oficial** (Docker + netem, coleta) | **sim** | **não** | **não** |

O orquestrador usa `taskset`, `/proc` e sinais POSIX. A sonda precisa do `CLOCK_MONOTONIC` comum a processos e contêineres. A bancada oficial precisa de `tc/netem`, IFB, isolamento de CPU no boot e Docker nativo. Para a coleta, use Linux nativo numa máquina dedicada.

## Requisitos

| Ferramenta | Versão | Para quê |
|---|---|---|
| Go | ≥ 1.27.3 (`go.mod`) | Servidor, agentes e ferramentas |
| Python 3 | testado com 3.14 | Oráculos, análise e orquestrador |
| numpy | qualquer recente | `oracles/confidentiality.py` (os outros scripts usam só a biblioteca padrão) |
| make | GNU make | Atalhos do `Makefile` (opcional no Windows) |
| Git | | |
| Unity | 6000.6.0f1 (`client/ProjectSettings/ProjectVersion.txt`), pelo Unity Hub | Cliente; o SDK .NET embutido no Editor roda os testes do C# |
| Docker, tcpdump, iproute2 (`tc`), sudo | | Só na bancada oficial |

---

## Linux

### 1. Instalação

Arch Linux:

```sh
sudo pacman -S --needed go python python-numpy make git
```

Debian/Ubuntu: o Go dos repositórios costuma ser antigo, então instale o ≥ 1.27.3 de <https://go.dev/dl/>. Depois:

```sh
sudo apt install python3 python3-numpy make git
```

O Unity Hub está em <https://unity.com/download>. Instale nele o Editor 6000.6.0f1. Os scripts procuram o Editor em `~/Unity/Hub/Editor/`. Se ele estiver em outro lugar, defina `UNITY_EDITOR` (pasta `.../Editor`) ou `DOTNET` (o `dotnet` em `Editor/Data/DotNetSdk/`).

### 2. Build e testes

Na raiz do repositório:

```sh
make check          # go vet (oficial e controle), build em bin/, testes Go e testes dos oráculos
```

### 3. Traços

Os traços (`*.trace`) não são versionados: são regerados pela semente, e o repositório guarda só o `MANIFEST.sha256` de cada pasta.

```sh
make traces         # arena 2–32 agentes × sementes 1–10, arena plana, piloto (1001–1003)
git status traces/  # nada modificado = traços idênticos aos do manifesto
```

### 4. Uma execução isolada

Um teste curto: 4 agentes, 10 s, rede ideal, FoW ligado.

```sh
bin/tracegen -map maps/arena.json -agents 4 -seeds 1 -ticks 640 -out runs/exemplo
bin/server -fow -map maps/arena.json -trace runs/exemplo/n4_s1.trace -log runs/exemplo/run &
bin/agents -trace runs/exemplo/n4_s1.trace -map maps/arena.json -log runs/exemplo/run
```

Com `-trace`, o servidor espera os agentes do traço entrarem, roda a duração dele e termina. Sem `-fow`, o modo é o estado global. Depois, a verificação e os oráculos:

```sh
python3 -I analysis/check_run.py runs/exemplo/run runs/exemplo/n4_s1.trace   # integridade dos dados e C1/C5
python3 -I oracles/integrity.py runs/exemplo/run maps/arena.json              # H1: 7 invariantes (9 com -combat)
python3 -I oracles/confidentiality.py runs/exemplo/run maps/arena.json        # H2: vazamentos, omissão, atraso
python3 -I tools/replay/replay.py runs/exemplo/run maps/arena.json runs/exemplo/replay.html
python3 tools/mapview/mapview.py maps/arena.json runs/mapa.svg                # o mapa, visto de cima
```

Com um ataque, por exemplo o speed hack A1 no agente 0: `bin/agents ... -attack A1`. Os parâmetros estão em `tools/agents/attack.go` e na decisão D14.

### 5. Bancada de desenvolvimento (sem root)

```sh
make minicampaign                                # 18 execuções de 30 s, relatório em runs/mini/report.md
make controls                                    # controles positivos: cada defesa desligada sob o ataque (~2 min)
make calibrate-emu                               # calibra o emulador em espaço de usuário (3.000 datagramas por perfil)
```

Sem configuração de máquina, nada é fixado em CPU e o relatório registra o desvio. Para fixar CPUs, passe um JSON da máquina (ver [Configuração da máquina](#configuração-da-máquina)):

```sh
make minicampaign MACHINE=/caminho/maquina.json
```

### 6. Cliente Unity

Os testes do C# rodam fora do Editor:

```sh
make client-test    # vetores do protocolo, hash dos mapas, simulação C# × traços (com o .NET do Unity)
make client-check   # compila os scripts contra as DLLs do Unity (o projeto já precisa ter sido aberto uma vez)
```

No Editor:

1. Abra `client/` no Unity Hub e a cena `Assets/Scenes/fpsac.unity`.
2. Se a cena não tiver o cliente, use o menu **FPSAC → Adicionar cliente à cena**.
3. Os campos do componente `FpsacClient` no Inspector (servidor, mapa, traço, pasta de log, FPS) são relativos à raiz do repositório.

**Ao vivo.** Primeiro o servidor, sem traço (roda até Ctrl+C):

```sh
bin/server -fow -map maps/arena.json -log runs/aovivo
```

Depois aperte Play. Mouse e WASD controlam o jogador. A latência input-to-display vai para `runs/unity/unity_latency.csv`.

**Replay.** O Unity é o agente 0 do traço e os agentes Go são os demais:

1. Inicie o servidor:

   ```sh
   bin/server -fow -map maps/arena.json -trace traces/arena/n16_s1.trace -log runs/replay
   ```

2. No Inspector, preencha `tracePath = traces/arena/n16_s1.trace` e aperte Play.
3. Inicie os agentes:

   ```sh
   bin/agents -trace traces/arena/n16_s1.trace -map maps/arena.json -log runs/replay -external 0
   ```

Num player compilado (menu **FPSAC → Build Linux Player**), os mesmos campos viram argumentos: `-fpsac-server`, `-fpsac-map`, `-fpsac-trace`, `-fpsac-agent`, `-fpsac-log`, `-fpsac-fps` e `-fpsac-quit`. A lista completa está no topo de `client/Assets/Scripts/Client/FpsacClient.cs`.

**Varredura de memória** (o estado de um oponente ocluso nunca chega ao cliente): use `server -sentinel 1,3` com `tools/memscan/memscan.py`. O procedimento está no cabeçalho do script.

### 7. Bancada oficial (coleta)

Exige root e uma máquina dedicada. Os passos são genéricos. Os números da sua máquina (CPUs, memória) ficam no JSON da máquina, fora do repositório.

1. **Isolamento de CPU (D5).** Escolha dois núcleos físicos para o servidor e reserve também os irmãos SMT deles. Acrescente aos parâmetros do kernel e reinicie:

   ```
   isolcpus=domain,<cpus do servidor>,<irmãos SMT> nohz_full=<as mesmas>
   ```

   Depois do reinício, `cat /proc/cmdline` deve mostrar os dois parâmetros. Os irmãos SMT estão em `/sys/devices/system/cpu/cpu<N>/topology/thread_siblings_list`.

2. **Pacotes e módulos:**

   ```sh
   # tcpdump e iproute2 pelo gerenciador da distribuição
   sudo modprobe ifb numifbs=0
   sudo modprobe sch_netem
   ```

3. **Docker:**

   ```sh
   sudo systemctl enable --now docker
   sudo usermod -aG docker "$USER"   # e entre de novo na sessão
   docker build -f bench/server.Dockerfile -t fpsac-server .
   ```

   Rode o `docker build` na raiz do repositório: o `.` final é o contexto do build e precisa conter `go.mod`. Recrie a imagem sempre que o servidor ou a sonda mudarem: o contêiner roda os binários da imagem, não os de `bin/`.

4. **Sudo sem senha para os dois scripts.** O orquestrador chama `bench/netem.sh` e `bench/capture.sh` com `sudo -n`. Sem essa regra, a aplicação do netem falha com "a password is required". Crie com `sudo visudo -f /etc/sudoers.d/fpsac`:

   ```
   <usuário> ALL=(root) NOPASSWD: /caminho/absoluto/bench/netem.sh, /caminho/absoluto/bench/capture.sh
   ```

   Quem pode editar esses scripts ganha root. Prefira copiá-los para um diretório do root (`/usr/local/sbin/`) e apontar a regra para lá, ou remova a regra ao fim da coleta.

5. **Antes de cada sessão:**

   ```sh
   echo performance | sudo tee /sys/devices/system/cpu/cpu*/cpufreq/scaling_governor
   echo 0 | sudo tee /sys/devices/system/cpu/cpufreq/boost
   ```

   Feche programas pesados e deixe os irmãos SMT do servidor sem carga.

6. **Calibração e campanhas.** Rode como usuário comum, sem `sudo`, para que `runs/` não fique com dono root:

   ```sh
   export FPSAC_MACHINE=/caminho/maquina.json
   python3 -I tools/orchestrator/orchestrate.py calibrate tools/orchestrator/campaigns/oficial.json runs/calibracao --n 3000
   python3 -I tools/orchestrator/orchestrate.py run tools/orchestrator/campaigns/rede_realizada.json runs/rede_realizada
   python3 -I analysis/check_network.py runs/rede_realizada   # portão: rede realizada sob carga a ±10%
   python3 -I tools/orchestrator/orchestrate.py run tools/orchestrator/campaigns/campanha_m.json runs/campanha_m
   python3 -I analysis/report.py runs/campanha_m
   python3 -I analysis/choose_margin.py runs/campanha_m        # escreve runs/campanha_m/margens.json
   python3 -I tools/orchestrator/orchestrate.py run tools/orchestrator/campaigns/oficial.json runs/oficial
   python3 -I analysis/report.py runs/oficial
   ```

   - **Ordem:** `tools/orchestrator/coleta.sh` faz tudo isso em sequência e para se um portão falhar. A captura de `rede_realizada` (uma execução por perfil, com PCAP) confere atraso, desvio e perda realizados sob carga; se algum perfil sair de ±10%, a coleta não começa. A campanha M roda depois e escolhe θ_m por perfil; a coleta (`oficial.json`) lê `runs/campanha_m/margens.json` e não começa sem ele. As campanhas rodam em série; não rode a análise enquanto outra campanha coleta, porque os oráculos usam os núcleos dos agentes e do netem.

   - **Calibração:** mede o atraso de base e confere cada perfil a ±10% do nominal (`bench/profiles.json`). Para ver os parâmetros que o `tc` recebe, sem root: `bench/netem.sh args P2a`.
   - **`run`:** retoma de onde parou. Cada execução tem até `max_attempts` tentativas, registradas em `state.jsonl`. Se um defeito da bancada esgotou as tentativas, mova a pasta para o lado e comece outra.
   - **PCAP:** com `"pcap": true` na especificação, cada execução grava `client.pcap` e `server.pcap` (~100–120 MB por execução com 16 agentes, nas duas pontas).
   - **Congelamento:** a coleta só vale com a árvore limpa numa tag de congelamento. O `env.json` registra o commit e se a árvore estava suja.

### Configuração da máquina

Um JSON fora do repositório (decisão D20), passado por `--machine` ou `FPSAC_MACHINE`. Os valores abaixo são só exemplo:

```json
{
  "name": "minha-maquina",
  "server_cpus": "2,3",
  "server_smt_siblings": "8,9",
  "agent_cpus": "0,1,4,5,6,7,10,11",
  "gomaxprocs": 2,
  "docker_memory": "2g",
  "expect": { "isolcpus": true, "nohz_full": true, "governor": "performance", "boost": "0" }
}
```

`expect` é o que o orquestrador confere no início da campanha. Qualquer diferença aparece em `env.json` e no relatório.

---

## Windows

No Windows nativo dá para compilar, testar, rodar execuções isoladas, os oráculos e o cliente Unity. Para o orquestrador e a mini-campanha, use o WSL2 (abaixo). A coleta oficial não roda no Windows.

### 1. Instalação (PowerShell)

```powershell
winget install GoLang.Go Python.Python.3.14 Git.Git Unity.UnityHub
py -m pip install numpy
```

Abra um terminal novo e confira com `go version` (≥ 1.27.3) e `py --version`. Se o winget trouxer um Go mais antigo, use o instalador de <https://go.dev/dl/>. No Unity Hub, instale o Editor 6000.6.0f1.

O `make` não é necessário: os comandos abaixo são os que o `Makefile` executa. Os caminhos usam `\`, e os binários ganham `.exe`.

### 2. Build e testes

```powershell
go vet ./...
go vet -tags vulnerable ./...
go build -o bin\ ./...
go test ./...
py -I oracles\test_oracles.py
```

### 3. Traços

```powershell
bin\tracegen.exe -map maps\arena.json -agents 2,4,8,16,32 -seeds 1-10 -out traces\arena
bin\tracegen.exe -map maps\arena_flat.json -agents 16 -seeds 1-10 -out traces\arena_flat
bin\tracegen.exe -map maps\arena.json -agents 16,32 -seeds 1001-1003 -out traces\pilot
git status traces\
```

### 4. Uma execução isolada

Num terminal, o servidor:

```powershell
bin\tracegen.exe -map maps\arena.json -agents 4 -seeds 1 -ticks 640 -out runs\exemplo
bin\server.exe -fow -map maps\arena.json -trace runs\exemplo\n4_s1.trace -log runs\exemplo\run
```

Noutro terminal, os agentes e depois as verificações:

```powershell
bin\agents.exe -trace runs\exemplo\n4_s1.trace -map maps\arena.json -log runs\exemplo\run
py -I analysis\check_run.py runs\exemplo\run runs\exemplo\n4_s1.trace
py -I oracles\integrity.py runs\exemplo\run maps\arena.json
py -I oracles\confidentiality.py runs\exemplo\run maps\arena.json
py -I tools\replay\replay.py runs\exemplo\run maps\arena.json runs\exemplo\replay.html
```

Na primeira execução, o Firewall do Windows pode pedir permissão para o `server.exe` escutar em UDP. Para os testes locais basta a rede privada.

### 5. Cliente Unity

No Editor, o uso é igual ao do Linux (seção 6): abra `client/`, a cena `fpsac.unity` e o menu **FPSAC**. Os testes do C# fora do Editor usam o .NET embutido no Unity (troque o caminho se o Hub instalou em outro lugar):

```powershell
$dotnet = "C:\Program Files\Unity\Hub\Editor\6000.6.0f1\Editor\Data\DotNetSdk\dotnet.exe"
& $dotnet build client\Tests -c Release -v q -nologo -o client\Tests\bin\out
& $dotnet client\Tests\bin\out\fpsac-tests.dll test $PWD
```

O menu **FPSAC → Build Linux Player** gera o player Linux. Para Windows, use **File → Build Profiles** com a plataforma Windows. Os argumentos `-fpsac-*` são os mesmos.

### 6. WSL2: orquestrador e bancada de desenvolvimento

```powershell
wsl --install -d Ubuntu
```

Dentro do Ubuntu, siga as seções 1 a 5 do Linux. Clone o repositório no sistema de arquivos do WSL (por exemplo `~/fpsac`), não em `/mnt/c`: o acesso ao disco do Windows é lento e atrapalha o tempo do tick. Execuções no WSL2 servem para desenvolvimento, não para coleta. A VM não tem o isolamento de CPU da D5, e o relógio e o agendamento passam pelo hipervisor.

Para jogar no Unity do Windows contra um servidor no WSL2, inicie o servidor com `-addr 0.0.0.0:7777` e aponte o cliente para `127.0.0.1:7777`. O WSL2 repassa o localhost do Windows por padrão. Se não funcionar, use o IP mostrado por `wsl hostname -I`.

---

## Problemas comuns

| Sintoma | Causa e solução |
|---|---|
| `probe: o eco em ... não devolveu o relatório` | O eco não está no ar ou não é alcançável. Na bancada oficial, confira `docker ps` e se a imagem `fpsac-server` está atualizada |
| `sudo: a password is required` ao aplicar o netem | Falta a regra do sudoers do passo 4 da bancada oficial |
| `... includes invalid characters for a local volume name` | Versão antiga do orquestrador. Atualize o repositório |
| Toda execução de uma campanha aparece como `excluded` e o `run` não refaz nada | As tentativas (`max_attempts`) se esgotaram por um defeito da bancada. Corrija, mova a pasta da campanha para o lado e rode de novo |
| `servidor com o mapa X, cliente com Y` | Cliente e servidor com mapas diferentes. Use o mesmo `maps/*.json` nos dois |
| `bind: address already in use` | Outro servidor (ou eco) na mesma porta. Encerre-o ou use `-addr` |
| `não é um traço FWTR` / traço não encontrado | Rode `make traces` (ou os comandos `tracegen` da seção de Windows) |
| `COPY failed: ... stat go.mod: file does not exist` no `docker build` | O comando rodou fora da raiz do repositório. Entre na raiz (onde está o `go.mod`) e repita |
| `dotnet do Unity não encontrado` | Defina `DOTNET` ou `UNITY_EDITOR` com o caminho do Editor |
| `env.json` com `git_dirty: true` | Há mudanças não commitadas. Não vale para a coleta oficial |
