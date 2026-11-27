// Command tracegen gera os traços de comandos (protocol/TRACES.md).
//
// Exemplo (campanha principal e de relevo):
//
//	tracegen -map maps/arena.json -agents 2,4,8,16,32 -seeds 1-10 -out traces/arena
//	tracegen -map maps/arena_flat.json -agents 16 -seeds 1-10 -out traces/arena_flat
//
// Cada arquivo é n<agentes>_s<semente>.trace; o MANIFEST.sha256 da pasta
// lista o hash de cada um. Mesma semente, mesmo arquivo.
package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"

	"fpsac/internal/mapdata"
	"fpsac/internal/sim"
	"fpsac/internal/tracegen"
)

func parseList(s string) ([]int, error) {
	var out []int
	for _, part := range strings.Split(s, ",") {
		if lo, hi, ok := strings.Cut(part, "-"); ok {
			a, err1 := strconv.Atoi(lo)
			b, err2 := strconv.Atoi(hi)
			if err1 != nil || err2 != nil || a > b {
				return nil, fmt.Errorf("intervalo inválido %q", part)
			}
			for i := a; i <= b; i++ {
				out = append(out, i)
			}
			continue
		}
		v, err := strconv.Atoi(part)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, nil
}

type job struct{ agents, seed int }

func main() {
	mapFile := flag.String("map", "maps/arena.json", "mapa")
	agentsS := flag.String("agents", "16", "cargas, ex.: 2,4,8,16,32")
	seedsS := flag.String("seeds", "1-10", "sementes, ex.: 1-10 ou 1001,1002")
	ticks := flag.Int("ticks", 11520, "ticks por traço (11520 = 180 s)")
	roundTicks := flag.Int("round", 1920, "ticks por rodada")
	out := flag.String("out", "traces", "pasta de saída")
	flag.Parse()

	fail := func(err error) {
		fmt.Fprintln(os.Stderr, "tracegen:", err)
		os.Exit(1)
	}
	md, err := mapdata.Load(*mapFile)
	if err != nil {
		fail(err)
	}
	loads, err := parseList(*agentsS)
	if err != nil {
		fail(err)
	}
	seeds, err := parseList(*seedsS)
	if err != nil {
		fail(err)
	}
	if err := os.MkdirAll(*out, 0o755); err != nil {
		fail(err)
	}
	pp := sim.Default()
	g := tracegen.NewGenerator(md, pp, !md.Flat)
	st := g.Stats
	fmt.Printf("%s: %d nós, %d caminhada, %d salto, %d queda\n", md.Name, st.Nodes, st.Walk, st.Jump, st.Drop)

	var jobs []job
	for _, n := range loads {
		for _, s := range seeds {
			jobs = append(jobs, job{n, s})
		}
	}
	hashes := make([]string, len(jobs))
	behaviors := make(map[string]tracegen.Behavior, len(jobs))
	var wg sync.WaitGroup
	var mu sync.Mutex
	var firstErr error
	sem := make(chan struct{}, runtime.NumCPU())
	for i, j := range jobs {
		wg.Add(1)
		go func(i int, j job) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			tr, bh, err := g.GenerateStats(tracegen.Config{
				Map: md, Agents: j.agents, Ticks: *ticks, RoundTicks: *roundTicks,
				Seed: uint64(j.seed), NoJump: md.Flat, Params: pp,
			})
			name := fmt.Sprintf("n%d_s%d.trace", j.agents, j.seed)
			if err == nil {
				err = os.WriteFile(filepath.Join(*out, name), tr.Bytes(), 0o644)
			}
			if err != nil {
				mu.Lock()
				if firstErr == nil {
					firstErr = err
				}
				mu.Unlock()
				return
			}
			sum := sha256.Sum256(tr.Bytes())
			hashes[i] = hex.EncodeToString(sum[:]) + "  " + name
			mu.Lock()
			behaviors[name] = bh
			mu.Unlock()
		}(i, j)
	}
	wg.Wait()
	if firstErr != nil {
		fail(firstErr)
	}
	sort.Strings(hashes)
	manifest := filepath.Join(*out, "MANIFEST.sha256")
	if err := os.WriteFile(manifest, []byte(strings.Join(hashes, "\n")+"\n"), 0o644); err != nil {
		fail(err)
	}
	bj, err := json.MarshalIndent(behaviors, "", "  ")
	if err == nil {
		err = os.WriteFile(filepath.Join(*out, "BEHAVIOR.json"), append(bj, '\n'), 0o644)
	}
	if err != nil {
		fail(err)
	}
	fmt.Printf("%d traços em %s (mapa %08x, %d nós alcançáveis)\n", len(jobs), *out, md.Hash, g.Reachable)
}
