package game

import (
	"math"
	"runtime/metrics"
)

// runtimeStats são as métricas descritivas do processo (Tabela 3.10: CPU,
// heap, pausas de GC), lidas uma vez, depois do último tick, fora do laço.
// A CPU vem de getrusage (as classes de CPU do runtime/metrics só são
// atualizadas a cada GC); heap e GC vêm do runtime/metrics.
type runtimeStats struct {
	CPUUserS    *float64 `json:"cpu_user_s"`     // getrusage: modo usuário (inclui a espera ativa do tick); null fora de Unix
	CPUSysS     *float64 `json:"cpu_sys_s"`      // getrusage: modo kernel; null fora de Unix
	GCCycles    uint64   `json:"gc_cycles"`      // ciclos de GC completos
	HeapAllocB  uint64   `json:"heap_alloc_b"`   // bytes alocados no heap, acumulado
	HeapLiveB   uint64   `json:"heap_objects_b"` // bytes em objetos vivos no fim
	GCPauses    uint64   `json:"gc_pauses"`      // pausas stop-the-world do GC
	GCPauseMaxS float64  `json:"gc_pause_max_s"` // limite superior do maior balde ocupado
	GCPauseP99S float64  `json:"gc_pause_p99_s"` // idem, percentil 99
}

func readRuntimeStats() runtimeStats {
	names := []string{
		"/gc/cycles/total:gc-cycles",
		"/gc/heap/allocs:bytes",
		"/memory/classes/heap/objects:bytes",
		"/sched/pauses/total/gc:seconds",
	}
	samples := make([]metrics.Sample, len(names))
	for i, n := range names {
		samples[i].Name = n
	}
	metrics.Read(samples)
	u := func(i int) uint64 {
		if samples[i].Value.Kind() == metrics.KindUint64 {
			return samples[i].Value.Uint64()
		}
		return 0
	}
	r := runtimeStats{GCCycles: u(0), HeapAllocB: u(1), HeapLiveB: u(2)}
	if user, sys, ok := cpuTimes(); ok {
		r.CPUUserS, r.CPUSysS = &user, &sys
	}
	if samples[3].Value.Kind() == metrics.KindFloat64Histogram {
		r.GCPauses, r.GCPauseMaxS, r.GCPauseP99S = pauseStats(samples[3].Value.Float64Histogram())
	}
	return r
}

// pauseStats devolve o total de pausas e os limites superiores dos baldes do
// máximo e do percentil 99 (o histograma do runtime só dá baldes).
func pauseStats(h *metrics.Float64Histogram) (n uint64, maxS, p99S float64) {
	for _, c := range h.Counts {
		n += c
	}
	if n == 0 {
		return 0, 0, 0
	}
	upper := func(i int) float64 {
		b := h.Buckets[i+1]
		if math.IsInf(b, 1) {
			return h.Buckets[i]
		}
		return b
	}
	target := uint64(math.Ceil(0.99 * float64(n)))
	var acc uint64
	p99Set := false
	for i, c := range h.Counts {
		if c == 0 {
			continue
		}
		acc += c
		if !p99Set && acc >= target {
			p99S, p99Set = upper(i), true
		}
		maxS = upper(i)
	}
	return n, maxS, p99S
}
