"""Testes dos oráculos: python3 -I oracles/test_oracles.py

Casos de raio contra caixa definidos à mão (sem código do servidor), e o
mesmo resultado esperado em protocol/SPEC.md: tocar a superfície não bloqueia.
"""

import os
import sys

import numpy as np

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import confidentiality as c  # noqa: E402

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


def main():
    fails = 0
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
