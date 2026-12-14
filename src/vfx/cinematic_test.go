package vfx

import (
	"bytes"
	"math"
	"slices"
	"strings"
	"testing"

	"kaijuengine.com/matrix"
)

func TestCinematicPlan(t *testing.T) {
	e := fixture()
	a := &e.Layers[0].Appearance
	data, err := e.Encode()
	if err != nil || bytes.Contains(data, []byte("cinematic")) {
		t.Fatalf("legacy source must stay compact: %s %v", data, err)
	}
	a.Cinematic.Lighting = "unlit"
	if p := mustCompile(t, e); p.Cinematic(0) != (Cinematic{}) || p.FullQuad(0) {
		t.Fatal("explicit unlit should use ordinary coverage")
	}
	a.Shape = "smoke"
	a.Cinematic = Cinematic{Lighting: "lit", Volume: true, Scattering: -.42, Shadow: .7, Flow: matrix.Vec2{-.2, 1}}
	p := mustCompile(t, e)
	a.Cinematic.Flow[1] = 0
	if c := p.Cinematic(0); !p.FullQuad(0) || c.Density != 1 || c.Flow[1] != 1 || a.Cinematic.Density != 0 {
		t.Fatalf("bad volume plan: %+v", c)
	}
	for _, shape := range []string{"flame", "glow", "spark", "sprite", "smoke", "mesh", "distortion"} {
		a.Shape, a.Texture = shape, "mask"
		a.Cinematic = Cinematic{Normal: "detail", Erosion: .9, Flow: matrix.Vec2{-.2, 2}}
		if shape != "distortion" {
			a.Cinematic.Lighting, a.Cinematic.Fresnel, a.Cinematic.Edge = "lit", 2, 3
		}
		data, err := e.Encode()
		if err != nil {
			t.Fatal(err)
		}
		p, err := Parse(data)
		if err != nil || p.Cinematic(0) != a.Cinematic {
			t.Fatalf("%s failed to round trip: %v", shape, err)
		}
	}
}

func TestCinematicReferences(t *testing.T) {
	const data = `{"name":"Mist","version":1,"recipes":{
		"mist":{"capacity":4,"rate":2,"lifetime":[1,1],
			"appearance":{"shape":"smoke","size":[1],"color":["#ffffff"],
				"cinematic":{"lighting":"sixWay","positive":"bright","negative":"dark","shadow":0.8}}}
	},"layers":[{"name":"A","recipe":"mist","appearance":{"cinematic":{"positive":"rim","shadow":0}}},
		{"name":"B","recipe":"mist","appearance":{"cinematic":{"lighting":"lit","normal":"rough","positive":"","negative":""}}}]}`
	p, err := Parse([]byte(data))
	if err != nil || p.Cinematic(0) != (Cinematic{Lighting: "sixWay", Positive: "rim", Negative: "dark"}) {
		t.Fatalf("incorrect recipe overrides: %v", err)
	}
	r, err := Validate([]byte(data))
	if err != nil || !slices.Equal(r.Textures, []string{"bright", "dark", "rim", "rough"}) {
		t.Fatalf("texture references: %v, %v", r.Textures, err)
	}
}

func TestCinematicPatternsAndVoxels(t *testing.T) {
	e := fixture()
	a := &e.Layers[0].Appearance
	for _, pattern := range []string{"rings", "veins", "cells", "rays"} {
		a.Cinematic = Cinematic{Pattern: pattern}
		p := mustCompile(t, e)
		if c := p.Cinematic(0); c.Pattern != pattern || c.Frequency != 4 {
			t.Fatalf("bad pattern defaults: %+v", c)
		}
		if x, y := p.AtlasGrid(0); x != 1 || y != 1 {
			t.Fatalf("unexpected untextured atlas: %d x %d", x, y)
		}
	}
	a.Shape = "smoke"
	a.Cinematic = Cinematic{Volume: true, Voxels: 8}
	for _, id := range []string{"", "builtin/vfx/soft_glow"} {
		a.Texture = id
		if _, err := Compile(e); err == nil {
			t.Fatalf("accepted voxel atlas without a project texture: %q", id)
		}
	}
	a.Texture, a.Flipbook = "smokeAtlas", Flipbook{Columns: 2, Rows: 3}
	p := mustCompile(t, e)
	if x, y := p.AtlasGrid(0); x != 2 || y != 3 || p.Cinematic(0).Voxels != 8 {
		t.Fatalf("wrong animated voxel atlas: %d x %d, %+v", x, y, p.Cinematic(0))
	}
	for _, size := range []int{-1, 1, 17} {
		a.Cinematic.Voxels = size
		if _, err := Compile(e); err == nil {
			t.Errorf("accepted atlas side %d", size)
		}
	}
}

func TestCinematicValidation(t *testing.T) {
	for _, tc := range []struct {
		shape    string
		material Cinematic
	}{
		{"smoke", Cinematic{Lighting: "bad"}},
		{"smoke", Cinematic{Volume: true, Density: 65}},
		{"smoke", Cinematic{Density: 1}},
		{"smoke", Cinematic{Voxels: 2}},
		{"smoke", Cinematic{Pattern: "unrecognized"}},
		{"smoke", Cinematic{Pattern: "rings", Volume: true}},
		{"smoke", Cinematic{Pattern: "rays", Frequency: 129}},
		{"smoke", Cinematic{Frequency: 2}},
		{"distortion", Cinematic{Pattern: "rings"}},
		{"smoke", Cinematic{Volume: true, Lighting: "lit", Normal: "normal"}},
		{"smoke", Cinematic{Volume: true, Lighting: "sixWay", Positive: "a", Negative: "b"}},
		{"smoke", Cinematic{Lighting: "sixWay", Positive: "a"}},
		{"smoke", Cinematic{Lighting: "sixWay", Positive: "a", Negative: "b", Normal: "n"}},
		{"smoke", Cinematic{Positive: "unused"}},
		{"smoke", Cinematic{Lighting: "lit", Normal: "../file"}},
		{"smoke", Cinematic{Normal: "unused"}},
		{"smoke", Cinematic{Lighting: "lit", Scattering: -1}},
		{"smoke", Cinematic{Shadow: 1}},
		{"smoke", Cinematic{Lighting: "lit", Shadow: 2}},
		{"smoke", Cinematic{Erosion: -.5}},
		{"smoke", Cinematic{Erosion: 1, Edge: 17}},
		{"smoke", Cinematic{Edge: 1}},
		{"smoke", Cinematic{Fresnel: matrix.Float(math.NaN())}},
		{"smoke", Cinematic{Flow: matrix.Vec2{129, 0}}},
		{"mesh", Cinematic{Lighting: "sixWay", Positive: "a", Negative: "b"}},
		{"distortion", Cinematic{Lighting: "lit"}},
		{"glow", Cinematic{Volume: true}},
		{"arc", Cinematic{Erosion: 1}},
	} {
		e := fixture()
		a := &e.Layers[0].Appearance
		a.Shape, a.Cinematic = tc.shape, tc.material
		if _, err := Compile(e); err == nil || !strings.Contains(err.Error(), "appearance.cinematic") {
			t.Errorf("accepted %s %+v or missing field path: %v", tc.shape, tc.material, err)
		}
	}
}
