"""Análise do estudo piloto (Fase 7; METODOLOGIA.md, 3.3.7 c, 3.7.2 e 3.7.4).

Uso: python3 -I analysis/pilot.py <pasta da campanha> [<outra pasta> ...] [--out piloto.md]

Lê o metrics.csv e o pairs.csv de cada campanha (gerados por analysis/report.py),
os logs das execuções e o state.jsonl, e escreve um relatório com:

1. Invariância do custo ao perfil (regra de 3.7.3): para cada carga e
   tratamento, o P99 do tick de cada execução em P3 tem de ficar na faixa
   (mínimo a máximo) das execuções em P1. Sem parâmetro.
2. Margem θ_m e horizonte τ por perfil: atraso de exposição a mais (P95 FoW −
   P95 global, por par), omissão, exposições por margem e por envelope, banda e
   custo, por variante. Indica, por perfil, a menor margem com todos os pares
   abaixo de 50 ms (H2b) e, entre elas, a de menor banda.
3. Estabilização (3.7.2 e 3.7.4): aquecimento = excesso do custo do tick no início da
   execução em relação ao custo esperado pela carga de trabalho. No FoW, o tempo
   de tick acompanha a cena (pares oclusos gastam os 10 raios; visíveis param no
   primeiro raio livre), então cada segundo é dividido pelo previsto por
   a·oclusos + b·visíveis + c (mínimos quadrados nos segundos depois de 30 s,
   contagens do registro de visibilidade); no global, pela mediana dos segundos
   depois de 30 s. A curva é a média entre as execuções da mesma carga e
   tratamento. Há aquecimento se, nos primeiros 30 s, a curva passar do maior
   desvio que ela tem depois de 30 s (o ruído normal da execução; sem
   parâmetro, como a regra de invariância); estabilização = segundo seguinte ao
   último em que isso acontece, e 0 se não acontece.
4. Efeito do relevo: arena × mapa plano (FoW, P2a), omissão, atraso de
   exposição a mais e Divergência de Trajetória.
5. Perturbação da instrumentação: P99 e média do tick com telemetria completa
   × mínima, nas mesmas condições.
6. Capacidade: período de envio dos agentes (P99 e máximo), espaço em disco
   por execução e exclusões.
"""

import csv
import glob
import json
import os
import statistics
import struct
import subprocess
import sys
from collections import defaultdict

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
PY = sys.executable
HZ = 64


def frames(path, kinds):
    b = open(path, "rb").read()
    off = 8
    while off + 3 <= len(b):
        k = b[off]
        n = struct.unpack_from("<H", b, off + 1)[0]
        if k in kinds:
            yield k, b[off + 3:off + 3 + n]
        off += 3 + n


def tick_durations(rundir):
    d = {}
    for _, body in frames(os.path.join(rundir, "server.log.bin"), {2}):
        tick, sched, start, r, si, f, se, flags = struct.unpack("<IqqIIIII", body)
        d[tick] = (r + si + f + se) / 1e6
    return d


def pct(v, q):
    v = sorted(x for x in v if x == x)
    if not v:
        return float("nan")
    return v[min(len(v) - 1, int(q * (len(v) - 1) + 0.5))]


def fnum(x, nd=2):
    if x is None or x == "" or (isinstance(x, float) and x != x):
        return "—"
    return f"{float(x):.{nd}f}"


def load(camps):
    rows, pairs, plan, state = [], [], {}, defaultdict(list)
    for c in camps:
        for r in csv.DictReader(open(os.path.join(c, "metrics.csv"))):
            r["_camp"] = c
            rows.append(r)
        pp = os.path.join(c, "pairs.csv")
        if os.path.exists(pp):
            pairs += list(csv.DictReader(open(pp)))
        for r in json.load(open(os.path.join(c, "plan.json"))):
            plan[r["id"]] = (c, r)
        sp = os.path.join(c, "state.jsonl")
        if os.path.exists(sp):
            for line in open(sp):
                if line.strip():
                    e = json.loads(line)
                    state[e["id"]].append(e)
    for r in rows:
        for k in ("agents", "seed"):
            r[k] = int(r[k])
        for k, v in list(r.items()):
            if k not in ("id", "treatment", "profile", "map", "attack", "variant", "telemetry", "_camp", "attack_mag",
                         "agents", "seed"):
                try:
                    r[k] = float(v)
                except (TypeError, ValueError):
                    pass
    for p in pairs:
        p["agents"], p["seed"] = int(p["agents"]), int(p["seed"])
        for k in ("c3_diff_kbps", "c5_diff_ms", "exposure_diff_ms"):
            p[k] = float(p[k])
    return rows, pairs, plan, state


