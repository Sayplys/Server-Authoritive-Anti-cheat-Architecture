// Mapa JSON (maps/README.md): caixas e posições de início, com o hash CRC-32
// do arquivo (o mesmo do WELCOME). Leitor JSON mínimo, sem dependências, só
// para o formato do mapa.
using System;
using System.Collections.Generic;
using System.Globalization;
using System.Text;

namespace Fpsac.Shared
{
    public sealed class MapBox
    {
        public string Name, Tag;
        public double[] Min, Max;
    }

    public sealed class MapData
    {
        public string Name;
        public readonly List<MapBox> Boxes = new List<MapBox>();
        public uint Hash;

        public GeomMap Geom()
        {
            var a = new Aabb[Boxes.Count];
            for (int i = 0; i < a.Length; i++)
            {
                var b = Boxes[i];
                a[i] = new Aabb
                {
                    Min = new Vec3d(b.Min[0], b.Min[1], b.Min[2]),
                    Max = new Vec3d(b.Max[0], b.Max[1], b.Max[2]),
                };
            }
            return new GeomMap(a);
        }

        public static MapData Parse(byte[] data)
        {
            var root = new Json(Encoding.UTF8.GetString(data)).Value() as Dictionary<string, object>;
            if (root == null) throw new FormatException("mapa: raiz não é objeto");
            var m = new MapData { Hash = Crc32.Compute(data) };
            if (root.TryGetValue("name", out var n)) m.Name = n as string;
            if (!(root.TryGetValue("boxes", out var bx) && bx is List<object> boxes)) throw new FormatException("mapa sem caixas");
            foreach (var o in boxes)
            {
                var d = (Dictionary<string, object>)o;
                m.Boxes.Add(new MapBox
                {
                    Name = d["name"] as string,
                    Tag = d["tag"] as string,
                    Min = Vec(d["min"]),
                    Max = Vec(d["max"]),
                });
            }
            return m;
        }

        static double[] Vec(object o)
        {
            var l = (List<object>)o;
            if (l.Count != 3) throw new FormatException("vetor com " + l.Count + " componentes");
            return new[] { (double)l[0], (double)l[1], (double)l[2] };
        }

        /// <summary>Leitor JSON recursivo mínimo: objeto, lista, string,
        /// número, true, false e null.</summary>
        sealed class Json
        {
            readonly string s;
            int i;
            public Json(string s) { this.s = s; }

            void Ws() { while (i < s.Length && char.IsWhiteSpace(s[i])) i++; }

            public object Value()
            {
                Ws();
                if (i >= s.Length) throw new FormatException("JSON truncado");
                char c = s[i];
                if (c == '{') return Obj();
                if (c == '[') return Arr();
                if (c == '"') return Str();
                if (s.Length - i >= 4 && string.CompareOrdinal(s, i, "true", 0, 4) == 0) { i += 4; return true; }
                if (s.Length - i >= 5 && string.CompareOrdinal(s, i, "false", 0, 5) == 0) { i += 5; return false; }
                if (s.Length - i >= 4 && string.CompareOrdinal(s, i, "null", 0, 4) == 0) { i += 4; return null; }
                return Num();
            }

            Dictionary<string, object> Obj()
            {
                var d = new Dictionary<string, object>();
                i++; Ws();
                if (s[i] == '}') { i++; return d; }
                while (true)
                {
                    Ws(); string k = Str(); Ws();
                    if (s[i++] != ':') throw new FormatException("esperado ':'");
                    d[k] = Value(); Ws();
                    if (s[i] == ',') { i++; continue; }
                    if (s[i] == '}') { i++; return d; }
                    throw new FormatException("esperado ',' ou '}'");
                }
            }

            List<object> Arr()
            {
                var l = new List<object>();
                i++; Ws();
                if (s[i] == ']') { i++; return l; }
                while (true)
                {
                    l.Add(Value()); Ws();
                    if (s[i] == ',') { i++; continue; }
                    if (s[i] == ']') { i++; return l; }
                    throw new FormatException("esperado ',' ou ']'");
                }
            }

            string Str()
            {
                if (s[i] != '"') throw new FormatException("esperado string");
                var sb = new StringBuilder();
                i++;
                while (s[i] != '"')
                {
                    if (s[i] == '\\')
                    {
                        i++;
                        char e = s[i];
                        if (e == 'u') { sb.Append((char)Convert.ToInt32(s.Substring(i + 1, 4), 16)); i += 4; }
                        else sb.Append(e == 'n' ? '\n' : e == 't' ? '\t' : e == 'r' ? '\r' : e == 'b' ? '\b' : e == 'f' ? '\f' : e);
                    }
                    else sb.Append(s[i]);
                    i++;
                }
                i++;
                return sb.ToString();
            }

            double Num()
            {
                int start = i;
                while (i < s.Length && "+-0123456789.eE".IndexOf(s[i]) >= 0) i++;
                return double.Parse(s.Substring(start, i - start), NumberStyles.Float, CultureInfo.InvariantCulture);
            }
        }
    }

    public static class Crc32
    {
        static readonly uint[] Table = Build();

        static uint[] Build()
        {
            var t = new uint[256];
            for (uint n = 0; n < 256; n++)
            {
                uint c = n;
                for (int k = 0; k < 8; k++) c = (c & 1) != 0 ? 0xEDB88320u ^ (c >> 1) : c >> 1;
                t[n] = c;
            }
            return t;
        }

        /// <summary>CRC-32 IEEE, igual a hash/crc32.ChecksumIEEE do Go.</summary>
        public static uint Compute(byte[] data)
        {
            uint c = 0xFFFFFFFFu;
            foreach (byte b in data) c = Table[(c ^ b) & 0xFF] ^ (c >> 8);
            return c ^ 0xFFFFFFFFu;
        }
    }
}
