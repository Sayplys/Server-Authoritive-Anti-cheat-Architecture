"""Oráculo de confidencialidade (METODOLOGIA.md, 3.4.3; Tabela 3.3).

Uso: python3 -I oracles/confidentiality.py <pasta da execução> <mapa.json>
         [--stride N] [--tau-ms T] [-j N] [--json saída]

Lê só os formatos documentados, sem código do servidor (decisão D9):
- send.log.bin (tipo 5): os snapshots enviados, decodificados por
  protocol/SPEC.md (3.4) e reconstruídos com o delta, para obter a visão que
  o servidor quis dar a cada cliente em cada tick;
- server.log.bin (tipo 1): a pose autoritativa de cada jogador em cada tick;
- agents.log.bin (tipo 10): chegada de cada snapshot e pose prevista;
- summary.json: modo e parâmetros do filtro (FOV, θ_m, τ), que definem os
  volumes de referência.

Verdade de referência em dois volumes, com raios testados contra a geometria
contraída G_ε (cada caixa encolhida ε = 1e-4 m de cada lado):
- corpo: 64 pontos na superfície do cilindro (8 ângulos × 8 alturas), para a
  omissão, o atraso de exposição e as exposições;
- envelope: 64 pontos na caixa varrida de B até B + v_B·τ, vistos de e_A e
  de e_A' = e_A + v_A·τ: os 10 pontos do corpo na pose atual e os 10 da
  caixa varrida (os mesmos que o servidor pode usar) e 44 numa grade interna
  2 × 2 × 11.

Métricas:
- vazamento confirmado: oponente com atributos espaciais na visão de A no
  tick t e os 64 raios do envelope bloqueados dos dois olhos, na pose
  autoritativa do tick t. Caso de Fronteira: trio que é vazamento em G e não
  em G_ε (ou o contrário), relatado à parte;
- omissão indevida: oponente visível (FOV/2, 64 pontos do corpo) da pose
  prevista de A na chegada do snapshot t e ausente da visão de A em t;
- atraso de exposição: de cada aparição (oponente passa a visível da pose
  prevista, entre duas chegadas) até a chegada do primeiro snapshot que o
  contém; se o oponente deixa de ser visível antes disso, a aparição é "não
  atendida" (relatada à parte, com quanto tempo ficou visível);
- exposição por margem (corpo visível só na faixa FOV/2 a FOV/2 + θ_m) e
  por envelope (corpo ocluso, envelope visível), entre os enviados;
- estratificação de tudo isso em mesmo nível, níveis diferentes e em voo
  (observador ou alvo sem apoio).

--stride N audita o vazamento só em 1 de cada N ticks (padrão: 1 no modo
FoW; 8 no global, em que todo oponente é enviado e o teste é caro). Omissão
e atraso usam todas as chegadas.
"""

import json
import math
import multiprocessing as mp
import os
import struct
import sys
from collections import defaultdict

import numpy as np

# Parâmetros da metodologia (3.3.2).
HZ = 64
R, H, EYE = 0.4, 1.8, 1.6
EPS = 1e-4
F_GROUNDED = 1 << 13
F_ROUND = 1 << 15
MASK_POS, MASK_ROT, MASK_META, MASK_DESPAWN = 1, 2, 4, 8


# ---------------------------------------------------------------- leitura

def frames(path, kinds):
    b = open(path, "rb").read()
    if b[:4] != b"FWLG":
        raise SystemExit(f"{path}: não é um log FWLG")
    off = 8
    while off + 3 <= len(b):
        k, n = b[off], struct.unpack_from("<H", b, off + 1)[0]
        if k in kinds:
            yield k, b[off + 3: off + 3 + n]
        off += 3 + n


