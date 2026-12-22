package commands

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
)

// Faux outils joués par le binaire de test lui-même (aucun script) : recopié sous le nom gh ou opencode dans un
// dossier placé en tête du PATH, il se reconnaît à son nom et imite l'outil ; sinon il lance les tests. Pourquoi :
// tests en Go seulement, identiques sous Windows, macOS et Linux.
func TestMain(m *testing.M) {
	switch strings.TrimSuffix(filepath.Base(os.Args[0]), ".exe") {
	case "gh":
		os.Exit(fakeGh(os.Args[1:]))
	case "opencode":
		os.Exit(fakeOpencode(os.Args[1:]))
	}
	code := m.Run()
	if fakesDir != "" {
		_ = os.RemoveAll(fakesDir)
	}
	os.Exit(code)
}

var (
	fakesOnce sync.Once
	fakesDir  string
	fakesErr  error
)

// installFakes : dossier contenant les faux outils demandés (copies du binaire de test), créé une fois par outil.
func installFakes(t *testing.T, tools ...string) string {
	t.Helper()
	fakesOnce.Do(func() {
		fakesDir, fakesErr = os.MkdirTemp("", "repowarden-fakes-")
	})
	if fakesErr != nil {
		t.Fatal(fakesErr)
	}
	dir := filepath.Join(fakesDir, strings.Join(tools, "-"))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	for _, tool := range tools {
		dst := filepath.Join(dir, tool)
		if runtime.GOOS == "windows" {
			dst += ".exe"
		}
		if _, err := os.Stat(dst); err == nil {
			continue
		}
		if err := copyFile(self, dst); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

// fakeLog note un appel dans $FAKE_DIR/<outil>.log.
func fakeLog(tool string, args []string) {
	dir := os.Getenv("FAKE_DIR")
	if dir == "" {
		return
	}
	f, err := os.OpenFile(filepath.Join(dir, tool+".log"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	defer f.Close()
	fmt.Fprintln(f, strings.Join(args, " "))
}

// fakeGh : gh auth status (FAKE_GH_LOGGED_OUT pour déconnecter), gh issue view (JSON de FAKE_ISSUE).
func fakeGh(args []string) int {
	fakeLog("gh", args)
	switch {
	case len(args) >= 2 && args[0] == "auth" && args[1] == "status":
		if os.Getenv("FAKE_GH_LOGGED_OUT") != "" {
			return 1
		}
		return 0
	case len(args) >= 2 && args[0] == "issue" && args[1] == "view":
		fmt.Println(os.Getenv("FAKE_ISSUE"))
		return 0
	}
	return 0
}

// fakeOpencode : premier temps (sans --session) : une session et un plan, rien de modifié ; second temps
// (--session) : un fichier modifié dans le dossier courant et le compte rendu écrit là où le message le demande.
// FAKE_OPENCODE_EXIT : code de sortie imposé.
// FAKE_OPENCODE_FAIL_MODEL : modèles (séparés par virgule) pour lesquels la commande échoue (code 3), pour simuler
// un modèle indisponible et exercer le repli. FAKE_OPENCODE_NO_SESSION : modèle qui répond sans session (code 0),
// pour simuler une sortie inexploitable et exercer le repli là aussi.
func fakeOpencode(args []string) int {
	fakeLog("opencode", args)
	model := ""
	for i, a := range args {
		if a == "--model" && i+1 < len(args) {
			model = args[i+1]
		}
	}
	if fail := os.Getenv("FAKE_OPENCODE_FAIL_MODEL"); fail != "" {
		for _, m := range strings.Split(fail, ",") {
			if strings.TrimSpace(m) == model && model != "" {
				fmt.Fprintln(os.Stderr, "échec simulé modèle")
				return 3
			}
		}
	}
	if code := os.Getenv("FAKE_OPENCODE_EXIT"); code != "" {
		fmt.Fprintln(os.Stderr, "échec simulé")
		var n int
		fmt.Sscan(code, &n)
		return n
	}
	resumed := false
	for _, a := range args {
		if a == "--session" {
			resumed = true
		}
	}
	msg := args[len(args)-1]
	if !resumed {
		if ns := os.Getenv("FAKE_OPENCODE_NO_SESSION"); ns != "" && ns == model {
			fmt.Println(`{"type":"text","part":{"type":"text","text":"Plan sans session"}}`)
			return 0
		}
		fmt.Println(`{"type":"step_start","sessionID":"ses_test"}`)
		fmt.Println(`{"type":"text","sessionID":"ses_test","part":{"type":"text","text":"Plan : 1. écrire change.txt"}}`)
		return 0
	}
	_ = os.WriteFile("change.txt", []byte("fait\n"), 0o644)
	if i := strings.Index(msg, "compte rendu dans "); i >= 0 {
		// Le chemin s'arrête à la fin de sa phrase : des remarques (--note) peuvent suivre, et sous Windows un nom
		// qui les contient (« : », espace finale) donne un fichier que le nettoyage du test ne supprime jamais.
		report := msg[i+len("compte rendu dans "):]
		if j := strings.Index(report, ". "); j >= 0 {
			report = report[:j]
		}
		report = strings.TrimSuffix(strings.TrimSpace(report), ".")
		_ = os.WriteFile(report, []byte("# Compte rendu\nchange.txt écrit\n"), 0o644)
	}
	fmt.Println(`{"type":"text","sessionID":"ses_test","part":{"type":"text","text":"Plan appliqué."}}`)
	return 0
}
