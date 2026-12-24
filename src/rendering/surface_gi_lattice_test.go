// Copyright (c) 2015-present Brent Farris. MIT License.
package rendering

import (
	"slices"
	"testing"
	"unsafe"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi"
	vc "kaijuengine.com/rendering/vulkan_const"
)

func TestSurfaceGILatticeMask(t *testing.T) {
	if latticeMask(nil) != 0 {
		t.Fatal("missing lattice must retain the descriptor path")
	}
	for mode, want := range map[SurfaceGIMode]uint32{SurfaceGILive: 16, SurfaceGIIndirect: 48} {
		s := latticeFixture(6)
		s.settings.Mode = mode
		if err := s.build(); err != nil {
			t.Fatal(err)
		}
		for _, obj := range s.scene.objects {
			d := s.lattice.draws[obj.mesh]
			if got := latticeMask(d); got != want || s.atlas.words[0] != uint32(mode) {
				t.Fatalf("mode %d, mask %x, header %d", mode, got, s.atlas.words[0])
			}
		}
	}
}

func TestSurfaceGIAdaptiveLattice(t *testing.T) {
	s := latticeFixture(6)
	s.settings.Adaptive = true
	s.settings.Directions = 32
	// The first mesh has two joined triangles and a small separate chart.
	// The second uses the same unit quad under a 5x5 world transform.
	m := s.scene.objects[0].mesh
	for _, p := range []matrix.Vec3{{2, 0, 0}, {2.5, 0, 0}, {2, .5, 0}} {
		m.points = append(m.points, p)
		m.rayUV = append(m.rayUV, matrix.Vec2{p[0], p[1]})
		m.corners = append(m.corners, m.corners[0])
	}
	m.indices = append(m.indices, 4, 5, 6)
	s.scene.objects[1].model[0], s.scene.objects[1].model[5] = 5, 5
	if err := s.build(); err != nil {
		t.Fatal(err)
	}
	levels := []uint8{4, 4, 2, 13, 13}
	if !slices.Equal(s.lattice.levels, levels) {
		t.Fatal(s.lattice.levels)
	}
	sites := 2*gi.Stride(4) + gi.Stride(2) + 2*gi.Stride(13)
	indices := 3 * (2*4*4 + 2*2 + 2*13*13)
	if s.stats.Sites != sites || s.lattice.indices != indices || len(s.atlas.words) != 4+3*sites {
		t.Fatalf("invalid mixed layout: sites=%d indices=%d words=%d", s.stats.Sites, s.lattice.indices, len(s.atlas.words))
	}
	b := &geometryBlock{mapped: make([]byte, sites*geometryStride+indices*4)}
	s.writeLattice(b)
	p := unsafe.Pointer(&b.mapped[0])
	vs := cpuVertices(unsafe.Slice((*gpuVertex)(p), sites))
	ix := unsafe.Slice((*uint32)(p), len(b.mapped)/4)
	first, base, face := sites*geometryStride/4, 0, 0
	for _, o := range s.scene.objects {
		d := s.lattice.draws[o.mesh]
		if int(d.first) != first {
			t.Fatal("incorrect first index")
		}
		for k := 0; k < len(o.mesh.indices); k += 3 {
			n := int(levels[face])
			if vs[base].Position != o.mesh.points[o.mesh.indices[k]] {
				t.Fatal("wrong chart origin")
			}
			seen := map[uint32]bool{}
			for _, id := range ix[first : first+3*n*n] {
				if int(id) < base || int(id) >= base+gi.Stride(n) {
					t.Fatalf("index %d outside face %d", id, face)
				}
				seen[id] = true
			}
			if len(seen) != gi.Stride(n) {
				t.Fatal("unreferenced lattice site")
			}
			first += 3 * n * n
			base += gi.Stride(n)
			face++
		}
		if int(d.first+d.count) != first {
			t.Fatal("wrong draw count")
		}
	}
	if err := s.update(LightsForRender{}, false); err != nil {
		t.Fatal(err)
	}
}