def read_poses(run):
    """Pose autoritativa por (tick, jogador): último registro tipo 1 do tick."""
    recs = {}
    maxt, maxp = 0, 0
    for _, body in frames(run + "/server.log.bin", {1}):
        tick, player, flags = struct.unpack_from("<IBH", body, 0)
        x, y, z = struct.unpack_from("<ddd", body, 28)
        yaw = struct.unpack_from("<d", body, 60)[0]
        recs[(tick, player)] = (x, y, z, yaw, flags)
        maxt, maxp = max(maxt, tick), max(maxp, player)
    P = maxp + 1
    pos = np.full((maxt + 1, P, 3), np.nan)
    yaw = np.zeros((maxt + 1, P))
    grounded = np.zeros((maxt + 1, P), bool)
    present = np.zeros((maxt + 1, P), bool)
    rstart = np.zeros((maxt + 1, P), bool)
    for (t, p), (x, y, z, w, f) in recs.items():
        pos[t, p] = (x, y, z)
        yaw[t, p] = w
        grounded[t, p] = bool(f & F_GROUNDED)
        rstart[t, p] = bool(f & F_ROUND)
        present[t, p] = True
    # Velocidade do último passo (zero no reposicionamento).
    vel = np.zeros_like(pos)
    vel[1:] = (pos[1:] - pos[:-1]) * HZ
    vel[rstart] = 0
    vel[~np.isfinite(vel)] = 0
    vel[1:][~present[:-1]] = 0
    return dict(pos=pos, yaw=yaw, grounded=grounded, present=present, vel=vel, T=maxt, P=P)


def decode_snapshot(d):
    """Snapshot pela SPEC 3.4; devolve (tick, base, registros) ou levanta ValueError."""
    if len(d) < 30 or d[0:2] != b"\x46\x57" or d[2] != 1 or d[3] != 4:
        raise ValueError("cabeçalho ou tamanho")
    tick, base = struct.unpack_from("<II", d, 4)
    n = d[29]
    if n > 31:
        raise ValueError("n > 31")
    off, prev, recs = 30, -1, []
    for _ in range(n):
        if len(d) - off < 2:
            raise ValueError("registro sem id e mask")
        eid, mask = d[off], d[off + 1]
        if mask & 0xF0 or (mask & MASK_DESPAWN and mask & (MASK_POS | MASK_ROT)):
            raise ValueError(f"mask 0x{mask:02x}")
        if eid <= prev:
            raise ValueError("ids fora de ordem")
        prev = eid
        size = 2 + 6 * bool(mask & MASK_POS) + 4 * bool(mask & MASK_ROT) + 2 * bool(mask & MASK_META)
        if len(d) - off < size:
            raise ValueError("registro truncado")
        p = off + 2
        rec = {"id": eid, "mask": mask}
        if mask & MASK_POS:
            rec["pos"] = struct.unpack_from("<hhh", d, p)
            p += 6
        if mask & MASK_ROT:
            p += 4
        if mask & MASK_META:
            rec["team"] = d[p]
        recs.append(rec)
        off += size
    if off != len(d):
        raise ValueError("bytes sobrando")
    return tick, base, recs


def read_views(run, P):
    """Visão espacial reconstruída: máscara de bits (ids com posição) por (tick, cliente)."""
    views = {}      # (cliente) -> {tick: máscara}
    errors = defaultdict(int)
    out = {}
    for _, body in frames(run + "/send.log.bin", {5}):
        tick, player = struct.unpack_from("<IB", body, 0)
        d = body[13:]
        if len(d) < 4 or d[3] != 4:
            continue  # WELCOME e outros
        try:
            stick, base, recs = decode_snapshot(d)
        except ValueError as e:
            errors[f"decodificação: {e}"] += 1
            continue
        hist = views.setdefault(player, {})
        if base == 0:
            mask = 0
        elif base in hist:
            mask = hist[base]
        else:
            errors["base ausente do histórico enviado"] += 1
            continue
        for r in recs:
            bit = 1 << r["id"]
            if r["mask"] & MASK_DESPAWN:
                mask &= ~bit
            if r["mask"] & (MASK_POS | MASK_ROT):
                if not mask & bit and (r["mask"] & (MASK_POS | MASK_ROT)) != (MASK_POS | MASK_ROT):
                    errors["reaparição sem POS e ROT"] += 1
                mask |= bit
        hist[stick] = mask
        if stick - 40 in hist:
            del hist[stick - 40]
        out[(stick, player)] = mask
    return out, dict(errors)


