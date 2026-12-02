"""Testes dos oráculos: python3 -I oracles/test_oracles.py

Casos de raio contra caixa definidos à mão (sem código do servidor), e o
mesmo resultado esperado em protocol/SPEC.md: tocar a superfície não bloqueia.
Combate (D31): line trace contra cilindro e as invariantes 8 e 9 do oráculo
de integridade sobre um log sintético escrito aqui pelo formato de
protocol/LOGS.md.
"""

import json
import os
import struct
import sys
import tempfile

import numpy as np

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import confidentiality as c  # noqa: E402
import integrity as ig  # noqa: E402

BOX = (np.array([[0.0, 0.0, 0.0]]), np.array([[1.0, 1.5, 1.0]]))

CASES = [
    # (origem, fim, bloqueia?, descrição)
    ((-1, 0.5, 0.5), (2, 0.5, 0.5), True, "atravessa no meio"),
    ((-1, 1.6, 0.5), (2, 1.6, 0.5), False, "horizontal acima da caixa (eixo Y paralelo, fora)"),
    ((-1, 1.5, 0.5), (2, 1.5, 0.5), False, "rente ao topo (toca a superfície)"),
    ((0.5, 3, 0.5), (0.5, -1, 0.5), True, "vertical pelo meio"),
    ((0.5, 3, 2.0), (0.5, -1, 2.0), False, "vertical fora (X e Z paralelos)"),
    ((-1, 0.5, -1), (-0.5, 0.5, -0.5), False, "termina antes da caixa"),
    ((-1, 2.5, 0.5), (2, -0.5, 0.5), True, "diagonal descendo pela caixa"),
    ((-1, 1.6, -1), (2, 1.6, 2), False, "diagonal no plano XZ acima da caixa"),
    ((0, 0.5, -1), (0, 0.5, 2), False, "rente à face x = 0"),
]


CYL = [
    # (origem, direção, base, acerta?, t esperado, descrição)
    ((0, 1.6, -5), (0, 0, 1), (0, 0, 0), True, 4.6, "de frente"),
    ((0.41, 1.6, -5), (0, 0, 1), (0, 0, 0), False, None, "passa ao lado (0,41 m)"),
    ((0.4, 1.6, -5), (0, 0, 1), (0, 0, 0), False, None, "tangente"),
    ((0, 1.6, -5), (0, 0, 1), (0, -0.3, 0), False, None, "acima da cabeça"),
    ((0, 5, 0), (0, -1, 0), (0, 0, 0), True, 3.2, "de cima, pela tampa"),
    ((0, 1.6, 5), (0, 0, 1), (0, 0, 0), False, None, "alvo atrás"),
]


def pt(tick, player, x, y, z, yaw, pitch=0.0, buttons=2):
    body = struct.pack("<IBHIffffB", tick, player, 0, tick, 0, 0, yaw, pitch, buttons)
    body += struct.pack("<dddddd", x, y, z, 0.0, yaw, pitch) + struct.pack("<HB", 1, 0)
    assert len(body) == 79
    return bytes([1]) + struct.pack("<H", 79) + body


def shot(tick, shooter, target, flags=0, dist=0.0):
    body = struct.pack("<IBBBBd", tick, shooter, target, flags, 0, dist)
    return bytes([7]) + struct.pack("<H", 16) + body


def combat_cases():
    """Log sintético: par 0–1 frente a frente a 5 m em campo aberto, par 2–3
    com uma parede no meio. Devolve as falhas."""
    fails = 0
    for o, d, base, want, t, name in CYL:
        got = ig.ray_cylinder(o, d, base, ig.R, ig.H)
        if (got is not None) != want or (want and abs(got - t) > 1e-9):
            fails += 1
            print(f"FALHA cilindro {name}: {got}")
    poses = {0: (0, 0, 0, 0.0), 1: (0, 0, 5, 180.0), 2: (10, 0, 0, 0.0), 3: (10, 0, 5, 180.0)}
    log = bytearray(b"FWLG\x01\x00\x00\x00")
    shots = {
        8: [(0, 1), (1, 0), (2, 255)],           # corretos
        11: [(0, 1)],                             # 3 ticks depois: viola 8
        20: [(2, 3)],                             # atravessa a parede: viola 9
        30: [(0, 255)],                           # erro registrado num acerto: viola 9
    }
    for tick in range(1, 31):
        for p, (x, y, z, yaw) in poses.items():
            log += pt(tick, p, x, y, z, yaw)
        for s_, t_ in shots.get(tick, []):
            log += shot(tick, s_, t_)
    mp = {"boxes": [{"min": [8, 0, 2], "max": [12, 3, 2.5]}, {"min": [-20, 0, -20], "max": [-19, 3, 20]},
                    {"min": [19, 0, -20], "max": [20, 3, 20]}]}
    with tempfile.TemporaryDirectory() as d:
        open(os.path.join(d, "server.log.bin"), "wb").write(log)
        json.dump(mp, open(os.path.join(d, "map.json"), "w"))
        rep = ig.Audit(ig.Map(os.path.join(d, "map.json"))).run(os.path.join(d, "server.log.bin")).report()
    want = {"8": 1, "9": 2}
    got = {k: v for k, v in rep["violations"].items() if v}
    if got != want:
        fails += 1
        print(f"FALHA invariantes do combate: {got}, esperado {want}; {rep['examples']}")
    if rep["players"]["9"] != [0, 2] or rep["combat"]["shots"] != 6:
        fails += 1
        print(f"FALHA combate: {rep['players']['9']}, {rep['combat']}")
    if ig.CADENCE_TICKS != 7:
        fails += 1
        print("FALHA cadência", ig.CADENCE_TICKS)
    return fails


def main():
    fails = combat_cases()
    for a, b, want, name in CASES:
        got = bool(c.Geometry.blocked(np.array([a], float), np.array([b], float), BOX)[0])
        if got != want:
            fails += 1
            print(f"FALHA {name}: bloqueia={got}, esperado {want}")
    # Vetorizado: os mesmos casos de uma vez dão o mesmo resultado.
    A = np.array([x[0] for x in CASES], float)
    B = np.array([x[1] for x in CASES], float)
    got = c.Geometry.blocked(A, B, BOX, chunk=3)
    if list(got) != [x[2] for x in CASES]:
        fails += 1
        print("FALHA vetorizado:", list(got))
    pts = c.envelope_points(np.array([[1.0, 0.0, 2.0]]), np.array([[6.0, 0.0, 0.0]]), 0.1)
    if pts.shape != (1, 64, 3):
        fails += 1
        print("FALHA envelope com", pts.shape)
    print("ok" if not fails else f"{fails} falhas")
    return 1 if fails else 0


if __name__ == "__main__":
    sys.exit(main())
