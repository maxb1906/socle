// Package report définit le contrat commun des suites Casse, Géomètre et
// Établi : rapport JSON au schéma versionné, rendu HTML autonome, résumé
// « ticket » copiable et codes de sortie normalisés.
//
// Le paquet n'importe aucune pile réseau (il est utilisé par Feuillet).
package report

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"sort"
	"time"
)

// SchemaVersion est la version du schéma JSON (pkg/report/schema).
// Incrémenter la mineure pour un ajout compatible, la majeure sinon.
const SchemaVersion = "1.0"

// SchemaID identifie le schéma dans les rapports produits.
const SchemaID = "https://suites.local/schema/report-v1.json"

// Severity classe un constat.
type Severity string

// Sévérités, de la plus faible à la plus forte.
const (
	SevOK       Severity = "ok"       // vérification réussie
	SevInfo     Severity = "info"     // information neutre
	SevWarning  Severity = "warning"  // dégradé, à surveiller
	SevProblem  Severity = "problem"  // dysfonctionnement avéré
	SevCritical Severity = "critical" // bloquant ou risque de sécurité
)

// Rank donne un ordre numérique aux sévérités.
func (s Severity) Rank() int {
	switch s {
	case SevOK:
		return 0
	case SevInfo:
		return 1
	case SevWarning:
		return 2
	case SevProblem:
		return 3
	case SevCritical:
		return 4
	}
	return 1
}

// Valid indique si la sévérité est connue.
func (s Severity) Valid() bool {
	switch s {
	case SevOK, SevInfo, SevWarning, SevProblem, SevCritical:
		return true
	}
	return false
}

// Finding est un constat factuel.
type Finding struct {
	Code        string            `json:"code"`                  // identifiant stable, ex. "presse.supply.low"
	Severity    Severity          `json:"severity"`              // sévérité
	Title       string            `json:"title"`                 // titre localisé
	Detail      string            `json:"detail,omitempty"`      // explication localisée
	Remediation string            `json:"remediation,omitempty"` // piste de résolution localisée
	Subject     string            `json:"subject,omitempty"`     // objet concerné (imprimante, port, écran…)
	Evidence    map[string]string `json:"evidence,omitempty"`    // preuves brutes (OID, valeurs…)
	Source      string            `json:"source,omitempty"`      // origine (snmp, ipp, registre…)
	NeedsAdmin  bool              `json:"needs_admin,omitempty"` // vérification incomplète faute de droits
}

// Table est une section tabulaire du rapport.
type Table struct {
	Columns []string   `json:"columns"`
	Rows    [][]string `json:"rows"`
}

// Section regroupe un pan du diagnostic, rendu en HTML.
type Section struct {
	ID       string      `json:"id"`
	Title    string      `json:"title"`
	Text     string      `json:"text,omitempty"`
	KV       [][2]string `json:"kv,omitempty"`
	Tables   []Table     `json:"tables,omitempty"`
	Children []Section   `json:"children,omitempty"`
}

// Action est une entrée du journal d'actions (voir pkg/safety).
type Action struct {
	Time    time.Time `json:"time"`
	Tool    string    `json:"tool"`
	Plan    string    `json:"plan"`
	Action  string    `json:"action"`
	Phase   string    `json:"phase"` // simulated, refused, confirmed, backup, done, failed
	Target  string    `json:"target,omitempty"`
	Detail  string    `json:"detail,omitempty"`
	Error   string    `json:"error,omitempty"`
	Backups []string  `json:"backups,omitempty"`
}

// Host décrit le poste analysé.
type Host struct {
	Name     string `json:"name"`
	OS       string `json:"os"`
	User     string `json:"user,omitempty"`
	Elevated bool   `json:"elevated"`
}

// Database décrit une base embarquée (date affichée dans le rapport).
type Database struct {
	Name    string `json:"name"`
	Version string `json:"version"`
	License string `json:"license,omitempty"`
}

