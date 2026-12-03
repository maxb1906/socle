package suite

import (
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
)

// Schemas embarque les schémas JSON (draft 2020-12) du contrat :
// schema/manifest.schema.json, schema/result.schema.json, schema/event.schema.json.
// Ils documentent le format pour d'autres langages ; en Go, les fonctions
// Validate* appliquent les mêmes règles sans dépendance.
//
//go:embed schema/*.json
var Schemas embed.FS

var (
	reToolName = regexp.MustCompile(`^[a-z][a-z0-9-]{1,31}$`)
	reID       = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,63}$`)
	reSHA256   = regexp.MustCompile(`^[0-9a-f]{64}$`)
	reFinding  = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:-]{0,95}$`)
)

// ValidationError regroupe toutes les erreurs trouvées.
type ValidationError []string

func (v ValidationError) Error() string { return strings.Join(v, "; ") }

type checker struct{ errs ValidationError }

func (c *checker) check(ok bool, format string, args ...any) {
	if !ok {
		c.errs = append(c.errs, fmt.Sprintf(format, args...))
	}
}

func (c *checker) err() error {
	if len(c.errs) == 0 {
		return nil
	}
	return c.errs
}

// ValidateManifest vérifie un manifeste « suite info ».
func ValidateManifest(m *Manifest) error {
	c := &checker{}
	c.check(ContractAccepted(m.Contract), "contract: %q not accepted", m.Contract)
	c.check(reToolName.MatchString(m.Tool), "tool: invalid name %q", m.Tool)
	c.check(m.Version != "", "version: empty")
	c.check(m.Arch != "", "arch: empty")
	c.check(m.Domain != "", "domain: empty")
	c.check(m.Scope.Valid(), "scope: invalid %q", m.Scope)
	c.check(len(m.Profiles) > 0, "profiles: empty")
	seen := map[string]bool{}
	for i, p := range m.Profiles {
		c.check(reID.MatchString(p.ID), "profiles[%d].id: invalid %q", i, p.ID)
		c.check(!seen[p.ID], "profiles[%d].id: duplicate %q", i, p.ID)
		seen[p.ID] = true
		c.check(p.Admin.Valid(), "profiles[%d].admin: invalid %q", i, p.Admin)
		c.check(p.DurationS >= 0, "profiles[%d].duration_s: negative", i)
		c.check(p.Label.FR != "" && p.Label.EN != "", "profiles[%d].label: fr and en required", i)
	}
	return c.err()
}

