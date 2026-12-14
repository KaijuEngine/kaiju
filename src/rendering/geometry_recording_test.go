package rendering

import (
	"slices"
	"testing"

	"kaijuengine.com/matrix"
	vg "kaijuengine.com/rendering/virtual_geometry"
)

func TestGeometryCommandPlanResidency(t *testing.T) {
	g := &GPUDevice{}
	p := &g.geometry
	// One page fits. The second request must evict the first.
	settings := vg.Settings{MemoryBudgetMiB: 1, UploadBudgetMiB: 1, PixelError: 1}
	block := &geometryBlock{mapped: make([]byte, 1024), free: []geometrySpan{{0, 1024}}}
	p.blocks = []*geometryBlock{block}
	p.allocated = 1 << 20
	a, b := selectionFixture(t).virtual, selectionFixture(t).virtual
	c := &p.compute
	c.compact = true
	f := geometryCommands{words: make([]uint32, 0, 1024)}
	s := geometryDrawState{models: []matrix.Mat4{matrix.Mat4Identity()}}
	check := func(mesh *virtualMesh, detail bool) {
		t.Helper()
		f.words, f.jobs, f.counts, f.feedback = f.words[:0], f.jobs[:0], f.counts[:0], f.feedback[:0]
		for i := range 2 {
			s.indirect = s.indirect[:0]
			if !c.pack(&f, &s, mesh, geometryProjection{}, 1, 65535, nil) {
				t.Fatal("unexpected direct fallback")
			}
			table := f.words[f.jobs[i]+18]
			if detail {
				if len(s.indirect) != 2 || f.words[table] != mesh.pages[0].first || f.words[table+1] != s.indirect[1].countAt {
					t.Fatal("resident detail retained a stale output address")
				}
			} else if len(s.indirect) != 1 || f.words[table] != absentGeometryGroup {
				t.Fatal("nonresident detail can still emit commands")
			}
			if f.words[table+3] != 0 || f.words[table+geometryGroupWords+1] != s.indirect[0].countAt {
				t.Fatal("stale feedback or root count address")
			}
			f.words[table+3] = 99
		}
	}
	check(a, false)
	p.request(a, 0, 1)
	p.beginFrame(g, settings)
	check(a, true)
	p.frame += maxFramesInFlight
	p.request(b, 0, 1)
	p.beginFrame(g, settings)
	check(a, false)
	check(b, true)
	g.RequestGeometryFlush()
	p.beginFrame(g, settings)
	check(b, false)
}

func TestGeometryGatherDetail(t *testing.T) {
	s := new(geometryPageScratch)
	if len(s.slots) <= maxGeometryPageIndices {
		t.Fatal("page remap must always have an empty slot")
	}
	// A maximum-size page of distinct sparse IDs followed by a second
	// page with seam duplicates. Compare the exact local order and data.
	a := &virtualMesh{h: &vg.Hierarchy{}, vertices: make([]Vertex, 2*maxGeometryPageIndices)}
	for i := range a.vertices {
		a.vertices[i].Position[0] = matrix.Float(i)
	}
	for pass := range 2 {
		group := vg.Group{}
		for i := range vg.ClustersPerGroup {
			group.Clusters = append(group.Clusters, vg.Cluster{First: uint32(len(a.h.Indices)), Count: 3 * vg.MaxClusterTriangles})
			for j := range 3 * vg.MaxClusterTriangles {
				id := (i*3*vg.MaxClusterTriangles + j) * 2
				if pass == 1 {
					id = (id + 1) % 2000
				}
				a.h.Indices = append(a.h.Indices, uint32(id))
			}
		}
		a.h.Groups = append(a.h.Groups, group)
		var want geometryScratch
		want.appendGroup(a, pass)
		v, idx := s.gather(a, pass)
		if !slices.Equal(v, want.vertices) || !slices.Equal(idx, want.indices) {
			t.Fatalf("inconsistent vertex remapping on page %d", pass)
		}
	}
	if n := testing.AllocsPerRun(20, func() { s.gather(a, 0) }); n != 0 {
		t.Fatalf("gather allocated %g times", n)
	}
}

// A camera and three cascades submit the same mesh with independent output
// offsets, feedback and counts. Model sparse detail under streaming pressure.
func BenchmarkGeometryPackViews(b *testing.B) {
	const groups = 512
	h := &vg.Hierarchy{}
	a := &virtualMesh{h: h, pages: make([]geometryPage, groups)}
	blocks := make([]geometryBlock, 16)
	for i := range blocks {
		blocks[i].slot = i
	}
	for i := range groups {
		depth, child := 0, -1
		if i >= groups/2 {
			depth, child = 1, i-groups/2
		} else if i%4 == 0 {
			a.pages[i].block = &blocks[(i/4)%len(blocks)]
		}
		group := vg.Group{Depth: depth}
		for range vg.ClustersPerGroup {
			group.Clusters = append(group.Clusters, vg.Cluster{Refined: child, First: uint32(len(h.Indices)), Count: 3})
			h.Indices = append(h.Indices, 0, 1, 2)
		}
		h.Groups = append(h.Groups, group)
	}
	if err := h.Validate(3); err != nil {
		b.Fatal(err)
	}
	c := geometryCompute{compact: true}
	f := geometryCommands{words: make([]uint32, 0, 1<<17)}
	s := geometryDrawState{models: []matrix.Mat4{matrix.Mat4Identity()}}
	run := func() {
		f.words, f.jobs, f.counts, f.feedback = f.words[:0], f.jobs[:0], f.counts[:0], f.feedback[:0]
		for range 4 {
			s.indirect = s.indirect[:0]
			if !c.pack(&f, &s, a, geometryProjection{}, 1, 65535, nil) {
				b.Fatal("unexpected direct fallback")
			}
		}
	}
	run()
	b.ReportAllocs()
	for b.Loop() {
		run()
	}
}

func BenchmarkGeometryGatherDetail(b *testing.B) {
	a := &virtualMesh{h: &vg.Hierarchy{}, vertices: make([]Vertex, 100000)}
	g := vg.Group{}
	for i := range vg.ClustersPerGroup {
		g.Clusters = append(g.Clusters, vg.Cluster{First: uint32(len(a.h.Indices)), Count: 3 * vg.MaxClusterTriangles})
		for j := range 3 * vg.MaxClusterTriangles {
			a.h.Indices = append(a.h.Indices, uint32(i*vg.MaxClusterVertices+j%vg.MaxClusterVertices))
		}
	}
	a.h.Groups = []vg.Group{g}
	s := geometryPageScratch{}
	run := func() {
		s.gather(a, 0)
	}
	run()
	b.ReportAllocs()
	for b.Loop() {
		run()
	}
}
