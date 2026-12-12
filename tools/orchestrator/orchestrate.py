"""Orquestrador das campanhas (METODOLOGIA.md, 3.7; plano, Fase 6).

Uso (a configuração da máquina vem de --machine <json> ou de FPSAC_MACHINE):
    python3 -I tools/orchestrator/orchestrate.py env <saída.json>
    python3 -I tools/orchestrator/orchestrate.py calibrate <spec.json> <pasta> [--n 3000] [--profiles P0,P1,...]
    python3 -I tools/orchestrator/orchestrate.py run <spec.json> <pasta>     (retoma se a pasta já existe)

A especificação (JSON) define a bancada e as células:

    {"name": "mini", "duration_s": 30, "warmup_s": 10, "master_seed": 42,
     "server": "local" | "docker", "network": "emu" | "netem",
     "cells": [{"treatment": ["fow", "global"], "agents": [4, 16],
                "profile": ["P1", "P3"], "seeds": [1001, 1002],
                "map": "arena", "attack": null}]}

Tratamentos: "global" (estado global), "fow" (filtro com 10 pontos e envelope)
e "fow3" (sensibilidade: 3 pontos, sem envelope); na campanha da revisão
(D35), "fow3e" (3 pontos, com envelope e o τ do perfil) e "fowne" (10 pontos,
sem envelope, τ padrão de 2 ticks como o "fow3"). "combat": true numa célula
liga o registro de disparos no servidor (-combat, D31); o id da execução
ganha o sufixo "_cb".

Margem θ_m por perfil: "margins": {"P1": 15, ...} na especificação, ou
{"file": "<caminho a partir da raiz>"} com o margens.json escrito por
analysis/choose_margin.py a partir da campanha M. Sem "margins", o servidor usa
a margem padrão. A margem de uma variante ("fow_variants") tem precedência.
"margins": {"file": ..., "from": {"P2r": "P2b"}} faz um perfil usar a margem
de outro (D34).

Na bancada oficial (server "docker"), a coleta não começa se o ambiente
estiver fora da D5 (governador, boost, isolamento, árvore suja; D36).

Configuração da máquina (fora do repositório, porque é de cada bancada):

    {"name": "...", "server_cpus": "2,3", "server_smt_siblings": "8,9",
     "agent_cpus": "0,1,4,5,6,7,10,11", "gomaxprocs": 2, "docker_memory": "2g",
     "expect": {"isolcpus": true, "nohz_full": true, "governor": "performance", "boost": "0"}}

Sem ela, nada é fixado em CPU e o ambiente é registrado como fora da D5.

Bancadas:
- server "local" + network "emu": servidor como processo fixado nas CPUs do
  servidor (taskset, GOMAXPROCS) e emulação de rede em espaço de usuário (tools/netemu).
  Não exige root; serve para desenvolvimento e para a mini-campanha.
- server "docker" + network "netem": contêiner com --cpuset-cpus e --memory
  da máquina, e tc/netem bidirecional com IFB (bench/netem.sh, via sudo). É a
  bancada da coleta oficial.

Cada execução segue as 6 etapas de 3.7.4: (1) reinicia o servidor com o
tratamento; (2) aplica e confere a rede; (3) inicia os agentes com o traço;
(4) roda a duração; (5) persiste logs, configuração e ambiente; (6) verifica a
integridade dos dados. A ordem é aleatorizada pela semente mestre. O estado
fica em <pasta>/state.jsonl: uma execução concluída não é refeita, e uma
excluída (dados inválidos) é repetida até max_attempts vezes, com o motivo
registrado. Antes da primeira execução, uma sonda de 200 datagramas por
perfil confere o RTT (lote inválido se divergir mais de 10% do nominal).
"""

import itertools
import json
import os
import platform
import random
import shutil
import signal
import subprocess
import sys
import time

