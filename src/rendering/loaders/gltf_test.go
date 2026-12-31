/******************************************************************************/
/* gltf_test.go                                                               */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package loaders

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"math"
	"reflect"
	"strings"
	"testing"

	"kaijuengine.com/engine/assets"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/loaders/gltf"
	"kaijuengine.com/rendering/loaders/load_result"
)

func TestGLTFAnimationAccessorValidation(t *testing.T) {
	doc := fullGLTF{
		glTF: gltf.GLTF{
			Animations: []gltf.Animation{{
				Channels: []gltf.AnimationChannel{{Target: gltf.ChannelTarget{PathStr: "scale"}}},
				Samplers: []gltf.AnimationSampler{{Input: 0, Output: 1, InterpolationStr: "CUBICSPLINE"}},
			}},
			Accessors: []gltf.Accessor{
				{ComponentType: gltf.FLOAT, Type: gltf.SCALAR, Count: 2},
				{ComponentType: gltf.FLOAT, Type: gltf.VEC3, Count: 6, BufferView: 1},
			},
			BufferViews: []gltf.BufferView{{ByteLength: 8}, {ByteOffset: 8, ByteLength: 72}},
		},
		bins: [][]byte{make([]byte, 80)},
	}
	binary.LittleEndian.PutUint32(doc.bins[0][4:], math.Float32bits(1))
	if _, err := gltfReadAnimation(&doc, 0); err != nil {
		t.Fatal(err)
	}
	binary.LittleEndian.PutUint32(doc.bins[0][8:], math.Float32bits(float32(math.NaN())))
	if _, err := gltfReadAnimation(&doc, 0); err == nil {
		t.Fatal("accepted non-finite cubic derivative")
	}
	binary.LittleEndian.PutUint32(doc.bins[0][8:], 0)
	doc.glTF.Accessors[1].Count = 2
	if _, err := gltfReadAnimation(&doc, 0); err == nil {
		t.Fatal("accepted cubic channel missing derivatives")
	}
	doc.glTF.Animations[0].Samplers[0].InterpolationStr = ""
	anim, err := gltfReadAnimation(&doc, 0)
	if err != nil || anim.Frames[0].Bones[0].Interpolation != load_result.AnimInterpolateLinear {
		t.Fatalf("missing interpolation should default to linear: %v", err)
	}
	binary.LittleEndian.PutUint32(doc.bins[0][4:], 0)
	if _, err := gltfReadAnimation(&doc, 0); err == nil {
		t.Fatal("accepted duplicate key times")
	}
}

type gltfTestBuilder struct {
	data        []byte
	bufferViews []map[string]any
	accessors   []map[string]any
}

type gltfTestVertex struct {
	position matrix.Vec3
	normal   matrix.Vec3
	uv       matrix.Vec2
}

func TestGLTFWithOptionsParallelMatchesSerial(t *testing.T) {
	db := testGLTFDatabase(t, "scene.gltf", "scene.bin", 3)
	serial, err := GLTFWithOptions("scene.gltf", db, GLTFLoadOptions{Workers: 1})
	if err != nil {
		t.Fatalf("serial GLTFWithOptions returned error: %v", err)
	}
	parallel, err := GLTFWithOptions("scene.gltf", db, GLTFLoadOptions{Workers: 4})
	if err != nil {
		t.Fatalf("parallel GLTFWithOptions returned error: %v", err)
	}
	assertGLTFResultsEqual(t, serial, parallel)
}

