"""Escolha de θ_m por perfil a partir da campanha M (METODOLOGIA.md, 3.7.3).

Uso: python3 -I analysis/choose_margin.py <pasta da campanha M> [--out margens.json]

Lê o metrics.csv e o pairs.csv da campanha (analysis/report.py) e aplica a
regra fixada antes da coleta: em cada perfil, a menor margem em que todos os
pares (FoW − global, mesma semente) têm atraso de exposição a mais com P95
abaixo de 50 ms e nenhuma execução tem vazamento. Se nenhuma margem atende, o
perfil fica com a margem de menor pior par (o melhor que o filtro alcança), e
o H2b é relatado como não atendido nesse perfil (limite operacional, 3.6.3).

Escreve o margens.json lido pelo orquestrador ("margins": {"file": ...}) e a
tabela de cada perfil no terminal.
"""

import json
import os
import sys

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import pilot  # noqa: E402


def choose(camp):
    rows, pairs, _plan, _state = pilot.load([camp])
    lines = []
    choice = pilot.margins(rows, pairs, lines)
    pidx = {(p["profile"], p["seed"], p["variant"]): p for p in pairs if p["agents"] == 16 and p["map"] == "arena"}
    out = {}
    for prof in ("P1", "P2a", "P2b", "P3"):
        if prof not in choice:
            continue
        best = choice[prof]
        if best is not None:
            out[prof] = {"margin": best[0], "rule": "menor θ_m com todos os pares < 50 ms e sem vazamento",
                         "pairs": best[3]}
            continue
        worst = {}
        for r in rows:
            if r["profile"] != prof or r["treatment"] != "fow" or r["attack"] or r["agents"] != 16:
                continue
            p = pidx.get((prof, r["seed"], r["variant"]))
            if p:
                m = pilot.margin_of(r["variant"])
                worst[m] = max(worst.get(m, float("-inf")), p["exposure_diff_ms"])
        m = min(worst, key=lambda k: (worst[k], k))
        out[prof] = {"margin": m, "rule": "nenhuma margem atende H2b: menor pior par", "worst_pair_ms": worst[m]}
    return out, lines


def main(argv):
    if not argv:
        raise SystemExit(__doc__)
    camp = argv[0]
    dest = argv[argv.index("--out") + 1] if "--out" in argv else os.path.join(camp, "margens.json")
    out, lines = choose(camp)
    print("\n".join(lines))
    doc = {"campaign": os.path.basename(os.path.normpath(camp)),
           "margins": {p: v["margin"] for p, v in out.items()}, "detail": out}
    json.dump(doc, open(dest, "w"), indent=2, ensure_ascii=False)
    for p, v in out.items():
        print(f"{p}: θ_m = {v['margin']:g}° ({v['rule']})")
    print(f"margens: {dest}")
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
