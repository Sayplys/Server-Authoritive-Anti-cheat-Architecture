"""Controles positivos (Tabela 3.4) e o servidor oficial sob os mesmos ataques.

Uso: python3 -I tools/controls/run_controls.py <pasta de saída> [-j 4] [--ticks 640] [--so A3,A7]

Para cada uma das 23 variantes da Tabela 3.1 (as 17 de A1–A7, A9 e A10, o A8
e as 5 do combate, A11 e A12, com o servidor em -combat; D31):
- controle: bin/server_controle com a defesa correspondente desativada; o
  oráculo de integridade tem de acusar a invariante exigida. Para A8, o
  controle é o servidor oficial sem -fow (estado global), e quem acusa é o
  oráculo de confidencialidade (vazamento);
- oficial: bin/server -fow sob o mesmo ataque (D6); as 7 invariantes têm de
  passar, sem vazamento, e os agentes legítimos não podem ter falso positivo
  (check_run.py).

Um traço de 4 agentes (semente 1) e o agente 0 como atacante. Pré-requisito:
make build controls-bin. Resultado em <saída>/RESULTADO.md e .json.
"""

import concurrent.futures as cf
import json
import os
import subprocess
import sys
import time

ROOT = os.path.dirname(os.path.dirname(os.path.dirname(os.path.abspath(__file__))))
MAP = os.path.join(ROOT, "maps", "arena.json")
PY = sys.executable

# (ataque, magnitudes, defesa desativada no controle, invariante exigida)
VARIANTS = [
    ("A1", [1.05, 1.5, 2, 10], "passo-fixo", 2),
    ("A2", [1.05, 1.5, 2, 10], "normalizacao", 2),
    ("A3", [2, 5, 10], "limite-comandos", 4),
    ("A4", [None], "posicao", 2),
    ("A5", [None], "colisao", 3),
    ("A6", [None], "sequencia", 5),
    ("A7", [None], "sanitizacao", 1),
    ("A9", [None], "limite-angular", 6),
    ("A10", [None], "apoio-salto", 7),
    ("A8", [None], None, "vazamento"),
    # Combate (D31): intervalo do atacante em ticks; A12 1 = alvo não
    # recebido, 2 = alvo fora da mira.
    ("A11", [6, 3, 1], "cadencia", 8),
    ("A12", [1, 2], "acerto-servidor", 9),
]
COMBAT = {"A11", "A12"}


def bin_(name):
    return os.path.join(ROOT, "bin", name)


def run_one(out, trace, attack, mag, defense, control, port):
    tag = f"{attack}{'' if mag is None else '_' + format(mag, 'g')}_{'controle' if control else 'oficial'}"
    d = os.path.join(out, tag)
    os.makedirs(d, exist_ok=True)
    vuln = control and defense is not None
    srv = [bin_("server_controle" if vuln else "server"), "-addr", f"127.0.0.1:{port}",
           "-map", MAP, "-trace", trace, "-log", d]
    if vuln:
        srv += ["-disable", defense]
    if not (control and attack == "A8"):
        srv += ["-fow"]
    if attack in COMBAT:
        srv += ["-combat"]
    ag = [bin_("agents"), "-server", f"127.0.0.1:{port}", "-trace", trace, "-map", MAP, "-log", d,
          "-attack", attack, "-attacker", "0"]
    if mag is not None:
        ag += ["-mag", format(mag, "g")]
    with open(os.path.join(d, "server.out"), "w") as so, open(os.path.join(d, "agents.out"), "w") as ao:
        ps = subprocess.Popen(srv, stdout=so, stderr=subprocess.STDOUT)
        time.sleep(0.2)
        pa = subprocess.run(ag, stdout=ao, stderr=subprocess.STDOUT)
        ps.wait(timeout=60)
    if ps.returncode or pa.returncode:
        return dict(tag=tag, error=f"servidor {ps.returncode}, agentes {pa.returncode} (ver {d})")
    oracle = os.path.join(ROOT, "oracles", "integrity.py")
    subprocess.run([PY, "-I", oracle, d, MAP], stdout=open(os.path.join(d, "integrity.out"), "w"))
    rep = json.load(open(os.path.join(d, "integrity.json")))
    conf = os.path.join(ROOT, "oracles", "confidentiality.py")
    subprocess.run([PY, "-I", conf, d, MAP, "-j", "2"], stdout=open(os.path.join(d, "confidentiality.out"), "w"))
    leaks = json.load(open(os.path.join(d, "confidentiality.json")))["leak"]["confirmed"]
    chk = subprocess.run([PY, "-I", os.path.join(ROOT, "analysis", "check_run.py"), d, trace],
                         capture_output=True, text=True)
    open(os.path.join(d, "check_run.out"), "w").write(chk.stdout + chk.stderr)
    return dict(tag=tag, attack=attack, mag=mag, defense=defense, control=control,
                violations={int(k): v for k, v in rep["violations"].items()},
                players={int(k): v for k, v in rep["players"].items()},
                leaks=leaks, fp_ok=chk.returncode == 0)


