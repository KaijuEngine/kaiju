package filesystem

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestPublishNewFile(t *testing.T) {
	dir := t.TempDir()
	dest := filepath.Join(dir, "published")
	for i, content := range []string{"first", "second"} {
		tmp := filepath.Join(dir, content)
		if err := os.WriteFile(tmp, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
		err := PublishNewFile(tmp, dest)
		if i == 0 && err != nil {
			t.Fatal(err)
		}
		if i == 1 && !errors.Is(err, os.ErrExist) {
			t.Fatalf("exclusive publish: %v", err)
		}
		if err := os.Remove(tmp); err != nil && (i == 1 || !errors.Is(err, os.ErrNotExist)) {
			t.Fatal(err)
		}
		got, err := os.ReadFile(dest)
		if err != nil || string(got) != "first" {
			t.Fatalf("published %q, %v", got, err)
		}
	}
}