ROOT = os.path.dirname(os.path.dirname(os.path.dirname(os.path.abspath(__file__))))
BIN = os.path.join(ROOT, "bin")
PY = sys.executable
PROFILES = json.load(open(os.path.join(ROOT, "bench", "profiles.json")))
FOW_TREATMENTS = ("fow", "fow3", "fow3e", "fowne")
HZ = 64
MACHINE = None  # configuração da máquina (load_machine)


def load_machine(argv):
    """Lê --machine <json> (ou FPSAC_MACHINE) e devolve argv sem a opção."""
    global MACHINE
    path = os.environ.get("FPSAC_MACHINE")
    if "--machine" in argv:
        i = argv.index("--machine")
        path = argv[i + 1]
        argv = argv[:i] + argv[i + 2:]
    if path:
        MACHINE = json.load(open(path))
        MACHINE["_path"] = os.path.abspath(path)
    return argv


def pin(role):
    """Prefixo taskset das CPUs do papel ("server" ou "agent"), se houver máquina."""
    cpus = (MACHINE or {}).get(f"{role}_cpus")
    return ["taskset", "-c", cpus] if cpus else []


def server_env():
    env = dict(os.environ)
    if MACHINE and MACHINE.get("gomaxprocs"):
        env["GOMAXPROCS"] = str(MACHINE["gomaxprocs"])
    return env


def sh(cmd, **kw):
    return subprocess.run(cmd, capture_output=True, text=True, **kw)


def read(path, default=""):
    try:
        return open(path).read().strip()
    except OSError:
        return default


# --------------------------------------------------------------------- ambiente

def capture_env(spec=None):
    """Registro do ambiente (3.3.6): CPU, kernel, isolamento, governador,
    boost, versões, commit e configuração. Aponta os desvios da D5."""
    m = MACHINE or {}
    ids = []
    for part in (m.get("server_cpus", ""), m.get("server_smt_siblings", "")):
        ids += [int(x) for x in part.split(",") if x.strip()]
    cpus = {c: read(f"/sys/devices/system/cpu/cpu{c}/cpufreq/scaling_governor", "?") for c in (ids or [0])}
    cmdline = read("/proc/cmdline")
    git = sh(["git", "-C", ROOT, "rev-parse", "HEAD"]).stdout.strip()
    dirty = bool(sh(["git", "-C", ROOT, "status", "--porcelain"]).stdout.strip())
    model = ""
    for line in read("/proc/cpuinfo").splitlines():
        if line.startswith("model name"):
            model = line.split(":", 1)[1].strip()
            break
    env = {
        "time": time.strftime("%Y-%m-%dT%H:%M:%S%z"),
        "host": platform.node(), "cpu": model, "kernel": platform.release(), "cmdline": cmdline,
        "isolcpus": "isolcpus=" in cmdline, "nohz_full": "nohz_full=" in cmdline,
        "governor": cpus, "boost": read("/sys/devices/system/cpu/cpufreq/boost", "?"),
        "go": sh(["go", "version"]).stdout.strip(), "python": platform.python_version(),
        "docker": sh(["docker", "version", "--format", "{{.Server.Version}}"]).stdout.strip() or None,
        "git_commit": git, "git_dirty": dirty, "spec": spec,
        "machine": {k: v for k, v in m.items() if not k.startswith("_")} or None,
    }
    dev = []
    exp = m.get("expect", {})
    if not m:
        dev.append("sem configuração de máquina (--machine): nada fixado em CPU")
    if exp.get("isolcpus") and not env["isolcpus"] or exp.get("nohz_full") and not env["nohz_full"]:
        dev.append("sem isolcpus/nohz_full no boot")
    if exp.get("governor") and any(g != exp["governor"] for g in cpus.values()):
        dev.append(f"governador {set(cpus.values())} (esperado {exp['governor']})")
    if exp.get("boost") is not None and env["boost"] != exp["boost"]:
        dev.append(f"boost {env['boost']} (esperado {exp['boost']})")
    if dirty:
        dev.append("árvore git com mudanças não commitadas")
    env["deviations_from_D5"] = dev
    return env


