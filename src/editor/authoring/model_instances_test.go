// Copyright (c) 2015-present Brent Farris. MIT License.
package authoring

import (
	"reflect"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/loaders/kaiju_mesh"
	"kaijuengine.com/rendering/loaders/load_result"
)

func TestGLTFInstanceStageRoundTrip(t *testing.T) {
	root := fixture(t)
	batch := &load_result.MeshInstances{
		Transforms: []load_result.MeshInstance{
			{Position: matrix.Vec3{1, 0, 0}, Rotation: matrix.QuaternionIdentity(), Scale: matrix.Vec3One()},
			{Position: matrix.Vec3{2, 0, 0}, Rotation: matrix.QuaternionIdentity(), Scale: matrix.Vec3{1, 2, 1}},
		},
		Attributes: map[string]load_result.InstanceAttribute{"_ID": {Type: "SCALAR", ComponentType: 5125, Data: []byte{3, 0, 0, 0, 5, 0, 0, 0}}},
	}
	mesh := kaiju_mesh.KaijuMesh{
		Name: "Panel", Node: kaiju_mesh.KaijuMeshNode{Name: "Row", Position: matrix.Vec3{10, 0, 0}, Scale: matrix.Vec3{3, 3, 3}, Instances: batch},
		Verts:   []rendering.Vertex{{}, {Position: matrix.Vec3{1, 0, 0}}, {Position: matrix.Vec3{0, 1, 0}}},
		Indexes: []uint32{0, 1, 2},
	}
	raw, err := mesh.Serialize()
	if err != nil {
		t.Fatal(err)
	}
	back, err := kaiju_mesh.Deserialize(raw)
	if err != nil || !reflect.DeepEqual(back.Node.Instances, batch) {
		t.Fatal("GLB lost instances", back.Node.Instances, err)
	}
	write(t, root, "panels.glb", string(raw))
	d := open(t, root, "")
	request := args{"source": "panels.glb", "path": "Content/panels.glb"}
	plan, err := d.PlanImport(request)
	if err != nil {
		t.Fatal(err)
	}
	request["revision"] = plan["revision"]
	imported, err := d.ImportAsset(t.Context(), request)
	if err != nil {
		t.Fatal(err)
	}
	placed, err := d.PlaceModel(args{"id": imported["id"]})
	if err != nil {
		t.Fatal(err)
	}
	instances := placed["instances"].([]args)
	if len(instances) != 2 {
		t.Fatalf("expected two instances only, got %v", instances)
	}
	a, b := instances[0]["id"].(string), instances[1]["id"].(string)
	check := func(doc *Document, first matrix.Float) {
		t.Helper()
		left, err := doc.find(a)
		if err != nil {
			t.Fatal(err)
		}
		right, err := doc.find(b)
		if err != nil {
			t.Fatal(err)
		}
		l, r := left.get(), right.get()
		if a == b || l.Mesh == "" || l.Mesh != r.Mesh || l.Material != r.Material || l.Position[0] != first || r.Position[0] != 6 || r.Scale[1] != 2 {
			t.Fatalf("bad Stage placement: %+v %+v", l, r)
		}
		cache := rendering.NewMeshCache(nil, nil)
		lm, err := doc.PreviewMesh(&cache, l.Mesh)
		if err != nil {
			t.Fatal(err)
		}
		rm, err := doc.PreviewMesh(&cache, r.Mesh)
		if err != nil || lm == nil || lm != rm {
			t.Fatal("mesh cache does not share geometry", err)
		}
	}
	check(d, 3)
	for _, x := range []int{8, 3} {
		call(t, d, "stage.set", args{"id": a, "position": []any{x, 0, 0}})
		if err := d.Save(); err != nil {
			t.Fatal(err)
		}
		d = open(t, root, d.Name)
		check(d, matrix.Float(x))
	}
}