func TestSurfaceGIAreaSampling(t *testing.T) {
	s := latticeFixture(6)
	s.settings.AreaSampling = true
	s.settings.Directions = 168
	if err := s.build(); err == nil {
		t.Fatal("accepted area sampling without adaptive levels")
	}
	s.settings.Adaptive = true
	if err := s.build(); err != nil {
		t.Fatal(err)
	}
	if err := s.update(LightsForRender{}, false); err != nil {
		t.Fatal(err)
	}
	if s.stats.Sites != 4*gi.Stride(4) || s.stats.Updates != 1 {
		t.Fatalf("unexpected publication: %+v", s.stats)
	}
}

func TestSurfaceGICompactDonors(t *testing.T) {
	s := latticeFixture(6)
	s.settings.Adaptive = true
	s.settings.Directions = 168
	s.settings.AreaSampling = true
	s.settings.RefinedSampling = true
	s.settings.CompactDonors = true
	s.settings.DonorCell = .35
	if err := s.build(); err != nil {
		t.Fatal(err)
	}
	if err := s.update(LightsForRender{}, false); err != nil {
		t.Fatal(err)
	}
	if s.stats.Sites != 4*gi.Stride(4) || s.stats.Updates != 1 {
		t.Fatalf("unexpected publication: %+v", s.stats)
	}
	for _, change := range []func(*SurfaceGISettings){
		func(x *SurfaceGISettings) { x.AuditDonors = true },
		func(x *SurfaceGISettings) { x.DonorCell = 0 },
		func(x *SurfaceGISettings) { x.AreaSampling, x.Directions = false, 32 },
	} {
		invalid := latticeFixture(6)
		invalid.settings = s.settings
		change(&invalid.settings)
		if err := invalid.build(); err == nil || invalid.field != nil {
			t.Fatal("accepted incompatible compact settings")
		}
	}
}

func TestSurfaceGIAdaptiveFallback(t *testing.T) {
	for _, vertex := range []bool{false, true} {
		s := latticeFixture(6)
		s.settings.Adaptive = true
		s.settings.VertexLattice = vertex
		if !vertex {
			s.settings.Directions = 32
		}
		if err := s.build(); err == nil || s.ready || s.lattice.block != nil {
			t.Fatal("unsupported adaptive settings became active")
		}
	}
}

func latticeFixture(n int) *surfaceGPU {
	s := &surfaceGPU{settings: SurfaceGISettings{Mode: SurfaceGILookup, Subdivisions: n,
		Directions: 2, VertexLattice: true}, scene: &surfaceSnapshotGI{}}
	tile := newRayImage(1, 1, []byte{255, 255, 255, 255})
	for layer := range 2 {
		v := make([]Vertex, 4)
		for i := range v {
			x, y := matrix.Float(i&1), matrix.Float(i>>1)
			v[i] = Vertex{Position: matrix.Vec3{x, y, matrix.Float(layer)}, UV0: matrix.Vec2{x, y},
				Normal: matrix.Vec3{0, 0, 1}, Color: matrix.Color{float32(x), float32(y), 1, 1}}
		}
		m := NewMesh("square", v, []uint32{0, 1, 2, 3, 2, 1})
		m.sky.captureUV(v)
		m.sky.captureCorners(v)
		s.scene.objects = append(s.scene.objects, surfacePlacement{mesh: m.sky, model: matrix.Mat4Identity(),
			material: surfaceMaterial{tint: matrix.Vec3One(), base: tile, orm: tile}})
	}
	return s
}

