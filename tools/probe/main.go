// Command probe é a sonda UDP da bancada (METODOLOGIA.md, 3.5.5): mede o
// atraso e a perda realizados por sentido.
//
//	probe -echo :7790                                   (junto do servidor)
//	probe -target 172.17.0.2:7790 -n 200 -json out.json (no lado dos agentes)
//
// Cada datagrama leva seq e o instante de envio; o eco devolve o instante de
// chegada e o de resposta. Os dois lados usam CLOCK_MONOTONIC do kernel, que
// é o mesmo para o hospedeiro e o contêiner (mesma máquina), então o atraso de
// cada sentido é medido diretamente. No fim, o cliente pede ao eco a lista de
// seqs recebidos, para separar a perda de subida da de descida.
package main

import (
	"encoding/binary"
	"encoding/json"
	"flag"
	"fmt"
	"math"
	"net"
	"os"
	"sort"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

const (
	kindPing   = 1
	kindPong   = 2
	kindReport = 3
	kindBitmap = 4
	pingSize   = 32
)

var le = binary.LittleEndian

// mono devolve CLOCK_MONOTONIC em ns (comum a todos os processos da máquina).
func mono() int64 {
	var ts syscall.Timespec
	syscall.Syscall(syscall.SYS_CLOCK_GETTIME, 1, uintptr(unsafe.Pointer(&ts)), 0)
	return ts.Sec*1e9 + ts.Nsec
}

func echo(addr string) error {
	la, err := net.ResolveUDPAddr("udp", addr)
	if err != nil {
		return err
	}
	c, err := net.ListenUDP("udp", la)
	if err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "probe: eco em %s\n", c.LocalAddr())
	var mu sync.Mutex
	seen := map[string]map[uint32]bool{} // por remetente
	buf := make([]byte, 2048)
	for {
		n, from, err := c.ReadFromUDPAddrPort(buf)
		if err != nil {
			return err
		}
		recv := mono()
		if n < 8 {
			continue
		}
		key := from.String()
		switch buf[0] {
		case kindPing:
			if n != pingSize {
				continue
			}
			seq := le.Uint32(buf[4:])
			mu.Lock()
			if seen[key] == nil {
				seen[key] = map[uint32]bool{}
			}
			seen[key][seq] = true
			mu.Unlock()
			out := make([]byte, pingSize)
			copy(out, buf[:pingSize])
			out[0] = kindPong
			le.PutUint64(out[16:], uint64(recv))
			le.PutUint64(out[24:], uint64(mono()))
			c.WriteToUDPAddrPort(out, from)
		case kindReport:
			total := le.Uint32(buf[4:])
			bm := make([]byte, 8+(total+7)/8)
			bm[0] = kindBitmap
			le.PutUint32(bm[4:], total)
			mu.Lock()
			for s := range seen[key] {
				if s < total {
					bm[8+s/8] |= 1 << (s % 8)
				}
			}
			delete(seen, key)
			mu.Unlock()
			for i := 0; i < 5; i++ { // o relatório também atravessa a rede emulada
				c.WriteToUDPAddrPort(bm, from)
			}
		}
	}
}

type Dir struct {
	Sent, Received int
	Loss           float64
	MeanMs, StdMs  float64
	P50Ms, P95Ms   float64
	MinMs, MaxMs   float64
}

type Result struct {
	Target     string
	Packets    int
	IntervalMs float64
	Up, Down   Dir
	RTTMeanMs  float64
	RTTStdMs   float64
	RTTP95Ms   float64
	Reordered  int // pongs que chegaram depois de um seq maior
	SendErrors int // pings que o sistema recusou enviar (não são perda de rede)
}

func stats(v []float64, sent, recv int) Dir {
	d := Dir{Sent: sent, Received: recv}
	if sent > 0 {
		d.Loss = 1 - float64(recv)/float64(sent)
	}
	if len(v) == 0 {
		return d
	}
	sort.Float64s(v)
	var s, s2 float64
	for _, x := range v {
		s += x
		s2 += x * x
	}
	n := float64(len(v))
	d.MeanMs = s / n
	d.StdMs = math.Sqrt(math.Max(0, s2/n-d.MeanMs*d.MeanMs))
	d.P50Ms = v[int(0.5*(n-1))]
	d.P95Ms = v[int(0.95*(n-1))]
	d.MinMs, d.MaxMs = v[0], v[len(v)-1]
	return d
}