# --------------------------------------------------------------------- rede

class Network:
    """Emulação de rede de uma execução: netemu (espaço de usuário) ou netem."""

    def __init__(self, kind, container=None):
        self.kind, self.container, self.proc = kind, container, None

    def apply(self, profile, seed, listen, target, logdir, pcap=False):
        p = PROFILES[profile]
        self.stop()
        if self.kind == "emu":
            if p.get("gemodel"):
                return False, f"{profile}: perda de Gilbert só no netem (network \"netem\")"
            arg = f"{p['owd_ms']}ms,{p['sigma_ms']}ms,{p['loss_pct']}%"
            cmd = pin("agent") + [os.path.join(BIN, "netemu"), "-listen", listen, "-server", target,
                   "-up", arg, "-down", arg, "-seed", str(seed)]
            if pcap:
                cmd += ["-pcap", logdir]
            self.log = open(os.path.join(logdir, "netemu.out"), "w")
            self.proc = subprocess.Popen(cmd, stdout=self.log, stderr=subprocess.STDOUT)
            time.sleep(0.2)
            first = read(os.path.join(logdir, "netemu.out")).splitlines()
            want = f"subida {p['owd_ms']}ms" if p["owd_ms"] else "subida 0s"
            ok = self.proc.poll() is None and bool(first) and want in first[0]
            return ok, (first[0] if first else "netemu não iniciou")
        r = sh(["sudo", "-n", os.path.join(ROOT, "bench", "netem.sh"), "apply", profile, self.container, str(seed)])
        if r.returncode:
            return False, r.stderr.strip()
        show = sh(["sudo", "-n", os.path.join(ROOT, "bench", "netem.sh"), "show", self.container]).stdout
        open(os.path.join(logdir, "qdisc.txt"), "w").write(show)
        want = f"delay {p['owd_ms']}ms" if p["owd_ms"] else None
        ok = (want is None and "netem" not in show) or (want is not None and show.count("netem") >= 2 and want in show)
        return ok, show.strip().splitlines()[1] if show.strip() else "qdisc vazio"

    def stop(self):
        if self.proc and self.proc.poll() is None:
            self.proc.send_signal(signal.SIGINT)
            try:
                self.proc.wait(5)
            except subprocess.TimeoutExpired:
                self.proc.kill()
        self.proc = None


# --------------------------------------------------------------------- servidor

