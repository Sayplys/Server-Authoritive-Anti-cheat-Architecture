// Simulação de um passo, porta de internal/sim/sim.go (sem os ganchos do
// binário de controle, que não existem no cliente). Usada na predição.
using System;

namespace Fpsac.Shared
{
    public struct SimParams
    {
        public int TickHz;
        public double VMax, Gravity, VJump, OmegaMax, PitchMax, EyeH;
        public Cylinder Avatar;

        public static SimParams Default => new SimParams
        {
            TickHz = 64, VMax = 6, Gravity = 20, VJump = 6, OmegaMax = 720, PitchMax = 89, EyeH = 1.6,
            Avatar = new Cylinder { R = 0.4, H = 1.8 },
        };

        public double Dt => 1.0 / TickHz;
        public double MaxTurn => OmegaMax * Dt;
    }

    public struct PlayerState
    {
        public Vec3d Pos;
        public double VY, Yaw, Pitch;
        public bool Grounded;
    }

    public struct SimInput
    {
        public double MX, MZ, Yaw, Pitch;
        public bool Jump, Null;
    }

    public static class Sim
    {
        public static double WrapYaw(double deg)
        {
            double d = GoMod(deg, 360);
            if (d < 0) d += 360;
            if (d >= 360) d = 0;
            return d;
        }

        /// <summary>math.Mod do Go: resto com o sinal do dividendo.</summary>
        public static double GoMod(double x, double y) => x % y;

        public static double AngleDelta(double from, double to)
        {
            double d = GoMod(to - from, 360);
            if (d <= -180) d += 360;
            else if (d > 180) d -= 360;
            return d;
        }

        static double Limit(double delta, double max)
        {
            if (delta > max) return max;
            if (delta < -max) return -max;
            return delta;
        }

        public static void Step(in SimParams pp, GeomMap m, ref PlayerState pl, in SimInput inp)
        {
            double dt = pp.Dt;
            if (!inp.Null)
            {
                double dYaw = Limit(AngleDelta(pl.Yaw, WrapYaw(inp.Yaw)), pp.MaxTurn);
                pl.Yaw = WrapYaw(pl.Yaw + dYaw);
                double target = inp.Pitch;
                if (target > pp.PitchMax) target = pp.PitchMax;
                else if (target < -pp.PitchMax) target = -pp.PitchMax;
                pl.Pitch += Limit(target - pl.Pitch, pp.MaxTurn);
            }

            double mx = inp.Null ? 0 : inp.MX, mz = inp.Null ? 0 : inp.MZ;
            double n = Hypot(mx, mz);
            if (n > 1) { mx /= n; mz /= n; }
            double rad = pl.Yaw * Math.PI / 180;
            double s = Math.Sin(rad), c = Math.Cos(rad);
            double vx = (mz * s + mx * c) * pp.VMax;
            double vz = (mz * c - mx * s) * pp.VMax;
            pl.Pos.X = m.MoveX(pl.Pos, vx * dt, pp.Avatar, out _);
            pl.Pos.Z = m.MoveZ(pl.Pos, vz * dt, pp.Avatar, out _);

            if (pl.Grounded && !m.Support(pl.Pos.X, pl.Pos.Z, pl.Pos.Y, GeomMap.Eps, pp.Avatar.R, out _))
                pl.Grounded = false;

            if (inp.Jump && !inp.Null && pl.Grounded) { pl.VY = pp.VJump; pl.Grounded = false; }

            if (!pl.Grounded)
            {
                pl.VY -= pp.Gravity * dt;
                double dy = pl.VY * dt;
                if (dy < 0)
                {
                    if (m.Support(pl.Pos.X, pl.Pos.Z, pl.Pos.Y, -dy, pp.Avatar.R, out double top))
                    { pl.Pos.Y = top; pl.VY = 0; pl.Grounded = true; }
                    else pl.Pos.Y += dy;
                }
                else if (dy > 0)
                {
                    if (m.Ceiling(pl.Pos.X, pl.Pos.Z, pl.Pos.Y + pp.Avatar.H, dy, pp.Avatar.R, out double bottom))
                    { pl.Pos.Y = bottom - pp.Avatar.H; pl.VY = 0; }
                    else pl.Pos.Y += dy;
                }
            }
        }

        /// <summary>math.Hypot do Go (sem overflow para valores grandes).</summary>
        static double Hypot(double p, double q)
        {
            p = Math.Abs(p); q = Math.Abs(q);
            if (double.IsInfinity(p) || double.IsInfinity(q)) return double.PositiveInfinity;
            if (double.IsNaN(p) || double.IsNaN(q)) return double.NaN;
            if (p < q) { var t = p; p = q; q = t; }
            if (p == 0) return 0;
            q /= p;
            return p * Math.Sqrt(1 + q * q);
        }
    }
}