func TestGLTFAccessorsAndPrimitiveData(t *testing.T) {
	db := testGLTFDatabase(t, "scene.gltf", "scene.bin", 3)
	res, err := GLTFWithOptions("scene.gltf", db, GLTFLoadOptions{Workers: 4})
	if err != nil {
		t.Fatalf("GLTFWithOptions returned error: %v", err)
	}
	if len(res.Meshes) != 3 {
		t.Fatalf("mesh count = %d, want 3", len(res.Meshes))
	}
	if got, want := res.Meshes[0].MeshName, "scene.gltf/MeshA"; got != want {
		t.Fatalf("mesh 0 key = %q, want %q", got, want)
	}
	if got, want := res.Meshes[1].MeshName, "scene.gltf/MeshA_2"; got != want {
		t.Fatalf("mesh 1 key = %q, want %q", got, want)
	}
	if got, want := res.Meshes[2].MeshName, "scene.gltf/MeshB"; got != want {
		t.Fatalf("mesh 2 key = %q, want %q", got, want)
	}
	if got, want := res.Meshes[0].Verts[1].Position, (matrix.Vec3{1, 2, 0}); got != want {
		t.Fatalf("interleaved position = %#v, want %#v", got, want)
	}
	if got, want := res.Meshes[0].Verts[2].UV0, (matrix.Vec2{0, 1}); got != want {
		t.Fatalf("strided UV = %#v, want %#v", got, want)
	}
	if got, want := res.Meshes[0].Indexes, []uint32{0, 1, 2}; !reflect.DeepEqual(got, want) {
		t.Fatalf("uint8 indices = %#v, want %#v", got, want)
	}
	if got, want := res.Meshes[1].Indexes, []uint32{0, 2, 1}; !reflect.DeepEqual(got, want) {
		t.Fatalf("uint16 indices = %#v, want %#v", got, want)
	}
	if got, want := res.Meshes[2].Indexes, []uint32{2, 0, 1}; !reflect.DeepEqual(got, want) {
		t.Fatalf("uint32 indices = %#v, want %#v", got, want)
	}
	if got, want := res.Meshes[0].Verts[0].Color, matrix.ColorRed(); got != want {
		t.Fatalf("primitive 0 color = %#v, want %#v", got, want)
	}
	if got, want := res.Meshes[1].Verts[0].Color, matrix.ColorGreen(); got != want {
		t.Fatalf("primitive 1 color = %#v, want %#v", got, want)
	}
	if got, want := res.Meshes[1].Verts[2].Position, (matrix.Vec3{0, 1, 1}); got != want {
		t.Fatalf("byte-offset position = %#v, want %#v", got, want)
	}
	if got, want := res.Meshes[1].Verts[2].UV0, (matrix.Vec2{11, 42.75}); got != want {
		t.Fatalf("tiled UV = %#v, want %#v", got, want)
	}
	if got, want := res.Meshes[1].Verts[2].MorphTarget, matrix.NewVec3(float32(0.3), float32(0.4), float32(0.5)); got != want {
		t.Fatalf("morph target = %#v, want %#v", got, want)
	}
	if got, want := res.Meshes[0].Textures["baseColor"], "embedded_0_baseColor"; got != want {
		t.Fatalf("baseColor texture = %q, want %q", got, want)
	}
	if got, want := res.TextureBytes["embedded_0_baseColor"], []byte{1, 2, 3, 4}; !bytes.Equal(got, want) {
		t.Fatalf("embedded texture bytes = %#v, want %#v", got, want)
	}
	if mesh := res.Meshes[0]; mesh.MaterialAlphaMode != "MASK" ||
		!matrix.ApproxTo(mesh.MaterialAlphaCutoff, 0.33, matrix.Roughly) || !mesh.MaterialDoubleSided {
		t.Fatalf("primitive material metadata = %q/%v/%v, want MASK/0.33/true",
			mesh.MaterialAlphaMode, mesh.MaterialAlphaCutoff, mesh.MaterialDoubleSided)
	}
	if mesh := res.Meshes[1]; mesh.MaterialAlphaMode != "OPAQUE" ||
		!matrix.ApproxTo(mesh.MaterialAlphaCutoff, 0.5, matrix.Roughly) || mesh.MaterialDoubleSided {
		t.Fatalf("primitive default material metadata = %q/%v/%v, want OPAQUE/0.5/false",
			mesh.MaterialAlphaMode, mesh.MaterialAlphaCutoff, mesh.MaterialDoubleSided)
	}
	if !res.Nodes[0].IsAnimated || !res.Nodes[1].IsAnimated {
		t.Fatalf("expected animated child and parent nodes, got root=%v child=%v", res.Nodes[0].IsAnimated, res.Nodes[1].IsAnimated)
	}
	if res.Nodes[2].IsAnimated {
		t.Fatal("unanimated sibling node was marked animated")
	}
}

func TestGLTFNormalizedUnsignedByteVertexColors(t *testing.T) {
	builder := &gltfTestBuilder{}
	vertices := []gltfTestVertex{
		{matrix.Vec3{0, 0, 0}, matrix.Vec3{0, 1, 0}, matrix.Vec2Zero()},
		{matrix.Vec3{1, 0, 0}, matrix.Vec3{0, 1, 0}, matrix.Vec2Zero()},
		{matrix.Vec3{0, 0, 1}, matrix.Vec3{0, 1, 0}, matrix.Vec2Zero()},
	}
	pos, nml, uv, idx := builder.addTightPrimitiveAccessors(vertices, []uint32{0, 1, 2})
	colorView := builder.addBufferView([]byte{
		255, 128, 0, 64,
		0, 255, 128, 255,
		32, 64, 255, 128,
	}, 0)
	color := builder.addAccessor(colorView, 0, 5121, len(vertices), "VEC4")
	builder.accessors[color]["normalized"] = true
	doc := map[string]any{
		"asset":       map[string]any{"version": "2.0"},
		"buffers":     []map[string]any{{"uri": "colors.bin", "byteLength": len(builder.data)}},
		"bufferViews": builder.bufferViews,
		"accessors":   builder.accessors,
		"meshes": []map[string]any{{"name": "Colored", "primitives": []map[string]any{{
			"attributes": map[string]any{
				"POSITION": pos, "NORMAL": nml, "TEXCOORD_0": uv, "COLOR_0": color,
			},
			"indices": idx, "mode": 4,
		}}}},
		"nodes": []map[string]any{{"name": "Colored", "mesh": 0}},
	}
	jsonData, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	db := assets.NewMockDB(map[string][]byte{"colors.gltf": jsonData, "colors.bin": builder.data})
	result, err := GLTF("colors.gltf", db)
	if err != nil {
		t.Fatalf("GLTF returned error: %v", err)
	}
	got := result.Meshes[0].Verts[0].Color
	want := matrix.NewColor(1, float32(128)/255, 0, float32(64)/255)
	for i := range 4 {
		if !matrix.ApproxTo(got[i], want[i], matrix.Roughly) {
			t.Fatalf("normalized color = %v, want %v", got, want)
		}
	}
}

