// Package planifie rejoue un bilan à intervalles réguliers sans agent : une
// tâche planifiée Windows temporaire (schtasks /XML) lance la console depuis
// le dossier de la suite, jusqu'à une date de fin (90 jours au plus), puis
// s'efface seule (EndBoundary + DeleteExpiredTaskAfter). Aucun service,
// aucun exe copié ailleurs. La définition est gardée dans
// <console>-data/planifie/<nom>.{json,xml}.
package planifie

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode/utf16"
)

// MaxDays borne la durée d'une planification.
const MaxDays = 90

// Fréquences.
const (
	Daily  = "quotidienne"
	Weekly = "hebdomadaire"
)

// Comptes d'exécution.
const (
	AccountCurrent = "courant" // utilisateur courant, sans mot de passe stocké (S4U), privilèges les plus élevés
	AccountSystem  = "systeme" // compte SYSTEM (console administrateur)
)

// Task est une planification.
type Task struct {
	Name      string    `json:"name"`
	Suite     string    `json:"suite"` // édition : geometre, casse, etabli
	Profile   string    `json:"profile"`
	Targets   string    `json:"targets"` // valeur de --target
	Client    string    `json:"client,omitempty"`
	Site      string    `json:"site,omitempty"`
	Frequency string    `json:"frequency"`
	Day       string    `json:"day,omitempty"` // hebdomadaire : lundi … dimanche
	At        string    `json:"at"`            // HH:MM
	Until     time.Time `json:"until"`         // date de fin (fin de journée)
	Account   string    `json:"account"`
	Keep      int       `json:"keep"`        // dossiers conservés
	MaxRun    int       `json:"max_run_min"` // durée maximale d'une exécution (minutes)
	Exe       string    `json:"exe"`         // chemin de la console
	Created   time.Time `json:"created"`
}

var reName = regexp.MustCompile(`^[A-Za-z0-9_-]{1,40}$`)
var reAt = regexp.MustCompile(`^([01][0-9]|2[0-3]):[0-5][0-9]$`)

var days = map[string]string{
	"lundi": "Monday", "mardi": "Tuesday", "mercredi": "Wednesday", "jeudi": "Thursday", "vendredi": "Friday", "samedi": "Saturday", "dimanche": "Sunday",
	"monday": "Monday", "tuesday": "Tuesday", "wednesday": "Wednesday", "thursday": "Thursday", "friday": "Friday", "saturday": "Saturday", "sunday": "Sunday",
	"maandag": "Monday", "dinsdag": "Tuesday", "woensdag": "Wednesday", "donderdag": "Thursday", "vrijdag": "Friday", "zaterdag": "Saturday", "zondag": "Sunday",
}

// Erreurs de validation (clé de traduction planifie.err.*).
type Error struct{ Key, Detail string }

func (e *Error) Error() string { return e.Key + " " + e.Detail }

func bad(key, detail string) error { return &Error{Key: "planifie.err." + key, Detail: detail} }

// Validate vérifie la planification ; removable : la console est sur un
// support amovible (tâche orpheline à la clé retirée).
func (t *Task) Validate(now time.Time, removable, admin bool) error {
	if !reName.MatchString(t.Name) {
		return bad("name", t.Name)
	}
	if t.Profile == "" {
		return bad("profile", "")
	}
	switch t.Frequency {
	case Daily:
	case Weekly:
		if t.Day == "" {
			t.Day = "lundi"
		}
		if _, ok := days[strings.ToLower(t.Day)]; !ok {
			return bad("day", t.Day)
		}
	default:
		return bad("frequency", t.Frequency)
	}
	if !reAt.MatchString(t.At) {
		return bad("at", t.At)
	}
	if !t.Until.After(now) {
		return bad("until_past", t.Until.Format("2006-01-02"))
	}
	if t.Until.Sub(now) > MaxDays*24*time.Hour {
		return bad("until_far", fmt.Sprint(MaxDays))
	}
	switch t.Account {
	case "", AccountCurrent:
		t.Account = AccountCurrent
	case AccountSystem:
		if !admin {
			return bad("system_admin", "")
		}
	default:
		return bad("account", t.Account)
	}
	if removable {
		return bad("removable", t.Exe)
	}
	if t.Keep <= 0 {
		t.Keep = 30
	}
	if t.MaxRun <= 0 {
		t.MaxRun = 60
	}
	return nil
}

