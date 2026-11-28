"""Verifica uma execução: falsos positivos, tempo de tick, carga e logs.

Uso: python3 -I analysis/check_run.py <pasta da execução> [traço] [--rede]

--rede: a execução teve rede emulada (netem). Descartes por overflow de
agentes legítimos passam a contar como efeito de rede (rajadas que enchem o
buffer), não como falso positivo.

Lê summary.json (servidor), agents.json e os logs binários pelos formatos de
protocol/LOGS.md. Com o traço, inclui a Divergência de Trajetória.

Falso positivo (FPR, METODOLOGIA.md 3.4.2) = comando legítimo rejeitado ou
truncado fora de efeitos de rede. Com agentes legítimos, contam: rejeições na
desserialização, truncamentos anômalos (fora de lacuna ou Comando Nulo) e
descartes por overflow (inundação). Descartes tardios e de rodada anterior
são efeitos de rede e de virada de rodada, relatados à parte.

Com um atacante (agents.json, campo "attack"), o FP conta só os agentes
legítimos; os contadores do atacante são relatados à parte, e a divergência
também o exclui. Rejeições sem sessão (jogador 255) entram no FP só sem
atacante.
"""

import json
import os
import struct
import sys


def frames(path, kind):
    b = open(path, "rb").read()
    assert b[:4] == b"FWLG", path
    off = 8
    while off + 3 <= len(b):
        k, n = b[off], struct.unpack_from("<H", b, off + 1)[0]
        if k == kind:
            yield b[off + 3: off + 3 + n]
        off += 3 + n


def pct(v, p):
    v = sorted(v)
    return v[int(p * (len(v) - 1))] if v else float("nan")


def main(run, trace=None, net=False):
    s = json.load(open(os.path.join(run, "summary.json")))
    ap = os.path.join(run, "agents.json")
    a = json.load(open(ap)) if os.path.exists(ap) else None
    atk = a.get("attack") if a else None
    ok = True

    def check(cond, msg):
        nonlocal ok
        print(("ok    " if cond else "FALHA ") + msg)
        ok &= cond

    legit = [p for p in s["players"] if not atk or p["id"] != atk["player"]]
    if atk:
        rejects = sum(p["rejects"] for p in legit)
    else:
        rejects = sum(s["rejects"].values())
    anomaly = sum(p["trunc_anomaly"] for p in legit)
    overflow = sum(p["discard_overflow"] for p in legit)
    applied = sum(p["applied"] for p in s["players"])
    print(f"execução: {len(s['players'])} jogadores, {s['ticks']} ticks, modo {s['mode']}, {applied} comandos aplicados")
    if s.get("disabled_defenses"):
        print(f"      BINÁRIO DE CONTROLE: defesas desativadas {s['disabled_defenses']}")
    if atk:
        p = next((p for p in s["players"] if p["id"] == atk["player"]), None)
        print(f"      atacante: jogador {atk['player']}, {atk['id']} magnitude {atk['mag']:g}; FP só dos {len(legit)} legítimos")
        if p:
            keys = ["applied", "rejects", "discard_late", "discard_dup", "discard_overflow", "trunc_anomaly", "normalized", "jump_ignored"]
            print("      atacante no servidor: " + ", ".join(f"{k} {p[k]}" for k in keys) + f"; rejeições por código {s['rejects']}")
    check(rejects == 0, f"rejeições na desserialização: {rejects}")
    check(anomaly == 0, f"truncamentos anômalos: {anomaly}")
    if net:
        print(f"      descartes por overflow (rede emulada, efeito de rede): {overflow}")
    else:
        check(overflow == 0, f"descartes por overflow: {overflow}")
    late = sum(p["discard_late"] + p["discard_dup"] for p in legit)
    rnd = sum(p["discard_round"] for p in legit)
    tnet = sum(p["trunc_net"] for p in legit)
    print(f"      efeitos de rede: {late} tardios/duplicados, {tnet} truncamentos por rede; {rnd} descartes na virada de rodada")
    check(s["log_blocks_dropped"] + s["send_log_blocks_dropped"] + s["rx_dropped"] == 0, "logs e recepção sem descarte")

    dur, lag = [], []
    for body in frames(os.path.join(run, "server.log.bin"), 2):
        tick, sched, start, r, si, f, se, flags = struct.unpack("<IqqIIIII", body)
        dur.append((r + si + f + se) / 1e6)
        lag.append((start - sched) / 1e3)
    check(s["late_ticks"] == 0, f"ticks atrasados: {s['late_ticks']} de {s['ticks']}")
    print(f"      tick: P99 {pct(dur, .99):.3f} ms, máx {max(dur):.3f} ms (C1: ≤ 4,69 ms); atraso de início P99 {pct(lag, .99):.1f} µs")

    if a:
        check(a["send_valid"], f"gerador de carga: P99 do período {a['send_interval_p99_ms']:.3f} ms (limite 16,625)")
        serr = sum(x.get("send_errors", 0) for x in a["per_agent"])
        check(serr == 0, f"datagramas dos agentes recusados pelo sistema: {serr}")
        bad = sum(x["bad_snapshots"] for x in a["per_agent"] if not atk or x["id"] != atk["player"])
        check(bad == 0, f"snapshots inválidos nos agentes: {bad}")
        nob = sum(x.get("delta_without_base", 0) for x in a["per_agent"] if not atk or x["id"] != atk["player"])
        if net:
            print(f"      deltas com base indisponível (rede emulada): {nob}")
        else:
            check(nob == 0, f"deltas com base indisponível nos agentes: {nob}")
        full = sum(p.get("snapshots_full", 0) for p in s["players"])
        delta = sum(p.get("snapshots_delta", 0) for p in s["players"])
        pay = [p.get("snapshot_payload_bytes", 0) / max(1, p.get("snapshots_full", 0) + p.get("snapshots_delta", 0)) for p in legit]
        if full + delta:
            print(f"      snapshots: {full} completos, {delta} delta; carga média {sum(pay) / len(pay):.1f} B por snapshot"
                  f" ({(sum(pay) / len(pay) + 28) * 8 * 64 / 1000:.1f} kbps com IP/UDP)")
        lat = []
        for body in frames(os.path.join(run, "agents.log.bin"), 11):
            agent, seq, sent, ack = struct.unpack("<BIqq", body)
            if atk and agent == atk["player"]:
                continue
            lat.append((ack - sent) / 1e6)
        cond = "com rede emulada" if net else "sem rede emulada"
        print(f"      latência de resposta (C5, {cond}): mediana {pct(lat, .5):.2f} ms, P95 {pct(lat, .95):.2f} ms, {len(lat)} comandos")

    if trace:
        sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
        import divergence
        divergence.main(trace, run, skip={atk["player"]} if atk else ())
    print("RESULTADO:", "ok" if ok else "FALHA")
    return 0 if ok else 1


if __name__ == "__main__":
    args = [a for a in sys.argv[1:] if a != "--rede"]
    sys.exit(main(*args[:2], net="--rede" in sys.argv))
