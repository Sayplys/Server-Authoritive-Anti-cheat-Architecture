// Cliente de rede do jogo, em C# puro (sem UnityEngine), para que a lógica
// seja testada fora do Unity (client/Tests). O MonoBehaviour FpsacClient só o
// alimenta com entrada e lê dele o que desenhar.
//
// - Sessão UDP: HELLO até o WELCOME, conferindo o hash do mapa.
// - Envio a 64 Hz numa thread própria, com espera ativa no último 1,5 ms
//   (como os agentes e o servidor, D12): em replay, os comandos do traço do
//   agente; ao vivo, a última entrada amostrada.
// - Recepção: reconstrução do delta (ViewRing) e confirmação (ack_snapshot).
// - Predição e reconciliação (Gambetta, partes II; Liu et al., 2022, 4.2.1):
//   estado autoritativo do snapshot mais os comandos ainda não confirmados.
// - Interpolação das entidades remotas com 2 ticks de atraso (3.3.4) e
//   remoção imediata quando a entidade deixa de ter estado espacial.
// - Logs no formato dos agentes (protocol/LOGS.md, tipos 10, 11 e 12).
using System;
using System.Collections.Generic;
using System.Diagnostics;
using System.IO;
using System.Net;
using System.Net.Sockets;
using System.Threading;
using Fpsac.Shared;

namespace Fpsac.Client
{
    public sealed class ClientConfig
    {
        public string Server = "127.0.0.1:7777";
        public uint Nonce = 0xC11E0000;
        public MapData Map;
        public TraceFile Trace;     // não nulo = modo replay
        public int TraceAgent;      // agente do traço reproduzido (= id esperado)
        public string LogDir;       // nulo = sem log
        public double InterpTicks = 2;
    }

    /// <summary>Entrada amostrada pelo jogo (modo ao vivo).</summary>
    public struct InputSample
    {
        public float MX, MZ, Yaw, Pitch;
        public byte Buttons;
        public double SampledAt; // Time.realtimeSinceStartupAsDouble
    }

    /// <summary>Uma entidade remota pronta para desenhar.</summary>
    public struct RemoteEntity
    {
        public int Id;
        public byte Team;
        public bool Visible;
        public Vec3d Pos;
        public double Yaw, Pitch;
    }

    public sealed class NetClient : IDisposable
    {
        public readonly ClientConfig Cfg;
        public readonly SimParams Pp = SimParams.Default;
        public int PlayerId { get; private set; } = -1;
        public bool Started => startTicks != 0;
        /// <summary>Replay: todos os comandos do traço foram enviados.</summary>
        public bool Finished { get; private set; }
        public string Error { get; private set; }

        readonly GeomMap geom;
        readonly UdpClient udp;
        readonly Stopwatch clock = Stopwatch.StartNew();
        readonly ViewRing ring = new ViewRing();
        readonly Snapshot snap = new Snapshot();
        readonly BinLog log;
        Thread rx, tx;
        volatile bool stop;

        // Estado compartilhado entre as threads de rede e a de render.
        readonly object mu = new object();
        long startTicks;               // instante (Stopwatch) do primeiro snapshot
        uint ackSnap, lastSeq, sentMax;
        SelfState lastSelf;
        bool haveSelf;
        readonly Cmd[] sent = new Cmd[256]; // por seq % 256
        readonly double[] inputAt = new double[256];
        InputSample live;
        bool haveLive;

        // Histórico para interpolação: (tick, visão) dos últimos snapshots.
        readonly View[] hist = new View[8];
        readonly uint[] histTick = new uint[8];
        int histN;
        uint lastSnapTick;
        long lastSnapAt;

        public NetClient(ClientConfig cfg)
        {
            Cfg = cfg;
            geom = cfg.Map.Geom();
            for (int i = 0; i < hist.Length; i++) hist[i] = new View();
            var parts = cfg.Server.Split(':');
            udp = new UdpClient();
            udp.Client.ReceiveBufferSize = 1 << 20;
            udp.Connect(parts[0], int.Parse(parts[1]));
            if (cfg.LogDir != null)
            {
                Directory.CreateDirectory(cfg.LogDir);
                log = new BinLog(Path.Combine(cfg.LogDir, "unity.log.bin"));
            }
        }

        public long NowNs => (long)(clock.ElapsedTicks * (1e9 / Stopwatch.Frequency));

