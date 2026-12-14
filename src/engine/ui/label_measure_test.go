/******************************************************************************/
/* label_measure_test.go                                                      */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package ui

import (
	"testing"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
)

func newMeasureTestLabel(t *testing.T) *Label {
	t.Helper()
	l := newSelectionTestLabel("hello world")
	l.host = engine.NewHost("label measure", nil, assets.NewMockDB(nil))
	ld := l.LabelData()
	ld.fontFace = rendering.FontRegular
	ld.fontSize = 14
	ld.wordWrap = true
	return l
}

func TestLabelMeasureReusesUnchangedMeasurement(t *testing.T) {
	l := newMeasureTestLabel(t)
	ld := l.LabelData()
	want := matrix.Vec2{12, 34}
	ld.measureKey, ld.measured, ld.measureValid = l.currentMeasureKey(200), want, true
	// The test host has no fonts, so reaching the font cache would fail.
	if got := l.measure(200); got != want {
		t.Fatalf("measure with an unchanged key = %v, want cached %v", got, want)
	}
}

func TestLabelMeasureKeyChangesWithEveryInput(t *testing.T) {
	l := newMeasureTestLabel(t)
	base := l.currentMeasureKey(200)
	changes := map[string]func(ld *labelData){
		"text":          func(ld *labelData) { ld.text = "hello there" },
		"face":          func(ld *labelData) { ld.fontFace = rendering.FontBold },
		"baseline":      func(ld *labelData) { ld.baseline = rendering.FontBaselineLineBox },
		"size":          func(ld *labelData) { ld.fontSize = 15 },
		"line height":   func(ld *labelData) { ld.lineHeight = 20 },
		"spacing":       func(ld *labelData) { ld.letterSpacing = 1 },
		"selectable":    func(ld *labelData) { ld.selectable = true },
		"color ranges":  func(ld *labelData) { ld.colorRanges = []colorRange{{}} },
		"word breaking": func(ld *labelData) { ld.breakWords = true },
	}
	for name, change := range changes {
		saved := *l.LabelData()
		change(l.LabelData())
		if l.currentMeasureKey(200) == base {
			t.Errorf("changing %s did not change the measure key", name)
		}
		*l.LabelData() = saved
	}
	if l.currentMeasureKey(201) == base {
		t.Error("changing the max width did not change the measure key")
	}
}
