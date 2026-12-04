package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

// Text est un texte FR/NL/EN.
type Text struct {
	FR string `yaml:"fr"`
	NL string `yaml:"nl"`
	EN string `yaml:"en"`
}

// Package décrit un paquet distribué (distrib.yaml).
type Package struct {
	ID          string   `yaml:"id"`    // identifiant winget, ex. Maxb1906.Feuillet
	Name        string   `yaml:"nom"`   // nom affiché
	Repo        string   `yaml:"depot"` // dépôt GitHub sous le propriétaire
	Exe         string   `yaml:"exe"`   // exe principal, à la racine de l'archive
	Alias       string   `yaml:"alias"` // commande (winget PortableCommandAlias, Scoop bin)
	Data        string   `yaml:"donnees"`
	Archive     string   `yaml:"archive,omitempty"` // modèle, défaut {paquet}-{version}-windows-{arch}.zip
	Short       Text     `yaml:"court"`
	Description Text     `yaml:"description"`
	Tags        []string `yaml:"tags"`
}

// Config est distrib.yaml.
type Config struct {
	Owner     string              `yaml:"proprietaire"` // compte GitHub
	Publisher string              `yaml:"editeur"`
	License   string              `yaml:"licence"`
	Packages  map[string]*Package `yaml:"paquets"`
}

// Asset est une archive d'une architecture.
type Asset struct {
	Arch   string // amd64 | arm64
	Name   string
	URL    string
	SHA256 string // minuscules
}

