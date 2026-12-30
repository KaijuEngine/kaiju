package rendering

import (
	"math"
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/offscreen"
)

// Shuffle the positions relative to primitive IDs so traversal must preserve
// the source indices through both partitioning and range compaction.
func softwareTestInstance() rayInstance {
	m, _, _ := rayMaterialFixture()
	d := m.rayData
	for _, x := range []matrix.Float{6, 5, 1, 0, 3, 2, 4, 7, 8} {
		for _, uv := range []matrix.Vec2{{0, 0}, {1, 0}, {0, 1}} {
			d.softwareIndices = append(d.softwareIndices, uint32(len(d.dynamic)))
			d.dynamic = append(d.dynamic, Vertex{
				Position: matrix.Vec3{x + uv[0], uv[1], 0}, Normal: matrix.Vec3{0, 0, 1},
				Color: matrix.Color{0, 1, 0, 1}, UV0: uv, JointWeights: matrix.Vec4{1},
			})
		}
	}
	m.MeshId.vertexCount = uint32(len(d.dynamic))
	m.MeshId.indexCount = uint32(len(d.softwareIndices))
	return rayInstance{mesh: m, model: matrix.Mat4Identity(), material: rayMaterialSource{tint: 0xffffffff}}
}

func TestSoftwareRayRigidSnapshot(t *testing.T) {
	g := GPUDevice{rays: &rayRenderer{software: new(softwareRayScene)}}
	item := softwareTestInstance()
	mesh := item.mesh
	source := mesh.rayData
	capture := func() *rayMeshData {
		return g.captureRayMesh(&mesh.MeshId, source.dynamic, source.softwareIndices)
	}
	if capture().dynamic == nil {
		t.Fatal("skinned mesh lost joint data")
	}
	for i := range source.dynamic {
		source.dynamic[i].JointWeights = matrix.Vec4{}
	}
	build := func() []uint32 {
		var tree softwareRayTree
		words, err := tree.build([]rayInstance{item})
		if err != nil {
			t.Fatal(err)
		}
		return words
	}
	want := build()
	mesh.rayData = capture()
	source.dynamic[0].Position[0]++
	if mesh.rayData.dynamic != nil || !slices.Equal(want, build()) {
		t.Fatal("rigid snapshot is not compact and independent")
	}
	mesh.rayData.captureDynamic(source.dynamic)
	if mesh.rayData.rigid != nil || slices.Equal(want, build()) {
		t.Fatal("vertex edit retained a stale rigid snapshot")
	}
}

func TestSoftwareRaySceneEmptyTransition(t *testing.T) {
	var scene softwareRayScene
	var g GPUDevice
	g.rays = &rayRenderer{}
	items := []rayInstance{softwareTestInstance()}
	if _, err := scene.tree.build(items); err != nil {
		t.Fatal(err)
	}
	previous := scene.tree.revision
	mesh := scene.tree.meshRevision
	scene.slots[1].data = &geometryBlock{capacity: 4096}
	if err := scene.upload(&g, 0, nil); err != nil {
		t.Fatal(err)
	}
	if scene.tree.meshes != nil || scene.tree.placements != nil || scene.tree.order != nil ||
		scene.tree.words != nil || g.rays.accel.stats.Bytes != 4096 {
		t.Fatal("empty scene retained CPU geometry or lost track of an in-flight buffer")
	}
	if _, err := scene.tree.build(items); err != nil || scene.tree.revision <= previous || scene.tree.meshRevision <= mesh {
		t.Fatal("new scene could mistake an old slot for current geometry", err)
	}
}

func TestSoftwareRayTreePlacements(t *testing.T) {
	a, b := softwareTestInstance(), softwareTestInstance()
	items := []rayInstance{a, {}, b, a}
	var tree softwareRayTree
	build := func() []uint32 {
		t.Helper()
		words, err := tree.build(items)
		if err != nil {
			t.Fatal(err)
		}
		return words
	}
	words := build()
	root := tree.sceneOffset
	if len(tree.order) != 2 || len(tree.placements) != 3 || int(words[0]) != root || int(words[root+3]) != len(words)-root {
		t.Fatal("bad placement root, duplicate geometry, or inconsistent compact IDs")
	}
	prefix := slices.Clone(words[:root])
	meshRev, sceneRev := tree.meshRevision, tree.revision
	items[0].material.tint = 0
	if n := testing.AllocsPerRun(10, func() { _, _ = tree.build(items) }); n != 0 || tree.revision != sceneRev {
		t.Fatalf("static geometry changed or allocated %g times", n)
	}
	items[2].model[12] = 4
	items[2].mask = 17
	if words = build(); tree.revision == sceneRev || tree.meshRevision != meshRev || !slices.Equal(words[:root], prefix) {
		t.Fatal("rigid movement or mask update changed mesh storage or left stale placement")
	}
	first, _ := tree.meshOffsets(&b)
	original := slices.Clone(words[first:root])
	// One unchanged frame between movement and removal catches stale active flags.
	build()
	items = []rayInstance{b}
	words = build()
	v, i := tree.meshOffsets(&b)
	if len(tree.meshes) != 1 || v != 1 || i != v+9*uint64(b.mesh.MeshId.vertexCount) || !slices.Equal(original, words[1:tree.sceneOffset]) {
		t.Fatal("removing first mesh corrupted second block")
	}
	leaf := tree.sceneOffset
	if words[leaf+7] != 1 || words[leaf+8] != uint32(tree.order[0].root) || words[leaf+9] != uint32(v) || words[leaf+10] != uint32(i) {
		t.Fatal("stale placement addresses")
	}
	items = nil
	if !slices.Equal(build(), []uint32{0}) || len(tree.meshes) != 0 {
		t.Fatal("stale empty scene")
	}
}

