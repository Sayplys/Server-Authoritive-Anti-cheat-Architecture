"""Oráculo de integridade: audita as 9 invariantes em cada passo do servidor.

Uso: python3 -I oracles/integrity.py <pasta da execução> <mapa.json> [--json saída]

Lê só o log autoritativo (server.log.bin, tipos 1 e 7, protocol/LOGS.md) e o mapa
JSON, sem código do servidor (METODOLOGIA.md, 3.4.2; decisão D9). Os
parâmetros vêm da metodologia (3.3.2), não do servidor; o resumo da execução
só é conferido contra eles.

Invariantes, avaliadas por jogador, na ordem dos registros:

1 finitude      estado (x, y, z, vy, yaw, pitch) finito e no domínio
                (yaw em [0, 360), |pitch| ≤ 89, posição dentro da arena) e
                comando aplicado finito e no domínio do protocolo. Avaliada
                primeiro: um registro não finito não entra nas demais.
2 deslocamento  deslocamento horizontal ≤ v_max·Δt por passo
3 colisão       o cilindro não invade nenhuma AABB nem o chão
4 comandos      no máximo um passo por jogador por tick
5 sequência     seq aplicado estritamente crescente
6 rotação       |Δyaw| e |Δpitch| ≤ ω_max·Δt por passo
7 vertical      vy só sobe com apoio sob o jogador e até o impulso de
                salto; vy não cai mais rápido que a gravidade; a altura só
                sobe com velocidade vertical positiva
8 cadência      no máximo um disparo a cada 7 ticks por jogador (600/min a
                64 Hz, arredondado para cima; D31)
9 acerto        o resultado de cada disparo (o jogador atingido, ou nenhum)
                é o do line trace refeito aqui: do olho (1,6 m) na direção do
                yaw e do pitch aplicados no tick, contra os cilindros dos
                outros jogadores no mesmo tick; uma caixa antes do primeiro
                jogador bloqueia (Lee e Chang, 2018, §3.5). Disparo cujo
                resultado muda com raio, altura e caixas deslocados de ε =
                1e-4 m é Caso de Fronteira: contado, não é violação (como na
                D17). As invariantes 8 e 9 só existem com -combat (tipo 7).

As transições (2, 6, 7) não se aplicam ao primeiro registro do jogador nem
aos ticks de início de rodada (reposicionamento, bit 15). Tolerâncias: 1e-4 m
e 1e-3° (decisão D2).

Saída: contagem por invariante, jogadores afetados e os primeiros exemplos;
código de saída 0 se nenhuma violação.
"""

import json
import math
import struct
import sys
from collections import defaultdict

# Parâmetros da metodologia (3.3.2).
HZ = 64
DT = 1 / HZ
VMAX = 6.0
G = 20.0
VJUMP = 6.0
OMEGA = 720.0
PITCH_MAX = 89.0
R, H = 0.4, 1.8
# Domínio do comando (protocol/SPEC.md, 3.3).
MAX_AXIS, MAX_YAW, MAX_PITCH = 1000, 3600, 180

TOL_POS = 1e-4
TOL_ANG = 1e-3
TOL_VEL = 1e-4  # m/s

NAMES = {1: "finitude", 2: "deslocamento", 3: "colisão", 4: "comandos por tick",
         5: "sequência", 6: "rotação", 7: "dinâmica vertical", 8: "cadência", 9: "acerto"}

# Combate (D31): cadência de 600 disparos/min (Liu et al., 2021, Tabela 1) em
# ticks inteiros, olho do avatar (3.3.2).
CADENCE_TICKS = math.ceil(60 / 600 * HZ)
EYE = 1.6

F_NULL = 1 << 0
F_ROUND = 1 << 15


def finite(*v):
    return all(math.isfinite(x) for x in v)


def angle_delta(a, b):
    d = math.fmod(b - a, 360)
    if d <= -180:
        d += 360
    elif d > 180:
        d -= 360
    return d