func TestGLTFSecondaryUVWithMorphAndMirroredTangents(t *testing.T) {
	b := gltfTestBuilder{}
	pos := b.addMorphAccessor([]matrix.Vec3{{}, {1, 0, 0}, {0, 1, 0}})
	delta := b.addMorphAccessor([]matrix.Vec3{{}, {0, 0, 2}, {}})
	uv0 := b.addFloatAccessor([]byte{0, 0, 0, 0, 255, 0, 0, 0, 0, 0, 255, 0}, 0, 5123, 3, "VEC2")
	uv1 := b.addAccessor(b.addBufferView([]byte{255, 0, 0, 0, 0, 0, 0, 0, 255, 255, 0, 0}, 4), 0, 5121, 3, "VEC2")
	b.accessors[uv0]["normalized"] = true
	b.accessors[uv1]["normalized"] = true
	doc := map[string]any{
		"asset":       map[string]any{"version": "2.0"},
		"buffers":     []map[string]any{{"uri": "m.bin", "byteLength": len(b.data)}},
		"bufferViews": b.bufferViews, "accessors": b.accessors,
		"nodes":     []map[string]any{{"mesh": 0}},
		"materials": []map[string]any{{"normalTexture": map[string]any{"index": 0, "extensions": map[string]any{"KHR_texture_transform": map[string]any{"texCoord": 1}}}}},
		"meshes": []map[string]any{{"primitives": []map[string]any{{
			"attributes": map[string]int{"POSITION": pos, "TEXCOORD_0": uv0, "TEXCOORD_1": uv1},
			"material":   0, "targets": []map[string]int{{"POSITION": delta}},
		}}}},
	}
	load := func() (load_result.Result, error) {
		data, err := json.Marshal(doc)
		if err != nil {
			t.Fatal(err)
		}
		return GLTFWithOptions("m.gltf", assets.NewMockDB(map[string][]byte{"m.gltf": data, "m.bin": b.data}), GLTFLoadOptions{})
	}
	result, err := load()
	if err != nil {
		t.Fatal(err)
	}
	mesh := result.Meshes[0]
	if !mesh.HasUV1 || mesh.Verts[2].UV1() != (matrix.Vec2{1, 1}) || mesh.Verts[1].UV0[0] != matrix.Float(255)/65535 || mesh.MorphTargets[0].Positions[1][2] != 2 {
		t.Fatalf("UV channels and morph must stay independent: %+v", mesh)
	}
	if got := mesh.Verts[1].Tangent; got != (matrix.Vec4{-1, 0, 0, -1}) {
		t.Fatalf("mirrored tangent %v", got)
	}
	clear(b.data[len(b.data)-12:])
	result, err = load()
	if err != nil {
		t.Fatal(err)
	}
	v := result.Meshes[0].Verts[0]
	if axis := v.Tangent.AsVec3(); axis.Length() != 1 || axis.Dot(v.Normal) != 0 {
		t.Fatal("invalid fallback tangent", v.Tangent)
	}
	b.accessors[uv1]["normalized"] = false
	if _, err = load(); err == nil {
		t.Fatal("accepted non-normalized integer UVs")
	}
}