func TestSurfaceGILatticeIndices(t *testing.T) {
	for _, n := range []int{1, 2, 6, 11} {
		s := latticeFixture(n)
		if err := s.build(); err != nil {
			t.Fatal(err)
		}
		sites := 4 * gi.Stride(n)
		if s.stats.Sites != sites || s.atlas.samples != 4 || len(s.atlas.words) != 4+sites*3 || s.atlas.words[2] != 0 {
			t.Fatal("invalid compact layout")
		}
		block := &geometryBlock{mapped: make([]byte, sites*geometryStride+4*3*n*n*4)}
		s.writeLattice(block)
		p := unsafe.Pointer(&block.mapped[0])
		vs := cpuVertices(unsafe.Slice((*gpuVertex)(p), sites))
		indices := unsafe.Slice((*uint32)(p), len(block.mapped)/4)
		for layer, o := range s.scene.objects {
			d := s.lattice.draws[o.mesh]
			if d.block != block || int(d.first) != sites*geometryStride/4+layer*6*n*n || int(d.count) != 6*n*n {
				t.Fatalf("invalid draw for layer %d: %+v", layer, d)
			}
			for face := range 2 {
				base := (2*layer + face) * gi.Stride(n)
				for i := 0; i <= n; i++ {
					for j := 0; i+j <= n; j++ {
						x, y := matrix.Float(i)/matrix.Float(n), matrix.Float(j)/matrix.Float(n)
						if face == 1 {
							x, y = 1-x, 1-y
						}
						v := vs[base+gi.Index(n, i, j)]
						if v.Position.Subtract(matrix.Vec3{x, y, matrix.Float(layer)}).Length() > 1e-6 ||
							v.UV0.Subtract(matrix.Vec2{x, y}).Length() > 1e-6 ||
							matrix.Abs(matrix.Float(v.Color[0])-x) > 1e-6 || matrix.Abs(matrix.Float(v.Color[1])-y) > 1e-6 ||
							v.Normal != (matrix.Vec3{0, 0, 1}) {
							t.Fatalf("wrong corner attributes at n=%d, face=%d, %d,%d: %+v", n, face, i, j, v)
						}
					}
				}
				seen := make(map[uint32]bool)
				for i := range n * n {
					start := int(d.first) + (face*n*n+i)*3
					var tri [3]matrix.Vec3
					for j, id := range indices[start : start+3] {
						if int(id) < base || int(id) >= base+gi.Stride(n) {
							t.Fatal("crossed a chart")
						}
						seen[id] = true
						tri[j] = vs[id].Position
					}
					area := tri[1].Subtract(tri[0]).Cross(tri[2].Subtract(tri[0]))[2]
					if matrix.Abs(area*matrix.Float(n*n)-1) > 1e-5 {
						t.Fatalf("wrong winding or area: %v", tri)
					}
				}
				if len(seen) != gi.Stride(n) {
					t.Fatal("missing site")
				}
			}
			for i := 0; i <= n; i++ {
				base := layer * 2 * gi.Stride(n)
				if vs[base+gi.Index(n, i, n-i)].Position != vs[base+gi.Stride(n)+gi.Index(n, n-i, i)].Position {
					t.Fatal("shared edge no longer matches")
				}
			}
		}
	}
}

func TestSurfaceGILatticeFallback(t *testing.T) {
	for _, test := range []func(*surfaceGPU){
		func(s *surfaceGPU) { s.scene.objects[1].mesh = s.scene.objects[0].mesh },
		func(s *surfaceGPU) { s.scene.objects[0].mesh.corners = nil },
		func(s *surfaceGPU) { s.scene.objects[0].mesh.corners[1].normal = matrix.Vec3Up() },
		func(s *surfaceGPU) { s.settings.Subdivisions = 129 },
	} {
		s := latticeFixture(6)
		test(s)
		if err := s.build(); err == nil || s.ready || s.lattice.block != nil {
			t.Fatal("unsupported mesh became active")
		}
	}
	s := latticeFixture(6)
	s.settings.VertexLattice = false
	s.scene.objects[0].mesh.corners = nil
	if err := s.build(); err != nil || s.atlas.words[2] != surfaceGridDim {
		t.Fatal("spatial control depends on lattice", err)
	}
	s = latticeFixture(6)
	if err := s.build(); err != nil {
		t.Fatal(err)
	}
	s.revision = 1 // A frozen lookup cannot keep drawing invalidated geometry.
	s.scene.objects[0].mesh.corners = nil
	if err := s.update(LightsForRender{}, false); err == nil {
		t.Fatal("lookup survived a vertex update")
	}
}

type latticeInstance struct{ ShaderDataBase }

func (*latticeInstance) Size() int { return int(ShaderBaseDataSize) }
func (*latticeInstance) RayPBRFactors() (matrix.Color, matrix.Vec4) {
	return matrix.ColorWhite(), matrix.Vec4{}
}

