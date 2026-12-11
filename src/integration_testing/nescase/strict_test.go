package nescase

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestNESManifestRejectsTrailingJSON(t *testing.T) {
	b, _ := json.Marshal(minimalManifest())
	p := filepath.Join(t.TempDir(), "manifest.json")
	os.WriteFile(p, append(b, []byte(" {}")...), 0644)
	if _, e := Load(p); e == nil {
		t.Fatal("trailing manifest JSON accepted")
	}
}