func TestGLTFMorphTargetsAcrossFlatCornersAndInstances(t *testing.T) {
	b := gltfTestBuilder{}
	pos := b.addMorphAccessor([]matrix.Vec3{{}, {1, 0, 0}, {1, 1, 0}, {0, 1, 0}})
	idx := b.addFloatAccessor(u32Bytes(0, 1, 2, 0, 2, 3), 0, 5125, 6, "SCALAR")
	width := b.addMorphAccessor([]matrix.Vec3{{1, 0, 0}, {2, 0, 0}, {3, 0, 0}, {4, 0, 0}})
	height := b.addAccessor(0, 0, 5126, 4, "VEC3")
	delete(b.accessors[height], "bufferView")
	indexOffset := len(b.data)
	indexView := b.addBufferView([]byte{0, 2, 0, 0}, 0)
	valueView := b.addBufferView(vec3Bytes([]matrix.Vec3{{0, 5, 0}, {0, 6, 0}}), 0)
	b.accessors[height]["sparse"] = map[string]any{
		"count":   2,
		"indices": map[string]any{"bufferView": indexView, "componentType": 5121},
		"values":  map[string]any{"bufferView": valueView},
	}
	doc := map[string]any{
		"asset":       map[string]any{"version": "2.0"},
		"buffers":     []map[string]any{{"uri": "m.bin", "byteLength": len(b.data)}},
		"bufferViews": b.bufferViews,
		"accessors":   b.accessors,
		"nodes":       []map[string]any{{"name": "First", "mesh": 0}, {"name": "Second", "mesh": 0, "weights": []float32{0, 1}}},
		"meshes": []map[string]any{{
			"extras":  map[string]any{"targetNames": []string{"Width", "Height"}},
			"weights": []float32{.25, .5},
			"primitives": []map[string]any{{
				"attributes": map[string]int{"POSITION": pos},
				"indices":    idx,
				"targets":    []map[string]int{{"POSITION": width}, {"POSITION": height}},
			}},
		}},
	}
	load := func() (load_result.Result, error) {
		data, err := json.Marshal(doc)
		if err != nil {
			t.Fatal(err)
		}
		return GLTFWithOptions("m.gltf", assets.NewMockDB(map[string][]byte{"m.gltf": data, "m.bin": b.data}), GLTFLoadOptions{Workers: 2})
	}
	res, err := load()
	if err != nil {
		t.Fatal(err)
	}
	want := []load_result.MorphTarget{
		{Name: "Width", DefaultWeight: .25, Positions: []matrix.Vec3{{1, 0, 0}, {2, 0, 0}, {3, 0, 0}, {1, 0, 0}, {3, 0, 0}, {4, 0, 0}}},
		{Name: "Height", DefaultWeight: .5, Positions: []matrix.Vec3{{0, 5, 0}, {}, {0, 6, 0}, {0, 5, 0}, {0, 6, 0}, {}}},
	}
	assertGLTFResultsEqual(t, res.Meshes[0].MorphTargets, want)
	want[0].DefaultWeight, want[1].DefaultWeight = 0, 1
	assertGLTFResultsEqual(t, res.Extract("Second").Meshes[0].MorphTargets, want)
	for _, bad := range []byte{0, 4} {
		b.data[indexOffset+1] = bad
		if _, err := load(); err == nil {
			t.Fatalf("accepted sparse index %d", bad)
		}
	}
}

func BenchmarkGLTFSinglePrimitive(b *testing.B) {
	db := testGLTFMultiPrimitiveDatabase(b, "bench.gltf", "bench.bin", 1, 50_001)
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		if _, err := GLTF("bench.gltf", db); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkGLTFMultiPrimitive(b *testing.B) {
	db := testGLTFMultiPrimitiveDatabase(b, "bench.gltf", "bench.bin", 8, 9_999)
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		if _, err := GLTF("bench.gltf", db); err != nil {
			b.Fatal(err)
		}
	}
}

func assertGLTFResultsEqual(t *testing.T, a, b any) {
	t.Helper()
	if !reflect.DeepEqual(a, b) {
		t.Fatalf("GLTF results differ\nserial=%#v\nparallel=%#v", a, b)
	}
}

func testGLTFDatabase(t testing.TB, gltfPath, binPath string, firstPrimitiveVerts int) *assets.MockDatabase {
	t.Helper()
	jsonData, binData := testGLTFFixture(t, binPath, firstPrimitiveVerts)
	return assets.NewMockDB(map[string][]byte{
		gltfPath: []byte(jsonData),
		binPath:  binData,
	})
}

func testGLTFMultiPrimitiveDatabase(t testing.TB, gltfPath, binPath string, primitiveCount, vertexCount int) *assets.MockDatabase {
	t.Helper()
	builder := &gltfTestBuilder{}
	meshPrimitives := make([]map[string]any, primitiveCount)
	for i := range meshPrimitives {
		pos, nml, uv, idx := builder.addTightPrimitiveAccessors(testGLTFGeneratedVertices(vertexCount, matrix.Float(i)), testU32Indices(vertexCount))
		meshPrimitives[i] = map[string]any{
			"attributes": map[string]any{
				"POSITION":   pos,
				"NORMAL":     nml,
				"TEXCOORD_0": uv,
			},
			"indices": idx,
			"mode":    4,
		}
	}
	doc := map[string]any{
		"asset":       map[string]any{"version": "2.0"},
		"buffers":     []map[string]any{{"uri": binPath, "byteLength": len(builder.data)}},
		"bufferViews": builder.bufferViews,
		"accessors":   builder.accessors,
		"meshes":      []map[string]any{{"name": "BenchMesh", "primitives": meshPrimitives}},
		"nodes":       []map[string]any{{"name": "BenchNode", "mesh": 0}},
	}
	jsonData, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	return assets.NewMockDB(map[string][]byte{
		gltfPath: jsonData,
		binPath:  builder.data,
	})
}

