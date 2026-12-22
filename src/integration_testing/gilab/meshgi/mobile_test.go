package meshgi

import "testing"

// Use the exact Android reduced-work settings on the same gallery probes.
// Keep this separate from the default capacity and quality comparisons.
func TestMeshMobileProfile(t *testing.T) {
	requireScale(t)
	scene, c, l, _, err := Demo(benchmarkGallery())
	if err != nil {
		t.Fatal(err)
	}
	labels := []string{"mobile21", "mobile22", "mobile23"}
	if differentialRun() || selectiveRun() || indexedRun() {
		labels = append(labels, "mobile24")
	}
	if selectiveRun() || indexedRun() {
		labels = append(labels, "mobile25")
	}
	if indexedRun() {
		labels = append(labels, "mobile26")
	}
	for _, label := range labels {
		s := NewSolver(scene, Config{Persistent: label == "mobile22", Energy: label == "mobile23", Differential: label == "mobile24", Selective: label == "mobile25", Indexed: label == "mobile26", Pages: 256, Spacing: .36, Width: 48, Height: 27, Rays: 2})
		for j := range 64 {
			r := s.Update(c, l)
			if j == 63 {
				record(t, label, scene, 0, j, r, 0, 0)
				galleryQuality(t, s, c, l, label, j)
			}
		}
	}
}
