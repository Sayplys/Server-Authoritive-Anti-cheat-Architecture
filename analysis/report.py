"""Relatório de uma campanha: da saída bruta às tabelas de C1–C5 e H1–H4 (METODOLOGIA.md, 3.6 e 3.7.5).

Uso: python3 -I analysis/report.py <pasta da campanha> [-j N]
     python3 -I analysis/report.py <campanha> <campanha> ... --out <pasta> [-j N]

Com várias campanhas (D30: a suplementar do A1 completa a S da oficial), as
execuções concluídas de todas entram juntas nos pares, nos critérios e nas
células, com as mesmas regras; uma exclusão refeita com sucesso numa campanha
seguinte aparece como substituída. O cabeçalho dá o commit de cada campanha.
Com uma campanha só, o relatório é o mesmo de sempre, na pasta dela.

Para cada execução concluída (state.jsonl), lê os logs (protocol/LOGS.md),
roda os oráculos se ainda não rodaram (oracles/integrity.py e
oracles/confidentiality.py) e calcula, depois do descarte inicial (warmup_s):

- C1: P99 da duração do tick (ms) e fatia do filtro;   C4: ticks atrasados;
- C3: banda por cliente (kbps, com 28 B de IP/UDP por datagrama);
- C5: P95 da latência de resposta (ms), sem o atacante;
- H1: violações das 9 invariantes (8 e 9 só com -combat) e falsos positivos
  dos agentes legítimos (rejeições e truncamentos anômalos; overflow só sem
  rede emulada);
- H2a: vazamentos;  H2b: P95 do atraso de exposição; omissão (relatada);
- combate (-combat, D31, descritivas): fatia do combate no tick e cobertura
  do oráculo (disparos auditados, acertos, Casos de Fronteira). A taxa de
  acerto mede o gerador e a dessincronização do replay, não a mira de um
  jogador: não é critério.

Agrega por célula (tratamento, carga, perfil, mapa, ataque) com média,
mediana, mínimo e máximo; forma os pares FoW × global (mesma carga, perfil,
semente e mapa); aplica a regra "todas as execuções / todos os pares"; e
desenha boxplots em SVG. Saída: report.md, metrics.csv, pairs.csv e figs/.
A hipótese geral é decidida na carga nominal (16 agentes); as demais cargas e
P3 são limites.
"""

import csv
import math
import json
import os
import statistics
import struct
import subprocess
import sys

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
PY = sys.executable
TICK_MS = 15.625
NOMINAL = 16


def frames(path, kinds):
    b = open(path, "rb").read()
    off = 8
    while off + 3 <= len(b):
        k, n = b[off], struct.unpack_from("<H", b, off + 1)[0]
        if k in kinds:
            yield k, b[off + 3: off + 3 + n]
        off += 3 + n


def pct(v, p):
    v = sorted(v)
    return v[int(p * (len(v) - 1))] if v else float("nan")


def variant_name(run):
    """Variante do FoW do piloto (θ_m e τ), vazia nas campanhas oficiais."""
    v = run.get("fow") or {}
    return " ".join(f"{k}={v[k]:g}" for k in ("margin", "tau_ms") if k in v)