class Server:
    def __init__(self, kind):
        self.kind, self.proc = kind, None
        self.name = "fpsac-server"

    def start(self, rundir, trace, mapfile, treatment, addr_port, extra=()):
        flags = []
        if treatment in FOW_TREATMENTS:
            flags.append("-fow")
        if treatment in ("fow3", "fow3e"):
            flags += ["-fow-points", "3"]
        if treatment == "fow3e":
            flags += ["-envelope", "on"]
        if treatment == "fowne":
            flags += ["-envelope", "off"]
        flags += list(extra)
        if self.kind == "local":
            env = server_env()
            cmd = pin("server") + [os.path.join(BIN, "server"), "-addr", f"127.0.0.1:{addr_port}",
                                   "-map", mapfile, "-trace", trace, "-log", rundir] + flags
            self.out = open(os.path.join(rundir, "server.out"), "w")
            self.proc = subprocess.Popen(cmd, stdout=self.out, stderr=subprocess.STDOUT, env=env)
            return f"127.0.0.1:{addr_port}"
        sh(["docker", "rm", "-f", self.name])
        rel = lambda p: "/fpsac/" + os.path.relpath(os.path.abspath(p), ROOT)
        m = MACHINE or {}
        limits = []
        if m.get("server_cpus"):
            limits += ["--cpuset-cpus", m["server_cpus"]]
        if m.get("docker_memory"):
            limits += ["--memory", m["docker_memory"]]
        if m.get("gomaxprocs"):
            limits += ["-e", f"GOMAXPROCS={m['gomaxprocs']}"]
        r = sh(["docker", "run", "-d", "--name", self.name] + limits +
               ["-v", f"{ROOT}:/fpsac:ro", "-v", f"{os.path.abspath(rundir)}:/run-out", "fpsac-server",
                "-addr", f"0.0.0.0:{addr_port}", "-map", rel(mapfile), "-trace", rel(trace), "-log", "/run-out"] + flags)
        if r.returncode:
            raise RuntimeError("docker run: " + r.stderr.strip())
        ip = sh(["docker", "inspect", "-f", "{{range .NetworkSettings.Networks}}{{.IPAddress}}{{end}}", self.name]).stdout.strip()
        if not ip:
            raise RuntimeError("docker inspect: contêiner sem IP")
        return f"{ip}:{addr_port}"

    def wait(self, timeout):
        if self.kind == "local":
            try:
                self.proc.wait(timeout)
            except subprocess.TimeoutExpired:
                self.proc.kill()
                return False
            return self.proc.returncode == 0
        r = sh(["docker", "wait", self.name], timeout=timeout)
        return r.stdout.strip() == "0"

    def stop(self):
        if self.kind == "local" and self.proc and self.proc.poll() is None:
            self.proc.kill()
        elif self.kind == "docker":
            sh(["docker", "rm", "-f", self.name])


# --------------------------------------------------------------------- plano

def expand(spec):
    runs = []
    for ci, cell in enumerate(spec["cells"]):
        # Piloto: variantes do FoW ({"margin": graus, "tau_ms": ms}, só para fow)
        # e telemetria mínima (perturbação da instrumentação).
        variants = cell.get("fow_variants") or [None]
        telem = cell.get("telemetry", "full")
        for t, a, p, s in itertools.product(cell["treatment"], cell["agents"], cell["profile"], cell["seeds"]):
            att = cell.get("attack")
            mp = cell.get("map", "arena")
            mag = cell.get("attack_mag")
            cb = bool(cell.get("combat"))
            for v in (variants if t == "fow" else [None]):
                rid = f"{t}_n{a}_{p}_s{s}_{mp}" + (f"_{att}" if att else "") + (f"x{mag:g}" if mag is not None else "")
                if cb:
                    rid += "_cb"
                if v:
                    rid += "".join(f"_{k[0]}{v[k]:g}" for k in ("margin", "tau_ms") if k in v)
                if telem != "full":
                    rid += "_tmin"
                runs.append({"id": rid, "treatment": t, "agents": a, "profile": p, "seed": s, "map": mp,
                             "attack": att, "attack_mag": cell.get("attack_mag"), "fow": v, "telemetry": telem,
                             "combat": cb})
    ids = [r["id"] for r in runs]
    if len(set(ids)) != len(ids):
        raise SystemExit("execuções repetidas na especificação")
    random.Random(spec.get("master_seed", 1)).shuffle(runs)
    return runs


def trace_for(spec, outdir, run):
    """Traço oficial (180 s, traces/) ou gerado para a duração da campanha."""
    ticks = int(spec["duration_s"] * HZ)
    mapfile = os.path.join(ROOT, "maps", run["map"] + ".json")
    name = f"n{run['agents']}_s{run['seed']}.trace"
    official = os.path.join(ROOT, "traces", run["map"], name)
    if ticks == 11520 and os.path.exists(official):
        return official, mapfile
    d = os.path.join(outdir, "traces", run["map"])
    path = os.path.join(d, name)
    if not os.path.exists(path):
        os.makedirs(d, exist_ok=True)
        r = sh([os.path.join(BIN, "tracegen"), "-map", mapfile, "-agents", str(run["agents"]), "-seeds", str(run["seed"]),
                "-ticks", str(ticks), "-out", d])
        if r.returncode:
            raise RuntimeError("tracegen: " + r.stderr.strip())
    return path, mapfile