def margin_of(variant):
    for part in (variant or "").split():
        if part.startswith("margin="):
            return float(part.split("=")[1])
    return 15.0


def tau_of(variant, profile):
    for part in (variant or "").split():
        if part.startswith("tau_ms="):
            return float(part.split("=")[1])
    prof = json.load(open(os.path.join(ROOT, "bench", "profiles.json")))
    return prof[profile]["tau_ms"]


def invariance(rows, L):
    L.append("## 1. Invariância do custo ao perfil de rede\n")
    L.append("Regra (3.7.3): o P99 do tick de cada execução em P3 tem de ficar dentro da faixa "
             "(mínimo a máximo) das execuções em P1, na mesma carga e tratamento. "
             "Execuções com θ_m e τ padrão, telemetria completa.\n")
    L.append("| Carga | Tratamento | P1: P99 por semente (ms) | Faixa P1 | P3: P99 por semente (ms) | Dentro? |")
    L.append("|---|---|---|---|---|---|")
    base = [r for r in rows if not r["variant"] and r["telemetry"] == "full" and r["map"] == "arena" and not r["attack"]]
    allok, any_ = True, False
    for a in sorted({r["agents"] for r in base}):
        for t in ("fow", "global"):
            p1 = sorted((r["seed"], r["c1_p99_ms"]) for r in base if r["agents"] == a and r["treatment"] == t and r["profile"] == "P1")
            p3 = sorted((r["seed"], r["c1_p99_ms"]) for r in base if r["agents"] == a and r["treatment"] == t and r["profile"] == "P3")
            if not p1 or not p3:
                continue
            any_ = True
            lo, hi = min(v for _, v in p1), max(v for _, v in p1)
            ok = all(lo <= v <= hi for _, v in p3)
            allok &= ok
            L.append(f"| {a} | {t} | {', '.join(f'{v:.3f}' for _, v in p1)} | {lo:.3f}–{hi:.3f} | "
                     f"{', '.join(f'{v:.3f}' for _, v in p3)} | {'sim' if ok else '**não**'} |")
    if any_:
        L.append("")
        L.append("**Resultado:** " + ("a invariância vale; a campanha D fica em P1." if allok else
                 "a invariância **não** vale; pela regra, a campanha D é refeita cruzando os 4 perfis (400 execuções)."))
    L.append("")
    return allok if any_ else None


