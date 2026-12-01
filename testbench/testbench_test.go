package testbench

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/maxb1906/socle/v2/discovery"
)

func startHP(t *testing.T) *SNMPAgent {
	t.Helper()
	recs, err := LoadSNMPRec("testdata/hp-m404.snmprec")
	if err != nil {
		t.Fatal(err)
	}
	a, err := StartSNMPAgent("127.0.0.1:0", recs, "public")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = a.Close() })
	return a
}

func TestSNMPAgentWithClient(t *testing.T) {
	a := startHP(t)
	for _, ver := range []string{"1", "2c"} {
		cfg := discovery.SNMPConfig{Version: ver, Community: "public", Port: a.Port(), Timeout: time.Second}
		c, err := discovery.DialSNMP(context.Background(), "127.0.0.1", cfg)
		if err != nil {
			t.Fatal(err)
		}
		si, err := c.System()
		if err != nil || !strings.HasPrefix(si.Descr, "HP ETHERNET") || si.ObjectID != "1.3.6.1.4.1.11.1" {
			t.Fatalf("v%s system: %+v %v", ver, si, err)
		}
		m, err := c.Get("1.3.6.1.2.1.43.11.1.1.9.1.1", "1.3.6.1.2.1.99.0")
		if err != nil || m["1.3.6.1.2.1.43.11.1.1.9.1.1"].Int != 8 || !m["1.3.6.1.2.1.99.0"].Missing {
			t.Fatalf("v%s get: %+v %v", ver, m, err)
		}
		w, err := c.Walk("1.3.6.1.2.1.43.8.2.1.10")
		if err != nil || len(w) != 2 || w[0].Int != -2 || w[1].Int != -3 {
			t.Fatalf("v%s walk: %+v %v", ver, w, err)
		}
		_ = c.Close()
	}
	// Communauté inconnue : aucune réponse.
	c, _ := discovery.DialSNMP(context.Background(), "127.0.0.1", discovery.SNMPConfig{Version: "2c", Community: "private", Port: a.Port(), Timeout: 300 * time.Millisecond})
	if _, err := c.System(); err == nil {
		t.Fatal("communauté inconnue acceptée")
	}
}

func TestParseSNMPRecErrors(t *testing.T) {
	if _, err := ParseSNMPRec(strings.NewReader("1.3.6|2|abc\n")); err == nil {
		t.Fatal("entier invalide accepté")
	}
	if _, err := ParseSNMPRec(strings.NewReader("1.3.6\n")); err == nil {
		t.Fatal("ligne invalide acceptée")
	}
}

func TestRawPJL(t *testing.T) {
	r, err := StartRaw("127.0.0.1:0", map[string]string{"@PJL INFO PAGECOUNT": "48213"})
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	c, err := net.Dial("tcp", r.Addr)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = io.WriteString(c, "\x1b%-12345X@PJL\r\n@PJL INFO PAGECOUNT\r\n")
	br := bufio.NewReader(c)
	_ = c.SetReadDeadline(time.Now().Add(2 * time.Second))
	resp, err := br.ReadString('\f')
	if err != nil || !strings.Contains(resp, "48213") {
		t.Fatalf("%q %v", resp, err)
	}
	_, _ = io.WriteString(c, "\x1b%-12345X")
	_ = c.Close()
	time.Sleep(100 * time.Millisecond)
	if j := r.Jobs(); len(j) != 1 || !strings.Contains(string(j[0]), "INFO PAGECOUNT") {
		t.Fatalf("flux non capturé: %q", j)
	}
}

func TestLPD(t *testing.T) {
	s, err := StartLPD("127.0.0.1:0", "lp")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	c, err := net.Dial("tcp", s.Addr)
	if err != nil {
		t.Fatal(err)
	}
	ack := func() {
		b := make([]byte, 1)
		if _, err := io.ReadFull(c, b); err != nil || b[0] != 0 {
			t.Fatalf("ack %v %v", b, err)
		}
	}
	fmt.Fprint(c, "\x02lp\n")
	ack()
	ctl := "Hposte\nPjdupont\nldfA001poste\n"
	fmt.Fprintf(c, "\x02%d cfA001poste\n", len(ctl))
	ack()
	fmt.Fprint(c, ctl+"\x00")
	ack()
	data := "Bonjour"
	fmt.Fprintf(c, "\x03%d dfA001poste\n", len(data))
	ack()
	fmt.Fprint(c, data+"\x00")
	ack()
	_ = c.Close()
	time.Sleep(100 * time.Millisecond)
	j := s.Jobs()
	if len(j) != 1 || string(j[0].Data) != "Bonjour" || !strings.Contains(j[0].Control, "Pjdupont") {
		t.Fatalf("%+v", j)
	}
}

func TestEmbeddedRecords(t *testing.T) {
	names := RecordNames()
	if len(names) < 4 {
		t.Fatal(names)
	}
	for _, n := range names {
		if recs, err := LoadRecord(n); err != nil || len(recs) == 0 {
			t.Errorf("%s : %v", n, err)
		}
	}
}
