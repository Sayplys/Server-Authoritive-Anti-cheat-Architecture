// Testes do cliente fora do Unity.
//
//   run.sh test <raiz do repositório>          vetores, mapa, simulação × traço
//   run.sh views <send.log.bin> <jogadores>    máscaras espaciais reconstruídas (para comparar com o oráculo)
//   run.sh agent <servidor> <mapa> <traço> <agente> <pasta de log>
//                                              cliente headless (NetClient) como um dos agentes
using System;
using System.Buffers.Binary;
using System.Collections.Generic;
using System.IO;
using System.Linq;
using System.Text.Json;
using System.Threading;
using Fpsac.Client;
using Fpsac.Shared;

namespace Fpsac.Tests
{
    static class Program
    {
        static int fails;

        static void Check(bool ok, string what)
        {
            Console.WriteLine((ok ? "ok    " : "FALHA ") + what);
            if (!ok) fails++;
        }

        static int Main(string[] args)
        {
            if (args.Length == 0) { Console.Error.WriteLine("uso: test <raiz> | views <send.log.bin> <n> | agent ..."); return 2; }
            switch (args[0])
            {
                case "test": return Test(args[1]);
                case "views": return Views(args[1], int.Parse(args[2]));
                case "agent": return Agent(args[1], args[2], args[3], int.Parse(args[4]), args[5]);
            }
            return 2;
        }

        // ------------------------------------------------------------ testes

        static int Test(string root)
        {
            Vectors(Path.Combine(root, "protocol", "vectors"));
            var map = MapData.Parse(File.ReadAllBytes(Path.Combine(root, "maps", "arena.json")));
            Check(map.Hash == 0x523b6665, $"hash do mapa arena: {map.Hash:x8} (esperado 523b6665)");
            var flat = MapData.Parse(File.ReadAllBytes(Path.Combine(root, "maps", "arena_flat.json")));
            Check(flat.Hash == 0x94a16aa3, $"hash do mapa plano: {flat.Hash:x8} (esperado 94a16aa3)");
            foreach (var t in new[] { "n2_s1", "n8_s3", "n16_s1" })
            {
                var path = Path.Combine(root, "traces", "arena", t + ".trace");
                if (File.Exists(path)) SimVsTrace(map, path);
                else Console.WriteLine($"      (sem {path}; rode make traces)");
            }
            Console.WriteLine(fails == 0 ? "TESTES: ok" : $"TESTES: {fails} falhas");
            return fails == 0 ? 0 : 1;
        }

        static void Vectors(string dir)
        {
            using var doc = JsonDocument.Parse(File.ReadAllText(Path.Combine(dir, "manifest.json")));
            int n = 0, bad = 0;
            var snap = new Snapshot();
            foreach (var v in doc.RootElement.GetProperty("vectors").EnumerateArray())
            {
                n++;
                string file = v.GetProperty("file").GetString();
                string expect = v.GetProperty("expect").GetString();
                var dirn = v.GetProperty("direction").GetString() == "c2s" ? Direction.ClientToServer : Direction.ServerToClient;
                var b = File.ReadAllBytes(Path.Combine(dir, file));
                string got = "ok";
                try
                {
                    var t = Proto.PeekType(b, dirn);
                    switch (t)
                    {
                        case PacketType.Hello: Proto.DecodeHello(b); break;
                        case PacketType.Welcome: Proto.DecodeWelcome(b); break;
                        case PacketType.Cmd: Proto.DecodeCmd(b); break;
                        case PacketType.Snapshot: Proto.DecodeSnapshot(b, snap); break;
                        case PacketType.Bye: Proto.DecodeBye(b, dirn); break;
                    }
                }
                catch (ProtoException e) { got = e.Code.ToString().ToUpperInvariant(); }
                bool ok = string.Equals(got, expect, StringComparison.OrdinalIgnoreCase);
                if (ok && expect == "ok" && v.TryGetProperty("fields", out var f))
                    ok = FieldsMatch(b, dirn, f, snap);
                if (!ok) { bad++; Console.WriteLine($"      vetor {file}: {got}, esperado {expect}"); }
            }
            Check(bad == 0, $"vetores do protocolo: {n - bad} de {n}");
        }