def read_visibility_log(run):
    """Estados do log tipo 6 (modo FoW): (tick, observador) -> bytes por id."""
    out = {}
    for _, body in frames(run + "/server.log.bin", {6}):
        tick, obs, n = struct.unpack_from("<IBB", body, 0)
        out[(tick, obs)] = body[6:6 + n]
    return out


def read_arrivals(run):
    path = run + "/agents.log.bin"
    if not os.path.exists(path):
        return []
    out = []
    for _, body in frames(path, {10}):
        agent, recv, tick = struct.unpack_from("<BqI", body, 0)
        px, py, pz, pyaw = struct.unpack_from("<dddd", body, 19)
        out.append((agent, recv, tick, px, py, pz, pyaw))
    return out


# ---------------------------------------------------------------- geometria

class Geometry:
    def __init__(self, path):
        m = json.load(open(path))
        lo = np.array([b["min"] for b in m["boxes"]], float)
        hi = np.array([b["max"] for b in m["boxes"]], float)
        self.G = (lo, hi)
        self.Ge = (lo + EPS, hi - EPS)

    @staticmethod
    def blocked(a, b, box, chunk=8192):
        """Segmento a→b atravessa o interior de alguma caixa (placas, estrito)."""
        lo, hi = box
        out = np.empty(len(a), bool)
        for s in range(0, len(a), chunk):
            o = a[s:s + chunk, None, :]
            d = b[s:s + chunk, None, :] - o
            with np.errstate(divide="ignore", invalid="ignore"):
                ta = (lo[None] - o) / d
                tb = (hi[None] - o) / d
            tmin, tmax = np.minimum(ta, tb), np.maximum(ta, tb)
            # Eixo paralelo: dentro da faixa não restringe; fora, intervalo vazio.
            # (A troca por mínimo e máximo vem antes, para não desfazer o vazio.)
            par = d == 0
            inside = (o > lo[None]) & (o < hi[None])
            tmin = np.where(par, np.where(inside, -np.inf, np.inf), tmin)
            tmax = np.where(par, np.where(inside, np.inf, -np.inf), tmax)
            t0 = np.maximum(tmin.max(axis=2), 0.0)
            t1 = np.minimum(tmax.min(axis=2), 1.0)
            out[s:s + chunk] = (t0 < t1).any(axis=1)
        return out


def body_points(pos):
    """64 pontos na superfície do cilindro: (n, 64, 3)."""
    ang = np.arange(8) * (2 * math.pi / 8)
    hs = np.linspace(0, H, 8)
    off = np.stack([np.repeat(np.sin(ang), 8) * R, np.tile(hs, 8), np.repeat(np.cos(ang), 8) * R], axis=1)
    return pos[:, None, :] + off[None]


_GRID = np.array([(fx, fy, fz) for fx in (1 / 4, 3 / 4) for fz in (1 / 4, 3 / 4)
                  for fy in np.linspace(1 / 12, 11 / 12, 11)])


def _box_points(lo, hi, cam):
    """8 vértices, centro e câmera de cada caixa: (n, 10, 3)."""
    pts = []
    for i in range(8):
        pts.append(np.stack([np.where(i & 1, hi[:, 0], lo[:, 0]), np.where(i & 2, hi[:, 1], lo[:, 1]),
                             np.where(i & 4, hi[:, 2], lo[:, 2])], axis=1))
    return np.stack(pts + [(lo + hi) / 2, cam], axis=1)


