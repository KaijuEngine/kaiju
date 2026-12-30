package ui

import (
	"testing"

	"kaijuengine.com/platform/windowing"
)

func (sc *pointerScene) touchFrame() {
	w := sc.host.Window
	w.PrepareNavigation()
	sc.step(nil)
	w.EndUpdate()
}

func TestTouchButtonNavigation(t *testing.T) {
	sc := newPointerScene(t, false)
	sc.step(nil)
	w := sc.host.Window
	w.Navigation.Mode = func() windowing.ScrollMode { return windowing.ScrollAutomatic }
	button := sc.elems["button"]
	clicks := 0
	button.AddEvent(EventTypeClick, func() { clicks++ })
	pos := button.entity.Transform.WorldPosition()
	x, y := float32(pos.X())+uiPerfWindowWidth/2, uiPerfWindowHeight/2-float32(pos.Y())
	w.Touch.SetDown(1, x, y, uiPerfWindowHeight)
	sc.touchFrame()
	w.Touch.SetUp(1, x, y, uiPerfWindowHeight)
	sc.touchFrame()
	if clicks != 1 {
		t.Fatal("tap clicks", clicks)
	}
	w.Touch.SetDown(2, x, y, uiPerfWindowHeight)
	sc.touchFrame()
	w.Touch.SetDown(3, x+10, y, uiPerfWindowHeight)
	sc.touchFrame()
	if button.flags.isDown() || button.flags.drag() {
		t.Fatal("pending UI press survived gesture")
	}
	w.Touch.SetUp(2, x, y, uiPerfWindowHeight)
	sc.touchFrame()
	w.Touch.SetUp(3, x+10, y, uiPerfWindowHeight)
	sc.touchFrame()
	if clicks != 1 {
		t.Fatal("a pinch produced a click")
	}
}

func TestDirectSliderDrag(t *testing.T) {
	for _, ownerFirst := range []bool{true, false} {
		sc := newPointerScene(t, false)
		w := sc.host.Window
		w.Navigation.Mode = func() windowing.ScrollMode { return windowing.ScrollAutomatic }
		s := sc.man.Add().ToSlider()
		s.Init()
		s.Base().ToPanel().DontFitContent()
		sc.place(sc.root, s.Base(), 470, 680, 240, 40)
		submits := 0
		s.Base().AddEvent(EventTypeSubmit, func() { submits++ })
		for range uiPerfWarmupFrames {
			sc.step(nil)
		}
		pos := s.entity.Transform.WorldPosition()
		x, y := float32(pos.X())+uiPerfWindowWidth/2, uiPerfWindowHeight/2-float32(pos.Y())
		w.Touch.SetDown(7, x, y, uiPerfWindowHeight)
		sc.touchFrame()
		if s.Value() < .49 || s.Value() > .51 {
			t.Fatal("slider missed press", s.Value())
		}
		w.Touch.SetDown(8, x-80, y, uiPerfWindowHeight)
		w.Touch.SetMoved(7, x+60, y, uiPerfWindowHeight)
		sc.touchFrame()
		if s.Value() < .74 || s.Value() > .76 || w.Navigation.Pending() {
			t.Fatal("second contact stole edit", s.Value())
		}
		first, last := int64(8), int64(7)
		if ownerFirst {
			first, last = last, first
		}
		w.Touch.SetUp(first, x+60, y, uiPerfWindowHeight)
		sc.touchFrame()
		w.Touch.SetUp(last, x+60, y, uiPerfWindowHeight)
		sc.touchFrame()
		if submits != 1 || s.Value() < .74 || s.Value() > .76 {
			t.Fatal("drag did not finish once", ownerFirst, submits, s.Value())
		}
	}
}