        /// <summary>Confere todos os campos que o manifesto lista para o vetor.</summary>
        static bool FieldsMatch(byte[] b, Direction dirn, JsonElement f, Snapshot snap)
        {
            var got = new Dictionary<string, double>();
            int[] ids = null, masks = null;
            switch ((PacketType)b[3])
            {
                case PacketType.Hello: got["client_nonce"] = Proto.DecodeHello(b); break;
                case PacketType.Welcome:
                    var w = Proto.DecodeWelcome(b);
                    got["client_nonce"] = w.ClientNonce; got["player_id"] = w.PlayerId; got["tick_hz"] = w.TickHz;
                    got["map_hash"] = w.MapHash; got["server_tick"] = w.ServerTick;
                    break;
                case PacketType.Cmd:
                    var c = Proto.DecodeCmd(b);
                    got["seq"] = c.Seq; got["tick"] = c.Tick; got["ack_snapshot"] = c.AckSnapshot;
                    got["m_x"] = c.MX; got["m_z"] = c.MZ; got["yaw"] = c.Yaw; got["pitch"] = c.Pitch; got["buttons"] = c.Buttons;
                    break;
                case PacketType.Snapshot:
                    Proto.DecodeSnapshot(b, snap);
                    got["tick"] = snap.Tick; got["base_tick"] = snap.BaseTick; got["last_seq"] = snap.LastSeq; got["n"] = snap.Entities.Count;
                    ids = snap.Entities.Select(e => (int)e.Id).ToArray();
                    masks = snap.Entities.Select(e => (int)e.Mask).ToArray();
                    break;
                case PacketType.Bye: got["reason"] = Proto.DecodeBye(b, dirn); break;
            }
            foreach (var p in f.EnumerateObject())
            {
                if (p.Name == "note") continue;
                if (p.Name == "ids") { if (!p.Value.EnumerateArray().Select(x => x.GetInt32()).SequenceEqual(ids)) return false; continue; }
                if (p.Name == "masks") { if (!p.Value.EnumerateArray().Select(x => x.GetInt32()).SequenceEqual(masks)) return false; continue; }
                if (!got.TryGetValue(p.Name, out double v)) { Console.WriteLine("      campo sem decodificação: " + p.Name); return false; }
                // Floats do protocolo são float32: compara depois de arredondar o esperado.
                double want = p.Value.GetDouble();
                if ((float)want != (float)v && want != v) { Console.WriteLine($"      campo {p.Name}: {v}, esperado {want}"); return false; }
            }
            return true;
        }

        /// <summary>Reproduz os comandos de cada agente na simulação C# e compara
        /// com a posição esperada do traço (gerada pela simulação Go).</summary>
        static void SimVsTrace(MapData map, string path)
        {
            var tr = new TraceFile(File.ReadAllBytes(path));
            var g = map.Geom();
            var pp = SimParams.Default;
            double worst = 0;
            int steps = 0;
            for (int a = 0; a < tr.Agents; a++)
            {
                var pl = new PlayerState();
                for (int t = 1; t <= tr.Ticks; t++)
                {
                    if (tr.RoundStart(t))
                    {
                        var sp = tr.Spawn(tr.RoundOf(t), a);
                        pl = new PlayerState { Pos = new Vec3d(sp.X, sp.Y, sp.Z), Yaw = sp.Yaw, Grounded = true };
                    }
                    var c = tr.Cmd(t, a);
                    Sim.Step(pp, g, ref pl, new SimInput { MX = c.MX, MZ = c.MZ, Yaw = c.Yaw, Pitch = c.Pitch, Jump = (c.Buttons & 1) != 0 });
                    double d = Math.Sqrt(Sq(pl.Pos.X - c.ExpX) + Sq(pl.Pos.Y - c.ExpY) + Sq(pl.Pos.Z - c.ExpZ));
                    if (d > worst) worst = d;
                    steps++;
                }
            }
            // A posição esperada é float32: até ~2e-6 m de arredondamento a 30 m.
            Check(worst < 1e-5, $"simulação C# × traço {Path.GetFileName(path)}: {steps} passos, divergência máxima {worst:e2} m");
        }

