#!/bin/sh
# Captura PCAP nas duas pontas (METODOLOGIA.md, 3.5.4). Exige root e tcpdump.
#
#   sudo bench/capture.sh start <contêiner> <pasta>   inicia as duas capturas
#   sudo bench/capture.sh stop  <pasta>               encerra
#
# Lado dos clientes: docker0 (antes do netem de subida, depois do de descida).
# Lado do servidor: eth0 dentro do contêiner (depois do netem de subida,
# antes do de descida). analysis/pcap_pair.py <pasta>/client.pcap
# <pasta>/server.pcap mede o atraso e a perda realizados por sentido.
set -eu
cmd=${1:?uso: capture.sh start|stop ...}
case "$cmd" in
start)
	ct=${2:?contêiner}; dir=${3:?pasta}
	pid=$(docker inspect -f '{{.State.Pid}}' "$ct")
	tcpdump -i docker0 -U -s 256 -w "$dir/client.pcap" udp >/dev/null 2>&1 &
	echo $! > "$dir/.tcpdump-client.pid"
	nsenter -t "$pid" -n tcpdump -i eth0 -U -s 256 -w "$dir/server.pcap" udp >/dev/null 2>&1 &
	echo $! > "$dir/.tcpdump-server.pid"
	sleep 0.5
	;;
stop)
	dir=${2:?pasta}
	for f in "$dir"/.tcpdump-*.pid; do
		[ -f "$f" ] && kill -INT "$(cat "$f")" 2>/dev/null || true
		rm -f "$f"
	done
	sleep 0.5
	chmod a+r "$dir"/*.pcap 2>/dev/null || true
	;;
*) echo "comando desconhecido: $cmd" >&2; exit 2 ;;
esac
