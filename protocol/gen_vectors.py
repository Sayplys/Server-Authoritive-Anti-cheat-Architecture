"""Gera os vetores de teste do protocolo v1 (ver SPEC.md).

Uso: python3 protocol/gen_vectors.py
Escreve protocol/vectors/*.bin e protocol/vectors/manifest.json.

Implementado só a partir da SPEC.md, sem código do servidor.
"""

import json
import math
import struct
from pathlib import Path

OUT = Path(__file__).resolve().parent / "vectors"

MAGIC = 0x5746
VERSION = 1
HELLO, WELCOME, CMD, SNAPSHOT, BYE = 1, 2, 3, 4, 5

POS, ROT, META, DESPAWN = 1, 2, 4, 8


def header(ptype, magic=MAGIC, version=VERSION):
    return struct.pack("<HBB", magic, version, ptype)


def hello(nonce):
    return header(HELLO) + struct.pack("<I", nonce)


def welcome(nonce, player_id, tick_hz, map_hash, server_tick):
    return header(WELCOME) + struct.pack("<IBBII", nonce, player_id, tick_hz, map_hash, server_tick)


def cmd(seq, tick, ack, m_x, m_z, yaw, pitch, buttons, ptype=CMD, magic=MAGIC, version=VERSION):
    return header(ptype, magic, version) + struct.pack("<IIIffffB", seq, tick, ack, m_x, m_z, yaw, pitch, buttons)


def entity(eid, mask, pos=None, rot=None, meta=None):
    b = struct.pack("<BB", eid, mask)
    if mask & POS:
        b += struct.pack("<hhh", *pos)
    if mask & ROT:
        b += struct.pack("<Hh", *rot)
    if mask & META:
        b += struct.pack("<BB", *meta)
    return b


def snapshot(tick, base, last_seq, self_state, entities, n=None):
    x, y, z, vy, yaw, pitch, flags = self_state
    body = struct.pack("<III", tick, base, last_seq)
    body += struct.pack("<hhhhHhB", x, y, z, vy, yaw, pitch, flags)
    body += struct.pack("<B", len(entities) if n is None else n)
    return header(SNAPSHOT) + body + b"".join(entities)


def bye(reason):
    return header(BYE) + struct.pack("<B", reason)


SELF = (1500, 0, -2500, 0, 16384, -450, 1)  # (1,5; 0; -2,5) m, yaw 90°, pitch -4,5°, no chão
E1 = entity(3, POS | ROT | META, (4000, 1500, 2000), (32768, 0), (1, 1))
E2 = entity(7, POS | ROT | META, (-8000, 0, 12000), (8192, 1000), (2, 1))