func TestSurfaceGILatticeCapture(t *testing.T) {
	o := latticeFixture(6).scene.objects[0]
	tex := &Texture{rayImage: o.material.base}
	g := DrawInstanceGroup{Mesh: &Mesh{sky: o.mesh}, Instances: []DrawInstance{&latticeInstance{}},
		MaterialInstance: &Material{Textures: []*Texture{tex, tex, tex},
			shaderInfo: ShaderDataCompiled{surfaceGI: true, surfaceGIVertex: true}}}
	check := func(lattice, ok bool, count int) {
		t.Helper()
		var c surfaceCapture
		c.add(&g, lattice)
		if (c.failure == "") != ok || len(c.objects) != count {
			t.Fatalf("bad capture count %d, error %q", len(c.objects), c.failure)
		}
	}
	check(true, true, 1)
	g.Instances = append(g.Instances, &latticeInstance{})
	check(true, false, 0)
	check(false, true, 2)
	g.Instances = g.Instances[:1]
	g.MaterialInstance.shaderInfo.surfaceGIVertex = false
	check(true, false, 0)
	check(false, true, 1)
}

func TestSurfaceGILatticeDescriptor(t *testing.T) {
	d := ShaderData{Name: "pbr", DrawInstanceData: "pbr"}
	if err := ReflectShader(&d, map[string][]byte{"Vertex": stockStage(t, "pbr.vert"), "Fragment": stockStage(t, "pbr.frag")}); err != nil {
		t.Fatal(err)
	}
	s := d.Compile()
	if !s.surfaceGI || !s.surfaceGIVertex || s.DescriptorCount(surfaceGIBinding, vc.DescriptorTypeStorageBuffer) != 1 || len(s.DrawBuffers()) != 0 {
		t.Fatal("vertex and fragment stages must share a single view-owned descriptor")
	}
}

// Exercise a lit chart through the real view path, including a first frame
// before the stage light becomes visible, repeated input and switch-off.
func TestSurfaceGIPropagation(t *testing.T) {
	build := func() *surfaceGPU {
		s := latticeFixture(6)
		s.settings = SurfaceGISettings{Mode: SurfaceGILive, VertexLattice: true, Adaptive: true,
			Directions: 64, AreaSampling: true, RefinedSampling: true, CompactDonors: true,
			DonorCell: .1, Orders: 16, GuideOpenings: true, TemporalPropagation: true}
		s.scene.objects[1].mesh.indices = []uint32{0, 2, 1, 3, 1, 2}
		return s
	}
	missing := LightsForRender{}
	lamp := NewLight(&GPUDevice{}, nil, nil, LightTypePoint)
	lamp.position = matrix.Vec3{.5, .5, .5}
	lamp.diffuse = matrix.Vec3One()
	lamp.intensity = 2
	lamp.constant = 1
	live := LightsForRender{Lights: []Light{lamp}}
	s := build()
	if err := s.build(); err != nil {
		t.Fatal(err)
	}
	update := func(l LightsForRender, revision uint64, age int) {
		t.Helper()
		if err := s.update(l, false); err != nil {
			t.Fatal(err)
		}
		if s.revision != revision || s.stats.Orders != 16 || s.stats.FeedbackAge != age {
			t.Fatalf("unexpected publication %+v", s.stats)
		}
	}
	update(missing, 1, 0)
	black := slices.Clone(s.atlas.words)
	update(live, 2, 0)
	if slices.Equal(s.atlas.words, black) {
		t.Fatal("no illumination")
	}
	live.Lights[0].position[0] += .05
	update(live, 3, 1)
	update(live, 4, 0)
	update(live, 4, 0)
	update(missing, 5, 0)
	if !slices.Equal(black, s.atlas.words) {
		t.Fatal("stale lighting")
	}
	s = build()
	s.settings.Mode = SurfaceGILookup
	s.settings.TemporalPropagation = false
	if err := s.build(); err != nil {
		t.Fatal(err)
	}
	update(missing, 1, 0)
	update(live, 2, 0)
	update(missing, 2, 0)
	for _, invalid := range []func(*SurfaceGISettings){
		func(c *SurfaceGISettings) { c.Orders = 17 },
		func(c *SurfaceGISettings) { c.Orders = 0 },
		func(c *SurfaceGISettings) { c.CompactDonors = false },
		func(c *SurfaceGISettings) { c.RefinedSampling = false },
		func(c *SurfaceGISettings) { c.Mode = SurfaceGILookup },
	} {
		s = build()
		invalid(&s.settings)
		if s.build() == nil || s.field != nil {
			t.Fatalf("unsupported configuration accepted %+v", s.settings)
		}
	}
}

