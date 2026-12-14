package vfx

import (
	"slices"
	"testing"
)

func TestAdvancedAuthoring(t *testing.T) {
	data := []byte(`{"version":1,"name":"Cast","recipes":{"unused":{"capacity":1,"rate":1,"lifetime":[1,1],"appearance":{"shape":"mesh","mesh":"crystal","size":[1],"color":["#f0ffff"]}}},"layers":[
 {"name":"Arm","recipe":"builtin/beam","appearance":{"turns":-2,"coil":0.2}},
 {"name":"Tail","recipe":"builtin/ribbon"},
 {"name":"Gem","recipe":"builtin/mesh","appearance":{"mesh":"shapes#mesh=pyramid"}},
 {"name":"Mark","recipe":"builtin/decal"},
 {"name":"Heat","recipe":"builtin/distortion"},
 {"name":"Pulse","recipe":"builtin/light"}]}`)
	report, err := Validate(data)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(report.Meshes, []string{"crystal", "shapes#mesh=pyramid"}) || report.RenderCapacity != report.Capacity+31+8*23 {
		t.Fatalf("invalid dependencies or segment report: %+v", report)
	}
	e, err := Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	expanded, err := e.Encode()
	if err != nil {
		t.Fatal(err)
	}
	p, err := Parse(expanded)
	if err != nil {
		t.Fatal(err)
	}
	if !p.MeshParticle(2) || p.Mesh(2) != "shapes#mesh=pyramid" || !p.Decal(3) || !p.FullQuad(3) || !p.Distortion(4) || !p.Light(5) || p.RenderCapacity() != report.RenderCapacity {
		t.Fatal("lost render modes in expanded document")
	}
	for _, ref := range []string{"#mesh=gem", "bad#mesh=", "../crystal", "file:gem", "..#mesh=x", "gem#mesh=a#mesh=b"} {
		l := Mesh("Invalid")
		l.Appearance.Mesh = ref
		if _, err := Compile(NewEffect("Bad", l)); err == nil {
			t.Errorf("accepted mesh %q", ref)
		}
	}
	for _, change := range []func(*Layer){
		func(l *Layer) { l.Appearance.Mesh = "sphere" },
		func(l *Layer) { l.Appearance.Texture = "cloud" },
		func(l *Layer) { l.Capacity = 100 },
		func(l *Layer) { l.Appearance.SoftDistance = .1 },
	} {
		l := Light("Invalid")
		change(&l)
		if _, err := Compile(NewEffect("Bad", l)); err == nil {
			t.Errorf("accepted invalid light %+v", l)
		}
	}
}