def run_metrics(rundir, run, warm_ticks, jobs):
    s = json.load(open(os.path.join(rundir, "summary.json")))
    a = json.load(open(os.path.join(rundir, "agents.json")))
    atk = a.get("attack")
    attacker = atk["player"] if atk else None
    m = {"id": run["id"], "treatment": run["treatment"], "agents": run["agents"], "profile": run["profile"],
         "seed": run["seed"], "map": run["map"], "attack": run["attack"] or "", "attack_mag": run.get("attack_mag") or "",
         "variant": variant_name(run), "telemetry": s.get("telemetry", "full"),
         "combat": s.get("combat") is not None}
    # C1, C4, fatia do filtro e do combate (tipo 8, já dentro de sim_ns).
    dur, late, fow, cshare = [], 0, [], []
    combat_ns = {}
    for k, body in frames(os.path.join(rundir, "server.log.bin"), {2, 8}):
        if k == 8:
            tick, ns = struct.unpack_from("<II", body)
            combat_ns[tick] = ns
            continue
        tick, sched, start, r, si, f, se, flags = struct.unpack("<IqqIIIII", body)
        if tick <= warm_ticks:
            continue
        tot = r + si + f + se
        dur.append(tot / 1e6)
        fow.append(f / tot if tot else 0)
        if tick in combat_ns:
            cshare.append(combat_ns[tick] / tot if tot else 0)
        late += flags & 1
    m["c1_p99_ms"] = pct(dur, .99)
    m["tick_max_ms"] = max(dur, default=float("nan"))
    m["fow_share"] = statistics.fmean(fow) if fow else float("nan")
    m["combat_share"] = statistics.fmean(cshare) if cshare else float("nan")
    m["c4_late"] = late
    if m["telemetry"] != "full":
        # Telemetria mínima (piloto): só o tempo do tick; sem dados para o resto.
        for k in ("c3_kbps", "c5_p95_ms", "fp", "fpr", "violations", "leaks", "boundary",
                  "exposure_p95_ms", "exposure_unserved", "omission", "shots", "shot_hits", "shot_boundary"):
            m[k] = float("nan")
        return m
    # C3: banda por cliente.
    nbytes, ticks = 0, set()
    for _, body in frames(os.path.join(rundir, "send.log.bin"), {5}):
        tick = struct.unpack_from("<I", body, 0)[0]
        if tick > warm_ticks and len(body) > 16 and body[16] == 4:
            nbytes += len(body) - 13 + 28
            ticks.add(tick)
    secs = len(ticks) / 64 if ticks else float("nan")
    m["c3_kbps"] = nbytes * 8 / 1000 / (run["agents"] * secs) if ticks else float("nan")
    # C5.
    lat = []
    for _, body in frames(os.path.join(rundir, "agents.log.bin"), {11}):
        ag, seq, sent, ack = struct.unpack("<BIqq", body)
        if seq > warm_ticks and ag != attacker:
            lat.append((ack - sent) / 1e6)
    m["c5_p95_ms"] = pct(lat, .95)
    # H1: falsos positivos dos legítimos.
    net = run["profile"] != "P0"
    legit = [p for p in s["players"] if p["id"] != attacker]
    fp = sum(p["rejects"] + p["trunc_anomaly"] + (0 if net else p["discard_overflow"]) for p in legit)
    applied = sum(p["applied"] for p in legit)
    m["fp"] = fp
    m["fpr"] = fp / applied if applied else float("nan")
    # Oráculos (com cache).
    ij = os.path.join(rundir, "integrity.json")
    if not os.path.exists(ij):
        subprocess.run([PY, "-I", os.path.join(ROOT, "oracles", "integrity.py"), rundir,
                        os.path.join(ROOT, "maps", run["map"] + ".json")], capture_output=True)
    integ = json.load(open(ij))
    m["violations"] = sum(integ["violations"].values())
    cb = integ.get("combat") or {}
    m["shots"] = cb.get("shots", float("nan")) if m["combat"] else float("nan")
    m["shot_hits"] = cb.get("hit", float("nan")) if m["combat"] else float("nan")
    m["shot_boundary"] = cb.get("boundary", float("nan")) if m["combat"] else float("nan")
    cj = os.path.join(rundir, "confidentiality.json")
    if not os.path.exists(cj):
        subprocess.run([PY, "-I", os.path.join(ROOT, "oracles", "confidentiality.py"), rundir,
                        os.path.join(ROOT, "maps", run["map"] + ".json"), "-j", str(jobs)], capture_output=True)
    conf = json.load(open(cj))
    m["leaks"] = conf["leak"]["confirmed"]
    m["boundary"] = conf["leak"]["boundary_cases"]
    m["exposure_p95_ms"] = conf["exposure_delay_ms"]["p95"]
    m["exposure_unserved"] = conf["exposure_delay_ms"]["unserved"]
    m["omission"] = conf["omission"]["rate"]
    return m


