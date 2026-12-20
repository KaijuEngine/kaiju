// Copyright (c) 2015-present Brent Farris. MIT License.
package ui

import (
	"math"
	"testing"

	"kaijuengine.com/matrix"
)

func TestHUDChecksSafeAreaOverlapAndContrast(t *testing.T) {
	c := HUDCheck{Width: 100, Height: 60, Safe: matrix.Vec4{3, 5, 2, 1}}
	if r := c.Report(); r.Passed || r.Failures[0].Kind != "empty" {
		t.Fatal(r)
	}
	c.addBox(hudBox{"score", -47, -29, 0, 25})
	c.addBox(hudBox{"clock", 0, 0, 48, 25})
	if r := c.Report(); !r.Passed || r.Checked != 2 {
		t.Fatal(r)
	}
	c.addBox(hudBox{"clipped", 42, 21, 49, 26})
	if r := c.Report(); r.Passed || len(r.Failures) != 2 || r.Failures[0].Kind != "safe" || r.Failures[1].Kind != "overlap" {
		t.Fatal(r)
	}
	if lum := hudLuminance(matrix.Color{.5, .5, .5, 1}); matrix.Abs(lum-.214041) > 1e-5 {
		t.Fatal(lum)
	}
}

func TestHUDChecksNativeLabel(t *testing.T) {
	s := newLabelMoveScene(t, false)
	l := s.labels[0]
	l.SetWrap(false)
	l.SetText("Secret")
	// Stub only the missing font metrics on this headless test host.
	ld := l.LabelData()
	ld.measureKey = l.currentMeasureKey(math.MaxFloat32)
	ld.measured = matrix.Vec2{70, 16}
	ld.measureValid = true
	check := func() HUDReport {
		c := HUDCheck{Width: 800, Height: 600, MinContrast: 4.5}
		c.Add("test", l)
		return c.Report()
	}
	l.SetColor(matrix.ColorBlack())
	l.SetBGColor(matrix.ColorWhite())
	if r := check(); !r.Passed || len(r.Warnings) > 0 {
		t.Fatal(r)
	}
	registerHUDManager(s.man)
	registerHUDManager(s.man)
	registered := HUDCheck{Width: 800, Height: 600, MinContrast: 4.5}
	registered.AddManagers(s.host)
	if r := registered.Report(); !r.Passed || r.Checked != 1 {
		t.Fatal(r)
	}
	l.SetColor(matrix.ColorWhite())
	if r := check(); r.Passed || r.Failures[0].Kind != "contrast" {
		t.Fatal(r)
	}
	l.SetTransparentBackground(true)
	l.SetBGColor(matrix.ColorTransparent())
	if r := check(); !r.Passed || len(r.Warnings) != 1 || r.Warnings[0].Kind != "contrast" {
		t.Fatal(r)
	}
	l.SetTransparentBackground(false)
	if r := check(); !r.Passed || len(r.Warnings) != 1 || r.Warnings[0].Kind != "background" {
		t.Fatal(r)
	}
	ld.measured[0] = 125
	if r := check(); r.Passed || r.Failures[0].Kind != "overflow" {
		t.Fatal(r)
	}
	ld.measured[0] = 70
	s.content.SetOverflow(OverflowHidden)
	parent := s.content.Base().Entity().Transform.WorldPosition()
	l.Base().Entity().Transform.SetWorldPosition(parent.Add(matrix.Vec3{220, 0, 0}))
	if r := check(); r.Passed || r.Failures[0].Kind != "clip" {
		t.Fatal(r)
	}
	l.Base().Entity().Deactivate()
	if r := check(); r.Passed || r.Failures[0].Kind != "empty" {
		t.Fatal(r)
	}
}