// Report est le document commun.
type Report struct {
	Schema        string          `json:"$schema"`
	SchemaVersion string          `json:"schema_version"`
	Suite         string          `json:"suite"`
	Tool          string          `json:"tool"`
	ToolVersion   string          `json:"tool_version"`
	Language      string          `json:"language"`
	Title         string          `json:"title"`
	Host          Host            `json:"host"`
	StartedAt     time.Time       `json:"started_at"`
	FinishedAt    time.Time       `json:"finished_at"`
	Findings      []Finding       `json:"findings"`
	Sections      []Section       `json:"sections,omitempty"`
	Actions       []Action        `json:"actions,omitempty"`
	Limits        []string        `json:"limits,omitempty"`
	Databases     []Database      `json:"databases,omitempty"`
	Data          json.RawMessage `json:"data,omitempty"`
	Children      []*Report       `json:"children,omitempty"` // dossier d'intervention (console)
}

// New crée un rapport vide horodaté.
func New(suite, tool, version, lang, title string) *Report {
	return &Report{
		Schema:        SchemaID,
		SchemaVersion: SchemaVersion,
		Suite:         suite,
		Tool:          tool,
		ToolVersion:   version,
		Language:      lang,
		Title:         title,
		StartedAt:     time.Now().UTC().Truncate(time.Second),
		Findings:      []Finding{},
	}
}

// Add ajoute un constat.
func (r *Report) Add(f Finding) {
	if !f.Severity.Valid() {
		f.Severity = SevInfo
	}
	r.Findings = append(r.Findings, f)
}

// AddSection ajoute une section.
func (r *Report) AddSection(s Section) { r.Sections = append(r.Sections, s) }

// AddLimit consigne une limite réelle de l'analyse (affichée telle quelle).
func (r *Report) AddLimit(s string) {
	for _, l := range r.Limits {
		if l == s {
			return
		}
	}
	r.Limits = append(r.Limits, s)
}

// SetData attache les données brutes propres à l'outil.
func (r *Report) SetData(v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	r.Data = b
	return nil
}

// Finish horodate la fin et trie les constats par sévérité décroissante.
func (r *Report) Finish() {
	r.FinishedAt = time.Now().UTC().Truncate(time.Second)
	sort.SliceStable(r.Findings, func(i, j int) bool {
		return r.Findings[i].Severity.Rank() > r.Findings[j].Severity.Rank()
	})
}

// Worst renvoie la sévérité maximale, enfants compris.
func (r *Report) Worst() Severity {
	w := SevOK
	for _, f := range r.Findings {
		if f.Severity.Rank() > w.Rank() {
			w = f.Severity
		}
	}
	for _, c := range r.Children {
		if s := c.Worst(); s.Rank() > w.Rank() {
			w = s
		}
	}
	return w
}

// Counts compte les constats par sévérité.
func (r *Report) Counts() map[Severity]int {
	m := map[Severity]int{}
	for _, f := range r.Findings {
		m[f.Severity]++
	}
	return m
}

// WriteJSON écrit le rapport indenté.
func (r *Report) WriteJSON(w io.Writer) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	return enc.Encode(r)
}

// Parse lit un rapport JSON et vérifie la version majeure du schéma.
func Parse(rd io.Reader) (*Report, error) {
	var r Report
	if err := json.NewDecoder(rd).Decode(&r); err != nil {
		return nil, err
	}
	if len(r.SchemaVersion) == 0 || r.SchemaVersion[0] != SchemaVersion[0] {
		return nil, fmt.Errorf("version de schéma non prise en charge : %q", r.SchemaVersion)
	}
	return &r, nil
}

// SaveFiles écrit le rapport en JSON et/ou HTML et/ou ticket selon les chemins non vides.
func (r *Report) SaveFiles(jsonPath, htmlPath, ticketPath string) error {
	write := func(p string, fn func(io.Writer) error) error {
		if p == "" {
			return nil
		}
		if p == "-" {
			return fn(os.Stdout)
		}
		f, err := os.Create(p)
		if err != nil {
			return err
		}
		if err := fn(f); err != nil {
			f.Close()
			return err
		}
		return f.Close()
	}
	if err := write(jsonPath, r.WriteJSON); err != nil {
		return err
	}
	if err := write(htmlPath, r.WriteHTML); err != nil {
		return err
	}
	return write(ticketPath, func(w io.Writer) error {
		_, err := io.WriteString(w, r.Ticket(10)+"\n")
		return err
	})
}
