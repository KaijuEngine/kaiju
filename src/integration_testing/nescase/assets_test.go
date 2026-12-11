package nescase

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNESManifestAssetPins(t *testing.T) {
	root := t.TempDir()
	m := minimalManifest()
	m.Stylesheet = "nes.css"
	m.Font.SHA256 = strings.Repeat("0", 64)
	for name, data := range map[string]string{"nes.css": "changed CSS", "font.ttf": "not the approved font", "OFL.txt": "license", "buttons.html": "<button id=\"default\">A</button>"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := m.ValidateAssets(os.DirFS(root), false); err == nil {
		t.Fatal("mismatched CSS/font bytes accepted")
	}
}
