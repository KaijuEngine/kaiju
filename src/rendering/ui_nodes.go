/******************************************************************************/
/* ui_nodes.go                                                                */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package rendering

import (
	"math"
	"sync"

	"kaijuengine.com/matrix"
)

// UI scroll nodes
//
// The UI paints what a scroll container scrolls in the container's content
// space: where it would be if that container, and the scroll containers
// around it, were not scrolled. Each ordered UI instance names the node
// whose content space it is in (UIPaintPlacement.Node), and the ordered UI
// pass pushes that node's offset and clip with every run of instances (see
// uiPaintConstants). The vertex shader adds the offset and clips to the
// node's rect, so a scroll changes one node, and the nodes nested in it,
// instead of every instance it moves: no instance data, placement or draw
// order changes, and nothing is uploaded.
//
// Nodes are pushed rather than read from a buffer, so they need no
// descriptors and no upload, and the pass already pushes constants per run.
// A run therefore draws instances of one node only.
//
// The UI paints what a node scrolls whether or not it is in view, so a
// scroll never repaints. Each run draws only the spans of its instances
// that can show in their node's clip instead (see ui_visible.go), which
// keeps what a long list draws to the rows in view.
//
// Threads: the UI writes nodes on the main thread before the frame is
// captured. Drawings.CaptureFrameData copies them under its write lock, and
// the render thread reads that copy under the read lock.

// UIRootNode is the node of instances that no scroll container moves. It
// has no offset and does not clip.
const UIRootNode uint32 = 0

// UINode places the instances of one scroll node in their view.
type UINode struct {
	// Offset moves a position in the node's content space into the view.
	Offset matrix.Vec2
	// Clip is the rect of the view that the node's content is clipped to:
	// min x, min y, max x, max y.
	Clip matrix.Vec4
}

// UnclippedScissor returns the widest finite clip rect for UI and text
// shaders. In F64 builds matrix.FloatMax becomes infinity on upload and
// can cause the GPU to discard the entire primitive.
func UnclippedScissor() matrix.Vec4 {
	return matrix.Vec4{-math.MaxFloat32, -math.MaxFloat32, math.MaxFloat32, math.MaxFloat32}
}

// uiRootNode is the value of UIRootNode.
func uiRootNode() UINode { return UINode{Clip: UnclippedScissor()} }

// unboundedUI is a rect that holds everything, and emptyUIBounds the start
// of a union of rects.
var (
	unboundedUI   = matrix.Vec4{-matrix.FloatMax, -matrix.FloatMax, matrix.FloatMax, matrix.FloatMax}
	emptyUIBounds = matrix.Vec4{matrix.FloatMax, matrix.FloatMax, -matrix.FloatMax, -matrix.FloatMax}
)

// drawBounds returns what the instance can draw on (see
// UIPaintPlacement.Bounds), everything when that is unknown.
func (p *UIPaintPlacement) drawBounds() matrix.Vec4 {
	if p.Bounds == (matrix.Vec4{}) {
		return unboundedUI
	}
	return p.Bounds
}

// UINodeTable holds the UI scroll nodes of every view. Ids are reused once
// released, so the table stays as large as the most nodes alive at once.
type UINodeTable struct {
	mutex sync.Mutex
	nodes []UINode // by id; nodes[UIRootNode] is the root
	free  []uint32
	// captured is nodes as of the last capture, for the render thread.
	captured []UINode
}

// Allocate returns the id of a new node, placed like the root until Set.
func (t *UINodeTable) Allocate() uint32 {
	t.mutex.Lock()
	defer t.mutex.Unlock()
	t.ensureRoot()
	if n := len(t.free); n > 0 {
		id := t.free[n-1]
		t.free = t.free[:n-1]
		t.nodes[id] = uiRootNode()
		return id
	}
	t.nodes = append(t.nodes, uiRootNode())
	return uint32(len(t.nodes) - 1)
}

// Release makes id free for a later Allocate. Instances must stop naming it
// before the next capture.
func (t *UINodeTable) Release(id uint32) {
	t.mutex.Lock()
	defer t.mutex.Unlock()
	if id == UIRootNode || int(id) >= len(t.nodes) {
		return
	}
	t.nodes[id] = uiRootNode()
	t.free = append(t.free, id)
}

// Set places the instances of node id, from the next capture on.
func (t *UINodeTable) Set(id uint32, node UINode) {
	t.mutex.Lock()
	defer t.mutex.Unlock()
	if id != UIRootNode && int(id) < len(t.nodes) {
		t.nodes[id] = node
	}
}

// Node returns how node id is placed, as last set.
func (t *UINodeTable) Node(id uint32) UINode {
	t.mutex.Lock()
	defer t.mutex.Unlock()
	if int(id) < len(t.nodes) {
		return t.nodes[id]
	}
	return uiRootNode()
}

func (t *UINodeTable) ensureRoot() {
	if len(t.nodes) == 0 {
		t.nodes = append(t.nodes, uiRootNode())
	}
}

// capture copies the nodes for the frame being captured. It runs under
// Drawings' write lock, so the render thread is not reading the copy.
func (t *UINodeTable) capture() {
	t.mutex.Lock()
	defer t.mutex.Unlock()
	t.ensureRoot()
	t.captured = append(t.captured[:0], t.nodes...)
}

// capturedUINode returns how node id was placed when the frame being rendered
// was captured. Ids past the copy, from nodes allocated since, are drawn
// like the root.
func capturedUINode(nodes []UINode, id uint32) UINode {
	if int(id) < len(nodes) {
		return nodes[id]
	}
	return uiRootNode()
}

// UIPaintAxes is how many clip axes a run pushes (see uiPaintConstants).
// A placement's axes past it are drawn as scissor rectangles.
const UIPaintAxes = 6

// uiPaintConstants is what the ordered UI pass pushes for a run, as the
// css_ui and css_text shaders declare it: the offset and clip of the run's
// node, for the vertex stage, and the run's clip axes, for the fragment
// stage. It is the 128 bytes every device can push.
type uiPaintConstants struct {
	offset matrix.Vec4 // x and y are the node's offset
	clip   matrix.Vec4
	axes   [UIPaintAxes]matrix.Vec4
}

func newUIPaintConstants(node UINode, axes *[UIPaintAxes]matrix.Vec4) uiPaintConstants {
	return uiPaintConstants{
		offset: matrix.Vec4{node.Offset.X(), node.Offset.Y(), 0, 0},
		clip:   node.Clip,
		axes:   *axes,
	}
}
