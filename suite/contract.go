// Package suite implémente le contrat « suite » v2 : la seule surface que les
// consoles Géomètre (audit), Casse (dépannage) et Établi (intervention)
// connaissent d'un outil. Voir CONTRACT.md.
//
// Un outil expose deux commandes :
//
//	<outil> suite info --json
//	<outil> suite run --profile <id> --out <dossier> --data <dossier>
//	                  --lang fr|nl|en --report-lang fr|nl|en
//	                  [--params params.json] [--deadline 600s] --events ndjson
//
// Main analyse ces arguments, applique les règles du contrat (aucune
// interface, événements NDJSON sur la sortie standard, rien en dehors de
// --out et --data, délai respecté, codes de sortie 0 à 8) et écrit
// result.json ; l'outil ne fournit que son manifeste et sa fonction Run.
package suite

import (
	"encoding/json"
	"errors"
	"time"
)

// ContractVersion est la version du contrat implémentée par ce paquet.
const ContractVersion = "2"

// AcceptedContracts liste les versions de contrat qu'une console sait lire
// (compatibilité v1 le temps de la migration des outils).
var AcceptedContracts = []string{"1", "2"}

// ContractAccepted indique si une version de contrat est lisible par la console.
func ContractAccepted(v string) bool {
	for _, a := range AcceptedContracts {
		if a == v {
			return true
		}
	}
	return false
}

// Languages liste les langues du contrat v2 (interface et rapports).
var Languages = []string{"fr", "nl", "en"}

// OptionalLanguages : langues facultatives (contrat 2.1). Un outil qui ne les
// a pas répond en anglais ; la console ne les transmet qu'à un outil qui les
// annonce (Manifest.Langs).
var OptionalLanguages = []string{"de"}

// ValidLang indique une langue du contrat.
func ValidLang(l string) bool { return l == "fr" || l == "nl" || l == "en" || l == "de" }

// RunLang renvoie la langue à transmettre à un outil : lang s'il est
// obligatoire ou annoncé par l'outil (langs), sinon l'anglais.
func RunLang(lang string, langs []string) string {
	for _, l := range Languages {
		if l == lang {
			return lang
		}
	}
	for _, l := range langs {
		if l == lang {
			return lang
		}
	}
	return "en"
}

// TicketMin et TicketMax bornent le résumé « ticket » de result.json.
const (
	TicketMin = 5
	TicketMax = 10
)

// ResultFile est le nom de l'enveloppe commune écrite dans --out.
const ResultFile = "result.json"

// MaxFindings borne les points d'attention de result.json (le détail reste
// dans le rapport natif de l'outil).
const MaxFindings = 20

// Codes de sortie uniques des trois suites (contrat v2).
const (
	ExitOK          = 0 // aucun problème
	ExitWarn        = 1 // avertissements
	ExitFail        = 2 // problèmes / non conforme
	ExitError       = 3 // erreur d'exécution
	ExitInterrupted = 4 // interrompu (délai, annulation pendant l'exécution)
	ExitNoRights    = 5 // droits insuffisants
	ExitRefused     = 6 // action refusée (confirmation non donnée)
	ExitUsage       = 7 // mauvaise utilisation (arguments)
	ExitReboot      = 8 // redémarrage requis
)

// ExitMax est le plus grand code de sortie du contrat.
const ExitMax = ExitReboot

// Status est le statut global d'une exécution.
type Status string

const (
	StatusOK      Status = "ok"
	StatusWarn    Status = "warn"
	StatusFail    Status = "fail"
	StatusPartial Status = "partial" // résultat partiel (délai, annulation)
	StatusError   Status = "error"   // l'outil n'a pas pu s'exécuter
	StatusDenied  Status = "denied"  // droits insuffisants (v2)
	StatusRefused Status = "refused" // confirmation non donnée (v2)
)

// Valid indique si le statut fait partie du contrat.
func (s Status) Valid() bool {
	switch s {
	case StatusOK, StatusWarn, StatusFail, StatusPartial, StatusError, StatusDenied, StatusRefused:
		return true
	}
	return false
}

