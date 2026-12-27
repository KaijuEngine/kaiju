package integration_testing

import (
	"path/filepath"
	"testing"
)

func TestCapturePath(t *testing.T) {
	for _, root := range []string{"", filepath.Join(t.TempDir(), "cache dir")} {
		t.Setenv("KAIJU_ENGINE_CACHE", root)
		if root == "" {
			root = ".cache"
		}
		if got, want := capturePath("ui/sample.png"), filepath.Join(root, "ui", "sample.png"); got != want {
			t.Fatalf("got %q, want %q", got, want)
		}
	}
}
