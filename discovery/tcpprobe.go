package discovery

import (
	"context"
	"net"
	"sort"
	"strconv"
	"sync"
	"time"
)

// PrinterPorts sont les ports caractéristiques des imprimantes.
var PrinterPorts = []int{9100, 631, 515, 443, 80}

// HostPorts est le résultat d'une sonde TCP.
type HostPorts struct {
	Host  string        `json:"host"`
	Open  []int         `json:"open"`
	RTT   time.Duration `json:"rtt"`
	Alive bool          `json:"alive"`
}

// ProbeTCP teste les ports d'une liste d'hôtes avec débit et parallélisme
// bornés. Un hôte qui refuse activement une connexion est considéré vivant.
func ProbeTCP(ctx context.Context, hosts []string, ports []int, p Profile, progress func(done, total int)) []HostPorts {
	lim := NewLimiter(p.Rate)
	defer lim.Stop()
	if p.Concurrency <= 0 {
		p.Concurrency = 16
	}
	type job struct {
		host string
		port int
	}
	jobs := make(chan job)
	res := map[string]*HostPorts{}
	var mu sync.Mutex
	var wg sync.WaitGroup
	total := len(hosts) * len(ports)
	done := 0
	for i := 0; i < p.Concurrency; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := range jobs {
				t0 := time.Now()
				d := net.Dialer{Timeout: p.Timeout}
				c, err := d.DialContext(ctx, "tcp", net.JoinHostPort(j.host, strconv.Itoa(j.port)))
				rtt := time.Since(t0)
				mu.Lock()
				hp := res[j.host]
				if err == nil {
					_ = c.Close()
					hp.Open = append(hp.Open, j.port)
					hp.Alive = true
					if hp.RTT == 0 || rtt < hp.RTT {
						hp.RTT = rtt
					}
				} else if isRefused(err) {
					hp.Alive = true
				}
				done++
				if progress != nil {
					progress(done, total)
				}
				mu.Unlock()
			}
		}()
	}
	for _, h := range hosts {
		res[h] = &HostPorts{Host: h}
	}
loop:
	for _, h := range hosts {
		for _, port := range ports {
			if lim.Wait(ctx) != nil {
				break loop
			}
			select {
			case jobs <- job{h, port}:
			case <-ctx.Done():
				break loop
			}
		}
	}
	close(jobs)
	wg.Wait()
	out := make([]HostPorts, 0, len(hosts))
	for _, h := range hosts {
		hp := res[h]
		sort.Ints(hp.Open)
		out = append(out, *hp)
	}
	return out
}
