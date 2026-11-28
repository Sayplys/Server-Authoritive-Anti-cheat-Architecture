// Command netemu é um emulador de rede UDP em espaço de usuário, para
// desenvolvimento e para a mini-campanha sem privilégio de root. A coleta
// oficial usa tc/netem com IFB (bench/netem.sh; METODOLOGIA.md, 3.5).
//
// Mesmo modelo de canal do netem configurado na metodologia (3.5.1): por
// sentido, atraso normal (µ, σ), truncado em zero, e perda Bernoulli
// independente, decidida na chegada; atraso e perda independentes; cada
// pacote sai na sua hora, então há reordenação (como o tfifo). Diferença
// declarada: aqui o jitter também é semeado.
//
//	netemu -listen 127.0.0.1:7777 -server 127.0.0.1:7778 \
//	       -up 25ms,5ms,1% -down 25ms,5ms,1% -seed 1 [-pcap dir]
//
// Com -pcap, grava duas capturas no formato libpcap (IPv4/UDP em
// LINKTYPE_RAW): client.pcap (o que os clientes enviam e recebem) e
// server.pcap (o que o servidor recebe e envia), para analysis/pcap_pair.py
// medir atraso e perda realizados como faria com o tcpdump nas duas pontas.
package main

import (
	"container/heap"
	"encoding/binary"
	"flag"
	"fmt"
	"math"
	"math/rand/v2"
	"net"
	"net/netip"
	"os"
	"os/signal"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
)

// Profile é o canal de um sentido.
type Profile struct {
	Delay, Jitter time.Duration
	Loss          float64 // 0..1
}

func parseProfile(s string) (Profile, error) {
	f := strings.Split(s, ",")
	if len(f) != 3 {
		return Profile{}, fmt.Errorf("perfil %q: use atraso,jitter,perda%% (ex.: 25ms,5ms,1%%)", s)
	}
	d, err := time.ParseDuration(f[0])
	if err != nil {
		return Profile{}, err
	}
	j, err := time.ParseDuration(f[1])
	if err != nil {
		return Profile{}, err
	}
	l, err := strconv.ParseFloat(strings.TrimSuffix(f[2], "%"), 64)
	if err != nil || l < 0 || l > 100 {
		return Profile{}, fmt.Errorf("perda %q", f[2])
	}
	return Profile{Delay: d, Jitter: j, Loss: l / 100}, nil
}

type pkt struct {
	at   time.Time
	data []byte
	send func([]byte)
	seq  uint64
}

type pq []*pkt

func (q pq) Len() int { return len(q) }
func (q pq) Less(i, j int) bool {
	if q[i].at.Equal(q[j].at) {
		return q[i].seq < q[j].seq
	}
	return q[i].at.Before(q[j].at)
}
func (q pq) Swap(i, j int) { q[i], q[j] = q[j], q[i] }
func (q *pq) Push(x any)   { *q = append(*q, x.(*pkt)) }
func (q *pq) Pop() any     { o := *q; n := len(o); x := o[n-1]; *q = o[:n-1]; return x }
func (q pq) Peek() *pkt    { return q[0] }

// Link é um sentido do canal: sorteia perda e atraso e entrega na hora.
type Link struct {
	p          Profile
	rng        *rand.Rand
	mu         sync.Mutex
	q          pq
	wake       chan struct{}
	n          uint64
	Sent, Lost uint64
}

func newLink(p Profile, seed uint64) *Link {
	return &Link{p: p, rng: rand.New(rand.NewPCG(seed, seed^0x9E3779B97F4A7C15)), wake: make(chan struct{}, 1)}
}

// Submit recebe um pacote no instante now; devolve false se perdido.
func (l *Link) Submit(now time.Time, data []byte, send func([]byte)) bool {
	l.mu.Lock()
	if l.p.Loss > 0 && l.rng.Float64() < l.p.Loss {
		l.Lost++
		l.mu.Unlock()
		return false
	}
	d := float64(l.p.Delay) + l.rng.NormFloat64()*float64(l.p.Jitter)
	if d < 0 {
		d = 0
	}
	l.n++
	heap.Push(&l.q, &pkt{at: now.Add(time.Duration(d)), data: data, send: send, seq: l.n})
	l.mu.Unlock()
	select {
	case l.wake <- struct{}{}:
	default:
	}
	return true
}