# --------------------------------------------------------------------- SVG

PALETTE = {"fow": "#3f6fb5", "global": "#c0782f", "fow3": "#5f9e6e", "fow3e": "#8a6bb8", "fowne": "#b5566a"}


def boxplot_svg(path, title, ylabel, groups, line=None, line_label=""):
    """groups: [(rótulo, série, [valores])]. Caixa Q1–Q3, mediana, bigodes no
    mínimo e no máximo, e os pontos; linha horizontal opcional (limite)."""
    W, H, L, R, T, B = 760, 380, 70, 20, 40, 70
    groups = [g for g in groups if any(v == v for v in g[2])]  # sem grupos vazios
    vals = [v for _, _, vs in groups for v in vs if v == v]
    if line is not None:
        vals.append(line)
    if not vals:
        return
    lo, hi = min(min(vals), 0), max(max(vals), 0)
    if hi == lo:
        hi = lo + 1
    # Marcas "redondas" (1, 2 ou 5 × 10^k).
    raw = (hi - lo) / 5
    mag = 10 ** math.floor(math.log10(raw))
    step = next(m * mag for m in (1, 2, 5, 10) if m * mag >= raw)
    lo = step * math.floor(lo / step)
    hi = step * math.ceil(hi / step)
    if line is not None and hi - line < step / 2:
        hi += step  # folga para o rótulo da linha-limite
    y = lambda v: T + (H - T - B) * (1 - (v - lo) / (hi - lo))
    n = len(groups)
    bw = min(48, (W - L - R) / max(n, 1) * 0.6)
    x = lambda i: L + (W - L - R) * (i + 0.5) / n
    o = [f'<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 {W} {H}" font-family="sans-serif" font-size="12">',
         f'<rect width="{W}" height="{H}" fill="#ffffff"/>',
         f'<text x="{W / 2}" y="22" text-anchor="middle" font-size="14" fill="#222">{title}</text>',
         f'<text transform="translate(16,{(H - B + T) / 2}) rotate(-90)" text-anchor="middle" fill="#444">{ylabel}</text>']
    for k in range(int(round((hi - lo) / step)) + 1):
        v = lo + step * k
        o.append(f'<line x1="{L}" x2="{W - R}" y1="{y(v):.1f}" y2="{y(v):.1f}" stroke="#e6e6e6"/>')
        o.append(f'<text x="{L - 6}" y="{y(v) + 4:.1f}" text-anchor="end" fill="#555">{v:g}</text>')
    if line is not None:
        o.append(f'<line x1="{L}" x2="{W - R}" y1="{y(line):.1f}" y2="{y(line):.1f}" stroke="#b3261e" stroke-dasharray="6 4"/>')
        o.append(f'<text x="{W - R}" y="{y(line) - 5:.1f}" text-anchor="end" fill="#b3261e">{line_label}</text>')
    for i, (lab, series, vs) in enumerate(groups):
        vs = sorted(v for v in vs if v == v)
        cx, col = x(i), PALETTE.get(series, "#666")
        if vs:
            q1, med, q3 = pct(vs, .25), pct(vs, .5), pct(vs, .75)
            o.append(f'<line x1="{cx:.1f}" x2="{cx:.1f}" y1="{y(vs[0]):.1f}" y2="{y(vs[-1]):.1f}" stroke="{col}"/>')
            o.append(f'<rect x="{cx - bw / 2:.1f}" y="{y(q3):.1f}" width="{bw:.1f}" height="{max(1, y(q1) - y(q3)):.1f}" '
                     f'fill="{col}" fill-opacity="0.25" stroke="{col}"/>')
            o.append(f'<line x1="{cx - bw / 2:.1f}" x2="{cx + bw / 2:.1f}" y1="{y(med):.1f}" y2="{y(med):.1f}" stroke="{col}" stroke-width="2.5"/>')
            for v in vs:
                o.append(f'<circle cx="{cx:.1f}" cy="{y(v):.1f}" r="2.5" fill="{col}"/>')
        for j, part in enumerate(lab.split("\n")):
            o.append(f'<text x="{cx:.1f}" y="{H - B + 18 + 14 * j}" text-anchor="middle" fill="#333">{part}</text>')
    o.append("</svg>")
    open(path, "w").write("\n".join(o))


