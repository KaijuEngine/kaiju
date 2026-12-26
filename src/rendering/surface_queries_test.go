// Copyright (c) 2015-present Brent Farris. MIT License.
package rendering

import (
	"kaijuengine.com/matrix"
	"testing"

	"kaijuengine.com/rendering/gi/patches"
	"kaijuengine.com/rendering/spirv"
	vc "kaijuengine.com/rendering/vulkan_const"
)

func TestPatchSiteDispatch(t *testing.T) {
	for _, n := range []int{1, 7, 8, 9, 63, 64, 65, 65535 * 8, 65535*8 + 1} {
		for _, rays := range []int{2, 4, 7, 8, 16} {
			for warm := 0; warm <= 8; warm++ {
				s := SurfaceCacheUltra()
				s.Directions, s.WarmupMultiplier = rays, warm
				groups, parallel := patchSiteDispatch(s, n, 65535)
				if parallel != (rays == 8 && warm <= 2 && n <= 65535*8) {
					t.Fatalf("unexpected lane selection %d %d %d", n, rays, warm)
				}
				width := 64
				if parallel {
					width = 8
				}
				if groups > 65535 || int(groups)*width < n || int(groups-1)*width >= n {
					t.Fatalf("dispatch %d x %d for %d", groups, width, n)
				}
			}
		}
	}
}

func TestMobilePairGroups(t *testing.T) {
	other := SurfaceCacheLow()
	other.Directions = 1
	for _, test := range []struct {
		settings SurfaceGISettings
		sites    int
		want     uint32
	}{
		{SurfaceCacheLow(), 1, 1},
		{SurfaceCacheLow(), 32, 1},
		{SurfaceCacheLow(), 33, 2},
		{SurfaceCacheLow(), 46244, 1446},
		{SurfaceCacheLow(), 65535 * 32, 65535},
		{SurfaceCacheLow(), 65535*32 + 1, 0},
		{other, 63, 0},
		{SurfaceCacheMedium(), 63, 0},
		{SurfaceCacheHigh(), 63, 0},
		{SurfaceCacheUltra(), 63, 0},
	} {
		if got := mobilePairGroups(test.settings, test.sites, 65535); got != test.want {
			t.Fatalf("%d sites and %+v got %d groups, want %d", test.sites, test.settings, got, test.want)
		}
	}
}

func TestPatchPushBytes(t *testing.T) {
	for _, c := range []struct {
		settings         SurfaceGISettings
		software, native int
	}{
		{SurfaceCacheLow(), 32, 32},
		{SurfaceCacheMedium(), 64, 64},
		{SurfaceCacheHigh(), 64, 96},
		{SurfaceCacheUltra(), 64, 96},
	} {
		if patchPushBytes(c.settings, false) != c.software || patchPushBytes(c.settings, true) != c.native {
			t.Fatalf("incorrect push traffic for %+v", c.settings)
		}
	}
}

func TestSurfaceQueryBindings(t *testing.T) {
	for name, code := range map[string][]byte{"single": patches.QueryShader, "feedback": patches.QueryFeedbackShader, "site": patches.QuerySiteShader, "parallel": patches.QueryParallelShader} {
		t.Run(name, func(t *testing.T) {
			m, err := spirv.Parse(code)
			if err != nil {
				t.Fatal(err)
			}
			stage, err := m.Reflect("main", spirv.Compute)
			if err != nil {
				t.Fatal(err)
			}
			for i, n := range []uint32{64, 1, 1} {
				if stage.LocalSize[i].Value != n {
					t.Fatal(stage.LocalSize)
				}
			}
			if len(stage.PushConstants) != 1 {
				t.Fatal(stage.PushConstants)
			}
			block := stage.PushConstants[0].Block
			if block == nil || block.Start != 0 || block.End != 32 {
				t.Fatalf("query push layout %+v", block)
			}
			bindings := patchQueryBindings()
			if len(stage.Descriptors) != len(bindings) {
				t.Fatal(stage.Descriptors)
			}
			kinds := map[vc.DescriptorType]spirv.DescriptorKind{
				vc.DescriptorTypeStorageBuffer:            spirv.StorageBuffer,
				vc.DescriptorTypeAccelerationStructureKHR: spirv.AccelerationStructure,
			}
			for i, d := range stage.Descriptors {
				b := bindings[i]
				if d.Set != 0 || d.Binding != b.Binding || d.Kind != kinds[b.DescriptorType] || d.Count != b.DescriptorCount || uint32(b.StageFlags) != uint32(vc.ShaderStageComputeBit) {
					t.Fatalf("query binding %+v != %+v", b, d)
				}
			}
		})
	}
}

