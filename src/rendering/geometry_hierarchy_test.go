package rendering

import (
	"slices"
	"testing"

	"kaijuengine.com/matrix"
)

func TestGeometryHierarchyTables(t *testing.T) {
	a := selectionFixture(t).virtual
	c := geometryCompute{heap: &geometryBlock{free: []geometrySpan{{16, 240}}}, nodes: make([]uint32, 64)}
	if !c.cacheHierarchy(a) || a.hierarchy.offset != 4 || a.hierarchy.levels != 2 {
		t.Fatal("could not cache two levels")
	}
	nodes := c.nodes
	leaf, root, levels := 4, 4+hierarchyGroupWords, 4+2*hierarchyGroupWords
	if !slices.Equal(nodes[levels:levels+3], []uint32{0, 1, 2}) || nodes[leaf+6] != 1 || nodes[nodes[leaf+5]] != 1 || nodes[root+6] != 0 {
		t.Fatal("incorrect level boundaries or dependency table")
	}
	clusters := nodes[root+7]
	if nodes[clusters] != 0 || nodes[clusters+1] != 3 || nodes[leaf+9] != 2 || nodes[nodes[leaf+7]] != absentGeometryGroup {
		t.Fatal("broken cluster refinement")
	}
	if n := testing.AllocsPerRun(100, func() {
		if !c.cacheHierarchy(a) {
			t.Fatal("cache miss")
		}
	}); n != 0 {
		t.Fatalf("cache hits allocated %g times", n)
	}
	b := selectionFixture(t).virtual
	c.heap.free = nil
	if c.cacheHierarchy(b) || b.hierarchy.owner != nil {
		t.Fatal("reused an occupied hierarchy")
	}
	// Keep a reachable through the exhaustion check.
	if !c.cacheHierarchy(a) {
		t.Fatal("lost first mesh")
	}
}

func TestGeometryFeedbackAfterFence(t *testing.T) {
	a := selectionFixture(t).virtual
	s := geometryDrawState{models: []matrix.Mat4{matrix.Mat4Identity(), matrix.Mat4Identity()}}
	p := geometryPool{frame: 17}
	c := &p.compute
	f := &c.frames[1]
	f.words = make([]uint32, 3, 256)
	if !c.pack(f, &s, a, geometryProjection{}, 1, 100, nil) {
		t.Fatal("pack failed")
	}
	first := 3 + geometryStatsOffset
	second := first + int(f.words[3+4])
	table := f.words[3+18]
	if f.words[table] != absentGeometryGroup || f.words[second-geometryStatsOffset+18] != table {
		t.Fatal("unavailable page selected")
	}
	f.words[table+3] = floatWord(9)
	for _, at := range []int{first, second} {
		copy(f.words[at:], []uint32{1, 1, 1, 1, 0})
	}
	f.submitted = true
	c.feedback(&p, 0)
	if len(p.queue) != 0 {
		t.Fatal("read the wrong slot")
	}
	c.feedback(&p, 1)
	if len(p.queue) != 1 || p.queue[0].score != 9 || p.queue[0].group != 0 || s.gpuStats.PendingPages != 2 || s.gpuStats.Triangles != 2 || s.gpuStats.Clusters != 2 {
		t.Fatalf("incorrect feedback %+v %+v", p.queue, s.gpuStats)
	}
	a.pages[0].block = &geometryBlock{}
	f.words[table+3] = 1
	copy(f.words[first:], []uint32{3, 3, 2, 0, 0})
	copy(f.words[second:], []uint32{1, 1, 1, 0, 1})
	consume := func() {
		f.feedback = append(f.feedback, geometryFeedback{mesh: a, state: &s, base: 3, instances: 2})
		c.feedback(&p, 1)
	}
	f.submitted = false
	consume()
	if a.pages[0].last != 0 {
		t.Fatal("unsubmitted feedback was used")
	}
	f.submitted = true
	if n := testing.AllocsPerRun(100, consume); n != 0 {
		t.Fatalf("feedback allocated %g times", n)
	}
	if a.pages[0].last != 17 || s.gpuStats.OccludedGroups != 1 || s.gpuStats.Clusters != 4 || s.gpuStats.Triangles != 4 {
		t.Fatalf("incorrect selection %+v", s.gpuStats)
	}
}
