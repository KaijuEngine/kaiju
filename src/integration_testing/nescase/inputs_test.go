package nescase

import (
	"os"
	"path/filepath"
	"testing"
)

func TestNESManifestValidatesActualInputHashes(t *testing.T) {
	m := minimalManifest()
	root := t.TempDir()
	os.MkdirAll(filepath.Dir(filepath.Join(root, m.Stylesheet)), 0755)
	os.WriteFile(filepath.Join(root, m.Stylesheet), []byte("changed"), 0644)
	if _, e := m.VerifyInputs(root); e == nil {
		t.Fatal("changed stylesheet bytes accepted")
	}
}
func TestNESClientSizeMatchesManifest(t *testing.T) {
	for _, d := range []float64{1, 2} {
		c := Case{Width: 900, Height: 700, DPR: d}
		if e := c.ValidatePixels(int(900*d), int(700*d)); e != nil {
			t.Fatal(e)
		}
		if e := c.ValidatePixels(916, 739); e == nil {
			t.Fatal("outer window bounds accepted instead of exact physical client size")
		}
	}
}

func TestNESResizeCaptureUsesFinalClient(t *testing.T) {
	c := Case{Width: 767, Height: 600, DPR: 2, Actions: []Action{{Op: "resize", Width: 769, Height: 500}}}
	if err := c.ValidatePixels(1538, 1000); err != nil {
		t.Fatal(err)
	}
	if err := c.ValidatePixels(1534, 1200); err == nil {
		t.Fatal("accepted pre-resize framebuffer")
	}
}