// Rank ordonne les statuts du meilleur au pire (pour agréger un bilan).
func (s Status) Rank() int {
	switch s {
	case StatusOK:
		return 0
	case StatusWarn:
		return 1
	case StatusPartial:
		return 2
	case StatusFail:
		return 3
	case StatusRefused:
		return 4
	case StatusDenied:
		return 5
	case StatusError:
		return 6
	}
	return 7
}

// ExitCode renvoie le code de sortie correspondant au statut.
func (s Status) ExitCode() int {
	switch s {
	case StatusOK:
		return ExitOK
	case StatusWarn:
		return ExitWarn
	case StatusFail:
		return ExitFail
	case StatusPartial:
		return ExitInterrupted
	case StatusDenied:
		return ExitNoRights
	case StatusRefused:
		return ExitRefused
	}
	return ExitError
}

// StatusForExit renvoie le statut correspondant à un code de sortie
// (console : outil qui n'a pas écrit result.json).
func StatusForExit(code int) Status {
	switch code {
	case ExitOK, ExitReboot:
		return StatusOK
	case ExitWarn:
		return StatusWarn
	case ExitFail:
		return StatusFail
	case ExitInterrupted:
		return StatusPartial
	case ExitNoRights:
		return StatusDenied
	case ExitRefused:
		return StatusRefused
	}
	return StatusError
}

// Severity est la sévérité d'un point d'attention.
type Severity string

const (
	SevCritical Severity = "critical"
	SevHigh     Severity = "high"
	SevMedium   Severity = "medium"
	SevLow      Severity = "low"
	SevInfo     Severity = "info"
)

// Severities liste les sévérités, de la plus grave à la moins grave.
var Severities = []Severity{SevCritical, SevHigh, SevMedium, SevLow, SevInfo}

// Rank : 0 pour critical … 4 pour info, 5 si inconnue.
func (s Severity) Rank() int {
	for i, v := range Severities {
		if v == s {
			return i
		}
	}
	return len(Severities)
}

// Valid indique si la sévérité fait partie du contrat.
func (s Severity) Valid() bool { return s.Rank() < len(Severities) }

// Scope est la portée d'un outil.
type Scope string

const (
	ScopeMachine      Scope = "machine"
	ScopeNetwork      Scope = "reseau"
	ScopeDomain       Scope = "domaine"
	ScopeConnectivity Scope = "connectivite"
)

// Valid indique si la portée fait partie du contrat.
func (s Scope) Valid() bool {
	switch s {
	case ScopeMachine, ScopeNetwork, ScopeDomain, ScopeConnectivity:
		return true
	}
	return false
}

// Admin : besoin de droits administrateur d'un profil.
type Admin string

const (
	AdminNo          Admin = "no"
	AdminRecommended Admin = "recommended"
	AdminRequired    Admin = "required"
)

// Valid indique si la valeur fait partie du contrat.
func (a Admin) Valid() bool { return a == AdminNo || a == AdminRecommended || a == AdminRequired }

// Text est un texte pré-rendu en français, néerlandais et anglais. FR et EN
// sont obligatoires ; NL est facultatif (repli sur l'anglais, puis le
// français) tant que les catalogues d'un outil ne sont pas traduits.
type Text struct {
	FR string `json:"fr"`
	NL string `json:"nl,omitempty"`
	EN string `json:"en"`
	DE string `json:"de,omitempty"` // facultatif (contrat 2.1)
}

// T construit un Text français/anglais.
func T(fr, en string) Text { return Text{FR: fr, EN: en} }

// T3 construit un Text dans les trois langues.
func T3(fr, nl, en string) Text { return Text{FR: fr, NL: nl, EN: en} }

// T4 construit un Text dans les quatre langues.
func T4(fr, nl, en, de string) Text { return Text{FR: fr, NL: nl, EN: en, DE: de} }