class Map:
    def __init__(self, path):
        m = json.load(open(path))
        self.boxes = [(tuple(b["min"]), tuple(b["max"])) for b in m["boxes"]]
        self.x0 = min(b[0][0] for b in self.boxes)
        self.x1 = max(b[1][0] for b in self.boxes)
        self.z0 = min(b[0][2] for b in self.boxes)
        self.z1 = max(b[1][2] for b in self.boxes)
        top = max(b[1][1] for b in self.boxes)
        self.ymax = top + VJUMP ** 2 / (2 * G) + H  # acima disso, fora do domínio
        # Grade de 1 m no plano XZ, cada célula com as caixas a até R dela.
        self.grid = defaultdict(list)
        for i, (lo, hi) in enumerate(self.boxes):
            for gx in range(math.floor(lo[0] - R), math.floor(hi[0] + R) + 1):
                for gz in range(math.floor(lo[2] - R), math.floor(hi[2] + R) + 1):
                    self.grid[(gx, gz)].append(i)

    def near(self, x, z):
        return self.grid.get((math.floor(x), math.floor(z)), ())

    @staticmethod
    def dist(x, z, lo, hi):
        dx = max(lo[0] - x, 0, x - hi[0])
        dz = max(lo[2] - z, 0, z - hi[2])
        return math.hypot(dx, dz)

    def penetration(self, x, y, z):
        """Maior invasão (m) do cilindro numa caixa, ou None."""
        worst = None
        if y < -TOL_POS:
            worst = -y
        for i in self.near(x, z):
            lo, hi = self.boxes[i]
            if not (y < hi[1] - TOL_POS and y + H > lo[1] + TOL_POS):
                continue
            pen = R - self.dist(x, z, lo, hi)
            if pen > TOL_POS and (worst is None or pen > worst):
                worst = pen
        return worst

    def supported(self, x, y, z):
        """Há apoio (chão ou topo de caixa) sob o círculo em (x, z) na altura y."""
        if abs(y) <= TOL_POS:
            return True
        for i in self.near(x, z):
            lo, hi = self.boxes[i]
            if abs(hi[1] - y) <= TOL_POS and self.dist(x, z, lo, hi) < R + TOL_POS:
                return True
        return False


def records(path):
    """Registros tipo 1 (PlayerTick) e 7 (Shot), na ordem do log."""
    b = open(path, "rb").read()
    if b[:4] != b"FWLG":
        raise SystemExit("não é um log FWLG")
    off = 8
    while off + 3 <= len(b):
        kind, n = b[off], struct.unpack_from("<H", b, off + 1)[0]
        body = b[off + 3: off + 3 + n]
        off += 3 + n
        if kind == 7:
            if n != 16:
                raise SystemExit(f"Shot com {n} B (esperado 16)")
            tick, shooter, target, flags = struct.unpack_from("<IBBB", body, 0)
            yield dict(kind=7, tick=tick, player=shooter, target=target, flags=flags, seq=0)
            continue
        if kind != 1:
            continue
        if n != 79:
            raise SystemExit(f"PlayerTick com {n} B (esperado 79)")
        tick, player, flags, seq, mx, mz, cyaw, cpitch, buttons = struct.unpack_from("<IBHIffffB", body, 0)
        x, y, z, vy, yaw, pitch = struct.unpack_from("<dddddd", body, 28)
        rnd = struct.unpack_from("<H", body, 76)[0]
        yield dict(kind=1, tick=tick, player=player, flags=flags, seq=seq, cmd=(mx, mz, cyaw, cpitch), buttons=buttons,
                   x=x, y=y, z=z, vy=vy, yaw=yaw, pitch=pitch, round=rnd)


# ------------------------------------------------------------------ combate

def aim(yaw, pitch):
    """Vetor unitário da mira: yaw 0 = +Z, 90 = +X; pitch positivo para cima."""
    ry, rp = math.radians(yaw), math.radians(pitch)
    return (math.cos(rp) * math.sin(ry), math.sin(rp), math.cos(rp) * math.cos(ry))


