package vfx

import (
	"testing"

	"kaijuengine.com/matrix"
)

func TestLibrary(t *testing.T) {
	ids := map[string]bool{}
	for _, p := range Library() {
		if p.ID == "" || ids[p.ID] || p.Category == "" || p.Description == "" || !(p.PreviewTime > 0) {
			t.Fatalf("invalid preset metadata %+v", p)
		}
		ids[p.ID] = true
		t.Run(p.ID, func(t *testing.T) {
			data, err := PresetSource(p.ID)
			if err != nil {
				t.Fatal(err)
			}
			report, err := Validate(data)
			if err != nil {
				t.Fatal(err)
			}
			if report.Name != p.Name || len(report.Layers) < 2 || len(report.Meshes)+len(report.Textures) != 0 {
				t.Fatalf("expected self-contained %q, got %+v", p.Name, report)
			}
			for _, layer := range report.Layers {
				if layer.Peak > uint64(layer.Capacity) {
					t.Errorf("layer %s may drop births: %+v", layer.Name, layer)
				}
			}
			data[0] = '!'
			plan, err := CompilePreset(p.ID)
			if err != nil {
				t.Fatal(err)
			}
			h, ok := plan.NewPool(1).Acquire()
			if !ok {
				t.Fatal("failed to acquire pooled player")
			}
			defer h.Release()
			for range int(p.PreviewTime/Tick+.5) + 1 {
				h.Step(Tick, matrix.Vec3Zero())
			}
			live := 0
			for j := range plan.Layers() {
				if h.Dropped(j) != 0 {
					t.Errorf("dropped particles on %q", plan.LayerName(j))
				}
				live += h.Live(j)
			}
			if live == 0 {
				t.Errorf("empty at suggested preview time %.2f", p.PreviewTime)
			}
			if n := testing.AllocsPerRun(10, func() {
				h.Step(Tick, matrix.Vec3Zero())
				for j := range plan.Layers() {
					h.RenderSprites(j)
				}
			}); n != 0 {
				t.Errorf("steady-state CPU playback allocated %.1f times per tick", n)
			}
		})
	}
	files, err := presetFiles.ReadDir("library")
	if err != nil || len(files)+1 != len(ids) || !ids["campfire"] {
		t.Fatalf("library and embedded files disagree: %v %v", files, err)
	}
	for _, id := range []string{"", "Campfire", "../campfire", "builtin/sparks", "helix-conduit.vfx"} {
		if _, err := PresetSource(id); err == nil {
			t.Errorf("accepted invalid preset ID %q", id)
		}
	}
}
