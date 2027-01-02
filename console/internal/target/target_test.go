package target

import (
	"os"
	"path/filepath"
	"testing"
)

func TestEveryKindOfNode(t *testing.T) {
	// Beside the console in the repo, and in its build (docker/console.Dockerfile).
	kinds, _ := filepath.Glob("../../../targets/*/target.json")
	if len(kinds) == 0 {
		t.Fatal("no targets")
	}
	compatible := map[string]bool{}
	for _, path := range kinds {
		kind := Read(path)
		if kind.Name != filepath.Base(filepath.Dir(path)) || kind.Compatible != "patai-node-"+kind.Name || compatible[kind.Compatible] {
			t.Errorf("%s: %+v", path, kind)
		}
		compatible[kind.Compatible] = true
	}
}

func TestRead(t *testing.T) {
	path := filepath.Join(t.TempDir(), "target.json")
	if kind := Read(path); kind.Has(PowerModes) || kind.Hardware == nil {
		t.Errorf("%+v", kind)
	}
	os.WriteFile(path, []byte(`{"name":"xavier","compatible":"patai-node-xavier","hardware":["power-mode"]}`), 0o644)
	if kind := Read(path); !kind.Has(PowerModes) || kind.Has(PowerOff) {
		t.Errorf("%+v", kind)
	}
}
