"""Oráculo de integridade: audita as 7 invariantes em cada passo do servidor.

Uso: python3 -I oracles/integrity.py <pasta da execução> <mapa.json> [--json saída]

Lê só o log autoritativo (server.log.bin, tipo 1, protocol/LOGS.md) e o mapa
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
         5: "sequência", 6: "rotação", 7: "dinâmica vertical"}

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
        if n != 79:
            raise SystemExit(f"PlayerTick com {n} B (esperado 79)")
        tick, player, flags, seq, mx, mz, cyaw, cpitch, buttons = struct.unpack_from("<IBHIffffB", body, 0)
        x, y, z, vy, yaw, pitch = struct.unpack_from("<dddddd", body, 28)
        rnd = struct.unpack_from("<H", body, 76)[0]
        yield dict(tick=tick, player=player, flags=flags, seq=seq, cmd=(mx, mz, cyaw, cpitch), buttons=buttons,
                   x=x, y=y, z=z, vy=vy, yaw=yaw, pitch=pitch, round=rnd)


class Audit:
    def __init__(self, m):
        self.m = m
        self.count = defaultdict(int)
        self.players = defaultdict(set)
        self.examples = defaultdict(list)
        self.steps = 0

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
        for r in records(path):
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