func testGLTFFixture(t testing.TB, binPath string, firstPrimitiveVerts int) (string, []byte) {
	t.Helper()
	builder := &gltfTestBuilder{}
	builder.addBufferView([]byte{0, 0, 0, 0}, 0)
	pos0, nml0, uv0, idx0 := builder.addInterleavedPrimitiveAccessors(testGLTFGeneratedVertices(firstPrimitiveVerts, 0), testU8Indices(firstPrimitiveVerts))
	pos1, nml1, uv1, idx1 := builder.addOffsetPrimitiveAccessors([]gltfTestVertex{
		{matrix.Vec3{0, 0, 1}, matrix.Vec3{0, 0, 1}, matrix.Vec2{0, 0}},
		{matrix.Vec3{1, 0, 1}, matrix.Vec3{0, 0, 1}, matrix.Vec2{1, 0}},
		{matrix.Vec3{0, 1, 1}, matrix.Vec3{0, 0, 1}, matrix.Vec2{11, 42.75}},
	}, []uint16{0, 2, 1})
	morph := builder.addMorphAccessor([]matrix.Vec3{{0.1, 0.2, 0.3}, {0.2, 0.3, 0.4}, {0.3, 0.4, 0.5}})
	pos2, nml2, uv2, idx2 := builder.addTightPrimitiveAccessors([]gltfTestVertex{
		{matrix.Vec3{0, 0, 2}, matrix.Vec3{0, 1, 0}, matrix.Vec2{0, 0}},
		{matrix.Vec3{1, 0, 2}, matrix.Vec3{0, 1, 0}, matrix.Vec2{1, 0}},
		{matrix.Vec3{0, 1, 2}, matrix.Vec3{0, 1, 0}, matrix.Vec2{0, 1}},
	}, []uint32{2, 0, 1})
	animInput := builder.addFloatAccessor(f32Bytes(0, 1), 0, 5126, 2, "SCALAR")
	animOutput := builder.addFloatAccessor(f32Bytes(0, 0, 0, 1, 2, 3), 0, 5126, 2, "VEC3")
	embedded := []byte{1, 2, 3, 4}
	doc := map[string]any{
		"asset":       map[string]any{"version": "2.0"},
		"buffers":     []map[string]any{{"uri": binPath, "byteLength": len(builder.data)}},
		"bufferViews": builder.bufferViews,
		"accessors":   builder.accessors,
		"materials": []map[string]any{
			{"alphaMode": "MASK", "alphaCutoff": 0.33, "doubleSided": true, "pbrMetallicRoughness": map[string]any{
				"baseColorFactor":  []float32{1, 0, 0, 1},
				"baseColorTexture": map[string]any{"index": 0},
			}},
			{"pbrMetallicRoughness": map[string]any{
				"baseColorFactor": []float32{0, 1, 0, 1},
			}},
		},
		"textures": []map[string]any{{"source": 0}},
		"images": []map[string]any{{
			"uri": "data:image/png;base64," + base64.StdEncoding.EncodeToString(embedded),
		}},
		"meshes": []map[string]any{
			{
				"name": "MeshA",
				"primitives": []map[string]any{
					{
						"attributes": map[string]any{
							"POSITION":   pos0,
							"NORMAL":     nml0,
							"TEXCOORD_0": uv0,
						},
						"indices":  idx0,
						"material": 0,
						"mode":     4,
					},
					{
						"attributes": map[string]any{
							"POSITION":   pos1,
							"NORMAL":     nml1,
							"TEXCOORD_0": uv1,
						},
						"indices":  idx1,
						"material": 1,
						"targets":  []map[string]any{{"POSITION": morph}},
						"mode":     4,
					},
				},
			},
			{
				"name": "MeshB",
				"primitives": []map[string]any{{
					"attributes": map[string]any{
						"POSITION":   pos2,
						"NORMAL":     nml2,
						"TEXCOORD_0": uv2,
					},
					"indices": idx2,
					"mode":    4,
				}},
			},
		},
		"nodes": []map[string]any{
			{"name": "Root", "children": []int{1, 2}},
			{"name": "NodeA", "mesh": 0},
			{"name": "NodeB", "mesh": 1},
		},
		"animations": []map[string]any{{
			"name": "Move",
			"channels": []map[string]any{{
				"sampler": 0,
				"target":  map[string]any{"node": 1, "path": "translation"},
			}},
			"samplers": []map[string]any{{
				"input":         animInput,
				"output":        animOutput,
				"interpolation": "LINEAR",
			}},
		}},
	}
	jsonData, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	return string(jsonData), builder.data
}

func (b *gltfTestBuilder) addInterleavedPrimitiveAccessors(vertices []gltfTestVertex, indices []byte) (int, int, int, int) {
	view := b.addBufferView(interleavedVertexBytes(vertices), 32)
	pos := b.addAccessor(view, 0, 5126, len(vertices), "VEC3")
	nml := b.addAccessor(view, 12, 5126, len(vertices), "VEC3")
	uv := b.addAccessor(view, 24, 5126, len(vertices), "VEC2")
	idxView := b.addBufferView(indices, 0)
	idx := b.addAccessor(idxView, 0, 5121, len(indices), "SCALAR")
	return pos, nml, uv, idx
}

