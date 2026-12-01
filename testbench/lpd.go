package testbench

import (
	"bufio"
	"io"
	"net"
	"strconv"
	"strings"
	"sync"
)

// LPDJob est un travail reçu par le serveur LPD du banc.
type LPDJob struct {
	Queue   string
	Control string
	Data    []byte
}

// LPDServer implémente la réception de travaux (RFC 1179, commande 02) et
// l'état de file court (commande 03).
type LPDServer struct {
	Addr   string
	Queues map[string]bool // files acceptées (nil = toutes)
	ln     net.Listener
	mu     sync.Mutex
	jobs   []LPDJob
	wg     sync.WaitGroup
}

// StartLPD démarre le serveur.
func StartLPD(addr string, queues ...string) (*LPDServer, error) {
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return nil, err
	}
	s := &LPDServer{Addr: ln.Addr().String(), ln: ln}
	if len(queues) > 0 {
		s.Queues = map[string]bool{}
		for _, q := range queues {
			s.Queues[q] = true
		}
	}
	s.wg.Add(1)
	go s.serve()
	return s, nil
}

// Port renvoie le port d'écoute.
func (s *LPDServer) Port() int { return s.ln.Addr().(*net.TCPAddr).Port }

// Jobs renvoie les travaux reçus.
func (s *LPDServer) Jobs() []LPDJob {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]LPDJob(nil), s.jobs...)
}

// Close arrête le serveur.
func (s *LPDServer) Close() error { err := s.ln.Close(); s.wg.Wait(); return err }

func (s *LPDServer) serve() {
	defer s.wg.Done()
	for {
		c, err := s.ln.Accept()
		if err != nil {
			return
		}
		s.wg.Add(1)
		go func() { defer s.wg.Done(); defer func() { _ = c.Close() }(); s.handle(c) }()
	}
}

func (s *LPDServer) handle(c net.Conn) {
	br := bufio.NewReader(c)
	line, err := br.ReadString('\n')
	if err != nil || len(line) < 2 {
		return
	}
	cmd, queue := line[0], strings.TrimSpace(strings.Fields(line[1:] + " ")[0])
	if s.Queues != nil && !s.Queues[queue] {
		_, _ = c.Write([]byte{1})
		return
	}
	switch cmd {
	case 0x03, 0x04:
		_, _ = io.WriteString(c, "no entries\n")
		return
	case 0x02:
	default:
		_, _ = c.Write([]byte{1})
		return
	}
	_, _ = c.Write([]byte{0})
	job := LPDJob{Queue: queue}
	for {
		sub, err := br.ReadString('\n')
		if err != nil {
			break
		}
		f := strings.Fields(sub[1:])
		if len(f) < 2 || (sub[0] != 0x02 && sub[0] != 0x03) {
			_, _ = c.Write([]byte{1})
			return
		}
		n, err := strconv.Atoi(f[0])
		if err != nil || n < 0 || n > 64<<20 {
			_, _ = c.Write([]byte{1})
			return
		}
		_, _ = c.Write([]byte{0})
		data := make([]byte, n+1) // + octet nul final
		if _, err := io.ReadFull(br, data); err != nil {
			return
		}
		if sub[0] == 0x02 {
			job.Control = string(data[:n])
		} else {
			job.Data = data[:n]
		}
		_, _ = c.Write([]byte{0})
	}
	s.mu.Lock()
	s.jobs = append(s.jobs, job)
	s.mu.Unlock()
}
