// Copyright (c) 2015-present Brent Farris. MIT License.
package authoring

import (
	"bytes"
	"image"
	"image/png"
	"strings"
	"testing"

	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/stages"
	m "kaijuengine.com/materials"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/terrainvt"
)

func TestGISamplerSnapshot(t *testing.T) {
	root := fixture(t)
	write(t, root, "Content/.kaiju.json", `{"id":"root","files":{"Tile.png":{"id":"tile"}}}`)
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, image.NewNRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	write(t, root, "Content/Tile.png", encoded.String())
	d := open(t, root, "")
	r := giMaterialResolver{Document: d, samplers: make(map[giSamplerKey]giSamplerEntry)}
	first := map[string]string{}
	if _, err := r.giSampler("tile", "linear", first); err != nil || first["tile"] == "" {
		t.Fatalf("first texture dependency %v: %v", first, err)
	}
	write(t, root, "Content/Tile.png", "invalid")
	next := map[string]string{}
	if _, err := r.giSampler("tile", "linear", next); err != nil || next["tile"] != first["tile"] {
		t.Fatalf("shared sampler lost texture dependency %v: %v", next, err)
	}
	if _, err := r.giSampler("tile", "linear", map[string]string{"tile": "changed"}); err == nil {
		t.Fatal("cache masked a conflicting dependency")
	}
	if _, err := r.giSampler("tile", "nearest", next); err == nil {
		t.Fatal("reused sampler for another filter")
	}
	fresh := giMaterialResolver{Document: d}
	if _, err := fresh.giSampler("tile", "linear", map[string]string{}); err == nil {
		t.Fatal("a new snapshot reused stale data")
	}
}

func TestGIMaterialDisplacement(t *testing.T) {
	d := m.New("Rising", m.DomainSurface)
	d.Nodes = []m.Node{
		m.Apply("mesh", "position"), m.Apply("clock", "time"), m.Constant("zero", m.Float, 0),
		m.Apply("delta", "vec3", "zero", "clock", "zero"), m.Apply("rise", "add", "mesh", "delta"),
		m.Constant("paint", m.Color, 1, .25, .5), m.Constant("snapshot", m.Float, 3),
	}
	d.Outputs["color"], d.Outputs["position"] = "paint", "rise"
	if _, _, err := m.CompileBake(d, nil); err == nil || !strings.Contains(err.Error(), "bake_position") {
		t.Fatal("animated vertex branch needs explicit resolution", err)
	}
	d.Outputs["bake_time"] = "snapshot"
	p, slots, err := m.CompileBake(d, nil)
	if err != nil {
		t.Fatal(err)
	}
	surface, vertex := p.SplitPosition(slots)
	if len(surface.Instructions) != 1 || len(vertex.Outputs) != 1 {
		t.Fatal("did not isolate vertex and hit expressions")
	}
	writer, err := terrainvt.CompileBakeWriter(&vertex, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	material := GIMaterial{displace: writer}
	source := []rendering.Vertex{{Position: matrix.Vec3{1, 2, 3}}}
	out, err := material.displacedVertices(t.Context(), matrix.Mat4Identity(), source)
	if err != nil || out[0].Position != (matrix.Vec3{1, 5, 3}) || source[0].Position[1] != 2 {
		t.Fatalf("source=%v output=%v err=%v", source, out, err)
	}
}

func TestGIMaterialInputDigest(t *testing.T) {
	d := &Document{}
	e := stages.EntityDescription{Material: assets.MaterialDefinitionPBROpaque}
	read := func() GIMaterial {
		t.Helper()
		mat, warnings, err := d.ResolveGIMaterial(e, false)
		if err != nil || len(warnings) > 0 {
			t.Fatalf("unexpected material error %v %v", err, warnings)
		}
		return mat
	}
	base := read()
	e.Textures = []string{}
	e.ShaderData = []stages.EntityDescriptionShaderDataField{}
	if read().DependencyHash != base.DependencyHash {
		t.Fatal("empty arrays changed the digest")
	}
	tint := matrix.Color{1, .4, .8, 1}
	e.ShaderData = []stages.EntityDescriptionShaderDataField{
		{Name: "VertColors", Value: tint},
		{Name: "MeRoEmAo", Value: matrix.Vec4{0, .4, 0, 1}},
	}
	tinted := read()
	if tinted.Color != matrix.Vec4FromArray(tint).AsVec3() || tinted.DependencyHash == base.DependencyHash {
		t.Fatalf("tint %+v", tinted)
	}
	e.ShaderData = []stages.EntityDescriptionShaderDataField{
		{Name: "MeRoEmAo", Index: -1, Value: []any{0., .4, 0., 1.}},
		{Name: "VertColors", Index: -1, Value: []any{1., .4, .8, 1.}},
	}
	if read().DependencyHash != tinted.DependencyHash {
		t.Fatal("reopened override changed the digest")
	}
}