// Run entrega os pacotes em ordem de horário (espera ativa no último 1 ms).
func (l *Link) Run(stop <-chan struct{}) {
	for {
		l.mu.Lock()
		var next *pkt
		if len(l.q) > 0 {
			next = l.q.Peek()
		}
		l.mu.Unlock()
		if next == nil {
			select {
			case <-l.wake:
				continue
			case <-stop:
				return
			}
		}
		d := time.Until(next.at)
		if d > time.Millisecond {
			t := time.NewTimer(d - time.Millisecond)
			select {
			case <-t.C:
			case <-l.wake: // pode ter chegado um pacote mais cedo
				t.Stop()
			case <-stop:
				t.Stop()
				return
			}
			continue
		}
		for time.Now().Before(next.at) {
			runtime.Gosched()
		}
		l.mu.Lock()
		p := heap.Pop(&l.q).(*pkt)
		l.Sent++
		l.mu.Unlock()
		p.send(p.data)
	}
}

// pcapWriter grava pacotes IPv4/UDP em LINKTYPE_RAW (101).
type pcapWriter struct {
	mu   sync.Mutex
	f    *os.File
	b    []byte
	err  error // primeiro erro de escrita; depois dele o arquivo está truncado
	path string
}

func newPcap(path string) (*pcapWriter, error) {
	f, err := os.Create(path)
	if err != nil {
		return nil, err
	}
	h := make([]byte, 24)
	binary.LittleEndian.PutUint32(h[0:], 0xa1b23c4d) // nanossegundos
	binary.LittleEndian.PutUint16(h[4:], 2)
	binary.LittleEndian.PutUint16(h[6:], 4)
	binary.LittleEndian.PutUint32(h[16:], 65535)
	binary.LittleEndian.PutUint32(h[20:], 101)
	if _, err = f.Write(h); err != nil {
		f.Close()
		return nil, fmt.Errorf("cabeçalho de %s: %w", path, err)
	}
	return &pcapWriter{f: f, path: path}, nil
}