func (b *gltfTestBuilder) addOffsetPrimitiveAccessors(vertices []gltfTestVertex, indices []uint16) (int, int, int, int) {
	posBytes := append([]byte{9, 9, 9, 9}, vec3Bytes(testPositions(vertices))...)
	posView := b.addBufferView(posBytes, 0)
	nmlView := b.addBufferView(vec3Bytes(testNormals(vertices)), 0)
	uvView := b.addBufferView(vec2Bytes(testUVs(vertices)), 0)
	idxView := b.addBufferView(u16Bytes(indices...), 0)
	pos := b.addAccessor(posView, 4, 5126, len(vertices), "VEC3")
	nml := b.addAccessor(nmlView, 0, 5126, len(vertices), "VEC3")
	uv := b.addAccessor(uvView, 0, 5126, len(vertices), "VEC2")
	idx := b.addAccessor(idxView, 0, 5123, len(indices), "SCALAR")
	return pos, nml, uv, idx
}

func (b *gltfTestBuilder) addTightPrimitiveAccessors(vertices []gltfTestVertex, indices []uint32) (int, int, int, int) {
	posView := b.addBufferView(vec3Bytes(testPositions(vertices)), 0)
	nmlView := b.addBufferView(vec3Bytes(testNormals(vertices)), 0)
	uvView := b.addBufferView(vec2Bytes(testUVs(vertices)), 0)
	idxView := b.addBufferView(u32Bytes(indices...), 0)
	pos := b.addAccessor(posView, 0, 5126, len(vertices), "VEC3")
	nml := b.addAccessor(nmlView, 0, 5126, len(vertices), "VEC3")
	uv := b.addAccessor(uvView, 0, 5126, len(vertices), "VEC2")
	idx := b.addAccessor(idxView, 0, 5125, len(indices), "SCALAR")
	return pos, nml, uv, idx
}

func (b *gltfTestBuilder) addMorphAccessor(points []matrix.Vec3) int {
	view := b.addBufferView(append([]byte{7, 7, 7, 7}, vec3Bytes(points)...), 0)
	return b.addAccessor(view, 4, 5126, len(points), "VEC3")
}

func (b *gltfTestBuilder) addFloatAccessor(data []byte, byteOffset, componentType, count int, accessorType string) int {
	view := b.addBufferView(data, 0)
	return b.addAccessor(view, byteOffset, componentType, count, accessorType)
}

func (b *gltfTestBuilder) addBufferView(data []byte, byteStride int) int {
	offset := len(b.data)
	b.data = append(b.data, data...)
	view := map[string]any{
		"buffer":     0,
		"byteOffset": offset,
		"byteLength": len(data),
	}
	if byteStride > 0 {
		view["byteStride"] = byteStride
	}
	b.bufferViews = append(b.bufferViews, view)
	return len(b.bufferViews) - 1
}

func (b *gltfTestBuilder) addAccessor(bufferView, byteOffset, componentType, count int, accessorType string) int {
	b.accessors = append(b.accessors, map[string]any{
		"bufferView":    bufferView,
		"byteOffset":    byteOffset,
		"componentType": componentType,
		"count":         count,
		"type":          accessorType,
	})
	return len(b.accessors) - 1
}

func testGLTFGeneratedVertices(count int, z matrix.Float) []gltfTestVertex {
	verts := make([]gltfTestVertex, count)
	for i := range verts {
		x := matrix.Float(i)
		verts[i] = gltfTestVertex{
			position: matrix.Vec3{x, x + 1, z},
			normal:   matrix.Vec3{0, 0, 1},
			uv:       matrix.Vec2{matrix.Float(i % 2), matrix.Float((i / 2) % 2)},
		}
	}
	return verts
}

func testU8Indices(count int) []byte {
	out := make([]byte, count)
	for i := range out {
		out[i] = byte(i % count)
	}
	return out
}

func testU32Indices(count int) []uint32 {
	out := make([]uint32, count)
	for i := range out {
		out[i] = uint32(i % count)
	}
	return out
}

func interleavedVertexBytes(vertices []gltfTestVertex) []byte {
	out := make([]byte, 0, len(vertices)*32)
	for i := range vertices {
		out = append(out, vec3Bytes([]matrix.Vec3{vertices[i].position})...)
		out = append(out, vec3Bytes([]matrix.Vec3{vertices[i].normal})...)
		out = append(out, vec2Bytes([]matrix.Vec2{vertices[i].uv})...)
	}
	return out
}

func testPositions(vertices []gltfTestVertex) []matrix.Vec3 {
	out := make([]matrix.Vec3, len(vertices))
	for i := range vertices {
		out[i] = vertices[i].position
	}
	return out
}

func testNormals(vertices []gltfTestVertex) []matrix.Vec3 {
	out := make([]matrix.Vec3, len(vertices))
	for i := range vertices {
		out[i] = vertices[i].normal
	}
	return out
}

func testUVs(vertices []gltfTestVertex) []matrix.Vec2 {
	out := make([]matrix.Vec2, len(vertices))
	for i := range vertices {
		out[i] = vertices[i].uv
	}
	return out
}

