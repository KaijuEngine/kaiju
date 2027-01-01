// Copyright (c) 2015-present Brent Farris. MIT License.

package loaders

import (
	"encoding/json"
	"testing"

	"kaijuengine.com/engine/assets"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/loaders/gltf"
)

func TestNormalizedAnimationOutput(t *testing.T) {
	mesh := int32(0)
	doc := fullGLTF{glTF: gltf.GLTF{
		Nodes:  []gltf.Node{{Mesh: &mesh}},
		Meshes: []gltf.Mesh{{Primitives: []gltf.Primitive{{Targets: make([]gltf.Target, 2)}}}},
		Animations: []gltf.Animation{{
			Channels: []gltf.AnimationChannel{
				{Sampler: 0, Target: gltf.ChannelTarget{PathStr: "rotation"}},
				{Sampler: 1, Target: gltf.ChannelTarget{PathStr: "weights"}},
			},
			Samplers: []gltf.AnimationSampler{{Input: 0, Output: 1}, {Input: 0, Output: 2}},
		}},
		Accessors: []gltf.Accessor{
			{ComponentType: gltf.FLOAT, Type: gltf.SCALAR, Count: 1},
			{BufferView: 1, ComponentType: gltf.SHORT, Type: gltf.VEC4, Count: 1, Normalized: true},
			{BufferView: 2, ComponentType: gltf.UNSIGNED_BYTE, Type: gltf.SCALAR, Count: 2, Normalized: true},
		},
		BufferViews: []gltf.BufferView{{ByteLength: 4}, {ByteOffset: 4, ByteLength: 8}, {ByteOffset: 12, ByteLength: 2}},
	}, bins: [][]byte{append(u16Bytes(0, 0, 0, 32768, 0, 0), 51, 255)}}
	anim, err := gltfReadAnimation(&doc, 0)
	if err != nil {
		t.Fatal(err)
	}
	bones := anim.Frames[0].Bones
	if bones[0].Data != [4]matrix.Float{0, 0, -1, 0} || bones[1].Weights.Values[0] != matrix.Float(51)/255 || bones[1].Weights.Values[1] != 1 {
		t.Fatalf("bad animation values: %v %v", bones[0].Data, bones[1].Weights)
	}
	for _, i := range []int{1, 2} {
		doc.glTF.Accessors[i].Normalized = false
		if _, err := gltfReadAnimation(&doc, 0); err == nil {
			t.Fatalf("accepted unnormalized accessor %d", i)
		}
		doc.glTF.Accessors[i].Normalized = true
	}
}

