package testbench

import (
	"bytes"
	"errors"
	"io"
	"net"
	"strings"
	"sync"
	"time"
)

// RawListener simule le port 9100 (AppSocket/JetDirect) : il capture les
// flux reçus et répond aux requêtes PJL INFO/USTATUS si des réponses sont
// configurées.
type RawListener struct {
	Addr string
	// PJL associe une commande (ex. "@PJL INFO ID") à la réponse renvoyée.
	PJL  map[string]string
	ln   net.Listener
	mu   sync.Mutex
	jobs [][]byte
	wg   sync.WaitGroup
}

// StartRaw démarre l'écouteur.
func StartRaw(addr string, pjl map[string]string) (*RawListener, error) {
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return nil, err
	}
	r := &RawListener{Addr: ln.Addr().String(), ln: ln, PJL: pjl}
	r.wg.Add(1)
	go r.serve()
	return r, nil
}

// Port renvoie le port d'écoute.
func (r *RawListener) Port() int { return r.ln.Addr().(*net.TCPAddr).Port }

// Jobs renvoie les flux capturés.
func (r *RawListener) Jobs() [][]byte {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([][]byte(nil), r.jobs...)
}

// Close arrête l'écouteur.
func (r *RawListener) Close() error { err := r.ln.Close(); r.wg.Wait(); return err }

func (r *RawListener) serve() {
	defer r.wg.Done()
	for {
		c, err := r.ln.Accept()
		if err != nil {
			return
		}
		r.wg.Add(1)
		go func() {
			defer r.wg.Done()
			defer func() { _ = c.Close() }()
			var buf bytes.Buffer
			tmp := make([]byte, 32768)
			for {
				_ = c.SetReadDeadline(time.Now().Add(3 * time.Second))
				n, err := c.Read(tmp)
				if n > 0 {
					buf.Write(tmp[:n])
					r.answerPJL(c, tmp[:n])
				}
				if err != nil {
					if !errors.Is(err, io.EOF) && buf.Len() == 0 {
						return
					}
					break
				}
			}
			r.mu.Lock()
			r.jobs = append(r.jobs, buf.Bytes())
			r.mu.Unlock()
		}()
	}
}

func (r *RawListener) answerPJL(w io.Writer, chunk []byte) {
	for _, line := range strings.Split(string(chunk), "\n") {
		line = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line), "\x1b%-12345X"))
		if resp, ok := r.PJL[strings.ToUpper(line)]; ok {
			// Réponse PJL : écho de la commande puis données, terminées par FF.
			_, _ = io.WriteString(w, line+"\r\n"+resp+"\r\n\f")
		}
	}
}