func client(target string, n int, interval time.Duration, wait time.Duration) (Result, error) {
	ra, err := net.ResolveUDPAddr("udp", target)
	if err != nil {
		return Result{}, err
	}
	c, err := net.DialUDP("udp", nil, ra)
	if err != nil {
		return Result{}, err
	}
	defer c.Close()
	if err := c.SetReadBuffer(4 << 20); err != nil {
		return Result{}, fmt.Errorf("buffer de recepção: %w", err)
	}
	type pong struct{ sent, echoRecv, echoSend, back int64 }
	pongs := make([]*pong, n)
	var mu sync.Mutex
	var bitmap []byte
	done := make(chan struct{})
	reordered, maxSeq := 0, -1
	go func() {
		defer close(done)
		buf := make([]byte, 4096)
		for {
			k, err := c.Read(buf)
			if err != nil {
				return
			}
			back := mono()
			mu.Lock()
			switch {
			case buf[0] == kindPong && k == pingSize:
				seq := int(le.Uint32(buf[4:]))
				if seq < n && pongs[seq] == nil {
					pongs[seq] = &pong{int64(le.Uint64(buf[8:])), int64(le.Uint64(buf[16:])), int64(le.Uint64(buf[24:])), back}
					if seq < maxSeq {
						reordered++
					} else {
						maxSeq = seq
					}
				}
			case buf[0] == kindBitmap && bitmap == nil:
				bitmap = append([]byte(nil), buf[:k]...)
			}
			mu.Unlock()
		}
	}()
	pkt := make([]byte, pingSize)
	start := time.Now()
	sendErrs := 0
	var firstSendErr error
	for i := 0; i < n; i++ {
		for d := time.Until(start.Add(time.Duration(i) * interval)); d > 0; d = time.Until(start.Add(time.Duration(i) * interval)) {
			if d > time.Millisecond {
				time.Sleep(d - time.Millisecond)
			}
		}
		pkt[0] = kindPing
		le.PutUint32(pkt[4:], uint32(i))
		le.PutUint64(pkt[8:], uint64(mono()))
		if _, err := c.Write(pkt); err != nil {
			sendErrs++
			if firstSendErr == nil {
				firstSendErr = err
			}
		}
	}
	time.Sleep(wait)
	rep := make([]byte, 8)
	rep[0] = kindReport
	le.PutUint32(rep[4:], uint32(n))
	for i := 0; i < 20; i++ {
		mu.Lock()
		got := bitmap != nil
		mu.Unlock()
		if got {
			break
		}
		_, _ = c.Write(rep) // falha aqui é repetida; sem relatório, o erro sai abaixo
		time.Sleep(wait / 4)
	}
	c.Close()
	<-done
	mu.Lock()
	defer mu.Unlock()
	if sendErrs > 0 {
		return Result{}, fmt.Errorf("%d de %d pings não foram enviados (primeiro erro: %w); a perda medida não seria só da rede", sendErrs, n, firstSendErr)
	}
	if bitmap == nil {
		return Result{}, fmt.Errorf("o eco em %s não devolveu o relatório (eco fora do ar ou rede perdendo tudo)", target)
	}
	echoed := func(s int) bool { return bitmap[8+s/8]&(1<<(s%8)) != 0 }
	var up, down, rtt []float64
	upRecv, downRecv := 0, 0
	for s := 0; s < n; s++ {
		if echoed(s) {
			upRecv++
		}
		if p := pongs[s]; p != nil {
			downRecv++
			up = append(up, float64(p.echoRecv-p.sent)/1e6)
			down = append(down, float64(p.back-p.echoSend)/1e6)
			rtt = append(rtt, float64(p.back-p.sent-(p.echoSend-p.echoRecv))/1e6)
		}
	}
	r := Result{Target: target, Packets: n, IntervalMs: float64(interval) / 1e6,
		Up: stats(up, n, upRecv), Down: stats(down, upRecv, downRecv), Reordered: reordered, SendErrors: sendErrs}
	rs := stats(rtt, n, downRecv)
	r.RTTMeanMs, r.RTTStdMs, r.RTTP95Ms = rs.MeanMs, rs.StdMs, rs.P95Ms
	return r, nil
}

func main() {
	echoAddr := flag.String("echo", "", "roda o eco neste endereço")
	target := flag.String("target", "", "endereço do eco")
	n := flag.Int("n", 200, "datagramas")
	interval := flag.Duration("interval", 15625*time.Microsecond, "intervalo entre datagramas")
	wait := flag.Duration("wait", time.Second, "espera pelos últimos ecos")
	out := flag.String("json", "", "grava o resultado em JSON")
	flag.Parse()
	if *echoAddr != "" {
		if err := echo(*echoAddr); err != nil {
			fmt.Fprintln(os.Stderr, "probe:", err)
			os.Exit(1)
		}
		return
	}
	if *target == "" {
		fmt.Fprintln(os.Stderr, "uso: probe -echo ADDR | probe -target ADDR [-n 200] [-json out]")
		os.Exit(2)
	}
	r, err := client(*target, *n, *interval, *wait)
	if err != nil {
		fmt.Fprintln(os.Stderr, "probe:", err)
		os.Exit(1)
	}
	fmt.Printf("sonda %s: %d datagramas a cada %.3f ms\n", r.Target, r.Packets, r.IntervalMs)
	for _, d := range []struct {
		name string
		d    Dir
	}{{"subida", r.Up}, {"descida", r.Down}} {
		fmt.Printf("  %-8s atraso médio %.2f ms, σ %.2f ms, P95 %.2f ms; perda %.2f%% (%d de %d)\n",
			d.name, d.d.MeanMs, d.d.StdMs, d.d.P95Ms, 100*d.d.Loss, d.d.Sent-d.d.Received, d.d.Sent)
	}
	fmt.Printf("  RTT médio %.2f ms, σ %.2f ms; %d fora de ordem\n", r.RTTMeanMs, r.RTTStdMs, r.Reordered)
	if *out != "" {
		b, err := json.MarshalIndent(r, "", "  ")
		if err == nil {
			err = os.WriteFile(*out, append(b, '\n'), 0o644)
		}
		if err != nil {
			fmt.Fprintln(os.Stderr, "probe: gravando", *out+":", err)
			os.Exit(1)
		}
	}
}