def ray_cylinder(o, d, base, r, h):
    """Menor t ≥ 0 em que o raio o + t·d entra no cilindro vertical (base,
    raio r, altura h), ou None. Tangência não conta."""
    t0, t1 = -math.inf, math.inf
    ox, oz = o[0] - base[0], o[2] - base[2]
    a = d[0] * d[0] + d[2] * d[2]
    if a < 1e-18:
        if ox * ox + oz * oz >= r * r:
            return None
    else:
        b = ox * d[0] + oz * d[2]
        disc = b * b - a * (ox * ox + oz * oz - r * r)
        if disc <= 0:
            return None
        s = math.sqrt(disc)
        t0, t1 = (-b - s) / a, (-b + s) / a
    y0, y1 = base[1] - o[1], base[1] + h - o[1]
    if abs(d[1]) < 1e-18:
        if y0 >= 0 or y1 <= 0:
            return None
    else:
        s0, s1 = sorted((y0 / d[1], y1 / d[1]))
        t0, t1 = max(t0, s0), min(t1, s1)
    if t0 >= t1 or t1 <= 0:
        return None
    return max(t0, 0.0)


def segment_box(a, b, lo, hi):
    """O segmento a→b atravessa o interior da caixa (tocar não conta)."""
    t0, t1 = 0.0, 1.0
    for i in range(3):
        o, d = a[i], b[i] - a[i]
        if d == 0:
            if o <= lo[i] or o >= hi[i]:
                return False
            continue
        ta, tb = (lo[i] - o) / d, (hi[i] - o) / d
        if ta > tb:
            ta, tb = tb, ta
        t0, t1 = max(t0, ta), min(t1, tb)
        if t0 >= t1:
            return False
    return True


def shot_result(boxes, eye, d, bodies, shooter, ec=0.0, eb=0.0):
    """Primeiro jogador atingido (ou None), a distância e a do segundo; ec
    desloca o raio e a altura dos cilindros e eb as faces das caixas (> 0
    infla, < 0 encolhe)."""
    best, bt, second = None, math.inf, math.inf
    for pid, base in bodies.items():
        if pid == shooter:
            continue
        t = ray_cylinder(eye, d, (base[0], base[1] - ec, base[2]), R + ec, H + 2 * ec)
        if t is None:
            continue
        if t < bt:
            best, bt, second = pid, t, bt
        elif t < second:
            second = t
    if best is None:
        return None, math.inf, second
    end = tuple(eye[i] + d[i] * bt for i in range(3))
    lo_s = tuple(min(eye[i], end[i]) for i in range(3))
    hi_s = tuple(max(eye[i], end[i]) for i in range(3))
    for lo, hi in boxes:
        if any(hi[i] + eb < lo_s[i] or lo[i] - eb > hi_s[i] for i in range(3)):
            continue
        if segment_box(eye, end, tuple(v - eb for v in lo), tuple(v + eb for v in hi)):
            return None, math.inf, second
    return best, bt, second