def load_state(path):
    st = {}
    if os.path.exists(path):
        for line in open(path):
            if line.strip():
                e = json.loads(line)
                st.setdefault(e["id"], []).append(e)
    return st


# --------------------------------------------------------------------- sonda

def probe_profile(spec, net, profile, n, outdir, seed=1):
    """Sonda (3.5.5): eco do lado do servidor, rede do perfil, n datagramas."""
    d = os.path.join(outdir, "probe")
    os.makedirs(d, exist_ok=True)
    out = os.path.join(d, f"{profile}.json")
    if spec["network"] == "emu":
        echo = subprocess.Popen(pin("server") + [os.path.join(BIN, "probe"), "-echo", "127.0.0.1:7790"],
                                stderr=subprocess.DEVNULL)
        try:
            ok, msg = net.apply(profile, seed, "127.0.0.1:7791", "127.0.0.1:7790", d)
            if not ok:
                raise RuntimeError(msg)
            r = sh(pin("agent") + [os.path.join(BIN, "probe"), "-target", "127.0.0.1:7791",
                    "-n", str(n), "-json", out])
        finally:
            net.stop()
            echo.kill()
    else:
        sh(["docker", "rm", "-f", "fpsac-probe"])
        sh(["docker", "run", "-d", "--name", "fpsac-probe", "--entrypoint", "/usr/local/bin/probe", "fpsac-server",
            "-echo", "0.0.0.0:7790"])
        try:
            ip = sh(["docker", "inspect", "-f", "{{range .NetworkSettings.Networks}}{{.IPAddress}}{{end}}", "fpsac-probe"]).stdout.strip()
            if not ip:
                raise RuntimeError("docker inspect: contêiner da sonda sem IP")
            ok, msg = Network("netem", "fpsac-probe").apply(profile, seed, None, None, d)
            if not ok:
                raise RuntimeError(msg)
            r = sh([os.path.join(BIN, "probe"), "-target", f"{ip}:7790", "-n", str(n), "-json", out])
        finally:
            sh(["docker", "rm", "-f", "fpsac-probe"])
    if r.returncode:
        raise RuntimeError("sonda: " + r.stderr.strip())
    return json.load(open(out)), r.stdout


def check_probe(profile, res, base_ms=0.0, tol=0.10):
    """Compara o realizado com o nominal: atraso médio por sentido e RTT a ±tol."""
    p = PROFILES[profile]
    rows, ok = [], True
    for name, d in (("subida", res["Up"]), ("descida", res["Down"])):
        nominal = p["owd_ms"]
        real = d["MeanMs"] - base_ms
        good = nominal == 0 or abs(real - nominal) <= tol * nominal
        ok &= good
        rows.append(f"{name}: atraso {real:.2f} ms (nominal {nominal}), σ {d['StdMs']:.2f} ms (nominal {p['sigma_ms']}), "
                    f"perda {100 * d['Loss']:.2f}% (nominal {p['loss_pct']}%) {'ok' if good else 'FORA DE ±10%'}")
    rtt = res["RTTMeanMs"] - 2 * base_ms
    good = p["owd_ms"] == 0 or abs(rtt - 2 * p["owd_ms"]) <= tol * 2 * p["owd_ms"]
    ok &= good
    rows.append(f"RTT {rtt:.2f} ms (nominal {2 * p['owd_ms']}) {'ok' if good else 'FORA DE ±10%'}")
    return ok, rows


# --------------------------------------------------------------------- execução

