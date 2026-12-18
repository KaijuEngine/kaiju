package stage_workspace

import (
	"testing"

	"kaijuengine.com/matrix"
)

func TestShapeHandles(t *testing.T) {
	for _, kind := range []string{"rectangle", "circle", "capsule", "polygon", "edge", "chain"} {
		s := shapePreset(kind, matrix.Vec2{2, -3})
		if err := s.Validate(); err != nil {
			t.Error(kind, err)
		}
		for i, p := range shapeHandles(s) {
			target := p.Add(matrix.Vec2{.12, .08})
			edited := dragShape(s, i, target)
			if err := edited.Validate(); err != nil {
				t.Fatal(kind, i, err)
			}
			if i == 0 && edited.Center != target {
				t.Error("center", kind)
			}
			if i > 0 && edited.Center != s.Center && kind != "rectangle" {
				t.Error("unexpected center change", kind)
			}
			if i > 0 && kind == "rectangle" {
				opposite := 1 + (i+1)%4
				if shapeHandles(edited)[opposite].Distance(shapeHandles(s)[opposite]) > 1e-5 {
					t.Error("opposite corner moved")
				}
			}
			if i > 0 && len(s.Points) > 0 && (shapeHandles(edited)[i].Distance(target) > .0001 || shapeHandles(s)[i] != p) {
				t.Error("path mutation")
			}
		}
	}
	edge := shapePreset("edge", matrix.Vec2{})
	chain := insertShapePoint(edge, matrix.Vec2{0, .5})
	if chain.Kind != "chain" || len(chain.Points) != 3 || chain.Points[1][1] != .5 || chain.Validate() != nil {
		t.Fatal(chain)
	}
}