        /// <summary>Entra na partida (bloqueia até o WELCOME, até ~5 s).</summary>
        public void Join()
        {
            var buf = new byte[Proto.HelloSize];
            Proto.EncodeHello(buf, Cfg.Nonce);
            udp.Client.ReceiveTimeout = 50;
            var from = new IPEndPoint(IPAddress.Any, 0);
            for (int i = 0; i < 100; i++)
            {
                udp.Send(buf, buf.Length);
                try
                {
                    var r = udp.Receive(ref from);
                    var w = Proto.DecodeWelcome(r);
                    if (w.ClientNonce != Cfg.Nonce) continue;
                    if (w.MapHash != Cfg.Map.Hash)
                        throw new InvalidOperationException($"servidor com o mapa {w.MapHash:x8}, cliente com {Cfg.Map.Hash:x8}");
                    if (Cfg.Trace != null && w.PlayerId != Cfg.TraceAgent)
                        throw new InvalidOperationException($"recebeu o id {w.PlayerId}, o traço espera {Cfg.TraceAgent}");
                    PlayerId = w.PlayerId;
                    udp.Client.ReceiveTimeout = 0;
                    rx = new Thread(ReadLoop) { IsBackground = true, Name = "fpsac-rx" };
                    tx = new Thread(SendLoop) { IsBackground = true, Name = "fpsac-tx" };
                    rx.Start(); tx.Start();
                    return;
                }
                catch (SocketException) { }
                catch (ProtoException) { }
            }
            throw new TimeoutException("sem WELCOME do servidor");
        }

        public void SetLiveInput(in InputSample s)
        {
            lock (mu) { live = s; haveLive = true; }
        }

        void ReadLoop()
        {
            var from = new IPEndPoint(IPAddress.Any, 0);
            while (!stop)
            {
                byte[] data;
                try { data = udp.Receive(ref from); }
                catch (SocketException) { if (stop) return; continue; }
                catch (ObjectDisposedException) { return; }
                long recv = NowNs;
                try { Proto.DecodeSnapshot(data, snap); }
                catch (ProtoException) { continue; }
                View baseView = snap.BaseTick != 0 ? ring.Get(snap.BaseTick) : null;
                var v = ring.Slot(snap.Tick);
                if (!v.Apply(baseView, snap)) { v.Tick = 0; continue; }
                lock (mu)
                {
                    if (startTicks == 0) startTicks = clock.ElapsedTicks;
                    if (snap.Tick > ackSnap) ackSnap = snap.Tick;
                    if (snap.Tick >= lastSnapTick)
                    {
                        lastSnapTick = snap.Tick; lastSnapAt = recv;
                        lastSelf = snap.Self; haveSelf = true;
                        int k = histN % hist.Length;
                        hist[k].CopyFrom(v); histTick[k] = snap.Tick; histN++;
                    }
                    // C5: primeira confirmação de cada seq.
                    for (uint s = lastSeq + 1; s <= snap.LastSeq && s <= sentMax; s++)
                        log?.Ack((byte)PlayerId, s, sentNs[s % 256], recv);
                    if (snap.LastSeq > lastSeq) lastSeq = snap.LastSeq;
                }
                var pred = Predict(out _);
                log?.Arrival((byte)PlayerId, recv, snap.Tick, snap.LastSeq, (ushort)data.Length, pred,
                    Proto.DequantPos(snap.Self.X), Proto.DequantPos(snap.Self.Y), Proto.DequantPos(snap.Self.Z));
            }
        }

        readonly long[] sentNs = new long[256];

        void SendLoop()
        {
            while (!stop && startTicks == 0) Thread.Sleep(1);
            long period = 1_000_000_000L / Pp.TickHz;
            long baseNs = NowNs;
            var pkt = new byte[Proto.CmdSize];
            uint ticks = Cfg.Trace != null ? (uint)Cfg.Trace.Ticks : uint.MaxValue;
            for (uint t = 1; !stop && t <= ticks; t++)
            {
                long sched = baseNs + (long)(t - 1) * period;
                WaitUntil(sched);
                long start = NowNs;
                Cmd c;
                double inAt;
                lock (mu)
                {
                    if (Cfg.Trace != null)
                    {
                        var tc = Cfg.Trace.Cmd((int)t, Cfg.TraceAgent);
                        c = new Cmd { MX = tc.MX, MZ = tc.MZ, Yaw = tc.Yaw, Pitch = tc.Pitch, Buttons = tc.Buttons };
                        inAt = double.NaN; // em replay, a entrada é o próprio envio
                    }
                    else
                    {
                        // Sem entrada ainda: comando neutro (parado, olhando para +Z).
                        c = haveLive ? new Cmd { MX = live.MX, MZ = live.MZ, Yaw = live.Yaw, Pitch = live.Pitch, Buttons = live.Buttons } : default;
                        inAt = haveLive ? live.SampledAt : double.NaN;
                    }
                    c.Seq = t; c.Tick = t; c.AckSnapshot = ackSnap;
                    sent[t % 256] = c; inputAt[t % 256] = inAt; sentNs[t % 256] = NowNs;
                    sentMax = t;
                }
                Proto.EncodeCmd(pkt, c);
                try { udp.Send(pkt, pkt.Length); } catch (SocketException) { }
                log?.SendTick(t, sched, start);
                if (t % 64 == 0) log?.Flush(); // ~1 s: o log sobrevive a um encerramento abrupto
            }
            log?.Flush();
            if (Cfg.Trace != null) Finished = true;
        }