def verify(rundir, run, ticks_expected):
    """Etapa 6: integridade dos dados (não os critérios: estes são da análise)."""
    try:
        s = json.load(open(os.path.join(rundir, "summary.json")))
        a = json.load(open(os.path.join(rundir, "agents.json")))
    except (OSError, ValueError) as e:
        return False, f"logs ausentes ({e})"
    if s["log_blocks_dropped"] or s["send_log_blocks_dropped"] or s["rx_dropped"]:
        return False, "descarte de log ou de recepção no servidor"
    if len(s["players"]) != run["agents"]:
        return False, f"{len(s['players'])} jogadores, esperado {run['agents']}"
    if s["ticks"] < ticks_expected:
        return False, f"{s['ticks']} ticks, esperado ≥ {ticks_expected}"
    if bool(run.get("combat")) != (s.get("combat") is not None):
        return False, "combate do servidor diferente do pedido (imagem do servidor desatualizada?)"
    if not a.get("send_valid"):
        return False, f"gerador de carga saturado (P99 do período {a.get('send_interval_p99_ms')} ms)"
    serr = sum(x.get("send_errors", 0) for x in a.get("per_agent", []))
    if serr:
        return False, f"{serr} datagramas dos agentes recusados pelo sistema"
    return True, "ok"


def run_one(spec, outdir, run, net, server):
    rundir = os.path.join(outdir, "runs", run["id"])
    if os.path.exists(rundir):
        shutil.rmtree(rundir)
    os.makedirs(rundir)
    trace, mapfile = trace_for(spec, outdir, run)
    json.dump({"run": run, "trace": os.path.relpath(trace, ROOT) if trace.startswith(ROOT) else trace,
               "spec": spec["name"], "env": capture_env()}, open(os.path.join(rundir, "config.json"), "w"), indent=2)
    port = 7778 if spec["network"] == "emu" else 7777
    # 1. Servidor com o tratamento; τ do envelope conforme o perfil (3.3.7 c).
    extra = []
    v = run.get("fow") or {}
    if run["treatment"] in ("fow", "fow3e"):
        extra = ["-tau-ms", str(v.get("tau_ms", PROFILES[run["profile"]]["tau_ms"]))]
    if run["treatment"] in FOW_TREATMENTS:
        margin = v.get("margin", (spec.get("_margins") or {}).get(run["profile"]))
        if margin is not None:
            extra += ["-margin", f"{margin:g}"]
    if run.get("telemetry", "full") != "full":
        extra += ["-telemetry", run["telemetry"]]
    if run.get("combat"):
        extra += ["-combat"]
    addr = server.start(rundir, trace, mapfile, run["treatment"], port, extra)
    time.sleep(0.3)
    # 2. Rede do perfil (semente da perda = semente do traço: pares FoW × global veem a mesma perda).
    if spec["network"] == "emu":
        ok, msg = net.apply(run["profile"], run["seed"], "127.0.0.1:7777", addr, rundir, spec.get("pcap", False))
        target = "127.0.0.1:7777"
    else:
        net.container = server.name
        ok, msg = net.apply(run["profile"], run["seed"], None, None, rundir)
        target = addr
    if not ok:
        server.stop()
        net.stop()
        return False, f"rede não confere: {msg}"
    # 3–4. Agentes com o traço, pela duração.
    cmd = pin("agent") + [os.path.join(BIN, "agents"), "-server", target, "-trace", trace,
           "-map", mapfile, "-log", rundir]
    if run["attack"]:
        cmd += ["-attack", run["attack"], "-attacker", "0"]
        if run.get("attack_mag") is not None:
            cmd += ["-mag", str(run["attack_mag"])]
    capture = spec.get("pcap", False) and spec["network"] == "netem"
    if capture:
        sh(["sudo", "-n", os.path.join(ROOT, "bench", "capture.sh"), "start", server.name, rundir])
    with open(os.path.join(rundir, "agents.out"), "w") as ao:
        ag = subprocess.run(cmd, stdout=ao, stderr=subprocess.STDOUT, timeout=spec["duration_s"] + 60)
    srv_ok = server.wait(30)
    if capture:
        sh(["sudo", "-n", os.path.join(ROOT, "bench", "capture.sh"), "stop", rundir])
    net.stop()
    # Perda e atraso realizados, se houver captura (netem) ou PCAP do netemu.
    if os.path.exists(os.path.join(rundir, "client.pcap")) and os.path.exists(os.path.join(rundir, "server.pcap")):
        sh([PY, "-I", os.path.join(ROOT, "analysis", "pcap_pair.py"), os.path.join(rundir, "client.pcap"),
            os.path.join(rundir, "server.pcap"), "--json", os.path.join(rundir, "network_realized.json")])
    if ag.returncode:
        server.stop()
        return False, f"agentes terminaram com código {ag.returncode}"
    if not srv_ok:
        return False, "servidor não terminou normalmente"
    # 5–6. Persistência (já em rundir) e verificação.
    return verify(rundir, run, int(spec["duration_s"] * HZ))


