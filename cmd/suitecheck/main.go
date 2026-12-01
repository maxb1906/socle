// Commande suitecheck : kit de conformité du contrat suite v1 en ligne de
// commande, pour la CI Windows des outils et pour Géomètre.
//
//	suitecheck [-tool aplomb] [-profile rapide,…] [-params p.json] [-deadline 5m]
//	           [-interrupt profil] [-allow-error] [-json] -- <exe> [arguments avant « suite »]
//
// Code de sortie : 0 conforme, 1 non conforme, 2 erreur d'utilisation.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/maxb1906/socle/v2/suite/conformance"
)

func main() {
	tool := flag.String("tool", "", "nom d'outil attendu")
	profiles := flag.String("profile", "", "profils à exécuter, séparés par des virgules (défaut : le premier)")
	params := flag.String("params", "", "fichier JSON de paramètres")
	deadline := flag.Duration("deadline", 5*time.Minute, "délai passé à l'outil")
	interrupt := flag.String("interrupt", "", "profil exécuté avec un délai court (résultat partiel attendu)")
	allowError := flag.Bool("allow-error", false, "accepter le statut error")
	asJSON := flag.Bool("json", false, "rapport JSON")
	flag.Parse()
	if flag.NArg() == 0 {
		fmt.Fprintln(os.Stderr, "usage: suitecheck [options] -- <exe> [args]")
		os.Exit(2)
	}
	o := conformance.Options{Command: flag.Args(), Tool: *tool, Deadline: *deadline, InterruptProfile: *interrupt, AllowError: *allowError,
		Log: func(f string, a ...any) { fmt.Fprintf(os.Stderr, f+"\n", a...) }}
	if *profiles != "" {
		o.Profiles = strings.Split(*profiles, ",")
	}
	if *params != "" {
		b, err := os.ReadFile(*params)
		if err == nil {
			err = json.Unmarshal(b, &o.Params)
		}
		if err != nil {
			fmt.Fprintln(os.Stderr, "params:", err)
			os.Exit(2)
		}
	}
	r, err := conformance.Run(o)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	if *asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		_ = enc.Encode(r)
	} else {
		for _, c := range r.Checks {
			mark := "ok  "
			if !c.OK {
				mark = "FAIL"
			}
			fmt.Printf("%s %-40s %s\n", mark, c.Name, func() string {
				if c.OK {
					return ""
				}
				return c.Detail
			}())
		}
	}
	if !r.OK() {
		fmt.Fprintf(os.Stderr, "%s %s : NON CONFORME (%d échec(s))\n", r.Tool, r.Version, len(r.Failures()))
		os.Exit(1)
	}
	fmt.Fprintf(os.Stderr, "%s %s : conforme au contrat suite v1\n", r.Tool, r.Version)
}