def envelope_points(pos, vel, tau):
    """64 pontos do envelope: (n, 64, 3).

    A caixa varrida de B até B + v_B·τ contém a caixa do corpo, então a
    amostra inclui os pontos que o servidor pode usar: os 10 do corpo na pose
    atual (vértices, centro, câmera), os 10 da caixa varrida (vértices,
    centro, câmera em B + v_B·τ) e 44 numa grade interna (2 × 2 × 11). Com
    v_B = 0 as duas caixas coincidem e os 20 primeiros se repetem."""
    d = vel * tau
    blo = pos + np.array([-R, 0, -R])
    bhi = pos + np.array([R, H, R])
    lo, hi = np.minimum(blo, blo + d), np.maximum(bhi, bhi + d)
    body = _box_points(blo, bhi, pos + np.array([0, EYE, 0]))
    swept = _box_points(lo, hi, pos + d + np.array([0, EYE, 0]))
    grid = lo[:, None, :] + _GRID[None] * (hi - lo)[:, None, :]
    return np.concatenate([body, swept, grid], axis=1)


def angle_off(eye, tgt, yaw):
    dx, dz = tgt[:, 0] - eye[:, 0], tgt[:, 2] - eye[:, 2]
    a = np.degrees(np.arctan2(dx, dz))
    d = np.mod(a - yaw + 180, 360) - 180
    d = np.abs(d)
    d[(dx * dx + dz * dz) < 1e-12] = 0
    return d


def any_free(geo, box, eyes, pts, first=None):
    """Para cada trio, algum dos pontos (n, k, 3) é visível de eyes (n, 3)?

    first: testa antes só os `first` primeiros pontos e completa só os trios
    ainda indecisos (mesmo resultado, menos raios)."""
    n, k, _ = pts.shape
    free = np.zeros(n, bool)
    if n == 0:
        return free
    stages = [(0, first), (first, k)] if first else [(0, k)]
    todo = np.arange(n)
    for s, e in stages:
        if len(todo) == 0:
            break
        p = pts[todo, s:e]
        m = p.shape[1]
        a = np.repeat(eyes[todo], m, axis=0)
        bl = geo.blocked(a, p.reshape(-1, 3), box).reshape(len(todo), m)
        f = ~bl.all(axis=1)
        free[todo[f]] = True
        todo = todo[~f]
    return free


def stratum(ya, yb, ga, gb):
    if not (ga and gb):
        return "voo"
    return "mesmo_nivel" if abs(ya - yb) < 0.75 else "niveis_diferentes"


# ---------------------------------------------------------------- trabalho por bloco de ticks

G_STATE = {}