def resolve_margins(spec, runs):
    """θ_m por perfil da especificação (direto ou do margens.json da campanha
    M); falha antes da coleta se um perfil com FoW ficar sem margem."""
    m = spec.get("margins")
    if m is None:
        return None
    src = "especificação"
    alias = m.get("from") or {}
    if "file" in m:
        path = os.path.join(ROOT, m["file"])
        if not os.path.exists(path):
            raise SystemExit(f"margens: {m['file']} não existe (rode a campanha M e analysis/choose_margin.py antes)")
        src = m["file"]
        m = dict(json.load(open(path))["margins"])
        for p, q in alias.items():
            if q in m:
                m[p] = m[q]
        if alias:
            src += " (" + ", ".join(f"{p} = {q}" for p, q in alias.items()) + ")"
    need = {r["profile"] for r in runs if r["treatment"] in FOW_TREATMENTS and "margin" not in (r.get("fow") or {})}
    miss = sorted(p for p in need if m.get(p) is None)
    if miss:
        raise SystemExit(f"margens: sem θ_m para {', '.join(miss)} ({src})")
    return {"source": src, "margins": {p: float(m[p]) for p in sorted(need)}}


def campaign(spec_path, outdir, probe_n=200):
    spec = json.load(open(spec_path))
    os.makedirs(outdir, exist_ok=True)
    env = capture_env(spec)
    json.dump(env, open(os.path.join(outdir, "env.json"), "w"), indent=2)
    if env["deviations_from_D5"]:
        msg = "ambiente fora da D5: " + "; ".join(env["deviations_from_D5"])
        if spec["server"] == "docker" and not os.environ.get("FPSAC_ALLOW_D5_DEVIATION"):
            raise SystemExit("coleta recusada, " + msg + " (D36; ver docs/bancada/README.md, seção 2)")
        print("AVISO " + msg)
    runs = expand(spec)
    margins = resolve_margins(spec, runs)
    if margins:
        spec["_margins"] = margins["margins"]
        json.dump(margins, open(os.path.join(outdir, "margins.json"), "w"), indent=2, ensure_ascii=False)
        print("θ_m por perfil (" + margins["source"] + "): "
              + ", ".join(f"{p} {v:g}°" for p, v in margins["margins"].items()))
    json.dump(runs, open(os.path.join(outdir, "plan.json"), "w"), indent=2)
    state_path = os.path.join(outdir, "state.jsonl")
    state = load_state(state_path)
    net = Network(spec["network"])
    server = Server(spec["server"])
    # Sonda por perfil, no início do lote.
    pfile = os.path.join(outdir, "probe", "summary.json")
    if not os.path.exists(pfile):
        summary = {}
        for prof in sorted({r["profile"] for r in runs}):
            res, _ = probe_profile(spec, net, prof, probe_n, outdir)
            ok, rows = check_probe(prof, res)
            summary[prof] = {"ok": ok, "rows": rows}
            print(f"sonda {prof}: " + " | ".join(rows))
            if not ok and spec["network"] == "netem":
                raise SystemExit(f"lote inválido: a sonda de {prof} diverge mais de 10% do nominal")
        json.dump(summary, open(pfile, "w"), indent=2, ensure_ascii=False)
    maxa = spec.get("max_attempts", 2)
    done = sum(1 for r in runs if any(e["status"] == "ok" for e in state.get(r["id"], [])))
    print(f"{spec['name']}: {len(runs)} execuções de {spec['duration_s']} s ({done} já concluídas)")
    for i, run in enumerate(runs, 1):
        hist = state.get(run["id"], [])
        if any(e["status"] == "ok" for e in hist):
            continue
        if len(hist) >= maxa:
            continue
        t0 = time.time()
        try:
            ok, why = run_one(spec, outdir, run, net, server)
        except Exception as e:  # falha de bancada: registrada e repetida na retomada
            ok, why = False, f"erro: {e}"
            server.stop()
            net.stop()
        e = {"id": run["id"], "status": "ok" if ok else "excluded", "reason": why, "attempt": len(hist) + 1,
             "seconds": round(time.time() - t0, 1), "time": time.strftime("%H:%M:%S")}
        with open(state_path, "a") as f:
            f.write(json.dumps(e, ensure_ascii=False) + "\n")
        state.setdefault(run["id"], []).append(e)
        print(f"[{i}/{len(runs)}] {run['id']}: {e['status']} ({why}, {e['seconds']} s)", flush=True)
        if not ok and len(state[run["id"]]) < maxa:
            runs.append(run)  # nova tentativa no fim
    bad = [r["id"] for r in runs if not any(e["status"] == "ok" for e in state.get(r["id"], []))]
    print(f"concluídas {len(runs) - len(bad)} execuções; excluídas sem sucesso: {sorted(set(bad)) or 'nenhuma'}")
    return 0 if not bad else 1