def margins(rows, pairs, L):
    L.append("## 2. Margem θ_m e horizonte τ por perfil\n")
    L.append("Atraso de exposição a mais = P95 FoW − P95 global no par (mesma carga, perfil, semente e mapa); "
             "H2b exige < 50 ms em **todos** os pares. Banda = kbps por cliente com FoW; "
             "Δbanda = FoW − global (C3 exige ≤ 0). Exposições = trios enviados só pela margem ou só pelo envelope.\n")
    fow = [r for r in rows if r["treatment"] == "fow" and r["telemetry"] == "full" and r["map"] == "arena"
           and not r["attack"] and r["agents"] == 16]
    pidx = {(p["profile"], p["seed"], p["variant"]): p for p in pairs if p["agents"] == 16 and p["map"] == "arena"}
    choice = {}
    for prof in ("P1", "P2a", "P2b", "P3"):
        rs = [r for r in fow if r["profile"] == prof]
        if not rs:
            continue
        L.append(f"### {prof}\n")
        L.append("| θ_m (°) | τ (ms) | Sementes | Exposição a mais, P95 (ms) | Omissão | Exp. margem | Exp. envelope | Banda (kbps) | Δbanda (kbps) | C1 P99 (ms) | Vazamentos |")
        L.append("|---|---|---|---|---|---|---|---|---|---|---|")
        groups = defaultdict(list)
        for r in rs:
            groups[(margin_of(r["variant"]), tau_of(r["variant"], prof))].append(r)
        cand = []
        for (m, tau), g in sorted(groups.items()):
            diffs, omis, em, ee, kb, dkb, c1, leaks = [], [], [], [], [], [], [], 0
            for r in g:
                p = pidx.get((prof, r["seed"], r["variant"]))
                if p:
                    diffs.append(p["exposure_diff_ms"])
                    dkb.append(p["c3_diff_kbps"])
                omis.append(r["omission"])
                kb.append(r["c3_kbps"])
                c1.append(r["c1_p99_ms"])
                leaks += int(r["leaks"]) if r["leaks"] == r["leaks"] else 0
                cj = os.path.join(r["_camp"], "runs", r["id"], "confidentiality.json")
                if os.path.exists(cj):
                    c = json.load(open(cj))
                    em.append(c["exposure"]["margin"])
                    ee.append(c["exposure"]["envelope"])
            seeds = sorted(r["seed"] for r in g)
            ok = bool(diffs) and all(d < 50 for d in diffs) and leaks == 0
            if ok:
                cand.append((m, tau, statistics.fmean(kb), len(diffs)))
            L.append(f"| {m:g} | {tau:g} | {','.join(map(str, seeds))} | "
                     f"{', '.join(f'{d:.1f}' for d in diffs) or '— (sem par)'} | "
                     f"{statistics.fmean(omis):.2%} | {fnum(statistics.fmean(em) if em else None, 0)} | "
                     f"{fnum(statistics.fmean(ee) if ee else None, 0)} | {statistics.fmean(kb):.1f} | "
                     f"{', '.join(f'{d:.1f}' for d in dkb) or '—'} | {max(c1):.3f} | {leaks} |")
        L.append("")
        if cand:
            mmin = min(c[0] for c in cand)
            best = min((c for c in cand if c[0] == mmin), key=lambda c: c[2])
            choice[prof] = best
            L.append(f"Menor θ_m com todos os pares < 50 ms e sem vazamento: **{best[0]:g}°** "
                     f"(τ = {best[1]:g} ms, banda {best[2]:.1f} kbps, {best[3]} par(es)).\n")
        else:
            choice[prof] = None
            L.append("Nenhuma variante atende H2b em todos os pares medidos: é um limite da arquitetura neste perfil.\n")
    return choice


