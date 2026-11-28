package game

import (
	"math"
	"runtime/metrics"
	"testing"
)

func TestPauseStats(t *testing.T) {
	h := &metrics.Float64Histogram{
		Counts:  []uint64{0, 98, 1, 1},
		Buckets: []float64{0, 1e-5, 1e-4, 1e-3, math.Inf(1)},
	}
	n, maxS, p99 := pauseStats(h)
	if n != 100 || p99 != 1e-3 || maxS != 1e-3 {
		t.Fatalf("n=%d max=%g p99=%g", n, maxS, p99)
	}
	if n, maxS, p99 := pauseStats(&metrics.Float64Histogram{Counts: []uint64{0}, Buckets: []float64{0, 1}}); n != 0 || maxS != 0 || p99 != 0 {
		t.Fatalf("vazio: %d %g %g", n, maxS, p99)
	}
}

func TestReadRuntimeStats(t *testing.T) {
	r := readRuntimeStats()
	if r.CPUUserS == nil || !(*r.CPUUserS > 0) || r.CPUSysS == nil || r.HeapAllocB == 0 {
		t.Fatalf("métricas ausentes: %+v", r)
	}
}
