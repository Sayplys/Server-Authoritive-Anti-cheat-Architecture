"""Gera um replay em HTML (vista de cima) de uma execução do servidor.

Uso: python3 -I tools/replay/replay.py <pasta da execução> <mapa.json> [saida.html]

Lê o log autoritativo (server.log.bin, protocol/LOGS.md, tipo 1) e o mapa,
e escreve uma página única, sem dependências, com:
- caixas do mapa coloridas por tipo e com a altura;
- cada jogador como um círculo (vermelho = time 0, verde = time 1), com a
  direção do olhar, um rastro curto e o tom indicando a altura;
- destaque quando o jogador dispara, salta ou recebe Comando Nulo;
- controles de reprodução, velocidade, tick e rodada.

As posições são as do servidor (autoritativas), a 32 quadros por segundo de
jogo (um a cada 2 ticks), em centímetros.
"""

import json
import math
import struct
import sys

STRIDE = 2  # ticks por quadro


def read_ticks(path):
    b = open(path, "rb").read()
    assert b[:4] == b"FWLG", "não é um log FWLG"
    off = 8
    frames = {}
    players = set()
    while off + 3 <= len(b):
        kind, n = b[off], struct.unpack_from("<H", b, off + 1)[0]
        body = b[off + 3: off + 3 + n]
        off += 3 + n
        if kind != 1:
            continue
        tick, player, flags, seq = struct.unpack_from("<IBHI", body, 0)
        if tick % STRIDE:
            continue
        buttons = body[27]
        x, y, z = struct.unpack_from("<ddd", body, 28)
        yaw = struct.unpack_from("<d", body, 60)[0]
        rnd = struct.unpack_from("<H", body, 76)[0]
        # bits: 1 = disparo, 2 = saltou, 4 = Comando Nulo
        if not all(math.isfinite(v) for v in (x, y, z, yaw)):
            continue  # estado não finito (controle de A7): fica fora do quadro
        ev = (1 if buttons & 2 else 0) | (2 if flags & (1 << 7) else 0) | (4 if flags & 1 else 0)
        frames.setdefault(tick, {})[player] = [round(x * 100), round(y * 100), round(z * 100), round(yaw), ev, rnd]
        players.add(player)
    return frames, sorted(players)


