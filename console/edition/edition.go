// Package edition décrit une édition du moteur de console commun
// (réorganisation des suites, § 5) : Géomètre (audit), Casse (dépannage) et
// Établi (intervention) partagent le même code et ne diffèrent que par leur
// catalogue d'outils, leurs profils, leur nom, leur couleur et leur
// politique d'exécution à distance.
//
// Une console accepte aussi les outils d'une autre suite s'ils sont présents
// dans outils/ (bundle « suite-complete ») : le registre ci-dessous connaît
// tous les outils des suites.
package edition

import (
	"io"
	"io/fs"
	"sync"

	"github.com/maxb1906/socle/v2/suite"
)

// Suites.
const (
	Geometre = "geometre"
	Casse    = "casse"
	Etabli   = "etabli"
	Feuillet = "feuillet" // produit autonome
)

// Tool est un outil connu des suites.
type Tool struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Base   string `json:"base"`   // nom de l'exe sans extension
	Domain string `json:"domain"` // domaine de la synthèse (celui que l'outil déclare)
	Suite  string `json:"suite"`  // suite d'appartenance
}

// Registry est la liste de tous les outils des suites, suite par suite.
var Registry = []Tool{
	{"aplomb", "Aplomb", "aplomb", "securite-windows", Geometre},
	{"arpent", "Arpent", "arpent", "reseau", Geometre},
	{"releve", "Relevé", "releve", "applicatif", Geometre},
	{"cadastre", "Cadastre", "cadastre", "stockage", Geometre},
	{"trousseau", "Trousseau", "trousseau", "active-directory", Geometre},
	// Nouveaux outils d'audit (pistes du 03/12/2026, noms provisoires à confirmer par Maxime).
	{"faitage", "Faîtage", "faitage", "m365", Geometre},
	{"etai", "Étai", "etai", "sauvegardes", Geometre},
	{"huisserie", "Huisserie", "huisserie", "partages", Geometre},
	{"facade", "Façade", "facade", "exposition", Geometre},
	{"calibre", "Calibre", "calibre", "equipements-reseau", Geometre},
	{"girouette", "Girouette", "girouette", "wifi", Geometre},
	{"charpente", "Charpente", "charpente", "serveurs", Geometre},
	{"epure", "Épure", "epure", "documentation", Geometre},
	{"presse", "Presse", "presse", "impression", Casse},
	{"trame", "Trame", "trame", "peripheriques", Casse},
	{"mire", "Mire", "mire", "ecrans", Casse},
	{"loupe", "Loupe", "loupe", "poste", Casse},
	{"jalon", "Jalon", "jalon", "connectivite", Casse},
	{"tamis", "Tamis", "tamis", "trafic", Casse},
	{"rodage", "Rodage", "rodage-cli", "materiel", Casse},
	// Nouveaux outils de dépannage (pistes du 03/12/2026, noms provisoires).
	{"diapason", "Diapason", "diapason", "audio-visio", Casse},
	{"plumier", "Plumier", "plumier", "bureautique", Casse},
	{"poincon", "Poinçon", "poincon", "carte-a-puce", Casse},
	{"ragreage", "Ragréage", "ragreage", "windows-update", Casse},
	{"loquet", "Loquet", "loquet", "session", Casse},
	{"lucarne", "Lucarne", "lucarne", "navigateurs", Casse},
	{"raccord", "Raccord", "raccord", "partages", Casse},
	{"baluchon", "Baluchon", "baluchon", "migration", Etabli},
	{"equerre", "Équerre", "equerre", "conformite", Etabli},
	{"purge", "Purge", "purge", "nettoyage", Etabli},
	{"scelle", "Scellé", "scelle", "forensic", Etabli},
	// Nouveaux outils d'intervention (pistes du 03/12/2026, noms provisoires).
	{"rabot", "Rabot", "rabot", "effacement", Etabli},
	{"calque", "Calque", "calque", "reinstallation", Etabli},
	{"assise", "Assise", "assise", "deploiement", Etabli},
	{"etau", "Étau", "etau", "durcissement", Etabli},
	{"brouette", "Brouette", "brouette", "migration", Etabli},
	{"furet", "Furet", "furet", "ioc", Etabli},
	{"feuillet", "Feuillet", "feuillet", "bureautique", Feuillet},
}

