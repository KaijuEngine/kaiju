// Copyright (c) 2015-present Brent Farris. MIT License.
package content_database

import (
	"encoding/binary"
	"testing"

	"kaijuengine.com/matrix"
)

// Read the external stream through the isolated import plan. Keep all
// primitives grouped on each copy but never duplicate the node's children.
func TestGLTFInstanceHierarchy(t *testing.T) {
	source := []byte(`{"asset":{"version":"2.0"},"extensionsUsed":["EXT_mesh_gpu_instancing"],
		"nodes":[{"name":"Panels","mesh":0,"children":[1],
			"extensions":{"EXT_mesh_gpu_instancing":{"attributes":{"TRANSLATION":0}}}},
			{"name":"Origin","extras":{"kaiju.role":"Anchor"}}],
		"meshes":[{"primitives":[{"attributes":{"POSITION":0},"mode":5},{"attributes":{"POSITION":0},"mode":5}]}],
		"buffers":[{"uri":"corner%20data.bin","byteLength":48}],
		"bufferViews":[{"buffer":0,"byteLength":48}],
		"accessors":[{"bufferView":0,"componentType":5126,"type":"VEC3","count":4}]}`)
	stream, err := binary.Append(nil, binary.LittleEndian, [][3]float32{{}, {1, 0, 0}, {1, 1, 0}, {0, 1, 0}})
	if err != nil {
		t.Fatal(err)
	}
	plan := ProjectImport{Path: "Content/Model.gltf", inputs: map[string][]byte{"Content/Model.gltf": source, "Content/corner data.bin": stream}}
	roots, err := plan.MetadataLayout()
	if err != nil {
		t.Fatal(err)
	}
	if len(roots) != 1 || len(roots[0].Children) != 5 || roots[0].Key != "" || roots[0].Children[4].Name != "Origin" {
		t.Fatal("expected four copies and one ordinary child", roots)
	}
	copies := roots[0].Children[:4]
	for i, p := range []matrix.Vec3{{}, {1, 0, 0}, {1, 1, 0}, {0, 1, 0}} {
		child := copies[i]
		if child.Position != p || child.Scale != matrix.Vec3One() || len(child.Children) != 2 || child.Children[0].Key == child.Children[1].Key ||
			child.Children[0].Key != copies[0].Children[0].Key || child.Children[1].Key != copies[0].Children[1].Key {
			t.Fatal("bad primitive grouping", child)
		}
	}
	delete(plan.inputs, "Content/corner data.bin")
	if _, err = plan.MetadataLayout(); err == nil {
		t.Fatal("ignored missing companion")
	}
}
