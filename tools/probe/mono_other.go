//go:build !linux

package main

import "time"

// Fora do Linux não há relógio monotônico comum entre processos acessível
// sem dependências; a sonda compila (para que go build ./... funcione), mas
// main recusa rodar.
const monoShared = false

var start = time.Now()

func mono() int64 { return int64(time.Since(start)) }