class Audit:
    def __init__(self, m):
        self.m = m
        self.count = defaultdict(int)
        self.players = defaultdict(set)
        self.examples = defaultdict(list)
        self.steps = 0
        # Cobertura do combate (relatada, não é critério): disparos auditados,
        # acertos em oponente e em aliado, erros e Casos de Fronteira.
        self.shots = defaultdict(int)

    def shot(self, r, pose, last_shot):
        """Invariantes 8 e 9 para um disparo registrado (tipo 7)."""
        p, tick = r["player"], r["tick"]
        self.shots["shots"] += 1
        # 8. Cadência.
        if p in last_shot and tick - last_shot[p] < CADENCE_TICKS:
            self.violation(8, r, f"disparo {tick - last_shot[p]} ticks depois do anterior (mínimo {CADENCE_TICKS})")
        last_shot[p] = tick
        # 9. Acerto: estado de todos os jogadores no próprio tick.
        bodies = {q: (s["x"], s["y"], s["z"]) for q, s in pose.items() if s["tick"] == tick}
        me = pose.get(p)
        if me is None or me["tick"] != tick or not finite(*bodies.get(p, (math.nan,))):
            self.violation(9, r, "disparo sem o estado do atirador no tick")
            return
        bodies = {q: b for q, b in bodies.items() if finite(*b)}
        eye = (me["x"], me["y"] + EYE, me["z"])
        d = aim(me["yaw"], me["pitch"])
        want, t, second = shot_result(self.m.boxes, eye, d, bodies, p)
        got = None if r["target"] == 255 else r["target"]
        edge = second - t < TOL_POS or any(
            shot_result(self.m.boxes, eye, d, bodies, p, ec, eb)[0] != want
            for ec in (TOL_POS, -TOL_POS) for eb in (TOL_POS, -TOL_POS))
        if edge:
            self.shots["boundary"] += 1
        if want is None:
            self.shots["miss"] += 1
        elif want % 2 == p % 2:
            self.shots["ally"] += 1
        else:
            self.shots["hit"] += 1
        if got != want and not edge:
            self.violation(9, r, f"servidor registrou {'nenhum' if got is None else got}, "
                                 f"line trace dá {'nenhum' if want is None else f'{want} a {t:.3f} m'}")

    def violation(self, inv, r, detail):
        self.count[inv] += 1
        self.players[inv].add(r["player"])
        if len(self.examples[inv]) < 5:
            self.examples[inv].append(f"tick {r['tick']}, jogador {r['player']}, seq {r['seq']}: {detail}")

    def run(self, path):
        m = self.m
        prev = {}
        last_seq = {}
        per_tick = defaultdict(int)
        pose, last_shot = {}, {}
        for r in records(path):
            if r["kind"] == 7:
                self.shot(r, pose, last_shot)
                continue
            pose[r["player"]] = r
            self.steps += 1
            p = r["player"]
            key = (r["tick"], p)
            per_tick[key] += 1

            # 4. Comandos por tick.
            if per_tick[key] == 2:
                self.violation(4, r, "mais de um passo no tick")

            # 5. Sequência.
            if r["seq"] != 0:
                if p in last_seq and r["seq"] <= last_seq[p]:
                    self.violation(5, r, f"seq {r['seq']} depois de {last_seq[p]}")
                last_seq[p] = max(r["seq"], last_seq.get(p, 0))

            # 1. Finitude e domínio (primeiro).
            state = (r["x"], r["y"], r["z"], r["vy"], r["yaw"], r["pitch"])
            bad = []
            if not finite(*state):
                bad.append("estado não finito " + str(state))
            else:
                if not (0 <= r["yaw"] < 360):
                    bad.append(f"yaw {r['yaw']}")
                if abs(r["pitch"]) > PITCH_MAX + TOL_ANG:
                    bad.append(f"pitch {r['pitch']}")
                if not (m.x0 - TOL_POS <= r["x"] <= m.x1 + TOL_POS and m.z0 - TOL_POS <= r["z"] <= m.z1 + TOL_POS
                        and -TOL_POS <= r["y"] <= m.ymax):
                    bad.append(f"posição fora da arena ({r['x']:.3f}, {r['y']:.3f}, {r['z']:.3f})")
            if not (r["flags"] & F_NULL):
                mx, mz, cy, cp = r["cmd"]
                if not finite(mx, mz, cy, cp):
                    bad.append(f"comando não finito {r['cmd']}")
                elif abs(mx) > MAX_AXIS or abs(mz) > MAX_AXIS or abs(cy) > MAX_YAW or abs(cp) > MAX_PITCH:
                    bad.append(f"comando fora do domínio {r['cmd']}")
                if r["buttons"] & 0xFC:
                    bad.append(f"botões reservados 0x{r['buttons']:02x}")
            if bad:
                self.violation(1, r, "; ".join(bad))
            if not finite(*state):
                prev.pop(p, None)
                continue

            # 3. Colisão.
            pen = m.penetration(r["x"], r["y"], r["z"])
            if pen is not None:
                self.violation(3, r, f"invasão de {pen:.4f} m")

            q = prev.get(p)
            prev[p] = r
            if q is None or r["flags"] & F_ROUND:
                continue
            steps = max(1, r["tick"] - q["tick"])

            # 2. Deslocamento horizontal.
            d = math.hypot(r["x"] - q["x"], r["z"] - q["z"])
            if d > VMAX * DT * steps + TOL_POS:
                self.violation(2, r, f"deslocamento {d:.4f} m (limite {VMAX * DT * steps:.4f})")

            # 6. Rotação.
            lim = OMEGA * DT * steps + TOL_ANG
            dy = angle_delta(q["yaw"], r["yaw"])
            dp = r["pitch"] - q["pitch"]
            if abs(dy) > lim or abs(dp) > lim:
                self.violation(6, r, f"Δyaw {dy:.3f}°, Δpitch {dp:.3f}° (limite {lim - TOL_ANG:.3f})")

            # 7. Dinâmica vertical.
            free = q["vy"] - G * DT * steps
            if r["vy"] > max(TOL_VEL, free + TOL_VEL):
                if r["vy"] > VJUMP - G * DT + TOL_VEL:
                    self.violation(7, r, f"vy {r['vy']:.4f} acima do impulso de salto")
                elif not m.supported(r["x"], q["y"], r["z"]):
                    self.violation(7, r, f"impulso vertical sem apoio (y anterior {q['y']:.4f}, vy {r['vy']:.4f})")
            elif r["vy"] < free - TOL_VEL:
                self.violation(7, r, f"vy {r['vy']:.4f} abaixo da queda livre ({free:.4f})")
            rise = r["y"] - q["y"]
            if rise > max(0.0, r["vy"]) * DT * steps + TOL_POS:
                self.violation(7, r, f"subida de {rise:.4f} m com vy {r['vy']:.4f}")
        return self

    def report(self):
        return {
            "steps": self.steps,
            "violations": {str(i): self.count.get(i, 0) for i in NAMES},
            "players": {str(i): sorted(self.players.get(i, ())) for i in NAMES},
            "examples": {str(i): self.examples.get(i, []) for i in NAMES},
            "combat": {k: self.shots.get(k, 0) for k in ("shots", "hit", "ally", "miss", "boundary")}
            if self.shots else None,
            "ok": not self.count,
        }


