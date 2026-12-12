"""Atraso e perda realizados por sentido, a partir de duas capturas (METODOLOGIA.md, 3.5.4).

Uso: python3 -I analysis/pcap_pair.py <lado_cliente.pcap> <lado_servidor.pcap> [--json saída]

Lê capturas libpcap (tcpdump ou tools/netemu -pcap) sem dependências, com
enlace Ethernet (1), IP cru (101), Linux cooked (113) ou cooked v2 (276), e
extrai os datagramas UDP do protocolo (magic 0x5746). Um pacote é
identificado pelo conteúdo (hash do datagrama e ordem de ocorrência), o que
independe de endereços e de NAT:

- subida (CMD, HELLO, BYE do cliente): visto no lado do cliente e não no do
  servidor = perdido; atraso = t_servidor − t_cliente;
- descida (SNAPSHOT, WELCOME): visto no lado do servidor e não no do cliente
  = perdido; atraso = t_cliente − t_servidor.

As duas capturas precisam do mesmo relógio (mesma máquina). Os primeiros e
últimos 0,5 s são ignorados nas perdas, porque uma captura pode começar ou
terminar antes da outra.

Por fluxo (D34): cada pacote leva o endereço do cliente (subida: origem na
captura do cliente; descida: destino na captura do servidor). Em cada fluxo,
na ordem de envio, contam-se a perda condicional pc (perda do pacote seguinte
do mesmo cliente dado que o anterior se perdeu) e a rajada média (pacotes
perdidos seguidos), somadas sobre os fluxos; só pacotes CMD e SNAPSHOT.
"""

import hashlib
import json
import math
import struct
import sys
from collections import defaultdict

MAGIC = b"\x46\x57"
UP_TYPES = {1, 3, 5}    # HELLO, CMD, BYE (do cliente)
DOWN_TYPES = {2, 4}     # WELCOME, SNAPSHOT


def read_pcap(path, addrs=False):
    """Gera (t_segundos, payload_udp) ou, com addrs, (t, payload, origem, destino),
    endereços como "ip:porta"."""
    b = open(path, "rb").read()
    magic = struct.unpack_from("<I", b, 0)[0]
    if magic in (0xa1b2c3d4, 0xa1b23c4d):
        e = "<"
    else:
        magic = struct.unpack_from(">I", b, 0)[0]
        e = ">"
        if magic not in (0xa1b2c3d4, 0xa1b23c4d):
            raise SystemExit(f"{path}: não é libpcap (pcapng não é suportado; use tcpdump -w)")
    nano = magic == 0xa1b23c4d
    linktype = struct.unpack_from(e + "I", b, 20)[0] & 0x0FFFFFFF
    off = 24
    while off + 16 <= len(b):
        sec, frac, incl, _ = struct.unpack_from(e + "IIII", b, off)
        data = b[off + 16: off + 16 + incl]
        off += 16 + incl
        t = sec + frac / (1e9 if nano else 1e6)
        ip = None
        if linktype == 1:  # Ethernet
            et = struct.unpack_from(">H", data, 12)[0]
            p = 14
            if et == 0x8100:
                et, p = struct.unpack_from(">H", data, 16)[0], 18
            if et == 0x0800:
                ip = data[p:]
        elif linktype == 101:
            ip = data
        elif linktype == 113:
            if struct.unpack_from(">H", data, 14)[0] == 0x0800:
                ip = data[16:]
        elif linktype == 276:
            if struct.unpack_from(">H", data, 0)[0] == 0x0800:
                ip = data[20:]
        else:
            raise SystemExit(f"{path}: enlace {linktype} não suportado")
        if not ip or ip[0] >> 4 != 4 or ip[9] != 17:
            continue
        ihl = (ip[0] & 0x0F) * 4
        payload = ip[ihl + 8:]
        if len(payload) >= 4 and payload[:2] == MAGIC:
            if addrs:
                sp, dp = struct.unpack_from(">HH", ip, ihl)
                yield t, payload, f"{'.'.join(map(str, ip[12:16]))}:{sp}", f"{'.'.join(map(str, ip[16:20]))}:{dp}"
            else:
                yield t, payload


