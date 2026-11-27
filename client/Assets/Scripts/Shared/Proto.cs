// Protocolo v1 de protocol/SPEC.md, em C# puro (sem UnityEngine), para o
// cliente Unity e para os testes fora do Unity (client/Tests).
//
// Decodificação estrita, na ordem da seção 4 da especificação; cada pacote
// recusado gera uma ProtoException com o código de rejeição.
using System;
using System.Buffers.Binary;
using System.Collections.Generic;

namespace Fpsac.Shared
{
    public enum RejectCode : byte
    {
        Ok = 0, Len, Magic, Version, Type, NonFinite, Domain, Order, Reserved,
    }

    public sealed class ProtoException : Exception
    {
        public readonly RejectCode Code;
        public ProtoException(RejectCode code, string detail) : base(code + ": " + detail) { Code = code; }
    }

    public enum PacketType : byte { Hello = 1, Welcome = 2, Cmd = 3, Snapshot = 4, Bye = 5 }

    public enum Direction { ClientToServer, ServerToClient }

    public struct Welcome
    {
        public uint ClientNonce;
        public byte PlayerId;
        public byte TickHz;
        public uint MapHash;
        public uint ServerTick;
    }

    public struct Cmd
    {
        public uint Seq, Tick, AckSnapshot;
        public float MX, MZ, Yaw, Pitch;
        public byte Buttons;
    }

    public struct SelfState
    {
        public short X, Y, Z, VY;
        public ushort Yaw;
        public short Pitch;
        public byte Flags;
    }

    public struct Entity
    {
        public byte Id, Mask;
        public short X, Y, Z;
        public ushort Yaw;
        public short Pitch;
        public byte Team, State;

        public int Size()
        {
            int n = 2;
            if ((Mask & Proto.MaskPos) != 0) n += 6;
            if ((Mask & Proto.MaskRot) != 0) n += 4;
            if ((Mask & Proto.MaskMeta) != 0) n += 2;
            return n;
        }
    }

    public sealed class Snapshot
    {
        public uint Tick, BaseTick, LastSeq;
        public SelfState Self;
        public readonly List<Entity> Entities = new List<Entity>(Proto.MaxEntities);
    }

    public static class Proto
    {
        public const ushort Magic = 0x5746;
        public const byte Version = 1;
        public const int HeaderSize = 4, HelloSize = 8, WelcomeSize = 18, CmdSize = 33, SnapshotBase = 30, ByeSize = 5;
        public const int MaxEntities = 31;

        public const byte ButtonJump = 1, ButtonFire = 2, ButtonsReserved = 0xFC;
        public const byte MaskPos = 1, MaskRot = 2, MaskMeta = 4, MaskDespawn = 8, MaskReserved = 0xF0;
        public const byte FlagGrounded = 1, SelfFlagsReserved = 0xFE;
        public const double MaxAxis = 1000, MaxYaw = 3600, MaxPitch = 180;

        static ProtoException Reject(RejectCode c, string detail) => new ProtoException(c, detail);

        public static PacketType PeekType(ReadOnlySpan<byte> b, Direction dir)
        {
            if (b.Length < HeaderSize) throw Reject(RejectCode.Len, "datagrama com " + b.Length + " B");
            ushort m = BinaryPrimitives.ReadUInt16LittleEndian(b);
            if (m != Magic) throw Reject(RejectCode.Magic, "magic 0x" + m.ToString("x4"));
            if (b[2] != Version) throw Reject(RejectCode.Version, "versão " + b[2]);
            var t = (PacketType)b[3];
            bool ok = t == PacketType.Bye
                || (dir == Direction.ClientToServer && (t == PacketType.Hello || t == PacketType.Cmd))
                || (dir == Direction.ServerToClient && (t == PacketType.Welcome || t == PacketType.Snapshot));
            if (!ok) throw Reject(RejectCode.Type, "tipo 0x" + b[3].ToString("x2") + " no sentido " + dir);
            return t;
        }

        static void CheckType(ReadOnlySpan<byte> b, Direction dir, PacketType want)
        {
            var t = PeekType(b, dir);
            if (t != want) throw Reject(RejectCode.Type, "tipo " + t + ", esperado " + want);
        }

