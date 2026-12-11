package main

import (
	"os"
	"testing"
)

func TestNESBuildFingerprintIncludesDriverAndShaders(t *testing.T) {
	t.Chdir(t.TempDir())
	for _, p := range []string{"driver.mjs", "shader.spv", "main.go", "go.mod", "go.sum"} {
		if e := os.WriteFile(p, []byte("pinned"), 0644); e != nil {
			t.Fatal(e)
		}
	}
	h, e := sourceHashes()
	if e != nil {
		t.Fatal(e)
	}
	for _, p := range []string{"driver.mjs", "shader.spv", "main.go", "go.mod", "go.sum"} {
		if h[p] == "" {
			t.Errorf("untracked capture/build input %s", p)
		}
	}
}
