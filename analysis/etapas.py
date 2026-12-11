"""Duração de cada etapa do tick: recepção, simulação, filtro e envio (METODOLOGIA.md, 3.3.1 e 3.8).

Uso: python3 -I analysis/etapas.py <campanha> [<campanha> ...] --out <pasta> [-j N]

Lê o registro TickTiming (tipo 2, protocol/LOGS.md) de cada execução
concluída, depois do mesmo descarte inicial do relatório (warmup_s), e
calcula por execução a média, a mediana e o P99 de cada etapa e do tick
inteiro. As médias das etapas somam a média do tick; os P99 não somam.

Por padrão entram só as execuções da campanha D (FoW e global, sem ataque,
arena, sem variante do filtro), as mesmas da Figura 4.3 do TCC.

Saídas em <pasta>:
- etapas.csv: uma linha por execução;
- etapas_resumo.csv: por tratamento e carga (todas as sementes e perfis
  juntos, como na Figura 4.3), a média entre as execuções das médias de cada
  etapa (`*_mean_ms`, que somam a média do tick e alimentam o gráfico
  empilhado) e a mediana entre as execuções da mediana e do P99 (`*_p50_ms` e
  `*_p99_ms`, como o P99 do tick no texto do Capítulo 4).
"""

import csv
import json
import os
import statistics
import struct
import sys
from multiprocessing import Pool

STAGES = ("recv", "sim", "fow", "send")


def frames(path, kind):
    b = open(path, "rb").read()
    off = 8
    while off + 3 <= len(b):
        k, n = b[off], struct.unpack_from("<H", b, off + 1)[0]
        if k == kind:
            yield b[off + 3: off + 3 + n]
        off += 3 + n


def pct(v, p):
    v = sorted(v)
    return v[int(p * (len(v) - 1))] if v else float("nan")


def load_campaign(camp):
    plan = {r["id"]: r for r in json.load(open(os.path.join(camp, "plan.json")))}
    env = json.load(open(os.path.join(camp, "env.json")))
    ok = set()
    for line in open(os.path.join(camp, "state.jsonl")):
        if line.strip():
            e = json.loads(line)
            if e["status"] == "ok":
                ok.add(e["id"])
    warm = int((env.get("spec") or {}).get("warmup_s", 10) * 64)
    return [(os.path.join(camp, "runs", i), plan[i], warm) for i in sorted(ok) if i in plan]


def is_d(run):
    return (run["treatment"] in ("fow", "global") and not run.get("attack") and run["map"] == "arena"
            and not run.get("fow") and run.get("telemetry", "full") == "full")


def run_stages(job):
    rundir, run, warm = job
    cols = {s: [] for s in STAGES}
    tot = []
    for body in frames(os.path.join(rundir, "server.log.bin"), 2):
        tick, _, _, r, si, f, se, _ = struct.unpack("<IqqIIIII", body)
        if tick <= warm:
            continue
        for s, v in zip(STAGES, (r, si, f, se)):
            cols[s].append(v / 1e6)
        tot.append((r + si + f + se) / 1e6)
    row = {"id": run["id"], "treatment": run["treatment"], "agents": run["agents"],
           "profile": run["profile"], "seed": run["seed"], "ticks": len(tot)}
    for s in STAGES + ("tick",):
        v = cols[s] if s != "tick" else tot
        row[f"{s}_mean_ms"] = statistics.fmean(v) if v else float("nan")
        row[f"{s}_p50_ms"] = pct(v, .5)
        row[f"{s}_p99_ms"] = pct(v, .99)
    return row


def main(argv):
    jobs = int(argv[argv.index("-j") + 1]) if "-j" in argv else max(1, (os.cpu_count() or 2) - 4)
    if "--out" not in argv:
        raise SystemExit(__doc__)
    out = argv[argv.index("--out") + 1].rstrip("/")
    skip = {argv.index(f) + 1 for f in ("-j", "--out") if f in argv}
    dirs = [a.rstrip("/") for i, a in enumerate(argv) if not a.startswith("-") and i not in skip]
    if not dirs:
        raise SystemExit(__doc__)
    todo = [j for d in dirs for j in load_campaign(d) if is_d(j[1])]
    print(f"{len(todo)} execuções da campanha D", flush=True)
    with Pool(jobs) as p:
        rows = sorted(p.map(run_stages, todo, chunksize=1),
                      key=lambda r: (r["treatment"], r["agents"], r["profile"], r["seed"]))
    os.makedirs(out, exist_ok=True)
    with open(os.path.join(out, "etapas.csv"), "w", newline="") as f:
        w = csv.DictWriter(f, list(rows[0].keys()))
        w.writeheader()
        w.writerows(rows)
    stats = [k for k in rows[0] if k.endswith("_ms")]
    cells = {}
    for r in rows:
        cells.setdefault((r["treatment"], r["agents"]), []).append(r)
    summ = []
    for (t, a), rs in sorted(cells.items()):
        s = {"treatment": t, "agents": a, "runs": len(rs)}
        for k in stats:
            agg = statistics.fmean if k.endswith("_mean_ms") else statistics.median
            s[k] = round(agg(r[k] for r in rs), 4)
        summ.append(s)
    with open(os.path.join(out, "etapas_resumo.csv"), "w", newline="") as f:
        w = csv.DictWriter(f, list(summ[0].keys()))
        w.writeheader()
        w.writerows(summ)
    for s in summ:
        print(s["treatment"], s["agents"], s["runs"], " ".join(
            f"{st}={s[st + '_mean_ms']:.4f}/{s[st + '_p99_ms']:.4f}" for st in STAGES + ("tick",)))


if __name__ == "__main__":
    main(sys.argv[1:])
