package vfx_workspace

import (
	"slices"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/vfx"
)

func TestSeekCacheReusesHistory(t *testing.T) {
	e, err := vfx.Decode(vfx.CampfireSource())
	if err != nil {
		t.Fatal(err)
	}
	tr := transport{cacheEnabled: true}
	b := bindPreview(t, &tr, e, true)
	defer tr.close()
	tr.seek(1.5)
	settle(t, &tr)
	want := slices.Clone(b.Sprites(0))
	tr.seek(4)
	settle(t, &tr)
	tr.seek(1.5)
	tr.resume(matrix.Vec3{})
	if tr.frame != 90 || len(want) == 0 || !slices.Equal(want, b.Sprites(0)) {
		t.Fatalf("failed to jump to tick 90, got %d", tr.frame)
	}
	tr.restart()
	tr.seek(3)
	tr.resume(matrix.Vec3{})
	if tr.frame != 180 {
		t.Fatal("restart dropped valid checkpoints")
	}
	tr.reverseWind()
	if tr.cache.frames != nil {
		t.Fatal("wind edit retained obsolete checkpoints")
	}
	pose := matrix.Mat4Identity()
	tr.sourcePose = &pose
	settle(t, &tr)
	if tr.cache.frames != nil {
		t.Fatal("live source rewind reused synthetic positions")
	}
}

func TestVolumeLines(t *testing.T) {
	for shape, want := range map[string]int{"box": 12, "disk": 64, "ball": 192, "path": 2, "surface": 3} {
		vertices := []matrix.Vec3{{}, {1, 0, 0}, {0, 1, 0}}
		pts := volumeLines(vfx.Emission{Shape: shape, Path: vertices, Triangles: vertices})
		if len(pts) != 2*(want+3) {
			t.Errorf("%s: %d points", shape, len(pts))
		}
	}
	if !inFolder("Magic/Wind", "Magic") || inFolder("Magical", "Magic") {
		t.Fatal("folder boundary")
	}
}

// Alternate two non-key frames in a warmed working preview. This isolates
// editor replay cost from GPU draws, UI work and first-pass snapshot storage.
func BenchmarkTimelineScrub(b *testing.B) {
	plan, err := vfx.CompilePreset("silver-rain")
	if err != nil {
		b.Fatal(err)
	}
	for _, mode := range []string{"replay", "cached"} {
		b.Run(mode, func(b *testing.B) {
			player, _ := plan.NewPool(1).Acquire()
			tr := transport{cacheEnabled: mode == "cached"}
			tr.install(&testPreview{player, make([]bool, plan.Layers())}, plan, true)
			defer tr.close()
			seek := func(at float64) {
				tr.seek(at)
				for tr.seeking() {
					tr.update(0, matrix.Vec3{})
				}
			}
			seek(5)
			b.ReportAllocs()
			for b.Loop() {
				seek(2.2)
				seek(4.7)
			}
		})
	}
}
