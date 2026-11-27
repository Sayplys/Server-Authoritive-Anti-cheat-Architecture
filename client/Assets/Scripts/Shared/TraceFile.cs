// Leitor de traços (protocol/TRACES.md), para o modo de replay do cliente.
using System;
using System.Buffers.Binary;

namespace Fpsac.Shared
{
    public struct TraceCmd
    {
        public float MX, MZ, Yaw, Pitch;
        public byte Buttons;
        public float ExpX, ExpY, ExpZ; // posição esperada depois do passo
    }

    public struct TraceSpawn
    {
        public double X, Y, Z, Yaw;
    }

    public sealed class TraceFile
    {
        public const int HeaderSize = 32, SpawnSize = 32, CmdSize = 29;
        readonly byte[] b;
        public readonly int Agents, Ticks, RoundTicks;
        public readonly ulong Seed;
        public readonly uint MapHash, Flags;
        readonly int cmdOff;

        public TraceFile(byte[] data)
        {
            b = data;
            if (b.Length < HeaderSize || b[0] != 'F' || b[1] != 'W' || b[2] != 'T' || b[3] != 'R')
                throw new FormatException("não é um traço FWTR");
            if (BinaryPrimitives.ReadUInt16LittleEndian(b.AsSpan(4)) != 1) throw new FormatException("versão do traço");
            Agents = BinaryPrimitives.ReadUInt16LittleEndian(b.AsSpan(6));
            Ticks = (int)BinaryPrimitives.ReadUInt32LittleEndian(b.AsSpan(8));
            RoundTicks = (int)BinaryPrimitives.ReadUInt32LittleEndian(b.AsSpan(12));
            Seed = BinaryPrimitives.ReadUInt64LittleEndian(b.AsSpan(16));
            MapHash = BinaryPrimitives.ReadUInt32LittleEndian(b.AsSpan(24));
            Flags = BinaryPrimitives.ReadUInt32LittleEndian(b.AsSpan(28));
            cmdOff = HeaderSize + Rounds * Agents * SpawnSize;
            long want = cmdOff + (long)Ticks * Agents * CmdSize;
            if (b.Length != want) throw new FormatException("traço com " + b.Length + " B, esperado " + want);
        }

        public int Rounds => (Ticks + RoundTicks - 1) / RoundTicks;
        public int RoundOf(int tick) => (tick - 1) / RoundTicks;
        public bool RoundStart(int tick) => (tick - 1) % RoundTicks == 0;

        public TraceSpawn Spawn(int round, int agent)
        {
            var s = b.AsSpan(HeaderSize + (round * Agents + agent) * SpawnSize);
            return new TraceSpawn
            {
                X = BitConverter.Int64BitsToDouble(BinaryPrimitives.ReadInt64LittleEndian(s)),
                Y = BitConverter.Int64BitsToDouble(BinaryPrimitives.ReadInt64LittleEndian(s.Slice(8))),
                Z = BitConverter.Int64BitsToDouble(BinaryPrimitives.ReadInt64LittleEndian(s.Slice(16))),
                Yaw = BitConverter.Int64BitsToDouble(BinaryPrimitives.ReadInt64LittleEndian(s.Slice(24))),
            };
        }

        static float F(ReadOnlySpan<byte> s, int o) => BitConverter.Int32BitsToSingle(BinaryPrimitives.ReadInt32LittleEndian(s.Slice(o)));

        public TraceCmd Cmd(int tick, int agent)
        {
            var s = b.AsSpan(cmdOff + ((tick - 1) * Agents + agent) * CmdSize);
            return new TraceCmd
            {
                MX = F(s, 0), MZ = F(s, 4), Yaw = F(s, 8), Pitch = F(s, 12), Buttons = s[16],
                ExpX = F(s, 17), ExpY = F(s, 21), ExpZ = F(s, 25),
            };
        }
    }
}