        void WaitUntil(long ns)
        {
            while (true)
            {
                long d = ns - NowNs;
                if (d <= 0) return;
                if (d > 1_500_000) Thread.Sleep((int)((d - 1_500_000) / 1_000_000));
                else Thread.Yield();
            }
        }

        /// <summary>Pose prevista: estado do último snapshot mais os comandos
        /// enviados e ainda não confirmados. maxSeq = último seq incluído.</summary>
        public PlayerState Predict(out uint maxSeq)
        {
            SelfState s; uint from, to;
            var cmds = new Cmd[64];
            lock (mu)
            {
                maxSeq = lastSeq;
                if (!haveSelf) return default;
                s = lastSelf; from = lastSeq + 1; to = sentMax;
                if (to - from + 1 > 64) from = to - 63; // limite defensivo
                for (uint q = from; q <= to; q++) cmds[q % 64] = sent[q % 256];
            }
            var pl = new PlayerState
            {
                Pos = new Vec3d(Proto.DequantPos(s.X), Proto.DequantPos(s.Y), Proto.DequantPos(s.Z)),
                VY = Proto.DequantPos(s.VY), Yaw = Proto.DequantYaw(s.Yaw), Pitch = Proto.DequantPitch(s.Pitch),
                Grounded = (s.Flags & Proto.FlagGrounded) != 0,
            };
            for (uint q = from; q <= to; q++)
            {
                if (Cfg.Trace != null && q <= Cfg.Trace.Ticks && Cfg.Trace.RoundStart((int)q))
                {
                    var sp = Cfg.Trace.Spawn(Cfg.Trace.RoundOf((int)q), Cfg.TraceAgent);
                    pl = new PlayerState { Pos = new Vec3d(sp.X, sp.Y, sp.Z), Yaw = sp.Yaw, Grounded = true };
                }
                var c = cmds[q % 64];
                Sim.Step(Pp, geom, ref pl, new SimInput
                {
                    MX = c.MX, MZ = c.MZ, Yaw = c.Yaw, Pitch = c.Pitch, Jump = (c.Buttons & Proto.ButtonJump) != 0,
                });
                maxSeq = q;
            }
            return pl;
        }

        /// <summary>Instante em que a entrada do comando seq foi amostrada, no
        /// relógio do Unity (NaN em replay ou sem entrada).</summary>
        public double InputTimeOf(uint seq)
        {
            lock (mu) return inputAt[seq % 256];
        }

        /// <summary>Instante do envio do comando seq (ns no relógio do cliente).</summary>
        public long SentAtNs(uint seq)
        {
            lock (mu) return sentNs[seq % 256];
        }

