// Visão do cliente sobre as outras entidades e aplicação do delta
// (protocol/SPEC.md, 3.4), porta de internal/snapview.
using System;

namespace Fpsac.Shared
{
    /// <summary>O que o cliente sabe de uma entidade. X, Y, Z e Yaw ficam
    /// contíguos (8 B), como recebidos: é onde a varredura de memória procura
    /// as sentinelas (METODOLOGIA.md, 3.4.3 d).</summary>
    public struct EntView
    {
        public short X, Y, Z;
        public ushort Yaw;
        public short Pitch;
        public byte Team, State;
        public bool Known, Spatial;
    }

    public sealed class View
    {
        public const int MaxIds = Proto.MaxEntities + 1;
        public uint Tick;
        public readonly EntView[] Ents = new EntView[MaxIds];

        public void CopyFrom(View o)
        {
            Tick = o.Tick;
            Array.Copy(o.Ents, Ents, MaxIds);
        }

        public void Clear()
        {
            Tick = 0;
            Array.Clear(Ents, 0, MaxIds);
        }

        /// <summary>Reconstrói nesta visão o snapshot s a partir de baseView
        /// (null quando s.BaseTick = 0). Devolve false se a base não confere.</summary>
        public bool Apply(View baseView, Snapshot s)
        {
            if (s.BaseTick == 0) Clear();
            else
            {
                if (baseView == null || baseView.Tick != s.BaseTick) return false;
                if (!ReferenceEquals(baseView, this)) CopyFrom(baseView);
            }
            Tick = s.Tick;
            foreach (var e in s.Entities)
            {
                if (e.Id >= MaxIds) return false;
                ref var x = ref Ents[e.Id];
                if ((e.Mask & Proto.MaskDespawn) != 0)
                {
                    x.Spatial = false;
                    x.X = x.Y = x.Z = 0; x.Yaw = 0; x.Pitch = 0;
                }
                if ((e.Mask & (Proto.MaskPos | Proto.MaskRot)) != 0 && !x.Spatial)
                {
                    if ((e.Mask & (Proto.MaskPos | Proto.MaskRot)) != (Proto.MaskPos | Proto.MaskRot)) return false;
                    x.Spatial = true;
                }
                if ((e.Mask & Proto.MaskPos) != 0) { x.X = e.X; x.Y = e.Y; x.Z = e.Z; }
                if ((e.Mask & Proto.MaskRot) != 0) { x.Yaw = e.Yaw; x.Pitch = e.Pitch; }
                if ((e.Mask & Proto.MaskMeta) != 0) { x.Known = true; x.Team = e.Team; x.State = e.State; }
            }
            return true;
        }
    }

    /// <summary>As últimas 32 visões, indexadas por tick.</summary>
    public sealed class ViewRing
    {
        public const int History = 32;
        readonly View[] v = new View[History];

        public ViewRing() { for (int i = 0; i < History; i++) v[i] = new View(); }

        public View Get(uint tick)
        {
            if (tick == 0) return null;
            var x = v[tick % History];
            return x.Tick == tick ? x : null;
        }

        public View Slot(uint tick) => v[tick % History];
    }
}
