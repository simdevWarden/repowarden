package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestNames(t *testing.T) {
	if Name("windows", "arm64") != "repowarden-windows-arm64.exe" || Name("darwin", "arm64") != "repowarden-darwin-arm64" {
		t.Fatal("noms inattendus")
	}
}

// Construction réelle pour toutes les plateformes (compilation croisée), lancée seulement avec REPOWARDEN_DIST_TEST
// (une minute environ) : la CI la lance, pas chaque go test local.
func TestBuild(t *testing.T) {
	if os.Getenv("REPOWARDEN_DIST_TEST") == "" {
		t.Skip("REPOWARDEN_DIST_TEST non défini")
	}
	if err := os.Chdir("../.."); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(t.TempDir(), "dist")
	if err := build(dir); err != nil {
		t.Fatal(err)
	}
	for _, tg := range Targets {
		st, err := os.Stat(filepath.Join(dir, Name(tg.OS, tg.Arch)))
		if err != nil || st.Size() == 0 {
			t.Errorf("%s/%s absent", tg.OS, tg.Arch)
		}
	}
}