func TestSoftwareRayTreePoseAndRevision(t *testing.T) {
	item := softwareTestInstance()
	joint := matrix.Mat4Identity()
	joint[0], joint[2], joint[8], joint[10], joint[12] = 0, -2, 3, 0, 7
	item.pose = &rayPose{world: []matrix.Mat4{joint}}
	tree := softwareRayTree{compact: true}
	items := []rayInstance{item}
	check := func(x, z matrix.Float) {
		t.Helper()
		w, err := tree.build(items)
		if err != nil {
			t.Fatal(err)
		}
		v, _ := tree.meshOffsets(&item)
		if w[v] != softwareWord(x) || w[v+2] != softwareWord(z) || w[v+3] != softwareWord(1) || w[v+8] != 0xff00ff00 {
			t.Fatalf("posed position, normal or color mismatch %x", w[v:v+9])
		}
	}
	check(7, -12)
	item.pose.world[0][12]++
	item.pose.revision++
	check(8, -12)
	item.mesh.rayData.dynamic[0].Position[0]++
	item.mesh.geometryRevision++
	check(8, -14)
}

func TestSoftwareRayTreeStreaming(t *testing.T) {
	// Cycle different-sized blocks in and out, including overlapping copies
	// and coincident placements. The existing blocks may be in any order.
	var tree softwareRayTree
	var pool [18]rayInstance
	for j := range pool {
		item := softwareTestInstance()
		n := 3 * (1 + j%9)
		item.mesh.rayData.softwareIndices = item.mesh.rayData.softwareIndices[:n]
		item.mesh.MeshId.indexCount = uint32(n)
		item.mesh.rayData.dynamic[0].Position[0] = matrix.Float(j)
		pool[j] = item
	}
	var items []rayInstance
	for frame := range 80 {
		items = items[:0]
		for j := range 1 + frame%len(pool) {
			item := pool[(5*j+frame)%len(pool)]
			items = append(items, item, item)
		}
		words, err := tree.build(items)
		if err != nil {
			t.Fatal(err)
		}
		if len(tree.meshes)*2 != len(items) {
			t.Fatalf("frame %d retained stale geometry", frame)
		}
		for node := tree.sceneOffset; node < len(words); {
			tag := words[node+7]
			if tag == 0 {
				node += 8
				continue
			}
			item := &items[tag-1]
			v, i := tree.meshOffsets(item)
			root := i + uint64(item.mesh.MeshId.indexCount)
			if words[v] != softwareWord(item.mesh.rayData.dynamic[0].Position[0]) ||
				words[node+8] != uint32(root) || words[node+9] != uint32(v) || words[node+10] != uint32(i) ||
				words[node+3] != 24 {
				t.Fatalf("frame %d instance %d references wrong mesh", frame, tag-1)
			}
			node += 24
		}
	}
}

func TestSoftwareRayLeafPositions(t *testing.T) {
	items := []rayInstance{softwareTestInstance()}
	var tree softwareRayTree
	words, err := tree.build(items)
	if err != nil {
		t.Fatal(err)
	}
	m := tree.order[0]
	count := 0
	for node := m.root; node < m.end; {
		n := int(words[node+7])
		if n == 0 {
			node += 8
			continue
		}
		if int(words[node+3]) != 8+n*(1+softwareTriangleWords) {
			t.Fatal("missing triangle stream")
		}
		for j := range n {
			first := m.indices + 3*int(words[node+8+j])
			for k, id := range words[first : first+3] {
				src := m.vertices + softwareVertexWords*int(id)
				dst := node + 8 + n + softwareTriangleWords*j + 3*k
				if !slices.Equal(words[src:src+3], words[dst:dst+3]) {
					t.Fatal("wrong cached position")
				}
			}
		}
		count += n
		node += int(words[node+3])
	}
	if count != len(m.key.data.softwareIndices)/3 {
		t.Fatal("missing triangles")
	}
	// Force the optional stream out of the budget during a refit.
	limit := len(words) - count*softwareTriangleWords
	tree.maxBytes = uint64(4 * limit)
	prev := tree.meshRevision
	items[0].model[12]++
	if w, err := tree.build(items); err != nil || !tree.compact || len(w) != limit || tree.meshRevision == prev {
		t.Fatal("failed to rebuild the indexed tree", err)
	}
}

