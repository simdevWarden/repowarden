package ui

import (
	"bytes"
	"testing"
)

func env(m map[string]string) func(string) string { return func(k string) string { return m[k] } }

func TestSansCouleurHorsTerminal(t *testing.T) {
	var out, errw bytes.Buffer
	u := New(&out, &errw, env(nil), false)
	u.Ok("fait")
	u.Info("note")
	u.Step("étape")
	u.Dim("détail")
	u.Error("échec")
	u.Attention("prudence")
	if got := out.String(); got != "✔ fait\nℹ note\n▶ étape\ndétail\n" {
		t.Errorf("stdout %q", got)
	}
	if got := errw.String(); got != "✖ échec\n⚠ prudence\n" {
		t.Errorf("stderr %q", got)
	}
}

func TestCouleurs(t *testing.T) {
	var out bytes.Buffer
	New(&out, &out, env(map[string]string{"FORCE_COLOR": "1"}), false).Ok("x")
	if out.String() != "\033[32m✔\033[0m x\n" {
		t.Errorf("FORCE_COLOR : %q", out.String())
	}
	out.Reset()
	New(&out, &out, env(map[string]string{"NO_COLOR": "1", "FORCE_COLOR": "1"}), true).Ok("x")
	if out.String() != "✔ x\n" {
		t.Errorf("NO_COLOR l'emporte : %q", out.String())
	}
	out.Reset()
	New(&out, &out, env(map[string]string{"TERM": "dumb"}), true).Ok("x")
	if out.String() != "✔ x\n" {
		t.Errorf("TERM=dumb : %q", out.String())
	}
}
