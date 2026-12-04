// Commande refconstats génère le site statique des pages de référence des
// constats : index.html et <outil>/<id>.html, en FR, NL et EN sur la même
// page, sans script ni ressource externe. Sources : catalogues YAML au format
// du socle (referentiel/constats/*.yaml) et sorties JSON de
// « <outil> suite catalog --json » (prioritaires pour un même outil). Les
// exigences CyFun rattachées viennent des correspondances du référentiel.
//
//	go run ./tools/refconstats -out dist/constats [-catalogues referentiel/constats] [catalog-*.json…]
package main

import (
	"flag"
	"fmt"
	"os"
)

func main() {
	out := flag.String("out", "dist/constats", "dossier de sortie")
	dir := flag.String("catalogues", "referentiel/constats", "catalogues YAML du socle")
	flag.Parse()
	cats, err := Load(*dir, flag.Args())
	if err != nil {
		fmt.Fprintln(os.Stderr, "refconstats:", err)
		os.Exit(3)
	}
	n, err := Generate(cats, *out)
	if err != nil {
		fmt.Fprintln(os.Stderr, "refconstats:", err)
		os.Exit(3)
	}
	fmt.Printf("%d pages (%d outils) dans %s\n", n, len(cats), *out)
}