        static void FixedSize(ReadOnlySpan<byte> b, int want)
        {
            if (b.Length != want) throw Reject(RejectCode.Len, b.Length + " B, esperado " + want);
        }

        static float F32(ReadOnlySpan<byte> b, int off) =>
            BitConverter.Int32BitsToSingle(BinaryPrimitives.ReadInt32LittleEndian(b.Slice(off)));

        static bool Finite(float f) => !float.IsNaN(f) && !float.IsInfinity(f);
        static bool Within(float f, double limit) => Math.Abs((double)f) <= limit;

        public static uint DecodeHello(ReadOnlySpan<byte> b)
        {
            CheckType(b, Direction.ClientToServer, PacketType.Hello);
            FixedSize(b, HelloSize);
            return BinaryPrimitives.ReadUInt32LittleEndian(b.Slice(4));
        }

        public static Welcome DecodeWelcome(ReadOnlySpan<byte> b)
        {
            CheckType(b, Direction.ServerToClient, PacketType.Welcome);
            FixedSize(b, WelcomeSize);
            return new Welcome
            {
                ClientNonce = BinaryPrimitives.ReadUInt32LittleEndian(b.Slice(4)),
                PlayerId = b[8],
                TickHz = b[9],
                MapHash = BinaryPrimitives.ReadUInt32LittleEndian(b.Slice(10)),
                ServerTick = BinaryPrimitives.ReadUInt32LittleEndian(b.Slice(14)),
            };
        }

        public static Cmd DecodeCmd(ReadOnlySpan<byte> b)
        {
            CheckType(b, Direction.ClientToServer, PacketType.Cmd);
            FixedSize(b, CmdSize);
            var c = new Cmd
            {
                Seq = BinaryPrimitives.ReadUInt32LittleEndian(b.Slice(4)),
                Tick = BinaryPrimitives.ReadUInt32LittleEndian(b.Slice(8)),
                AckSnapshot = BinaryPrimitives.ReadUInt32LittleEndian(b.Slice(12)),
                MX = F32(b, 16), MZ = F32(b, 20), Yaw = F32(b, 24), Pitch = F32(b, 28),
                Buttons = b[32],
            };
            if (!Finite(c.MX) || !Finite(c.MZ) || !Finite(c.Yaw) || !Finite(c.Pitch))
                throw Reject(RejectCode.NonFinite, "valor não finito");
            if (!Within(c.MX, MaxAxis) || !Within(c.MZ, MaxAxis) || !Within(c.Yaw, MaxYaw) || !Within(c.Pitch, MaxPitch))
                throw Reject(RejectCode.Domain, "fora do domínio");
            if ((c.Buttons & ButtonsReserved) != 0) throw Reject(RejectCode.Reserved, "botões 0x" + c.Buttons.ToString("x2"));
            return c;
        }

        public static byte DecodeBye(ReadOnlySpan<byte> b, Direction dir)
        {
            CheckType(b, dir, PacketType.Bye);
            FixedSize(b, ByeSize);
            return b[4];
        }

