package commands

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func testSandboxPaths(t *testing.T) (sandboxPaths, string, string, delegation) {
	t.Helper()
	home := t.TempDir()
	common := filepath.Join(t.TempDir(), ".git")
	d := newDelegation(common, "12")
	for _, dir := range []string{d.work, filepath.Join(common, "hooks"), filepath.Join(home, ".ssh"), filepath.Join(home, ".config", "gh")} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, f := range []string{filepath.Join(home, ".ssh", "id_test"), filepath.Join(home, ".netrc"), filepath.Join(common, "config")} {
		if err := os.WriteFile(f, []byte("secret\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return delegationSandboxPaths(home, common, d), realPath(home), realPath(common), d
}

func TestDelegateSandboxProfile(t *testing.T) {
	p, home, common, d := testSandboxPaths(t)
	prof := darwinProfile(p)
	for _, want := range []string{
		"(allow default)",
		`(subpath ` + sbString(realPath(d.dir)) + `)`,
		`(deny file-read* file-write* (subpath ` + sbString(filepath.Join(home, ".ssh")) + `)`,
		`(subpath ` + sbString(filepath.Join(common, "hooks")) + `)`,
	} {
		if !strings.Contains(prof, want) {
			t.Errorf("profil sans %q :\n%s", want, prof)
		}
	}
	// Le refus des identifiants vient après la liste des dossiers inscriptibles : il l'emporte (dernier filtre)
	if strings.Index(prof, "(deny file-read*") < strings.Index(prof, "(require-not") {
		t.Errorf("identifiants refusés avant la liste inscriptible :\n%s", prof)
	}
	if got := sbString(`a"b\c`); got != `"a\"b\\c"` {
		t.Errorf("échappement : %s", got)
	}
}

func TestDelegateSandboxBwrapArgs(t *testing.T) {
	p, home, common, d := testSandboxPaths(t)
	args := strings.Join(bwrapArgs(p, pathExists), " ")
	for _, want := range []string{
		"--ro-bind / /",
		"--bind " + realPath(d.dir) + " " + realPath(d.dir),
		"--ro-bind " + filepath.Join(common, "hooks") + " " + filepath.Join(common, "hooks"),
		"--tmpfs " + filepath.Join(home, ".ssh"),
		"--ro-bind /dev/null " + filepath.Join(home, ".netrc"),
	} {
		if !strings.Contains(args, want) {
			t.Errorf("bwrap sans %q :\n%s", want, args)
		}
	}
	// Les hooks repassent en lecture seule après les dossiers inscriptibles
	if strings.Index(args, "--ro-bind "+filepath.Join(common, "hooks")) < strings.LastIndex(args, "--bind ") {
		t.Errorf("hooks protégés avant un --bind :\n%s", args)
	}
	if strings.Contains(args, filepath.Join(home, ".aws")) {
		t.Errorf("chemin absent monté : %s", args)
	}
}

func TestDelegateSandboxModes(t *testing.T) {
	p, _, _, _ := testSandboxPaths(t)
	if name, argv, err := sandboxCommand("off", "sandbox-exec", p, "opencode", []string{"run"}); err != nil || name != "opencode" || len(argv) != 1 {
		t.Errorf("off : %s %v %v", name, argv, err)
	}
	if name, _, err := sandboxCommand("auto", "", p, "opencode", []string{"run"}); err != nil || name != "opencode" {
		t.Errorf("auto sans outil : %s %v", name, err)
	}
	if _, _, err := sandboxCommand("required", "", p, "opencode", nil); err == nil || err.Error() != "unavailable" {
		t.Errorf("required sans outil accepté : %v", err)
	}
	if _, _, err := sandboxCommand("parfois", "bwrap", p, "opencode", nil); err == nil || err.Error() != "mode" {
		t.Errorf("mode inconnu accepté : %v", err)
	}
	if name, argv, _ := sandboxCommand("auto", "sandbox-exec", p, "opencode", []string{"run"}); name != "sandbox-exec" || argv[0] != "-p" || argv[2] != "opencode" {
		t.Errorf("sandbox-exec : %s %v", name, argv[:3])
	}
	if name, argv, _ := sandboxCommand("required", "bwrap", p, "opencode", []string{"run"}); name != "bwrap" || argv[len(argv)-2] != "opencode" || argv[len(argv)-3] != "--" {
		t.Errorf("bwrap : %s %v", name, argv)
	}
	if delegateSandboxMode(" Required ") != "required" || delegateSandboxMode("") != "auto" {
		t.Error("normalisation du réglage")
	}
	none := func(string) (string, error) { return "", errors.New("absent") }
	if tool := sandboxTool("linux", none, nil); tool != "" {
		t.Errorf("outil sans binaire : %s", tool)
	}
	found := func(string) (string, error) { return "/usr/bin/x", nil }
	if tool := sandboxTool("linux", found, func(string, ...string) error { return errors.New("userns") }); tool != "" {
		t.Errorf("bwrap inutilisable retenu : %s", tool)
	}
	if tool := sandboxTool("windows", found, nil); tool != "" {
		t.Errorf("windows : %s", tool)
	}
}

// Isolation réelle, là où l'outil existe : identifiants illisibles, écriture seulement dans l'espace de délégation,
// hooks Git protégés.
func TestDelegateSandboxEnforced(t *testing.T) {
	tool := sandboxTool(runtime.GOOS, exec.LookPath, probeCommand)
	if tool == "" {
		t.Skip("aucun bac à sable sur ce système")
	}
	p, home, common, d := testSandboxPaths(t)
	// Le dossier personnel de test est sous le dossier temporaire, inscriptible pour l'agent : retiré de la liste pour
	// vérifier le refus d'écrire ailleurs que dans l'espace de délégation.
	var writable []string
	for _, w := range p.writable {
		if !strings.HasPrefix(home, w+string(filepath.Separator)) {
			writable = append(writable, w)
		}
	}
	p.writable = writable
	run := func(script string) error {
		name, argv, err := sandboxCommand("required", tool, p, "/bin/sh", []string{"-c", script})
		if err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command(name, argv...)
		cmd.Dir = d.work
		return cmd.Run()
	}
	if err := run("echo ok > " + filepath.Join(d.work, "change.txt")); err != nil {
		t.Errorf("écriture dans l'espace de délégation refusée : %v", err)
	}
	if err := run("cat " + filepath.Join(home, ".ssh", "id_test") + " | grep -q secret"); err == nil {
		t.Error("clé SSH lisible dans le bac à sable")
	}
	if err := run("cat " + filepath.Join(home, ".netrc") + " | grep -q secret"); err == nil {
		t.Error(".netrc lisible dans le bac à sable")
	}
	if err := run("echo x > " + filepath.Join(home, "hors-espace.txt")); err == nil {
		t.Error("écriture hors de l'espace de délégation permise")
	}
	if err := run("echo x > " + filepath.Join(common, "hooks", "pre-commit")); err == nil {
		t.Error("hook Git modifiable dans le bac à sable")
	}
	if err := run("echo x >> " + filepath.Join(common, "config")); err == nil {
		t.Error("config Git modifiable dans le bac à sable")
	}
}

// Réglage inconnu : la délégation refuse de lancer l'agent.
func TestDelegateSandboxBadSetting(t *testing.T) {
	f := newDelegateFixture(t)
	t.Setenv("GIT_CONFIG_COUNT", "1")
	t.Setenv("GIT_CONFIG_KEY_0", "repowarden.delegateSandbox")
	t.Setenv("GIT_CONFIG_VALUE_0", "parfois")
	if code := f.run("12"); code != 1 || !strings.Contains(f.err.String(), "delegateSandbox") {
		t.Fatalf("réglage inconnu accepté : code %d %q", code, f.err.String())
	}
}
