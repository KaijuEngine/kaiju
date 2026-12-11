package nescase

import (
	"crypto/sha256"
	"fmt"
	"math"
	"os"
	"path/filepath"
)

func Load(path string) (Manifest, error) {
	b, e := os.ReadFile(path)
	if e != nil {
		return Manifest{}, e
	}
	return Decode(b)
}
func (m Manifest) VerifyInputs(root string) (map[string]string, error) {
	hashes := map[string]string{}
	required := m.AssetPins()
	for _, c := range m.Cases {
		required[c.HTML] = ""
	}
	for p, want := range required {
		b, e := os.ReadFile(filepath.Join(root, filepath.FromSlash(p)))
		if e != nil {
			return nil, e
		}
		got := fmt.Sprintf("%x", sha256.Sum256(b))
		if want != "" && got != want {
			return nil, fmt.Errorf("input hash mismatch: %s: %s != %s", p, got, want)
		}
		hashes[p] = got
	}
	return hashes, nil
}
func (c Case) CaptureSize() (int, int) {
	w, h := c.Width, c.Height
	for _, action := range c.Actions {
		if action.Op == "resize" {
			w, h = action.Width, action.Height
		}
	}
	return w, h
}

func (c Case) ValidatePixels(w, h int) error {
	width, height := c.CaptureSize()
	if w != int(math.Round(float64(width)*c.DPR)) || h != int(math.Round(float64(height)*c.DPR)) {
		return fmt.Errorf("physical client mismatch: got %dx%d, want %dx%d DPR %g", w, h, width, height, c.DPR)
	}
	return nil
}