func (w *pcapWriter) Write(t time.Time, src, dst netip.AddrPort, payload []byte) {
	if w == nil {
		return
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.err != nil {
		return
	}
	n := 28 + len(payload)
	b := w.b[:0]
	ns := t.UnixNano()
	b = binary.LittleEndian.AppendUint32(b, uint32(ns/1e9))
	b = binary.LittleEndian.AppendUint32(b, uint32(ns%1e9))
	b = binary.LittleEndian.AppendUint32(b, uint32(n))
	b = binary.LittleEndian.AppendUint32(b, uint32(n))
	ip := [20]byte{0x45, 0, byte(n >> 8), byte(n), 0, 0, 0x40, 0, 64, 17}
	s4, d4 := src.Addr().As4(), dst.Addr().As4()
	copy(ip[12:], s4[:])
	copy(ip[16:], d4[:])
	b = append(b, ip[:]...)
	b = binary.BigEndian.AppendUint16(b, src.Port())
	b = binary.BigEndian.AppendUint16(b, dst.Port())
	b = binary.BigEndian.AppendUint16(b, uint16(8+len(payload)))
	b = append(b, 0, 0)
	b = append(b, payload...)
	w.b = b
	if _, err := w.f.Write(b); err != nil {
		w.err = err
	}
}

// Close fecha o arquivo. Se alguma escrita falhou, renomeia-o para
// .incompleto, para que a análise não leia um PCAP truncado como completo.
func (w *pcapWriter) Close() error {
	if w == nil {
		return nil
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	err := w.err
	if cerr := w.f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		if rerr := os.Rename(w.path, w.path+".incompleto"); rerr != nil {
			return fmt.Errorf("%s: %w (e ao renomear: %v)", w.path, err, rerr)
		}
		return fmt.Errorf("%s: %w; renomeado para .incompleto", w.path, err)
	}
	return nil
}

func main() {
	listen := flag.String("listen", "127.0.0.1:7777", "endereço onde os clientes se conectam")
	server := flag.String("server", "127.0.0.1:7778", "endereço do servidor")
	upS := flag.String("up", "0ms,0ms,0%", "subida (cliente → servidor): atraso,jitter,perda")
	downS := flag.String("down", "0ms,0ms,0%", "descida (servidor → cliente)")
	seed := flag.Uint64("seed", 1, "semente da perda e do jitter")
	pcapDir := flag.String("pcap", "", "pasta para client.pcap e server.pcap")
	flag.Parse()
	fail := func(err error) { fmt.Fprintln(os.Stderr, "netemu:", err); os.Exit(2) }
	up, err := parseProfile(*upS)
	if err != nil {
		fail(err)
	}
	down, err := parseProfile(*downS)
	if err != nil {
		fail(err)
	}
	srv, err := net.ResolveUDPAddr("udp", *server)
	if err != nil {
		fail(err)
	}
	la, err := net.ResolveUDPAddr("udp", *listen)
	if err != nil {
		fail(err)
	}
	front, err := net.ListenUDP("udp", la)
	if err != nil {
		fail(err)
	}
	if err := front.SetReadBuffer(8 << 20); err != nil {
		fail(err)
	}
	if err := front.SetWriteBuffer(8 << 20); err != nil {
		fail(err)
	}
	var cp, sp *pcapWriter
	if *pcapDir != "" {
		if err := os.MkdirAll(*pcapDir, 0o755); err != nil {
			fail(err)
		}
		if cp, err = newPcap(*pcapDir + "/client.pcap"); err != nil {
			fail(err)
		}
		if sp, err = newPcap(*pcapDir + "/server.pcap"); err != nil {
			fail(err)
		}
	}
	upL, downL := newLink(up, *seed), newLink(down, *seed+1)
	stop := make(chan struct{})
	go upL.Run(stop)
	go downL.Run(stop)

	frontAddr := front.LocalAddr().(*net.UDPAddr).AddrPort()
	srvAddr := srv.AddrPort()
	// fwdErr conta datagramas que o netemu não conseguiu repassar: somem
	// fora do modelo de canal, então são relatados à parte da perda emulada.
	var fwdErr atomic.Uint64
	var mu sync.Mutex
	back := map[netip.AddrPort]*net.UDPConn{}
	// backFor abre, para cada cliente, um socket próprio até o servidor,
	// que assim vê um endereço por cliente.
	backFor := func(client netip.AddrPort) *net.UDPConn {
		mu.Lock()
		defer mu.Unlock()
		if c := back[client]; c != nil {
			return c
		}
		c, err := net.DialUDP("udp", nil, srv)
		if err != nil {
			return nil
		}
		if err := c.SetReadBuffer(1 << 20); err != nil {
			c.Close()
			return nil
		}
		back[client] = c
		mine := c.LocalAddr().(*net.UDPAddr).AddrPort()
		go func() {
			buf := make([]byte, 2048)
			for {
				n, err := c.Read(buf)
				if err != nil {
					return
				}
				now := time.Now()
				data := append([]byte(nil), buf[:n]...)
				sp.Write(now, srvAddr, mine, data)
				downL.Submit(now, data, func(b []byte) {
					cp.Write(time.Now(), frontAddr, client, b)
					if _, err := front.WriteToUDPAddrPort(b, client); err != nil {
						fwdErr.Add(1)
					}
				})
			}
		}()
		return c
	}

	go func() {
		buf := make([]byte, 2048)
		for {
			n, from, err := front.ReadFromUDPAddrPort(buf)
			if err != nil {
				return
			}
			now := time.Now()
			data := append([]byte(nil), buf[:n]...)
			cp.Write(now, from, frontAddr, data)
			c := backFor(from)
			if c == nil {
				fwdErr.Add(1)
				continue
			}
			mine := c.LocalAddr().(*net.UDPAddr).AddrPort()
			upL.Submit(now, data, func(b []byte) {
				sp.Write(time.Now(), mine, srvAddr, b)
				if _, err := c.Write(b); err != nil {
					fwdErr.Add(1)
				}
			})
		}
	}()

	fmt.Fprintf(os.Stderr, "netemu: %s → %s, subida %v ±%v %.1f%%, descida %v ±%v %.1f%%, semente %d\n",
		*listen, *server, up.Delay, up.Jitter, up.Loss*100, down.Delay, down.Jitter, down.Loss*100, *seed)
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	<-sig
	close(stop)
	front.Close()
	fmt.Fprintf(os.Stderr, "netemu: subida %d entregues, %d perdidos (%.2f%%); descida %d entregues, %d perdidos (%.2f%%); %d falhas de repasse\n",
		upL.Sent, upL.Lost, pctOf(upL.Lost, upL.Sent+upL.Lost), downL.Sent, downL.Lost, pctOf(downL.Lost, downL.Sent+downL.Lost), fwdErr.Load())
	bad := fwdErr.Load() > 0
	for _, w := range []*pcapWriter{cp, sp} {
		if err := w.Close(); err != nil {
			fmt.Fprintln(os.Stderr, "netemu: PCAP:", err)
			bad = true
		}
	}
	if bad {
		os.Exit(1)
	}
}

func pctOf(a, b uint64) float64 {
	if b == 0 {
		return math.NaN()
	}
	return 100 * float64(a) / float64(b)
}