// A static two-state change may reuse CPU links only. Never republish a
// previous frame's descriptors or transfer history on a different mesh.
func TestSurfaceGIReturningScene(t *testing.T) {
	fixture := latticeFixture(6)
	fixture.scene.objects[1].mesh.indices = []uint32{0, 2, 1, 3, 1, 2}
	settings := SurfaceGISettings{Mode: SurfaceGILive, VertexLattice: true, Adaptive: true,
		Directions: 32, AreaSampling: true, RefinedSampling: true, CompactDonors: true,
		DonorCell: .1, Orders: 16, GuideOpenings: true, TemporalPropagation: true}
	lamp := LightsForRender{Lights: []Light{{device: &GPUDevice{}, lightType: LightTypePoint, intensity: 1, constant: 1, diffuse: matrix.Vec3One(), position: matrix.Vec3{.5, .5, .5}}}}
	next := func(z matrix.Float, prior *surfaceGPU, edit bool, lights LightsForRender) *surfaceGPU {
		t.Helper()
		scene := &surfaceSnapshotGI{objects: slices.Clone(fixture.scene.objects)}
		scene.objects[1].model[14] = z
		if edit {
			scene.objects[1].material.tint[1] = .15
		}
		s := &surfaceGPU{settings: settings, scene: scene}
		var recent, older *surfaceSolution
		if prior != nil {
			recent, older = prior.current, prior.previous
		}
		if err := s.rebuild(recent, older); err != nil {
			t.Fatal(err)
		}
		if err := s.update(lights, false); err != nil {
			t.Fatal(err)
		}
		if s.revision != 1 || s.stats.Updates != 1 || s.lattice.block != nil {
			t.Fatal("missing fresh publication")
		}
		return s
	}
	first := next(0, nil, false, lamp)
	second := next(.25, first, false, lamp)
	if second.previous == nil || second.field == first.field || second.stats.CPUBytes <= first.stats.CPUBytes {
		t.Fatal("incorrect retained solution accounting")
	}
	back := next(0, second, false, lamp)
	if !back.stats.Restored || back.field != first.field || !slices.Equal(back.atlas.words, first.atlas.words) {
		t.Fatal("unchanged solution was not republished")
	}
	changed := next(.25, back, false, LightsForRender{})
	fresh := next(.25, nil, false, LightsForRender{})
	if !changed.stats.Restored || !slices.Equal(fresh.atlas.words, changed.atlas.words) {
		t.Fatal("return with changed light differs from fresh")
	}
	edited := next(0, changed, true, lamp)
	if edited.stats.Restored || edited.previous != nil {
		t.Fatal("reused prior material generation")
	}
}

func TestSurfaceGIDirectionalAndSpot(t *testing.T) {
	s := latticeFixture(3)
	s.settings.Mode = SurfaceGILive
	if err := s.build(); err != nil {
		t.Fatal(err)
	}
	sun := NewLight(&GPUDevice{}, nil, nil, LightTypeDirectional)
	sun.direction = matrix.Vec3{0, 0, 1}
	spot := NewLight(&GPUDevice{}, nil, nil, LightTypeSpot)
	spot.position = matrix.Vec3{0, 0, .5}
	sun.intensity, spot.intensity = 2, 2
	run := func(revision uint64, lights ...Light) {
		t.Helper()
		if err := s.update(LightsForRender{Lights: lights}, true); err != nil {
			t.Fatal(err)
		}
		if s.revision != revision || s.stats.Lights != len(lights) {
			t.Fatalf("unexpected revision %d stats %+v", s.revision, s.stats)
		}
	}
	run(1, sun, spot)
	sun.position = matrix.Vec3{13, 5, 2}
	run(1, sun, spot)
	sun.direction = matrix.Vec3{1, 0, 1}
	run(2, sun, spot)
	spot.direction = matrix.Vec3{1, 0, 0}
	run(3, sun, spot)
	run(4)
}