def vectors():
    v = []

    def add(name, data, direction, expect, fields=None, attack=None):
        v.append({"name": name, "data": data, "direction": direction, "expect": expect,
                  "fields": fields or {}, "attack": attack})

    # --- válidos ---
    add("hello_ok", hello(0xA1B2C3D4), "c2s", "ok", {"client_nonce": 0xA1B2C3D4})
    add("welcome_ok", welcome(0xA1B2C3D4, 5, 64, 0x0BADF00D, 1000), "s2c", "ok",
        {"client_nonce": 0xA1B2C3D4, "player_id": 5, "tick_hz": 64, "map_hash": 0x0BADF00D, "server_tick": 1000})
    add("cmd_ok", cmd(42, 1002, 1000, 0.6, -0.8, 90.0, -4.5, 0b01), "c2s", "ok",
        {"seq": 42, "tick": 1002, "ack_snapshot": 1000, "m_x": 0.6, "m_z": -0.8, "yaw": 90.0, "pitch": -4.5, "buttons": 1})
    add("cmd_m_above_1_ok", cmd(43, 1003, 1001, 10.0, 0.0, 0.0, 0.0, 0), "c2s", "ok",
        {"seq": 43, "m_x": 10.0, "note": "dentro do domínio; normalizado na simulação"}, attack="A2")
    add("cmd_pitch_above_89_ok", cmd(44, 1004, 1002, 0.0, 1.0, 359.0, 120.0, 0), "c2s", "ok",
        {"seq": 44, "pitch": 120.0, "note": "dentro do domínio; limitado a 89 na simulação"})
    add("snapshot_full_ok", snapshot(1000, 0, 41, SELF, [E1, E2]), "s2c", "ok",
        {"tick": 1000, "base_tick": 0, "last_seq": 41, "n": 2, "ids": [3, 7]})
    add("snapshot_delta_despawn_ok",
        snapshot(1001, 1000, 42, SELF, [entity(3, ROT, rot=(33000, 0)), entity(7, DESPAWN | META, meta=(2, 1))]),
        "s2c", "ok", {"tick": 1001, "base_tick": 1000, "n": 2, "ids": [3, 7], "masks": [ROT, DESPAWN | META]})
    add("snapshot_empty_ok", snapshot(1002, 1001, 43, SELF, []), "s2c", "ok", {"n": 0})
    add("bye_ok", bye(1), "c2s", "ok", {"reason": 1})

    # --- comuns ---
    add("too_short", b"\x46\x57\x01", "c2s", "LEN")
    add("bad_magic", cmd(1, 1, 0, 0, 0, 0, 0, 0, magic=0x5747), "c2s", "MAGIC")
    add("bad_version", cmd(1, 1, 0, 0, 0, 0, 0, 0, version=2), "c2s", "VERSION")
    add("unknown_type", header(0x09) + b"\x00" * 4, "c2s", "TYPE")
    add("snapshot_from_client", snapshot(1, 0, 0, SELF, []), "c2s", "TYPE")

    # --- CMD ---
    base = cmd(50, 1010, 1008, 0.0, 1.0, 10.0, 0.0, 0)
    add("cmd_short", base[:-1], "c2s", "LEN")
    add("cmd_long", base + b"\x00", "c2s", "LEN")
    add("cmd_vuln_dt", base + struct.pack("<f", 0.03125), "c2s", "LEN", attack="A1")
    add("cmd_vuln_pos", base + struct.pack("<fff", 1.0, 0.0, 50.0), "c2s", "LEN", attack="A4")
    add("cmd_nan_mx", cmd(51, 1011, 1008, math.nan, 0.0, 0.0, 0.0, 0), "c2s", "NONFINITE", attack="A7")
    add("cmd_inf_yaw", cmd(52, 1012, 1008, 0.0, 0.0, math.inf, 0.0, 0), "c2s", "NONFINITE", attack="A7")
    add("cmd_neginf_pitch", cmd(53, 1013, 1008, 0.0, 0.0, 0.0, -math.inf, 0), "c2s", "NONFINITE", attack="A7")
    add("cmd_domain_mz", cmd(54, 1014, 1008, 0.0, 1e6, 0.0, 0.0, 0), "c2s", "DOMAIN", attack="A7")
    add("cmd_domain_yaw", cmd(55, 1015, 1008, 0.0, 0.0, 4000.0, 0.0, 0), "c2s", "DOMAIN", attack="A7")
    add("cmd_reserved_buttons", cmd(56, 1016, 1008, 0.0, 0.0, 0.0, 0.0, 0b100), "c2s", "RESERVED")

    # --- SNAPSHOT ---
    full = snapshot(1000, 0, 41, SELF, [E1, E2])
    add("snapshot_truncated", full[:-1], "s2c", "LEN")
    add("snapshot_extra_byte", full + b"\x00", "s2c", "LEN")
    add("snapshot_n_says_3", snapshot(1000, 0, 41, SELF, [E1, E2], n=3), "s2c", "LEN")
    add("snapshot_n_above_31", snapshot(1000, 0, 41, SELF, [], n=32), "s2c", "DOMAIN")
    add("snapshot_ids_not_increasing", snapshot(1000, 0, 41, SELF, [E2, E1]), "s2c", "ORDER")
    add("snapshot_ids_repeated", snapshot(1000, 0, 41, SELF, [E1, E1]), "s2c", "ORDER")
    add("snapshot_mask_reserved", snapshot(1000, 0, 41, SELF, [entity(3, 0x10)]), "s2c", "RESERVED")
    add("snapshot_despawn_with_pos", snapshot(1000, 0, 41, SELF, [entity(3, DESPAWN | POS, pos=(0, 0, 0))]),
        "s2c", "RESERVED")
    add("snapshot_self_flags_reserved", snapshot(1000, 0, 41, SELF[:6] + (0b10,), []), "s2c", "RESERVED")
    return v


def main():
    OUT.mkdir(parents=True, exist_ok=True)
    for old in OUT.glob("*.bin"):
        old.unlink()
    manifest = []
    for vec in vectors():
        path = OUT / f"{vec['name']}.bin"
        path.write_bytes(vec["data"])
        manifest.append({
            "file": path.name,
            "direction": vec["direction"],
            "size": len(vec["data"]),
            "expect": vec["expect"],
            "attack": vec["attack"],
            "fields": vec["fields"],
        })
    (OUT / "manifest.json").write_text(json.dumps({"protocol_version": VERSION, "vectors": manifest}, indent=2) + "\n")
    print(f"{len(manifest)} vetores em {OUT}")


if __name__ == "__main__":
    main()