def index(path):
    """{(direção, chave): (t, tipo, cliente)} com chave = hash + ocorrência e
    cliente = endereço do lado do cliente (origem na subida, destino na descida)."""
    seen = defaultdict(int)
    out = {}
    tmin, tmax = math.inf, -math.inf
    for t, p, src, dst in read_pcap(path, addrs=True):
        typ = p[3]
        d = "up" if typ in UP_TYPES else "down" if typ in DOWN_TYPES else None
        if d is None:
            continue
        h = hashlib.blake2b(p, digest_size=12).digest()
        k = (d, h, seen[(d, h)])
        seen[(d, h)] += 1
        out[k] = (t, typ, src if d == "up" else dst)
        tmin, tmax = min(tmin, t), max(tmax, t)
    return out, tmin, tmax


def pct(v, p):
    v = sorted(v)
    return v[int(p * (len(v) - 1))] if v else float("nan")


def direction(src, dst, d, lo, hi):
    delays, lost, total = [], 0, 0
    flows = defaultdict(list)  # cliente -> [(t, perdido)], só CMD e SNAPSHOT
    for k, (t, typ, cl) in src.items():
        if k[0] != d or not (lo <= t <= hi):
            continue
        total += 1
        m = dst.get(k)
        if m is None:
            lost += 1
        else:
            delays.append((m[0] - t) * 1e3)
        if typ in (3, 4):
            flows[cl].append((t, m is None))
    mean = sum(delays) / len(delays) if delays else float("nan")
    std = math.sqrt(sum((x - mean) ** 2 for x in delays) / len(delays)) if delays else float("nan")
    return {"packets": total, "lost": lost, "loss": lost / total if total else float("nan"),
            "mean_ms": mean, "std_ms": std, "p50_ms": pct(delays, .5), "p95_ms": pct(delays, .95),
            "min_ms": min(delays, default=float("nan")), "max_ms": max(delays, default=float("nan")),
            **burst(flows)}


def burst(flows):
    """Perda condicional e rajada média por fluxo, somadas sobre os fluxos."""
    cond_n = cond_l = bursts = blost = 0
    per = []
    for cl, v in flows.items():
        v.sort()
        x = [l for _, l in v]
        n_l = sum(x)
        per.append({"client": cl, "packets": len(x), "loss": n_l / len(x) if x else float("nan")})
        prev = False
        for i, l in enumerate(x):
            if l and not prev:
                bursts += 1
            if i and prev:
                cond_n += 1
                cond_l += l
            prev = l
        blost += n_l
    losses = [f["loss"] for f in per]
    return {"flows": len(per),
            "pc": cond_l / cond_n if cond_n else float("nan"),
            "burst_mean": blost / bursts if bursts else float("nan"),
            "flow_loss_min": min(losses, default=float("nan")),
            "flow_loss_max": max(losses, default=float("nan")),
            "per_flow": sorted(per, key=lambda f: f["client"])}


def main(argv):
    out = None
    if "--json" in argv:
        i = argv.index("--json")
        out = argv[i + 1]
        argv = argv[:i] + argv[i + 2:]
    cli, cmin, cmax = index(argv[0])
    srv, smin, smax = index(argv[1])
    lo, hi = max(cmin, smin) + 0.5, min(cmax, smax) - 0.5
    rep = {"up": direction(cli, srv, "up", lo, hi), "down": direction(srv, cli, "down", lo, hi),
           "window_s": hi - lo}
    for name, d in (("subida", rep["up"]), ("descida", rep["down"])):
        print(f"{name:8s} {d['packets']} pacotes, perda {100 * d['loss']:.2f}% ({d['lost']}), atraso médio "
              f"{d['mean_ms']:.2f} ms, σ {d['std_ms']:.2f} ms, P95 {d['p95_ms']:.2f} ms · {d['flows']} fluxos, "
              f"pc {100 * d['pc']:.1f}%, rajada média {d['burst_mean']:.2f}")
    if out:
        json.dump(rep, open(out, "w"), indent=2)
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
