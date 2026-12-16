// Commande gen-assistant-kb : régénère internal/assistant/generated/app_knowledge.json.
//
// Usage (depuis internal/assistant, via go generate) :
//
//	go run ../../cmd/gen-assistant-kb
//	go run ../../cmd/gen-assistant-kb -check   # échoue si le fichier est obsolète
package main

import (
	"bytes"
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"homolog/internal/assistant/kbgen"
)

func main() {
	root := flag.String("root", "../..", "racine du dépôt")
	out := flag.String("out", "generated/app_knowledge.json", "fichier JSON de sortie")
	check := flag.Bool("check", false, "vérifie uniquement que le fichier est à jour")
	flag.Parse()

	entries, err := kbgen.Generate(*root)
	if err != nil {
		fmt.Fprintln(os.Stderr, "gen-assistant-kb :", err)
		os.Exit(1)
	}
	data, err := kbgen.Marshal(entries)
	if err != nil {
		fmt.Fprintln(os.Stderr, "gen-assistant-kb :", err)
		os.Exit(1)
	}

	if *check {
		current, rerr := os.ReadFile(*out)
		if rerr != nil || !bytes.Equal(current, data) {
			fmt.Fprintln(os.Stderr, "gen-assistant-kb : base obsolète — exécuter : go generate ./internal/assistant/...")
			os.Exit(1)
		}
		fmt.Printf("gen-assistant-kb : base à jour (%d fiches).\n", len(entries))
		return
	}

	if err := os.MkdirAll(filepath.Dir(*out), 0o755); err != nil {
		fmt.Fprintln(os.Stderr, "gen-assistant-kb :", err)
		os.Exit(1)
	}
	if err := os.WriteFile(*out, data, 0o644); err != nil {
		fmt.Fprintln(os.Stderr, "gen-assistant-kb :", err)
		os.Exit(1)
	}
	fmt.Printf("gen-assistant-kb : %d fiches écrites dans %s\n", len(entries), *out)
}