func vec3Bytes(values []matrix.Vec3) []byte {
	out := make([]byte, 0, len(values)*12)
	for i := range values {
		out = append(out, f32Bytes(float32(values[i].X()), float32(values[i].Y()), float32(values[i].Z()))...)
	}
	return out
}

func vec2Bytes(values []matrix.Vec2) []byte {
	out := make([]byte, 0, len(values)*8)
	for i := range values {
		out = append(out, f32Bytes(float32(values[i].X()), float32(values[i].Y()))...)
	}
	return out
}

func f32Bytes(values ...float32) []byte {
	out := make([]byte, len(values)*4)
	for i, v := range values {
		binary.LittleEndian.PutUint32(out[i*4:], math.Float32bits(v))
	}
	return out
}

func u16Bytes(values ...uint16) []byte {
	out := make([]byte, len(values)*2)
	for i, v := range values {
		binary.LittleEndian.PutUint16(out[i*2:], v)
	}
	return out
}

func u32Bytes(values ...uint32) []byte {
	out := make([]byte, len(values)*4)
	for i, v := range values {
		binary.LittleEndian.PutUint32(out[i*4:], v)
	}
	return out
}

func loadGLTFOptionalAttributes(t *testing.T, withNormals bool, indices []uint32) *load_result.Result {
	t.Helper()
	builder := &gltfTestBuilder{}
	vertices := []gltfTestVertex{
		{matrix.Vec3{0, 0, 0}, matrix.Vec3{0, 1, 0}, matrix.Vec2Zero()},
		{matrix.Vec3{1, 0, 0}, matrix.Vec3{0, 1, 0}, matrix.Vec2Zero()},
		{matrix.Vec3{0, 1, 0}, matrix.Vec3{0, 1, 0}, matrix.Vec2Zero()},
	}
	// Accessor zero is a valid index stream even when the primitive omits it.
	order := indices
	if order == nil {
		order = []uint32{2, 1, 0}
	}
	idx := builder.addAccessor(builder.addBufferView(u32Bytes(order...), 0), 0, 5125, len(order), "SCALAR")
	pos := builder.addFloatAccessor(vec3Bytes(testPositions(vertices)), 0, 5126, 3, "VEC3")
	tan := builder.addFloatAccessor(f32Bytes(1, 0, 0, 1, 1, 0, 0, 1, 1, 0, 0, 1), 0, 5126, 3, "VEC4")
	attrs := map[string]any{"POSITION": pos, "TANGENT": tan}
	if withNormals {
		attrs["NORMAL"] = builder.addFloatAccessor(vec3Bytes(testNormals(vertices)), 0, 5126, 3, "VEC3")
	}
	prim := map[string]any{"attributes": attrs}
	if indices != nil {
		prim["indices"] = idx
	}
	res, err := builder.loadPrimitive(t, prim)
	if err != nil {
		t.Fatal(err)
	}
	return &res
}

func (builder *gltfTestBuilder) loadPrimitive(t *testing.T, prim map[string]any) (load_result.Result, error) {
	t.Helper()
	doc := map[string]any{
		"asset":       map[string]any{"version": "2.0"},
		"buffers":     []map[string]any{{"uri": "opt.bin", "byteLength": len(builder.data)}},
		"bufferViews": builder.bufferViews,
		"accessors":   builder.accessors,
		"meshes":      []map[string]any{{"name": "Opt", "primitives": []map[string]any{prim}}},
		"nodes":       []map[string]any{{"name": "Opt", "mesh": 0}},
	}
	jsonData, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	db := assets.NewMockDB(map[string][]byte{"opt.gltf": jsonData, "opt.bin": builder.data})
	return GLTF("opt.gltf", db)
}

func TestGLTFMissingNormalsGetFlatNormals(t *testing.T) {
	res := loadGLTFOptionalAttributes(t, false, []uint32{0, 2, 1})
	mesh := res.Meshes[0]
	if got, want := mesh.Indexes, []uint32{0, 1, 2}; !reflect.DeepEqual(got, want) {
		t.Fatalf("indices = %v, want %v", got, want)
	}
	for i, v := range mesh.Verts {
		if v.Normal != (matrix.Vec3{0, 0, -1}) {
			t.Fatalf("vertex %d normal = %v, want {0 0 -1}", i, v.Normal)
		}
		if v.Tangent != matrix.Vec4Zero() {
			t.Fatalf("vertex %d retained tangent without a normal: %v", i, v.Tangent)
		}
	}
}

func TestGLTFMissingIndicesDrawInOrder(t *testing.T) {
	res := loadGLTFOptionalAttributes(t, true, nil)
	mesh := res.Meshes[0]
	if got, want := mesh.Indexes, []uint32{0, 1, 2}; !reflect.DeepEqual(got, want) {
		t.Fatalf("indices = %v, want %v", got, want)
	}
	if len(mesh.Verts) != 3 || mesh.Verts[1].Normal != (matrix.Vec3{0, 1, 0}) {
		t.Fatalf("unexpected verts %v", mesh.Verts)
	}
	if mesh.Verts[1].Tangent != (matrix.Vec4{1, 0, 0, 1}) {
		t.Fatal("lost tangent with authored normal")
	}
}