def tick_workload(rundir):
    """Por segundo: tempo total de tick (ms), pares oclusos e pares visíveis
    (visível, por margem ou por envelope) do registro de visibilidade."""
    tt = tick_durations(rundir)
    occ, vis = defaultdict(int), defaultdict(int)
    for _, body in frames(os.path.join(rundir, "server.log.bin"), {6}):
        tick, _obs, n = struct.unpack_from("<IBB", body)
        for st in body[6:6 + n]:
            if st == 3:
                occ[tick] += 1
            elif st in (0, 1, 2):
                vis[tick] += 1
    if not tt:
        return [], [], []
    T, O, V = [], [], []
    for s in range(max(tt) // HZ):
        ts = [t for t in range(s * HZ + 1, (s + 1) * HZ + 1) if t in tt]
        T.append(statistics.fmean(tt[t] for t in ts) if ts else float("nan"))
        O.append(sum(occ[t] for t in ts) / max(len(ts), 1))
        V.append(sum(vis[t] for t in ts) / max(len(ts), 1))
    return T, O, V


def normalized_curve(T, O, V, fow):
    import numpy as np
    T, O, V = np.array(T), np.array(O), np.array(V)
    k = np.arange(len(T)) >= 30
    k &= ~np.isnan(T)
    if k.sum() < 10:
        return None
    if fow:
        A = np.stack([O[k], V[k], np.ones(k.sum())], 1)
        coef = np.linalg.lstsq(A, T[k], rcond=None)[0]
        pred = coef[0] * O + coef[1] * V + coef[2]
    else:
        pred = np.full(len(T), float(np.median(T[k])))
    return list(T / pred)


def stabilization(rows, plan, L):
    L.append("## 3. Período de estabilização\n")
    L.append("Aquecimento = excesso do custo do tick no início em relação ao custo esperado pela carga de "
             "trabalho. FoW: cada segundo dividido pelo previsto por a·oclusos + b·visíveis + c (ajuste nos "
             "segundos depois de 30 s), porque o custo do filtro acompanha a cena; global: pela mediana depois "
             "de 30 s. Média entre as execuções da mesma carga e tratamento. Há aquecimento se, nos primeiros 30 s, "
             "a curva passar do maior desvio que ela mesma tem depois de 30 s (o ruído normal da execução); "
             "estabilização = segundo seguinte ao último em que isso acontece. Execuções com telemetria completa e "
             "sem ataque.\n")
    curves = defaultdict(list)
    for r in rows:
        if r["telemetry"] != "full" or r["attack"]:
            continue
        T, O, V = tick_workload(os.path.join(r["_camp"], "runs", r["id"]))
        c = normalized_curve(T, O, V, r["treatment"] == "fow") if T else None
        if c:
            curves[(r["agents"], r["treatment"])].append(c)
    L.append("| Carga | Tratamento | Execuções | Desvio médio nos s 1–10 (%) | Maior excesso nos s 1–30 (%) | Ruído: desvio máx. depois de 30 s (%) | Estabiliza em (s) |")
    L.append("|---|---|---|---|---|---|---|")
    worst = 0
    for (a, t), cs in sorted(curves.items()):
        n = min(len(c) for c in cs)
        mean = [statistics.fmean(c[s] for c in cs) for s in range(n)]
        late = max((abs(m - 1) for m in mean[30:]), default=float("nan"))
        early = max(m - 1 for m in mean[:min(30, n)])
        stab = 0
        for s in range(min(30, n)):
            if mean[s] - 1 > late:
                stab = s + 1
        worst = max(worst, stab)
        ex = ", ".join(f"{100 * (m - 1):.0f}" for m in mean[:10])
        L.append(f"| {a} | {t} | {len(cs)} | {ex} | {100 * early:.1f} | {100 * late:.1f} | {stab} |")
    L.append("")
    L.append(f"**Maior período de estabilização:** {worst} s "
             + ("(o descarte de 10 s basta)." if worst <= 10 else f"(**o descarte de 10 s não basta**; propor {worst} s)."))
    L.append("")
    return worst


def divergence_p95(camp, rid, run):
    trace = os.path.join(camp, "traces", run["map"], f"n{run['agents']}_s{run['seed']}.trace")
    if not os.path.exists(trace):
        trace = os.path.join(ROOT, "traces", run["map"], f"n{run['agents']}_s{run['seed']}.trace")
    out = subprocess.run([PY, "-I", os.path.join(ROOT, "analysis", "divergence.py"), trace,
                          os.path.join(camp, "runs", rid)], capture_output=True, text=True).stdout
    p95 = []
    for line in out.splitlines():
        parts = line.split()
        if len(parts) >= 5 and parts[0].isdigit():
            try:
                p95.append(float(parts[3]))
            except ValueError:
                pass
    return max(p95) if p95 else float("nan")


def terrain(rows, pairs, plan, L):
    L.append("## 4. Efeito do relevo (arena × mapa plano)\n")
    L.append("FoW e global, 16 agentes, P2a, θ_m e τ padrão. Divergência de Trajetória = maior P95 por agente "
             "(m) entre a posição aplicada pelo servidor e a do traço (analysis/divergence.py); mede o efeito de "
             "saltos e desníveis sob perda, já que os agentes não reagem.\n")
    L.append("| Mapa | Semente | Omissão (FoW) | Exposição a mais, P95 (ms) | Divergência P95 máx. (m) |")
    L.append("|---|---|---|---|---|")
    pidx = {(p["map"], p["seed"]): p for p in pairs if p["agents"] == 16 and p["profile"] == "P2a" and not p["variant"]}
    for mp in ("arena", "arena_flat"):
        for r in sorted((r for r in rows if r["map"] == mp and r["treatment"] == "fow" and r["profile"] == "P2a"
                         and r["agents"] == 16 and not r["variant"] and r["telemetry"] == "full"), key=lambda r: r["seed"]):
            p = pidx.get((mp, r["seed"]))
            dv = divergence_p95(r["_camp"], r["id"], plan[r["id"]][1])
            L.append(f"| {mp} | {r['seed']} | {r['omission']:.2%} | {fnum(p['exposure_diff_ms'] if p else None, 1)} | {fnum(dv, 3)} |")
    L.append("")


def perturbation(rows, L):
    L.append("## 5. Perturbação da instrumentação\n")
    L.append("Mesmas condições (FoW, P1, θ_m e τ padrão), telemetria completa × mínima (só o registro do tempo de "
             "cada tick). Diferença relativa da média entre sementes.\n")
    L.append("| Carga | Telemetria | P99 do tick por semente (ms) | Média do P99 (ms) |")
    L.append("|---|---|---|---|")
    res = {}
    for a in (16, 32):
        for tel in ("full", "minimal"):
            rs = sorted((r for r in rows if r["agents"] == a and r["treatment"] == "fow" and r["profile"] == "P1"
                         and not r["variant"] and r["telemetry"] == tel and r["map"] == "arena"), key=lambda r: r["seed"])
            if rs:
                res[(a, tel)] = statistics.fmean(r["c1_p99_ms"] for r in rs)
                L.append(f"| {a} | {tel} | {', '.join(f'{r['c1_p99_ms']:.3f}' for r in rs)} | {res[(a, tel)]:.3f} |")
    L.append("")
    for a in (16, 32):
        if (a, "full") in res and (a, "minimal") in res:
            f, m = res[(a, "full")], res[(a, "minimal")]
            L.append(f"- {a} agentes: a instrumentação completa muda o P99 em {100 * (f - m) / m:+.1f}% ({f - m:+.3f} ms).")
    L.append("")
    return res


def capacity(rows, state, L):
    L.append("## 6. Capacidade da máquina e exclusões\n")
    L.append("| Carga | Execuções | Período de envio, P99 máx. (ms) | Máx. (ms) | Gerador válido em todas? | Disco por execução (MB) |")
    L.append("|---|---|---|---|---|---|")
    for a in sorted({r["agents"] for r in rows}):
        rs = [r for r in rows if r["agents"] == a and r["telemetry"] == "full"]
        p99s, mxs, valid, mb = [], [], True, []
        for r in rs:
            d = os.path.join(r["_camp"], "runs", r["id"])
            ag = json.load(open(os.path.join(d, "agents.json")))
            p99s.append(ag["send_interval_p99_ms"])
            mxs.append(ag["send_interval_max_ms"])
            valid &= bool(ag["send_valid"])
            mb.append(sum(os.path.getsize(f) for f in glob.glob(os.path.join(d, "*")) if os.path.isfile(f)) / 1e6)
        L.append(f"| {a} | {len(rs)} | {max(p99s):.3f} | {max(mxs):.3f} | {'sim' if valid else '**não**'} | {statistics.fmean(mb):.0f} |")
    L.append("")
    exc = [(i, e["reason"]) for i, es in state.items() for e in es if e["status"] != "ok"]
    L.append(f"Exclusões registradas: {len(exc)}" + ("" if not exc else ""))
    for i, why in exc:
        L.append(f"- `{i}`: {why}")
    L.append("")


def main(argv):
    out = "piloto.md"
    if "--out" in argv:
        i = argv.index("--out")
        out = argv[i + 1]
        argv = argv[:i] + argv[i + 2:]
    if not argv:
        raise SystemExit(__doc__)
    rows, pairs, plan, state = load(argv)
    L = ["# Estudo piloto (Fase 7)\n", f"Campanhas: {', '.join(f'`{c}`' for c in argv)}. Gerado por `analysis/pilot.py`.\n"]
    invariance(rows, L)
    margins(rows, pairs, L)
    stabilization(rows, plan, L)
    terrain(rows, pairs, plan, L)
    perturbation(rows, L)
    capacity(rows, state, L)
    open(out, "w").write("\n".join(L) + "\n")
    print(f"relatório: {out}")


if __name__ == "__main__":
    main(sys.argv[1:])
