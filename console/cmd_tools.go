package console

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"text/tabwriter"

	"github.com/maxb1906/socle/v2/console/internal/catalog"
)

func init() {
	commands["tools"] = command{run: cmdTools}
}

// cmdTools affiche l'état de la suite : outils présents, versions,
// intégrité, conformité au contrat. --verify exécute « suite info ».
func cmdTools(e *env, args []string) int {
	if len(args) > 0 && args[0] == "manifest" {
		return cmdToolsManifest(e, args[1:])
	}
	fs := e.newFlags("tools")
	verify := fs.Bool("verify", false, "")
	asJSON := fs.Bool("json", false, "")
	if code, ok := e.parse(fs, args); !ok {
		return code
	}
	c := e.catalog(*verify)
	if *asJSON {
		enc := json.NewEncoder(e.stdout)
		enc.SetIndent("", "  ")
		_ = enc.Encode(c)
		return toolsExit(c, *verify)
	}
	fmt.Fprintln(e.stdout, e.T("tools.dir", "dir", c.Dir))
	if c.Manifest != nil {
		fmt.Fprintln(e.stdout, e.T("tools.suite", "version", c.Manifest.Suite, "n", fmt.Sprint(len(c.Manifest.Tools))))
	} else {
		fmt.Fprintln(e.stdout, e.T("tools.no_manifest", "error", c.ManifestErr))
	}
	tw := tabwriter.NewWriter(e.stdout, 2, 4, 2, ' ', 0)
	fmt.Fprintln(tw, e.T("tools.header"))
	for _, st := range c.Status {
		ver, contract := "-", "-"
		if st.Entry != nil {
			ver, contract = st.Entry.Version, st.Entry.Contract
		}
		if st.Manifest != nil {
			contract = st.Manifest.Contract
		}
		state := e.T("catalog.state." + string(st.State))
		if st.Reason != "" {
			state += " — " + e.T(st.Reason, "detail", st.Detail)
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\n", st.Tool, st.Arch, ver, contract, state)
	}
	_ = tw.Flush()
	missing := 0
	for _, k := range catalog.Known() {
		if catalog.Own(k.ID) && c.Get(k.ID, "amd64") == nil && c.Get(k.ID, "arm64") == nil {
			fmt.Fprintln(e.stdout, e.T("tools.absent", "tool", k.Name))
			missing++
		}
	}
	return toolsExit(c, *verify)
}

// toolsExit : 2 si un exe est modifié ou non conforme, 1 s'il manque des outils.
func toolsExit(c *catalog.Catalog, verified bool) int {
	code := 0
	if c.Manifest == nil {
		return 2
	}
	for _, st := range c.Status {
		switch st.State {
		case catalog.StateModified, catalog.StateNonConformant, catalog.StateIncompatible:
			return 2
		case catalog.StateMissing, catalog.StateUnlisted:
			code = 1
		}
	}
	return code
}

// cmdToolsManifest génère outils/manifest.json (construction du bundle) :
//
//	geometre tools manifest --dir outils --suite 1.0.0 --lock outils.lock.json
func cmdToolsManifest(e *env, args []string) int {
	fs := e.newFlags("manifest")
	dir := fs.String("dir", e.layout.Tools, "")
	suiteVersion := fs.String("suite", version, "")
	lock := fs.String("lock", "", "")
	goos := fs.String("os", "windows", "")
	if code, ok := e.parse(fs, args); !ok {
		return code
	}
	meta := map[string]catalog.Meta{}
	if *lock != "" {
		l, err := ReadLock(*lock)
		if err != nil {
			return e.fail(err)
		}
		for _, t := range l.Tools {
			meta[t.Tool] = catalog.Meta{Version: t.Version, Contract: t.Contract, Source: t.Repo + "@" + t.Ref}
		}
	}
	if *goos == "" {
		*goos = runtime.GOOS
	}
	m, err := catalog.Generate(*dir, *suiteVersion, *goos, meta)
	if err != nil {
		return e.fail(err)
	}
	p := filepath.Join(*dir, catalog.ManifestFile)
	if err := catalog.WriteManifest(p, m); err != nil {
		return e.fail(err)
	}
	fmt.Fprintln(e.stdout, e.T("tools.manifest_written", "path", p, "n", fmt.Sprint(len(m.Tools))))
	return 0
}

// Lock est outils.lock.json : la version épinglée de chaque outil du bundle.
type Lock struct {
	Tools []LockEntry `json:"tools"`
}

// LockEntry épingle un outil : dépôt, révision, version, contrat, et la
// commande qui le construit (exécutée à la racine du dépôt, {version}
// remplacé) avec les fichiers produits par architecture (source → nom dans
// outils/<arch>/).
type LockEntry struct {
	Tool     string                       `json:"tool"`
	Repo     string                       `json:"repo"`
	Ref      string                       `json:"ref"`
	Version  string                       `json:"version"`
	Contract string                       `json:"contract"`
	Build    string                       `json:"build"`
	Files    map[string]map[string]string `json:"files"`
	Note     string                       `json:"note,omitempty"`
}

// ReadLock lit un fichier d'épinglage.
func ReadLock(path string) (*Lock, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var l Lock
	if err := json.Unmarshal(b, &l); err != nil {
		return nil, fmt.Errorf("%s: %w", filepath.Base(path), err)
	}
	return &l, nil
}
