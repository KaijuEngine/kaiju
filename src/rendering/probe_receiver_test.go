// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"runtime"
	"slices"
	"testing"
	"weak"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/lighting"
)

func probeReceiverOptions(t *testing.T) RenderViewOptions {
	t.Helper()
	if runtime.GOOS == "js" {
		t.Skip("WebGPU uses live lighting")
	}
	field, err := lighting.NewProbeField([]lighting.ProbeGrid{{Size: [3]int{3, 3, 3}, Origin: matrix.NewVec3XYZ(-1), Spacing: 1}})
	if err != nil {
		t.Fatal(err)
	}
	if err := field.SetProbe(13, [4]matrix.Vec3{matrix.Vec3One()}, [6]matrix.Float{1, 1, 1, 1, 1, 1}); err != nil {
		t.Fatal(err)
	}
	opts := RenderViewOptions{probeField: field}
	opts.Lighting.BakedGI = lighting.BakedGI{Enabled: true, Sampling: "vertex"}
	return opts
}

func TestProbeReceiverFloor(t *testing.T) {
	cache := NewMeshCache(&GPUDevice{}, nil)
	mesh := NewMeshPlane(&cache)
	before := slices.Clone(mesh.pendingVerts)
	indices := slices.Clone(mesh.pendingIndexes)
	world := matrix.Mat4Identity()
	world.Scale(matrix.Vec3{16, 1, 16})
	opts := probeReceiverOptions(t)
	for _, v := range before {
		if _, coverage := opts.probeField.Sample(world.TransformPoint(v.Position), v.Normal); coverage != 0 {
			t.Fatal("expected all corners outside field")
		}
	}
	floor := cache.ProbeReceiver(mesh, opts, world, nil)
	if floor == mesh || len(floor.pendingVerts) != 17*17 || len(floor.pendingIndexes) != 16*16*6 {
		t.Fatalf("unexpected floor %d vertices %d indices", len(floor.pendingVerts), len(floor.pendingIndexes))
	}
	found := false
	for _, v := range floor.pendingVerts {
		if v.Position == (matrix.Vec3{}) {
			color, coverage := opts.probeField.Sample(v.Position, v.Normal)
			if coverage != 1 || color != matrix.Vec3One() || v.UV0 != (matrix.Vec2{.5, .5}) || v.Color != matrix.ColorWhite() {
				t.Fatalf("center %+v, color %v coverage %v", v, color, coverage)
			}
			found = true
		}
	}
	if !found || !slices.Equal(mesh.pendingVerts, before) || !slices.Equal(mesh.pendingIndexes, indices) {
		t.Fatal("missing center or changed source")
	}
	for i := 0; i < len(floor.pendingIndexes); i += 3 {
		a, b, c := floor.pendingVerts[floor.pendingIndexes[i]], floor.pendingVerts[floor.pendingIndexes[i+1]], floor.pendingVerts[floor.pendingIndexes[i+2]]
		if b.Position.Subtract(a.Position).Cross(c.Position.Subtract(a.Position)).Dot(a.Normal) <= 0 {
			t.Fatal("flipped winding")
		}
	}
	if other := cache.ProbeReceiver(mesh, opts, world, nil); other != floor || len(cache.pendingMeshes) != 2 {
		t.Fatal("duplicate upload")
	}
	cache.RemoveMesh(mesh.Key())
	if len(cache.pendingMeshes) != 0 || len(cache.meshes) != 0 || cache.probeTriangles != 0 {
		t.Fatal("cache leak")
	}
}

