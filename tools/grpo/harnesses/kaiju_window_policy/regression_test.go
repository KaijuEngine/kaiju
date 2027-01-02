package gameplay

import (
	"kaijuengine.com/bootstrap"
	"testing"
)

func TestRegression(t *testing.T) {
	p := &Preview{Name: " ", Width: 20}
	var g bootstrap.WindowGeometryProvider = p
	var s bootstrap.WindowScalingProvider = p
	var n bootstrap.WindowTitleProvider = p
	w, h, x, y := g.WindowGeometry()
	if w != 0 || h != 0 || x >= 0 || y >= 0 || !s.AutomaticWindowScaling() || n.WindowTitle() != "Preview" {
		t.Error(w, h, x, y)
	}
	p.Name = " Demo "
	if n.WindowTitle() != "Demo" {
		t.Fatal("title")
	}
}
