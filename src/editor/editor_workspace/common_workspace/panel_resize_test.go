package common_workspace

import (
	"testing"

	"kaijuengine.com/platform/hid"
)

func TestPanelResize(t *testing.T) {
	for edge, want := range map[PanelEdge]int{PanelRight: 224, PanelLeft: 176, PanelTop: 168, PanelBottom: 232} {
		var drag PanelResize
		mouse := hid.NewMouse()
		mouse.SetPosition(110, 80, 800, 600)
		mouse.SetDown(hid.MouseButtonLeft)
		drag.Begin(edge, &mouse, 200)
		if size, done := drag.Update(&mouse, 1.5, 100, 300); size != 200 || done {
			t.Fatalf("edge %d jumped on press: %d, %v", edge, size, done)
		}
		mouse.EndUpdate()
		mouse.SetPosition(146, 128, 800, 600)
		if size, done := drag.Update(&mouse, 1.5, 100, 300); size != want || done {
			t.Fatalf("edge %d: got %d, %v want %d while held", edge, size, done, want)
		}
		mouse.SetPosition(900, 700, 800, 600)
		mouse.SetUp(hid.MouseButtonLeft)
		limit := 300
		if want < 200 {
			limit = 100
		}
		if size, done := drag.Update(&mouse, 1.5, 100, 300); size != limit || !done || drag.Edge() != 0 {
			t.Fatalf("edge %d: release outside got %d, %v want %d and finished", edge, size, done, limit)
		}
	}
}

func TestPanelResizeInterrupted(t *testing.T) {
	var drag PanelResize
	mouse := hid.NewMouse()
	drag.Begin(PanelRight, &mouse, 200)
	if _, done := drag.Update(&mouse, 1, 100, 300); done || drag.Edge() != 0 {
		t.Fatal("lost press should cancel without saving")
	}
}
