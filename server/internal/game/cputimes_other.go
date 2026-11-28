//go:build !unix

package game

// cpuTimes não tem fonte sem getrusage: o resumo registra null.
func cpuTimes() (user, sys float64, ok bool) { return 0, 0, false }
