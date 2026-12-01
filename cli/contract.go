package cli

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/maxb1906/socle/v2/safety/filet"
	"github.com/maxb1906/socle/v2/suite"
)

// Version est la version du contrat écrite dans result.json (contrat suite v2).
const Version = suite.ContractVersion

// Noms des fichiers produits dans --out. manifest.json (contrat Établi v1)
// est absorbé par result.json v2 : empreintes dans « artifacts », journal
// des actions dans « journal ».
const (
	ResultFile   = suite.ResultFile
	ReportFile   = "report.html"
	MarkdownFile = "ticket.md"
	JournalFile  = "journal.jsonl"
	ArtefactsDir = "artefacts"
)

// Risque d'une commande ou d'une action (voir socle/safety/filet).
type Risk = filet.Risk

// Niveaux de risque.
const (
	RiskNone   = filet.RiskNone
	RiskLow    = filet.RiskLow
	RiskMedium = filet.RiskMedium
	RiskHigh   = filet.RiskHigh
)

// ExitCode calcule le code de sortie du contrat v2 : celui du statut, ou 8
// (redémarrage requis) si le statut est ok ou warn.
func ExitCode(s suite.Status, reboot bool) int {
	return (&suite.Result{Status: s, RebootRequired: reboot}).ExitCode()
}

// ExitCodeDescriptions documente les codes de sortie dans --contract.
var ExitCodeDescriptions = map[string]string{
	"0": "ok",
	"1": "warnings",
	"2": "problems / non compliant",
	"3": "execution error",
	"4": "interrupted (deadline, cancelled during the run)",
	"5": "insufficient rights",
	"6": "action refused (no confirmation)",
	"7": "usage error (arguments)",
	"8": "reboot required",
}

// FlagSpec décrit une option propre à une commande.
type FlagSpec struct {
	Name string     `json:"name"`
	Kind string     `json:"kind"` // bool | string | int
	Desc suite.Text `json:"description"`
}

// CommandInfo décrit une commande dans la réponse de --contract.
type CommandInfo struct {
	Name   string      `json:"name"`
	Desc   suite.Text  `json:"description"`
	Risk   Risk        `json:"risk"`
	Writes bool        `json:"writes"` // modifie le poste (donc simulation par défaut)
	Admin  suite.Admin `json:"admin"`
	Args   string      `json:"args,omitempty"`
	Flags  []FlagSpec  `json:"flags,omitempty"`
	Output bool        `json:"output"` // produit un dossier --out
}

// Info est la réponse JSON de « <outil>.exe --contract » (description
// détaillée des commandes ; l'interface machine des consoles est
// « suite info --json »).
type Info struct {
	Contract  string            `json:"contract"`
	Tool      string            `json:"tool"`
	Title     suite.Text        `json:"title"`
	Version   string            `json:"version"`
	OS        string            `json:"os"`
	Arch      string            `json:"arch"`
	Writes    bool              `json:"writes"`
	Commands  []CommandInfo     `json:"commands"`
	Flags     []string          `json:"flags"`
	ExitCodes map[string]string `json:"exit_codes"`
	Outputs   []string          `json:"outputs"`
	Langs     []string          `json:"langs"`
}

// FileHash est l'empreinte d'un fichier produit.
type FileHash struct {
	Path   string `json:"path"` // relatif à --out, séparateur « / »
	SHA256 string `json:"sha256"`
	Size   int64  `json:"size"`
}

// Extra est le contenu de « extra » dans le result.json v2 d'un outil à
// commandes : commande, mode, compte, schéma et données propres à l'outil.
type Extra struct {
	Schema  string          `json:"schema,omitempty"` // schéma de Data, ex. « loupe/1 »
	Command string          `json:"command"`
	Mode    string          `json:"mode"` // dry-run | apply | read-only
	User    string          `json:"user,omitempty"`
	Admin   bool            `json:"admin"`
	Data    json.RawMessage `json:"data,omitempty"`
}

// Result est l'enveloppe result.json v2.
type Result = suite.Result

// ReadResult lit le result.json d'un dossier de sortie (ou d'un chemin vers
// result.json) et son « extra ».
func ReadResult(path string) (*suite.Result, *Extra, error) {
	if fi, err := os.Stat(path); err == nil && fi.IsDir() {
		path = filepath.Join(path, ResultFile)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, err
	}
	var res suite.Result
	if err := json.Unmarshal(b, &res); err != nil {
		return nil, nil, fmt.Errorf("%s : %w", path, err)
	}
	ex := &Extra{}
	if len(res.Extra) > 0 {
		if err := json.Unmarshal(res.Extra, ex); err != nil {
			return nil, nil, fmt.Errorf("%s (extra) : %w", path, err)
		}
	}
	return &res, ex, nil
}

// ReadData lit les données propres à l'outil (« extra.data ») d'un result.json.
func ReadData(path string, v any) (*suite.Result, error) {
	res, ex, err := ReadResult(path)
	if err != nil {
		return nil, err
	}
	if len(ex.Data) == 0 {
		return res, fmt.Errorf("%s : aucune donnée d'outil", path)
	}
	return res, json.Unmarshal(ex.Data, v)
}

// VerifyArtifacts recalcule les empreintes déclarées dans result.json et
// renvoie la liste des fichiers absents ou modifiés.
func VerifyArtifacts(root string) ([]string, error) {
	res, _, err := ReadResult(root)
	if err != nil {
		return nil, err
	}
	var bad []string
	for _, a := range res.Artifacts {
		if strings.Contains(a.Path, "..") {
			bad = append(bad, a.Path)
			continue
		}
		sum, _, err := HashFile(filepath.Join(root, filepath.FromSlash(a.Path)))
		if err != nil || sum != a.SHA256 {
			bad = append(bad, a.Path)
		}
	}
	return bad, nil
}

// Worst renvoie le pire des deux statuts (vide : l'autre).
func Worst(a, b suite.Status) suite.Status {
	if a == "" {
		return b
	}
	if b.Rank() > a.Rank() {
		return b
	}
	return a
}

// ParseSeverity accepte les noms anglais et français (critique, haute,
// moyenne, basse/faible, info).
func ParseSeverity(v string) (suite.Severity, bool) {
	switch v {
	case "critical", "critique":
		return suite.SevCritical, true
	case "high", "haute", "elevee", "élevée":
		return suite.SevHigh, true
	case "medium", "moyenne":
		return suite.SevMedium, true
	case "low", "basse", "faible":
		return suite.SevLow, true
	case "info":
		return suite.SevInfo, true
	}
	return "", false
}