        static double Sq(double x) => x * x;

        // ------------------------------------------------------------ visões

        /// <summary>Reconstrói a visão de cada cliente a partir do log de envio do
        /// servidor e imprime um resumo (contagem de bits espaciais por tick),
        /// para comparar com a reconstrução independente do oráculo Python.</summary>
        static int Views(string sendLog, int players)
        {
            var b = File.ReadAllBytes(sendLog);
            var rings = new ViewRing[players];
            for (int i = 0; i < players; i++) rings[i] = new ViewRing();
            var snap = new Snapshot();
            long spatialBits = 0, snaps = 0, errors = 0;
            ulong digest = 1469598103934665603UL;
            for (int off = 8; off + 3 <= b.Length;)
            {
                int kind = b[off], n = BinaryPrimitives.ReadUInt16LittleEndian(b.AsSpan(off + 1));
                var body = b.AsSpan(off + 3, n);
                off += 3 + n;
                if (kind != 5) continue;
                int player = body[4];
                var dg = body.Slice(13);
                if (dg.Length < 4 || dg[3] != 4) continue;
                try { Proto.DecodeSnapshot(dg, snap); } catch (ProtoException) { errors++; continue; }
                var baseV = snap.BaseTick != 0 ? rings[player].Get(snap.BaseTick) : null;
                var v = rings[player].Slot(snap.Tick);
                if (!v.Apply(baseV, snap)) { errors++; v.Tick = 0; continue; }
                uint mask = 0;
                for (int id = 0; id < View.MaxIds; id++) if (v.Ents[id].Spatial) { mask |= 1u << id; spatialBits++; }
                digest = (digest ^ ((ulong)snap.Tick << 40 ^ (ulong)player << 32 ^ mask)) * 1099511628211UL;
                snaps++;
            }
            Console.WriteLine($"snapshots {snaps}, bits espaciais {spatialBits}, erros {errors}, resumo {digest:x16}");
            return errors == 0 ? 0 : 1;
        }

        // ------------------------------------------------------------ agente

        static int Agent(string server, string mapPath, string tracePath, int agent, string logDir)
        {
            var cfg = new ClientConfig
            {
                Server = server,
                Map = MapData.Parse(File.ReadAllBytes(mapPath)),
                Trace = new TraceFile(File.ReadAllBytes(tracePath)),
                TraceAgent = agent,
                LogDir = logDir,
                Nonce = 0xC11E0000 | (uint)agent,
            };
            using var c = new NetClient(cfg);
            c.Join();
            Console.WriteLine($"cliente C#: id {c.PlayerId}; esperando o início");
            while (!c.Started) Thread.Sleep(5);
            var remote = new List<RemoteEntity>();
            long seconds = cfg.Trace.Ticks / 64 + 1;
            int frames = 0, maxVisible = 0;
            var until = DateTime.UtcNow.AddSeconds(seconds + 0.5);
            while (DateTime.UtcNow < until)
            {
                c.Predict(out _);
                c.Remote(remote);
                maxVisible = Math.Max(maxVisible, remote.Count(r => r.Visible));
                frames++;
                Thread.Sleep(7); // ~144 quadros por segundo
            }
            Console.WriteLine($"cliente C#: {frames} quadros simulados, até {maxVisible} entidades visíveis num quadro");
            return 0;
        }
    }
}
