.PHONY: build vet test vectors check equiv traces controls-bin controls client-test client-check minicampaign calibrate-emu

build:
	go build -o bin/ ./...

vet:
	go vet ./...
	go vet -tags vulnerable ./...
	go vet -tags equiv ./server/internal/game/

test:
	go test ./...
	python3 -I oracles/test_oracles.py

vectors:
	python3 -I protocol/gen_vectors.py

check: vet build test

# Equivalência entre versões (D31, D36): SHA-256 dos datagramas enviados e dos
# contadores do resumo, com o servidor conduzido tick a tick por um traço.
# Rode nas duas árvores (ex.: git worktree da tag anterior) e compare a saída.
equiv:
	go test -tags equiv -count=1 -run TestEquiv -v ./server/internal/game/ \
		-args -trace $(CURDIR)/traces/arena/n16_s1.trace -map $(CURDIR)/maps/arena.json | grep EQUIV

# Traços das campanhas (sementes 1–10) e do piloto (1001–1003).
traces: build
	bin/tracegen -map maps/arena.json -agents 2,4,8,16,32 -seeds 1-10 -out traces/arena
	bin/tracegen -map maps/arena_flat.json -agents 16 -seeds 1-10 -out traces/arena_flat
	bin/tracegen -map maps/arena.json -agents 16,32 -seeds 1001-1003 -out traces/pilot

# Binário de controle (controles positivos, Tabela 3.4): nunca usado na coleta.
controls-bin:
	go build -tags vulnerable -o bin/server_controle ./server/cmd/server

# Controles positivos (23 variantes: A8 incluído, e A11 e A12 com -combat, D31) e servidor oficial com FoW sob os mesmos ataques (~3 min).
controls: build controls-bin
	python3 -I tools/controls/run_controls.py runs/controls

# Cliente Unity: testes do código C# fora do Unity (vetores, mapa, simulação
# × traço) e compilação dos scripts contra as DLLs do Editor instalado.
client-test:
	client/Tests/run.sh test $(CURDIR)

client-check:
	client/Tests/unitycheck.sh

# Fase 6: mini-campanha (todos os fatores, sementes de piloto, 30 s por
# execução) na bancada sem root, do plano ao relatório, num único comando.
# A configuração da máquina (CPUs, memória) fica fora do repositório:
#   make minicampaign MACHINE=/caminho/maquina.json   (ou FPSAC_MACHINE)
ORCH_MACHINE = $(if $(MACHINE),--machine $(MACHINE))

minicampaign: build
	python3 -I tools/orchestrator/orchestrate.py run tools/orchestrator/campaigns/mini.json runs/mini $(ORCH_MACHINE)
	python3 -I analysis/report.py runs/mini

# Calibração da emulação em espaço de usuário (a oficial usa o netem).
calibrate-emu: build
	python3 -I tools/orchestrator/orchestrate.py calibrate tools/orchestrator/campaigns/mini.json runs/calibracao-emu --n 3000 $(ORCH_MACHINE)
