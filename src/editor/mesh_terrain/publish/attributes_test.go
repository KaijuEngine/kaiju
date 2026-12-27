package publish

import (
	"testing"

	mt "kaijuengine.com/editor/mesh_terrain"
	"kaijuengine.com/matrix"
)

func TestEditAttributesPreviewAndPublication(t *testing.T) {
	d := openProject(t, newProject(t))
	s, err := mt.New("Cliff", mt.Mesh{
		Positions: []matrix.Vec3{{}, {0, 0, 1}, {1, 0, 0}, {}, {1, 0, 0}, {0, 1, 0}},
		Indices:   []uint32{0, 1, 2, 3, 4, 5},
		Sections:  []int{4, 7},
		UVs:       []matrix.Vec2{{}, {0, 1}, {1, 0}, {1, 1}, {1, 0}, {0, 1}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err = s.Apply(mt.Operation{Tool: "editAttributes"}); err != nil {
		t.Fatal(err)
	}
	preview := Vertices(&s.Mesh)
	want := matrix.Vec3{0, 1, 1}.Normal()
	for _, index := range []int{0, 3} {
		v := preview[index]
		if !matrix.Vec3Approx(v.Normal, want) || matrix.Abs(v.Normal.Dot(v.Tangent.AsVec3())) > matrix.Tiny {
			t.Fatal("invalid preview normal or tangent", v)
		}
	}
	output, err := Publish(d, &s.Doc)
	if err != nil || len(output.Assets) != 2 {
		t.Fatal("publication", output, err)
	}
	for i, id := range output.Assets {
		m, err := Convert(d.Files, d.Cache, id)
		if err != nil {
			t.Fatal(err)
		}
		if len(m.Normals) == 0 || !matrix.Vec3Approx(m.Normals[0], want) || m.UVs[0] != preview[3*i].UV0 {
			t.Fatal("section lost evaluated normal or UV", m)
		}
	}
}
