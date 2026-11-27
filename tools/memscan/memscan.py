"""Varredura de memória do cliente em busca das sentinelas (METODOLOGIA.md, 3.4.3 d).

Uso:
    python3 -I tools/memscan/memscan.py --ids 1,3 [--after S | --enter] [--json saída] -- <comando do cliente>
    python3 -I tools/memscan/memscan.py --ids 1,3 --pid PID

O servidor, com -sentinel 1,3, troca os 8 bytes de posição e yaw enviados de
cada id marcado pelo padrão 57 7E 2B 1A 4D 3C <id> 5E. Se o padrão de um id
aparece na memória do cliente, o estado espacial dele chegou ao processo; se
não aparece, nunca chegou (nem em buffers de recepção, nem em lixo de memória).

Com um comando depois de "--", o cliente é lançado como processo filho: com
kernel.yama.ptrace_scope = 1 (padrão em muitas distribuições), só o processo
pai pode ler /proc/<pid>/mem. A varredura acontece depois de --after segundos
ou quando se aperta Enter (--enter, para o Editor do Unity, em que o Play é
manual). Com --pid, varre um processo já em execução (exige ptrace_scope = 0
ou privilégio).

Saída: quantas vezes cada sentinela aparece; código 0 se a varredura terminou.
"""

import json
import os
import re
import subprocess
import sys
import time


def pattern(i):
    return bytes([0x57, 0x7E, 0x2B, 0x1A, 0x4D, 0x3C, i, 0x5E])


def regions(pid):
    for line in open(f"/proc/{pid}/maps"):
        m = re.match(r"([0-9a-f]+)-([0-9a-f]+) (\S+) \S+ \S+ \S+\s*(.*)", line)
        if not m:
            continue
        lo, hi, perms, name = int(m[1], 16), int(m[2], 16), m[3], m[4].strip()
        if "r" not in perms or name in ("[vvar]", "[vsyscall]", "[vvar_vclock]"):
            continue
        yield lo, hi, perms, name


def scan(pid, ids, chunk=16 << 20):
    pats = {i: pattern(i) for i in ids}
    hits = {i: 0 for i in ids}
    where = {i: [] for i in ids}
    scanned = skipped = 0
    with open(f"/proc/{pid}/mem", "rb", buffering=0) as mem:
        for lo, hi, perms, name in regions(pid):
            addr, tail = lo, b""
            while addr < hi:
                n = min(chunk, hi - addr)
                try:
                    mem.seek(addr)
                    data = mem.read(n)
                except (OSError, ValueError):
                    skipped += hi - addr
                    break
                if not data:
                    break
                buf = tail + data
                for i, p in pats.items():
                    start = 0
                    while True:
                        k = buf.find(p, start)
                        if k < 0:
                            break
                        hits[i] += 1
                        if len(where[i]) < 5:
                            where[i].append(f"{addr - len(tail) + k:#x} {perms} {name or '[anon]'}")
                        start = k + 1
                tail = buf[-7:]
                scanned += len(data)
                addr += len(data)
    return hits, where, scanned, skipped


def main(argv):
    ids, after, enter, pid, out, cmd = [], 10.0, False, None, None, None
    i = 0
    while i < len(argv):
        a = argv[i]
        if a == "--":
            cmd = argv[i + 1:]
            break
        if a == "--ids":
            ids = [int(x) for x in argv[i + 1].split(",")]
            i += 2
        elif a == "--after":
            after = float(argv[i + 1])
            i += 2
        elif a == "--enter":
            enter = True
            i += 1
        elif a == "--pid":
            pid = int(argv[i + 1])
            i += 2
        elif a == "--json":
            out = argv[i + 1]
            i += 2
        else:
            raise SystemExit(f"argumento desconhecido: {a}")
    if not ids or (pid is None and not cmd):
        raise SystemExit(__doc__)

    child = None
    if cmd:
        child = subprocess.Popen(cmd)
        pid = child.pid
        if enter:
            input(f"cliente em execução (pid {pid}); aperte Enter para varrer a memória... ")
        else:
            time.sleep(after)
        if child.poll() is not None:
            raise SystemExit(f"o cliente terminou antes da varredura (código {child.returncode})")
    t0 = time.time()
    try:
        hits, where, scanned, skipped = scan(pid, ids)
    except PermissionError as e:
        raise SystemExit(f"sem permissão para ler a memória do pid {pid} ({e}); lance o cliente por este script "
                         "ou rode com privilégio")
    rep = {"pid": pid, "scanned_mb": round(scanned / 2 ** 20, 1), "skipped_mb": round(skipped / 2 ** 20, 1),
           "seconds": round(time.time() - t0, 2), "hits": hits, "examples": where}
    print(f"varridos {rep['scanned_mb']} MB do pid {pid} em {rep['seconds']} s")
    for i in ids:
        print(f"  sentinela do id {i} ({pattern(i).hex(' ')}): {'ENCONTRADA' if hits[i] else 'ausente'} ({hits[i]} ocorrências)")
        for w in where[i][:3]:
            print(f"      {w}")
    if out:
        json.dump(rep, open(out, "w"), indent=2)
    if child:
        try:
            child.wait()
        except KeyboardInterrupt:
            child.terminate()
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
