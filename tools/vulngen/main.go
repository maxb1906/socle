// Commande vulngen : génère une base vulndb (JSON à embarquer dans un outil)
// depuis la NVD et le catalogue KEV de la CISA. AU BUILD uniquement :
//
//	go run github.com/maxb1906/socle/v2/tools/vulngen -cpe openbsd:openssh,apache:http_server -min-cvss 9 -o data.json
//	go run github.com/maxb1906/socle/v2/tools/vulngen -cpe-file produits.txt -kev -o data.json
//
// Variable NVD_API_KEY facultative (débit plus élevé).
package main

import (
	"bufio"
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"strings"

	"github.com/maxb1906/socle/v2/vulndb/gen"
)

func main() {
	out := flag.String("o", "data.json", "fichier de sortie")
	cpes := flag.String("cpe", "", "produits suivis, vendeur:produit séparés par des virgules")
	file := flag.String("cpe-file", "", "fichier de produits (un par ligne, # pour commenter)")
	kev := flag.Bool("kev", false, "seulement les vulnérabilités activement exploitées (KEV)")
	min := flag.Float64("min-cvss", 0, "garder aussi celles dont le score CVSS atteint ce seuil")
	flag.Parse()
	var list []string
	for _, c := range strings.Split(*cpes, ",") {
		if c = strings.TrimSpace(c); c != "" {
			list = append(list, c)
		}
	}
	if *file != "" {
		f, err := os.Open(*file)
		if err != nil {
			fail(err)
		}
		sc := bufio.NewScanner(f)
		for sc.Scan() {
			if l := strings.TrimSpace(strings.SplitN(sc.Text(), "#", 2)[0]); l != "" {
				list = append(list, l)
			}
		}
		_ = f.Close()
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	d, err := gen.Generate(ctx, gen.Options{CPEs: list, KEVOnly: *kev, MinCVSS: *min, APIKey: os.Getenv("NVD_API_KEY"), Log: os.Stderr})
	if err != nil {
		fail(err)
	}
	b, err := d.Marshal()
	if err != nil {
		fail(err)
	}
	if err := os.WriteFile(*out, b, 0o644); err != nil { //nolint:gosec // fichier de données du dépôt
		fail(err)
	}
	fmt.Println("écrit", *out, d.Size(), "vulnérabilités")
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "vulngen :", err)
	os.Exit(1)
}