func TestSoftwareRayTreeRejectsInvalidInput(t *testing.T) {
	item := softwareTestInstance()
	tree := softwareRayTree{compact: true}
	items := []rayInstance{item}
	words, err := tree.build(items)
	if err != nil {
		t.Fatal(err)
	}
	tree.maxBytes = uint64(len(words)*4 - 1)
	items[0].model[12]++
	if w, err := tree.build(items); err != errSoftwareTreeSize || w != nil {
		t.Fatal("ignored storage limit")
	}
	tree.maxBytes++
	if _, err := tree.build(items); err != nil {
		t.Fatal("failed to recover", err)
	}
	item.mesh.geometryRevision++
	item.mesh.rayData.softwareIndices[0] = item.mesh.MeshId.vertexCount
	if _, err := tree.build(items); err == nil {
		t.Fatal("accepted invalid index")
	}
	item.mesh.rayData.softwareIndices[0] = 0
	item.mesh.rayData.dynamic[1].Position[0] = matrix.NaN()
	if _, err := tree.build(items); err == nil {
		t.Fatal("accepted invalid position")
	}
	item.mesh.rayData = nil
	if _, err := tree.build(items); err == nil {
		t.Fatal("accepted missing snapshot")
	}
}

func TestSoftwareSplitOverlappingBounds(t *testing.T) {
	// Long, overlapping X extents favor separating the two thin Y slabs
	// despite their smaller centroid spread.
	var items [16]softwareBound
	for i := range items {
		x, y := matrix.Float(i/2), matrix.Float(i%2)
		items[i] = softwareBound{lo: matrix.Vec3{x, y, 0}, hi: matrix.Vec3{x + 50, y + .1, 1}}
	}
	axis, pivot := softwareSplit(items[:], matrix.Vec3{50, .1, 1}, matrix.Vec3{64, 2.1, 1})
	if axis != 1 || !(pivot > .1 && pivot <= 2.1) {
		t.Fatalf("expected separate slabs, got axis %d pivot %g", axis, pivot)
	}
}

func TestSoftwareRayTreeRefit(t *testing.T) {
	item := softwareTestInstance()
	var tree softwareRayTree
	var items []rayInstance
	for i := range 12 {
		item.model[12] = matrix.Float(i * 4)
		items = append(items, item)
		// Growing by another instance of the same mesh also changes
		// topology, even when all the mesh offsets remain unchanged.
		if _, err := tree.build(items); err != nil || tree.refits != 0 {
			t.Fatalf("growing tree: %v, refits %d", err, tree.refits)
		}
	}
	rev := tree.meshRevision
	for frame := range 34 {
		x := matrix.Float(60 + frame)
		items[0].model[12], items[0].mask = x, uint32(frame+1)
		words, err := tree.build(items)
		if err != nil || tree.meshRevision != rev || tree.refits != (frame+1)%32 {
			t.Fatalf("frame %d: %v, refits %d", frame, err, tree.refits)
		}
		root := tree.sceneOffset
		if math.Float32frombits(words[root+4]) < float32(x+9) {
			t.Fatal("moved placement escaped the root")
		}
		found := false
		for node := root; node < len(words); {
			tag := words[node+7]
			if tag == 0 {
				node += 8
				continue
			}
			if tag == 1 {
				found = true
				if words[node+11] != items[0].mask || words[node+21] != softwareWord(-x) {
					t.Fatal("stale mask or inverse transform")
				}
			}
			node += 24
		}
		if !found {
			t.Fatal("missing moved placement")
		}
	}
}