func TestProbeReceiverCubeAndLimits(t *testing.T) {
	cache := NewMeshCache(&GPUDevice{}, nil)
	mesh := NewMeshCube(&cache)
	mesh.clearPendingVertices()
	world := matrix.Mat4Identity()
	world.Scale(matrix.Vec3{1000, .1, 1000})
	opts := probeReceiverOptions(t)
	reloads := 0
	load := func() ([]Vertex, []uint32) {
		reloads++
		v, i, _ := BuiltInMeshData("cube")
		return v, i
	}
	for i := 0; i < 4; i++ {
		skip := opts
		switch i {
		case 0:
			skip.Lighting.BakedGI.Enabled = false
		case 1:
			skip.Lighting.BakedGI.Sampling = "pixel"
		case 2:
			skip.probeField = nil
		case 3:
			cache.probeTriangles = probeCacheTriangles
		}
		if cache.ProbeReceiver(mesh, skip, world, load) != mesh || reloads != 0 {
			t.Fatal("unneeded refinement", i)
		}
	}
	cache.probeTriangles = 0
	cube := cache.ProbeReceiver(mesh, opts, world, load)
	if cube == mesh || len(cube.pendingIndexes) > 3*probeMeshTriangles || cache.ProbeReceiver(mesh, opts, world, load) != cube || reloads != 1 {
		t.Fatal("expected a single bounded cube variant")
	}
	var sides int
	for _, v := range cube.pendingVerts {
		if v.Normal.Length() != 1 {
			t.Fatal("smoothed hard face")
		}
		if v.Position[0] == 0 && v.Position[2] == 0 && matrix.Abs(v.Position[1]) == .5 {
			sides++
		}
	}
	if sides != 2 {
		t.Fatal("missing opposing face centers")
	}
}

func TestProbeReceiverAvoidsDeformation(t *testing.T) {
	cache := NewMeshCache(&GPUDevice{}, nil)
	world := matrix.Mat4Identity()
	world.Scale(matrix.NewVec3XYZ(10))
	opts := probeReceiverOptions(t)
	verts, indices := MeshPlaneData()
	dynamic := cache.DynamicMesh("dynamic", verts, indices)
	verts[0].JointWeights[0] = 1
	skin := cache.Mesh("skin", slices.Clone(verts), indices)
	verts[0].JointWeights[0] = 0
	verts[1].MorphTarget = matrix.Vec3One()
	morph := cache.Mesh("morph", verts, indices)
	for _, mesh := range []*Mesh{dynamic, skin, morph} {
		if cache.ProbeReceiver(mesh, opts, world, nil) != mesh {
			t.Fatal("modified deformed mesh", mesh.Key())
		}
	}
}

func TestProbeReceiverPreviewRegroupsLiveDraws(t *testing.T) {
	draws := NewDrawings()
	cache := NewMeshCache(nil, nil)
	original, variant := NewMeshCube(&cache), NewMeshPlane(&cache)
	depth := &Material{renderPass: &RenderPass{}}
	mat := &Material{renderPass: &RenderPass{}, PrepassMaterial: weak.Make(depth)}
	floor, wall := newTestDrawInstance(), newTestDrawInstance()
	for _, sd := range []*testDrawInstance{floor, wall} {
		draws.AddDrawing(Drawing{Material: mat, Mesh: original, ShaderData: sd})
	}
	// Toggle before first capture, restore the initial batch, split it again.
	for _, want := range []*Mesh{variant, original, variant, original} {
		draws.SetProbeReceiver(floor, original)
		draws.SetProbeReceiver(floor, want)
		draws.PreparePending(0)
		if len(draws.renderPassGroups) != 2 {
			t.Fatal("unexpected pass count")
		}
		for _, pass := range draws.renderPassGroups {
			found := map[DrawInstance]*Mesh{}
			for _, group := range pass.draws[0].instanceGroups {
				for _, instance := range group.Instances {
					if found[instance] != nil || instance.IsDestroyed() {
						t.Fatal("duplicate or retired instance")
					}
					found[instance] = group.Mesh
				}
			}
			if found[floor] != want || found[wall] != original {
				t.Fatal("failed to move the selected surface", found)
			}
		}
	}
	runtime.KeepAlive(depth)
}
