package meshgi

import (
	"slices"
	"testing"
)

// Hold visibility fixed through unseen illuminations, then return to the
// initial light. Recompile independently for each camera including cuts.
func TestAreaMotion(t *testing.T) {
	names, w, c, l, _ := experiment27(t)
	for _, x := range areaSuite(t, w, c, l) {
		hits := areaPack(x.w, x.v.c, x.shifted)
		tables := make([]*areaTable, len(names))
		first := make([][]vec, len(names))
		for j, m := range names {
			tables[j] = compileLayout(m, x.w, Screen{}, hits)
		}
		out := make([]vec, len(hits))
		steps := []int{0}
		if x.scene == "gallery" && x.v.name == "gallery" {
			steps = append(steps, 15, 30, 45, 60, 75, 90, 105, 120, -1)
		}
		var initial []areaTruth
		for _, step := range steps {
			lamp := x.v.l
			if step > 0 {
				_, lamp = moved27(c, l, "relight", step-1)
			}
			ref := initial
			if step >= 0 {
				ref = areaReference(newAreaField(x.w, Screen{}, lamp), hits, 8192, 0x6423dd+uint64(step), nil)
				if step == 0 {
					initial = ref
				}
			}
			for j, m := range names {
				tables[j].Relight(lamp, out)
				if step == 0 {
					first[j] = slices.Clone(out)
				}
				if step < 0 && !slices.Equal(first[j], out) {
					t.Fatal("history dependence", m)
				}
				var score heldMetric
				for i, r := range ref {
					score.add(luminance(out[i]), luminance(r.value), r.noise, out[i] == (vec{}))
				}
				t.Logf("AREAMOTION,%s,%s,%s,%d,%d,%.9g,%.9g,%.9g,%.9g", x.scene, x.v.name, m, step, len(hits), score.ref, score.estimate/score.ref, score.err/score.ref, score.noise/score.ref)
			}
		}
	}
}
