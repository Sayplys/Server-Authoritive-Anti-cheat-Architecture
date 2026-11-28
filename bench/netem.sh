#!/bin/sh
# tc/netem bidirecional da bancada (METODOLOGIA.md, 3.5.1 e 3.5.4). Exige root.
#
#   sudo bench/netem.sh apply <perfil> <contêiner> [semente]   aplica P1, P2a, P2b ou P3
#   sudo bench/netem.sh show  <contêiner>                      tc -s qdisc das duas interfaces
#   sudo bench/netem.sh clear <contêiner>                      remove a emulação
#   bench/netem.sh args <perfil> [semente]                     só mostra os parâmetros (sem root)
#
# Subida (comandos, hospedeiro → contêiner): netem na SAÍDA do veth do lado do
# hospedeiro. Descida (snapshots, contêiner → hospedeiro): a ENTRADA desse veth
# é redirecionada (mirred) para um IFB, e o netem fica na saída do IFB.
# Atraso normal por sentido, perda Bernoulli ("loss random"), limit explícito
# e semente da perda. Perfis em bench/profiles.json.
set -eu
cmd=${1:?uso: netem.sh apply|show|clear ...}
DIR=$(cd "$(dirname "$0")" && pwd)
IFB=${IFB:-ifb-fpsac}
LIMIT=${LIMIT:-1000}

veth_of() {
	# O eth0 do contêiner guarda o índice do par (iflink); acha o veth do hospedeiro.
	idx=$(docker exec "$1" cat /sys/class/net/eth0/iflink)
	ip -o link | awk -F': ' -v i="$idx" '$1 == i { sub(/@.*/, "", $2); print $2 }'
}

param() { # perfil campo
	python3 -I -c "import json,sys; print(json.load(open('$DIR/profiles.json'))[sys.argv[1]][sys.argv[2]])" "$1" "$2"
}

netem_args() { # perfil semente
	owd=$(param "$1" owd_ms); sig=$(param "$1" sigma_ms); loss=$(param "$1" loss_pct)
	a="delay ${owd}ms ${sig}ms distribution normal"
	[ "$loss" != "0" ] && a="$a loss random ${loss}%"
	echo "$a limit $LIMIT seed $2"
}

case "$cmd" in
args)
	echo "subida:  netem $(netem_args "${2:?perfil}" "${3:-1}")"
	echo "descida: netem $(netem_args "$2" $((${3:-1} + 1)))"
	;;
apply)
	prof=${2:?perfil}; ct=${3:?contêiner}; seed=${4:-1}
	v=$(veth_of "$ct"); [ -n "$v" ] || { echo "veth do contêiner $ct não encontrado" >&2; exit 1; }
	modprobe ifb numifbs=0 2>/dev/null || true
	modprobe sch_netem
	ip link show "$IFB" >/dev/null 2>&1 || ip link add "$IFB" type ifb
	ip link set "$IFB" up
	tc qdisc del dev "$v" root 2>/dev/null || true
	tc qdisc del dev "$v" ingress 2>/dev/null || true
	tc qdisc del dev "$IFB" root 2>/dev/null || true
	if [ "$prof" != "P0" ]; then
		tc qdisc add dev "$v" root netem $(netem_args "$prof" "$seed")
		tc qdisc add dev "$v" ingress
		tc filter add dev "$v" parent ffff: protocol all matchall action mirred egress redirect dev "$IFB"
		tc qdisc add dev "$IFB" root netem $(netem_args "$prof" $((seed + 1)))
	fi
	echo "netem: $prof em $v (subida) e $IFB (descida), semente $seed"
	;;
show)
	v=$(veth_of "${2:?contêiner}")
	echo "== $v (subida)"; tc -s qdisc show dev "$v"
	echo "== $IFB (descida)"; tc -s qdisc show dev "$IFB" 2>/dev/null || true
	;;
clear)
	v=$(veth_of "${2:?contêiner}")
	tc qdisc del dev "$v" root 2>/dev/null || true
	tc qdisc del dev "$v" ingress 2>/dev/null || true
	tc qdisc del dev "$IFB" root 2>/dev/null || true
	;;
*) echo "comando desconhecido: $cmd" >&2; exit 2 ;;
esac
