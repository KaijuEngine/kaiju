package meshgi

import "testing"

// Use the exact Android reduced-work settings on the same gallery probes.
// Keep this separate from the default capacity and quality comparisons.
func TestMeshMobileProfile(t *testing.T) {
	requireScale(t)
	scene, c, l, _, err := Demo(galleryPath)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []bool{false, true} {
		s := NewSolver(scene, Config{Persistent: p, Pages: 256, Spacing: .36, Width: 48, Height: 27, Rays: 2})
		label := "mobile21"
		if p {
			label = "mobile22"
		}
		for j := range 64 {
			r := s.Update(c, l)
			if j == 63 {
				record(t, label, scene, 0, j, r, 0, 0)
				galleryQuality(t, s, c, l, label, j)
			}
		}
	}
}
