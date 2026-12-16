package compat

import (
	"reflect"
	"testing"
)

func TestEnv(t *testing.T) {
	env := map[string]string{"REPOGARDE_LANG": "fr", "REPOGARDE_STRICT": "1", "REPOWARDEN_STRICT": "0", "AUTRE": "x"}
	var environ []string
	for k, v := range env {
		environ = append(environ, k+"="+v)
	}
	lookup := func(k string) (string, bool) { v, ok := env[k]; return v, ok }
	set := func(k, v string) error { env[k] = v; return nil }
	old := Env(environ, lookup, set)
	if !reflect.DeepEqual(old, []string{"REPOGARDE_LANG", "REPOGARDE_STRICT"}) {
		t.Errorf("anciens noms %v", old)
	}
	if env["REPOWARDEN_LANG"] != "fr" {
		t.Error("ancien nom non repris")
	}
	if env["REPOWARDEN_STRICT"] != "0" {
		t.Error("le nouveau nom doit l'emporter")
	}
}