// ValidateResult vérifie une enveloppe result.json.
func ValidateResult(r *Result) error {
	c := &checker{}
	c.check(ContractAccepted(r.Contract), "contract: %q not accepted", r.Contract)
	c.check(reToolName.MatchString(r.Tool), "tool: invalid name %q", r.Tool)
	c.check(r.Version != "", "version: empty")
	c.check(r.RunID != "", "run_id: empty")
	c.check(r.Host.Name != "", "host.name: empty")
	c.check(!r.Started.IsZero(), "started: empty")
	c.check(!r.Ended.IsZero(), "ended: empty")
	c.check(!r.Ended.Before(r.Started), "ended before started")
	c.check(r.Status.Valid(), "status: invalid %q", r.Status)
	if r.Score != nil {
		c.check(*r.Score >= 0 && *r.Score <= 100, "score: %d outside 0-100", *r.Score)
	}
	c.check(r.Summary.FR != "" && r.Summary.EN != "", "summary: fr and en required")
	c.check(r.Counts.Critical >= 0 && r.Counts.High >= 0 && r.Counts.Medium >= 0 && r.Counts.Low >= 0 && r.Counts.Info >= 0, "counts: negative")
	c.check(r.Findings != nil, "findings: missing (use [])")
	c.check(len(r.Findings) <= MaxFindings, "findings: %d > %d", len(r.Findings), MaxFindings)
	c.check(r.Counts.Total() >= len(r.Findings), "counts: total %d < %d findings", r.Counts.Total(), len(r.Findings))
	for i, f := range r.Findings {
		c.check(reFinding.MatchString(f.ID), "findings[%d].id: invalid %q", i, f.ID)
		c.check(f.Severity.Valid(), "findings[%d].severity: invalid %q", i, f.Severity)
		c.check(f.Title.FR != "" && f.Title.EN != "", "findings[%d].title: fr and en required", i)
		if f.Ref != "" {
			ref, _, _ := strings.Cut(f.Ref, "#")
			c.check(SafeRelPath(ref), "findings[%d].ref: not a relative path %q", i, f.Ref)
		}
	}
	c.check(r.Gaps != nil, "gaps: missing (use [])")
	for i, g := range r.Gaps {
		c.check(g.Reason != "", "gaps[%d].reason: empty", i)
		c.check(g.Impact.FR != "" && g.Impact.EN != "", "gaps[%d].impact: fr and en required", i)
	}
	c.check(r.Artifacts != nil, "artifacts: missing (use [])")
	for i, a := range r.Artifacts {
		c.check(SafeRelPath(a.Path), "artifacts[%d].path: not a relative path %q", i, a.Path)
		c.check(a.Path != ResultFile, "artifacts[%d]: result.json must not be listed", i)
		c.check(reSHA256.MatchString(a.SHA256), "artifacts[%d].sha256: invalid", i)
		c.check(a.Size >= 0, "artifacts[%d].size: negative", i)
		switch a.Kind {
		case KindReport, KindData, KindLog, KindArchive, KindAttachment:
		default:
			c.check(false, "artifacts[%d].kind: invalid %q", i, a.Kind)
		}
	}
	if r.Contract != "1" {
		for i, k := range r.Checks {
			c.check(k.ID != "", "checks[%d].id: empty", i)
			c.check(ValidCheckStatus(k.Status), "checks[%d].status: invalid %q", i, k.Status)
		}
		c.check(r.Journal != nil, "journal: missing (use [])")
		for i, a := range r.Journal {
			c.check(a.Action != "", "journal[%d].action: empty", i)
			c.check(ValidPhase(a.Phase), "journal[%d].phase: invalid %q", i, a.Phase)
			c.check(!a.Time.IsZero(), "journal[%d].time: empty", i)
		}
		c.check(len(r.Ticket) >= TicketMin && len(r.Ticket) <= TicketMax, "ticket: %d lines, expected %d-%d", len(r.Ticket), TicketMin, TicketMax)
		for i, l := range r.Ticket {
			c.check(!strings.ContainsAny(l, "\r\n"), "ticket[%d]: line break inside a line", i)
		}
	} else {
		c.check(r.Status != StatusDenied && r.Status != StatusRefused, "status: %q requires contract 2", r.Status)
	}
	if len(r.Extra) > 0 {
		c.check(json.Valid(r.Extra), "extra: invalid JSON")
	}
	return c.err()
}

// ValidateEvent vérifie un événement NDJSON.
func ValidateEvent(e *Event) error {
	c := &checker{}
	c.check(!e.TS.IsZero(), "ts: empty")
	switch e.Type {
	case EvStart:
		c.check(e.Tool != "" && e.RunID != "" && e.Profile != "", "start: tool, profile and run_id required")
	case EvPhase:
		c.check(e.Phase != "", "phase: id required")
	case EvProgress:
		c.check(e.Pct != nil && *e.Pct >= 0 && *e.Pct <= 100, "progress: pct must be 0-100")
	case EvLog:
		switch e.Level {
		case LevelDebug, LevelInfo, LevelWarn, LevelError:
		default:
			c.check(false, "log: invalid level %q", e.Level)
		}
	case EvFinding:
		c.check(e.Finding != nil, "finding: missing")
		if e.Finding != nil {
			c.check(e.Finding.ID != "" && e.Finding.Severity.Valid(), "finding: id and valid severity required")
		}
	case EvEnd:
		c.check(e.Status.Valid(), "end: invalid status %q", e.Status)
		c.check(e.Exit != nil && *e.Exit >= 0 && *e.Exit <= ExitMax, "end: exit must be 0-8")
	default:
		c.check(false, "type: unknown %q", e.Type)
	}
	return c.err()
}

// ParseEvent décode et valide une ligne NDJSON.
func ParseEvent(line []byte) (*Event, error) {
	var e Event
	dec := json.NewDecoder(strings.NewReader(string(line)))
	if err := dec.Decode(&e); err != nil {
		return nil, err
	}
	if dec.More() {
		return nil, errors.New("trailing data after the event")
	}
	if err := ValidateEvent(&e); err != nil {
		return &e, err
	}
	return &e, nil
}

// SanitizeID ramène un identifiant de point d'attention au format du contrat
// (lettres, chiffres, « . _ : - » ; 96 caractères au plus) : les autres
// caractères deviennent « - », les séparateurs de tête et de fin sont retirés.
func SanitizeID(id string) string {
	var b strings.Builder
	for _, r := range id {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '.', r == '_', r == ':', r == '-':
			b.WriteRune(r)
		default:
			b.WriteByte('-')
		}
	}
	s := strings.Trim(b.String(), "._:-")
	if len(s) > 96 {
		s = strings.TrimRight(s[:96], "._:-")
	}
	if s == "" {
		s = "finding"
	}
	return s
}
