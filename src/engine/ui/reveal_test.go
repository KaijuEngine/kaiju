package ui

import (
	"slices"
	"testing"

	"kaijuengine.com/rendering"
)

func TestRevealGraphemeBoundariesAcrossStyledRuns(t *testing.T) {
	runs := []*Label{newMeasureTestLabel(t), newMeasureTestLabel(t), newMeasureTestLabel(t)}
	source := []string{"Ae", "\u0301🌏👩🏾‍", "💻🇯🇵\n終"}
	for i, l := range runs {
		d := l.LabelData()
		d.text = source[i]
		d.runeShaderData = make([]*rendering.TextShaderData, glyphCount(d.text))
	}
	reveal := NewTextReveal(runs...)
	if reveal.Len() != 7 || !slices.Equal(reveal.ends, []int{1, 3, 4, 8, 10, 10, 11}) {
		t.Fatal(reveal.ends)
	}
	for _, c := range []struct {
		count int
		want  [3]int
	}{
		{0, [3]int{}}, {1, [3]int{1, 0, 0}}, {2, [3]int{2, 1, 0}},
		{4, [3]int{2, 5, 1}}, {3, [3]int{2, 2, 0}}, {100, [3]int{2, 5, 4}},
	} {
		reveal.Show(c.count)
		for i, l := range runs {
			if got := l.LabelData().visibleGlyphs(); got != c.want[i] || l.Text() != source[i] {
				t.Fatalf("reveal %d, run %d displayed %d", c.count, i, got)
			}
		}
	}
	// Mid-line localization changes invalidate the boundaries, never the
	// authored text. Indic conjuncts and decomposed Hangul each form one run.
	runs[0].LabelData().text = "क्‍ष한"
	runs[1].LabelData().text = ""
	runs[2].LabelData().text = ""
	if reveal.Len() != 2 {
		t.Fatalf("new locale: %v", reveal.ends)
	}
	reveal.Show(0)
	reveal.Complete()
	if runs[0].LabelData().revealLimit != 0 {
		t.Fatal("instant completion left a paint mask")
	}
}
