"""Resumo de uma execução com o cliente Unity (Fase 5).

Uso: python3 -I analysis/unity_run.py <pasta de log do Unity>

Lê unity_latency.csv (latência input-to-display, descritiva) e unity.log.bin
(formato dos agentes, protocol/LOGS.md: tipos 10, 11 e 12) e imprime:
- latência input-to-display: mediana, P95 e máximo, com a taxa de quadros alvo;
- latência de resposta (C5) do próprio comando: mediana e P95;
- snapshots recebidos e P99 do período de envio (controle do gerador).
"""

import csv
import os
import struct
import sys


def pct(v, p):
    v = sorted(v)
    return v[int(p * (len(v) - 1))] if v else float("nan")


def main(d):
    lat, header, broken = [], "", 0
    path = os.path.join(d, "unity_latency.csv")
    if os.path.exists(path):
        with open(path) as f:
            header = f.readline().strip()
            for row in csv.DictReader(f):
                try:
                    lat.append(float(row["latency_ms"]))
                except (TypeError, ValueError, KeyError):
                    broken += 1  # linha cortada: o cliente foi encerrado antes de gravar tudo
    c5, arrivals, starts = [], 0, []
    lp = os.path.join(d, "unity.log.bin")
    b = open(lp, "rb").read() if os.path.exists(lp) else b""
    if broken:
        print(f"AVISO {broken} linha(s) incompleta(s) no fim de unity_latency.csv (cliente encerrado à força?)")
    if len(b) < 8:
        print("AVISO unity.log.bin vazio ou ausente: o cliente foi encerrado antes de gravar o log "
              "(feche a janela normalmente ou use -fpsac-quit no replay)")
        b = b"FWLG\x01\x00\x00\x00"
    assert b[:4] == b"FWLG", "unity.log.bin não é um log FWLG"
    off = 8
    while off + 3 <= len(b):
        k, n = b[off], struct.unpack_from("<H", b, off + 1)[0]
        body = b[off + 3: off + 3 + n]
        off += 3 + n
        if k == 10:
            arrivals += 1
        elif k == 11:
            _, _, s, a = struct.unpack("<BIqq", body)
            c5.append((a - s) / 1e6)
        elif k == 12:
            starts.append(struct.unpack("<Iqq", body)[2])
    iv = [(starts[i] - starts[i - 1]) / 1e6 for i in range(1, len(starts))]
    if not starts:
        if lat:
            print(f"input-to-display ({header.lstrip('# ')}): {len(lat)} comandos, mediana {pct(lat, .5):.2f} ms, "
                  f"P95 {pct(lat, .95):.2f} ms, máx {max(lat):.2f} ms")
        print("FALHA sem registros de envio: C5 e período de envio não podem ser calculados")
        return 1
    print(f"cliente Unity: {arrivals} snapshots, {len(starts)} comandos enviados")
    if lat:
        print(f"input-to-display ({header.lstrip('# ')}): {len(lat)} comandos, mediana {pct(lat, .5):.2f} ms, "
              f"P95 {pct(lat, .95):.2f} ms, máx {max(lat):.2f} ms")
    else:
        print("input-to-display: sem unity_latency.csv")
    print(f"latência de resposta (C5): mediana {pct(c5, .5):.2f} ms, P95 {pct(c5, .95):.2f} ms, {len(c5)} comandos")
    p99 = pct(iv, .99)
    print(f"{'ok    ' if p99 <= 16.625 else 'FALHA '}período de envio: P99 {p99:.3f} ms (limite 16,625)")
    return 0 if p99 <= 16.625 else 1


if __name__ == "__main__":
    sys.exit(main(sys.argv[1]))
