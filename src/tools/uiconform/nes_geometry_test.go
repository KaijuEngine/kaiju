package main

import (
	"kaijuengine.com/integration_testing/nescase"
	"math"
	"os"
	"path/filepath"
	"testing"
)

// This is a geometry-only native regression guard, not visual conformance or a
// reference approval. It runs the real Vulkan capture with validated provenance.
func TestNESNativeButtonsGeometry(t *testing.T) {
	out := os.Getenv("NES_INTEGRATION_OUT")
	if out == "" {
		t.Skip("set NES_INTEGRATION_OUT to a freshly recorded native build")
	}
	out, err := filepath.Abs(out)
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir("../..")
	c, err := parseConfig([]string{"capture", "--out", out})
	if err != nil {
		t.Fatal(err)
	}
	if err := validateBuild(c); err != nil {
		t.Fatal(err)
	}
	m, err := nescase.Load(c.suite)
	if err != nil {
		t.Fatal(err)
	}
	v, err := m.Case("buttons-default")
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(out, "cases", v.ID)
	if err := capture(c, v, dir); err != nil {
		t.Fatal(err)
	}
	if _, err := readPNG(filepath.Join(dir, "engine.png")); err != nil {
		t.Fatal(err)
	}
	var result struct {
		Backend string `json:"backend"`
		Metrics map[string]struct {
			Rect struct{ X, Y, Width, Height float64 } `json:"rect"`
		} `json:"metrics"`
	}
	if err := jsonRead(filepath.Join(dir, "engine.json"), &result); err != nil {
		t.Fatal(err)
	}
	if result.Backend != "vulkan" {
		t.Fatalf("not a real native capture: %q", result.Backend)
	}
	want := map[string][4]float64{
		"default": {36, 36, 136, 44}, "primary": {196, 36, 136, 44}, "success": {356, 36, 136, 44},
		"warning": {36, 112, 136, 44}, "error": {196, 112, 104, 44}, "disabled": {324, 112, 152, 44},
		"container": {32, 184, 836, 91.203125}, "title": {68, 183.203125, 80, 24}, "message": {68, 223.203125, 764, 24},
	}
	for id, w := range want {
		r, ok := result.Metrics[id]
		if !ok {
			t.Fatalf("missing native metric %s", id)
		}
		got := [4]float64{r.Rect.X, r.Rect.Y, r.Rect.Width, r.Rect.Height}
		for i := range w {
			if math.Abs(got[i]-w[i]) > .01 {
				t.Errorf("%s rect=%v want %v (0.01 CSS px tolerance)", id, got, w)
				break
			}
		}
	}
	t.Logf("real Vulkan geometry verified for %d IDs; pixel conformance remains independent", len(want))
}