func TestGLTFQuantizedMesh(t *testing.T) {
	b := gltfTestBuilder{}
	// A mix of raw and normalized attributes at distinct offsets in one view.
	var interleaved []byte
	for i := range 3 {
		interleaved = append(interleaved, u16Bytes(uint16(i), 65535, 4096, 0)...)
		interleaved = append(interleaved, 0, 0, 128, 0) // -128 clamps to -1
		interleaved = append(interleaved, u16Bytes(32767, 0, 0, 32768)...)
		interleaved = append(interleaved, 254, 3, 0, 0)
		interleaved = append(interleaved, u16Bytes(32768, 16384)...)
	}
	view := b.addBufferView(interleaved, 28)
	pos := b.addAccessor(view, 0, int(gltf.UNSIGNED_SHORT), 3, gltf.VEC3)
	n := b.addAccessor(view, 8, int(gltf.BYTE), 3, gltf.VEC3)
	tan := b.addAccessor(view, 12, int(gltf.SHORT), 3, gltf.VEC4)
	uv := b.addAccessor(view, 20, int(gltf.BYTE), 3, gltf.VEC2)
	uv1 := b.addAccessor(view, 24, int(gltf.SHORT), 3, gltf.VEC2)
	for _, a := range []int{n, tan, uv1} {
		b.accessors[a]["normalized"] = true
	}
	dp := b.addAccessor(0, 0, int(gltf.SHORT), 3, gltf.VEC3)
	delete(b.accessors[dp], "bufferView")
	b.accessors[dp]["sparse"] = map[string]any{
		"count":   1,
		"indices": map[string]any{"componentType": gltf.UNSIGNED_BYTE, "bufferView": b.addBufferView([]byte{1, 0, 0, 0}, 0)},
		"values":  map[string]any{"bufferView": b.addBufferView(u16Bytes(65533, 4, 0, 0), 0)},
	}
	dn := b.addAccessor(b.addBufferView([]byte{0, 0, 0, 0, 0, 63, 0, 0, 0, 0, 0, 0}, 4), 0, int(gltf.BYTE), 3, gltf.VEC3)
	b.accessors[dn]["normalized"] = true
	duv := b.addAccessor(b.addBufferView(u16Bytes(0, 0, 1, 65534, 0, 0), 4), 0, int(gltf.SHORT), 3, gltf.VEC2)
	prim := map[string]any{
		"attributes": map[string]int{"POSITION": pos, "NORMAL": n, "TANGENT": tan, "TEXCOORD_0": uv, "TEXCOORD_1": uv1},
		"targets":    []map[string]int{{"POSITION": dp, "NORMAL": dn, "TANGENT": dn, "TEXCOORD_0": duv, "TEXCOORD_1": duv}},
	}
	if _, err := b.loadPrimitive(t, prim); err == nil {
		t.Fatal("accepted integer positions without KHR_mesh_quantization")
	}
	doc := map[string]any{
		"asset":              map[string]string{"version": "2.0"},
		"extensionsUsed":     []string{"KHR_mesh_quantization"},
		"extensionsRequired": []string{"KHR_mesh_quantization"},
		"buffers":            []map[string]any{{"uri": "q.bin", "byteLength": len(b.data)}},
		"bufferViews":        b.bufferViews,
		"accessors":          b.accessors,
		"meshes":             []map[string]any{{"primitives": []map[string]any{prim}}},
		"nodes":              []map[string]any{{"mesh": 0, "scale": []float64{.5, .5, .5}, "translation": []int{5, 6, 7}}},
	}
	raw, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	res, err := GLTF("q.gltf", assets.NewMockDB(map[string][]byte{"q.gltf": raw, "q.bin": b.data}))
	if err != nil {
		t.Fatal(err)
	}
	m := res.Meshes[0]
	v := m.Verts[1]
	if v.Position != (matrix.Vec3{1, 65535, 4096}) || m.Node.Scale != (matrix.Vec3{.5, .5, .5}) || m.Node.Position != (matrix.Vec3{5, 6, 7}) {
		t.Fatalf("expected raw position with independent node transform, got %+v %+v", v.Position, m.Node)
	}
	if v.Normal != (matrix.Vec3{0, 0, -1}) || v.Tangent != (matrix.Vec4{1, 0, 0, -1}) ||
		v.UV0 != (matrix.Vec2{-2, 3}) || !m.HasUV1 || v.UV1() != (matrix.Vec2{-1, 16384.0 / 32767}) {
		t.Fatalf("bad quantized vertex %+v", v)
	}
	target := m.MorphTargets[0]
	if target.Normals[1] != (matrix.Vec3{0, 63.0 / 127, 0}) || target.Tangents[1] != target.Normals[1] {
		t.Fatalf("incorrect normal/tangent deltas: %+v", target)
	}
	out, err := rendering.BlendMorphs(m.Verts, m.MorphTargets, []matrix.Float{.5})
	if err != nil {
		t.Fatal(err)
	}
	if out[0] != m.Verts[0] || out[1].Position != (matrix.Vec3{-.5, 65537, 4096}) ||
		out[1].UV0 != (matrix.Vec2{-1.5, 2}) || out[1].UV1() != v.UV1().Add(matrix.Vec2{.5, -1}) {
		t.Fatalf("bad quantized morph: %+v", out)
	}
}

func TestGLTFQuantizedAttributeTypes(t *testing.T) {
	var doc fullGLTF
	doc.glTF.ExtensionsRequired = []string{"KHR_mesh_quantization"}
	for _, tc := range []struct {
		name                  string
		typ                   string
		component             int32
		normalized, morph, ok bool
	}{
		{gltf.POSITION, gltf.VEC3, gltf.UNSIGNED_BYTE, true, false, true},
		{gltf.POSITION, gltf.VEC3, gltf.BYTE, true, true, true},
		{gltf.POSITION, gltf.VEC3, gltf.UNSIGNED_BYTE, true, true, false},
		{gltf.POSITION, gltf.VEC3, gltf.UNSIGNED_INT, false, false, false},
		{gltf.NORMAL, gltf.VEC3, gltf.UNSIGNED_SHORT, true, false, false},
		{gltf.NORMAL, gltf.VEC3, gltf.SHORT, false, true, false},
		{gltf.TANGENT, gltf.VEC4, gltf.BYTE, true, true, false},
		{gltf.TANGENT, gltf.VEC4, gltf.SHORT, false, false, false},
		{gltf.TEXCOORD_1, gltf.VEC2, gltf.UNSIGNED_SHORT, false, false, true},
		{gltf.TEXCOORD_0, gltf.VEC2, gltf.UNSIGNED_BYTE, false, true, false},
	} {
		acc := gltf.Accessor{Type: tc.typ, ComponentType: tc.component, Normalized: tc.normalized}
		if err := gltfValidateAttribute(&doc, &acc, tc.name, tc.morph); (err == nil) != tc.ok {
			t.Errorf("%+v: %v", tc, err)
		}
	}
}
