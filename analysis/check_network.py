"""Portão da coleta: rede realizada sob carga contra o nominal (METODOLOGIA.md, 3.5.5; D29).

Uso: python3 -I analysis/check_network.py <pasta da campanha rede_realizada> [--json saída]

Para cada execução com captura (network_realized.json, escrito pelo
orquestrador com analysis/pcap_pair.py), compara por sentido o atraso médio,
o desvio-padrão e a perda realizados com o perfil (bench/profiles.json):
cada um a no máximo 10% do nominal, a tolerância da calibração; com perda
nominal 0, a realizada tem de ser ≤ 0,1%. Sai com código 1 se algum perfil
falha ou falta, e a coleta não deve começar.
"""

import json
import os
import sys

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
TOL = 0.10
ZERO_LOSS_MAX = 0.001


def within(real, nominal):
    return abs(real - nominal) <= TOL * nominal


def check(camp):
    prof = json.load(open(os.path.join(ROOT, "bench", "profiles.json")))
    plan = json.load(open(os.path.join(camp, "plan.json")))
    out, ok = {}, True
    for run in plan:
        p = prof[run["profile"]]
        f = os.path.join(camp, "runs", run["id"], "network_realized.json")
        if not os.path.exists(f):
            out[run["profile"]] = {"ok": False, "why": "sem network_realized.json"}
            ok = False
            continue
        r = json.load(open(f))
        rows, good = [], True
        for name, key in (("subida", "up"), ("descida", "down")):
            d = r[key]
            loss = 100 * d["loss"]
            g_owd = within(d["mean_ms"], p["owd_ms"])
            g_sig = within(d["std_ms"], p["sigma_ms"])
            g_loss = loss <= 100 * ZERO_LOSS_MAX if p["loss_pct"] == 0 else within(loss, p["loss_pct"])
            good &= g_owd and g_sig and g_loss
            rows.append({"direction": name, "packets": d["packets"],
                         "owd_ms": d["mean_ms"], "owd_ok": g_owd,
                         "sigma_ms": d["std_ms"], "sigma_ok": g_sig,
                         "loss_pct": loss, "loss_ok": g_loss})
        out[run["profile"]] = {"ok": good, "run": run["id"], "rows": rows}
        ok &= good
    return ok, out


def main(argv):
    if not argv:
        raise SystemExit(__doc__)
    ok, out = check(argv[0])
    for prof, v in sorted(out.items()):
        if "rows" not in v:
            print(f"{prof}: FALHA ({v['why']})")
            continue
        p = json.load(open(os.path.join(ROOT, "bench", "profiles.json")))[prof]
        for r in v["rows"]:
            print(f"{prof} {r['direction']:8s} atraso {r['owd_ms']:6.2f} ms (nominal {p['owd_ms']}) {'ok' if r['owd_ok'] else 'FORA'} · "
                  f"σ {r['sigma_ms']:5.2f} ms (nominal {p['sigma_ms']}) {'ok' if r['sigma_ok'] else 'FORA'} · "
                  f"perda {r['loss_pct']:.2f}% (nominal {p['loss_pct']}%) {'ok' if r['loss_ok'] else 'FORA'} · {r['packets']} pacotes")
    if "--json" in argv:
        json.dump({"ok": ok, "profiles": out}, open(argv[argv.index("--json") + 1], "w"), indent=2, ensure_ascii=False)
    print("REDE REALIZADA:", "ok" if ok else "FORA DA TOLERÂNCIA (a coleta não deve começar)")
    return 0 if ok else 1


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