var (
	reID      = regexp.MustCompile(`^[A-Za-z0-9][-.A-Za-z0-9]*\.[-.A-Za-z0-9]+$`)
	reVersion = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.]+)?$`)
	reSum     = regexp.MustCompile(`^[0-9a-f]{64}$`)
	reAlias   = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)
)

// Archs : architectures publiées.
var Archs = []string{"amd64", "arm64"}

// LoadConfig lit et vérifie distrib.yaml.
func LoadConfig(path string) (*Config, error) {
	b, err := os.ReadFile(path) //nolint:gosec // G304 : outil de génération
	if err != nil {
		return nil, err
	}
	var c Config
	if err := yaml.Unmarshal(b, &c); err != nil {
		return nil, err
	}
	var errs []error
	if c.Owner == "" || c.Publisher == "" || c.License == "" {
		errs = append(errs, errors.New("proprietaire, editeur et licence obligatoires"))
	}
	for name, p := range c.Packages {
		bad := func(f string, a ...any) { errs = append(errs, fmt.Errorf("%s : "+f, append([]any{name}, a...)...)) }
		if !reID.MatchString(p.ID) {
			bad("id winget invalide %q", p.ID)
		}
		if p.Name == "" || p.Repo == "" || !strings.HasSuffix(strings.ToLower(p.Exe), ".exe") || strings.ContainsAny(p.Exe, `/\`) {
			bad("nom, depot et exe (à la racine de l'archive) obligatoires")
		}
		if !reAlias.MatchString(p.Alias) {
			bad("alias invalide %q", p.Alias)
		}
		if p.Short.FR == "" || p.Short.EN == "" || p.Short.NL == "" || len(p.Short.EN) > 256 {
			bad("court FR/NL/EN obligatoire (256 caractères au plus)")
		}
		if p.Archive == "" {
			p.Archive = "{paquet}-{version}-windows-{arch}.zip"
		}
	}
	return &c, errors.Join(errs...)
}

// ReadSums lit un SHA256SUMS (« empreinte  nom », « ./ » et « * » tolérés).
func ReadSums(path string) (map[string]string, error) {
	f, err := os.Open(path) //nolint:gosec // G304 : idem
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	m := map[string]string{}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		sum, name, ok := strings.Cut(strings.TrimSpace(sc.Text()), " ")
		if !ok {
			continue
		}
		name = strings.TrimPrefix(strings.TrimPrefix(strings.TrimSpace(name), "*"), "./")
		m[name] = strings.ToLower(sum)
	}
	return m, sc.Err()
}

// Assets résout les archives d'un paquet dans le SHA256SUMS.
func (c *Config) Assets(name, version string, sums map[string]string) ([]Asset, error) {
	p := c.Packages[name]
	if p == nil {
		return nil, fmt.Errorf("paquet inconnu %q", name)
	}
	if !reVersion.MatchString(version) {
		return nil, fmt.Errorf("version invalide %q", version)
	}
	var out []Asset
	for _, arch := range Archs {
		file := strings.NewReplacer("{paquet}", name, "{version}", version, "{arch}", arch).Replace(p.Archive)
		sum, ok := sums[file]
		if !ok {
			return nil, fmt.Errorf("%s absent du SHA256SUMS", file)
		}
		if !reSum.MatchString(sum) {
			return nil, fmt.Errorf("%s : empreinte invalide", file)
		}
		out = append(out, Asset{Arch: arch, Name: file, SHA256: sum,
			URL: fmt.Sprintf("https://github.com/%s/%s/releases/download/v%s/%s", c.Owner, p.Repo, version, file)})
	}
	return out, nil
}

// ---- winget (schéma 1.6, manifeste multi-fichiers) ----

const wingetSchema = "1.6.0"

type wingetVersion struct {
	PackageIdentifier string `yaml:"PackageIdentifier"`
	PackageVersion    string `yaml:"PackageVersion"`
	DefaultLocale     string `yaml:"DefaultLocale"`
	ManifestType      string `yaml:"ManifestType"`
	ManifestVersion   string `yaml:"ManifestVersion"`
}

type nestedFile struct {
	RelativeFilePath     string `yaml:"RelativeFilePath"`
	PortableCommandAlias string `yaml:"PortableCommandAlias"`
}

type wingetInstaller struct {
	Architecture    string `yaml:"Architecture"`
	InstallerUrl    string `yaml:"InstallerUrl"` //nolint:revive // nom imposé par le schéma winget
	InstallerSha256 string `yaml:"InstallerSha256"`
}

type wingetInstallers struct {
	PackageIdentifier    string            `yaml:"PackageIdentifier"`
	PackageVersion       string            `yaml:"PackageVersion"`
	InstallerType        string            `yaml:"InstallerType"`
	NestedInstallerType  string            `yaml:"NestedInstallerType"`
	NestedInstallerFiles []nestedFile      `yaml:"NestedInstallerFiles"`
	Installers           []wingetInstaller `yaml:"Installers"`
	ManifestType         string            `yaml:"ManifestType"`
	ManifestVersion      string            `yaml:"ManifestVersion"`
}

type wingetLocale struct {
	PackageIdentifier string   `yaml:"PackageIdentifier"`
	PackageVersion    string   `yaml:"PackageVersion"`
	PackageLocale     string   `yaml:"PackageLocale"`
	Publisher         string   `yaml:"Publisher,omitempty"`
	PublisherUrl      string   `yaml:"PublisherUrl,omitempty"` //nolint:revive // schéma winget
	PackageName       string   `yaml:"PackageName,omitempty"`
	PackageUrl        string   `yaml:"PackageUrl,omitempty"` //nolint:revive // schéma winget
	License           string   `yaml:"License,omitempty"`
	LicenseUrl        string   `yaml:"LicenseUrl,omitempty"` //nolint:revive // schéma winget
	ShortDescription  string   `yaml:"ShortDescription"`
	Description       string   `yaml:"Description,omitempty"`
	Tags              []string `yaml:"Tags,omitempty"`
	ManifestType      string   `yaml:"ManifestType"`
	ManifestVersion   string   `yaml:"ManifestVersion"`
}

func writeYAML(path, schema string, v any) error {
	b, err := yaml.Marshal(v)
	if err != nil {
		return err
	}
	head := "# Généré par socle/tools/distrib — ne pas modifier à la main.\n# yaml-language-server: $schema=https://aka.ms/winget-manifest." + schema + ".schema.json\n"
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, append([]byte(head), b...), 0o644) //nolint:gosec // G306 : manifeste public
}

// Winget écrit les manifestes dans out/winget/manifests/<l>/<Éditeur>/<Paquet>/<version>/.
func (c *Config) Winget(name, version string, assets []Asset, out string) ([]string, error) {
	p := c.Packages[name]
	parts := strings.Split(p.ID, ".")
	dir := filepath.Join(append([]string{out, "winget", "manifests", strings.ToLower(p.ID[:1])}, append(parts, version)...)...)
	arch := map[string]string{"amd64": "x64", "arm64": "arm64"}
	inst := wingetInstallers{PackageIdentifier: p.ID, PackageVersion: version, InstallerType: "zip", NestedInstallerType: "portable",
		NestedInstallerFiles: []nestedFile{{RelativeFilePath: p.Exe, PortableCommandAlias: p.Alias}},
		ManifestType:         "installer", ManifestVersion: wingetSchema}
	for _, a := range assets {
		inst.Installers = append(inst.Installers, wingetInstaller{Architecture: arch[a.Arch], InstallerUrl: a.URL, InstallerSha256: strings.ToUpper(a.SHA256)})
	}
	home := fmt.Sprintf("https://github.com/%s/%s", c.Owner, p.Repo)
	files := map[string]any{
		p.ID + ".yaml":           wingetVersion{p.ID, version, "fr-FR", "version", wingetSchema},
		p.ID + ".installer.yaml": inst,
		p.ID + ".locale.fr-FR.yaml": wingetLocale{PackageIdentifier: p.ID, PackageVersion: version, PackageLocale: "fr-FR",
			Publisher: c.Publisher, PublisherUrl: "https://github.com/" + c.Owner, PackageName: p.Name, PackageUrl: home,
			License: c.License, LicenseUrl: home + "/blob/main/LICENSE", ShortDescription: p.Short.FR, Description: p.Description.FR,
			Tags: p.Tags, ManifestType: "defaultLocale", ManifestVersion: wingetSchema},
		p.ID + ".locale.en-US.yaml": wingetLocale{PackageIdentifier: p.ID, PackageVersion: version, PackageLocale: "en-US",
			ShortDescription: p.Short.EN, Description: p.Description.EN, ManifestType: "locale", ManifestVersion: wingetSchema},
		p.ID + ".locale.nl-NL.yaml": wingetLocale{PackageIdentifier: p.ID, PackageVersion: version, PackageLocale: "nl-NL",
			ShortDescription: p.Short.NL, Description: p.Description.NL, ManifestType: "locale", ManifestVersion: wingetSchema},
	}
	var written []string
	for f, v := range files {
		kind := "locale"
		switch {
		case strings.HasSuffix(f, ".installer.yaml"):
			kind = "installer"
		case strings.HasSuffix(f, ".fr-FR.yaml"):
			kind = "defaultLocale"
		case f == p.ID+".yaml":
			kind = "version"
		}
		path := filepath.Join(dir, f)
		if err := writeYAML(path, kind+"."+wingetSchema, v); err != nil {
			return nil, err
		}
		written = append(written, path)
	}
	sort.Strings(written)
	return written, nil
}

// ---- Scoop ----

// Scoop écrit out/scoop/bucket/<paquet>.json.
func (c *Config) Scoop(name, version string, assets []Asset, out string) (string, error) {
	p := c.Packages[name]
	home := fmt.Sprintf("https://github.com/%s/%s", c.Owner, p.Repo)
	scoopArch := map[string]string{"amd64": "64bit", "arm64": "arm64"}
	archs := map[string]any{}
	auto := map[string]any{}
	for _, a := range assets {
		archs[scoopArch[a.Arch]] = map[string]string{"url": a.URL, "hash": a.SHA256}
		tpl := strings.NewReplacer("{paquet}", name, "{version}", "$version", "{arch}", a.Arch).Replace(p.Archive)
		auto[scoopArch[a.Arch]] = map[string]string{"url": home + "/releases/download/v$version/" + tpl}
	}
	m := map[string]any{
		"version": version, "description": p.Short.EN, "homepage": home, "license": c.License,
		"architecture": archs, "bin": [][]string{{p.Exe, p.Alias}}, "shortcuts": [][]string{{p.Exe, p.Name}},
		"checkver":   map[string]string{"github": home},
		"autoupdate": map[string]any{"architecture": auto, "hash": map[string]string{"url": "$baseurl/SHA256SUMS"}},
		"notes":      []string{p.Description.EN},
	}
	if p.Data != "" {
		m["persist"] = p.Data
	}
	b, err := json.MarshalIndent(m, "", "    ")
	if err != nil {
		return "", err
	}
	path := filepath.Join(out, "scoop", "bucket", name+".json")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return "", err
	}
	return path, os.WriteFile(path, append(b, '\n'), 0o644) //nolint:gosec // G306 : manifeste public
}