        /// <summary>Entidades remotas interpoladas com InterpTicks de atraso.
        /// Uma entidade sem estado espacial no snapshot mais novo some na hora
        /// (remoção por evento), mesmo que a interpolação ainda a tivesse.</summary>
        public int Remote(List<RemoteEntity> dst)
        {
            dst.Clear();
            lock (mu)
            {
                if (histN == 0) return 0;
                int newest = (histN - 1) % hist.Length;
                double nowTick = lastSnapTick + (NowNs - lastSnapAt) * Pp.TickHz / 1e9;
                double rt = nowTick - Cfg.InterpTicks;
                // Par (a, b) com histTick[a] ≤ rt ≤ histTick[b].
                int a = -1, b = -1;
                int n = Math.Min(histN, hist.Length);
                for (int i = 0; i < n; i++)
                {
                    int k = (histN - 1 - i) % hist.Length;
                    if (histTick[k] >= rt) b = k;
                    else { a = k; break; }
                }
                if (b < 0) b = newest;
                if (a < 0) a = b;
                double f = histTick[b] == histTick[a] ? 1 : (rt - histTick[a]) / (histTick[b] - histTick[a]);
                f = Math.Max(0, Math.Min(1, f));
                var vn = hist[newest]; var va = hist[a]; var vb = hist[b];
                for (int id = 0; id < View.MaxIds; id++)
                {
                    if (id == PlayerId) continue;
                    var en = vn.Ents[id];
                    if (!en.Known) continue;
                    var e = new RemoteEntity { Id = id, Team = en.Team, Visible = en.Spatial };
                    if (en.Spatial)
                    {
                        var eb = vb.Ents[id].Spatial ? vb.Ents[id] : en;
                        var ea = va.Ents[id].Spatial ? va.Ents[id] : eb;
                        e.Pos = new Vec3d(Lerp(ea.X, eb.X, f), Lerp(ea.Y, eb.Y, f), Lerp(ea.Z, eb.Z, f));
                        double ya = Proto.DequantYaw(ea.Yaw), yb = Proto.DequantYaw(eb.Yaw);
                        e.Yaw = Sim.WrapYaw(ya + Sim.AngleDelta(ya, yb) * f);
                        e.Pitch = Proto.DequantPitch(ea.Pitch) + (Proto.DequantPitch(eb.Pitch) - Proto.DequantPitch(ea.Pitch)) * f;
                    }
                    dst.Add(e);
                }
            }
            return dst.Count;
        }

        static double Lerp(short a, short b, double f) => (a + (b - a) * f) / 1000.0;

        public void Dispose()
        {
            stop = true;
            try
            {
                var bye = new byte[Proto.ByeSize];
                Proto.EncodeBye(bye, 1);
                udp.Send(bye, bye.Length);
            }
            catch (Exception) { }
            udp.Close();
            tx?.Join(1000);
            rx?.Join(1000);
            log?.Dispose();
        }
    }

    /// <summary>Log binário no formato dos agentes (protocol/LOGS.md).</summary>
    public sealed class BinLog : IDisposable
    {
        // Tipos e tamanhos dos registros (protocol/LOGS.md, tipos 10 a 12;
        // os mesmos de tools/agents). O tamanho é a soma dos campos gravados.
        const byte KindArrival = 10, KindAck = 11, KindSendTick = 12;
        const ushort ArrivalSize = 1 + 8 + 4 + 4 + 2 + 5 * 8 + 3 * 8; // 83 B: id, recv, tick, seq, tamanho, pose, alvo
        const ushort AckSize = 1 + 4 + 8 + 8;                          // 21 B
        const ushort SendTickSize = 4 + 8 + 8;                         // 20 B

        readonly BinaryWriter w;
        readonly object mu = new object();

        public BinLog(string path)
        {
            w = new BinaryWriter(new BufferedStream(File.Create(path), 1 << 20));
            w.Write(new byte[] { (byte)'F', (byte)'W', (byte)'L', (byte)'G', 1, 0, 0, 0 });
        }

        void Frame(byte kind, ushort len)
        {
            w.Write(kind);
            w.Write(len);
        }

        public void Arrival(byte agent, long recvNs, uint tick, uint lastSeq, ushort size, PlayerState p, double ax, double ay, double az)
        {
            lock (mu)
            {
                Frame(KindArrival, ArrivalSize);
                w.Write(agent); w.Write(recvNs); w.Write(tick); w.Write(lastSeq); w.Write(size);
                w.Write(p.Pos.X); w.Write(p.Pos.Y); w.Write(p.Pos.Z); w.Write(p.Yaw); w.Write(p.Pitch);
                w.Write(ax); w.Write(ay); w.Write(az);
            }
        }

        public void Ack(byte agent, uint seq, long sendNs, long ackNs)
        {
            lock (mu) { Frame(KindAck, AckSize); w.Write(agent); w.Write(seq); w.Write(sendNs); w.Write(ackNs); }
        }

        public void SendTick(uint tick, long sched, long start)
        {
            lock (mu) { Frame(KindSendTick, SendTickSize); w.Write(tick); w.Write(sched); w.Write(start); }
        }

        public void Flush() { lock (mu) w.Flush(); }

        public void Dispose() { lock (mu) w.Dispose(); }
    }
}