func TestSoftwareRayTreeVulkan(t *testing.T) {
	if os.Getenv("KAIJU_TEST_VULKAN") != "1" {
		t.Skip("set KAIJU_TEST_VULKAN=1 for software traversal on a real driver")
	}
	compiler, err := exec.LookPath("glslc")
	if err != nil {
		t.Skip("glslc unavailable")
	}
	const shader = `#version 450
#define KAIJU_SOFTWARE_GI
#define KAIJU_DIFFUSE_RESPONSE
layout(local_size_x=1) in;
layout(std430,binding=0) buffer Probe { vec4 results[]; };
layout(std430,binding=1) readonly buffer SoftwareTree { uint words[]; } softTree;
#include "ray_masked.glsl"
#include "ray_software_tree.glsl"
#include "ray_material.glsl"
void main() {
    uint n = gl_GlobalInvocationID.x*3u;
    vec3 o = results[n].xyz;
    vec3 d = results[n+1u].xyz;
    float t;
    uint instance, primitive;
    vec2 bary;
    mat4x3 inv;
    bool found = softwareHit(o,d,results[n].w,t,instance,primitive,bary,inv);
    bool blocked = softwareBlocked(o,d,results[n+1u].w);
    results[n] = vec4(float(found),float(blocked),t,0);
    if (found) {
        RayMaterial m = rayMaterial(instance,primitive,bary,inv,d);
        results[n+1u] = vec4(float(instance),float(primitive),bary);
        results[n+2u] = vec4(m.albedo,m.normal.z);
    }
}`
	cmd := exec.Command(compiler, "-I", "../editor/editor_embedded_content/editor_content/renderer/src", "-fshader-stage=compute", "-O", "-", "-o", "-")
	cmd.Stdin = strings.NewReader(shader)
	cmd.Stderr = os.Stderr
	spv, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	back := softwareTestInstance()
	back.model[0], back.model[5], back.model[10], back.model[14] = -2, 2, 4, -2
	front := back
	front.model[14] = 1
	data := front.mesh.rayData
	var surface skySurface
	surface.points = make([]matrix.Vec3, len(data.dynamic))
	surface.indices = data.softwareIndices
	surface.captureUV(data.dynamic)
	key := rayMaskKey{&surface, &rayCoverage{2, 1, []uint32{1}}}
	masks := rayMasks{groups: []rayMaskGroup{{key: key}}}
	masks.reserve()
	front.mask = masks.pack(key)
	items := []rayInstance{back, {}, front}
	for _, compact := range []bool{false, true} {
		tree := softwareRayTree{compact: compact}
		words, err := tree.build(items)
		if err != nil {
			t.Fatal(err)
		}
		hits := rayMaterials{diffuseOnly: true}
		hits.packWith(items, func(item *rayInstance) uint32 {
			v, i := tree.meshOffsets(item)
			return hits.appendHit(item, v, i)
		})
		tests := []struct {
			input [8]matrix.Float
			want  []matrix.Float
		}{
			{[8]matrix.Float{-.5, .5, 3, 8, 0, 0, -1, 3}, []matrix.Float{1, 1, 2, 0, 1, 3, .25, .25, 0, 1, 0, 1}},
			{[8]matrix.Float{-1.25, .25, 3, 8, 0, 0, -1, 3}, []matrix.Float{1, 0, 5, 0, 0, 3, .625, .125, 0, 1, 0, 1}},
			{[8]matrix.Float{-.5, .5, 3, 1, 0, 0, -1, 1}, []matrix.Float{0, 0, 1}},
			{[8]matrix.Float{2, .5, 3, 8, 0, 0, -1, 8}, []matrix.Float{0, 0, 8}},
			{[8]matrix.Float{0, .5, 3, 8, 0, 0, -1, 8}, []matrix.Float{1, 1, 2, 0, 1, 3, 0, .25}},
			{[8]matrix.Float{-16.5, .5, -3, 8, 0, 0, 1, 8}, []matrix.Float{1, 1, 1, 0, 0, 8, .25, .25, 0, 1, 0, -1}},
			{[8]matrix.Float{1, .5, 3, 8, -.6, 0, -.8, 2}, []matrix.Float{1, 0, 2.5, 0, 1, 3, .25, .25}},
			{[8]matrix.Float{-.5, .5, 1, 8, 1, 0, 0, 8}, []matrix.Float{0, 0, 8}},
		}
		probes := make([]uint32, len(tests)*12)
		for j, test := range tests {
			for i, v := range test.input {
				probes[j*12+i] = softwareWord(v)
			}
		}
		bindings := [][]uint32{probes, words, {0}, {0}, {0}, {0}, {0}, masks.words, hits.records, hits.atlas}
		if err := offscreen.RunBindings(spv, bindings, uint32(len(tests)), 1); err != nil {
			t.Fatal(err)
		}
		for j, test := range tests {
			for i, want := range test.want {
				got := matrix.Float(math.Float32frombits(probes[j*12+i]))
				if !(matrix.Abs(got-want) < 1e-5) {
					t.Errorf("compact=%v ray %d field %d got %g want %g", compact, j, i, got, want)
				}
			}
		}
	}
}