def work_leaks(ticks):
    S = G_STATE
    geo, poses, views, P, tau, fowp, mode = S["geo"], S["poses"], S["views"], S["P"], S["tau"], S["fowp"], S["mode"]
    pos, vel, yaw, gr, present = poses["pos"], poses["vel"], poses["yaw"], poses["grounded"], poses["present"]
    res = dict(trios=0, leaks=0, boundary=0, examples=[], strata=defaultdict(int),
               margin=0, envelope=0, visible=0, exp_strata=defaultdict(int))
    for t in ticks:
        A, B = [], []
        for a in range(P):
            m = views.get((t, a))
            if m is None or not present[t, a]:
                continue
            for b in range(P):
                if b % 2 != a % 2 and m >> b & 1 and present[t, b] and np.isfinite(pos[t, b]).all():
                    A.append(a)
                    B.append(b)
        if not A:
            continue
        A, B = np.array(A), np.array(B)
        res["trios"] += len(A)
        eA = pos[t, A] + np.array([0, EYE, 0])
        eA2 = eA + vel[t, A] * tau
        env = envelope_points(pos[t, B], vel[t, B], tau)
        free = np.zeros(len(A), bool)
        for eye in (eA, eA2):
            todo = ~free
            free[todo] = any_free(geo, geo.Ge, eye[todo], env[todo], first=20)
        leak = ~free
        # Caso de Fronteira: classificação diferente em G.
        freeG = np.zeros(len(A), bool)
        for eye in (eA, eA2):
            todo = ~freeG
            freeG[todo] = any_free(geo, geo.G, eye[todo], env[todo], first=20)
        res["boundary"] += int((freeG != free).sum())
        for i in np.nonzero(leak)[0]:
            res["leaks"] += 1
            st = stratum(pos[t, A[i], 1], pos[t, B[i], 1], gr[t, A[i]], gr[t, B[i]])
            res["strata"][st] += 1
            if len(res["examples"]) < 10:
                res["examples"].append(f"tick {t}: observador {A[i]} recebeu {B[i]} estritamente ocluso ({st})")
        # Exposições entre os enviados (só no modo FoW).
        if mode == "fow":
            body = body_points(pos[t, B])
            bvis = any_free(geo, geo.Ge, eA, body)
            ang = angle_off(eA, pos[t, B] + np.array([0, H / 2, 0]), yaw[t, A])
            half, wide = fowp["fov_deg"] / 2, fowp["fov_deg"] / 2 + fowp["margin_deg"]
            vis = bvis & (ang <= half)
            mar = bvis & (ang > half) & (ang <= wide)
            envx = ~(vis | mar) & ~leak
            res["visible"] += int(vis.sum())
            res["margin"] += int(mar.sum())
            res["envelope"] += int(envx.sum())
            for i in np.nonzero(mar | envx)[0]:
                st = stratum(pos[t, A[i], 1], pos[t, B[i], 1], gr[t, A[i]], gr[t, B[i]])
                res["exp_strata"][("margem_" if mar[i] else "envelope_") + st] += 1
    return res


def work_arrivals(chunk):
    """Visibilidade da pose prevista em cada chegada: (índice, máscara visível, máscara omitida)."""
    S = G_STATE
    geo, poses, views, P, fov = S["geo"], S["poses"], S["views"], S["P"], S["fowp"]["fov_deg"]
    pos, present = poses["pos"], poses["present"]
    out = []
    rows = []
    for idx, (agent, recv, tick, px, py, pz, pyaw) in chunk:
        if tick > poses["T"] or not math.isfinite(px + py + pz + pyaw):
            continue
        for b in range(P):
            if b % 2 != agent % 2 and present[tick, b] and np.isfinite(pos[tick, b]).all():
                rows.append((idx, agent, tick, b, px, py, pz, pyaw))
    if not rows:
        return out
    arr = np.array(rows, float)
    idx, agent, tick, b = arr[:, 0].astype(int), arr[:, 1].astype(int), arr[:, 2].astype(int), arr[:, 3].astype(int)
    eye = arr[:, 4:7] + np.array([0, EYE, 0])
    tpos = pos[tick, b]
    ang = angle_off(eye, tpos + np.array([0, H / 2, 0]), arr[:, 7])
    inf = ang <= fov / 2
    vis = np.zeros(len(arr), bool)
    sel = np.nonzero(inf)[0]
    vis[sel] = any_free(geo, geo.Ge, eye[sel], body_points(tpos[sel]))
    masks = defaultdict(lambda: [0, 0])
    for i in np.nonzero(vis)[0]:
        masks[idx[i]][0] |= 1 << int(b[i])
    for i in range(len(arr)):
        masks[idx[i]]  # garante a entrada
    return [(k, v[0]) for k, v in masks.items()]


# ---------------------------------------------------------------- principal

def pct(v, p):
    v = sorted(v)
    return v[int(p * (len(v) - 1))] if v else float("nan")


