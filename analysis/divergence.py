"""Divergência de Trajetória de uma execução (protocol/TRACES.md).

Uso: python3 -I analysis/divergence.py <traço> <pasta da execução>

Para cada seq aplicado pelo servidor (log tipo 1, campo seq ≠ 0), compara a
posição do log com a posição esperada do traço no tick seq. Lê só pelos
formatos documentados (protocol/LOGS.md e protocol/TRACES.md), sem código do
servidor. Imprime por agente: comandos aplicados, divergência mediana, P95 e
máxima (m), e a fração de ticks com divergência acima de 1 cm.
"""

import json
import math
import struct
import sys


def read_trace(path):
    b = open(path, "rb").read()
    if b[:4] != b"FWTR":
        raise SystemExit("não é um traço")
    agents, ticks, round_ticks = struct.unpack_from("<HII", b, 6)
    rounds = (ticks + round_ticks - 1) // round_ticks
    cmd_off = 32 + rounds * agents * 32

    def expected(tick, agent):
        o = cmd_off + ((tick - 1) * agents + agent) * 29 + 17
        return struct.unpack_from("<fff", b, o)

    return agents, ticks, expected


def player_ticks(path):
    b = open(path, "rb").read()
    if b[:4] != b"FWLG":
        raise SystemExit("não é um log FWLG")
    off = 8
    while off + 3 <= len(b):
        kind, n = b[off], struct.unpack_from("<H", b, off + 1)[0]
        body = b[off + 3: off + 3 + n]
        off += 3 + n
        if kind != 1:
            continue
        tick, player, flags, seq = struct.unpack_from("<IBHI", body, 0)
        x, y, z = struct.unpack_from("<ddd", body, 28)
        yield tick, player, flags, seq, (x, y, z)


def pct(v, p):
    v = sorted(v)
    return v[int(p * (len(v) - 1))] if v else float("nan")


def main(trace_path, run_dir, skip=()):
    agents, ticks, expected = read_trace(trace_path)
    div = {a: [] for a in range(agents)}
    for tick, player, flags, seq, pos in player_ticks(run_dir + "/server.log.bin"):
        if seq == 0 or seq > ticks or player >= agents or player in skip:
            continue
        e = expected(seq, player)
        div[player].append(math.dist(pos, e))
    out = {}
    print(f"{'agente':>6} {'aplicados':>9} {'mediana':>10} {'P95':>10} {'máx':>10} {'> 1 cm':>8}")
    for a, v in div.items():
        if a in skip:
            continue
        far = sum(1 for d in v if d > 0.01) / len(v) if v else float("nan")
        out[a] = {"applied": len(v), "median": pct(v, 0.5), "p95": pct(v, 0.95), "max": max(v, default=float("nan")), "frac_gt_1cm": far}
        print(f"{a:>6} {len(v):>9} {pct(v, .5):>10.2e} {pct(v, .95):>10.2e} {max(v, default=float('nan')):>10.2e} {far:>8.1%}")
    json.dump(out, open(run_dir + "/divergence.json", "w"), indent=2)


if __name__ == "__main__":
    main(sys.argv[1], sys.argv[2])
