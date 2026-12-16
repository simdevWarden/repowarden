package pkgroot

import (
	"os"
	"path/filepath"
	"testing"
)

func install(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	for _, f := range []string{"bin/repowarden", "hooks/lib/i18n/fr.sh"} {
		p := filepath.Join(dir, f)
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	real, _ := filepath.EvalSymlinks(dir)
	return real
}

func TestFind(t *testing.T) {
	root := install(t)
	none := func(string) string { return "" }
	// Binaire dans un sous-dossier de l'installation (clone : dist/), atteint par un lien symbolique
	exe := filepath.Join(root, "dist", "repowarden")
	if err := os.MkdirAll(filepath.Dir(exe), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(exe, nil, 0o700); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(t.TempDir(), "repowarden")
	if err := os.Symlink(exe, link); err != nil {
		t.Skipf("liens symboliques indisponibles : %v", err) // Windows sans mode développeur
	}
	got, err := Find(none, func() (string, error) { return link, nil })
	if err != nil || got != root {
		t.Fatalf("Find = %q, %v ; attendu %q", got, err, root)
	}
	// REPOWARDEN_ROOT l'emporte, et doit être une installation
	other := install(t)
	got, err = Find(func(k string) string { return map[string]string{"REPOWARDEN_ROOT": other}[k] }, nil)
	if err != nil || got != other {
		t.Fatalf("REPOWARDEN_ROOT : %q, %v", got, err)
	}
	if _, err := Find(func(string) string { return t.TempDir() }, nil); err == nil {
		t.Fatal("REPOWARDEN_ROOT invalide accepté")
	}
	if _, err := Find(none, func() (string, error) { return filepath.Join(t.TempDir(), "x"), nil }); err == nil {
		t.Fatal("installation absente non signalée")
	}
}
