package materialstudio

import (
	"kaijuengine.com/materials"
	"testing"
)

func FuzzBakeEligibility(f *testing.F) {
	f.Add("uv", "checker", "", 256, 256)
	f.Add("lut", "band", "axis", 63, 1)
	f.Add("uv", "animated", "", 8, 9)
	s := State{Doc: materials.New("Study", materials.DomainUnlit), Blend: "opaque"}
	s.Doc.Nodes = []materials.Node{
		materials.Apply("uv", "uv"), materials.Apply("checker", "checker", "uv"),
		materials.Apply("axis", "x", "uv"), materials.Apply("band", "saturate", "axis"),
		materials.Apply("animated", "time"), materials.Apply("tint", "color", "checker", "band", "animated")}
	s.Doc.Outputs["color"] = "tint"
	if _, err := materials.Compile(s.Doc); err != nil {
		f.Fatal(err)
	}
	base := Revision(s)
	f.Fuzz(func(t *testing.T, kind, node, axis string, width, height int) {
		p, _, err := BakeCompute(s, BakeRecipe{Kind: kind, Node: node, Axis: axis, Width: width, Height: height})
		if err == nil {
			if node == "animated" {
				t.Fatal("baked a dynamic input")
			}
			if _, err = p.Emit(materials.GLSL{}); err != nil {
				t.Fatal(err)
			}
		}
		if Revision(s) != base {
			t.Fatal("mutated bake source")
		}
	})
}