func TestGLTFMissingNormalsAndIndices(t *testing.T) {
	res := loadGLTFOptionalAttributes(t, false, nil)
	mesh := res.Meshes[0]
	if got, want := mesh.Indexes, []uint32{0, 1, 2}; !reflect.DeepEqual(got, want) {
		t.Fatalf("indices = %v, want %v", got, want)
	}
	if mesh.Verts[0].Normal != (matrix.Vec3{0, 0, 1}) {
		t.Fatalf("normal = %v", mesh.Verts[0].Normal)
	}
}

func TestGLTFFlatNormalsSplitSharedVertices(t *testing.T) {
	b := &gltfTestBuilder{}
	vertices := []gltfTestVertex{
		{position: matrix.Vec3{0, 0, 0}},
		{position: matrix.Vec3{1, 0, 0}, uv: matrix.Vec2{1, 0}},
		{position: matrix.Vec3{0, 1, 0}, uv: matrix.Vec2{0, 1}},
		{position: matrix.Vec3{0, 0, 1}, uv: matrix.Vec2{1, 1}},
	}
	order := []uint32{0, 1, 2, 0, 3, 1}
	pos, _, uv, idx := b.addTightPrimitiveAccessors(vertices, order)
	res, err := b.loadPrimitive(t, map[string]any{
		"attributes": map[string]int{"POSITION": pos, "TEXCOORD_0": uv},
		"indices":    idx, "mode": 4,
	})
	if err != nil {
		t.Fatal(err)
	}
	mesh := res.Meshes[0]
	if len(mesh.Verts) != len(order) || len(mesh.Indexes) != len(order) {
		t.Fatalf("got %d vertices, %d indices, want six each", len(mesh.Verts), len(mesh.Indexes))
	}
	normals := []matrix.Vec3{{0, 0, 1}, {0, 1, 0}}
	for i, src := range order {
		v := mesh.Verts[i]
		if mesh.Indexes[i] != uint32(i) || v.Normal != normals[i/3] ||
			v.Position != vertices[src].position || v.UV0 != vertices[src].uv {
			t.Fatalf("corner %d: index %d, vertex %+v", i, mesh.Indexes[i], v)
		}
	}
}

func TestGLTFNonIndexedFlatNormals(t *testing.T) {
	b := &gltfTestBuilder{}
	positions := []matrix.Vec3{
		{0, 0, 0}, {1, 0, 0}, {2, 0, 0},
		{0, 0, 0}, {0.001, 0, 0}, {0, 0.001, 0},
	}
	pos := b.addFloatAccessor(vec3Bytes(positions), 0, 5126, len(positions), "VEC3")
	res, err := b.loadPrimitive(t, map[string]any{"attributes": map[string]int{"POSITION": pos}})
	if err != nil {
		t.Fatal(err)
	}
	mesh := res.Meshes[0]
	if len(mesh.Verts) != len(positions) || len(mesh.Indexes) != len(positions) {
		t.Fatal("lost triangles")
	}
	for i, v := range mesh.Verts {
		want := matrix.Vec3Zero()
		if i >= 3 {
			want = matrix.Vec3{0, 0, 1}
		}
		if !matrix.Vec3Approx(v.Normal, want) || mesh.Indexes[i] != uint32(i) {
			t.Fatalf("corner %d: index %d, normal %v, want %v", i, mesh.Indexes[i], v.Normal, want)
		}
	}
}

func TestGLTFInvalidTriangleLists(t *testing.T) {
	for _, tc := range []struct {
		name    string
		mode    int
		indices []uint32
		want    string
	}{
		{"points", 0, nil, "unsupported glTF primitive mode 0"},
		{"lines", 1, []uint32{0, 1}, "unsupported glTF primitive mode 1"},
		{"strip", 5, []uint32{0, 1, 2, 3}, "unsupported glTF primitive mode 5"},
		{"fan", 6, nil, "unsupported glTF primitive mode 6"},
		{"incomplete", 4, nil, "multiple of 3"},
		{"incomplete indexed", 4, []uint32{0, 1, 2, 3}, "multiple of 3"},
		{"out of range", 4, []uint32{0, 1, 4}, "out of range"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b := &gltfTestBuilder{}
			pos := b.addFloatAccessor(vec3Bytes(testPositions(testGLTFGeneratedVertices(4, 0))), 0, 5126, 4, "VEC3")
			prim := map[string]any{"attributes": map[string]int{"POSITION": pos}, "mode": tc.mode}
			if tc.indices != nil {
				prim["indices"] = b.addAccessor(b.addBufferView(u32Bytes(tc.indices...), 0), 0, 5125, len(tc.indices), "SCALAR")
			}
			if _, err := b.loadPrimitive(t, prim); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("got %v, want error containing %q", err, tc.want)
			}
		})
	}
}
