#!/usr/bin/env bash
# Coleta oficial (Fase 8; METODOLOGIA.md, 3.7.3), na ordem fixada antes dela:
#   1. rede_realizada: portão da bancada (captura sob carga, D29); para se falhar;
#   2. campanha M: escolhe θ_m por perfil (D23); para se alguma execução ficar excluída;
#   3. oficial: D, S, sensibilidade e relevo com o margens.json de M.
# Cada campanha é analisada só depois de coletada (D26). Retomável: rodar de
# novo pula o que já foi feito (state.jsonl de cada campanha).
#
# Uso: FPSAC_MACHINE=<maquina.json> tools/orchestrator/coleta.sh
# Exige a árvore limpa numa tag (congelamento); o log vai para runs/coleta.log.
set -u
cd "$(dirname "$0")/../.."
LOG=runs/coleta.log
mkdir -p runs
exec >>"$LOG" 2>&1
say() { echo "[$(date '+%F %T')] $*"; }
fail() { say "PARADA: $*"; exit 1; }

TAG=$(git describe --tags --exact-match HEAD 2>/dev/null) || fail "HEAD não está numa tag de congelamento"
[ -z "$(git status --porcelain)" ] || fail "árvore suja"
[ -n "${FPSAC_MACHINE:-}" ] || fail "FPSAC_MACHINE não definido"
say "início da coleta na tag $TAG ($(git rev-parse --short HEAD))"

ORCH="python3 -I tools/orchestrator/orchestrate.py"
C=tools/orchestrator/campaigns

say "1/3 rede realizada"
$ORCH run $C/rede_realizada.json runs/rede_realizada || fail "rede_realizada com execuções excluídas"
python3 -I analysis/check_network.py runs/rede_realizada --json runs/rede_realizada/check.json \
    || fail "rede realizada fora da tolerância"

say "2/3 campanha M"
$ORCH run $C/campanha_m.json runs/campanha_m || fail "campanha M com execuções excluídas"
python3 -I analysis/report.py runs/campanha_m -j 4 > runs/campanha_m/report.log 2>&1 || fail "relatório de M"
python3 -I analysis/choose_margin.py runs/campanha_m > runs/campanha_m/choose_margin.log 2>&1 || fail "escolha da margem"
tail -5 runs/campanha_m/choose_margin.log

say "3/3 coleta oficial"
$ORCH run $C/oficial.json runs/oficial
rc=$?
[ $rc -eq 0 ] || say "AVISO: coleta oficial terminou com execuções excluídas (rc=$rc); ver runs/oficial/state.jsonl"
python3 -I analysis/report.py runs/oficial -j 4 > runs/oficial/report.log 2>&1 || fail "relatório da coleta"
say "fim: runs/oficial/report.md"