        /// <summary>Decodifica um SNAPSHOT em dst (reaproveitado entre chamadas).</summary>
        public static void DecodeSnapshot(ReadOnlySpan<byte> b, Snapshot dst)
        {
            CheckType(b, Direction.ServerToClient, PacketType.Snapshot);
            if (b.Length < SnapshotBase) throw Reject(RejectCode.Len, b.Length + " B, mínimo " + SnapshotBase);
            dst.Tick = BinaryPrimitives.ReadUInt32LittleEndian(b.Slice(4));
            dst.BaseTick = BinaryPrimitives.ReadUInt32LittleEndian(b.Slice(8));
            dst.LastSeq = BinaryPrimitives.ReadUInt32LittleEndian(b.Slice(12));
            dst.Self = new SelfState
            {
                X = BinaryPrimitives.ReadInt16LittleEndian(b.Slice(16)),
                Y = BinaryPrimitives.ReadInt16LittleEndian(b.Slice(18)),
                Z = BinaryPrimitives.ReadInt16LittleEndian(b.Slice(20)),
                VY = BinaryPrimitives.ReadInt16LittleEndian(b.Slice(22)),
                Yaw = BinaryPrimitives.ReadUInt16LittleEndian(b.Slice(24)),
                Pitch = BinaryPrimitives.ReadInt16LittleEndian(b.Slice(26)),
                Flags = b[28],
            };
            if ((dst.Self.Flags & SelfFlagsReserved) != 0) throw Reject(RejectCode.Reserved, "self.flags");
            int n = b[29];
            if (n > MaxEntities) throw Reject(RejectCode.Domain, "n = " + n);
            dst.Entities.Clear();
            int off = SnapshotBase, prev = -1;
            for (int i = 0; i < n; i++)
            {
                if (b.Length - off < 2) throw Reject(RejectCode.Len, "registro " + i + " sem id e mask");
                var e = new Entity { Id = b[off], Mask = b[off + 1] };
                if ((e.Mask & MaskReserved) != 0 || ((e.Mask & MaskDespawn) != 0 && (e.Mask & (MaskPos | MaskRot)) != 0))
                    throw Reject(RejectCode.Reserved, "mask 0x" + e.Mask.ToString("x2"));
                if (e.Id <= prev) throw Reject(RejectCode.Order, "id " + e.Id + " depois de " + prev);
                prev = e.Id;
                if (b.Length - off < e.Size()) throw Reject(RejectCode.Len, "registro " + i + " truncado");
                int p = off + 2;
                if ((e.Mask & MaskPos) != 0)
                {
                    e.X = BinaryPrimitives.ReadInt16LittleEndian(b.Slice(p));
                    e.Y = BinaryPrimitives.ReadInt16LittleEndian(b.Slice(p + 2));
                    e.Z = BinaryPrimitives.ReadInt16LittleEndian(b.Slice(p + 4));
                    p += 6;
                }
                if ((e.Mask & MaskRot) != 0)
                {
                    e.Yaw = BinaryPrimitives.ReadUInt16LittleEndian(b.Slice(p));
                    e.Pitch = BinaryPrimitives.ReadInt16LittleEndian(b.Slice(p + 2));
                    p += 4;
                }
                if ((e.Mask & MaskMeta) != 0) { e.Team = b[p]; e.State = b[p + 1]; }
                off += e.Size();
                dst.Entities.Add(e);
            }
            if (off != b.Length) throw Reject(RejectCode.Len, (b.Length - off) + " B sobrando");
        }

        static void Header(Span<byte> dst, PacketType t)
        {
            BinaryPrimitives.WriteUInt16LittleEndian(dst, Magic);
            dst[2] = Version;
            dst[3] = (byte)t;
        }

        public static int EncodeHello(Span<byte> dst, uint nonce)
        {
            Header(dst, PacketType.Hello);
            BinaryPrimitives.WriteUInt32LittleEndian(dst.Slice(4), nonce);
            return HelloSize;
        }

        public static int EncodeCmd(Span<byte> dst, in Cmd c)
        {
            Header(dst, PacketType.Cmd);
            BinaryPrimitives.WriteUInt32LittleEndian(dst.Slice(4), c.Seq);
            BinaryPrimitives.WriteUInt32LittleEndian(dst.Slice(8), c.Tick);
            BinaryPrimitives.WriteUInt32LittleEndian(dst.Slice(12), c.AckSnapshot);
            BinaryPrimitives.WriteInt32LittleEndian(dst.Slice(16), BitConverter.SingleToInt32Bits(c.MX));
            BinaryPrimitives.WriteInt32LittleEndian(dst.Slice(20), BitConverter.SingleToInt32Bits(c.MZ));
            BinaryPrimitives.WriteInt32LittleEndian(dst.Slice(24), BitConverter.SingleToInt32Bits(c.Yaw));
            BinaryPrimitives.WriteInt32LittleEndian(dst.Slice(28), BitConverter.SingleToInt32Bits(c.Pitch));
            dst[32] = c.Buttons;
            return CmdSize;
        }

        public static int EncodeBye(Span<byte> dst, byte reason)
        {
            Header(dst, PacketType.Bye);
            dst[4] = reason;
            return ByeSize;
        }

        // Quantização (SPEC, 3.4).
        public static double DequantPos(short q) => q / 1000.0;
        public static double DequantYaw(ushort q) => q * 360.0 / 65536.0;
        public static double DequantPitch(short q) => q / 100.0;
    }
}