// Lookup renvoie l'outil id du registre (nil s'il est inconnu).
func Lookup(id string) *Tool {
	for i := range Registry {
		if Registry[i].ID == id {
			return &Registry[i]
		}
	}
	return nil
}

// Launcher est une entrée « hors bilan » : un outil que la console ouvre
// (son interface) sans l'inclure dans un bilan, s'il est présent.
type Launcher struct {
	ID      string     `json:"id"`
	Tool    string     `json:"tool,omitempty"` // outil du registre (exe de outils/) ; vide : la console elle-même
	Section string     `json:"section"`        // section d'affichage (bureautique, interventions…)
	Label   suite.Text `json:"label"`
	Desc    suite.Text `json:"desc"`
	Args    []string   `json:"args,omitempty"`
}

// Command est une commande propre à une édition (extension de la CLI).
type Command struct {
	Name string
	Help suite.Text
	Run  func(args []string, stdin io.Reader, stdout, stderr io.Writer) int
}

// Edition paramètre le moteur de console.
type Edition struct {
	ID       string     // geometre, casse, etabli : exe, <id>-data, variables <ID>_DATA…
	Name     string     // nom affiché : Géomètre, Casse, Établi
	Dir      string     // dossier de travail distant : C:\ProgramData\<Dir>
	Kind     suite.Text // Audit, Dépannage, Intervention
	Subtitle suite.Text // sous-titre de la suite (§ 2)
	Accent   string     // couleur d'accent (CSS)
	Tools    []string   // outils de la suite, dans l'ordre de présentation
	Profiles fs.FS      // profils livrés (*.yaml à la racine)
	// Remote autorise par défaut les cibles distantes (WinRM). Sinon, seul un
	// profil marqué « remote: true » peut viser une autre machine.
	Remote    bool
	Launchers []Launcher
	Commands  []Command
	Version   string
}

// Own indique si l'outil appartient à la suite de l'édition.
func (e *Edition) Own(tool string) bool {
	for _, t := range e.Tools {
		if t == tool {
			return true
		}
	}
	return false
}

// Ordered renvoie le registre dans l'ordre de l'édition : ses outils d'abord,
// puis ceux des autres suites.
func (e *Edition) Ordered() []Tool {
	var out []Tool
	for _, id := range e.Tools {
		if t := Lookup(id); t != nil {
			out = append(out, *t)
		}
	}
	for _, t := range Registry {
		if !e.Own(t.ID) {
			out = append(out, t)
		}
	}
	return out
}

var (
	mu      sync.RWMutex
	current *Edition
)

// Set fixe l'édition courante (au démarrage de la console).
func Set(e *Edition) {
	mu.Lock()
	defer mu.Unlock()
	current = e
}

// Current renvoie l'édition courante (l'édition de référence si aucune n'a
// été fixée : tests du moteur).
func Current() *Edition {
	mu.RLock()
	defer mu.RUnlock()
	if current == nil {
		return &Reference
	}
	return current
}

// Reference est l'édition de référence du moteur (tests) : le catalogue et
// les profils historiques de Géomètre, distant autorisé.
var Reference = Edition{
	ID: Geometre, Name: "Géomètre", Dir: "Geometre",
	Kind:   suite.T3("Audit", "Audit", "Audit"),
	Accent: "#1f5f8b",
	Tools:  []string{"aplomb", "arpent", "jalon", "releve", "cadastre", "rodage", "tamis", "scelle", "trousseau"},
	Remote: true, Version: "dev",
}
