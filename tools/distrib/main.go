// Commande distrib génère, hors ligne, les manifestes winget (1.6, archive
// zip contenant un exe portable) et Scoop d'une release, à partir de
// docs/distribution/distrib.yaml et du SHA256SUMS de la release. Rien n'est
// téléchargé ni soumis : la publication (winget-pkgs, bucket Scoop) reste
// manuelle.
//
//	go run ./tools/distrib -config docs/distribution/distrib.yaml -paquet feuillet -version 2.1.0 -sums SHA256SUMS -out dist/distrib
package main

import (
	"flag"
	"fmt"
	"os"
)

func main() {
	cfgPath := flag.String("config", "docs/distribution/distrib.yaml", "description des paquets")
	pkg := flag.String("paquet", "", "paquet (clé de distrib.yaml)")
	version := flag.String("version", "", "version publiée, ex. 2.1.0")
	sums := flag.String("sums", "", "SHA256SUMS de la release")
	out := flag.String("out", "dist/distrib", "dossier de sortie")
	flag.Parse()
	if *pkg == "" || *version == "" || *sums == "" {
		flag.Usage()
		os.Exit(7)
	}
	if err := run(*cfgPath, *pkg, *version, *sums, *out); err != nil {
		fmt.Fprintln(os.Stderr, "distrib:", err)
		os.Exit(3)
	}
}

func run(cfgPath, pkg, version, sumsPath, out string) error {
	cfg, err := LoadConfig(cfgPath)
	if err != nil {
		return err
	}
	sums, err := ReadSums(sumsPath)
	if err != nil {
		return err
	}
	assets, err := cfg.Assets(pkg, version, sums)
	if err != nil {
		return err
	}
	files, err := cfg.Winget(pkg, version, assets, out)
	if err != nil {
		return err
	}
	s, err := cfg.Scoop(pkg, version, assets, out)
	if err != nil {
		return err
	}
	for _, f := range append(files, s) {
		fmt.Println(f)
	}
	return nil
}
