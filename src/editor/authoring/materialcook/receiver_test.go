package materialcook

import (
	"testing"

	ms "kaijuengine.com/editor/authoring/materialstudio"
	"kaijuengine.com/materials"
)

func TestOpaqueReceiverSelection(t *testing.T) {
	s, err := ms.FromPreset("pbr")
	if err != nil {
		t.Fatal(err)
	}
	check := func(label string, want bool) {
		t.Helper()
		if got := Options(s, "rock").ReceiverPlane; got != want {
			t.Errorf("%s: receiver plane correction = %v, want %v", label, got, want)
		}
	}
	check("authored opacity", false)
	delete(s.Doc.Outputs, "opacity")
	check("solid color", true)
	s.Doc.Outputs["surface"] = "combined"
	delete(s.Doc.Outputs, "color")
	check("combined surface", false)
	delete(s.Doc.Outputs, "surface")
	s.Doc.Outputs["color"] = "baseColor"
	for _, blend := range []string{"masked", "transparent", "additive"} {
		s.Blend = blend
		check(blend, false)
	}
	s.Blend = "opaque"
	s.PBR = false
	check("unlit", false)
	s.Doc.Domain = materials.DomainLighting
	s.PBR = true
	check("custom lighting", false)
}
