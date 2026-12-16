//go:build editor && rawsrc

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRawSourceRoot(t *testing.T) {
	checkout := func(module string) string {
		dir := t.TempDir()
		src := filepath.Join(dir, "src")
		if err := os.Mkdir(src, 0755); err != nil {
			t.Fatal(err)
		}
		for name, value := range map[string]string{"go.mod": "module " + module, "main.ed.dbg.go": "package main"} {
			if err := os.WriteFile(filepath.Join(src, name), []byte(value), 0644); err != nil {
				t.Fatal(err)
			}
		}
		return dir
	}
	engine, game := checkout("kaijuengine.com"), checkout("game")
	src := filepath.Join(engine, "src")
	for _, tc := range []struct{ exeDir, cwd string }{
		{engine, game}, {engine, filepath.Join(game, "src")}, {engine, checkout("kaijuengine.com")},
		{src, game}, {t.TempDir(), engine}, {t.TempDir(), src},
	} {
		root, err := rawSourceRoot(tc.exeDir, tc.cwd)
		if err != nil {
			t.Fatal(err)
		}
		root.Close()
		if root.Name() != src {
			t.Fatalf("resolved %q, want %q", root.Name(), src)
		}
	}
	if _, err := rawSourceRoot(t.TempDir(), game); err == nil || !strings.Contains(err.Error(), "checkout root") {
		t.Fatalf("expected actionable missing checkout error, got %v", err)
	}
}
