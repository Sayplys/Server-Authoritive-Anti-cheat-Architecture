package main

import (
	"syscall"
	"unsafe"
)

// monoShared indica que mono é comum a todos os processos da máquina,
// condição para medir o atraso de cada sentido (eco e cliente separados).
const monoShared = true

// mono devolve CLOCK_MONOTONIC em ns (comum a todos os processos da máquina,
// inclusive os de contêineres).
func mono() int64 {
	var ts syscall.Timespec
	if _, _, errno := syscall.Syscall(syscall.SYS_CLOCK_GETTIME, 1, uintptr(unsafe.Pointer(&ts)), 0); errno != 0 {
		panic("clock_gettime(CLOCK_MONOTONIC): " + errno.Error())
	}
	return ts.Sec*1e9 + ts.Nsec
}