// In rend le texte dans la langue demandée (nl → en → fr ; de → en → fr ;
// en → fr).
func (t Text) In(lang string) string {
	if lang == "nl" && t.NL != "" {
		return t.NL
	}
	if lang == "de" && t.DE != "" {
		return t.DE
	}
	if (lang == "en" || lang == "nl" || lang == "de") && t.EN != "" {
		return t.EN
	}
	if t.FR != "" {
		return t.FR
	}
	return t.EN
}

// IsZero indique un texte vide dans toutes les langues.
func (t Text) IsZero() bool { return t.FR == "" && t.EN == "" && t.NL == "" && t.DE == "" }

// Profile est un profil d'exécution annoncé par le manifeste.
type Profile struct {
	ID        string         `json:"id"`
	Label     Text           `json:"label"`
	Admin     Admin          `json:"admin"`
	Remote    bool           `json:"remote"`     // autorisé sur une cible distante
	DurationS int            `json:"duration_s"` // durée indicative, en secondes
	Params    map[string]any `json:"params"`     // paramètres acceptés et valeurs par défaut
	// Footprint décrit ce que l'exécution laisse sur la machine (trafic,
	// charge, fichiers temporaires), affiché à l'écran de confirmation.
	Footprint Text `json:"footprint,omitzero"`
}

// Manifest est la réponse de « <outil> suite info --json ».
type Manifest struct {
	Contract string    `json:"contract"`
	Tool     string    `json:"tool"`
	Version  string    `json:"version"`
	Arch     string    `json:"arch"`
	OS       string    `json:"os"`
	Domain   string    `json:"domain"` // securite-windows, reseau, connectivite, applicatif, stockage, materiel, trafic, forensic, active-directory
	Scope    Scope     `json:"scope"`
	Profiles []Profile `json:"profiles"`
	Outputs  []string  `json:"outputs"` // formats natifs produits : html, md, json, pdf, csv…
	// Langs : langues facultatives prises en charge en plus de fr, nl, en
	// (contrat 2.1 : « de »).
	Langs []string `json:"langs,omitempty"`
}

// Profile renvoie le profil id (nil s'il n'existe pas).
func (m *Manifest) Profile(id string) *Profile {
	for i := range m.Profiles {
		if m.Profiles[i].ID == id {
			return &m.Profiles[i]
		}
	}
	return nil
}

// Host décrit la machine qui a exécuté l'outil.
type Host struct {
	Name   string `json:"name"`
	OS     string `json:"os"`
	Arch   string `json:"arch"`
	Domain string `json:"domain,omitempty"`
}

// Counts compte les points d'attention par sévérité (tous, pas seulement le top 20).
type Counts struct {
	Critical int `json:"critical"`
	High     int `json:"high"`
	Medium   int `json:"medium"`
	Low      int `json:"low"`
	Info     int `json:"info"`
}

// Add incrémente le compteur de la sévérité s.
func (c *Counts) Add(s Severity) {
	switch s {
	case SevCritical:
		c.Critical++
	case SevHigh:
		c.High++
	case SevMedium:
		c.Medium++
	case SevLow:
		c.Low++
	default:
		c.Info++
	}
}

// Total renvoie le nombre total de points d'attention.
func (c Counts) Total() int { return c.Critical + c.High + c.Medium + c.Low + c.Info }

// Finding est un point d'attention : identifiant + paramètres (comme Arpent)
// et texte FR/EN pré-rendu (la console n'a pas les catalogues des outils).
type Finding struct {
	ID       string            `json:"id"`
	Severity Severity          `json:"severity"`
	TitleKey string            `json:"title_key,omitempty"`
	Params   map[string]string `json:"params,omitempty"`
	Title    Text              `json:"title"`
	Hint     Text              `json:"hint,omitzero"`
	// Ref est un lien vers le détail dans le rapport natif (chemin relatif à
	// --out, éventuellement suivi d'une ancre).
	Ref string `json:"ref,omitempty"`
	// Link renvoie vers une action d'un autre outil, par exemple
	// « purge:cache.wu » : la console propose alors l'action (v2).
	Link string `json:"link,omitempty"`
}

