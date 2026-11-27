// Geometria AABB e colisão do cilindro, porta de internal/geom/geom.go.
// Mesma aritmética em double, para que a predição do cliente reproduza a
// simulação do servidor.
using System;

namespace Fpsac.Shared
{
    public struct Vec3d
    {
        public double X, Y, Z;
        public Vec3d(double x, double y, double z) { X = x; Y = y; Z = z; }
    }

    public struct Aabb
    {
        public Vec3d Min, Max;
    }

    public struct Cylinder
    {
        public double R, H;
    }

    public sealed class GeomMap
    {
        public const double Eps = 1e-4;
        public Aabb[] Boxes;

        public GeomMap(Aabb[] boxes) { Boxes = boxes; }

        static double CircleRectDist2(double x, double z, in Aabb b)
        {
            double dx = Math.Max(b.Min.X - x, Math.Max(0, x - b.Max.X));
            double dz = Math.Max(b.Min.Z - z, Math.Max(0, z - b.Max.Z));
            return dx * dx + dz * dz;
        }

        static bool VerticalOverlap(double y, double h, in Aabb b) => y < b.Max.Y - Eps && y + h > b.Min.Y + Eps;

        static bool FootprintOverlap(double x, double z, double r, in Aabb b)
        {
            double rr = r - Eps;
            return CircleRectDist2(x, z, b) < rr * rr;
        }

        static bool ContactOffset(double r, double d, out double off)
        {
            if (d >= r) { off = 0; return false; }
            off = Math.Sqrt(r * r - d * d);
            return true;
        }

        public double MoveX(Vec3d p, double dx, Cylinder c, out bool blocked) => MoveAxis(p.X, p.Z, p.Y, dx, c, false, out blocked);
        public double MoveZ(Vec3d p, double dz, Cylinder c, out bool blocked) => MoveAxis(p.Z, p.X, p.Y, dz, c, true, out blocked);

        double MoveAxis(double a, double o, double y, double delta, Cylinder c, bool swap, out bool blocked)
        {
            blocked = false;
            if (delta == 0) return a;
            double target = a + delta;
            foreach (var b in Boxes)
            {
                if (!VerticalOverlap(y, c.H, b)) continue;
                double aMin = b.Min.X, aMax = b.Max.X, oMin = b.Min.Z, oMax = b.Max.Z;
                if (swap) { aMin = b.Min.Z; aMax = b.Max.Z; oMin = b.Min.X; oMax = b.Max.X; }
                double dO = Math.Max(oMin - o, Math.Max(0, o - oMax));
                if (!ContactOffset(c.R, dO, out double off)) continue;
                if (delta > 0)
                {
                    double limit = aMin - off;
                    if (a <= limit + Eps && target > limit) { target = Math.Max(a, limit); blocked = true; }
                }
                else
                {
                    double limit = aMax + off;
                    if (a >= limit - Eps && target < limit) { target = Math.Min(a, limit); blocked = true; }
                }
            }
            return target;
        }

        public bool Support(double x, double z, double y, double depth, double r, out double best)
        {
            best = double.NegativeInfinity;
            bool found = false;
            if (y - depth <= Eps && y >= -Eps) { best = 0; found = true; }
            foreach (var b in Boxes)
            {
                double top = b.Max.Y;
                if (top > y + Eps || top < y - depth - Eps) continue;
                if (FootprintOverlap(x, z, r, b) && top > best) { best = top; found = true; }
            }
            return found;
        }

        public bool Ceiling(double x, double z, double yTop, double rise, double r, out double best)
        {
            best = double.PositiveInfinity;
            bool found = false;
            foreach (var b in Boxes)
            {
                double bottom = b.Min.Y;
                if (bottom < yTop - Eps || bottom > yTop + rise + Eps) continue;
                if (FootprintOverlap(x, z, r, b) && bottom < best) { best = bottom; found = true; }
            }
            return found;
        }
    }
}