PAGE = r"""<!doctype html>
<html lang="pt-BR"><head><meta charset="utf-8"><title>Replay</title>
<style>
:root{--bg:#f4f5f7;--fg:#1d2330;--muted:#5b6270;--panel:#fff;--line:#d5d9e0}
@media (prefers-color-scheme: dark){:root{--bg:#14171d;--fg:#e6e9ef;--muted:#9aa3b2;--panel:#1d2129;--line:#2f3541}}
body{margin:0;background:var(--bg);color:var(--fg);font:14px system-ui,sans-serif}
header{display:flex;flex-wrap:wrap;gap:12px;align-items:center;padding:10px 16px;background:var(--panel);border-bottom:1px solid var(--line)}
header b{font-size:15px}
button,select{font:inherit;padding:4px 10px;border:1px solid var(--line);border-radius:6px;background:var(--bg);color:var(--fg);cursor:pointer}
input[type=range]{flex:1;min-width:200px}
#info{color:var(--muted);font-variant-numeric:tabular-nums}
main{display:flex;justify-content:center;padding:12px}
canvas{background:var(--panel);border:1px solid var(--line);border-radius:8px;max-width:100%;height:auto}
.legend{display:flex;flex-wrap:wrap;gap:14px;padding:0 16px 14px;color:var(--muted);font-size:13px}
.sw{display:inline-block;width:12px;height:12px;border-radius:3px;margin-right:5px;vertical-align:-1px}
</style></head><body>
<header><b>__TITLE__</b>
<button id="play">▶ Reproduzir</button>
<select id="speed"><option value="0.25">0,25×</option><option value="0.5">0,5×</option><option value="1" selected>1×</option><option value="2">2×</option><option value="4">4×</option></select>
<label><input type="checkbox" id="trail" checked> rastro</label>
<input type="range" id="seek" min="0" value="0">
<span id="info"></span></header>
<main><canvas id="c"></canvas></main>
<div class="legend">
<span><i class="sw" style="background:#d0473b"></i>time 0</span>
<span><i class="sw" style="background:#2f9e57"></i>time 1</span>
<span>tom mais claro = mais alto (0 → 3 m)</span>
<span>anel amarelo = disparando</span><span>anel azul = saltou</span><span>× cinza = Comando Nulo</span>
<span>traço = direção do olhar</span>
<span><i class="sw" style="background:#5b6270"></i>parede</span><span><i class="sw" style="background:#c08a3e"></i>cobertura</span>
<span><i class="sw" style="background:#3f7cbf"></i>plataforma</span><span><i class="sw" style="background:#7fa8d1"></i>bloco</span><span><i class="sw" style="background:#9b6cc4"></i>passarela</span>
</div>
<script>
const MAP = __MAP__, D = __DATA__;
const COLORS = {wall:"#5b6270",cover:"#c08a3e",platform:"#3f7cbf",block:"#7fa8d1",walkway:"#9b6cc4"};
const ORDER = ["wall","cover","platform","block","walkway"];
const c = document.getElementById("c"), g = c.getContext("2d");
let x0=Infinity,x1=-Infinity,z0=Infinity,z1=-Infinity;
for (const b of MAP.boxes){x0=Math.min(x0,b.min[0]);x1=Math.max(x1,b.max[0]);z0=Math.min(z0,b.min[2]);z1=Math.max(z1,b.max[2]);}
const S = 18, dpr = window.devicePixelRatio||1;
c.width=(x1-x0)*S*dpr; c.height=(z1-z0)*S*dpr; c.style.width=(x1-x0)*S+"px";
g.scale(dpr,dpr);
const px=x=>(x-x0)*S, pz=z=>(z1-z)*S;
const seek=document.getElementById("seek"), info=document.getElementById("info");
seek.max = D.frames.length-1;
const base = document.createElement("canvas"); base.width=c.width; base.height=c.height;
const bg = base.getContext("2d"); bg.scale(dpr,dpr);
bg.fillStyle = getComputedStyle(document.body).getPropertyValue("--panel"); bg.fillRect(0,0,c.width,c.height);
for (const t of ORDER) for (const b of MAP.boxes) if (b.tag===t){
  bg.globalAlpha = t==="walkway"?0.7:1; bg.fillStyle=COLORS[t];
  bg.fillRect(px(b.min[0]),pz(b.max[2]),(b.max[0]-b.min[0])*S,(b.max[2]-b.min[2])*S);
  bg.globalAlpha=1;
  if (t!=="wall" && (b.max[0]-b.min[0])*S>24){bg.fillStyle="#111";bg.font="11px system-ui";bg.textAlign="center";
    bg.fillText(t==="walkway"?b.min[1]+"–"+b.max[1]:String(b.max[1]),px((b.min[0]+b.max[0])/2),pz((b.min[2]+b.max[2])/2)+4);}
}
function shade(team,y){const t=Math.max(0,Math.min(1,y/300));
  const a=team?[47,158,87]:[208,71,59];return `rgb(${a.map(v=>Math.round(v+(255-v)*t*0.55)).join(",")})`;}
function draw(i){
  g.drawImage(base,0,0,c.width/dpr,c.height/dpr);
  const f=D.frames[i];
  if (document.getElementById("trail").checked){
    for (const p of D.players){g.beginPath();let first=true;
      for (let k=Math.max(0,i-48);k<=i;k++){const s=D.frames[k].p[p];if(!s){first=true;continue;}
        const X=px(s[0]/100),Z=pz(s[2]/100);if(first){g.moveTo(X,Z);first=false;}else g.lineTo(X,Z);}
      g.strokeStyle=p%2?"rgba(47,158,87,.45)":"rgba(208,71,59,.45)";g.lineWidth=1.5;g.stroke();}
  }
  for (const p of D.players){const s=f.p[p]; if(!s) continue;
    const X=px(s[0]/100),Z=pz(s[2]/100),r=0.4*S,yaw=s[3]*Math.PI/180;
    g.beginPath();g.moveTo(X,Z);g.lineTo(X+Math.sin(yaw)*r*2.6,Z-Math.cos(yaw)*r*2.6);g.strokeStyle="#111";g.lineWidth=1.5;g.stroke();
    g.beginPath();g.arc(X,Z,r,0,7);g.fillStyle=shade(p%2,s[1]);g.fill();g.strokeStyle="#111";g.lineWidth=1;g.stroke();
    if(s[4]&1){g.beginPath();g.arc(X,Z,r+3,0,7);g.strokeStyle="#f2c230";g.lineWidth=2.5;g.stroke();}
    if(s[4]&2){g.beginPath();g.arc(X,Z,r+6,0,7);g.strokeStyle="#3d8bfd";g.lineWidth=2;g.stroke();}
    if(s[4]&4){g.strokeStyle="#888";g.lineWidth=2;g.beginPath();g.moveTo(X-r,Z-r);g.lineTo(X+r,Z+r);g.moveTo(X+r,Z-r);g.lineTo(X-r,Z+r);g.stroke();}
    g.fillStyle="#fff";g.font="bold 9px system-ui";g.textAlign="center";g.fillText(p,X,Z+3);
  }
  const t=f.t, secs=(t/64).toFixed(1);
  info.textContent=`tick ${t} · ${secs} s · rodada ${f.r} · ${Object.keys(f.p).length} jogadores`;
  seek.value=i;
}
let i=0, playing=false, last=0, acc=0;
function loop(ts){ if(!playing){last=0;return;} if(last){acc+=(ts-last)/1000*64/D.stride*+document.getElementById("speed").value;}
  last=ts; const n=Math.floor(acc); if(n>0){acc-=n;i=Math.min(D.frames.length-1,i+n);draw(i);if(i===D.frames.length-1){toggle();}}
  requestAnimationFrame(loop);}
function toggle(){playing=!playing;document.getElementById("play").textContent=playing?"⏸ Pausar":"▶ Reproduzir";if(playing)requestAnimationFrame(loop);}
document.getElementById("play").onclick=toggle;
seek.oninput=()=>{i=+seek.value;draw(i);};
document.getElementById("trail").onchange=()=>draw(i);
document.addEventListener("keydown",e=>{if(e.code==="Space"){e.preventDefault();toggle();}
  if(e.code==="ArrowRight"){i=Math.min(D.frames.length-1,i+32);draw(i);} if(e.code==="ArrowLeft"){i=Math.max(0,i-32);draw(i);}});
{const m=location.hash.match(/f=(\d+)/); if(m) i=Math.min(D.frames.length-1,+m[1]);}
draw(i);
</script></body></html>
"""


def main(run_dir, map_path, out=None):
    out = out or run_dir.rstrip("/") + "/replay.html"
    frames, players = read_ticks(run_dir + "/server.log.bin")
    m = json.load(open(map_path))
    data = {"stride": STRIDE, "players": players,
            "frames": [{"t": t, "r": next(iter(frames[t].values()))[5], "p": {str(k): v[:5] for k, v in frames[t].items()}}
                       for t in sorted(frames)]}
    page = (PAGE.replace("__TITLE__", f"Replay · {m['name']} · {len(players)} jogadores")
                .replace("__MAP__", json.dumps({"boxes": m["boxes"]}, separators=(",", ":")))
                .replace("__DATA__", json.dumps(data, separators=(",", ":"))))
    open(out, "w").write(page)
    print(f"{out}: {len(data['frames'])} quadros, {len(players)} jogadores, {len(page) / 1e6:.1f} MB")


if __name__ == "__main__":
    main(*sys.argv[1:4])