# --------------------------------------------------------------------- relatório

def fmt(v, d=3):
    if isinstance(v, float):
        return "—" if v != v else f"{v:.{d}f}"
    return str(v)


def git_tag(commit):
    r = subprocess.run(["git", "-C", ROOT, "describe", "--tags", "--exact-match", commit or "HEAD"],
                       capture_output=True, text=True)
    return r.stdout.strip() if r.returncode == 0 else ""


def load_campaign(camp):
    plan = {r["id"]: r for r in json.load(open(os.path.join(camp, "plan.json")))}
    env = json.load(open(os.path.join(camp, "env.json")))
    state = {}
    for line in open(os.path.join(camp, "state.jsonl")):
        if line.strip():
            e = json.loads(line)
            state.setdefault(e["id"], []).append(e)
    ok_ids = [i for i in plan if any(e["status"] == "ok" for e in state.get(i, []))]
    excluded = [(i, e["reason"]) for i, es in state.items() for e in es if e["status"] != "ok"]
    return {"dir": camp, "plan": plan, "env": env, "spec": env.get("spec") or {}, "ok": ok_ids, "excluded": excluded}


def main(argv):
    jobs = int(argv[argv.index("-j") + 1]) if "-j" in argv else max(1, (os.cpu_count() or 2) - 4)
    out = argv[argv.index("--out") + 1].rstrip("/") if "--out" in argv else None
    skip = {argv.index(f) + 1 for f in ("-j", "--out") if f in argv}
    dirs = [a.rstrip("/") for i, a in enumerate(argv) if not a.startswith("-") and i not in skip]
    if not dirs or (len(dirs) > 1 and not out):
        raise SystemExit(__doc__)
    camps = [load_campaign(d) for d in dirs]
    camp = out or dirs[0]
    os.makedirs(camp, exist_ok=True)
    env, spec = camps[0]["env"], camps[0]["spec"]
    seen = {}
    for c in camps:
        for rid in c["ok"]:
            if rid in seen:
                raise SystemExit(f"{rid} concluída em {seen[rid]} e em {c['dir']}")
            seen[rid] = c["dir"]
    plan = {rid: r for c in camps for rid, r in c["plan"].items()}
    ok_ids = list(seen)
    # Exclusão refeita com sucesso numa campanha seguinte: substituída.
    excluded = [(i, why + (f" (substituída: concluída em `{seen[i]}`, D30)" if i in seen else ""))
                for c in camps for i, why in c["excluded"]]
    rows = []
    k = 0
    for c in camps:
        warm = int(c["spec"].get("warmup_s", 10) * 64)
        for rid in sorted(c["ok"]):
            k += 1
            print(f"[{k}/{len(ok_ids)}] {rid}", flush=True)
            rows.append(run_metrics(os.path.join(c["dir"], "runs", rid), c["plan"][rid], warm, jobs))
    keys = list(rows[0].keys()) if rows else []
    with open(os.path.join(camp, "metrics.csv"), "w", newline="") as f:
        w = csv.DictWriter(f, keys)
        w.writeheader()
        w.writerows(rows)
    # Execuções com telemetria mínima ficam só no metrics.csv (perturbação da
    # instrumentação): fora dos pares e dos critérios.
    rows = [r for r in rows if r["telemetry"] == "full"]

    # Pares FoW × global.
    # Cada FoW (e cada variante do piloto) é pareado com o global da mesma condição.
    # Com e sem -combat não se pareiam (D31).
    cond = lambda r: (r["agents"], r["profile"], r["seed"], r["map"], r["attack"], r["combat"])
    glob = {cond(r): r for r in rows if r["treatment"] == "global"}
    pairs = []
    for r in rows:
        a, p, s, mp, att, cb = cond(r)
        g = glob.get(cond(r))
        if r["treatment"] == "fow" and not att and g:
            pairs.append({"agents": a, "profile": p, "seed": s, "map": mp, "variant": r["variant"], "combat": cb,
                          "c3_diff_kbps": r["c3_kbps"] - g["c3_kbps"], "c4_fow": r["c4_late"], "c4_global": g["c4_late"],
                          "c5_diff_ms": r["c5_p95_ms"] - g["c5_p95_ms"],
                          "exposure_diff_ms": r["exposure_p95_ms"] - g["exposure_p95_ms"]})
    with open(os.path.join(camp, "pairs.csv"), "w", newline="") as f:
        if pairs:
            w = csv.DictWriter(f, list(pairs[0].keys()))
            w.writeheader()
            w.writerows(pairs)

    # Critérios: regra "todas as execuções / todos os pares", por carga.
    loads = sorted({r["agents"] for r in rows})
    crit = []

    def rule(name, h, origin, items, test, show):
        for a in loads:
            its = [x for x in items if x["agents"] == a]
            if not its:
                continue
            fails = [x for x in its if not test(x)]
            vals = [show(x) for x in its]
            crit.append({"h": h, "name": name, "agents": a, "n": len(its), "fails": len(fails), "origin": origin,
                         "worst": max(vals) if vals else float("nan")})

    fowruns = [r for r in rows if r["treatment"] == "fow"]
    rule("Violações = 0", "H1", "segurança", rows, lambda x: x["violations"] == 0, lambda x: x["violations"])
    rule("FPR = 0", "H1", "honesto", rows, lambda x: x["fp"] == 0, lambda x: x["fp"])
    rule("Vazamentos = 0", "H2a", "segurança", fowruns, lambda x: x["leaks"] == 0, lambda x: x["leaks"])
    rule("Atraso de exposição a mais, P95 < 50 ms", "H2b", "Liu et al. (2022)", pairs,
         lambda x: x["exposure_diff_ms"] < 50, lambda x: x["exposure_diff_ms"])
    rule("C1 P99 do tick ≤ 4,69 ms", "H3", "Randall (2020)", fowruns, lambda x: x["c1_p99_ms"] <= 4.69, lambda x: x["c1_p99_ms"])
    rule("C4 ticks atrasados FoW ≤ global", "H3", "comparativa", pairs, lambda x: x["c4_fow"] <= x["c4_global"],
         lambda x: x["c4_fow"] - x["c4_global"])
    rule("C3 banda FoW ≤ global", "H4", "comparativa", pairs, lambda x: x["c3_diff_kbps"] <= 0, lambda x: x["c3_diff_kbps"])
    rule("C5 diferença P95 ≤ 15,625 ms", "H4", "resolução do sistema", pairs, lambda x: x["c5_diff_ms"] <= TICK_MS,
         lambda x: x["c5_diff_ms"])

    # Figuras.
    figs = os.path.join(camp, "figs")
    os.makedirs(figs, exist_ok=True)
    profs = sorted({r["profile"] for r in rows})
    base = [r for r in rows if not r["attack"] and not r["combat"]]
    boxplot_svg(os.path.join(figs, "c1_tick_p99.svg"), "C1: P99 do tick por carga", "ms",
                [(f"{a} ag.\n{t}", t, [r["c1_p99_ms"] for r in base if r["agents"] == a and r["treatment"] == t])
                 for a in loads for t in ("fow", "global")], 4.69, "4,69 ms (Randall, 2020)")
    boxplot_svg(os.path.join(figs, "c3_banda.svg"), "C3: banda por cliente", "kbps (com IP/UDP)",
                [(f"{p} {a} ag.\n{t}", t, [r["c3_kbps"] for r in base if r["profile"] == p and r["agents"] == a and r["treatment"] == t])
                 for p in profs for a in loads for t in ("fow", "global")])
    boxplot_svg(os.path.join(figs, "c5_diferenca.svg"), "C5: diferença FoW − global do P95 da latência de resposta", "ms",
                [(f"{p}\n{a} ag.", "fow", [x["c5_diff_ms"] for x in pairs if x["profile"] == p and x["agents"] == a])
                 for p in profs for a in loads], TICK_MS, "1 tick")
    boxplot_svg(os.path.join(figs, "h2b_exposicao.svg"), "H2b: diferença FoW − global do P95 do atraso de exposição", "ms",
                [(f"{p}\n{a} ag.", "fow", [x["exposure_diff_ms"] for x in pairs if x["profile"] == p and x["agents"] == a])
                 for p in profs for a in loads], 50, "50 ms (Liu et al., 2022)")

    # Relatório.
    if len(camps) == 1:
        L = [f"# Relatório da campanha `{spec.get('name', os.path.basename(camp))}`", "",
             f"{len(ok_ids)} execuções concluídas de {len(plan)}; {spec.get('duration_s')} s cada, descarte inicial de "
             f"{spec.get('warmup_s', 10)} s; bancada `{spec.get('server')}` + `{spec.get('network')}`; commit "
             f"`{(env.get('git_commit') or '')[:7]}`{' (com mudanças locais)' if env.get('git_dirty') else ''}.", ""]
    else:
        names = [c["spec"].get("name", os.path.basename(c["dir"])) for c in camps]
        L = ["# Relatório das campanhas " + " + ".join(f"`{n}`" for n in names), "",
             f"{len(ok_ids)} execuções concluídas no total. Por campanha:", ""]
        for n, c in zip(names, camps):
            e, sp = c["env"], c["spec"]
            tag = git_tag(e.get("git_commit"))
            L.append(f"- `{n}` (`{c['dir']}`): {len(c['ok'])} de {len(c['plan'])} concluídas; {sp.get('duration_s')} s, "
                     f"descarte de {sp.get('warmup_s', 10)} s; bancada `{sp.get('server')}` + `{sp.get('network')}`; commit "
                     f"`{(e.get('git_commit') or '')[:7]}`{f' (tag `{tag}`)' if tag else ''}"
                     f"{' (com mudanças locais)' if e.get('git_dirty') else ''}.")
        L.append("")
    for c in camps:
        e = c["env"]
        pre = "" if len(camps) == 1 else f" (`{c['spec'].get('name', c['dir'])}`)"
        if e.get("deviations_from_D5"):
            L += [f"**Ambiente fora da D5**{pre} (os números de tempo não valem como coleta): " + "; ".join(e["deviations_from_D5"]) + ".", ""]
        if os.path.exists(os.path.join(c["dir"], "probe", "summary.json")):
            L += [f"## Sonda por perfil{pre}", ""]
            for p, v in json.load(open(os.path.join(c["dir"], "probe", "summary.json"))).items():
                L.append(f"- **{p}** ({'ok' if v['ok'] else 'FORA DE ±10%'}): " + "; ".join(v["rows"]))
            L.append("")
    L += ["## Critérios (regra: todas as execuções ou todos os pares)", "",
          "| Hipótese | Critério | Carga | Execuções/pares | Falhas | Pior valor | Origem do limite | Resultado |",
          "|---|---|---|---|---|---|---|---|"]
    for c in crit:
        L.append(f"| {c['h']} | {c['name']} | {c['agents']}{' (nominal)' if c['agents'] == NOMINAL else ''} | {c['n']} | "
                 f"{c['fails']} | {fmt(float(c['worst']))} | {c['origin']} | {'atende' if c['fails'] == 0 else '**não atende**'} |")
    nominal = [c for c in crit if c["agents"] == NOMINAL]
    if nominal:
        hs = {}
        for c in nominal:
            hs.setdefault(c["h"], []).append(c["fails"] == 0)
        L += ["", "Na carga nominal (16 agentes): " + "; ".join(f"{h} {'atende' if all(v) else 'não atende'}"
                                                             for h, v in sorted(hs.items())) + "."]
    L += ["", "## Por célula (média · mediana · mín–máx)", "",
          "| Tratamento | Carga | Perfil | Ataque | N | C1 P99 (ms) | C4 | C3 (kbps) | C5 P95 (ms) | Violações | FP | Vazamentos | Exposição P95 (ms) | Omissão |",
          "|---|---|---|---|---|---|---|---|---|---|---|---|---|---|"]
    cells = {}
    for r in rows:
        t = r["treatment"] + (" + combate" if r["combat"] else "")
        cells.setdefault((t, r["agents"], r["profile"], r["attack"] + (f"×{r['attack_mag']}" if r["attack_mag"] else "")), []).append(r)

    def agg(rs, k, d=3):
        v = [r[k] for r in rs if r[k] == r[k]]
        if not v:
            return "—"
        if len(v) == 1:
            return fmt(float(v[0]), d)
        return f"{fmt(statistics.fmean(v), d)} · {fmt(statistics.median(v), d)} · {fmt(min(v), d)}–{fmt(max(v), d)}"

    for (t, a, p, att), rs in sorted(cells.items()):
        L.append(f"| {t} | {a} | {p} | {att or '—'} | {len(rs)} | {agg(rs, 'c1_p99_ms')} | {agg(rs, 'c4_late', 0)} | "
                 f"{agg(rs, 'c3_kbps', 1)} | {agg(rs, 'c5_p95_ms', 1)} | {agg(rs, 'violations', 0)} | {agg(rs, 'fp', 0)} | "
                 f"{agg(rs, 'leaks', 0)} | {agg(rs, 'exposure_p95_ms', 1)} | {agg(rs, 'omission', 4)} |")
    L += ["", "No tratamento global, \"vazamentos\" é o controle positivo de A8 (todo oponente é enviado): não é critério.", ""]
    cbcells = {k: v for k, v in cells.items() if v[0]["combat"]}
    if cbcells:
        L += ["## Combate (D31, descritivas)", "",
              "Fatia do combate no tick (já dentro do C1) e cobertura do oráculo de integridade: disparos auditados "
              "pelas invariantes 8 e 9, acertos em oponente e Casos de Fronteira. A taxa de acerto depende do gerador e "
              "da dessincronização do replay sob perda e jitter; não mede a mira de um jogador.", "",
              "| Tratamento | Carga | Perfil | Ataque | N | C1 P99 (ms) | Fatia do combate | Disparos | Acertos | Casos de Fronteira |",
              "|---|---|---|---|---|---|---|---|---|---|"]
        for (t, a, p, att), rs in sorted(cbcells.items()):
            L.append(f"| {t} | {a} | {p} | {att or '—'} | {len(rs)} | {agg(rs, 'c1_p99_ms')} | {agg(rs, 'combat_share', 4)} | "
                     f"{agg(rs, 'shots', 0)} | {agg(rs, 'shot_hits', 0)} | {agg(rs, 'shot_boundary', 0)} |")
        L.append("")
    L += [
          "## Figuras", "", "![C1](figs/c1_tick_p99.svg)", "", "![C3](figs/c3_banda.svg)", "",
          "![C5](figs/c5_diferenca.svg)", "", "![H2b](figs/h2b_exposicao.svg)", ""]
    L += ["## Exclusões", ""]
    L += [f"- `{i}`: {why}" for i, why in excluded] or ["Nenhuma."]
    L += ["", "Dados: `metrics.csv` (uma linha por execução) e `pairs.csv` (pares FoW × global)."]
    open(os.path.join(camp, "report.md"), "w").write("\n".join(L) + "\n")
    print("\n".join(L[:40]))
    print(f"\nrelatório: {os.path.join(camp, 'report.md')}")
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
