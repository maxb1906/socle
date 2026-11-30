// Package journal est le journal des actions chaîné de la suite (même
// principe que journal.jsonl de Scellé) : chaque ligne contient l'entrée
// et le SHA-256 de ses octets exacts, et chaque entrée porte l'empreinte de
// la précédente. Supprimer, modifier ou réordonner une ligne casse la chaîne.
package journal

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"time"
)

// Genesis est l'empreinte « précédente » de la première entrée.
var Genesis = strings.Repeat("0", 64)

// Entry est une action consignée.
type Entry struct {
	Seq    int               `json:"seq"`
	Time   string            `json:"ts"` // RFC 3339 UTC
	Actor  string            `json:"actor,omitempty"`
	From   string            `json:"from,omitempty"`   // machine d'où l'action est lancée
	Target string            `json:"target,omitempty"` // machine visée
	Action string            `json:"action"`
	Tool   string            `json:"tool,omitempty"`
	Result string            `json:"result,omitempty"` // ok, error, skipped…
	SHA256 string            `json:"sha256,omitempty"`
	Path   string            `json:"path,omitempty"`
	Detail map[string]string `json:"detail,omitempty"`
	Prev   string            `json:"prev"`
}

type line struct {
	Entry json.RawMessage `json:"entry"`
	Hash  string          `json:"hash"`
}

// Journal ajoute des entrées à un fichier JSON Lines, synchronisé ligne à ligne.
type Journal struct {
	mu   sync.Mutex
	f    *os.File
	now  func() time.Time
	last string
	seq  int
	path string
}

// Open ouvre (ou crée) le journal path et reprend sa chaîne, après vérification.
func Open(path string) (*Journal, error) {
	j := &Journal{now: time.Now, last: Genesis, path: path}
	if f, err := os.Open(path); err == nil {
		entries, head, verr := Verify(f)
		f.Close()
		if verr != nil {
			return nil, fmt.Errorf("journal %s: %w", path, verr)
		}
		j.last, j.seq = head, len(entries)
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return nil, err
	}
	j.f = f
	return j, nil
}

// SetClock remplace l'horloge (tests).
func (j *Journal) SetClock(now func() time.Time) { j.now = now }

// Path renvoie le chemin du fichier.
func (j *Journal) Path() string { return j.path }

// Head renvoie l'empreinte de la dernière entrée.
func (j *Journal) Head() string { j.mu.Lock(); defer j.mu.Unlock(); return j.last }

// Append consigne une entrée (Seq, Time et Prev sont remplis).
func (j *Journal) Append(e Entry) (Entry, error) {
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.f == nil {
		return e, errors.New("journal closed")
	}
	j.seq++
	e.Seq = j.seq
	if e.Time == "" {
		e.Time = j.now().UTC().Format(time.RFC3339Nano)
	}
	e.Prev = j.last
	raw, err := json.Marshal(e)
	if err != nil {
		return e, err
	}
	sum := sha256.Sum256(raw)
	h := hex.EncodeToString(sum[:])
	b, _ := json.Marshal(line{Entry: raw, Hash: h})
	if _, err := j.f.Write(append(b, '\n')); err != nil {
		return e, err
	}
	_ = j.f.Sync()
	j.last = h
	return e, nil
}

// Close ferme le fichier.
func (j *Journal) Close() error {
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.f == nil {
		return nil
	}
	err := j.f.Close()
	j.f = nil
	return err
}

// Verify vérifie la chaîne et renvoie les entrées et l'empreinte de tête.
func Verify(r io.Reader) ([]Entry, string, error) {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 1<<20), 16<<20)
	prev := Genesis
	var out []Entry
	n := 0
	for sc.Scan() {
		n++
		if len(bytes.TrimSpace(sc.Bytes())) == 0 {
			continue
		}
		var l line
		if err := json.Unmarshal(sc.Bytes(), &l); err != nil {
			return out, prev, fmt.Errorf("line %d: %w", n, err)
		}
		sum := sha256.Sum256(l.Entry)
		if hex.EncodeToString(sum[:]) != l.Hash {
			return out, prev, fmt.Errorf("line %d: hash mismatch (entry altered)", n)
		}
		var e Entry
		if err := json.Unmarshal(l.Entry, &e); err != nil {
			return out, prev, fmt.Errorf("line %d: %w", n, err)
		}
		if e.Prev != prev {
			return out, prev, fmt.Errorf("line %d: chain broken (line removed or reordered)", n)
		}
		if e.Seq != len(out)+1 {
			return out, prev, fmt.Errorf("line %d: unexpected sequence %d", n, e.Seq)
		}
		out = append(out, e)
		prev = l.Hash
	}
	return out, prev, sc.Err()
}

// VerifyFile vérifie le journal path.
func VerifyFile(path string) ([]Entry, string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, "", err
	}
	defer f.Close()
	return Verify(f)
}
