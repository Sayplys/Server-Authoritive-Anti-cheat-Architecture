"""Calibração e variação amostral do perfil P2r (D34).

O netem aplica um único Gilbert-Elliott ao enlace comum dos 16 agentes. Cada
tick põe 16 pacotes na fila, um por agente, em ordem fixa (descida: o servidor
envia os snapshots em ordem de id; subida: um comando por agente por tick), e
dois pacotes seguidos de um agente ficam a 16 posições um do outro. Semântica
do kernel (loss_gilb_ell, 1-h = 100%, 1-k = 0%): o pacote se perde se a
cadeia está no estado ruim antes da transição. Então:

    perda média por agente  = p / (p + r)
    pc por agente           = π + (1 − π)·(1 − p − r)^16,  π = p / (p + r)

Uso:
    python3 -I analysis/gemodel.py calib [perda% pc%]
        p e r do netem para a perda e o pc por agente
    python3 -I analysis/gemodel.py gate p% r% pacotes [reps]
        faixas de 95% e 99% da perda, do pc e da rajada por agente numa captura
        com esse número de pacotes por sentido (variação amostral do portão)

O portão do P2r (analysis/check_network.py) aceita a perda e o pc realizados
dentro da faixa central de 99% do modelo para o número de pacotes capturado:
com perda em rajada no enlace comum, uma captura de 3 min tem só cerca de 240
períodos ruins, e ±10% do nominal reprovaria um perfil correto em cerca de 1
de cada 3 capturas.
"""
import sys
import numpy as np

AG = 16


def calib(loss=3.0, pc=50.0):
    pi, c = loss / 100, pc / 100
    lam = ((c - pi) / (1 - pi)) ** (1 / AG)
    s = 1 - lam
    return 100 * pi * s, 100 * (1 - pi) * s


def chain(n, p, r, rng):
    """Estados (True = ruim) de n pacotes, começando na estacionária."""
    out = np.empty(n, bool)
    i, bad = 0, rng.random() < p / (p + r)
    while i < n:
        k = 4096
        good_len = rng.geometric(p, k)
        bad_len = rng.geometric(r, k)
        runs = np.empty(2 * k, np.int64)
        if bad:
            runs[0::2], runs[1::2] = bad_len, good_len
        else:
            runs[0::2], runs[1::2] = good_len, bad_len
        vals = np.empty(2 * k, bool)
        vals[0::2], vals[1::2] = bad, not bad
        seq = np.repeat(vals, runs)
        m = min(len(seq), n - i)
        out[i:i + m] = seq[:m]
        i += m
    return out


def stats(lost):
    L = lost[: len(lost) // AG * AG].reshape(-1, AG).T  # agente × tick
    a, b = L[:, :-1], L[:, 1:]
    d = np.diff(np.pad(L.astype(np.int8), ((0, 0), (1, 1))), axis=1)
    return 100 * L.mean(), 100 * (a & b).sum() / a.sum(), L.sum() / (d == 1).sum()


def gate(p, r, n, reps=2000, seed=1):
    """Média, desvio e faixas centrais de 95% e 99% de perda, pc e rajada por
    agente em capturas de n pacotes (p e r em %)."""
    rng = np.random.default_rng(seed)
    v = np.array([stats(chain(n, p / 100, r / 100, rng)) for _ in range(reps)])
    q = np.percentile(v, [0.5, 2.5, 97.5, 99.5], axis=0)
    return {k: {"mean": float(v[:, i].mean()), "sd": float(v[:, i].std()),
                "lo95": float(q[1, i]), "hi95": float(q[2, i]), "lo99": float(q[0, i]), "hi99": float(q[3, i])}
            for i, k in enumerate(("loss_pct", "pc_pct", "burst_mean"))}


if __name__ == "__main__":
    a = sys.argv[1:]
    if not a or a[0] == "calib":
        loss, pc = (float(a[1]), float(a[2])) if len(a) > 2 else (3.0, 50.0)
        p, r = calib(loss, pc)
        print(f"p = {p:.4f}%  r = {r:.4f}%  (perda {loss}%, pc {pc}% por agente; rajada média no enlace 1/r = {100 / r:.1f} pacotes)")
    elif a[0] == "gate":
        p, r, n = float(a[1]), float(a[2]), int(a[3])
        g = gate(p, r, n, int(a[4]) if len(a) > 4 else 2000)
        for k, s in g.items():
            print(f"{k:10s} média {s['mean']:.3f} dp {s['sd']:.3f}  95%: {s['lo95']:.3f}–{s['hi95']:.3f}  "
                  f"99%: {s['lo99']:.3f}–{s['hi99']:.3f}")
