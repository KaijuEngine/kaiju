/******************************************************************************/
/* ui_nodes_test.go                                                           */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package rendering

import (
	"testing"

	"kaijuengine.com/matrix"
	vk "kaijuengine.com/rendering/vulkan"
)

func TestUINodeTableReusesReleasedIds(t *testing.T) {
	var table UINodeTable
	a, b := table.Allocate(), table.Allocate()
	if a == UIRootNode || b == UIRootNode || a == b {
		t.Fatalf("allocated ids %d and %d, want two distinct non-root ids", a, b)
	}
	if table.Node(a) != uiRootNode() {
		t.Errorf("a new node is placed at %+v, want the root's place", table.Node(a))
	}
	placed := UINode{Offset: matrix.Vec2{0, -40}, Clip: matrix.Vec4{-10, -20, 30, 40}}
	table.Set(a, placed)
	table.Set(UIRootNode, placed)
	if table.Node(a) != placed || table.Node(UIRootNode) != uiRootNode() {
		t.Errorf("Set placed node %d at %+v and the root at %+v", a, table.Node(a), table.Node(UIRootNode))
	}
	table.Release(a)
	if c := table.Allocate(); c != a || table.Node(c) != uiRootNode() {
		t.Errorf("after a release, Allocate gave %d placed at %+v, want %d at the root's place", c, table.Node(c), a)
	}
}

func TestUINodeTableCaptureIsAFrameCopy(t *testing.T) {
	var table UINodeTable
	id := table.Allocate()
	first := UINode{Offset: matrix.Vec2{0, -10}, Clip: matrix.Vec4{0, 0, 1, 1}}
	table.Set(id, first)
	table.capture()
	frame := table.captured
	table.Set(id, UINode{Offset: matrix.Vec2{0, -20}})
	if got := capturedUINode(frame, id); got != first {
		t.Errorf("a set after the capture changed the captured node to %+v", got)
	}
	if got := capturedUINode(frame, id+1); got != uiRootNode() {
		t.Errorf("a node allocated after the capture draws at %+v, want the root's place", got)
	}
}

func TestOrderedUIPassRunsBreakOnNodesNotOffsets(t *testing.T) {
	r := newRetainedTestGroup(t, 3)
	draws := []ShaderDraw{{instanceGroups: []DrawInstanceGroup{*r.group}}}
	r.group = &draws[0].instanceGroups[0]
	active := []bool{true}
	extent := vk.Extent2D{Width: 64, Height: 32}
	var table UINodeTable
	node := table.Allocate()
	// The last two instances scroll with the node.
	for _, inst := range r.instances[1:] {
		inst.placement.Node = node
		inst.MarkDataChanged()
	}
	r.capture()
	pass := &orderedUIPass{}
	pass.rebuild(draws, active, nil, RenderLayerUI, extent)
	if len(pass.runs) != 2 || pass.runs[0].node != UIRootNode || pass.runs[1].node != node || pass.runs[1].count != 2 {
		t.Fatalf("runs = %+v, want one root run and one run of 2 for node %d", pass.runs, node)
	}
	// A scroll moves the node only.
	table.Set(node, UINode{Offset: matrix.Vec2{0, -100}})
	table.capture()
	r.capture()
	if !pass.current(draws, active, nil, RenderLayerUI, extent) {
		t.Fatalf("moving a node should keep the pass")
	}
	axes := [UIPaintAxes]matrix.Vec4{}
	got := newUIPaintConstants(capturedUINode(table.captured, pass.runs[1].node), &axes)
	if got.offset != (matrix.Vec4{0, -100, 0, 0}) {
		t.Errorf("the node's run pushes offset %v, want the node's", got.offset)
	}
}

func TestOrderedUIPassSkipsRunsItsNodeClipsAway(t *testing.T) {
	r := newRetainedTestGroup(t, 2)
	draws := []ShaderDraw{{instanceGroups: []DrawInstanceGroup{*r.group}}}
	r.group = &draws[0].instanceGroups[0]
	active := []bool{true}
	extent := vk.Extent2D{Width: 64, Height: 32}
	var table UINodeTable
	node := table.Allocate()
	for i, inst := range r.instances {
		inst.placement.Node = node
		inst.placement.Bounds = matrix.Vec4{0, float32(i) * 100, 10, float32(i)*100 + 10}
		inst.MarkDataChanged()
	}
	r.capture()
	pass := &orderedUIPass{}
	pass.rebuild(draws, active, nil, RenderLayerUI, extent)
	if len(pass.runs) != 1 || pass.runs[0].bounds != (matrix.Vec4{0, 0, 10, 110}) {
		t.Fatalf("runs = %+v, want one run bounded by both instances", pass.runs)
	}
	run := &pass.runs[0]
	clip := matrix.Vec4{0, 200, 50, 300}
	drawsIn := func(placed UINode) bool {
		table.Set(node, placed)
		table.capture()
		pass.show(table.captured)
		return run.spanCount > 0
	}
	if drawsIn(UINode{Clip: clip}) {
		t.Errorf("a run below its node's clip is drawn")
	}
	if !drawsIn(UINode{Offset: matrix.Vec2{0, 150}, Clip: clip}) {
		t.Errorf("a run scrolled into its node's clip is skipped")
	}
	// Moving an instance keeps the runs and updates their bounds.
	r.instances[1].placement.Bounds = matrix.Vec4{0, 250, 10, 260}
	r.instances[1].MarkDataChanged()
	r.capture()
	if !pass.current(draws, active, nil, RenderLayerUI, extent) {
		t.Fatalf("a move should keep the pass")
	}
	pass.refreshBounds()
	if !drawsIn(UINode{Clip: clip}) || run.bounds != (matrix.Vec4{0, 0, 10, 260}) {
		t.Errorf("after a move into the clip the run is bounded by %v", run.bounds)
	}
	// An instance of unknown bounds is never skipped.
	r.instances[1].placement.Bounds = matrix.Vec4{}
	r.instances[1].MarkDataChanged()
	r.capture()
	pass.refreshBounds()
	if !drawsIn(UINode{Offset: matrix.Vec2{1e6, 1e6}, Clip: clip}) {
		t.Errorf("a run with an instance of unknown bounds was skipped")
	}
}
