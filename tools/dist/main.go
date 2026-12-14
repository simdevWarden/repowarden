// Commande dist : construit le binaire Go de repowarden pour chaque plateforme, dans dist/, avant la publication npm
// (ticket #627).
//
// Pourquoi : le paquet npm embarque un binaire par plateforme ; bin/repowarden.js lance celui de la machine, et
// revient au point d'entrée bash s'il n'y en a pas (plateforme non prévue, clone sans binaires).
//
//	go run ./tools/dist            # dans le dossier du paquet
package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

// Targets : plateformes publiées (nom du fichier : repowarden-<os>-<arch>[.exe], noms de Node : win32, x64…
// traduits par bin/repowarden.js).
var Targets = []struct{ OS, Arch string }{
	{"darwin", "arm64"}, {"darwin", "amd64"},
	{"linux", "amd64"}, {"linux", "arm64"},
	{"windows", "amd64"}, {"windows", "arm64"},
}

// Name : nom du binaire de la plateforme.
func Name(goos, goarch string) string {
	n := "repowarden-" + goos + "-" + goarch
	if goos == "windows" {
		n += ".exe"
	}
	return n
}

func main() {
	if err := build("dist"); err != nil {
		fmt.Fprintln(os.Stderr, "✖", err)
		os.Exit(1)
	}
}

func build(dir string) error {
	if err := os.RemoveAll(dir); err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	for _, t := range Targets {
		out := filepath.Join(dir, Name(t.OS, t.Arch))
		// Reproductible et léger : sans cgo, chemins et symboles de débogage retirés
		cmd := exec.Command("go", "build", "-trimpath", "-ldflags=-s -w", "-o", out, "./cmd/repowarden")
		cmd.Env = append(os.Environ(), "CGO_ENABLED=0", "GOOS="+t.OS, "GOARCH="+t.Arch)
		cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
		if err := cmd.Run(); err != nil {
			return fmt.Errorf("%s/%s : %w", t.OS, t.Arch, err)
		}
		fmt.Println("✔", out)
	}
	return nil
}