// Gap est une lacune : ce qui n'a pas pu être vérifié, et pourquoi.
type Gap struct {
	Reason string `json:"reason"` // not_admin, not_windows, timeout, unavailable, skipped…
	Impact Text   `json:"impact"`
}

// Raisons de lacune courantes.
const (
	GapNotAdmin    = "not_admin"
	GapNotWindows  = "not_windows"
	GapTimeout     = "timeout"
	GapUnavailable = "unavailable"
	GapSkipped     = "skipped"
	GapCrash       = "crash" // l'outil a planté (rapport local, socle/crash)
)

// Artifact est un fichier produit dans --out.
type Artifact struct {
	Path   string `json:"path"` // relatif à --out, séparateur « / »
	Kind   string `json:"kind"` // report, data, log, archive, attachment
	SHA256 string `json:"sha256"`
	Size   int64  `json:"size"`
}

// Natures d'artefact.
const (
	KindReport     = "report"
	KindData       = "data"
	KindLog        = "log"
	KindArchive    = "archive"
	KindAttachment = "attachment"
)

// Phases d'une action du journal (garde-fou d'écriture, socle/safety).
const (
	PhaseSimulated = "simulated"
	PhaseRefused   = "refused"
	PhaseConfirmed = "confirmed"
	PhaseBackup    = "backup"
	PhaseDone      = "done"
	PhaseFailed    = "failed"
)

// Action est une entrée du journal des actions effectuées (contrat v2,
// repris du journal de socle/safety) : ce que l'outil a modifié, simulé ou
// refusé, avec les sauvegardes faites avant.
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

// ValidPhase indique une phase d'action connue.
func ValidPhase(p string) bool {
	switch p {
	case PhaseSimulated, PhaseRefused, PhaseConfirmed, PhaseBackup, PhaseDone, PhaseFailed:
		return true
	}
	return false
}

// Verdicts d'un contrôle exécuté (Result.Checks).
const (
	CheckPass = "pass" // conforme
	CheckFail = "fail" // en défaut (un constat correspondant est attendu)
	CheckNA   = "na"   // sans objet sur cette machine
)

// Check est un contrôle exécuté par l'outil (identifiant de constat).
type Check struct {
	ID     string `json:"id"`
	Status string `json:"status"` // pass, fail, na
}

// ValidCheckStatus indique un verdict de contrôle connu.
func ValidCheckStatus(s string) bool { return s == CheckPass || s == CheckFail || s == CheckNA }

// Result est l'enveloppe commune écrite dans --out/result.json.
type Result struct {
	Contract  string     `json:"contract"`
	Tool      string     `json:"tool"`
	Version   string     `json:"version"`
	Profile   string     `json:"profile"`
	RunID     string     `json:"run_id"`
	Host      Host       `json:"host"`
	Started   time.Time  `json:"started"`
	Ended     time.Time  `json:"ended"`
	Status    Status     `json:"status"`
	Score     *int       `json:"score,omitempty"`
	Summary   Text       `json:"summary"`
	Counts    Counts     `json:"counts"`
	Findings  []Finding  `json:"findings"`
	Gaps      []Gap      `json:"gaps"`
	Artifacts []Artifact `json:"artifacts"`
	// Journal : actions effectuées (v2) ; [] pour un outil en lecture seule.
	Journal []Action `json:"journal"`
	// Ticket : résumé de 5 à 10 lignes à coller dans un ticket, dans la
	// langue du rapport (v2).
	Ticket []string `json:"ticket"`
	// Checks : contrôles exécutés et leur verdict (ajout compatible du
	// contrat 2, facultatif, sans limite de nombre). Les identifiants sont
	// ceux des constats ; ils permettent à la console de savoir qu'un
	// contrôle est passé (correspondance CyFun) même au-delà des 20 constats.
	Checks []Check `json:"checks,omitempty"`
	// RebootRequired : l'opération exige un redémarrage (code 8 si le
	// statut est ok ou warn).
	RebootRequired bool `json:"reboot_required,omitempty"`
	// Extra porte des données propres à l'outil, ignorées par la console.
	Extra json.RawMessage `json:"extra,omitempty"`
}