def check_params(run):
    try:
        s = json.load(open(run + "/summary.json"))
    except OSError:
        return
    p = s.get("params", {})
    want = {"TickHz": HZ, "VMax": VMAX, "Gravity": G, "VJump": VJUMP, "OmegaMax": OMEGA, "PitchMax": PITCH_MAX}
    diff = {k: (p.get(k), v) for k, v in want.items() if p.get(k) != v}
    if diff:
        raise SystemExit(f"parâmetros da execução diferentes da metodologia: {diff}")


def main(argv):
    out = None
    if "--json" in argv:
        i = argv.index("--json")
        out = argv[i + 1]
        argv = argv[:i] + argv[i + 2:]
    run, map_path = argv[0].rstrip("/"), argv[1]
    check_params(run)
    rep = Audit(Map(map_path)).run(run + "/server.log.bin").report()
    out = out or run + "/integrity.json"
    json.dump(rep, open(out, "w"), indent=2, ensure_ascii=False)
    print(f"passos auditados: {rep['steps']}")
    if rep["combat"]:
        c = rep["combat"]
        print(f"disparos auditados: {c['shots']} ({c['hit']} em oponente, {c['ally']} em aliado, "
              f"{c['miss']} sem jogador; {c['boundary']} Casos de Fronteira)")
    for i, name in NAMES.items():
        n = rep["violations"][str(i)]
        print(f"{'ok    ' if n == 0 else 'VIOLA '}{i} {name}: {n}" +
              (f" (jogadores {rep['players'][str(i)]})" if n else ""))
        for e in rep["examples"][str(i)][:2]:
            print("        " + e)
    print("INTEGRIDADE:", "ok" if rep["ok"] else "VIOLADA")
    return 0 if rep["ok"] else 1


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