// TaskPath renvoie le chemin de la tâche dans le planificateur.
func (t *Task) TaskPath() string { return `\` + t.Suite + `\` + t.Name }

// Args renvoie les arguments passés à la console par la tâche.
func (t *Task) Args() []string {
	a := []string{"run", "--profile", t.Profile, "--target", t.Targets, "--planifie", t.Name, "--no-pdf"}
	if t.Client != "" {
		a = append(a, "--client", t.Client)
	}
	if t.Site != "" {
		a = append(a, "--site", t.Site)
	}
	return a
}

// quoteArg cite un argument pour la ligne de commande Windows.
func quoteArg(s string) string {
	if s != "" && !strings.ContainsAny(s, " \t\"") {
		return s
	}
	return `"` + strings.ReplaceAll(s, `"`, `\"`) + `"`
}

// XML renvoie la définition de la tâche (Task Scheduler 1.2).
func (t *Task) XML(now time.Time) string {
	start := time.Date(now.Year(), now.Month(), now.Day(), atoi(t.At[:2]), atoi(t.At[3:]), 0, 0, time.Local)
	if !start.After(now) {
		start = start.AddDate(0, 0, 1)
	}
	end := time.Date(t.Until.Year(), t.Until.Month(), t.Until.Day(), 23, 59, 59, 0, time.Local)
	var trig string
	if t.Frequency == Weekly {
		trig = fmt.Sprintf("<ScheduleByWeek><DaysOfWeek><%s /></DaysOfWeek><WeeksInterval>1</WeeksInterval></ScheduleByWeek>", days[strings.ToLower(t.Day)])
	} else {
		trig = "<ScheduleByDay><DaysInterval>1</DaysInterval></ScheduleByDay>"
	}
	principal := `<Principal id="Author"><LogonType>S4U</LogonType><RunLevel>HighestAvailable</RunLevel></Principal>`
	if t.Account == AccountSystem {
		principal = `<Principal id="Author"><UserId>S-1-5-18</UserId><RunLevel>HighestAvailable</RunLevel></Principal>`
	}
	args := make([]string, 0, len(t.Args()))
	for _, a := range t.Args() {
		args = append(args, quoteArg(a))
	}
	e := html.EscapeString
	return `<?xml version="1.0" encoding="UTF-16"?>
<Task version="1.2" xmlns="http://schemas.microsoft.com/windows/2004/02/mit/task">
  <RegistrationInfo><Description>` + e(fmt.Sprintf("Bilan planifié %s (%s) jusqu'au %s — tâche temporaire de la console, supprimée automatiquement.", t.Name, t.Profile, t.Until.Format("2006-01-02"))) + `</Description><URI>` + e(t.TaskPath()) + `</URI></RegistrationInfo>
  <Triggers><CalendarTrigger><StartBoundary>` + start.Format("2006-01-02T15:04:05") + `</StartBoundary><EndBoundary>` + end.Format("2006-01-02T15:04:05") + `</EndBoundary><Enabled>true</Enabled>` + trig + `</CalendarTrigger></Triggers>
  <Principals>` + principal + `</Principals>
  <Settings>
    <MultipleInstancesPolicy>IgnoreNew</MultipleInstancesPolicy>
    <DisallowStartIfOnBatteries>false</DisallowStartIfOnBatteries>
    <StopIfGoingOnBatteries>false</StopIfGoingOnBatteries>
    <StartWhenAvailable>true</StartWhenAvailable>
    <RunOnlyIfNetworkAvailable>false</RunOnlyIfNetworkAvailable>
    <ExecutionTimeLimit>PT` + fmt.Sprint(t.MaxRun) + `M</ExecutionTimeLimit>
    <DeleteExpiredTaskAfter>PT0S</DeleteExpiredTaskAfter>
    <Enabled>true</Enabled>
    <Hidden>false</Hidden>
  </Settings>
  <Actions Context="Author"><Exec><Command>` + e(t.Exe) + `</Command><Arguments>` + e(strings.Join(args, " ")) + `</Arguments><WorkingDirectory>` + e(filepath.Dir(t.Exe)) + `</WorkingDirectory></Exec></Actions>
</Task>
`
}

func atoi(s string) int {
	n := 0
	for _, r := range s {
		n = n*10 + int(r-'0')
	}
	return n
}

// UTF16 encode le XML en UTF-16 LE avec BOM (forme attendue par schtasks /XML).
func UTF16(s string) []byte {
	u := utf16.Encode([]rune(s))
	b := bytes.NewBuffer([]byte{0xFF, 0xFE})
	for _, c := range u {
		b.WriteByte(byte(c))
		b.WriteByte(byte(c >> 8))
	}
	return b.Bytes()
}

// Runner exécute schtasks.exe (remplacé dans les tests).
type Runner func(args ...string) (string, error)

// Store gère les définitions de <console>-data/planifie.
type Store struct {
	Dir string
	Run Runner
}

func (s *Store) path(name, ext string) string { return filepath.Join(s.Dir, name+ext) }

// Create enregistre la définition puis crée la tâche (refus si elle existe).
func (s *Store) Create(t *Task, now time.Time) error {
	if _, err := os.Stat(s.path(t.Name, ".json")); err == nil {
		return bad("exists", t.Name)
	}
	if err := os.MkdirAll(s.Dir, 0o755); err != nil {
		return err
	}
	t.Created = now.UTC()
	xmlPath := s.path(t.Name, ".xml")
	if err := os.WriteFile(xmlPath, UTF16(t.XML(now)), 0o644); err != nil { //nolint:gosec // G306/G703 : dossier de données de la console
		return err
	}
	args := []string{"/Create", "/TN", t.TaskPath(), "/XML", xmlPath}
	if t.Account == AccountSystem {
		args = append(args, "/RU", "SYSTEM")
	}
	if out, err := s.Run(args...); err != nil {
		_ = os.Remove(xmlPath)
		return fmt.Errorf("schtasks : %w : %s", err, strings.TrimSpace(out))
	}
	b, _ := json.MarshalIndent(t, "", "  ")
	return os.WriteFile(s.path(t.Name, ".json"), append(b, '\n'), 0o644) //nolint:gosec // G306/G703 : idem
}

// Get lit une définition.
func (s *Store) Get(name string) (*Task, error) {
	if !reName.MatchString(name) {
		return nil, bad("name", name)
	}
	b, err := os.ReadFile(s.path(name, ".json"))
	if err != nil {
		return nil, bad("unknown", name)
	}
	var t Task
	return &t, json.Unmarshal(b, &t)
}

// List renvoie les définitions, triées par nom.
func (s *Store) List() []Task {
	m, _ := filepath.Glob(filepath.Join(s.Dir, "*.json"))
	var out []Task
	for _, p := range m {
		b, err := os.ReadFile(p) //nolint:gosec // G304 : dossier de données de la console
		if err != nil {
			continue
		}
		var t Task
		if json.Unmarshal(b, &t) == nil && t.Name != "" {
			out = append(out, t)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// Expired indique une planification arrivée à échéance (la tâche s'est effacée).
func (t *Task) Expired(now time.Time) bool { return now.After(t.Until.Add(24 * time.Hour)) }

// Delete supprime la tâche (si elle existe encore) et sa définition.
func (s *Store) Delete(name string, now time.Time) error {
	t, err := s.Get(name)
	if err != nil {
		return err
	}
	if out, err := s.Run("/Delete", "/TN", t.TaskPath(), "/F"); err != nil && !t.Expired(now) {
		return fmt.Errorf("schtasks : %w : %s", err, strings.TrimSpace(out))
	}
	return errors.Join(os.Remove(s.path(name, ".json")), ignoreMissing(os.Remove(s.path(name, ".xml"))))
}

// RunNow lance la tâche immédiatement.
func (s *Store) RunNow(name string) error {
	t, err := s.Get(name)
	if err != nil {
		return err
	}
	if out, err := s.Run("/Run", "/TN", t.TaskPath()); err != nil {
		return fmt.Errorf("schtasks : %w : %s", err, strings.TrimSpace(out))
	}
	return nil
}

func ignoreMissing(err error) error {
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}