func TestSurfaceGIZeroCoverage(t *testing.T) {
	s := latticeFixture(3)
	s.settings.Mode = SurfaceGILive
	if err := s.build(); err != nil {
		t.Fatal(err)
	}
	a := s.lattice.draws[s.scene.objects[0].mesh]
	b := s.lattice.draws[s.scene.objects[1].mesh]
	v := make([]matrix.Vec3, s.stats.Sites)
	if a.begin != 0 || a.end != b.begin || b.end != len(v) {
		t.Fatal("lattice sites do not cover the field")
	}
	for _, i := range []int{0, a.end - 1, b.begin, len(v) - 1} {
		clear(v)
		v[i][2] = 1e-25
		s.updateLatticeCoverage(v)
		if a.black != (i >= a.end) || b.black == (i >= b.begin) {
			t.Fatalf("lost light at %d", i)
		}
	}
	clear(v)
	s.updateLatticeCoverage(v)
	if !a.black || !b.black {
		t.Fatal("black field changed coverage")
	}
	s.settings.Mode = SurfaceGIIndirect
	s.updateLatticeCoverage(v)
	if a.black || b.black {
		t.Fatal("indirect view fell back to combined shading")
	}
}

func TestSurfaceGIEmissiveEdit(t *testing.T) {
	build := func(strength matrix.Float, prior *surfaceSolution) *surfaceGPU {
		s := latticeFixture(6)
		s.settings = SurfaceGISettings{Mode: SurfaceGILive, VertexLattice: true, Adaptive: true, AreaSampling: true, RefinedSampling: true, CompactDonors: true, Directions: 168, DonorCell: .35, Orders: 16, GuideOpenings: true}
		obj := &s.scene.objects[1]
		obj.mesh.indices = []uint32{0, 2, 1, 3, 1, 2}
		obj.material.metal = 1
		obj.material.strength = strength
		obj.material.emission = newRayImage(1, 1, []byte{128, 0, 0, 255})
		if err := s.rebuild(nil, prior); err != nil {
			t.Fatal(err)
		}
		if err := s.update(LightsForRender{}, false); err != nil {
			t.Fatal(err)
		}
		return s
	}
	lit := build(3, nil)
	dark := build(0, lit.current)
	if dark.stats.Restored {
		t.Fatal("restored stale emitter")
	}
	if !slices.ContainsFunc(lit.atlas.words[4:], func(v uint32) bool { return v != 0 }) || slices.ContainsFunc(dark.atlas.words[4:], func(v uint32) bool { return v != 0 }) {
		t.Fatal("emitter did not switch")
	}
	donor := lit.current.donors[2]
	if e := donor.emitted(.1, .2); matrix.Abs(e[0]-.64758) > 1e-4 || e[1] != 0 || e[2] != 0 {
		t.Fatal("wrong emitted color", e)
	}
}

func TestSurfaceGIOriginalFaceIndices(t *testing.T) {
	s := latticeFixture(3)
	s.settings.Mode = SurfaceGILive
	if err := s.build(); err != nil {
		t.Fatal(err)
	}
	s.settings.Orders = 1
	b := &geometryBlock{mapped: make([]byte, s.stats.Sites*geometryStride+4*(s.lattice.indices+3*s.stats.Faces))}
	for _, d := range s.lattice.draws {
		d.spans = make([]surfaceSpan, 0, 2)
	}
	s.writeLattice(b)
	indices := unsafe.Slice((*uint32)(unsafe.Pointer(&b.mapped[0])), len(b.mapped)/4)
	d := s.lattice.draws[s.scene.objects[1].mesh]
	v := make([]matrix.Vec3, s.stats.Sites)
	v[len(v)-1][0] = 1
	s.updateLatticeCoverage(v)
	offset := s.originalTriangle(2)
	if !slices.Equal(d.spans, []surfaceSpan{{uint32(offset), 3}, {d.first + 27, 27}}) {
		t.Fatal(d.spans)
	}
	if !slices.Equal(indices[offset:offset+3], []uint32{20, 29, 23}) {
		t.Fatal(indices[offset : offset+3])
	}
	v[d.begin][0] = 1
	s.updateLatticeCoverage(v)
	if !slices.Equal(d.spans, []surfaceSpan{{d.first, 54}}) {
		t.Fatal(d.spans)
	}
}