def calibrate(spec_path, outdir, n, profiles):
    """Calibração (3.5.5): atraso de base (P0) e, por perfil, ≥ n datagramas;
    realizado a ±10% do nominal, descontando a base."""
    spec = json.load(open(spec_path))
    os.makedirs(outdir, exist_ok=True)
    net = Network(spec["network"])
    res0, _ = probe_profile(spec, net, "P0", n, outdir)
    base = (res0["Up"]["MeanMs"] + res0["Down"]["MeanMs"]) / 2
    print(f"atraso de base da bancada: {base:.3f} ms por sentido")
    report = {"base_ms": base, "n": n, "profiles": {}}
    allok = True
    for prof in profiles:
        res, _ = probe_profile(spec, net, prof, n, outdir, seed=7)
        ok, rows = check_probe(prof, res, base)
        allok &= ok
        report["profiles"][prof] = {"ok": ok, "rows": rows, "result": res}
        print(f"{prof}: " + " | ".join(rows))
    report["env"] = capture_env(spec)
    json.dump(report, open(os.path.join(outdir, "calibration.json"), "w"), indent=2, ensure_ascii=False)
    print("CALIBRAÇÃO:", "ok" if allok else "FORA DA TOLERÂNCIA (ajuste os parâmetros e repita)")
    return 0 if allok else 1


def main(argv):
    argv = load_machine(argv)
    if not argv:
        raise SystemExit(__doc__)
    cmd = argv[0]
    if cmd == "env":
        json.dump(capture_env(), open(argv[1], "w"), indent=2)
        return 0
    if cmd == "run":
        return campaign(argv[1], argv[2])
    if cmd == "calibrate":
        n, profs = 3000, ["P1", "P2a", "P2b", "P3"]
        if "--n" in argv:
            n = int(argv[argv.index("--n") + 1])
        if "--profiles" in argv:
            profs = argv[argv.index("--profiles") + 1].split(",")
        return calibrate(argv[1], argv[2], n, profs)
    raise SystemExit(__doc__)


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