def main(argv):
    jobs, ticks, only = 4, 640, None
    args = []
    i = 0
    while i < len(argv):
        if argv[i] == "-j":
            jobs, i = int(argv[i + 1]), i + 2
        elif argv[i] == "--ticks":
            ticks, i = int(argv[i + 1]), i + 2
        elif argv[i] == "--so":
            only, i = set(argv[i + 1].split(",")), i + 2
        else:
            args.append(argv[i])
            i += 1
    out = os.path.abspath(args[0])
    os.makedirs(out, exist_ok=True)
    for b in ("server", "server_controle", "agents", "tracegen"):
        if not os.path.exists(bin_(b)):
            raise SystemExit(f"falta bin/{b}: rode make build controls-bin")
    subprocess.run([bin_("tracegen"), "-map", MAP, "-agents", "4", "-seeds", "1", "-ticks", str(ticks),
                    "-out", os.path.join(out, "trace")], check=True, stdout=subprocess.DEVNULL)
    trace = os.path.join(out, "trace", "n4_s1.trace")

    tasks = []
    for attack, mags, defense, inv in VARIANTS:
        if only and attack not in only:
            continue
        for mag in mags:
            for control in (True, False):
                tasks.append((attack, mag, defense, inv, control))
    results = {}
    with cf.ThreadPoolExecutor(jobs) as ex:
        futs = {ex.submit(run_one, out, trace, a, m, d, c, 7800 + k): (a, m, inv, c)
                for k, (a, m, d, inv, c) in enumerate(tasks)}
        for f in cf.as_completed(futs):
            a, m, inv, c = futs[f]
            r = f.result()
            r["required"] = inv
            results[(a, m, c)] = r
            print(f"  {r['tag']}: {'erro' if 'error' in r else 'pronto'}", flush=True)

    rows, all_ok = [], True
    for attack, mags, defense, inv in VARIANTS:
        if only and attack not in only:
            continue
        for mag in mags:
            c, o = results[(attack, mag, True)], results[(attack, mag, False)]
            if "error" in c or "error" in o:
                rows.append((attack, mag, defense, inv, "erro", "erro", c.get("error", "") + o.get("error", "")))
                all_ok = False
                continue
            if inv == "vazamento":
                n, c_ok = c["leaks"], c["leaks"] > 0
                others = ""
            else:
                n = c["violations"][inv]
                c_ok = n > 0 and 0 in c["players"][inv]
                others = ", ".join(f"{k}: {v}" for k, v in sorted(c["violations"].items()) if v and k != inv)
            o_ok = sum(o["violations"].values()) == 0 and o["leaks"] == 0 and o["fp_ok"]
            all_ok &= c_ok and o_ok
            ov = ", ".join([f"{k}: {v}" for k, v in sorted(o["violations"].items()) if v] +
                           ([f"vazamentos: {o['leaks']}"] if o["leaks"] else []))
            rows.append((attack, mag, defense, inv,
                         f"{'detectado' if c_ok else 'NÃO DETECTADO'} ({n} {'vazamentos' if inv == 'vazamento' else 'violações'})"
                         + (f"; outras: {others}" if others else ""),
                         ("passa, 0 vazamentos, FP 0" if o_ok else f"FALHA ({ov or 'FP'})"), ""))

    lines = ["# Controles positivos e servidor oficial sob ataque", "",
             f"Traço de 4 agentes, semente 1, {ticks} ticks; atacante = agente 0. Gerado por `tools/controls/run_controls.py`.", "",
             "| Ataque | Magnitude | Defesa desativada no controle | Detecção exigida | Controle | Oficial (FoW) |",
             "|---|---|---|---|---|---|"]
    for a, m, d, inv, cr, orr, err in rows:
        dd = "FoW (`-fow` ausente)" if d is None else f"`{d}`"
        lines.append(f"| {a} | {'—' if m is None else format(m, 'g')} | {dd} | {inv} | {cr} | {orr}{' ' + err if err else ''} |")
    lines += ["", f"**Resultado:** {'todos os controles detectados e o oficial passa em todas as variantes' if all_ok else 'FALHA'}."]
    open(os.path.join(out, "RESULTADO.md"), "w").write("\n".join(lines) + "\n")
    json.dump({f"{a}|{m}|{'controle' if c else 'oficial'}": r for (a, m, c), r in results.items()},
              open(os.path.join(out, "RESULTADO.json"), "w"), indent=2, ensure_ascii=False, default=str)
    print("\n".join(lines))
    return 0 if all_ok else 1


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
