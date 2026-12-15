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
// (non-régression : sans guillemets, bash plantait sur « .[].number », filtre de la vérification d'une PR ouverte de
// migrate --pr ; et les guillemets d'un filtre jq doivent arriver intacts).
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
	out, code := r.OutputQuiet("pr", "list", "--head", "chore/x", "--json", "number", "--jq", ".[].number",
		`.[] | select(.name == "repowarden") | .id`)
	if code != 0 || strings.TrimSpace(out) != "12" {
		data, _ := os.ReadFile(logFile)
		t.Fatalf("Output : code %d, sortie %q, reçu %q", code, out, data)
	}
	if code := r.Run("pr", "create", "--body", "a b\nc [x]"); code != 0 {
		t.Fatalf("Run : code %d", code)
	}
	data, _ := os.ReadFile(logFile)
	want := "pr|list|--head|chore/x|--json|number|--jq|.[].number|.[] | select(.name == \"repowarden\") | .id|\n" +
		"pr|create|--body|a b\nc [x]|\n"
	if string(data) != want {
		t.Fatalf("arguments reçus :\n%q\nattendus :\n%q", data, want)
	}
}

func TestCommandLine(t *testing.T) {
	got := commandLine([]string{`C:\Git\bash.exe`, `C:\t\gh`, "--jq", ".[].number", "a b", `x"y`, "*"})
	// x"y : sans espace ni motif, échappé par syscall.EscapeArg sans guillemets autour (règles de Windows)
	want := `C:\Git\bash.exe C:\t\gh --jq ".[].number" "a b" x\"y "*"`
	if got != want {
		t.Errorf("ligne de commande :\n%s\nattendue :\n%s", got, want)
	}
}
