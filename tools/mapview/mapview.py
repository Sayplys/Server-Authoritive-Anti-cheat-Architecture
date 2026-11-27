"""Desenha a vista de cima de um mapa (maps/*.json) em SVG.

Uso: python3 tools/mapview/mapview.py maps/arena.json saida.svg

Só biblioteca padrão. Cores por tag; altura escrita em cada caixa elevada.
"""

import json
import sys

COLORS = {
    "wall": "#5b6270",
    "cover": "#c08a3e",
    "block": "#7fa8d1",
    "platform": "#3f7cbf",
    "walkway": "#9b6cc4",
}
SCALE = 16  # px por metro


def main(src, dst):
    m = json.load(open(src))
    xs = [v for b in m["boxes"] for v in (b["min"][0], b["max"][0])]
    zs = [v for b in m["boxes"] for v in (b["min"][2], b["max"][2])]
    x0, x1, z0, z1 = min(xs), max(xs), min(zs), max(zs)
    w, h = (x1 - x0) * SCALE, (z1 - z0) * SCALE
    px = lambda x: (x - x0) * SCALE
    pz = lambda z: (z1 - z) * SCALE  # +Z para cima na figura
    out = [f'<svg xmlns="http://www.w3.org/2000/svg" width="{w + 220:.0f}" height="{h:.0f}" '
           f'font-family="sans-serif" font-size="11">',
           f'<rect width="{w:.0f}" height="{h:.0f}" fill="#eef0f3"/>']
    order = ["wall", "cover", "platform", "block", "walkway"]
    for tag in order:
        for b in m["boxes"]:
            if b["tag"] != tag:
                continue
            (bx0, by0, bz0), (bx1, by1, bz1) = b["min"], b["max"]
            op = "0.75" if tag == "walkway" else "1"
            out.append(f'<rect x="{px(bx0):.1f}" y="{pz(bz1):.1f}" width="{(bx1 - bx0) * SCALE:.1f}" '
                       f'height="{(bz1 - bz0) * SCALE:.1f}" fill="{COLORS[tag]}" fill-opacity="{op}" '
                       f'stroke="#222" stroke-width="0.5"/>')
            if tag != "wall" and (bx1 - bx0) * SCALE > 22:
                label = f'{by1:g}' if tag != "walkway" else f'{by0:g}–{by1:g}'
                out.append(f'<text x="{px((bx0 + bx1) / 2):.1f}" y="{pz((bz0 + bz1) / 2) + 4:.1f}" '
                           f'text-anchor="middle" fill="#111">{label}</text>')
    for i, s in enumerate(m["spawns"]):
        c = "#d0473b" if s["team"] == 0 else "#2f9e57"
        out.append(f'<circle cx="{px(s["pos"][0]):.1f}" cy="{pz(s["pos"][2]):.1f}" r="{0.4 * SCALE:.1f}" '
                   f'fill="{c}" stroke="#111" stroke-width="0.5"/>')
    ly = 20
    for tag in order:
        out.append(f'<rect x="{w + 16:.0f}" y="{ly - 10}" width="14" height="14" fill="{COLORS[tag]}" stroke="#222"/>'
                   f'<text x="{w + 36:.0f}" y="{ly + 1}">{tag}</text>')
        ly += 22
    for team, c in ((0, "#d0473b"), (1, "#2f9e57")):
        out.append(f'<circle cx="{w + 23:.0f}" cy="{ly - 3}" r="6" fill="{c}"/>'
                   f'<text x="{w + 36:.0f}" y="{ly + 1}">início time {team}</text>')
        ly += 22
    out.append(f'<text x="{w + 16:.0f}" y="{ly + 10}">{m["name"]}: {w / SCALE:.0f} × {h / SCALE:.0f} m</text>')
    out.append(f'<text x="{w + 16:.0f}" y="{ly + 28}">números = altura (m)</text>')
    out.append("</svg>")
    open(dst, "w").write("\n".join(out))


if __name__ == "__main__":
    main(sys.argv[1], sys.argv[2])
