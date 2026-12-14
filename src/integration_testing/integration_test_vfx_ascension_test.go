//go:build editor

package integration_testing

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/vfx"
)

// The docs site serves these downloads at their original URLs.
func TestPublishedPresets(t *testing.T) {
	for _, id := range []string{"double-pulse", "helix-conduit", "solar-wind", "violet-ascension", "arcane-charge"} {
		published, err := os.ReadFile(filepath.Join("..", "..", "docs", "examples", "vfx", id+".vfx"))
		if err != nil {
			t.Fatal(err)
		}
		source, err := vfx.PresetSource(id)
		if err != nil || !bytes.Equal(published, source) {
			t.Errorf("refresh docs/examples/vfx/%s.vfx from the library: %v", id, err)
		}
	}
}

// Verify the sample can also be loaded directly by a game, without the editor
// or a graphics device, and that the demonstration plays without dropped births.
func TestAscensionExample(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", ascensionSource))
	if err != nil {
		t.Fatal(err)
	}
	plan, err := vfx.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	h, _ := plan.NewPool(1).Acquire()
	for cycle := range 2 {
		for tick := 1; tick <= 300; tick++ {
			h.Step(vfx.Tick, matrix.Vec3Zero())
			var additive, weighted int
			for i := range plan.Layers() {
				if h.Dropped(i) > 0 {
					t.Fatalf("%s exceeded capacity on cycle %d tick %d", plan.LayerName(i), cycle, tick)
				}
				n := len(h.Sprites(i))
				if plan.Additive(i) {
					additive += n
				} else {
					weighted += n
				}
			}
			if tick == 111 && (additive == 0 || weighted == 0) {
				t.Fatal("expected both materials in the charging showcase")
			}
			if tick == 300 && additive+weighted != 0 {
				t.Fatal("loop crosses the cut")
			}
		}
	}
}
