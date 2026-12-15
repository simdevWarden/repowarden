//go:build windows

package gh

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Le premier gh du PATH l'emporte, script sans extension compris (comme bash) ; sinon un .exe plus loin.
func TestLookPathLikeBash(t *testing.T) {
	script, exe := t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(script, "gh"), []byte("#!/usr/bin/env bash\necho faux\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(exe, "gh.exe"), nil, 0o700); err != nil {
		t.Fatal(err)
	}
	path := os.Getenv("PATH") // pour trouver bash à la fin
	t.Setenv("PATHEXT", ".COM;.EXE;.BAT;.CMD")
	t.Setenv("PATH", script+string(os.PathListSeparator)+exe)
	if got, err := lookPath("gh"); err != nil || got != filepath.Join(script, "gh") {
		t.Fatalf("lookPath = %q, %v", got, err)
	}
	t.Setenv("PATH", exe)
	if got, err := lookPath("gh"); err != nil || got != filepath.Join(exe, "gh.exe") {
		t.Fatalf("lookPath = %q, %v", got, err)
	}
	t.Setenv("PATH", path)
	if cmd := command(filepath.Join(script, "gh"), "auth", "status"); filepath.Base(cmd.Path) == "gh" {
		t.Fatalf("script lancé sans bash : %v", cmd.Args)
	}
}

// Un gh script reçoit exactement les arguments d'Output et de Run, crochets, espaces et retours ligne compris
// (diagnostic de migrate --pr sous Windows : la vérification d'une PR ouverte, gh pr list --jq .[].number, ne
// semblait pas l'atteindre).
func TestScriptReceivesArgs(t *testing.T) {
	dir := t.TempDir()
	logFile := filepath.Join(dir, "log")
	script := "#!/usr/bin/env bash\nprintf '%s|' \"$@\" >>\"$GH_TEST_LOG\"\necho >>\"$GH_TEST_LOG\"\necho 12\n"
	if err := os.WriteFile(filepath.Join(dir, "gh"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("GH_TEST_LOG", logFile)
	r := &Runner{Out: io.Discard, Err: io.Discard}
	out, code := r.OutputQuiet("pr", "list", "--head", "chore/x", "--json", "number", "--jq", ".[].number")
	if code != 0 || strings.TrimSpace(out) != "12" {
		data, _ := os.ReadFile(logFile)
		t.Fatalf("Output : code %d, sortie %q, reçu %q", code, out, data)
	}
	if code := r.Run("pr", "create", "--body", "a b\nc [x]"); code != 0 {
		t.Fatalf("Run : code %d", code)
	}
	data, _ := os.ReadFile(logFile)
	want := "pr|list|--head|chore/x|--json|number|--jq|.[].number|\npr|create|--body|a b\nc [x]|\n"
	if string(data) != want {
		t.Fatalf("arguments reçus :\n%q\nattendus :\n%q", data, want)
	}
}

// Diagnostic : quelle façon de lancer un gh script fait planter bash (0xC0000005) sous Windows ? Chaque variante est
// signalée sans arrêter les autres.
func TestScriptLaunchVariants(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "gh"), []byte("#!/usr/bin/env bash\necho 12\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	p, err := lookPath("gh")
	if err != nil {
		t.Fatal(err)
	}
	devnull, _ := os.OpenFile(os.DevNull, os.O_WRONLY, 0)
	defer devnull.Close()
	errFile, _ := os.Create(filepath.Join(dir, "err"))
	defer errFile.Close()
	cases := []struct {
		name   string
		stderr io.Writer
		args   []string
	}{
		{"stderr fichier, crochets", errFile, []string{"pr", "list", "--jq", ".[].number"}},
		{"stderr NUL, crochets", devnull, []string{"pr", "list", "--jq", ".[].number"}},
		{"stderr nil, crochets", nil, []string{"pr", "list", "--jq", ".[].number"}},
		{"stderr tube (io.Discard), crochets", io.Discard, []string{"pr", "list", "--jq", ".[].number"}},
		{"stderr tube (io.Discard), sans crochets", io.Discard, []string{"pr", "view", "1"}},
		{"stderr tube (tampon), sans crochets", &strings.Builder{}, []string{"pr", "view", "1"}},
	}
	for _, c := range cases {
		var out strings.Builder
		cmd := command(p, c.args...)
		cmd.Stdout = &out
		if c.stderr != nil {
			cmd.Stderr = c.stderr
		}
		err := cmd.Run()
		t.Logf("%-40s bash=%s err=%v sortie=%q", c.name, cmd.Path, err, out.String())
		if err != nil || strings.TrimSpace(out.String()) != "12" {
			t.Errorf("%s : échec (%v)", c.name, err)
		}
	}
}