def main(argv):
    opts = {"--stride": None, "--tau-ms": None, "-j": str(min(8, os.cpu_count() or 1)), "--json": None}
    args, i = [], 0
    while i < len(argv):
        if argv[i] in opts:
            opts[argv[i]], i = argv[i + 1], i + 2
        else:
            args.append(argv[i])
            i += 1
    run, map_path = args[0].rstrip("/"), args[1]
    summ = json.load(open(run + "/summary.json"))
    mode = summ["mode"]
    fowp = summ.get("fow") or {"fov_deg": 90.0, "margin_deg": 15.0, "tau_s": 2 / 64, "points": 10}
    tau = float(opts["--tau-ms"]) / 1000 if opts["--tau-ms"] else fowp["tau_s"]
    if mode == "fow" and fowp.get("points") == 3:
        tau_env = tau  # sensibilidade: o servidor não usa envelope; a referência continua a mesma
    stride = int(opts["--stride"]) if opts["--stride"] else (1 if mode == "fow" else 8)
    jobs = int(opts["-j"])

    geo = Geometry(map_path)
    poses = read_poses(run)
    P, T = poses["P"], poses["T"]
    views, errors = read_views(run, P)
    arrivals = read_arrivals(run)

    # Coerência com o log tipo 6 (o servidor enviou o que classificou?).
    incoh = 0
    if mode == "fow":
        vis6 = read_visibility_log(run)
        for (t, a), states in vis6.items():
            m = views.get((t, a))
            if m is None:
                continue
            for b, st in enumerate(states):
                if st == 255:
                    continue
                if bool(m >> b & 1) != (st in (0, 1, 2, 5)):
                    incoh += 1

    G_STATE.update(geo=geo, poses=poses, views=views, P=P, tau=tau, fowp=fowp, mode=mode)
    ticks = list(range(1, T + 1, stride))
    chunks = [ticks[k::jobs * 4] for k in range(jobs * 4)]
    arr_chunks = [list(enumerate(arrivals))[k::jobs * 4] for k in range(jobs * 4)]
    # Os trabalhadores leem G_STATE herdado pelo fork. Sem fork (Windows), os
    # mesmos blocos rodam em série neste processo: mesmo resultado, mais lento.
    # FPSAC_SERIAL=1 força o caminho em série (para conferir que coincidem).
    if jobs > 1 and "fork" in mp.get_all_start_methods() and not os.environ.get("FPSAC_SERIAL"):
        with mp.get_context("fork").Pool(jobs) as pool:
            leak_parts = pool.map(work_leaks, chunks)
            vis_parts = pool.map(work_arrivals, arr_chunks)
    else:
        leak_parts = [work_leaks(c) for c in chunks]
        vis_parts = [work_arrivals(c) for c in arr_chunks]

    L = dict(trios=0, leaks=0, boundary=0, margin=0, envelope=0, visible=0)
    strata, exp_strata, examples = defaultdict(int), defaultdict(int), []
    for r in leak_parts:
        for k in L:
            L[k] += r[k]
        for k, v in r["strata"].items():
            strata[k] += v
        for k, v in r["exp_strata"].items():
            exp_strata[k] += v
        examples += r["examples"]

    # Omissão e atraso de exposição, por agente, na ordem das chegadas.
    vis_mask = {}
    for part in vis_parts:
        for k, m in part:
            vis_mask[k] = m
    by_agent = defaultdict(list)
    for k, a in enumerate(arrivals):
        if k in vis_mask:
            by_agent[a[0]].append(k)
    visible_trios = omitted = 0
    om_strata = defaultdict(int)
    delays, unserved, unserved_ms = [], 0, []
    del_strata = defaultdict(list)
    pos, gr = poses["pos"], poses["grounded"]
    for agent, ks in by_agent.items():
        ks.sort(key=lambda k: arrivals[k][1])
        cont = [views.get((arrivals[k][2], agent), 0) for k in ks]
        vm = [vis_mask[k] for k in ks]
        for j, k in enumerate(ks):
            t = arrivals[k][2]
            for b in range(P):
                if not vm[j] >> b & 1:
                    continue
                visible_trios += 1
                if not cont[j] >> b & 1:
                    omitted += 1
                    om_strata[stratum(pos[t, agent, 1], pos[t, b, 1], gr[t, agent], gr[t, b])] += 1
        pending = {}
        for j, k in enumerate(ks):
            recv, t = arrivals[k][1], arrivals[k][2]
            prev = vm[j - 1] if j else 0
            for b in range(P):
                bit = 1 << b
                if vm[j] & bit and not prev & bit:
                    pending[b] = (recv, stratum(pos[t, agent, 1], pos[t, b, 1], gr[t, agent], gr[t, b]))
                if b not in pending:
                    continue
                if cont[j] & bit:
                    r0, st = pending.pop(b)
                    delays.append((recv - r0) / 1e6)
                    del_strata[st].append((recv - r0) / 1e6)
                elif not vm[j] & bit:
                    # Deixou de ser visível sem ter sido enviado: não atendida.
                    r0, _ = pending.pop(b)
                    unserved += 1
                    unserved_ms.append((recv - r0) / 1e6)
        unserved += len(pending)

    rep = {
        "mode": mode, "tau_s": tau, "fov_deg": fowp["fov_deg"], "margin_deg": fowp["margin_deg"],
        "server_points": fowp.get("points", 10),
        "ticks": T, "leak_stride": stride, "errors": errors, "incoherent_with_visibility_log": incoh,
        "leak": {"sent_opponent_trios": L["trios"], "confirmed": L["leaks"], "boundary_cases": L["boundary"],
                 "strata": dict(strata), "examples": examples[:10]},
        "exposure": {"visible": L["visible"], "margin": L["margin"], "envelope": L["envelope"],
                     "strata": dict(exp_strata)} if mode == "fow" else None,
        "omission": {"visible_trios": visible_trios, "omitted": omitted,
                     "rate": omitted / visible_trios if visible_trios else float("nan"), "strata": dict(om_strata)},
        "exposure_delay_ms": {"events": len(delays) + unserved, "served": len(delays), "unserved": unserved,
                              "median": pct(delays, .5), "p95": pct(delays, .95), "max": max(delays, default=float("nan")),
                              "unserved_visible_ms_max": max(unserved_ms, default=0.0),
                              "strata": {k: {"n": len(v), "p95": pct(v, .95)} for k, v in del_strata.items()}},
    }
    out = opts["--json"] or run + "/confidentiality.json"
    json.dump(rep, open(out, "w"), indent=2, ensure_ascii=False)

    ok = L["leaks"] == 0 and not errors and incoh == 0
    print(f"modo {mode}, {T} ticks, τ = {tau * 1000:.2f} ms, vazamento auditado em 1 de cada {stride} ticks")
    if errors:
        print("ERRO  reconstrução dos snapshots:", errors)
    if mode == "fow":
        print(f"{'ok    ' if incoh == 0 else 'ERRO  '}coerência envio × log de visibilidade: {incoh} divergências")
    print(f"{'ok    ' if L['leaks'] == 0 else 'VAZA  '}vazamentos confirmados: {L['leaks']} em {L['trios']} trios enviados"
          + (f" {dict(strata)}" if L["leaks"] else "") + f"; Casos de Fronteira: {L['boundary']}")
    for e in examples[:3]:
        print("        " + e)
    if mode == "fow":
        print(f"      exposições entre os enviados: {L['visible']} visíveis, {L['margin']} por margem, {L['envelope']} por envelope")
    if visible_trios:
        print(f"      omissão indevida: {omitted} de {visible_trios} trios visíveis da pose prevista ({omitted / visible_trios:.3%})")
    d = rep["exposure_delay_ms"]
    print(f"      atraso de exposição: {d['served']} aparições, mediana {d['median']:.2f} ms, P95 {d['p95']:.2f} ms, "
          f"máx {d['max']:.2f} ms; {d['unserved']} não atendidas")
    print("CONFIDENCIALIDADE:", "ok" if ok else "VIOLADA")
    return 0 if ok else 1


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