func TestSurfaceQueryRanges(t *testing.T) {
	objects := make([]surfacePlacement, 96)
	for i := range objects {
		objects[i] = surfacePlacement{model: matrix.Mat4Identity(), mesh: &skySurface{indices: make([]uint32, 3*(i%4+1))}}
	}
	q := patchQueries{groups: queryGroups(objects, nil, 256)}
	if len(q.groups) != 3 {
		t.Fatal(len(q.groups))
	}
	for i, b := range q.groups {
		b.address = uint64(i + 1)
	}
	check := func(in []surfacePlacement) []*patchBottom {
		t.Helper()
		next := patchQueries{groups: queryGroups(in, &q, 256)}
		n, pos := 0, 0
		instances := next.instances(in)
		for i, b := range next.groups {
			if instances[i].InstanceCustomIndexAndMask != 0xff000000|uint32(n) || instances[i].AccelerationStructureReference != b.address {
				t.Fatalf("bad geometry base at %d", i)
			}
			for _, k := range b.keys {
				o := in[pos]
				if k.mesh != o.mesh || k.model != o.model {
					t.Fatal(pos)
				}
				n += len(o.mesh.indices) / 3
				pos++
			}
		}
		if pos != len(in) {
			t.Fatal(pos)
		}
		return next.groups
	}
	if g := check(append([]surfacePlacement{objects[6]}, objects...)); len(g) != 4 || g[1] != q.groups[0] || g[3] != q.groups[2] {
		t.Fatal("insertion lost unchanged groups")
	}
	if g := check(objects[1:]); len(g) != 3 || g[1] != q.groups[1] {
		t.Fatal("deletion")
	}
	objects[47].model[12] = 2
	if g := check(objects); g[0] != q.groups[0] || g[1] == q.groups[1] || g[2] != q.groups[2] {
		t.Fatal("moved instance")
	}
	objects[47].model[12] = 0
	objects[47].mesh = objects[15].mesh
	if g := check(objects); g[1] == q.groups[1] {
		t.Fatal("mesh replacement")
	}
	if g := queryGroups(objects, &q, 1); len(g) != 1 || len(g[0].keys) != 96 {
		t.Fatal("allocation bound")
	}
}

func TestSurfaceQueryOpacity(t *testing.T) {
	objects := make([]surfacePlacement, 65)
	for i := range objects {
		objects[i].mesh = &skySurface{indices: []uint32{0, 1, 2}}
	}
	orig := patchQueries{groups: queryGroups(objects, nil, 256)}
	check := func(masked int) {
		t.Helper()
		q := patchQueries{groups: queryGroups(objects, &orig, 256)}
		for i, p := range q.instances(objects) {
			if q.groups[i] != orig.groups[i] {
				t.Fatal("material edit discarded BLAS")
			}
			flags := p.InstanceShaderBindingTableRecordOffsetAndFlags >> 24
			if (flags&vc.GeometryInstanceForceOpaqueBitKHR != 0) != (i != masked) || flags&vc.GeometryInstanceTriangleFacingCullDisableBitKHR == 0 {
				t.Fatalf("group %d, masked group %d, flags %x", i, masked, flags)
			}
		}
	}
	check(-1)
	for i := range objects {
		objects[i].material.cutoff = .5
		check(i / 32)
		objects[i].material.cutoff = 0
		check(-1)
	}
}