// ExitCode renvoie le code de sortie du résultat : celui du statut, ou 8
// (redémarrage requis) si le statut est ok ou warn et qu'un redémarrage est
// demandé. Un échec reste visible même si un redémarrage est aussi requis.
func (r *Result) ExitCode() int {
	if r.RebootRequired && (r.Status == StatusOK || r.Status == StatusWarn) {
		return ExitReboot
	}
	return r.Status.ExitCode()
}

// Request est une demande d'exécution analysée par Main.
type Request struct {
	Profile    string
	Out        string // dossier de sortie (absolu, créé)
	Data       string // dossier de données de l'outil (absolu, créé)
	Lang       string // fr | nl | en
	ReportLang string // fr | nl | en
	Params     map[string]any
	Deadline   time.Duration // 0 : pas de délai
	RunID      string
}

// Param renvoie le paramètre name sous forme de chaîne (def s'il est absent).
func (r *Request) Param(name, def string) string {
	v, ok := r.Params[name]
	if !ok || v == nil {
		return def
	}
	switch x := v.(type) {
	case string:
		return x
	case float64:
		b, _ := json.Marshal(x)
		return string(b)
	case bool:
		if x {
			return "true"
		}
		return "false"
	}
	b, _ := json.Marshal(v)
	return string(b)
}

// ParamList renvoie le paramètre name sous forme de liste de chaînes : un
// tableau JSON, ou une chaîne séparée par des virgules ou des retours à la ligne.
func (r *Request) ParamList(name string) []string {
	v, ok := r.Params[name]
	if !ok || v == nil {
		return nil
	}
	var out []string
	add := func(s string) { out = append(out, splitList(s)...) }
	switch x := v.(type) {
	case string:
		add(x)
	case []any:
		for _, e := range x {
			if s, ok := e.(string); ok {
				add(s)
			}
		}
	case []string:
		for _, s := range x {
			add(s)
		}
	}
	return out
}

// ParamDuration renvoie le paramètre name comme durée (« 5m », ou un nombre de secondes).
func (r *Request) ParamDuration(name string, def time.Duration) time.Duration {
	v, ok := r.Params[name]
	if !ok || v == nil {
		return def
	}
	switch x := v.(type) {
	case float64:
		return time.Duration(x * float64(time.Second))
	case string:
		if d, err := time.ParseDuration(x); err == nil {
			return d
		}
	}
	return def
}

// ParamBool renvoie le paramètre name comme booléen.
func (r *Request) ParamBool(name string, def bool) bool {
	v, ok := r.Params[name]
	if !ok || v == nil {
		return def
	}
	switch x := v.(type) {
	case bool:
		return x
	case string:
		return x == "true" || x == "1" || x == "yes" || x == "oui"
	}
	return def
}

func splitList(s string) []string {
	var out []string
	cur := []rune{}
	flush := func() {
		t := trimSpace(string(cur))
		if t != "" {
			out = append(out, t)
		}
		cur = cur[:0]
	}
	for _, r := range s {
		if r == ',' || r == '\n' || r == '\r' || r == ';' {
			flush()
			continue
		}
		cur = append(cur, r)
	}
	flush()
	return out
}

func trimSpace(s string) string {
	i, j := 0, len(s)
	for i < j && (s[i] == ' ' || s[i] == '\t') {
		i++
	}
	for j > i && (s[j-1] == ' ' || s[j-1] == '\t') {
		j--
	}
	return s[i:j]
}

// Erreurs typées qu'un outil peut renvoyer de Run (enveloppées ou non) :
// ErrDenied donne le statut « denied » (code 5), ErrRefused « refused » (code 6).
var (
	ErrDenied  = errors.New("droits insuffisants / insufficient rights")
	ErrRefused = errors.New("action refusée / action refused")
)
